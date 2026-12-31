package oauth2

import (
	"context"
	"time"

	jobsports "github.com/ambi/idmagic/idmagic/jobs/ports"
	clientpostgres "github.com/ambi/idmagic/idmagic/oauth2/internal/client/db_postgres"
	logoutpostgres "github.com/ambi/idmagic/idmagic/oauth2/internal/logout/db_postgres"
	logoutusecases "github.com/ambi/idmagic/idmagic/oauth2/internal/logout/usecases"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	postgres "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"

	"github.com/jackc/pgx/v5"
)

// EndedSession は、ログアウトで失効したログインセッションである。
type EndedSession = logoutusecases.EndedSession

// RecordLogoutInTx は、ログアウトの失効と同じ Tx で、連携先ごとのログアウトの通知を残す。
// 通知を残せない連携先があっても Tx を続けられる状態に保ち、失効を妨げない。
func RecordLogoutInTx(ctx context.Context, tx pgx.Tx, session EndedSession) {
	logoutusecases.RecordLogoutNotifications(ctx, logoutusecases.RecordLogoutDeps{
		NewID: spec.NewUUIDv4,
		Isolate: func(ctx context.Context, run func(logoutusecases.RecordLogoutStores) error) error {
			_, err := postgres.InTransaction(ctx, postgres.BindTransaction(tx), func(savepoint pgx.Tx) (struct{}, error) {
				db := postgres.BindTransaction(savepoint)
				return struct{}{}, run(logoutusecases.RecordLogoutStores{
					ClientSessions: &logoutpostgres.ClientSessionStore{Pool: db},
					Clients:        &clientpostgres.OAuth2ClientRepository{Pool: db},
					Notifications:  &logoutpostgres.NotificationStore{Pool: db},
				})
			})
			return err
		},
	}, session)
}

// DispatchJobs は、通知への関連付けと同じトランザクションで配送のジョブを投入するために、Jobs と Tenancy から受け取る依存である。
type DispatchJobs struct {
	EnqueuerInTx func(pgx.Tx, tenantports.QuotaRepository, func(spec.DomainEvent)) jobsports.Enqueuer
	QuotasInTx   func(pgx.Tx) tenantports.QuotaRepository
}

// LogoutDispatcher は、RecordLogoutInTx が残した通知の配送のジョブを limit 件まで投入する操作を返す。
// emit は投入のイベントを受け取る。
func (m Module) LogoutDispatcher(jobs DispatchJobs, emit func(spec.DomainEvent)) func(ctx context.Context, limit int, now time.Time) (int, error) {
	if m.pool == nil || jobs.EnqueuerInTx == nil || jobs.QuotasInTx == nil || emit == nil {
		panic("oauth2: the logout dispatcher requires a database, transactional job and quota factories, and an event sink")
	}
	deps := logoutusecases.DispatchLogoutDeps{
		Notifications: m.LogoutNotificationStore,
		InTransaction: func(ctx context.Context, run func(jobsports.Enqueuer, logoutusecases.JobLinker) error) error {
			var held jobsports.HeldEvents
			_, err := postgres.InTransaction(ctx, m.pool, func(tx pgx.Tx) (struct{}, error) {
				enqueuer := jobs.EnqueuerInTx(tx, jobs.QuotasInTx(tx), held.Hold)
				return struct{}{}, run(enqueuer, &logoutpostgres.NotificationStore{Pool: postgres.BindTransaction(tx)})
			})
			held.Release(err, emit)
			return err
		},
	}
	return func(ctx context.Context, limit int, now time.Time) (int, error) {
		return logoutusecases.DispatchLogoutNotifications(ctx, deps, limit, now)
	}
}
