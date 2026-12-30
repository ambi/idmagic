package handlers_http_test

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	"github.com/ambi/idmagic/idmagic/shared/clock"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	"github.com/ambi/idmagic/idmagic/signingkeys"
	signingdomain "github.com/ambi/idmagic/idmagic/signingkeys/domain"
	signingports "github.com/ambi/idmagic/idmagic/signingkeys/ports"

	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"

	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"

	"github.com/labstack/echo/v5"
)

// /realms/{tenant_id}/jwks は当該テナントの鍵だけを返す。
//
//spec:covers REQ-SIGNINGKEYS-004, REQ-SIGNINGKEYS-017: JWKS は SET の鍵を含む公開対象の用途の鍵を、テナントごとに分けて返すこと。
func TestPerTenantJwksIsolation(t *testing.T) {
	tenants := tenantRepo(t)
	for _, id := range []string{"tenant-a", "tenant-b"} {
		if err := testing_tenant.Put(context.Background(), tenants, &tenancydomain.Tenant{
			ID: rows.ID(id), Realm: id, DisplayName: id, Status: tenancydomain.TenantStatusActive, CreatedAt: clock.Now(), UpdatedAt: clock.Now(),
		}); err != nil {
			t.Fatal(err)
		}
	}
	keyStore, err := newTenantKeyStore(t)
	if err != nil {
		t.Fatal(err)
	}
	// テナントの作成と同じ操作で、各テナントの鍵の集合を作る。
	publishedKids := func(tenantID string) map[string]bool {
		t.Helper()
		if err := (signingkeys.Module{KeyStore: keyStore}).ProvisionTenantKeys(context.Background(), tenantID, clock.Now()); err != nil {
			t.Fatal(err)
		}
		ctx := tenantports.WithTenant(context.Background(), &tenancydomain.Tenant{ID: tenantID}, "", "")
		kids := map[string]bool{}
		for _, usage := range []signingdomain.KeyUsage{signingdomain.KeyUsageSigning, signingdomain.KeyUsageOIDCSigning, signingdomain.KeyUsageIdJagSigning, signingdomain.KeyUsageSsfSigning} {
			key, err := keyStore.GetActiveKey(signingports.WithKeyUsage(ctx, usage), clock.Now())
			if err != nil {
				t.Fatal(err)
			}
			kids[key.Kid] = true
		}
		return kids
	}
	ownA, ownB := publishedKids(rows.ID("tenant-a")), publishedKids(rows.ID("tenant-b"))

	e := newSigningKeyServer(signingKeyServer{Issuer: exampleIssuer, TenantRepo: tenants, KeyStore: keyStore})

	kidsA := jwksKidSet(t, e, "/realms/tenant-a/jwks")
	if !maps.Equal(kidsA, ownA) {
		t.Fatalf("tenant-a jwks = %v, want only its own signing, OIDC, ID-JAG, and SSF kids %v", kidsA, ownA)
	}
	kidsB := jwksKidSet(t, e, "/realms/tenant-b/jwks")
	if !maps.Equal(kidsB, ownB) {
		t.Fatalf("tenant-b jwks = %v, want only its own kids %v", kidsB, ownB)
	}
	for kid := range ownB {
		if kidsA[kid] {
			t.Fatalf("tenant-a jwks leaked tenant-b kid %s", kid)
		}
	}
}

func jwksKidSet(t *testing.T, e *echo.Echo, path string) map[string]bool {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, http.NoBody)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("%s status=%d body=%s", path, rec.Code, rec.Body.String())
	}
	var body struct {
		Keys []map[string]any `json:"keys"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	kids := map[string]bool{}
	for _, k := range body.Keys {
		if kid, ok := k["kid"].(string); ok {
			kids[kid] = true
		}
	}
	return kids
}
