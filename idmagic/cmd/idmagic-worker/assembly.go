package main

import (
	"context"
	"time"

	"github.com/ambi/idmagic/idmagic/audit"
	"github.com/ambi/idmagic/idmagic/cmd/internal/bootstrap"
	"github.com/ambi/idmagic/idmagic/idmanagement"
	"github.com/ambi/idmagic/idmagic/jobs"
	jobsdomain "github.com/ambi/idmagic/idmagic/jobs/domain"
	"github.com/ambi/idmagic/idmagic/oauth2"
	"github.com/ambi/idmagic/idmagic/provisioning"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	"github.com/ambi/idmagic/idmagic/shared/logging"
	"github.com/ambi/idmagic/idmagic/shared/observability/tracing"
	"github.com/ambi/idmagic/idmagic/shared/security/passwords_argon2id"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/tenancy"
)

// workerSchedule は、worker の定期処理の時計と間隔である。
// RunWorker は設定と固定の間隔から作り、テストは短い間隔と進められる時計から作る。
type workerSchedule struct {
	Now                   func() time.Time
	ProvisioningDispatch  time.Duration
	LogoutDispatch        time.Duration
	ProvisioningReconcile time.Duration
	EphemeralSweep        time.Duration
	SharedSignalsDelivery time.Duration
}

func productionSchedule(cfg bootstrap.WorkerConfig) workerSchedule {
	return workerSchedule{
		Now:                   clock.Now,
		ProvisioningDispatch:  2 * time.Second,
		LogoutDispatch:        2 * time.Second,
		ProvisioningReconcile: cfg.ProvisioningReconcileInterval,
		EphemeralSweep:        cfg.EphemeralSweepInterval,
		SharedSignalsDelivery: cfg.SharedSignalsDeliveryInterval,
	}
}

