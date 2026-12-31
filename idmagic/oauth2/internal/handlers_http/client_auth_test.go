package handlers_http

import (
	stdcrypto "crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	"github.com/ambi/idmagic/idmagic/oauth2/internal/client/testing_client"
	pgstore "github.com/ambi/idmagic/idmagic/oauth2/internal/testing_pgstore"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	"github.com/ambi/idmagic/idmagic/shared/security/testing_rsa"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	"github.com/labstack/echo/v5"
)

func clientAuthServer(t *testing.T, method oauthdomain.TokenEndpointAuthMethod) *echo.Echo {
	t.Helper()
	repo := pgstore.NewClientRepository(t)
	repo.Seed(testing_client.Confidential("client", "secret", testing_client.AuthMethod(method), func(c *oauthdomain.OAuth2Client) {
		// 方式が使わない資格情報は登録しない。別の方式の照合で通ったのではないと読めるようにする。
		switch method {
		case oauthdomain.AuthMethodClientSecretBasic, oauthdomain.AuthMethodClientSecretPost:
			return
		case oauthdomain.AuthMethodTlsClientAuth:
			c.TlsClientAuthSubjectDN = new("CN=client")
		case oauthdomain.AuthMethodNone:
			c.ClientType = spec.ClientPublic
		default:
		}
		c.ClientSecretHash = nil
	}))
	deps := Deps{Issuer: "https://idp.example", ClientRepo: repo}
	e := echo.New()
	e.Use(testing_tenant.ResolveDefault)
	e.POST("/test", func(c *echo.Context) error {
		if err := c.Request().ParseForm(); err != nil {
			return err
		}
		client, err := deps.authenticateTokenClient(c)
		if err != nil {
			return writeOAuthError(c, err)
		}
		return c.String(http.StatusOK, client.ID)
	})
	return e
}

func TestTLSClientAuthentication(t *testing.T) {
	header := clientCertificateHeader(t, "client")
	e := clientAuthServer(t, oauthdomain.AuthMethodTlsClientAuth)
	form := url.Values{"client_id": {"client"}}
	req := httptest.NewRequest(http.MethodPost, "/test", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set(clientCertHeader, header)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func clientCertificateHeader(t *testing.T, commonName string) string {
	t.Helper()
	key := testing_rsa.Key(t)
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: commonName},
		NotBefore:    clock.Now().Add(-time.Minute),
		NotAfter:     clock.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return url.QueryEscape(string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})))
}

