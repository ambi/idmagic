package handlers_http

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"

	"github.com/labstack/echo/v5"
)

func TestNormalizeHost(t *testing.T) {
	cases := []struct{ in, want string }{
		{"Acme.Example.COM", "acme.example.com"},
		{"acme.example.com:443", "acme.example.com"},
		{"  acme.example.com. ", "acme.example.com"},
		{"[::1]:8080", "::1"},
		{"[::1]", "::1"},
	}
	for _, tc := range cases {
		if got := normalizeHost(tc.in); got != tc.want {
			t.Errorf("normalizeHost(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestHostRealm(t *testing.T) {
	d := TenantResolver{TenantBaseDomain: "idmagic.test"}

	t.Run("empty base domain disables host resolution", func(t *testing.T) {
		empty := TenantResolver{}
		if _, ok := empty.hostRealm("acme.idmagic.test"); ok {
			t.Fatal("expected host resolution disabled with empty TenantBaseDomain")
		}
	})

	t.Run("matches a single-label realm", func(t *testing.T) {
		realm, ok := d.hostRealm("acme.idmagic.test:443")
		if !ok || realm != "acme" {
			t.Fatalf("hostRealm = %q, %v", realm, ok)
		}
	})

	t.Run("rejects a host outside the base domain", func(t *testing.T) {
		if _, ok := d.hostRealm("acme.other.test"); ok {
			t.Fatal("expected no match for a foreign base domain")
		}
	})

	t.Run("rejects the bare base domain with no label", func(t *testing.T) {
		if _, ok := d.hostRealm("idmagic.test"); ok {
			t.Fatal("expected no match for the bare base domain")
		}
	})

	t.Run("rejects a multi-label host to prevent realm spoofing", func(t *testing.T) {
		if _, ok := d.hostRealm("evil.acme.idmagic.test"); ok {
			t.Fatal("expected multi-label host to be rejected")
		}
	})
}

func newTenantMiddlewareContext(target string) (*echo.Context, *httptest.ResponseRecorder) {
	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, target, http.NoBody)
	rec := httptest.NewRecorder()
	return e.NewContext(req, rec), rec
}

func TestResolveHostTenantDenyByDefault(t *testing.T) {
	d := TenantResolver{TenantBaseDomain: "idmagic.test"}
	called := false
	next := func(*echo.Context) error { called = true; return nil }

	c, rec := newTenantMiddlewareContext("http://unrelated.example/anything")
	if err := d.ResolveHostTenant(next)(c); err != nil {
		t.Fatal(err)
	}
	if called {
		t.Fatal("next must not run when the host does not resolve to a tenant")
	}
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status=%d", rec.Code)
	}
}

func TestResolveHostTenantEntersSubdomainTenant(t *testing.T) {
	tenants := tenantsByID{}
	tenant := &tenancydomain.Tenant{
		ID: "tenant-acme", Realm: "acme", Status: tenancydomain.TenantStatusActive,
		EndpointStyle: tenancydomain.TenantEndpointStyleSubdomain,
	}
	if err := tenants.Save(t.Context(), tenant); err != nil {
		t.Fatal(err)
	}
	d := TenantResolver{TenantBaseDomain: "idmagic.test", TenantRepo: tenants, Issuer: "https://idmagic.test"}

	var seenTenantID string
	next := func(c *echo.Context) error {
		seenTenantID = tenantports.TenantID(c.Request().Context())
		return nil
	}
	c, rec := newTenantMiddlewareContext("http://acme.idmagic.test/anything")
	if err := d.ResolveHostTenant(next)(c); err != nil {
		t.Fatal(err)
	}
	if seenTenantID != "tenant-acme" {
		t.Fatalf("seenTenantID=%q", seenTenantID)
	}
	if rec.Header().Get("Vary") != "Host" {
		t.Fatalf("Vary header = %q, want Host", rec.Header().Get("Vary"))
	}
}

func TestResolveHostTenantRejectsPathStyleTenant(t *testing.T) {
	// A tenant registered as path-style must not resolve through the host route,
	// even if its realm happens to match a subdomain label.
	tenants := tenantsByID{}
	if err := tenants.Save(t.Context(), &tenancydomain.Tenant{
		ID: "tenant-acme", Realm: "acme", Status: tenancydomain.TenantStatusActive,
		EndpointStyle: tenancydomain.TenantEndpointStylePath,
	}); err != nil {
		t.Fatal(err)
	}
	d := TenantResolver{TenantBaseDomain: "idmagic.test", TenantRepo: tenants}
	c, rec := newTenantMiddlewareContext("http://acme.idmagic.test/anything")
	if err := d.ResolveHostTenant(func(*echo.Context) error { return nil })(c); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status=%d, want 404 for a path-style tenant reached via host", rec.Code)
	}
}

