package application

import (
	"context"
	"slices"

	appdomain "github.com/ambi/idmagic/backend/application/domain"
	"github.com/ambi/idmagic/backend/application/internal/db_memory"
	"github.com/ambi/idmagic/backend/application/internal/db_postgres"
	appports "github.com/ambi/idmagic/backend/application/ports"
	postgres "github.com/ambi/idmagic/backend/shared/storage/db_postgres"
	tenancydomain "github.com/ambi/idmagic/backend/tenancy/domain"
	tenantports "github.com/ambi/idmagic/backend/tenancy/ports"
	"github.com/jackc/pgx/v5"
)

// WithMemoryMicrosoft365 はメモリ構成のアプリと RP を、各保存先の排他処理を通じて関連付ける。
func (m Module) WithMemoryMicrosoft365(
	withEntra func(context.Context, string, func([]string, string) (string, error)) (string, error),
	quota tenantports.QuotaRepository,
) Module {
	repo, repoOK := m.Repo.(*db_memory.ApplicationRepository)
	assignmentRepo, assignmentsOK := m.AssignmentRepo.(*db_memory.ApplicationAssignmentRepository)
	if !repoOK || !assignmentsOK {
		panic("application: Microsoft 365 memory registration requires memory repositories")
	}
	m.RegisterMicrosoft365 = func(ctx context.Context, app *appdomain.Application, domains []string, assignments []*appdomain.ApplicationAssignment) (string, error) {
		return withEntra(ctx, app.TenantID, func(currentDomains []string, existingID string) (string, error) {
			if len(currentDomains) == 0 || !slices.Equal(currentDomains, domains) {
				return "", appports.ErrMicrosoft365DomainsChanged
			}
			if existingID != "" {
				return existingID, nil
			}
			reservation, err := tenantports.ReserveQuota(ctx, quota, app.TenantID, tenancydomain.ResourceApplications, 1)
			if err != nil {
				return "", err
			}
			repo.CreateWithAssignments(app, assignmentRepo, assignments)
			reservation.Keep()
			return app.ID, nil
		})
	}
	return m
}

// DeleteMemoryMicrosoft365 は最後のドメインの解除にアプリの削除を加える。
func (m Module) DeleteMemoryMicrosoft365(policies appports.SignInPolicyDeleter, quota tenantports.QuotaRepository) func(context.Context, string, string) error {
	return func(ctx context.Context, tenantID, appID string) error {
		return m.Repo.DeleteWithRelated(ctx, &appdomain.Application{TenantID: tenantID, ID: appID}, appports.DeletionParticipants{
			Assignments: m.AssignmentRepo, Policy: policies, Icons: m.IconStore, Quota: quota,
		})
	}
}

// ProtocolLinkers は組み立て地点が各所有者から結ぶ、同一 Tx の結び付け操作である。
type ProtocolLinkers = db_postgres.ProtocolLinkers

// NewMemoryModule は Application が所有する保存先をメモリで作る。外向きのプロビジョニングの通知は、
// 割り当ての保存先を読む Provisioning から組み立て地点が設定する。
func NewMemoryModule() Module {
	return Module{
		Repo:           db_memory.NewApplicationRepository(),
		IconStore:      db_memory.NewApplicationIconStore(),
		AssignmentRepo: db_memory.NewApplicationAssignmentRepository(),
		OrderingRepo:   db_memory.NewApplicationOrderingRepository(),
		CategoryRepo:   db_memory.NewApplicationCategoryRepository(),
	}
}

// DeleteMicrosoft365InTx は切り戻し済みの最後のドメインを解除する Tx にアプリの削除を加える。
func DeleteMicrosoft365InTx(quotaInTx func(pgx.Tx) tenantports.QuotaRepository) func(context.Context, pgx.Tx, string, string) error {
	return func(ctx context.Context, tx pgx.Tx, tenantID, applicationID string) error {
		repo := db_postgres.ApplicationRepository{
			Pool: postgres.BindTransaction(tx), ProtocolLinkers: ProtocolLinkers{QuotaInTx: quotaInTx},
		}
		return repo.DeleteWithRelated(ctx, &appdomain.Application{TenantID: tenantID, ID: applicationID}, appports.DeletionParticipants{
			Quota: quotaInTx(tx),
		})
	}
}

// NewPostgresModule は Application が所有する保存先を PostgreSQL で作る。外向きのプロビジョニングの
// 通知は、割り当ての保存先を読む Provisioning から組み立て地点が設定する。
func NewPostgresModule(pool postgres.DB, linkers ProtocolLinkers) Module {
	repo := db_postgres.NewApplicationRepository(pool, linkers)
	return Module{
		Repo:                 repo,
		RegisterMicrosoft365: repo.RegisterMicrosoft365,
		IconStore:            &db_postgres.ApplicationIconStore{Pool: pool},
		AssignmentRepo:       &db_postgres.ApplicationAssignmentRepository{Pool: pool},
		OrderingRepo:         &db_postgres.ApplicationOrderingRepository{Pool: pool},
		CategoryRepo:         &db_postgres.ApplicationCategoryRepository{Pool: pool},
	}
}