func TestClientAuthenticationMethods(t *testing.T) {
	t.Run("basic succeeds only when declared", func(t *testing.T) {
		e := clientAuthServer(t, oauthdomain.AuthMethodClientSecretBasic)
		req := httptest.NewRequest(http.MethodPost, "/test", strings.NewReader(url.Values{}.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.SetBasicAuth("client", "secret")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}

		e = clientAuthServer(t, oauthdomain.AuthMethodClientSecretPost)
		rec = httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code == http.StatusOK {
			t.Fatal("basic authentication accepted for client_secret_post client")
		}
	})

	t.Run("post and none succeed when declared", func(t *testing.T) {
		for _, tc := range []struct {
			method oauthdomain.TokenEndpointAuthMethod
			form   url.Values
		}{
			{oauthdomain.AuthMethodClientSecretPost, url.Values{"client_id": {"client"}, "client_secret": {"secret"}}},
			{oauthdomain.AuthMethodNone, url.Values{"client_id": {"client"}}},
		} {
			e := clientAuthServer(t, tc.method)
			req := httptest.NewRequest(http.MethodPost, "/test", strings.NewReader(tc.form.Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("%s: status=%d body=%s", tc.method, rec.Code, rec.Body.String())
			}
		}
	})

	t.Run("mixed methods are rejected", func(t *testing.T) {
		e := clientAuthServer(t, oauthdomain.AuthMethodClientSecretBasic)
		form := url.Values{"client_id": {"client"}, "client_secret": {"secret"}}
		req := httptest.NewRequest(http.MethodPost, "/test", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.SetBasicAuth("client", "secret")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code == http.StatusOK {
			t.Fatal("mixed authentication methods were accepted")
		}
	})

	// 混在の判定も方式名を大文字と小文字を区別せずに照合する。区別すると、小文字の
	// basic は数えられず、client_secret_post だけの要求として通ってしまう。
	t.Run("mixed methods with a lowercase scheme are rejected", func(t *testing.T) {
		e := clientAuthServer(t, oauthdomain.AuthMethodClientSecretPost)
		form := url.Values{"client_id": {"client"}, "client_secret": {"secret"}}
		req := httptest.NewRequest(http.MethodPost, "/test", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Authorization", "basic "+base64.StdEncoding.EncodeToString([]byte("client:secret")))
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "invalid_request") {
			t.Fatalf("status=%d body=%s, want 400 invalid_request", rec.Code, rec.Body.String())
		}
	})
}

func TestClientAuthenticationFailuresAreUniform(t *testing.T) {
	e := clientAuthServer(t, oauthdomain.AuthMethodClientSecretBasic)
	request := func(clientID, secret string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/test", http.NoBody)
		req.SetBasicAuth(clientID, secret)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		return rec
	}
	responses := []*httptest.ResponseRecorder{
		request("unknown", "secret"),
		request("client", "wrong-secret"),
	}
	for _, response := range responses {
		if response.Code != http.StatusUnauthorized {
			t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
		}
		if body := response.Body.String(); body != `{"error":"invalid_client","error_description":"client authentication failed"}`+"\n" {
			t.Fatalf("unexpected body: %s", body)
		}
	}

	postServer := clientAuthServer(t, oauthdomain.AuthMethodClientSecretPost)
	req := httptest.NewRequest(http.MethodPost, "/test", http.NoBody)
	req.SetBasicAuth("client", "secret")
	rec := httptest.NewRecorder()
	postServer.ServeHTTP(rec, req)
	if rec.Body.String() != responses[0].Body.String() {
		t.Fatalf("auth method mismatch body=%s, want %s", rec.Body.String(), responses[0].Body.String())
	}
}

func TestClientAuthenticationUsesAnyActiveCredentialOnly(t *testing.T) {
	now := clock.Now()
	repo := pgstore.NewClientRepository(t)
	// 移行前の単一のハッシュは持たせず、資格情報の一覧だけで照合させる。
	repo.Seed(testing_client.Confidential("client", "", func(c *oauthdomain.OAuth2Client) { c.ClientSecretHash = nil }))
	future := now.Add(time.Hour)
	past := now.Add(-time.Hour)
	revokedAt := now.Add(-time.Minute)
	credentials := []struct {
		id        string
		secret    string
		expiresAt *time.Time
		revokedAt *time.Time
		want      int
	}{
		{"active-current", "active-current", nil, nil, http.StatusOK},
		{"active-expiring", "active-expiring", &future, nil, http.StatusOK},
		{"expired", "expired", &past, nil, http.StatusUnauthorized},
		{"revoked", "revoked", &future, &revokedAt, http.StatusUnauthorized},
	}
	for _, credential := range credentials {
		if err := repo.IssueClientSecretCredential(testing_tenant.Default(t.Context()), nil, oauthdomain.ClientSecretCredential{
			ID: pgstore.ID(credential.id), ClientID: "client",
			SecretHash: oauthdomain.HashClientSecret(credential.secret), CreatedAt: now.Add(-2 * time.Hour),
			ExpiresAt: credential.expiresAt, RevokedAt: credential.revokedAt,
		}, 100, time.Time{}); err != nil {
			t.Fatal(err)
		}
	}
	deps := Deps{Issuer: "https://idp.example", ClientRepo: repo}
	e := echo.New()
	e.Use(testing_tenant.ResolveDefault)
	e.POST("/test", func(c *echo.Context) error {
		client, err := deps.authenticateTokenClient(c)
		if err != nil {
			return writeOAuthError(c, err)
		}
		return c.String(http.StatusOK, client.ID)
	})

	for _, credential := range credentials {
		t.Run(credential.id, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/test", http.NoBody)
			req.SetBasicAuth("client", credential.secret)
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)
			if rec.Code != credential.want {
				t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
			}
		})
	}
}

func TestPrivateKeyJWTAuthentication(t *testing.T) {
	key := testing_rsa.Key(t)
	jwk := map[string]any{
		"kty": "RSA",
		"kid": "key-1",
		"n":   base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
		"e":   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.PublicKey.E)).Bytes()),
	}
	repo := pgstore.NewClientRepository(t)
	repo.Seed(testing_client.PrivateKeyJWT("private-client", map[string]any{"keys": []any{jwk}}))
	deps := Deps{
		Issuer: "https://idp.example", ClientRepo: repo,
		ClientAssertionReplayStore: pgstore.NewClientAssertionReplayStore(t),
	}
	e := echo.New()
	e.Use(testing_tenant.ResolveDefault)
	e.POST("/test", func(c *echo.Context) error {
		if err := c.Request().ParseForm(); err != nil {
			return err
		}
		client, err := deps.authenticateTokenClient(c)
		if err != nil {
			return writeOAuthError(c, err)
		}
		return c.String(http.StatusOK, client.ID)
	})

	now := clock.Now()
	header, err := json.Marshal(map[string]any{"alg": "PS256", "kid": "key-1"})
	if err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(map[string]any{
		"iss": "private-client", "sub": "private-client",
		"aud": "https://idp.example/test", "jti": "jti-private",
		"iat": now.Unix(), "exp": now.Add(time.Minute).Unix(),
	})
	if err != nil {
		t.Fatal(err)
	}
	signingInput := base64.RawURLEncoding.EncodeToString(header) + "." +
		base64.RawURLEncoding.EncodeToString(payload)
	digest := sha256.Sum256([]byte(signingInput))
	signature, err := rsa.SignPSS(
		rand.Reader,
		key,
		stdcrypto.SHA256,
		digest[:],
		&rsa.PSSOptions{SaltLength: rsa.PSSSaltLengthEqualsHash},
	)
	if err != nil {
		t.Fatal(err)
	}
	assertion := signingInput + "." + base64.RawURLEncoding.EncodeToString(signature)
	form := url.Values{
		"client_id":             {"private-client"},
		"client_assertion_type": {"urn:ietf:params:oauth:client-assertion-type:jwt-bearer"},
		"client_assertion":      {assertion},
	}
	req := httptest.NewRequest(http.MethodPost, "/test", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}
