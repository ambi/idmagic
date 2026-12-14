package bootstrap

import (
	"strings"
	"time"

	jobsdomain "github.com/ambi/idmagic/backend/jobs/domain"
)

// allLanes is the compat-mode default for JOB_WORKER_LANES: a single
// idmagic-worker process claims every lane. Dedicated per-lane deployments
// (production topology) instead set JOB_WORKER_LANES to a single lane.
var allLanes = []jobsdomain.ExecutionLane{jobsdomain.LaneLatencySensitive, jobsdomain.LaneDefault, jobsdomain.LaneBulk}

// WorkerConfig is the startup configuration read only by the idmagic-worker
// process: which lanes it claims, how its Runners poll and lease, and the
// cadence of the resident sweep loops it owns. Parsed once via
// LoadWorkerConfig using the same ConfigLoader as LoadSharedConfig, so a
// worker-only typo and a shared-config typo are reported together in one
// startup attempt (REQ-SYSTEM-016).
type WorkerConfig struct {
	OTelServiceName string
	LogLevel        string
	Addr            string
	WorkerID        string

	Lanes       []jobsdomain.ExecutionLane
	Concurrency map[jobsdomain.ExecutionLane]int

	PollInterval  time.Duration
	LeaseDuration time.Duration
	BackoffBase   time.Duration
	BackoffCap    time.Duration

	EphemeralSweepInterval        time.Duration
	SharedSignalsDeliveryInterval time.Duration
	ProvisioningReconcileInterval time.Duration
	DrainGracePeriod              time.Duration
}

// LoadWorkerConfig parses every WorkerConfig field from l, recording every
// missing/malformed value on l (see LoadSharedConfig). It performs no I/O:
// WorkerID's hostname fallback is resolved by the caller, after l.Err() has
// been checked.
func LoadWorkerConfig(l *ConfigLoader) WorkerConfig {
	values := loadDeclaredWorker(l)
	var cfg WorkerConfig

	cfg.OTelServiceName = values.OTEL_SERVICE_NAME
	cfg.LogLevel = values.LOG_LEVEL
	cfg.Addr = values.ADDR
	cfg.WorkerID = values.WORKER_ID

	cfg.Lanes = loadWorkerLanes(values.JOB_WORKER_LANES)
	// Every lane's override is read whether or not this process claims that
	// lane, so a typo in an unclaimed lane's key still fails startup and the
	// generated ConfigurationReference lists all three keys.
	concurrency := map[string]int{
		"JOB_WORKER_CONCURRENCY_LATENCY_SENSITIVE": values.JOB_WORKER_CONCURRENCY_LATENCY_SENSITIVE,
		"JOB_WORKER_CONCURRENCY_DEFAULT":           values.JOB_WORKER_CONCURRENCY_DEFAULT,
		"JOB_WORKER_CONCURRENCY_BULK":              values.JOB_WORKER_CONCURRENCY_BULK,
	}
	cfg.Concurrency = make(map[jobsdomain.ExecutionLane]int, len(allLanes))
	for _, lane := range allLanes {
		cfg.Concurrency[lane] = concurrency[laneConcurrencyKey(lane)]
	}

	cfg.PollInterval = values.JOB_POLL_INTERVAL
	cfg.LeaseDuration = values.JOB_LEASE_DURATION
	cfg.BackoffBase = values.JOB_BACKOFF_BASE
	cfg.BackoffCap = values.JOB_BACKOFF_CAP

	cfg.EphemeralSweepInterval = values.EPHEMERAL_SWEEP_INTERVAL
	cfg.SharedSignalsDeliveryInterval = values.SHARED_SIGNALS_DELIVERY_INTERVAL
	cfg.ProvisioningReconcileInterval = values.PROVISIONING_RECONCILE_INTERVAL
	cfg.DrainGracePeriod = time.Duration(values.DRAIN_GRACE_PERIOD_SECONDS) * time.Second

	return cfg
}

// laneConcurrencyKey is the per-lane override for JOB_WORKER_CONCURRENCY
// (e.g. JOB_WORKER_CONCURRENCY_LATENCY_SENSITIVE), which lets a dedicated
// latency_sensitive deployment reserve capacity independently of bulk's.
func laneConcurrencyKey(lane jobsdomain.ExecutionLane) string {
	return "JOB_WORKER_CONCURRENCY_" + strings.ToUpper(string(lane))
}

func loadWorkerLanes(names []string) []jobsdomain.ExecutionLane {
	lanes := make([]jobsdomain.ExecutionLane, 0, len(names))
	for _, name := range names {
		if lane := jobsdomain.ExecutionLane(name); lane.Valid() {
			lanes = append(lanes, lane)
		}
	}
	if len(lanes) == 0 {
		return allLanes
	}
	return lanes
}