func TestResolveHostTenantRejectsDisabledTenant(t *testing.T) {
	tenants := tenantsByID{}
	if err := tenants.Save(t.Context(), &tenancydomain.Tenant{
		ID: "tenant-acme", Realm: "acme", Status: tenancydomain.TenantStatusDisabled,
		EndpointStyle: tenancydomain.TenantEndpointStyleSubdomain,
	}); err != nil {
		t.Fatal(err)
	}
	d := TenantResolver{TenantBaseDomain: "idmagic.test", TenantRepo: tenants}
	c, rec := newTenantMiddlewareContext("http://acme.idmagic.test/anything")
	if err := d.ResolveHostTenant(func(*echo.Context) error { return nil })(c); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d, want 400 for a disabled tenant", rec.Code)
	}
}

func TestResolvePathTenantRejectsHostResolvableOrigin(t *testing.T) {
	// A subdomain tenant's own origin must not also accept a path-prefixed
	// escape into a different tenant (cross-tenant cookie boundary).
	d := TenantResolver{TenantBaseDomain: "idmagic.test"}
	c, rec := newTenantMiddlewareContext("http://acme.idmagic.test/realms/other/anything")
	c.SetPathValues(echo.PathValues{{Name: "tenant_id", Value: "other"}})
	if err := d.ResolvePathTenant(func(*echo.Context) error { return nil })(c); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status=%d, want 404", rec.Code)
	}
}

func TestResolvePathTenantEntersPathStyleTenant(t *testing.T) {
	tenants := tenantsByID{}
	if err := tenants.Save(t.Context(), &tenancydomain.Tenant{
		ID: "tenant-acme", Realm: "acme", Status: tenancydomain.TenantStatusActive,
		EndpointStyle: tenancydomain.TenantEndpointStylePath,
	}); err != nil {
		t.Fatal(err)
	}
	d := TenantResolver{TenantRepo: tenants, Issuer: "https://idp.test"}
	c, _ := newTenantMiddlewareContext("http://idp.test/realms/acme/anything")
	c.SetPathValues(echo.PathValues{{Name: "tenant_id", Value: "acme"}})
	var seenTenantID string
	next := func(c *echo.Context) error { seenTenantID = tenantports.TenantID(c.Request().Context()); return nil }
	if err := d.ResolvePathTenant(next)(c); err != nil {
		t.Fatal(err)
	}
	if seenTenantID != "tenant-acme" {
		t.Fatalf("seenTenantID=%q", seenTenantID)
	}
}

func TestResolveDefaultRealmTenantWithoutRepoUsesBuiltinDefault(t *testing.T) {
	d := TenantResolver{Issuer: "https://idp.test"}
	c, _ := newTenantMiddlewareContext("http://idp.test/realms/default/anything")
	var seenTenantID string
	next := func(c *echo.Context) error { seenTenantID = tenantports.TenantID(c.Request().Context()); return nil }
	if err := d.ResolveDefaultRealmTenant(next)(c); err != nil {
		t.Fatal(err)
	}
	if seenTenantID != tenancydomain.DefaultTenantID {
		t.Fatalf("seenTenantID=%q, want default tenant", seenTenantID)
	}
}

func TestResolveDefaultRealmTenantRejectsHostResolvableOrigin(t *testing.T) {
	d := TenantResolver{TenantBaseDomain: "idmagic.test"}
	c, rec := newTenantMiddlewareContext("http://acme.idmagic.test/realms/default/anything")
	if err := d.ResolveDefaultRealmTenant(func(*echo.Context) error { return nil })(c); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status=%d, want 404", rec.Code)
	}
}

func TestResolveTenantWithNilRepoRejectsNonDefaultRealm(t *testing.T) {
	d := TenantResolver{}
	c, rec := newTenantMiddlewareContext("http://idp.test/realms/acme/anything")
	c.SetPathValues(echo.PathValues{{Name: "tenant_id", Value: "acme"}})
	if err := d.ResolvePathTenant(func(*echo.Context) error { return nil })(c); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status=%d, want 404 for a non-default realm with no TenantRepo", rec.Code)
	}
}

func TestResolveTenantPropagatesRepoError(t *testing.T) {
	d := TenantResolver{TenantRepo: erroringTenantRepo{}}
	c, _ := newTenantMiddlewareContext("http://idp.test/realms/acme/anything")
	c.SetPathValues(echo.PathValues{{Name: "tenant_id", Value: "acme"}})
	err := d.ResolvePathTenant(func(*echo.Context) error { return nil })(c)
	if err == nil {
		t.Fatal("expected the repository error to propagate")
	}
}

