package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ambi/idmagic/idmagic/jobs"

	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"

	"github.com/ambi/idmagic/idmagic/cmd/internal/bootstrap"
	"github.com/ambi/idmagic/idmagic/datakeys"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	"github.com/ambi/idmagic/idmagic/shared/logging"
	"github.com/ambi/idmagic/idmagic/shared/observability/tracing"
	"github.com/ambi/idmagic/idmagic/shared/security/envelope_cleartext"
	"github.com/ambi/idmagic/idmagic/shared/version"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

const serviceName = "idmagic-batch"

const usage = "usage: idmagic-batch <retention-sweep|signing-key-lifecycle|data-key-lifecycle|data-key-reencryption-sweep|restore-consistency-check|generate-data-master-keyset> [flags]"

func main() {
	buildInfo := version.Get()
	logging.SetDefault(logging.New(os.Stdout, slog.LevelInfo, serviceName, buildInfo.Version))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	if err := run(ctx, os.Args[1:], launch{loader: bootstrap.NewConfigLoader(os.Getenv), assemble: bootstrap.Assemble}); err != nil {
		stop()
		logging.Error(context.Background(), "batch failed", "error", err)
		os.Exit(1)
	}
	stop()
}

// launch は 1 回のバッチ起動が外界から受け取るものである。設定の拒否が依存の組み立てより
// 前に起きることを、製品と同じ run から観測できるように引数で受ける。
type launch struct {
	loader   *bootstrap.ConfigLoader
	assemble func(context.Context, bootstrap.SharedConfig) (*bootstrap.Dependencies, error)
	// stdout は結果を標準出力へ書くバッチの書き込み先である。nil なら os.Stdout を使う。
	stdout io.Writer
}

func (in launch) output() io.Writer {
	if in.stdout == nil {
		return os.Stdout
	}
	return in.stdout
}

func run(ctx context.Context, args []string, in launch) error {
	if len(args) == 0 {
		return errors.New(usage)
	}
	switch args[0] {
	case "retention-sweep":
		if len(args) != 1 {
			return errors.New("retention-sweep accepts no flags")
		}
		return withDependencies(ctx, args[0], in, func(ctx context.Context, deps *bootstrap.Dependencies) error {
			return bootstrap.RunRetentionSweepOnce(ctx, deps, clock.Now())
		})
	case "signing-key-lifecycle":
		cfg, err := parseSigningKeyLifecycleConfig(args[1:])
		if err != nil {
			return err
		}
		return withDependencies(ctx, args[0], in, func(ctx context.Context, deps *bootstrap.Dependencies) error {
			return runSigningKeyLifecycle(ctx, deps, cfg, clock.Now())
		})
	case "data-key-lifecycle":
		cfg, err := parseDataKeyLifecycleConfig(args[1:])
		if err != nil {
			return err
		}
		return withDependencies(ctx, args[0], in, func(ctx context.Context, deps *bootstrap.Dependencies) error {
			return runDataKeyLifecycle(ctx, deps, cfg, clock.Now())
		})
	case "data-key-reencryption-sweep":
		if len(args) != 1 {
			return errors.New("data-key-reencryption-sweep accepts no flags")
		}
		return withDependencies(ctx, args[0], in, func(ctx context.Context, deps *bootstrap.Dependencies) error {
			return runDataKeyReencryptionSweep(ctx, deps, clock.Now())
		})
	case "restore-consistency-check":
		if len(args) != 1 {
			return errors.New("restore-consistency-check accepts no flags")
		}
		return runRestoreConsistencyCheck(ctx, args[0])
	case "generate-data-master-keyset":
		if len(args) != 1 {
			return errors.New("generate-data-master-keyset accepts no flags")
		}
		// 設定もデータベースも読まず、DATA_MASTER_KEYSET_FILE に置く鍵セットを
		// 標準出力へ書くだけである。
		keysetJSON, err := envelope_cleartext.GenerateKeysetJSON()
		if err != nil {
			return err
		}
		_, err = in.output().Write(keysetJSON)
		return err
	default:
		return fmt.Errorf("unknown batch %q; %s", args[0], usage)
	}
}

type signingKeyLifecycleConfig struct {
	cadence time.Duration
	grace   time.Duration
}

func parseSigningKeyLifecycleConfig(args []string) (signingKeyLifecycleConfig, error) {
	flags := flag.NewFlagSet("signing-key-lifecycle", flag.ContinueOnError)
	cadenceDays := flags.Int("cadence-days", 90, "rotation cadence in days")
	graceDays := flags.Int("grace-days", 7, "JWKS overlap in days")
	if err := flags.Parse(args); err != nil {
		return signingKeyLifecycleConfig{}, err
	}
	if flags.NArg() != 0 || *cadenceDays <= 0 || *graceDays < 0 || *graceDays >= *cadenceDays {
		return signingKeyLifecycleConfig{}, errors.New("cadence-days must be positive and grace-days must be non-negative and smaller than cadence-days")
	}
	return signingKeyLifecycleConfig{
		cadence: time.Duration(*cadenceDays) * 24 * time.Hour,
		grace:   time.Duration(*graceDays) * 24 * time.Hour,
	}, nil
}

type dataKeyLifecycleConfig struct {
	cadence time.Duration
}

func parseDataKeyLifecycleConfig(args []string) (dataKeyLifecycleConfig, error) {
	flags := flag.NewFlagSet("data-key-lifecycle", flag.ContinueOnError)
	cadenceDays := flags.Int("cadence-days", 90, "rotation cadence in days")
	if err := flags.Parse(args); err != nil {
		return dataKeyLifecycleConfig{}, err
	}
	if flags.NArg() != 0 || *cadenceDays <= 0 {
		return dataKeyLifecycleConfig{}, errors.New("cadence-days must be positive")
	}
	return dataKeyLifecycleConfig{cadence: time.Duration(*cadenceDays) * 24 * time.Hour}, nil
}

