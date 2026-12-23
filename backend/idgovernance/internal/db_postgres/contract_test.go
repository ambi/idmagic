package db_postgres_test

import (
	"context"
	"testing"

	igdomain "github.com/ambi/idmagic/backend/idgovernance/internal/domain"
	"github.com/ambi/idmagic/backend/idmanagement"

	igpostgres "github.com/ambi/idmagic/backend/idgovernance/internal/db_postgres"
	"github.com/ambi/idmagic/backend/idgovernance/internal/testing_contract"
	"github.com/ambi/idmagic/backend/jobs"
	pgtest "github.com/ambi/idmagic/backend/shared/storage/testing_postgres"
	pgfixtures "github.com/ambi/idmagic/backend/shared/testing/fixtures_postgres"
)

func TestPersistenceContract(t *testing.T) {
	testing_contract.Run(t, func(t *testing.T) testing_contract.Fixture {
		t.Helper()
		db := pgtest.Require(t)
		tenantA := pgfixtures.SeedTenant(t, db)
		tenantB := pgfixtures.SeedTenant(t, db)
		return testing_contract.Fixture{
			Workflows: &igpostgres.LifecycleWorkflowRepository{Pool: db}, TenantA: tenantA.ID, TenantB: tenantB.ID,
			WorkflowID: pgfixtures.NewUUID(t), OtherID: pgfixtures.NewUUID(t), Now: pgfixtures.TestClock(),
		}
	})
}

func TestWorkflowRunContract(t *testing.T) {
	db := pgtest.Require(t)
	testing_contract.RunWorkflowRuns(t, func(t *testing.T) testing_contract.WorkflowRunFixture {
		t.Helper()
		tenant := pgfixtures.SeedTenant(t, db)
		now := pgfixtures.TestClock()
		workflows := &igpostgres.LifecycleWorkflowRepository{Pool: db}
		ids := make([]string, 2)
		for i := range ids {
			ids[i] = pgfixtures.NewUUID(t)
			if err := workflows.Save(context.Background(), &igdomain.LifecycleWorkflow{
				ID: ids[i], TenantID: tenant.ID, Name: "Workflow " + ids[i][:8], Status: igdomain.LifecycleWorkflowDraft,
				CurrentRevision: 1, CreatedAt: now, UpdatedAt: now,
			}); err != nil {
				t.Fatalf("seed workflow: %v", err)
			}
		}
		users := idmanagement.NewPostgresModule(db).UserRepo
		userIDs := []string{pgfixtures.SeedUser(t, users, tenant.ID).ID, pgfixtures.SeedUser(t, users, tenant.ID).ID, pgfixtures.SeedUser(t, users, tenant.ID).ID}
		return testing_contract.WorkflowRunFixture{
			Runs: &igpostgres.LifecycleWorkflowRunRepository{Pool: db}, Jobs: postgresRunJobQueue(db), JobRepo: jobs.NewPostgresModule(db).Repo, TenantA: tenant.ID, TenantB: pgfixtures.SeedTenant(t, db).ID,
			WorkflowID: ids[0], UserIDs: userIDs, OtherWorkflowID: ids[1], Now: now, NewID: func() string { return pgfixtures.NewUUID(t) },
		}
	})
}

func TestUserWorkflowCaptureContract(t *testing.T) {
	db := pgtest.Require(t)
	users := idmanagement.NewPostgresModule(db).UserRepo
	testing_contract.RunUserWorkflowCapture(t, func(t *testing.T) testing_contract.CaptureFixture {
		t.Helper()
		tenant := pgfixtures.SeedTenant(t, db)
		now := pgfixtures.TestClock()
		workflow := &igdomain.LifecycleWorkflow{ID: pgfixtures.NewUUID(t), TenantID: tenant.ID, Name: "Joiner", Status: igdomain.LifecycleWorkflowDraft, CurrentRevision: 1, CreatedAt: now, UpdatedAt: now}
		if err := (&igpostgres.LifecycleWorkflowRepository{Pool: db}).Save(context.Background(), workflow); err != nil {
			t.Fatalf("seed workflow: %v", err)
		}
		return testing_contract.CaptureFixture{
			Capture: igpostgres.NewUserWorkflowCapture(db, idmanagement.UserWriterInTx), Users: users,
			Runs: &igpostgres.LifecycleWorkflowRunRepository{Pool: db}, User: pgfixtures.SeedUser(t, users, tenant.ID),
			WorkflowID: workflow.ID, Now: now, NewID: func() string { return pgfixtures.NewUUID(t) },
		}
	})
}
