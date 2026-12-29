package usecases_test

import (
	"os"
	"testing"

	jobspg "github.com/ambi/idmagic/idmagic/jobs/internal/db_postgres"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
)

var (
	tenantA = rows.ID("tenant-a")
	tenantB = rows.ID("tenant-b")
)

func TestMain(m *testing.M) { os.Exit(pgtest.Main(m)) }

func newJobRepository(t *testing.T) *jobspg.JobRepository {
	t.Helper()
	return &jobspg.JobRepository{Pool: rows.DB(t)}
}
