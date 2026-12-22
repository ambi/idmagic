package handlers_http_test

// 主要ユースケース追跡: REQ-SAML-004、REQ-SAML-006。

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"html"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/backend/idmanagement"

	claimdomain "github.com/ambi/idmagic/backend/claimmapping/domain"

	tenancydomain "github.com/ambi/idmagic/backend/tenancy/domain"

	authdomain "github.com/ambi/idmagic/backend/authentication/domain"
	userdomain "github.com/ambi/idmagic/backend/idmanagement/user/domain"
	"github.com/ambi/idmagic/backend/saml"
	samldomain "github.com/ambi/idmagic/backend/saml/domain"
	samlmemory "github.com/ambi/idmagic/backend/saml/internal/db_memory"
	samlports "github.com/ambi/idmagic/backend/saml/ports"
	httpadapter "github.com/ambi/idmagic/backend/shared/http/server_http"
	support "github.com/ambi/idmagic/backend/shared/http/support_http"
	samltoken "github.com/ambi/idmagic/backend/shared/security/tokens_saml"
	"github.com/ambi/idmagic/backend/shared/spec"
	"github.com/ambi/idmagic/backend/signingkeys"
	signingports "github.com/ambi/idmagic/backend/signingkeys/ports"
	"github.com/ambi/idmagic/backend/signingkeys/testing_keys"

	"github.com/beevik/etree"
	"github.com/labstack/echo/v5"
	dsig "github.com/russellhaering/goxmldsig"
)

type stubResolver struct {
	ctx *authdomain.AuthenticationContext
}

func (s stubResolver) Resolve(context.Context, authdomain.Headers) (*authdomain.AuthenticationContext, error) {
	return s.ctx, nil
}

func devSigner(t *testing.T) *samltoken.Signer {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("key: %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "test saml signing"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("cert: %v", err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatalf("parse cert: %v", err)
	}
	signer, err := samltoken.NewSigner(cert, key)
	if err != nil {
		t.Fatalf("signer: %v", err)
	}
	return signer
}

