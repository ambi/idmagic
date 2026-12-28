package usecases

// Tests for the scenario "Hard Quota を超過したリソース
// 作成は拒否される" (docs/modules/tenancy/), applied to active_sessions.

import (
	"context"
	"errors"
	"testing"
	"time"

	pgstore "github.com/ambi/idmagic/idmagic/authentication/internal/testing_pgstore"

	"github.com/ambi/idmagic/idmagic/tenancy"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"
)

func TestSessionManagerCreate_rejectsWhenHardQuotaExceeded(t *testing.T) {
	ctx := testing_tenant.Default(context.Background())
	now := time.Date(2026, 7, 15, 9, 0, 0, 0, time.UTC)
	store := newSessionStore(t)
	quotaRepo := tenancy.NewQuotaRepository(pgstore.DB(t))
	limit := 1
	if err := quotaRepo.SetQuota(ctx, tenancydomain.DefaultTenantID, &tenancydomain.TenantQuota{ActiveSessions: &limit}); err != nil {
		t.Fatalf("SetQuota: %v", err)
	}
	manager := NewSessionManager(store)
	manager.Now = func() time.Time { return now }
	manager.QuotaRepo = quotaRepo

	if _, err := manager.Create(ctx, pgstore.ID("user-1"), []string{"pwd"}, now); err != nil {
		t.Fatalf("first Create: %v", err)
	}
	_, err := manager.Create(ctx, pgstore.ID("user-2"), []string{"pwd"}, now)
	var qErr *tenancydomain.QuotaExceededError
	if !errors.As(err, &qErr) {
		t.Fatalf("expected *domain.QuotaExceededError, got %v", err)
	}
	if qErr.Resource != tenancydomain.ResourceActiveSessions {
		t.Fatalf("unexpected resource: %s", qErr.Resource)
	}
}

func TestRevokeOwnSession_decrementsQuotaUsage(t *testing.T) {
	ctx := testing_tenant.Default(context.Background())
	now := time.Date(2026, 7, 15, 9, 0, 0, 0, time.UTC)
	store := newSessionStore(t)
	quotaRepo := tenancy.NewQuotaRepository(pgstore.DB(t))
	limit := 1
	if err := quotaRepo.SetQuota(ctx, tenancydomain.DefaultTenantID, &tenancydomain.TenantQuota{ActiveSessions: &limit}); err != nil {
		t.Fatalf("SetQuota: %v", err)
	}
	manager := NewSessionManager(store)
	manager.Now = func() time.Time { return now }
	manager.QuotaRepo = quotaRepo

	created, err := manager.Create(ctx, pgstore.ID("user-1"), []string{"pwd"}, now)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	deps := SessionDeps{Store: store, QuotaRepo: quotaRepo}
	if err := RevokeOwnSession(ctx, deps, pgstore.ID("user-1"), created.SessionID, now); err != nil {
		t.Fatalf("RevokeOwnSession: %v", err)
	}
	if _, err := manager.Create(ctx, pgstore.ID("user-2"), []string{"pwd"}, now); err != nil {
		t.Fatalf("expected create to succeed after revoke freed quota, got %v", err)
	}

	// 冪等な再 Revoke は二重減算しない。
	if err := RevokeOwnSession(ctx, deps, pgstore.ID("user-1"), created.SessionID, now); err != nil {
		t.Fatalf("idempotent re-revoke: %v", err)
	}
	if _, err := manager.Create(ctx, pgstore.ID("user-3"), []string{"pwd"}, now); err == nil {
		t.Fatal("expected idempotent re-revoke to not free a second quota slot")
	}
}