func TestCanonicalLocationPathStyle(t *testing.T) {
	d := TenantResolver{Issuer: "https://idp.test"}
	tenant := &tenancydomain.Tenant{Realm: "acme", EndpointStyle: tenancydomain.TenantEndpointStylePath}
	issuer, prefix := d.CanonicalLocation(tenant)
	if issuer != "https://idp.test/realms/acme" || prefix != "/realms/acme" {
		t.Fatalf("issuer=%q prefix=%q", issuer, prefix)
	}
}

func TestCanonicalLocationSubdomainStyle(t *testing.T) {
	cases := []struct {
		name       string
		issuer     string
		wantIssuer string
	}{
		{"https issuer", "https://idmagic.test", "https://acme.idmagic.test"},
		{"http issuer preserves scheme and port", "http://localhost:5173", "http://acme.idmagic.test:5173"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := TenantResolver{Issuer: tc.issuer, TenantBaseDomain: "idmagic.test"}
			tenant := &tenancydomain.Tenant{Realm: "acme", EndpointStyle: tenancydomain.TenantEndpointStyleSubdomain}
			issuer, prefix := d.CanonicalLocation(tenant)
			if issuer != tc.wantIssuer || prefix != "" {
				t.Fatalf("issuer=%q prefix=%q, want issuer=%q prefix=empty", issuer, prefix, tc.wantIssuer)
			}
		})
	}
}

// tenantsByID は、保存したテナントを ID で保持し realm で引く TenantRepository である。
// support_http を import する Tenancy の保存先を、このパッケージのテストから使えないので置く。
type tenantsByID map[string]tenancydomain.Tenant

func (r tenantsByID) FindByID(_ context.Context, id string) (*tenancydomain.Tenant, error) {
	if tenant, ok := r[id]; ok {
		return &tenant, nil
	}
	return nil, nil //nolint:nilnil // TenantRepository の契約では、見つからないテナントを nil で返す。
}

func (r tenantsByID) FindByRealm(_ context.Context, realm string) (*tenancydomain.Tenant, error) {
	for _, tenant := range r {
		if tenant.Realm == realm {
			return &tenant, nil
		}
	}
	return nil, nil //nolint:nilnil // TenantRepository の契約では、見つからないテナントを nil で返す。
}

func (r tenantsByID) FindAll(context.Context) ([]*tenancydomain.Tenant, error) {
	out := make([]*tenancydomain.Tenant, 0, len(r))
	for _, tenant := range r {
		out = append(out, &tenant)
	}
	return out, nil
}

func (r tenantsByID) ListPage(ctx context.Context, page tenantports.TenantPage) ([]*tenancydomain.Tenant, error) {
	all, err := r.FindAll(ctx)
	tenantports.SortTenantsByID(all)
	return tenantports.PageTenants(all, page), err
}

func (r tenantsByID) Save(_ context.Context, tenant *tenancydomain.Tenant) error {
	r[tenant.ID] = *tenant
	return nil
}

func (r tenantsByID) Update(ctx context.Context, id string, change func(*tenancydomain.Tenant) (*tenancydomain.Tenant, error)) (*tenancydomain.Tenant, error) {
	current, err := r.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	updated, err := change(current)
	if err != nil {
		return nil, err
	}
	return updated, r.Save(ctx, updated)
}

// erroringTenantRepo implements tenantports.TenantRepository with every
// method failing, to exercise resolveTenant's repository-error passthrough.
type erroringTenantRepo struct{}

func (erroringTenantRepo) Update(context.Context, string, func(*tenancydomain.Tenant) (*tenancydomain.Tenant, error)) (*tenancydomain.Tenant, error) {
	return nil, errors.New("boom")
}

func (erroringTenantRepo) FindByID(context.Context, string) (*tenancydomain.Tenant, error) {
	return nil, errors.New("boom")
}

func (erroringTenantRepo) FindByRealm(context.Context, string) (*tenancydomain.Tenant, error) {
	return nil, errors.New("boom")
}

func (erroringTenantRepo) FindAll(context.Context) ([]*tenancydomain.Tenant, error) {
	return nil, errors.New("boom")
}

func (erroringTenantRepo) ListPage(context.Context, tenantports.TenantPage) ([]*tenancydomain.Tenant, error) {
	return nil, errors.New("boom")
}

func (erroringTenantRepo) Save(context.Context, *tenancydomain.Tenant) error {
	return errors.New("boom")
}

func (r tenantsByID) Discard(_ context.Context, id string) error {
	delete(r, id)
	return nil
}

func (erroringTenantRepo) Discard(context.Context, string) error { return errors.New("boom") }
