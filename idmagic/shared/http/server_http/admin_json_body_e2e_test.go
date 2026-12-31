package server_http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/authentication"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	"github.com/ambi/idmagic/idmagic/idmanagement"

	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	"github.com/ambi/idmagic/idmagic/saml"

	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/tenancy"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
	"github.com/ambi/idmagic/idmagic/wsfederation"
	wsfedports "github.com/ambi/idmagic/idmagic/wsfederation/ports"

	"github.com/labstack/echo/v5"
)

const (
	adminJSONBodyIssuer       = "https://idp.example"
	adminJSONBodyTargetTenant = "7a1d6c52-3b0e-4f19-9a51-0d5e2b7c9a34"
	// adminJSONBodyEntraApplication は、本文の上限で拒む要求のパスに置くだけのアプリの ID である。
	adminJSONBodyEntraApplication = "3f6e3d0a-5b1c-4c8e-9a2d-7e5f6a1b2c3d"
	adminJSONBodySeededUsers      = 100
)

type adminJSONBodyFixture struct {
	e        *echo.Echo
	samlSPs  saml.ServiceProviderRepository
	wsfedRPs wsfedports.WsFedRelyingPartyRepository
	quotas   tenantports.QuotaRepository
}

func newAdminJSONBodyFixture(t *testing.T) *adminJSONBodyFixture {
	t.Helper()
	now := time.Date(2026, 9, 21, 0, 0, 0, 0, time.UTC)

	tenants := tenancy.NewPostgresModule(rows.Isolated(t)).TenantRepo
	for _, tenant := range []*tenancydomain.Tenant{
		{
			ID: tenancydomain.DefaultTenantID, Realm: tenancydomain.DefaultRealm, DisplayName: "Default",
			Status: tenancydomain.TenantStatusActive, CreatedAt: now, UpdatedAt: now,
		},
		{
			ID: adminJSONBodyTargetTenant, Realm: "acme", DisplayName: "Acme",
			Status: tenancydomain.TenantStatusActive, CreatedAt: now, UpdatedAt: now,
		},
	} {
		if err := testing_tenant.Put(context.Background(), tenants, tenant); err != nil {
			t.Fatal(err)
		}
	}

	objectGUID := "6f9619ff-8b86-d011-b42d-00c04fc964ff"
	users := idmanagement.NewPostgresModule(rows.Isolated(t)).UserRepo
	mustSave(t, testing_put.User(context.Background(), users, &userdomain.User{
		ID: rows.ID("ops"), TenantID: tenancydomain.DefaultTenantID, PreferredUsername: "ops@example.test",
		Roles: []string{"admin", "system_admin"}, CreatedAt: now, UpdatedAt: now,
		Attributes: map[string]userdomain.AttributeValue{
			"object_guid": {Type: idmdomain.AttributeTypeString, String: &objectGUID},
		},
	}))

	samlSPs := samlRepository(rows.Isolated(t))
	wsfedModule := wsfederation.NewPostgresModule(rows.Isolated(t))
	wsfedRPs := wsfedModule.RPRepo
	quotas := tenancy.NewPostgresModule(rows.Isolated(t)).QuotaRepo
	seededUsers := adminJSONBodySeededUsers
	if err := quotas.SetQuota(context.Background(), adminJSONBodyTargetTenant, &tenancydomain.TenantQuota{Users: &seededUsers}); err != nil {
		t.Fatal(err)
	}

	e := echo.New()
	Register(e, Deps{
		Issuer:         adminJSONBodyIssuer,
		Contract:       spec.CurrentRuntimeContract(),
		TenantRepo:     tenants,
		Tenancy:        tenancy.Module{TenantRepo: tenants, QuotaRepo: quotas, NewTenantCreator: tenancy.TenantCreatorOn(rows.Isolated(t))},
		UserRepo:       users,
		Authentication: authentication.Module{AuthnResolver: &fixedAuthnResolver{sub: rows.ID("ops")}},
		Saml:           saml.Module{SPRepo: samlSPs, ProfileRepo: samlSPs},
		WsFederation:   wsfedModule,
	})
	return &adminJSONBodyFixture{e: e, samlSPs: samlSPs, wsfedRPs: wsfedRPs, quotas: quotas}
}

