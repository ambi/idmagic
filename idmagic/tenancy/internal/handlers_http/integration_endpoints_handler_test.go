package handlers_http_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	"github.com/ambi/idmagic/idmagic/idmanagement"

	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"

	samltoken "github.com/ambi/idmagic/idmagic/shared/security/tokens_saml"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
	"github.com/ambi/idmagic/idmagic/tenancy"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenancyhttp "github.com/ambi/idmagic/idmagic/tenancy/internal/handlers_http"

	"github.com/labstack/echo/v5"
)

func integrationEndpointServer(t *testing.T, endpointStyle tenancydomain.TenantEndpointStyle) *echo.Echo {
	t.Helper()
	const tenantID = "11111111-1111-4111-8111-111111111111"
	const adminID = "11111111-1111-4111-8111-111111111112"
	db := rows.DB(t)
	tenantRepo := tenancy.NewPostgresModule(db).TenantRepo
	now := time.Now().UTC()
	if err := testing_tenant.Put(t.Context(), tenantRepo, &tenancydomain.Tenant{
		ID: tenantID, Realm: "acme", DisplayName: "Acme", Status: tenancydomain.TenantStatusActive,
		EndpointStyle: endpointStyle, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	userRepo := idmanagement.NewPostgresModule(db).UserRepo
	if err := testing_put.User(t.Context(), userRepo, &userdomain.User{
		ID: adminID, TenantID: tenantID, PreferredUsername: "admin", Roles: []string{"admin"},
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	certDER, err := x509.CreateCertificate(rand.Reader, &x509.Certificate{
		SerialNumber: big.NewInt(42),
		Subject:      pkix.Name{CommonName: "Acme federation signing"},
		NotBefore:    time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		NotAfter:     time.Date(2036, 1, 1, 0, 0, 0, 0, time.UTC),
		KeyUsage:     x509.KeyUsageDigitalSignature,
	}, &x509.Certificate{
		SerialNumber: big.NewInt(42),
		Subject:      pkix.Name{CommonName: "Acme federation signing"},
	}, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(certDER)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := samltoken.NewSigner(cert, key)
	if err != nil {
		t.Fatal(err)
	}
	return newTenancyServer(tenancyServer{
		Issuer: "https://idp.example", TenantBaseDomain: "idp.example",
		Module:           tenancy.Module{TenantRepo: tenantRepo},
		UserRepo:         userRepo,
		AuthnResolver:    stubIntegrationAuthnResolver{userID: adminID},
		FederationSigner: signer,
	})
}

type stubIntegrationAuthnResolver struct {
	userID string
}

func (s stubIntegrationAuthnResolver) Resolve(context.Context, authdomain.Headers) (*authdomain.AuthenticationContext, error) {
	return &authdomain.AuthenticationContext{UserID: s.userID, AuthTime: time.Now().Unix(), AMR: []string{"pwd", "otp"}}, nil
}

//spec:covers EX-TENANCY-001-01: path 形式の正規 issuer から各プロトコルの公開 URL と署名証明書情報を導出し、秘密を返さない。
//verify:operation GetAdminIntegrationEndpoints: 200 JSON は正規 issuer から導く URL と証明書の指紋を含み、秘密の値を含まず no-store で返す。
func TestAdminIntegrationEndpointsUseCanonicalPathIssuer(t *testing.T) {
	e := integrationEndpointServer(t, tenancydomain.TenantEndpointStylePath)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/realms/acme/api/admin/v1/integration-endpoints", http.NoBody)
	req.Host = "idp.example"
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var got tenancyhttp.AdminIntegrationEndpointCatalog
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	const issuer = "https://idp.example/realms/acme"
	if got.Issuer != issuer ||
		got.OAuth.OpenIDConfiguration != issuer+"/.well-known/openid-configuration" ||
		got.SAML.MetadataURL != issuer+"/saml/metadata" ||
		got.WSFederation.MetadataURL != issuer+"/federationmetadata/2007-06/federationmetadata.xml" ||
		got.APIs.SCIMBaseURL != issuer+"/scim/v2" {
		t.Fatalf("catalog=%+v", got)
	}
	if got.SAML.SigningCertificate.FingerprintSHA256 == "" {
		t.Fatal("certificate fingerprint is required")
	}
	for _, secretName := range []string{"client_secret", "api_token", "private_key"} {
		if strings.Contains(rec.Body.String(), secretName) {
			t.Fatalf("response contains secret field %q: %s", secretName, rec.Body.String())
		}
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("Cache-Control=%q", cc)
	}
}

//spec:covers EX-TENANCY-001-01: subdomain 形式ではリクエスト先テナントの host を正規 issuer として返す。
func TestAdminIntegrationEndpointsUseCanonicalSubdomainIssuer(t *testing.T) {
	e := integrationEndpointServer(t, tenancydomain.TenantEndpointStyleSubdomain)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/admin/v1/integration-endpoints", http.NoBody)
	req.Host = "acme.idp.example"
	req.Header.Set("X-Forwarded-Proto", "https")
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var got tenancyhttp.AdminIntegrationEndpointCatalog
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Issuer != "https://acme.idp.example" {
		t.Fatalf("issuer=%q", got.Issuer)
	}
}