func certPEM(t *testing.T) string {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("key: %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(2),
		Subject:      pkix.Name{CommonName: "test sp signing"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("cert: %v", err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
}

func newServer(t *testing.T, authn *authdomain.AuthenticationContext) (*echo.Echo, *[]spec.DomainEvent) {
	t.Helper()
	e, captured, _ := newServerWithRepository(t, authn)
	return e, captured
}

func newServerWithRepository(t *testing.T, authn *authdomain.AuthenticationContext) (*echo.Echo, *[]spec.DomainEvent, *samlmemory.SamlServiceProviderRepository) {
	t.Helper()
	e, captured, spRepo, _ := newServerWithKeys(t, authn)
	return e, captured, spRepo
}

// newServerWithKeys は newServerWithRepository と同じ組み立てで、プロファイルの鍵を作るための鍵ストアも返す。
func newServerWithKeys(t *testing.T, authn *authdomain.AuthenticationContext) (*echo.Echo, *[]spec.DomainEvent, *samlmemory.SamlServiceProviderRepository, signingports.KeyStore) {
	t.Helper()

	captured := &[]spec.DomainEvent{}

	spRepo := samlmemory.NewSamlServiceProviderRepository()
	spRepo.Seed(&samldomain.SamlServiceProvider{
		EntityID:      "https://sp.example.com",
		ACSURLs:       []string{"https://sp.example.com/acs"},
		SignAssertion: true,
		ClaimPolicy: claimdomain.ClaimMappingPolicy{
			NameID: claimdomain.NameIdConfiguration{
				Format:          samldomain.SamlNameIDFormatPersistent,
				SourceAttribute: "user_id",
			},
		},
	})

	userRepo := idmanagement.NewMemoryModule().UserRepo
	_ = userRepo.Save(context.Background(), &userdomain.User{ID: "user-1", PreferredUsername: "alice"})
	keyStore, err := testing_keys.NewDefaultTenantKeyStore()
	if err != nil {
		t.Fatal(err)
	}

	e := echo.New()
	httpadapter.Register(e, httpadapter.Deps{
		Issuer:   "https://idp.example",
		Contract: spec.CurrentRuntimeContract(),

		Emit: func(ev spec.DomainEvent) { *captured = append(*captured, ev) }, Saml: saml.Module{SPRepo: spRepo, ReplayStore: samlmemory.NewAuthnRequestReplayStore()},
		UserRepo:         userRepo,
		FederationSigner: signingkeys.Module{KeyStore: keyStore}.FederationSigner(),
		AuthnResolver:    stubResolver{ctx: authn},
	})
	return e, captured, spRepo, keyStore
}

func hasEvent(events []spec.DomainEvent, eventType string) bool {
	for _, ev := range events {
		if ev.EventType() == eventType {
			return true
		}
	}
	return false
}

func get(e *echo.Echo, target string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, defaultRealmPath(target), http.NoBody)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec
}

// authnRequestRedirect は HTTP-Redirect binding 用の SAMLRequest を組み立てる。
func authnRequestRedirect(t *testing.T, issuer, acsURL string) string {
	t.Helper()
	return authnRequestRedirectWith(t, issuer, acsURL, "https://idp.example/realms/default/saml/sso", false)
}

func authnRequestRedirectWith(t *testing.T, issuer, acsURL, destination string, forceAuthn bool) string {
	t.Helper()
	xml := `<samlp:AuthnRequest xmlns:samlp="urn:oasis:names:tc:SAML:2.0:protocol" ` +
		`xmlns:saml="urn:oasis:names:tc:SAML:2.0:assertion" ID="_req-1" Version="2.0" ` +
		`IssueInstant="` + time.Now().UTC().Format(time.RFC3339) + `" ` +
		`Destination="` + destination + `"`
	if forceAuthn {
		xml += ` ForceAuthn="true"`
	}
	if acsURL != "" {
		xml += ` AssertionConsumerServiceURL="` + acsURL + `"`
	}
	xml += `><saml:Issuer>` + issuer + `</saml:Issuer></samlp:AuthnRequest>`
	encoded, err := samldomain.EncodeRedirect([]byte(xml))
	if err != nil {
		t.Fatalf("encode redirect: %v", err)
	}
	return encoded
}

// AuthnRequest を出した SP が、自分の ACS 宛の、自分を audience とする署名済み Assertion を
// 受け取るところまでを読む。行の残りの句（フェイルクローズの拒否と NoPassive）は
// saml_standards_test.go が持つ。
//
// ACS へ POST し、RelayState を同値で返し、署名にはリクエスト先テナントで現在有効な
// `XmlFederationSigning` 鍵を使う。要求の検証が効いていることは InResponseTo が要求 ID を
// 往復することで読む。応答を組み立てるだけで要求を読んでいない実装は、そこで落ちる。
// 署名鍵は、公開されている証明書に対して assertion 署名が検証できることで読む。
//
//spec:covers SAML2Profile-WebBrowserSSO, SAML2Core-BearerAssertion: SP 起点の Web Browser SSO は提供されている。発行した Assertion の Audience、Recipient、InResponseTo は検証済みの要求と一致する。
//spec:covers EX-SAML-006-01: 登録済み SP の AuthnRequest を検証したうえで、署名済み SAMLResponse を
func TestSamlSSO_SPInitiatedAuthenticatedIssuesPostForm(t *testing.T) {
	e, events := newServer(t, &authdomain.AuthenticationContext{UserID: "user-1", AuthTime: time.Now().Unix(), AMR: []string{"pwd"}})

	samlReq := authnRequestRedirect(t, "https://sp.example.com", "https://sp.example.com/acs")
	rec := get(e, "/saml/sso?SAMLRequest="+url.QueryEscape(samlReq)+"&RelayState=state-1")
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, `action="https://sp.example.com/acs"`) {
		t.Fatalf("form action missing: %s", body)
	}
	if !strings.Contains(body, `name="SAMLResponse"`) {
		t.Fatal("SAMLResponse hidden input missing")
	}
	if !strings.Contains(body, "state-1") {
		t.Fatal("RelayState not echoed")
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("Cache-Control=%q, want no-store", rec.Header().Get("Cache-Control"))
	}
	if !hasEvent(*events, "SamlSignInIssued") {
		t.Fatal("SamlSignInIssued not emitted")
	}

	// 最終効果は「SP が検証可能な Response を受け取る」ことなので、SP と同じ手順で
	// 復号・解析し、公開証明書に対して assertion 署名を検証する。
	responseXML := samlResponseFromPostForm(t, body)
	document := etree.NewDocument()
	if err := document.ReadFromBytes(responseXML); err != nil {
		t.Fatalf("parse SAMLResponse: %v", err)
	}
	if got := document.Root().SelectAttrValue("Destination", ""); got != "https://sp.example.com/acs" {
		t.Fatalf("Destination=%q, want the registered ACS URL", got)
	}
	// 受け取った AuthnRequest の ID が往復している。応答を組み立てるだけで要求を読んで
	// いない実装は、ここで落ちる。
	if got := document.Root().SelectAttrValue("InResponseTo", ""); got != "_req-1" {
		t.Fatalf("InResponseTo=%q, want the AuthnRequest ID", got)
	}
	assertion := document.FindElement("//Assertion")
	if assertion == nil {
		t.Fatalf("Assertion missing: %s", responseXML)
	}
	if audience := assertion.FindElement("//AudienceRestriction/Audience"); audience == nil || audience.Text() != "https://sp.example.com" {
		t.Fatalf("Audience=%v, want the registered SP entity ID", audience)
	}
	// Bearer の確認データも、検証済みの要求の ACS と ID に結び付いている。
	confirmation := assertion.FindElement("//SubjectConfirmation/SubjectConfirmationData")
	if confirmation == nil ||
		confirmation.SelectAttrValue("Recipient", "") != "https://sp.example.com/acs" ||
		confirmation.SelectAttrValue("InResponseTo", "") != "_req-1" {
		t.Fatalf("SubjectConfirmationData=%v, want Recipient the ACS URL and InResponseTo the AuthnRequest ID", confirmation)
	}
	if assertion.FindElement("./Signature") == nil {
		t.Fatalf("assertion is not signed: %s", responseXML)
	}
	store := &dsig.MemoryX509CertificateStore{Roots: []*x509.Certificate{idpSigningCertificate(t, e)}}
	validation := dsig.NewDefaultValidationContext(store)
	validation.IdAttribute = "ID"
	if _, err := validation.Validate(assertion); err != nil {
		t.Fatalf("assertion signature did not validate against the published certificate: %v", err)
	}
}

// samlResponseFromPostForm は自動 POST フォーム HTML から SAMLResponse を取り出して復号する。
func samlResponseFromPostForm(t *testing.T, body string) []byte {
	t.Helper()
	const marker = `name="SAMLResponse" value="`
	_, after, ok := strings.Cut(body, marker)
	if !ok {
		t.Fatalf("SAMLResponse hidden input missing: %s", body)
	}
	rest := after
	end := strings.Index(rest, `"`)
	if end < 0 {
		t.Fatalf("SAMLResponse value is not terminated: %s", body)
	}
	decoded, err := base64.StdEncoding.DecodeString(html.UnescapeString(rest[:end]))
	if err != nil {
		t.Fatalf("decode SAMLResponse: %v", err)
	}
	return decoded
}

// idpSigningCertificate は公開されている IdP 署名証明書を取得する。SP はこれで assertion を検証する。
func idpSigningCertificate(t *testing.T, e *echo.Echo) *x509.Certificate {
	t.Helper()
	rec := get(e, "/saml/signing-certificate.pem")
	if rec.Code != http.StatusOK {
		t.Fatalf("signing certificate status=%d body=%s", rec.Code, rec.Body.String())
	}
	block, _ := pem.Decode(rec.Body.Bytes())
	if block == nil {
		t.Fatalf("signing certificate is not PEM: %s", rec.Body.String())
	}
	certificate, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		t.Fatalf("parse signing certificate: %v", err)
	}
	return certificate
}

