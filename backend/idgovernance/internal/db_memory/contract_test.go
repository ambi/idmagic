package db_memory

import (
	"context"
	"testing"
	"time"

	"github.com/ambi/idmagic/backend/idmanagement"
	userdomain "github.com/ambi/idmagic/backend/idmanagement/user/domain"
	"github.com/ambi/idmagic/backend/jobs"
	jobsports "github.com/ambi/idmagic/backend/jobs/ports"
	"github.com/ambi/idmagic/backend/shared/kernel"
	"github.com/ambi/idmagic/backend/tenancy"

	"github.com/ambi/idmagic/backend/idgovernance/internal/testing_contract"
	"github.com/ambi/idmagic/backend/shared/spec"
)

func TestPersistenceContract(t *testing.T) {
	testing_contract.Run(t, func(*testing.T) testing_contract.Fixture {
		return testing_contract.Fixture{
			Workflows: NewLifecycleWorkflowRepository(), TenantA: "tenant-a", TenantB: "tenant-b",
			WorkflowID: "workflow-1", OtherID: "workflow-2", Now: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
		}
	})
}

func TestWorkflowRunContract(t *testing.T) {
	testing_contract.RunWorkflowRuns(t, func(t *testing.T) testing_contract.WorkflowRunFixture {
		t.Helper()
		runs := NewLifecycleWorkflowRunRepository()
		jobRepo := jobs.NewJobRepository()
		queue := RunJobQueue{Runs: runs, Emit: func(spec.DomainEvent) {}, NewEnqueuer: func(emit func(spec.DomainEvent)) jobsports.Enqueuer {
			return jobs.NewEnqueuer(jobRepo, tenancy.NewMemoryModule().QuotaRepo, emit)
		}}
		return testing_contract.WorkflowRunFixture{
			Runs: runs, Jobs: queue, JobRepo: jobRepo, TenantA: "tenant-a", TenantB: "tenant-b",
			WorkflowID: "workflow-1", UserIDs: []string{newUserID(t), newUserID(t), newUserID(t)}, OtherWorkflowID: "workflow-2", Now: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
			NewID: func() string {
				id, err := spec.NewUUIDv4()
				if err != nil {
					t.Fatal(err)
				}
				return id
			},
		}
	})
}

func newUserID(t *testing.T) string {
	t.Helper()
	id, err := spec.NewUUIDv4()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestUserWorkflowCaptureContract(t *testing.T) {
	testing_contract.RunUserWorkflowCapture(t, func(t *testing.T) testing_contract.CaptureFixture {
		t.Helper()
		users := idmanagement.NewMemoryModule().UserRepo
		runs := NewLifecycleWorkflowRunRepository()
		now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
		user := &userdomain.User{ID: newUserID(t), TenantID: kernel.DefaultTenantID, PreferredUsername: "capture-user", PasswordHash: "unused", CreatedAt: now, UpdatedAt: now}
		if err := users.Save(context.Background(), user); err != nil {
			t.Fatal(err)
		}
		return testing_contract.CaptureFixture{
			Capture: &UserWorkflowCapture{Users: users, Runs: runs}, Users: users, Runs: runs, User: user,
			WorkflowID: newUserID(t), Now: now, NewID: func() string { return newUserID(t) },
		}
	})
}
