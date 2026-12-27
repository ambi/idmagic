package usecases

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	groupports "github.com/ambi/idmagic/idmagic/idmanagement/group/ports"
	grouppg "github.com/ambi/idmagic/idmagic/idmanagement/internal/group/db_postgres"
	pgstore "github.com/ambi/idmagic/idmagic/idmanagement/internal/testing_pgstore"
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

// testGroupImportRowCommitter は、CSV の行を本番と同じトランザクションで確定し、イベントと監査を捨てる。
func testGroupImportRowCommitter(t *testing.T) groupports.GroupImportRowCommitter {
	t.Helper()
	return grouppg.NewGroupImportCommitter(pgstore.DB(t),
		func(tx pgx.Tx) tenantports.QuotaRepository { return tenancy.NewQuotaRepository(txDB{tx}) },
		jobsmodule.NewEnqueuerInTx, func(spec.DomainEvent) {}, pgstore.DiscardAuditInTx)
}

// txDB は、トランザクションを DB として渡す。
type txDB struct{ pgx.Tx }

func (txDB) Ping(context.Context) error { return nil }