// AuthnRequest を伴わない要求でも、SP の既定 ACS 宛に SAMLResponse が出る。SP 起点だけを
// 観測しても、この経路を持たない実装と区別できない。
//
//spec:covers SAML2Profile-WebBrowserSSO: IdP 起点の Web Browser SSO も提供されている。
func TestSamlSSO_IdPInitiatedIssuesPostForm(t *testing.T) {
	e, events := newServer(t, &authdomain.AuthenticationContext{UserID: "user-1", AuthTime: time.Now().Unix()})

	rec := get(e, "/saml/sso?entityID="+url.QueryEscape("https://sp.example.com"))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `action="https://sp.example.com/acs"`) {
		t.Fatalf("form action missing: %s", rec.Body.String())
	}
	if !hasEvent(*events, "SamlSignInIssued") {
		t.Fatal("SamlSignInIssued not emitted")
	}
}

func TestSamlSSO_UnauthenticatedRedirectsToLogin(t *testing.T) {
	e, _ := newServer(t, nil)

	samlReq := authnRequestRedirect(t, "https://sp.example.com", "")
	rec := get(e, "/saml/sso?SAMLRequest="+url.QueryEscape(samlReq))
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status=%d, want 303", rec.Code)
	}
	loc := rec.Header().Get("Location")
	// redirect 先はテナントの正規ロケーション配下の相対パス。
	if !strings.HasPrefix(loc, "/realms/default/login") || !strings.Contains(loc, "return_to=") {
		t.Fatalf("Location=%q, want /realms/default/login with return_to", loc)
	}
	decoded, err := url.QueryUnescape(loc[strings.Index(loc, "return_to=")+len("return_to="):])
	if err != nil {
		t.Fatalf("unescape return_to: %v", err)
	}
	if !strings.Contains(decoded, "/saml/sso") {
		t.Fatalf("return_to does not point back to /saml/sso: %q", loc)
	}
}

