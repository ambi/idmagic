package application

import (
	"github.com/ambi/idmagic/idmagic/application/internal/db_postgres"
	postgres "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
)

// ProtocolLinkers は組み立て地点が各所有者から結ぶ、同一 Tx の結び付け操作である。
type ProtocolLinkers = db_postgres.ProtocolLinkers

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
