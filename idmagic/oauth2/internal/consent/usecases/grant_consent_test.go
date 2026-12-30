package usecases

import (
	"context"
	"errors"
	"testing"
	"time"

	consentports "github.com/ambi/idmagic/idmagic/oauth2/consent/ports"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	pgstore "github.com/ambi/idmagic/idmagic/oauth2/internal/testing_pgstore"
	"github.com/ambi/idmagic/idmagic/tenancy"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

// failConsentSave は同意の保存だけを失敗させる。
type failConsentSave struct {
	consentports.ConsentRepository
}

var errConsentSave = errors.New("consent store unavailable")

func (failConsentSave) Grant(context.Context, string, *oauthdomain.Consent) error {
	return errConsentSave
}

// quotaTenantID は使用量を観測するテストのテナントである。
var quotaTenantID = pgstore.ID("acme")

func consentsUsage(t *testing.T, repo tenantports.QuotaRepository) int {
	t.Helper()
	usage, err := repo.GetUsage(context.Background(), quotaTenantID)
	if err != nil {
		t.Fatal(err)
	}
	return usage.Consents
}

//spec:covers REQ-TENANCY-050: 保存に失敗した同意の付与は consents の使用量を残さない。
func TestGrantConsentReleasesQuotaWhenSaveFails(t *testing.T) {
	tenantID := quotaTenantID
	ctx := tenantContext(tenantID)
	quotaRepo := tenancy.NewQuotaRepository(pgstore.DB(t))
	deps := ConsentDeps{
		ConsentRepo: failConsentSave{ConsentRepository: pgstore.NewConsentRepository(t)},
		QuotaRepo:   quotaRepo,
	}
	now := time.Date(2026, 11, 13, 9, 0, 0, 0, time.UTC)
	if _, err := GrantConsent(ctx, deps, tenantID, ConsentGrant{
		UserID: pgstore.ID("alice"), ClientID: "app", Scopes: []string{"openid"},
	}, now); !errors.Is(err, errConsentSave) {
		t.Fatalf("GrantConsent with a failing save = %v, want %v", err, errConsentSave)
	}
	if got := consentsUsage(t, quotaRepo); got != 0 {
		t.Fatalf("consents usage after a failed save = %d, want 0", got)
	}
}

// 保存は (テナント, 利用者, クライアント) の upsert なので、付与済みの同意の再付与は使用量を増やさず、
// 撤回済みの同意の再付与は一つ使う。
func TestGrantConsentConsumesQuotaOnlyForNewOrRevokedConsents(t *testing.T) {
	tenantID := quotaTenantID
	ctx := tenantContext(tenantID)
	quotaRepo := tenancy.NewQuotaRepository(pgstore.DB(t))
	deps := ConsentDeps{ConsentRepo: pgstore.NewConsentRepository(t), QuotaRepo: quotaRepo}
	pgstore.SeedUsers(t, tenantID, pgstore.ID("alice"))
	pgstore.SeedClients(t, tenantID, "app")
	now := time.Date(2026, 11, 13, 9, 0, 0, 0, time.UTC)
	grant := func(scopes ...string) {
		t.Helper()
		if _, err := GrantConsent(ctx, deps, tenantID, ConsentGrant{UserID: pgstore.ID("alice"), ClientID: "app", Scopes: scopes}, now); err != nil {
			t.Fatalf("GrantConsent: %v", err)
		}
	}

	grant("openid")
	grant("openid", "profile")
	if got := consentsUsage(t, quotaRepo); got != 1 {
		t.Fatalf("consents usage after re-consenting a granted consent = %d, want 1", got)
	}
	if err := RevokeConsent(ctx, deps, pgstore.ID("operator"), pgstore.ID("alice"), "app", now); err != nil {
		t.Fatalf("RevokeConsent: %v", err)
	}
	grant("openid")
	if got := consentsUsage(t, quotaRepo); got != 1 {
		t.Fatalf("consents usage after re-consenting a revoked consent = %d, want 1", got)
	}
}