// startWorker は、worker が実行するジョブのハンドラーを登録し、定期処理のループを ctx の間だけ起動する。
// RunWorker とテストが同じ組み立てを通るよう、下流への通信の生成と時計と間隔だけを引数で受ける。
func startWorker(ctx context.Context, deps *bootstrap.Dependencies, logger logging.Logger, newClient provisioning.TargetClientFactory, s workerSchedule) *jobs.HandlerRegistry {
	//nolint:contextcheck // 監査の記録は、停止中の周期でも落とさないよう要求と独立した期限を使う。
	emit := deps.NewEmitFunc(logger)
	emitErr := func(event spec.DomainEvent) error {
		emit(event)
		return nil
	}
	handlers := jobs.NewHandlerRegistry()
	handlers.Register(jobsdomain.KindNoopEcho, jobs.NoopEchoHandler)
	deps.Audit.RegisterExportHandler(handlers, audit.ExportJobDeps{Jobs: deps.Jobs.Repo, Emit: emit})
	oauth2.RegisterJobHandlers(handlers, oauth2.JobHandlerDeps{
		Notifications: deps.OAuth2.LogoutNotificationStore, TokenSigner: oauth2.NewJWTSigner("", deps.SigningKeys.KeyStore),
		BackChannelClient: oauth2.NewBackChannelLogoutClient(nil), Now: clock.Now,
	})
	deps.IdManagement.RegisterJobHandlers(handlers, idmanagement.JobHandlerDeps{
		EnqueuerInTx:        jobs.NewEnqueuerInTx,
		Jobs:                deps.Jobs.Repo,
		AttrSchemaRepo:      deps.IdManagement.AttrSchemaRepo,
		GroupAttrSchemaRepo: deps.IdManagement.GroupAttrSchemaRepo,
		UserOwnershipGuard:  deps.Sourcing.UserOwnershipGuard(),
		GroupOwnershipGuard: deps.Sourcing.GroupOwnershipGuard(),
		PasswordHasher:      passwords_argon2id.NewArgon2idPasswordHasher(),
		Emit:                emitErr,
	})
	enqueuer := jobs.NewEnqueuer(deps.Jobs.Repo, deps.Tenancy.QuotaRepo, emit)
	handlers.Register(jobsdomain.KindDataKeyReencryption, deps.DataKeys.ReencryptionHandler(enqueuer))
	// Users と Groups の両方を解決できる供給元を渡す。User だけを渡すと、Group の
	// プロビジョニングタスクは「対象が無い」として何も送らずに成功で終わる 。
	handlers.Register(provisioning.KindProvisioningTask, deps.Provisioning.TaskHandler(deps.IdManagement.UserRepo, deps.IdManagement.GroupRepo, newClient, emit, deps.Notification.Notifier))

	// 同じ Tx の捕捉は成功したが直後の投入に失敗したプロビジョニングタスクを、Jobs へ渡し直す。
	dispatch := deps.Provisioning.Dispatcher(provisioning.DispatchJobs{EnqueuerInTx: jobs.NewEnqueuerInTx, QuotasInTx: tenancy.QuotaRepositoryInTx}, emit)
	go periodic(ctx, s.ProvisioningDispatch, true, s.Now, "provisioning-dispatch", "provisioning task dispatch failed", func(ctx context.Context, now time.Time) error {
		_, err := dispatch(ctx, 100, now)
		return err
	})
	// ログアウトの失効と一緒に残した通知の、配送のジョブを投入する。投入できなかった通知は次の周期で再び試す。
	dispatchLogouts := deps.OAuth2.LogoutDispatcher(oauth2.DispatchJobs{EnqueuerInTx: jobs.NewEnqueuerInTx, QuotasInTx: tenancy.QuotaRepositoryInTx}, emit)
	go periodic(ctx, s.LogoutDispatch, true, s.Now, "logout-dispatch", "logout notification dispatch failed", func(ctx context.Context, now time.Time) error {
		_, err := dispatchLogouts(ctx, 100, now)
		return err
	})
	// イベント同期が作らなかった差分を周期ごとにプロビジョニングタスクにする (REQ-PLATFORM-003)。
	// 起動直後の大きな差分を避けるため、最初の周期を待ってから始める。
	reconcile := deps.Provisioning.Reconciler(deps.IdManagement.UserRepo, deps.Application.AssignmentRepo, emit, deps.Notification.Notifier)
	go periodic(ctx, s.ProvisioningReconcile, false, s.Now, "provisioning-reconcile", "provisioning reconciliation failed", func(ctx context.Context, now time.Time) error {
		_, err := reconcile(ctx, provisioningReconcileLimit, now)
		return err
	})
	// 揮発性ストアの期限切れ行を回収する。正しさは読み取りの expires_at の述語が保つので、失敗しても次の周期に任せる。
	go periodic(ctx, s.EphemeralSweep, true, s.Now, "ephemeral-sweep", "ephemeral sweep failed", func(ctx context.Context, now time.Time) error {
		return bootstrap.RunEphemeralSweepOnce(ctx, deps, now)
	})
	// 送信する Security Event Token の配送を、配送自身の試行回数と次の試行時刻に従って進める。
	deliver := deps.SharedSignals.DeliveryProcessor(deps.SecurityEventDeliverySources(), emitErr)
	go periodic(ctx, s.SharedSignalsDelivery, true, s.Now, "security-event-delivery", "security event delivery processing failed", func(ctx context.Context, now time.Time) error {
		_, err := deliver(ctx, now, 100)
		return err
	})
	return handlers
}

// periodic は、interval ごとに tick を呼び、ctx が終わると戻る。runFirst なら起動直後にも一度呼ぶ。
// 失敗は警告として記録し、次の周期で再び試す。一回の実行を、name のスパンを起点とする一つのトレースにする。
func periodic(ctx context.Context, interval time.Duration, runFirst bool, now func() time.Time, name, failure string, tick func(context.Context, time.Time) error) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	run := func() {
		runCtx, span := tracing.StartRun(ctx, "worker "+name)
		err := tick(runCtx, now().UTC())
		span.End(err)
		if err != nil {
			logging.Warn(runCtx, failure, "error", err)
		}
	}
	if runFirst {
		run()
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			run()
		}
	}
}

// provisioningReconcileLimit は 1 回のインクリメンタル同期で 1 接続に作るプロビジョニングタスクの上限である。
// 初回や長い停止の後の大きな差分を、一度に Jobs へ流さず周期に分ける。
const provisioningReconcileLimit = 500
