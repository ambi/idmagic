package usecases

import (
	"errors"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/oauth2/testing_oauth2"

	pgstore "github.com/ambi/idmagic/idmagic/oauth2/internal/testing_pgstore"
	"github.com/ambi/idmagic/idmagic/tenancy"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"

	"github.com/ambi/idmagic/idmagic/shared/spec"
)

// TestRevokeConsent_decrementsQuotaUsage is a test: revoking
// a Granted consent must free its quota slot so a subsequent re-consent at
// the same limit succeeds. Revoking an already-Revoked consent (idempotent
// re-revoke) must not double-decrement.
func TestRevokeConsent_decrementsQuotaUsage(t *testing.T) {
	ctx := tenantContext(tenancydomain.DefaultTenantID)
	consentRepo := pgstore.NewConsentRepository(t)
	pgstore.SeedUsers(t, tenancydomain.DefaultTenantID, pgstore.ID("user-1"))
	pgstore.SeedClients(t, tenancydomain.DefaultTenantID, "client-1")
	quotaRepo := tenancy.NewQuotaRepository(pgstore.DB(t))
	now := time.Date(2026, 7, 5, 12, 0, 0, 0, time.UTC)
	limit := 1
	if err := quotaRepo.SetQuota(ctx, tenancydomain.DefaultTenantID, &tenancydomain.TenantQuota{Consents: &limit}); err != nil {
		t.Fatalf("SetQuota: %v", err)
	}
	if err := quotaRepo.CheckAndIncrement(ctx, tenancydomain.DefaultTenantID, tenancydomain.ResourceConsents, 1); err != nil {
		t.Fatalf("seed usage: %v", err)
	}
	if err := testing_oauth2.PutConsent(ctx, consentRepo, tenancydomain.DefaultTenantID, &oauthdomain.Consent{
		UserID: pgstore.ID("user-1"), ClientID: "client-1", Scopes: []string{"openid"}, State: oauthdomain.ConsentGranted,
		GrantedAt: now, ExpiresAt: now.Add(365 * 24 * time.Hour),
	}); err != nil {
		t.Fatalf("seed consent: %v", err)
	}
	deps := ConsentDeps{ConsentRepo: consentRepo, QuotaRepo: quotaRepo}

	if err := RevokeConsent(ctx, deps, pgstore.ID("admin-1"), pgstore.ID("user-1"), "client-1", now); err != nil {
		t.Fatal(err)
	}
	if err := quotaRepo.CheckAndIncrement(ctx, tenancydomain.DefaultTenantID, tenancydomain.ResourceConsents, 1); err != nil {
		t.Fatalf("expected quota slot freed after revoke, got %v", err)
	}

	// 冪等な再 Revoke は二重減算しない (usage は 1 のまま = 上限に達している)。
	if err := RevokeConsent(ctx, deps, pgstore.ID("admin-1"), pgstore.ID("user-1"), "client-1", now); err != nil {
		t.Fatal(err)
	}
	if err := quotaRepo.CheckAndIncrement(ctx, tenancydomain.DefaultTenantID, tenancydomain.ResourceConsents, 1); err == nil {
		t.Fatal("expected idempotent re-revoke to not free a second quota slot")
	}
}

func TestAdminConsents(t *testing.T) {
	ctx := tenantContext(tenancydomain.DefaultTenantID)
	consentRepo := pgstore.NewConsentRepository(t)
	pgstore.SeedUsers(t, tenancydomain.DefaultTenantID, pgstore.ID("user-1"))
	pgstore.SeedClients(t, tenancydomain.DefaultTenantID, "client-1")
	var emitted []spec.DomainEvent
	emitFunc := func(e spec.DomainEvent) {
		emitted = append(emitted, e)
	}

	deps := ConsentDeps{
		ConsentRepo: consentRepo,
		Emit:        emitFunc,
	}

	now := time.Date(2026, 7, 5, 12, 0, 0, 0, time.UTC)

	t.Run("ListConsents", func(t *testing.T) {
		// 初期は空
		list, err := ListConsents(ctx, deps, "", "", 100)
		if err != nil {
			t.Fatal(err)
		}
		if len(list) != 0 {
			t.Errorf("expected empty consent list, got %d", len(list))
		}

		// 1つ保存
		consent := &oauthdomain.Consent{
			UserID:   pgstore.ID("user-1"),
			ClientID: "client-1",
			Scopes:   []string{"openid"}, State: oauthdomain.ConsentGranted, GrantedAt: now, ExpiresAt: now.Add(time.Hour),
		}
		if err := testing_oauth2.PutConsent(ctx, consentRepo, tenancydomain.DefaultTenantID, consent); err != nil {
			t.Fatal(err)
		}

		list, err = ListConsents(ctx, deps, "", "", 100)
		if err != nil {
			t.Fatal(err)
		}
		if len(list) != 1 {
			t.Fatalf("expected 1 consent, got %d", len(list))
		}
		if list[0].UserID != pgstore.ID("user-1") {
			t.Errorf("expected UserID 'user-1', got %q", list[0].UserID)
		}
	})

	t.Run("GetConsent", func(t *testing.T) {
		// 正常
		consent, err := GetConsent(ctx, deps, pgstore.ID("user-1"), "client-1")
		if err != nil {
			t.Fatal(err)
		}
		if consent.UserID != pgstore.ID("user-1") || consent.ClientID != "client-1" {
			t.Errorf("mismatched consent values: %+v", consent)
		}

		// 存在しない
		_, err = GetConsent(ctx, deps, pgstore.ID("user-none"), "client-none")
		if !errors.Is(err, ErrConsentNotFound) {
			t.Errorf("expected ErrConsentNotFound, got %v", err)
		}
	})

	t.Run("RevokeConsent", func(t *testing.T) {
		emitted = nil
		// 正常Revoke
		err := RevokeConsent(ctx, deps, pgstore.ID("admin-1"), pgstore.ID("user-1"), "client-1", now)
		if err != nil {
			t.Fatal(err)
		}

		// 状態が Revoked に変化していることの確認
		consent, err := GetConsent(ctx, deps, pgstore.ID("user-1"), "client-1")
		if err != nil {
			t.Fatal(err)
		}
		if consent.State != oauthdomain.ConsentRevoked {
			t.Errorf("expected state to be ConsentRevoked, got %v", consent.State)
		}
		if consent.RevokedAt == nil {
			t.Error("expected RevokedAt to be non-nil")
		}

		// イベントが Emit されたこと
		if len(emitted) != 1 {
			t.Fatalf("expected 1 event, got %d", len(emitted))
		}
		ev, ok := emitted[0].(*oauthdomain.ConsentRevokedEvent)
		if !ok {
			t.Fatalf("expected ConsentRevokedEvent, got %T", emitted[0])
		}
		if ev.ActorUserID != pgstore.ID("admin-1") || ev.UserID != pgstore.ID("user-1") || ev.ClientID != "client-1" {
			t.Errorf("unexpected event content: %+v", ev)
		}

		// 存在しないConsentのRevokeはErrConsentNotFoundになる
		err = RevokeConsent(ctx, deps, pgstore.ID("admin-1"), pgstore.ID("user-none"), "client-none", now)
		if !errors.Is(err, ErrConsentNotFound) {
			t.Errorf("expected ErrConsentNotFound for non-existing consent, got %v", err)
		}
	})
}
