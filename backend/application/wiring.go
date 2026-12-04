package application

import (
	"context"

	appdomain "github.com/ambi/idmagic/backend/application/domain"
	"github.com/ambi/idmagic/backend/application/internal/db_memory"
	"github.com/ambi/idmagic/backend/application/internal/db_postgres"
	postgres "github.com/ambi/idmagic/backend/shared/storage/db_postgres"
	tenancydomain "github.com/ambi/idmagic/backend/tenancy/domain"
	tenantports "github.com/ambi/idmagic/backend/tenancy/ports"
)

// WithMemoryMicrosoft365 は、メモリ構成のアプリ、WsFederation の Entra の連携、割り当てを作る。メモリ構成は
// 一つの確定を持たないので、連携の作成が拒否されたら使用量の予約を戻し、アプリを作らない。
func (m Module) WithMemoryMicrosoft365(
	createEntra func(ctx context.Context, tenantID, applicationID, entraTenantID string) error,
	quota tenantports.QuotaRepository,
) Module {
	repo, repoOK := m.Repo.(*db_memory.ApplicationRepository)
	assignmentRepo, assignmentsOK := m.AssignmentRepo.(*db_memory.ApplicationAssignmentRepository)
	if !repoOK || !assignmentsOK {
		panic("application: Microsoft 365 memory registration requires memory repositories")
	}
	m.RegisterMicrosoft365 = func(ctx context.Context, app *appdomain.Application, entraTenantID string, assignments []*appdomain.ApplicationAssignment) error {
		reservation, err := tenantports.ReserveQuota(ctx, quota, app.TenantID, tenancydomain.ResourceApplications, 1)
		if err != nil {
			return err
		}
		if err := createEntra(ctx, app.TenantID, app.ID, entraTenantID); err != nil {
			reservation.Release(ctx)
			return err
		}
		repo.CreateWithAssignments(app, assignmentRepo, assignments)
		reservation.Keep()
		return nil
	}
	return m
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
