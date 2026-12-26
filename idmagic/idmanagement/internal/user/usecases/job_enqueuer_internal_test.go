package usecases

import (
	jobsmodule "github.com/ambi/idmagic/idmagic/jobs"
	jobsports "github.com/ambi/idmagic/idmagic/jobs/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/tenancy"
)

// testJobEnqueuer は、repo へジョブを作り、上限のないクォータで数え、イベントを捨てる投入器を返す。
func testJobEnqueuer(repo jobsports.JobRepository) jobsports.Enqueuer {
	return jobsmodule.NewEnqueuer(repo, tenancy.NewMemoryModule().QuotaRepo, func(spec.DomainEvent) {})
}