func (f *adminJSONBodyFixture) putOversizedJSON(path, validJSON string) *httptest.ResponseRecorder {
	const maxBodyBytes = 64 << 10
	body := validJSON + strings.Repeat(" ", maxBodyBytes-len(validJSON)+1)
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	if strings.Contains(path, "/quota") {
		req.Method = http.MethodPut
	}
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	req.Header.Set("Origin", adminJSONBodyIssuer)
	req.AddCookie(&http.Cookie{Name: "__Secure-" + support.CSRFCookie, Value: "csrf"})
	req.Header.Set(support.CSRFHeader, "csrf")
	rec := httptest.NewRecorder()
	f.e.ServeHTTP(rec, req)
	return rec
}

//spec:covers REQ-PLATFORM-005, EX-PLATFORM-005-02: 4 つの管理 API は 64 KiB を超える JSON 本文を拒否し、保存状態を変えない。
func TestE2EAdminJSONBodiesRejectOversizedRequests_REQ_PLATFORM_005(t *testing.T) {
	t.Parallel()
	const claimPolicy = `"claim_policy":{"name_id":{"format":"urn:oasis:names:tc:SAML:2.0:nameid-format:persistent","source_attribute":"user_id"}}`
	tests := []struct {
		name, path, body string
		assertUnchanged  func(*testing.T, *adminJSONBodyFixture)
	}{
		{
			name: "SAML service provider", path: "/realms/default/api/admin/v1/saml/service-providers",
			body: `{"entity_id":"https://sp.example.test","acs_urls":["https://sp.example.test/acs"],` + claimPolicy + `}`,
			assertUnchanged: func(t *testing.T, f *adminJSONBodyFixture) {
				t.Helper()
				providers, err := f.samlSPs.ListAll(t.Context(), tenancydomain.DefaultTenantID)
				if err != nil || len(providers) != 0 {
					t.Fatalf("stored SAML service providers=%d err=%v, want none", len(providers), err)
				}
			},
		},
		{
			name: "WS-Federation relying party", path: "/realms/default/api/admin/v1/wsfed/relying-parties",
			body: `{"wtrealm":"urn:rp:oversized","reply_urls":["https://rp.example.test/acs"],` + claimPolicy + `}`,
			assertUnchanged: func(t *testing.T, f *adminJSONBodyFixture) {
				t.Helper()
				parties, err := f.wsfedRPs.ListAll(t.Context(), tenancydomain.DefaultTenantID)
				if err != nil || len(parties) != 0 {
					t.Fatalf("stored WS-Federation relying parties=%d err=%v, want none", len(parties), err)
				}
			},
		},
		{
			name: "Entra federation", path: "/realms/default/api/admin/v1/wsfed/entra-federations/" + adminJSONBodyEntraApplication + "/domains",
			body: `{"domain":"contoso.example","source_anchor_attribute":"object_guid"}`,
			assertUnchanged: func(t *testing.T, f *adminJSONBodyFixture) {
				t.Helper()
				parties, err := f.wsfedRPs.ListAll(t.Context(), tenancydomain.DefaultTenantID)
				if err != nil || len(parties) != 0 {
					t.Fatalf("stored WS-Federation relying parties=%d err=%v, want none", len(parties), err)
				}
			},
		},
		{
			name: "tenant quota", path: "/realms/default/api/admin/v1/tenants/acme/quota",
			body: `{"users":20000}`,
			assertUnchanged: func(t *testing.T, f *adminJSONBodyFixture) {
				t.Helper()
				quota, err := f.quotas.GetQuota(t.Context(), adminJSONBodyTargetTenant)
				if err != nil || quota == nil || quota.Users == nil || *quota.Users != adminJSONBodySeededUsers {
					t.Fatalf("stored quota=%+v err=%v, want users=%d", quota, err, adminJSONBodySeededUsers)
				}
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			fixture := newAdminJSONBodyFixture(t)
			rec := fixture.putOversizedJSON(test.path, test.body)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status=%d body=%s, want 400", rec.Code, rec.Body.String())
			}
			test.assertUnchanged(t, fixture)
		})
	}
}
