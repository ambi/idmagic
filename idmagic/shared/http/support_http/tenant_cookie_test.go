package support_http

import (
	"net/http"
	"net/http/httptest"
	"testing"

	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
	"github.com/labstack/echo/v5"
)

// scenario Tenancy.tenant_endpoint_style: subdomain の cookie は
// __Host- prefix と root path を持ち、path style は HTTPS なら __Secure- prefix と realm の path を持つ。
//
//spec:covers REQ-TENANCY-006: path 形式の Cookie は、HTTPS の発行者の下で __Secure- prefix と /realms/{realm} の Path を持つこと。
//spec:covers EX-TENANCY-007-01, EX-TENANCY-011-01: subdomain 形式の session cookie は __Host- prefix、Path=/、Secure を持ち Domain 属性を使わないための scope を返す。
func TestTenantCookieScope(t *testing.T) {
	e := echo.New()
	for _, tc := range []struct {
		name, issuer, prefix, wantName, wantPath string
		wantSecure                               bool
		style                                    tenancydomain.TenantEndpointStyle
	}{
		{"path over http", "http://idp.test/realms/acme", "/realms/acme", "idmagic_session", "/realms/acme", false, tenancydomain.TenantEndpointStylePath},
		{"path over https", "https://idp.test/realms/acme", "/realms/acme", "__Secure-idmagic_session", "/realms/acme", true, tenancydomain.TenantEndpointStylePath},
		{"subdomain", "https://acme.idp.test", "", "__Host-idmagic_session", "/", true, tenancydomain.TenantEndpointStyleSubdomain},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", "/", http.NoBody)
			req = req.WithContext(tenantports.WithTenant(req.Context(), &tenancydomain.Tenant{EndpointStyle: tc.style}, tc.issuer, tc.prefix))
			c := e.NewContext(req, httptest.NewRecorder())
			if got := TenantCookieName(c, "idmagic_session"); got != tc.wantName {
				t.Fatalf("cookie name = %q, want %q", got, tc.wantName)
			}
			if got := TenantCookiePath(c); got != tc.wantPath {
				t.Fatalf("cookie path = %q, want %q", got, tc.wantPath)
			}
			if got := TenantCookieSecure(c); got != tc.wantSecure {
				t.Fatalf("cookie secure = %v, want %v", got, tc.wantSecure)
			}
		})
	}
}
