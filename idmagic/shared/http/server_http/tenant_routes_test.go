package server_http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	"github.com/ambi/idmagic/idmagic/tenancy"

	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"

	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	"github.com/ambi/idmagic/idmagic/shared/spec"

	"github.com/labstack/echo/v5"
)

type fixedAuthnResolver struct {
	sub string
}

func (r *fixedAuthnResolver) Resolve(
	context.Context,
	authdomain.Headers,
) (*authdomain.AuthenticationContext, error) {
	// 制御面の操作は直近の MFA の認証を求める (REQ-SYSTEM-033)。
	return &authdomain.AuthenticationContext{UserID: r.sub, AuthTime: time.Now().Unix(), AMR: []string{"pwd", "otp"}}, nil
}

//spec:covers EX-OAUTH2-033-01, EX-TENANCY-006-01, EX-TENANCY-010-01: realm 接頭辞付きの Discovery Metadata は、issuer と endpoint URL を同じ path 形式の正規ロケーションから組み立てる。
func TestRealmDiscoveryUsesTenantIssuer(t *testing.T) {
	t.Parallel()
	tenants := tenancy.NewPostgresModule(rows.Isolated(t)).TenantRepo
	if err := testing_tenant.Put(context.Background(), tenants, &tenancydomain.Tenant{UpdatedAt: time.Now().UTC(), ID: rows.ID("acme"), Realm: "acme", DisplayName: "Acme", Status: tenancydomain.TenantStatusActive, CreatedAt: time.Now().UTC()}); err != nil {
		t.Fatal(err)
	}
	e := echo.New()
	Register(e, Deps{Issuer: "https://idp.example", Contract: spec.CurrentRuntimeContract(), TenantRepo: tenants})

	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/realms/acme/.well-known/openid-configuration", http.NoBody))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var doc map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if got := doc["issuer"]; got != "https://idp.example/realms/acme" {
		t.Fatalf("issuer = %v", got)
	}
	if got := doc["authorization_endpoint"]; got != "https://idp.example/realms/acme/authorize" {
		t.Fatalf("authorization_endpoint = %v", got)
	}
}

//spec:covers EX-TENANCY-006-02: 無効化済みの path 形式テナントは存在を漏らさない invalid request として拒否される。
func TestBareRouteUsesDefaultAndDisabledTenantIsRejected(t *testing.T) {
	t.Parallel()
	tenants := tenancy.NewPostgresModule(rows.Isolated(t)).TenantRepo
	now := time.Now().UTC()
	for _, tenant := range []*tenancydomain.Tenant{
		{ID: tenancydomain.DefaultTenantID, Realm: tenancydomain.DefaultRealm, DisplayName: "Default", Status: tenancydomain.TenantStatusActive, CreatedAt: now, UpdatedAt: now},
		{ID: rows.ID("acme"), Realm: "acme", DisplayName: "Acme", Status: tenancydomain.TenantStatusDisabled, CreatedAt: now, UpdatedAt: now, DisabledAt: &now},
	} {
		if err := testing_tenant.Put(context.Background(), tenants, tenant); err != nil {
			t.Fatal(err)
		}
	}
	e := echo.New()
	Register(e, Deps{Issuer: "https://idp.example", Contract: spec.CurrentRuntimeContract(), TenantRepo: tenants})

	bare := httptest.NewRecorder()
	e.ServeHTTP(bare, httptest.NewRequest(http.MethodGet, "/realms/default/.well-known/openid-configuration", http.NoBody))
	if bare.Code != http.StatusOK {
		t.Fatalf("bare status = %d, body = %s", bare.Code, bare.Body.String())
	}
	var doc map[string]any
	if err := json.Unmarshal(bare.Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if got := doc["issuer"]; got != "https://idp.example/realms/default" {
		t.Fatalf("bare issuer = %v", got)
	}

	disabled := httptest.NewRecorder()
	e.ServeHTTP(disabled, httptest.NewRequest(http.MethodGet, "/realms/acme/authorize", http.NoBody))
	if disabled.Code != http.StatusBadRequest {
		t.Fatalf("disabled status = %d, body = %s", disabled.Code, disabled.Body.String())
	}
}