// 検出してログインへリダイレクトする。
//
// 観測は 3 つ要る。リダイレクトが起きること、Assertion が 1 通も出ていないこと、そして
// 対照として、同じ ForceAuthn の要求でも認証したばかりなら発行に進むことである。対照が
// 無いと、ForceAuthn を見た時点で常にログインへ飛ばす実装と区別できない。それは無限の
// ログイン往復になるので、拒否側だけを読んでも欠陥に気づけない。
//
//spec:covers EX-SAML-008-01: ForceAuthn=true で認証時刻が再認証猶予より古いとき、古い認証コンテキストを
func TestSamlSSO_ForceAuthnWithStaleSessionRedirectsToLogin(t *testing.T) {
	e, _ := newServer(t, &authdomain.AuthenticationContext{UserID: "user-1", AuthTime: time.Now().Add(-10 * time.Minute).Unix(), AMR: []string{"pwd"}})

	samlReq := authnRequestRedirectWith(t, "https://sp.example.com", "", "https://idp.example/realms/default/saml/sso", true)
	rec := get(e, "/saml/sso?SAMLRequest="+url.QueryEscape(samlReq))
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status=%d, want 303", rec.Code)
	}
	if loc := rec.Header().Get("Location"); !strings.HasPrefix(loc, "/realms/default/login") {
		t.Fatalf("Location=%q, want /realms/default/login", loc)
	}
	if strings.Contains(rec.Body.String(), "SAMLResponse") {
		t.Fatalf("ログインへ戻しながら SAMLResponse を返している: %s", rec.Body.String())
	}

	// 対照: 認証したばかりなら、同じ ForceAuthn の要求が発行に進む。
	fresh, _ := newServer(t, &authdomain.AuthenticationContext{UserID: "user-1", AuthTime: time.Now().Unix(), AMR: []string{"pwd"}})
	freshRequest := authnRequestRedirectWith(t, "https://sp.example.com", "https://sp.example.com/acs", "https://idp.example/realms/default/saml/sso", true)
	if !issuedAnAssertion(t, get(fresh, "/saml/sso?SAMLRequest="+url.QueryEscape(freshRequest))) {
		t.Fatal("認証したばかりの ForceAuthn 要求で Assertion が発行されない")
	}
}

func TestSamlSSO_UnknownServiceProviderRejected(t *testing.T) {
	e, events := newServer(t, &authdomain.AuthenticationContext{UserID: "user-1"})
	samlReq := authnRequestRedirect(t, "https://evil.example.com", "")
	if rec := get(e, "/saml/sso?SAMLRequest="+url.QueryEscape(samlReq)); rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d, want 400", rec.Code)
	}
	if !hasEvent(*events, "SamlSignInRejected") {
		t.Fatal("SamlSignInRejected not emitted")
	}
}

func TestSamlSSO_DisallowedACSRejected(t *testing.T) {
	e, _ := newServer(t, &authdomain.AuthenticationContext{UserID: "user-1"})
	samlReq := authnRequestRedirect(t, "https://sp.example.com", "https://evil.example.com/steal")
	rec := get(e, "/saml/sso?SAMLRequest="+url.QueryEscape(samlReq))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d, want 400 (open redirect prevention)", rec.Code)
	}
}

func TestSamlSSO_DestinationMismatchRejected(t *testing.T) {
	e, _ := newServer(t, &authdomain.AuthenticationContext{UserID: "user-1"})
	samlReq := authnRequestRedirectWith(t, "https://sp.example.com", "", "https://evil-idp.example/saml/sso", false)
	rec := get(e, "/saml/sso?SAMLRequest="+url.QueryEscape(samlReq))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d, want 400", rec.Code)
	}
}

func TestSamlSSO_UnsignedRequestRejectedWhenSignatureRequired(t *testing.T) {
	spRepo := samlmemory.NewSamlServiceProviderRepository()
	spRepo.Seed(&samldomain.SamlServiceProvider{
		EntityID:                          "https://sp.example.com",
		ACSURLs:                           []string{"https://sp.example.com/acs"},
		SignAssertion:                     true,
		WantAuthnRequestsSigned:           true,
		AuthnRequestSigningCertificatePEM: certPEM(t),
		ClaimPolicy: claimdomain.ClaimMappingPolicy{NameID: claimdomain.NameIdConfiguration{
			Format: samldomain.SamlNameIDFormatPersistent, SourceAttribute: "user_id",
		}},
	})
	userRepo := idmanagement.NewMemoryModule().UserRepo
	_ = userRepo.Save(context.Background(), &userdomain.User{ID: "user-1", PreferredUsername: "alice"})
	e := echo.New()
	httpadapter.Register(e, httpadapter.Deps{
		Issuer:   "https://idp.example",
		Contract: spec.CurrentRuntimeContract(), Saml: saml.Module{SPRepo: spRepo, ReplayStore: samlmemory.NewAuthnRequestReplayStore()},
		UserRepo:         userRepo,
		FederationSigner: devSigner(t),
		AuthnResolver:    stubResolver{ctx: &authdomain.AuthenticationContext{UserID: "user-1", AuthTime: time.Now().Unix()}},
	})
	samlReq := authnRequestRedirect(t, "https://sp.example.com", "https://sp.example.com/acs")
	rec := get(e, "/saml/sso?SAMLRequest="+url.QueryEscape(samlReq))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d, want 400", rec.Code)
	}
}

