package handlers_http_test

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ambi/idmagic/backend/signingkeys"
	signingdomain "github.com/ambi/idmagic/backend/signingkeys/domain"
	signingports "github.com/ambi/idmagic/backend/signingkeys/ports"
	"github.com/ambi/idmagic/backend/signingkeys/testing_keys"

	"github.com/ambi/idmagic/backend/tenancy"

	tenancydomain "github.com/ambi/idmagic/backend/tenancy/domain"

	httpadapter "github.com/ambi/idmagic/backend/shared/http/server_http"
	"github.com/ambi/idmagic/backend/shared/spec"
	tenantports "github.com/ambi/idmagic/backend/tenancy/ports"

	"github.com/labstack/echo/v5"
)

// SCL scenario "テナントごとに別の署名鍵で発行する" / TenantJwksIsolation 不変条件。
// /realms/{tenant_id}/jwks は当該テナントの鍵だけを返す。
func TestPerTenantJwksIsolation(t *testing.T) {
	tenants := tenancy.NewMemoryModule().TenantRepo
	for _, id := range []string{"tenant-a", "tenant-b"} {
		if err := tenants.Save(context.Background(), &tenancydomain.Tenant{
			ID: id, Realm: id, DisplayName: id, Status: tenancydomain.TenantStatusActive, CreatedAt: time.Now().UTC(),
		}); err != nil {
			t.Fatal(err)
		}
	}
	keyStore, err := testing_keys.NewDefaultTenantKeyStore()
	if err != nil {
		t.Fatal(err)
	}
	// テナントの作成と同じ操作で、各テナントの鍵の集合を作る。
	publishedKids := func(tenantID string) map[string]bool {
		t.Helper()
		if err := (signingkeys.Module{KeyStore: keyStore}).ProvisionTenantKeys(context.Background(), tenantID, time.Now().UTC()); err != nil {
			t.Fatal(err)
		}
		ctx := tenantports.WithTenant(context.Background(), &tenancydomain.Tenant{ID: tenantID}, "", "")
		kids := map[string]bool{}
		for _, usage := range []signingdomain.KeyUsage{signingdomain.KeyUsageSigning, signingdomain.KeyUsageOIDCSigning, signingdomain.KeyUsageIdJagSigning} {
			key, err := keyStore.GetActiveKey(signingports.WithKeyUsage(ctx, usage), time.Now().UTC())
			if err != nil {
				t.Fatal(err)
			}
			kids[key.Kid] = true
		}
		return kids
	}
	ownA, ownB := publishedKids("tenant-a"), publishedKids("tenant-b")

	e := echo.New()
	httpadapter.Register(e, httpadapter.Deps{
		Issuer: "https://idp.example", Contract: spec.CurrentRuntimeContract(),
		TenantRepo: tenants, KeyStore: keyStore,
	})

	kidsA := jwksKidSet(t, e, "/realms/tenant-a/jwks")
	if !maps.Equal(kidsA, ownA) {
		t.Fatalf("tenant-a jwks = %v, want only its own signing, OIDC, and ID-JAG kids %v", kidsA, ownA)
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
