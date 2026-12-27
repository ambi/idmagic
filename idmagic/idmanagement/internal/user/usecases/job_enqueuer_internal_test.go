package usecases

import (
	"testing"

	pgstore "github.com/ambi/idmagic/idmagic/idmanagement/internal/testing_pgstore"
	jobsmodule "github.com/ambi/idmagic/idmagic/jobs"
	jobsports "github.com/ambi/idmagic/idmagic/jobs/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/tenancy"
)

// testJobEnqueuer は、repo へジョブを作り、上限のないクォータで数え、イベントを捨てる投入器を返す。
func testJobEnqueuer(t *testing.T, repo jobsports.JobRepository) jobsports.Enqueuer {
	t.Helper()
	return jobsmodule.NewEnqueuer(repo, tenancy.NewQuotaRepository(pgstore.DB(t)), func(spec.DomainEvent) {})
}