func TestSamlSLO_RedirectsToRegisteredSLOURL(t *testing.T) {
	captured := &[]spec.DomainEvent{}
	spRepo := samlmemory.NewSamlServiceProviderRepository()
	spRepo.Seed(&samldomain.SamlServiceProvider{
		EntityID: "https://sp.example.com",
		ACSURLs:  []string{"https://sp.example.com/acs"},
		SLOURL:   "https://sp.example.com/saml/slo",
		ClaimPolicy: claimdomain.ClaimMappingPolicy{
			NameID: claimdomain.NameIdConfiguration{Format: samldomain.SamlNameIDFormatPersistent, SourceAttribute: "user_id"},
		},
	})
	e := echo.New()
	httpadapter.Register(e, httpadapter.Deps{
		Issuer:   "https://idp.example",
		Contract: spec.CurrentRuntimeContract(),

		Emit: func(ev spec.DomainEvent) { *captured = append(*captured, ev) }, Saml: saml.Module{SPRepo: spRepo, ReplayStore: samlmemory.NewAuthnRequestReplayStore()},
		UserRepo:         idmanagement.NewMemoryModule().UserRepo,
		FederationSigner: devSigner(t),
		AuthnResolver:    stubResolver{ctx: nil},
	})

	rec := get(e, "/saml/slo?entityID="+url.QueryEscape("https://sp.example.com")+"&RelayState=s1")
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status=%d, want 303", rec.Code)
	}
	if loc := rec.Header().Get("Location"); loc != "https://sp.example.com/saml/slo?RelayState=s1" {
		t.Fatalf("Location=%q, want registered SLO URL", loc)
	}
	if !strings.Contains(rec.Header().Get("Set-Cookie"), "Max-Age=0") {
		t.Fatalf("session cookie not cleared: %q", rec.Header().Get("Set-Cookie"))
	}
	if !hasEvent(*captured, "SamlLogout") {
		t.Fatal("SamlLogout not emitted")
	}
}

func TestSamlSLO_LogoutRequestReturnsLogoutResponse(t *testing.T) {
	captured := &[]spec.DomainEvent{}
	spRepo := samlmemory.NewSamlServiceProviderRepository()
	spRepo.Seed(&samldomain.SamlServiceProvider{
		EntityID: "https://sp.example.com",
		ACSURLs:  []string{"https://sp.example.com/acs"},
		SLOURL:   "https://sp.example.com/saml/slo",
		ClaimPolicy: claimdomain.ClaimMappingPolicy{
			NameID: claimdomain.NameIdConfiguration{Format: samldomain.SamlNameIDFormatPersistent, SourceAttribute: "user_id"},
		},
	})
	e := echo.New()
	httpadapter.Register(e, httpadapter.Deps{
		Issuer:   "https://idp.example",
		Contract: spec.CurrentRuntimeContract(),

		Emit: func(ev spec.DomainEvent) { *captured = append(*captured, ev) }, Saml: saml.Module{SPRepo: spRepo, ReplayStore: samlmemory.NewAuthnRequestReplayStore()},
		UserRepo:         idmanagement.NewMemoryModule().UserRepo,
		FederationSigner: devSigner(t),
		AuthnResolver:    stubResolver{ctx: nil},
	})
	xml := `<samlp:LogoutRequest xmlns:samlp="urn:oasis:names:tc:SAML:2.0:protocol" ` +
		`xmlns:saml="urn:oasis:names:tc:SAML:2.0:assertion" ID="_logout-1" Version="2.0" ` +
		`Destination="https://idp.example/realms/default/saml/slo">` +
		`<saml:Issuer>https://sp.example.com</saml:Issuer>` +
		`<saml:NameID>user-1</saml:NameID></samlp:LogoutRequest>`
	samlReq, err := samldomain.EncodeRedirect([]byte(xml))
	if err != nil {
		t.Fatalf("encode LogoutRequest: %v", err)
	}
	rec := get(e, "/saml/slo?SAMLRequest="+url.QueryEscape(samlReq)+"&RelayState=s1")
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status=%d, want 303 body=%s", rec.Code, rec.Body.String())
	}
	loc := rec.Header().Get("Location")
	if !strings.HasPrefix(loc, "https://sp.example.com/saml/slo?SAMLResponse=") || !strings.Contains(loc, "RelayState=s1") {
		t.Fatalf("Location=%q, want LogoutResponse redirect", loc)
	}
	if !hasEvent(*captured, "SamlLogout") {
		t.Fatal("SamlLogout not emitted")
	}
}

