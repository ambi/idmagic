package usecases_test

import (
	"context"
	"errors"
	"testing"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	"github.com/ambi/idmagic/idmagic/idmanagement"

	agentdomain "github.com/ambi/idmagic/idmagic/idmanagement/agent/domain"
	agentports "github.com/ambi/idmagic/idmagic/idmanagement/agent/ports"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	"github.com/ambi/idmagic/idmagic/workloadidentity/internal/db_postgres"
	workloadusecases "github.com/ambi/idmagic/idmagic/workloadidentity/internal/usecases"
)

func newAdminBindingDeps(t *testing.T) workloadusecases.AdminAgentWorkloadBindingDeps {
	t.Helper()
	// 各テナントに置く Agent の所有者の利用者を先に置く。
	users := idmanagement.NewPostgresModule(rows.Isolated(t)).UserRepo
	for _, tenant := range []string{rows.ID("tenant-a"), rows.ID("tenant-b")} {
		if err := testing_put.User(t.Context(), users, &userdomain.User{ID: rows.ID("owner-" + tenant), TenantID: tenant, PreferredUsername: "owner-" + tenant, CreatedAt: clock.Now(), UpdatedAt: clock.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	return workloadusecases.AdminAgentWorkloadBindingDeps{
		TrustBundleRepo: &db_postgres.WorkloadTrustBundleRepository{Pool: rows.Isolated(t)},
		BindingRepo:     &db_postgres.AgentWorkloadBindingRepository{Pool: rows.Isolated(t)},
		AgentRepo:       idmanagement.NewPostgresModule(rows.Isolated(t)).AgentRepo,
	}
}

func seedActiveAgent(ctx context.Context, t *testing.T, repo agentports.AgentRepository, tenantID string) string {
	t.Helper()
	id, err := agentdomain.NewAgentID()
	if err != nil {
		t.Fatal(err)
	}
	agent := &agentdomain.Agent{
		ID: id, TenantID: tenantID, Name: id, Kind: idmdomain.AgentKindAutonomous,
		OwnerUserID: rows.ID("owner-" + tenantID), Status: idmdomain.AgentStatusActive,
		CreatedAt: clock.Now(), UpdatedAt: clock.Now(),
	}
	if err := repo.Create(ctx, agent); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestCreateAgentWorkloadBinding(t *testing.T) {
	deps := newAdminBindingDeps(t)
	ctx := withTenant(rows.ID("tenant-a"))
	now := clock.Now()
	bundle, err := workloadusecases.RegisterWorkloadTrustBundle(ctx, deps.AdminWorkloadIdentityDeps, validRegisterInput(), now)
	if err != nil {
		t.Fatalf("RegisterWorkloadTrustBundle: %v", err)
	}
	agentID := seedActiveAgent(ctx, t, deps.AgentRepo, rows.ID("tenant-a"))

	binding, err := workloadusecases.CreateAgentWorkloadBinding(ctx, deps, bundle.ID, workloadusecases.CreateAgentWorkloadBindingInput{
		SubjectPattern: "spiffe://example.org/ns/prod/sa/*", AgentID: agentID,
	}, now)
	if err != nil {
		t.Fatalf("CreateAgentWorkloadBinding: %v", err)
	}
	if binding.Status != "enabled" {
		t.Fatalf("Status = %q, want enabled", binding.Status)
	}

	t.Run("rejects duplicate subject_pattern in the same bundle", func(t *testing.T) {
		_, err := workloadusecases.CreateAgentWorkloadBinding(ctx, deps, bundle.ID, workloadusecases.CreateAgentWorkloadBindingInput{
			SubjectPattern: "spiffe://example.org/ns/prod/sa/*", AgentID: agentID,
		}, now)
		if !errors.Is(err, workloadusecases.ErrBindingSubjectPatternExists) {
			t.Fatalf("err = %v, want ErrBindingSubjectPatternExists", err)
		}
	})

	//spec:covers EX-WORKLOADIDENTITY-009-01: 他テナントに属する Agent を指す関連付けは拒否され、
	// 関連付けは作成されない。拒否応答と、拒否が防いだ効果（信頼設定配下に関連付けが
	// 1 件も増えていないこと）の双方を固定する。
	//
	// 理由が ErrBindingAgentNotFound であること自体が、他テナントの Agent を見つけたうえで
	// 弾いたのではなく、探索範囲に入っていないことを示す。素通りすれば、自テナントの信頼設定に
	// 他テナントの Agent を繋げられ、テナント境界を越えた資格情報の発行経路ができる。
	t.Run("rejects agent from another tenant", func(t *testing.T) {
		otherAgentID := seedActiveAgent(ctx, t, deps.AgentRepo, rows.ID("tenant-b"))
		before, err := deps.BindingRepo.ListByTrustBundle(ctx, rows.ID("tenant-a"), bundle.ID)
		if err != nil {
			t.Fatal(err)
		}
		_, err = workloadusecases.CreateAgentWorkloadBinding(ctx, deps, bundle.ID, workloadusecases.CreateAgentWorkloadBindingInput{
			SubjectPattern: "spiffe://example.org/ns/prod/sa/other-*", AgentID: otherAgentID,
		}, now)
		if !errors.Is(err, workloadusecases.ErrBindingAgentNotFound) {
			t.Fatalf("err = %v, want ErrBindingAgentNotFound", err)
		}
		after, err := deps.BindingRepo.ListByTrustBundle(ctx, rows.ID("tenant-a"), bundle.ID)
		if err != nil {
			t.Fatal(err)
		}
		if len(after) != len(before) {
			t.Fatalf("拒否されたのに関連付けが増えた: %d -> %d", len(before), len(after))
		}
	})

	t.Run("rejects unknown trust bundle", func(t *testing.T) {
		_, err := workloadusecases.CreateAgentWorkloadBinding(ctx, deps, "missing-bundle", workloadusecases.CreateAgentWorkloadBindingInput{
			SubjectPattern: "spiffe://example.org/ns/prod/sa/x", AgentID: agentID,
		}, now)
		if !errors.Is(err, workloadusecases.ErrTrustBundleNotFound) {
			t.Fatalf("err = %v, want ErrTrustBundleNotFound", err)
		}
	})
}

func TestAgentWorkloadBindingDisableEnableDeleteLifecycle(t *testing.T) {
	deps := newAdminBindingDeps(t)
	ctx := withTenant(rows.ID("tenant-a"))
	now := clock.Now()
	bundle, err := workloadusecases.RegisterWorkloadTrustBundle(ctx, deps.AdminWorkloadIdentityDeps, validRegisterInput(), now)
	if err != nil {
		t.Fatalf("RegisterWorkloadTrustBundle: %v", err)
	}
	agentID := seedActiveAgent(ctx, t, deps.AgentRepo, rows.ID("tenant-a"))
	binding, err := workloadusecases.CreateAgentWorkloadBinding(ctx, deps, bundle.ID, workloadusecases.CreateAgentWorkloadBindingInput{
		SubjectPattern: "spiffe://example.org/ns/prod/sa/*", AgentID: agentID,
	}, now)
	if err != nil {
		t.Fatalf("CreateAgentWorkloadBinding: %v", err)
	}

	disabled, err := workloadusecases.DisableAgentWorkloadBinding(ctx, deps, binding.ID, now)
	if err != nil {
		t.Fatalf("DisableAgentWorkloadBinding: %v", err)
	}
	if disabled.IsEnabled() {
		t.Fatal("expected binding to be disabled")
	}

	enabled, err := workloadusecases.EnableAgentWorkloadBinding(ctx, deps, binding.ID, now)
	if err != nil {
		t.Fatalf("EnableAgentWorkloadBinding: %v", err)
	}
	if !enabled.IsEnabled() {
		t.Fatal("expected binding to be enabled again")
	}

	if err := workloadusecases.DeleteAgentWorkloadBinding(ctx, deps, binding.ID, now); err != nil {
		t.Fatalf("DeleteAgentWorkloadBinding: %v", err)
	}
	gone, err := deps.BindingRepo.FindByID(ctx, rows.ID("tenant-a"), binding.ID)
	if err != nil {
		t.Fatalf("FindByID: %v", err)
	}
	if gone != nil {
		t.Fatal("expected binding to be gone after delete")
	}
}
