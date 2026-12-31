package application

import (
	"context"

	"github.com/ambi/idmagic/idmagic/application/internal/db_postgres"
	appports "github.com/ambi/idmagic/idmagic/application/ports"
	postgres "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	"github.com/jackc/pgx/v5"
)

// ProtocolLinkers は組み立て地点が各所有者から結ぶ、同一 Tx の結び付け操作である。
type ProtocolLinkers = db_postgres.ProtocolLinkers

// Transaction は、run に渡す Application の保存先と、同じ tx に束縛した別の所有者の保存先を、
// run が成功したときだけ一つの確定で公開する。
type Transaction func(ctx context.Context, run func(tx pgx.Tx, applications appports.ApplicationRepository) error) error

// NewPostgresModule は Application が所有する保存先を PostgreSQL で作る。外向きのプロビジョニングの
// 通知は、割り当ての保存先を読む Provisioning から組み立て地点が設定する。
func NewPostgresModule(pool postgres.DB, linkers ProtocolLinkers) Module {
	repo := db_postgres.NewApplicationRepository(pool, linkers)
	return Module{
		Repo:                 repo,
		RegisterMicrosoft365: repo.RegisterMicrosoft365,
		InTransaction: func(ctx context.Context, run func(pgx.Tx, appports.ApplicationRepository) error) error {
			_, err := postgres.InTransaction(ctx, pool, func(tx pgx.Tx) (struct{}, error) {
				return struct{}{}, run(tx, db_postgres.NewApplicationRepository(postgres.BindTransaction(tx), linkers))
			})
			return err
		},
		IconStore:      &db_postgres.ApplicationIconStore{Pool: pool},
		AssignmentRepo: &db_postgres.ApplicationAssignmentRepository{Pool: pool},
		OrderingRepo:   &db_postgres.ApplicationOrderingRepository{Pool: pool},
		CategoryRepo:   &db_postgres.ApplicationCategoryRepository{Pool: pool},
	}
}
