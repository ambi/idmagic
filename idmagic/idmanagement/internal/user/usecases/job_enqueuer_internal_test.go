package usecases

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	pgstore "github.com/ambi/idmagic/idmagic/idmanagement/internal/testing_pgstore"
	userpg "github.com/ambi/idmagic/idmagic/idmanagement/internal/user/db_postgres"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	jobsmodule "github.com/ambi/idmagic/idmagic/jobs"
	jobsports "github.com/ambi/idmagic/idmagic/jobs/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/tenancy"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

// testJobEnqueuer は、repo へジョブを作り、上限のないクォータで数え、イベントを捨てる投入器を返す。
func testJobEnqueuer(t *testing.T, repo jobsports.JobRepository) jobsports.Enqueuer {
	t.Helper()
	return jobsmodule.NewEnqueuer(repo, tenancy.NewQuotaRepository(pgstore.DB(t)), func(spec.DomainEvent) {})
}

// testUserImportRowCommitter は、CSV の行を本番と同じトランザクションで確定し、監査とパスワードの履歴を捨てる。
func testUserImportRowCommitter(t *testing.T) userports.UserImportRowCommitter {
	t.Helper()
	return userpg.NewUserImportCommitter(pgstore.DB(t),
		func(tx pgx.Tx) tenantports.QuotaRepository { return tenancy.NewQuotaRepository(txDB{tx}) },
		pgstore.DiscardAuditInTx, func(pgx.Tx) userports.PasswordHistoryWriter { return discardPasswordHistory{} })
}

type discardPasswordHistory struct{}

func (discardPasswordHistory) Add(context.Context, string, string, time.Time) error { return nil }

// txDB は、トランザクションを DB として渡す。
type txDB struct{ pgx.Tx }

func (txDB) Ping(context.Context) error { return nil }
