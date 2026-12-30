package usecases

import (
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/oauth2/testing_oauth2"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	pgstore "github.com/ambi/idmagic/idmagic/oauth2/internal/testing_pgstore"
	"github.com/ambi/idmagic/idmagic/tenancy"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

// 期限切れは保存した状態ではなく判定なので、保存先が Granted のまま返す期限切れの同意を、
// 撤回の時刻で Granted ではないと判定する。
func seededConsentQuota(t *testing.T) (ConsentDeps, *pgstore.ConsentRepository, tenantports.QuotaRepository) {
	t.Helper()
	ctx := tenantContext(quotaTenantID)
	quotaRepo := tenancy.NewQuotaRepository(pgstore.DB(t))
	if err := quotaRepo.CheckAndIncrement(ctx, quotaTenantID, tenancydomain.ResourceConsents, 1); err != nil {
		t.Fatalf("seed usage: %v", err)
	}
	consentRepo := pgstore.NewConsentRepository(t)
	pgstore.SeedUsers(t, quotaTenantID, pgstore.ID("user-1"))
	pgstore.SeedClients(t, quotaTenantID, "client-1")
	pgstore.SeedAgents(t, quotaTenantID, pgstore.ID("user-1"), pgstore.ID("agent-1"))
	return ConsentDeps{ConsentRepo: consentRepo, QuotaRepo: quotaRepo}, consentRepo, quotaRepo
}

//spec:covers REQ-OAUTH2-032: 期限を過ぎた同意は Granted ではないので、撤回しても consents の使用量を変えない
func TestRevokeExpiredConsentKeepsConsentQuota(t *testing.T) {
	ctx := tenantContext(quotaTenantID)
	deps, consentRepo, quotaRepo := seededConsentQuota(t)
	grantedAt := time.Date(2025, 7, 5, 12, 0, 0, 0, time.UTC)
	expiresAt := grantedAt.Add(365 * 24 * time.Hour)
	if err := testing_oauth2.PutConsent(ctx, consentRepo, quotaTenantID, &oauthdomain.Consent{
		UserID: pgstore.ID("user-1"), ClientID: "client-1", Scopes: []string{"openid"},
		State: oauthdomain.ConsentGranted, GrantedAt: grantedAt, ExpiresAt: expiresAt,
	}); err != nil {
		t.Fatalf("seed consent: %v", err)
	}

	if err := RevokeConsent(ctx, deps, pgstore.ID("user-1"), pgstore.ID("user-1"), "client-1", expiresAt); err != nil {
		t.Fatal(err)
	}
	if got := consentsUsage(t, quotaRepo); got != 1 {
		t.Fatalf("consents usage after revoking an expired consent = %d, want 1", got)
	}
}

//spec:covers REQ-OAUTH2-058: 期限を過ぎた付与は Granted ではないので、撤回しても consents の使用量を変えない
func TestRevokeExpiredAgentDelegationKeepsConsentQuota(t *testing.T) {
	ctx := tenantContext(quotaTenantID)
	deps, consentRepo, quotaRepo := seededConsentQuota(t)
	grantedAt := time.Date(2025, 7, 5, 12, 0, 0, 0, time.UTC)
	expiresAt := grantedAt.Add(365 * 24 * time.Hour)
	if err := testing_oauth2.PutAgentDelegation(ctx, consentRepo, quotaTenantID, &oauthdomain.Consent{
		UserID: pgstore.ID("user-1"), AgentID: pgstore.ID("agent-1"), Scopes: []string{"documents:read"},
		State: oauthdomain.ConsentGranted, GrantedAt: grantedAt, ExpiresAt: expiresAt,
	}); err != nil {
		t.Fatalf("seed delegation: %v", err)
	}

	if err := RevokeAgentDelegation(ctx, deps, pgstore.ID("user-1"), pgstore.ID("agent-1"), expiresAt); err != nil {
		t.Fatal(err)
	}
	if got := consentsUsage(t, quotaRepo); got != 1 {
		t.Fatalf("consents usage after revoking an expired delegation = %d, want 1", got)
	}
}