// runDataKeyLifecycle は、一つのテナントの失敗で後続のテナントの DEK が入れ替わらなくならないように、
// すべてのテナントを処理してから失敗をまとめて返す（REQ-DATAKEYS-007）。
func runDataKeyLifecycle(ctx context.Context, deps *bootstrap.Dependencies, cfg dataKeyLifecycleConfig, now time.Time) error {
	tenants, err := deps.Tenancy.TenantRepo.FindAll(ctx)
	if err != nil {
		return err
	}
	//nolint:contextcheck // Batch events use the bounded independent audit context.
	emit := deps.NewEmitFunc(logging.Default())
	effects := datakeys.LifecycleEffects{Emit: emit, Jobs: jobs.NewEnqueuer(deps.Jobs.Repo, deps.Tenancy.QuotaRepo, emit)}
	var failures []error
	for _, tenant := range tenants {
		if err := deps.DataKeys.RunLifecycle(ctx, effects, tenant.ID, now, cfg.cadence); err != nil {
			logging.Error(ctx, "datakeys: lifecycle failed for tenant", "error", err, "tenant_id", tenant.ID)
			failures = append(failures, fmt.Errorf("data key lifecycle for tenant %s: %w", tenant.ID, err))
		}
	}
	return errors.Join(failures...)
}

// runDataKeyReencryptionSweep enqueues the data_key_reencryption Job for
// every tenant and every registered FieldMigrator. Its
// own enqueue is dedup'd (JobHandlerIdempotency), so re-running this sweep
// on a cadence, or after a rotation's own auto-enqueue already fired, is
// always safe. It is the operator-facing entry point for the initial
// backfill of legacy plaintext rows written before this migration: a tenant
// whose secrets have all already migrated just gets a job that finds nothing
// pending and completes immediately.
//
// A tenant with legacy plaintext rows but no DataEncryptionKey bootstrapped
// yet (no MFA activity since envelope encryption was deployed) will have its enqueued Job
// fail closed with domain.ErrNoActiveDataKey rather than lose data; the next
// MFA registration or login lazily bootstraps the tenant's DEK the same way
// FieldCipher.Encrypt always has, after which a re-run of this sweep
// succeeds.
func runDataKeyReencryptionSweep(ctx context.Context, deps *bootstrap.Dependencies, now time.Time) error {
	tenants, err := deps.Tenancy.TenantRepo.FindAll(ctx)
	if err != nil {
		return err
	}
	names := deps.DataKeys.Migrators.Names()
	//nolint:contextcheck // Batch events use the bounded independent audit context.
	emit := deps.NewEmitFunc(logging.Default())
	enqueuer := jobs.NewEnqueuer(deps.Jobs.Repo, deps.Tenancy.QuotaRepo, emit)
	for _, tenant := range tenants {
		for _, name := range names {
			err := datakeys.EnqueueReencryptionJob(ctx, enqueuer, tenant.ID, name, now)
			// active_jobs の上限に達したテナントは次回の掃除で拾い直す。一つのテナントの上限で、
			// ほかのテナントの再暗号化を止めない。
			if _, exceeded := errors.AsType[*tenancydomain.QuotaExceededError](err); exceeded {
				logging.Warn(ctx, "datakeys: skipped reencryption job over the active_jobs quota", "tenant_id", tenant.ID, "migrator", name)
				continue
			}
			if err != nil {
				return fmt.Errorf("enqueue reencryption job for tenant %s migrator %s: %w", tenant.ID, name, err)
			}
		}
	}
	return nil
}

// withDependencies は、設定を検証し、依存を組み立て、name のバッチとして fn を一度実行する。
func withDependencies(ctx context.Context, name string, in launch, fn func(context.Context, *bootstrap.Dependencies) error) error {
	shared := bootstrap.LoadSharedConfig(in.loader)
	if err := in.loader.Err(); err != nil {
		return fmt.Errorf("load startup configuration: %w", err)
	}
	bootstrap.LogFeatureWarnings(ctx, shared.Features)
	return traceRun(ctx, shared.Observability, name, func(ctx context.Context) error {
		deps, err := in.assemble(ctx, shared)
		if err != nil {
			return err
		}
		defer deps.Close()
		return fn(ctx, deps)
	})
}

// traceRun は、fn の一回の実行を一つのトレースにし、終わりに残りのスパンを送る。
func traceRun(ctx context.Context, observability, name string, fn func(context.Context) error) error {
	_, stopTelemetry, err := bootstrap.StartTelemetry(ctx, observability, serviceName)
	if err != nil {
		return err
	}
	defer stopTelemetry()
	ctx, span := tracing.StartRun(ctx, "batch "+name)
	err = fn(ctx)
	span.End(err)
	return err
}

func runSigningKeyLifecycle(ctx context.Context, deps *bootstrap.Dependencies, cfg signingKeyLifecycleConfig, now time.Time) error {
	tenants, err := deps.Tenancy.TenantRepo.FindAll(ctx)
	if err != nil {
		return err
	}
	//nolint:contextcheck // Batch events use the bounded independent audit context.
	emit := deps.NewEmitFunc(logging.Default())
	for _, tenant := range tenants {
		tenantCtx := tenantports.WithTenant(ctx, tenant, "", "")
		if err := deps.SigningKeys.RunLifecycle(tenantCtx, emit, now, cfg.cadence, cfg.grace); err != nil {
			return fmt.Errorf("signing key lifecycle for tenant %s: %w", tenant.ID, err)
		}
	}
	return nil
}