func TestSamlSLO_UnknownSPReturns200(t *testing.T) {
	e, _ := newServer(t, nil)
	// seed した SP は SLO URL を持たないため、リダイレクトせず 200 を返す (open redirect 防止)。
	rec := get(e, "/saml/slo?entityID="+url.QueryEscape("https://sp.example.com"))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d, want 200", rec.Code)
	}
}

func TestSamlMetadata_Published(t *testing.T) {
	e, _ := newServer(t, nil)
	rec := get(e, "/saml/metadata")
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		"IDPSSODescriptor",
		"SingleSignOnService",
		"X509Certificate",
		"https://idp.example/realms/default/saml/sso",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("metadata missing %q:\n%s", want, body)
		}
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "application/xml") {
		t.Fatalf("Content-Type=%q, want application/xml", ct)
	}
}

func TestSamlSigningCertificateDownloadMatchesMetadata(t *testing.T) {
	e, _ := newServer(t, nil)
	pemResponse := get(e, "/saml/signing-certificate.pem")
	if pemResponse.Code != http.StatusOK {
		t.Fatalf("certificate status=%d body=%s", pemResponse.Code, pemResponse.Body.String())
	}
	block, _ := pem.Decode(pemResponse.Body.Bytes())
	if block == nil || block.Type != "CERTIFICATE" {
		t.Fatalf("invalid certificate PEM: %q", pemResponse.Body.String())
	}
	if _, err := x509.ParseCertificate(block.Bytes); err != nil {
		t.Fatalf("parse certificate: %v", err)
	}
	metadataResponse := get(e, "/saml/metadata")
	if metadataResponse.Code != http.StatusOK {
		t.Fatalf("metadata status=%d body=%s", metadataResponse.Code, metadataResponse.Body.String())
	}
	if want := base64.StdEncoding.EncodeToString(block.Bytes); !strings.Contains(metadataResponse.Body.String(), want) {
		t.Fatal("downloaded certificate is not published in SAML metadata")
	}
}

func TestSamlIDPProfilePublishesIsolatedMetadataAndRejectsCrossProfileRequest(t *testing.T) {
	e, _, repo, keys := newServerWithKeys(t, nil)
	profile := &samldomain.SamlIdentityProviderProfile{
		TenantID: tenancydomain.DefaultTenantID, ProfileID: "partner-a",
		Name: "Partner A", Mode: samldomain.IDPProfileModeDedicated, UpdatedAt: time.Now().UTC(),
	}
	saveProvisionedProfile(t, repo, keys, profile)

	defaultMetadata := get(e, "/saml/metadata")
	profileMetadata := get(e, "/saml/idp/partner-a/metadata")
	if profileMetadata.Code != http.StatusOK {
		t.Fatalf("profile metadata status=%d body=%s", profileMetadata.Code, profileMetadata.Body.String())
	}
	for _, want := range []string{
		`entityID="https://idp.example/realms/default/saml/idp/partner-a"`,
		"https://idp.example/realms/default/saml/idp/partner-a/sso",
		"https://idp.example/realms/default/saml/idp/partner-a/slo",
	} {
		if !strings.Contains(profileMetadata.Body.String(), want) {
			t.Fatalf("profile metadata missing %q:\n%s", want, profileMetadata.Body.String())
		}
	}
	if defaultMetadata.Body.String() == profileMetadata.Body.String() {
		t.Fatal("default and additional profiles must publish distinct metadata")
	}
	profileCertificate := get(e, "/saml/idp/partner-a/signing-certificate.pem")
	block, _ := pem.Decode(profileCertificate.Body.Bytes())
	if block == nil {
		t.Fatalf("invalid profile certificate: %s", profileCertificate.Body.String())
	}
	if encoded := base64.StdEncoding.EncodeToString(block.Bytes); !strings.Contains(profileMetadata.Body.String(), encoded) {
		t.Fatal("profile certificate is not published in its metadata")
	}
	if rec := get(e, "/saml/idp/missing/metadata"); rec.Code != http.StatusNotFound {
		t.Fatalf("missing profile status=%d body=%s", rec.Code, rec.Body.String())
	}

	request := authnRequestRedirectWith(
		t,
		"https://sp.example.com",
		"https://sp.example.com/acs",
		"https://idp.example/realms/default/saml/idp/partner-a/sso",
		false,
	)
	rec := get(e, "/saml/idp/partner-a/sso?SAMLRequest="+url.QueryEscape(request))
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "not assigned") {
		t.Fatalf("cross-profile status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func newAdminServer(t *testing.T) *echo.Echo {
	t.Helper()
	return newAdminServerWith(t, samlmemory.NewSamlServiceProviderRepository())
}

// newAdminServerWith は、テストが SP を直接置いた保存先で管理 API を組み立てる。
func newAdminServerWith(t *testing.T, spRepo samlports.SamlServiceProviderRepository) *echo.Echo {
	t.Helper()
	keyStore, err := testing_keys.NewDefaultTenantKeyStore()
	if err != nil {
		t.Fatal(err)
	}
	return newAdminServerWithKeys(t, spRepo, keyStore)
}

// newAdminServerWithKeys は、プロファイルの作成が鍵を作る鍵ストアを指定して管理 API を組み立てる。
func newAdminServerWithKeys(t *testing.T, spRepo samlports.SamlServiceProviderRepository, keyStore signingports.KeyStore) *echo.Echo {
	t.Helper()
	userRepo := idmanagement.NewMemoryModule().UserRepo
	_ = userRepo.Save(context.Background(), &userdomain.User{
		ID:                "admin-1",
		TenantID:          tenancydomain.DefaultTenantID,
		PreferredUsername: "admin@example.com",
		Roles:             []string{"admin"},
	})
	e := echo.New()
	httpadapter.Register(e, httpadapter.Deps{
		Issuer:   "https://idp.example",
		Contract: spec.CurrentRuntimeContract(), Saml: saml.Module{SPRepo: spRepo},
		UserRepo:         userRepo,
		AuthnResolver:    stubResolver{ctx: &authdomain.AuthenticationContext{UserID: "admin-1"}},
		FederationSigner: signingkeys.Module{KeyStore: keyStore}.FederationSigner(),
	})
	return e
}

func doJSON(e *echo.Echo, method, target, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, defaultRealmPath(target), strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec
}

func doAdminJSON(e *echo.Echo, method, target, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, defaultRealmPath(target), strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "https://idp.example")
	req.Header.Set("X-Csrf-Token", "csrf")
	req.Header.Set("Cookie", "idmagic_csrf=csrf")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec
}

