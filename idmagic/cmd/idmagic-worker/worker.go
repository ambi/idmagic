package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ambi/idmagic/idmagic/cmd/internal/bootstrap"
	"github.com/ambi/idmagic/idmagic/jobs"
	jobsports "github.com/ambi/idmagic/idmagic/jobs/ports"
	"github.com/ambi/idmagic/idmagic/provisioning"
	"github.com/ambi/idmagic/idmagic/shared/logging"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/shared/version"
)

// RunWorker starts the durable job queue worker process:
// idmagic-worker claims and executes Jobs independently of, and horizontally
// scalable apart from, idmagic-api. It also owns the periodic retention
// sweep relocated from the API process: that sweep is a
// cross-tenant background job unrelated to serving HTTP requests, and its
// tenant_id-less scope doesn't fit the Jobs queue's tenant-owned model
// ('s design decision), so it stays a plain goroutine here rather
// than becoming a queued Job.
func RunWorker() error {
	buildInfo := version.Get()

	// 共有設定 (persistence/notification/webauthn/authzen/keystore/datakeys) と
	// worker 固有設定 (JOB_*/WORKER_ID/sweep 間隔) を同じ loader で読み、
	// Assemble・metrics listener・Runner 起動より前に一括で検証する
	// (REQ-SYSTEM-016)。
	loader := bootstrap.NewConfigLoader(os.Getenv)
	shared := bootstrap.LoadSharedConfig(loader)
	worker := bootstrap.LoadWorkerConfig(loader)
	if err := loader.Err(); err != nil {
		return fmt.Errorf("load startup configuration: %w", err)
	}

	serviceName := worker.OTelServiceName
	logLevel := logging.ParseLevel(worker.LogLevel)
	logging.SetDefault(logging.New(os.Stdout, logLevel, serviceName, buildInfo.Version))
	logger := logging.Default()
	bootstrap.LogFeatureWarnings(context.Background(), shared.Features)

	_, stopTelemetry, err := bootstrap.StartTelemetry(context.Background(), shared.Observability, serviceName)
	if err != nil {
		return err
	}
	defer stopTelemetry()

	deps, err := bootstrap.Assemble(context.Background(), shared)
	if err != nil {
		return fmt.Errorf("assemble dependencies: %w", err)
	}
	defer deps.Close()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	// MetricsExposition (system.yaml): pull-based /metrics, independent of
	// OBSERVABILITY/OTLP, same as idmagic-api (cmd/idmagic/server.go). worker
	// has no other HTTP surface, so this is a metrics-only listener; the k8s NetworkPolicy restricts it to Prometheus ingress only.
	appMetrics, err := jobs.NewMetrics(serviceName, buildInfo.Version)
	if err != nil {
		return fmt.Errorf("initialize metrics: %w", err)
	}
	deps.AuditFailures = appMetrics
	if err := appMetrics.RegisterCollector(deps.Audit.ExportCollector()); err != nil {
		return fmt.Errorf("register audit export metrics: %w", err)
	}
	defer func() { _ = appMetrics.Shutdown(context.Background()) }()
	metricsServer := &http.Server{
		Addr:              worker.Addr,
		Handler:           metricsMux(appMetrics),
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		if err := metricsServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Warn(context.Background(), "metrics server exited", "error", err)
		}
	}()
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = metricsServer.Shutdown(shutdownCtx)
	}()

	handlers := startWorker(ctx, deps, logger, provisioning.NewTargetClient, productionSchedule(worker))

	workerID := worker.WorkerID
	if workerID == "" {
		workerID = workerIDFallback()
	}
	lanes := worker.Lanes
	runners := make([]*jobs.Runner, 0, len(lanes))
	for _, lane := range lanes {
		runners = append(runners, jobs.NewRunner(
			jobs.RunnerConfig{
				WorkerID:      workerID + "-" + string(lane),
				Lane:          lane,
				PollInterval:  worker.PollInterval,
				Concurrency:   worker.Concurrency[lane],
				LeaseDuration: worker.LeaseDuration,
				BackoffBase:   worker.BackoffBase,
				BackoffCap:    worker.BackoffCap,
			},
			jobs.RunnerDeps{
				Repo:     deps.Jobs.Repo,
				Handlers: handlers,
				Emit: func(e spec.DomainEvent) {
					logger.Info(context.Background(), "job event", "type", e.EventType(), "occurred_at", e.OccurredAt())
				},
				Metrics:   appMetrics,
				QuotaRepo: deps.Tenancy.QuotaRepo,
			},
		))
	}
	go jobsQueueDepthSamplingLoop(ctx, deps.Jobs.Repo, appMetrics)

	logger.Info(ctx, "worker listening",
		"commit", buildInfo.GitCommit, "build_date", buildInfo.BuildDate, "worker_id", workerID, "lanes", lanes)

	runErrChan := make(chan error, len(runners))
	for _, rn := range runners {
		go func(rn *jobs.Runner) { runErrChan <- rn.Run(ctx) }(rn)
	}

	<-ctx.Done()

	// received a signal: every Runner.Run has already stopped claiming and is
	// waiting for its own in-flight jobs (rn.wg.Wait()). Give the whole
	// process one shared grace period; lanes that don't finish in time exit
	// anyway. In-flight leases then expire naturally and another worker
	// reclaims them, same as a hard kill.
	drainGracePeriod := worker.DrainGracePeriod
	logger.Info(context.Background(), "received signal, draining in-flight jobs", "grace_period", drainGracePeriod.String(), "lanes", lanes)
	deadline := time.After(drainGracePeriod)
	for remaining := len(runners); remaining > 0; {
		select {
		case runErr := <-runErrChan:
			remaining--
			if runErr != nil && !errors.Is(runErr, context.Canceled) {
				logger.Warn(context.Background(), "lane runner exited with error", "error", runErr)
			}
		case <-deadline:
			logger.Warn(context.Background(), "drain grace period exceeded; exiting with jobs still in flight")
			return nil
		}
	}
	return nil
}

// metricsMux serves only GET /metrics: idmagic-worker has no other HTTP
// surface, unlike idmagic-api's full route table.
func metricsMux(appMetrics *jobs.Metrics) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/metrics", appMetrics.Handler())
	return mux
}

// jobsQueueDepthSamplingLoop periodically records each lane's queued/running
// row count (depth/active gauges). It samples ports.JobRepository
// directly rather than deriving depth from Runner claim/complete events,
// since depth is a queue-wide fact (every lane, every worker process) and
// must self-correct after a worker crash the same way lease-expiry reclaim
// does — an event-sourced counter would drift in that case.
func jobsQueueDepthSamplingLoop(ctx context.Context, repo jobsports.JobRepository, appMetrics *jobs.Metrics) {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for {
		depths, err := repo.LaneDepths(ctx)
		if err != nil {
			logging.Warn(ctx, "jobs: lane depth sampling failed", "error", err)
		} else {
			for _, d := range depths {
				appMetrics.RecordJobQueueDepth(ctx, d.Lane, "queued", int64(d.Queued))
				appMetrics.RecordJobQueueDepth(ctx, d.Lane, "running", int64(d.Running))
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func workerIDFallback() string {
	if h, err := os.Hostname(); err == nil && h != "" {
		return h
	}
	id, err := spec.NewUUIDv4()
	if err != nil {
		return "worker"
	}
	return "worker-" + id
}