func TestAdminIDPProfileCRUDAndCanonicalEndpoints(t *testing.T) {
	e := newAdminServer(t)
	const path = "/api/admin/v1/saml/idp-profiles"
	create := doAdminJSON(e, http.MethodPost, path, `{"name":"Partner trust","mode":"dedicated"}`)
	if create.Code != http.StatusCreated {
		t.Fatalf("create status=%d body=%s", create.Code, create.Body.String())
	}
	body := create.Body.String()
	if !strings.Contains(body, `"mode":"dedicated"`) ||
		!strings.Contains(body, `/saml/idp/`) ||
		!strings.Contains(body, `/metadata`) {
		t.Fatalf("create response missing profile endpoints: %s", body)
	}
	var created struct {
		Profile samldomain.SamlIdentityProviderProfile `json:"profile"`
	}
	if err := json.Unmarshal(create.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.Profile.ProfileID == "" || created.Profile.ProfileID == samldomain.DefaultIDPProfileID {
		t.Fatalf("generated profile ID = %q", created.Profile.ProfileID)
	}
	if rec := get(e, path); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), `"profile_id":"default"`) ||
		!strings.Contains(rec.Body.String(), created.Profile.ProfileID) {
		t.Fatalf("list status=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec := doAdminJSON(e, http.MethodDelete, path+"/"+created.Profile.ProfileID, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("delete status=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec := doAdminJSON(e, http.MethodDelete, path+"/default", ""); rec.Code != http.StatusConflict {
		t.Fatalf("delete default status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestAdminServiceProvider_CRUD(t *testing.T) {
	e := newAdminServer(t)
	profileCreate := doAdminJSON(e, http.MethodPost, "/api/admin/v1/saml/idp-profiles", `{"name":"Partner trust","mode":"shared"}`)
	if profileCreate.Code != http.StatusCreated {
		t.Fatalf("create profile status=%d body=%s", profileCreate.Code, profileCreate.Body.String())
	}
	var profileResponse struct {
		Profile samldomain.SamlIdentityProviderProfile `json:"profile"`
	}
	if err := json.Unmarshal(profileCreate.Body.Bytes(), &profileResponse); err != nil {
		t.Fatal(err)
	}

	const path = "/api/admin/v1/saml/service-providers"
	body := `{"entity_id":"https://sp.example.com","idp_profile_id":"` + profileResponse.Profile.ProfileID +
		`","acs_urls":["https://sp.example.com/acs"],` +
		`"claim_policy":{"name_id":{"format":"urn:oasis:names:tc:SAML:2.0:nameid-format:persistent","source_attribute":"user_id"}}}`

	if rec := doJSON(e, http.MethodPost, path, body); rec.Code != http.StatusCreated {
		t.Fatalf("create status=%d body=%s", rec.Code, rec.Body.String())
	}
	updateWithoutProfile := `{"entity_id":"https://sp.example.com","acs_urls":["https://sp.example.com/acs"],` +
		`"claim_policy":{"name_id":{"format":"urn:oasis:names:tc:SAML:2.0:nameid-format:persistent","source_attribute":"user_id"}}}`
	if rec := doJSON(e, http.MethodPost, path, updateWithoutProfile); rec.Code != http.StatusOK {
		t.Fatalf("update status=%d, want 200", rec.Code)
	}
	if rec := get(e, path); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), "https://sp.example.com") ||
		!strings.Contains(rec.Body.String(), `"idp_profile_id":"`+profileResponse.Profile.ProfileID+`"`) {
		t.Fatalf("list status=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec := doJSON(e, http.MethodDelete, path+"?entity_id="+url.QueryEscape("https://sp.example.com"), ""); rec.Code != http.StatusNoContent {
		t.Fatalf("delete status=%d, want 204", rec.Code)
	}
	if rec := get(e, path); strings.Contains(rec.Body.String(), "https://sp.example.com") {
		t.Fatalf("SP still present after delete: %s", rec.Body.String())
	}
}

func TestAdminServiceProvider_RejectsInvalid(t *testing.T) {
	e := newAdminServer(t)
	// acs_urls 欠落。
	body := `{"entity_id":"https://sp.example.com","claim_policy":{"name_id":{"format":"f","source_attribute":"user_id"}}}`
	rec := doJSON(e, http.MethodPost, "/api/admin/v1/saml/service-providers", body)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d, want 400", rec.Code)
	}
	if contentType := rec.Header().Get("Content-Type"); contentType != support.ProblemContentType {
		t.Fatalf("Content-Type=%q, want %q", contentType, support.ProblemContentType)
	}
	if !strings.Contains(rec.Body.String(), "urn:idmagic:error:invalid_request") {
		t.Fatalf("unexpected body=%s", rec.Body.String())
	}
}

func TestAdminServiceProvider_RejectsUnsupportedSignedAuthnRequests(t *testing.T) {
	e := newAdminServer(t)
	body := `{"entity_id":"https://sp.example.com","acs_urls":["https://sp.example.com/acs"],` +
		`"want_authn_requests_signed":true,` +
		`"claim_policy":{"name_id":{"format":"urn:oasis:names:tc:SAML:2.0:nameid-format:persistent","source_attribute":"user_id"}}}`
	if rec := doJSON(e, http.MethodPost, "/api/admin/v1/saml/service-providers", body); rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d, want 400", rec.Code)
	}
}

// 参照も削除も access_denied で拒否し、拒否した削除は SP を消さない。
//
//spec:covers EX-SAML-005-04: admin のロールを持たない利用者の SP の管理は 403 の access_denied で拒否され、SP は残る
func TestAdminServiceProvider_ForbiddenForNonAdmin(t *testing.T) {
	e, _, spRepo := newServerWithRepository(t, &authdomain.AuthenticationContext{UserID: "user-1"}) // 非 admin
	if rec := get(e, "/api/admin/v1/saml/service-providers"); rec.Code != http.StatusForbidden ||
		!strings.Contains(rec.Body.String(), "urn:idmagic:error:access_denied") {
		t.Fatalf("list status=%d body=%s, want 403 access_denied", rec.Code, rec.Body.String())
	}
	deleted := doAdminJSON(e, http.MethodDelete, "/api/admin/v1/saml/service-providers?entity_id=https://sp.example.com", "")
	if deleted.Code != http.StatusForbidden || !strings.Contains(deleted.Body.String(), "urn:idmagic:error:access_denied") {
		t.Fatalf("delete status=%d body=%s, want 403 access_denied", deleted.Code, deleted.Body.String())
	}
	if sp, err := spRepo.FindByEntityID(context.Background(), tenancydomain.DefaultTenantID, "https://sp.example.com"); err != nil || sp == nil {
		t.Fatalf("拒否した削除で SP が消えた: sp=%v err=%v", sp, err)
	}
}

// defaultRealmPath は bare path を default テナントの正規ロケーション配下へ移す。
// bare path はどのテナントの正規ロケーションでもなくなったため、
// テストのリクエスト先も /realms/default 配下でなければ 404 になる。
func defaultRealmPath(path string) string {
	if strings.HasPrefix(path, "/realms/") {
		return path
	}
	return "/realms/default" + path
}
