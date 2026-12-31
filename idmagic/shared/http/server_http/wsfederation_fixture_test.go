package server_http_test

// WS-Federation とほかのモジュールの結線を確かめるテストが共有する組み立てである。
// WS-Federation に閉じた振る舞いは、WS-Federation のモジュールのテストが確かめる。

import (
	"context"
	"crypto/x509"
	"html"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/authentication"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	testapps "github.com/ambi/idmagic/idmagic/application/testing_applications"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	"github.com/beevik/etree"
	"github.com/labstack/echo/v5"

	appdomain "github.com/ambi/idmagic/idmagic/application/domain"
	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	claimdomain "github.com/ambi/idmagic/idmagic/claimmapping/domain"
	"github.com/ambi/idmagic/idmagic/idmanagement"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	"github.com/ambi/idmagic/idmagic/oauth2"
	httpadapter "github.com/ambi/idmagic/idmagic/shared/http/server_http"
	"github.com/ambi/idmagic/idmagic/shared/security/testing_passwords"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/signingkeys"
	"github.com/ambi/idmagic/idmagic/signingkeys/testing_keys"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
	"github.com/ambi/idmagic/idmagic/wsfederation"
	wsfeddomain "github.com/ambi/idmagic/idmagic/wsfederation/domain"
)

const (
	wsfedIssuer   = "https://idp.example"
	wsfedRealm    = "urn:idmagic:demo-rp"
	wsfedPassword = "correct-password"

	wsfedEntraRealm   = "urn:federation:MicrosoftOnline"
	wsfedEntraAppID   = "3f6e3d0a-5b1c-4c8e-9a2d-7e5f6a1b2c3d"
	wsfedEntraTenant  = "0f1e2d3c-4b5a-6978-8796-a5b4c3d2e1f0"
	wsfedEntraPassive = "/wsfed/entra/" + wsfedEntraAppID
	wsfedEntraDomains = "/api/admin/v1/wsfed/entra-federations/" + wsfedEntraAppID + "/domains"
	wsfedEntraContoso = `{"domain":"contoso.com","source_anchor_attribute":"object_guid"}`
)

// wsfedResolver は、テストが差し替えられる認証の文脈を返す AuthnResolver である。
type wsfedResolver struct {
	current **authdomain.AuthenticationContext
}

func (r wsfedResolver) Resolve(context.Context, authdomain.Headers) (*authdomain.AuthenticationContext, error) {
	return *r.current, nil
}

// wsfedSigner は、default テナントの XML 署名鍵を持つ鍵置き場と、その時点で署名に使う証明書を返す。
func wsfedSigner(t *testing.T) (signingkeys.Module, *x509.Certificate) {
	t.Helper()
	store, err := testing_keys.NewDefaultTenantKeyStore(t, rows.Isolated(t))
	if err != nil {
		t.Fatal(err)
	}
	module := signingkeys.Module{KeyStore: store}
	signer, err := module.FederationSigner().Resolve(wsfedTenantContext())
	if err != nil {
		t.Fatal(err)
	}
	return module, signer.Certificate()
}

func wsfedTenantContext() context.Context {
	return tenantports.WithTenant(context.Background(), &tenancydomain.Tenant{DisplayName: "Tenant", CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(), ID: tenancydomain.DefaultTenantID}, wsfedIssuer+"/realms/default", "/realms/default")
}

// newWsFedStack は、RP を一つと、パスワードを持つ alice（user-1）を置き、ログインセッションのない
// 組み立てを組み立て地点の Register で作る。configure は Register の直前に依存を足す。返す証明書は、
// RP が応答を検証する IdP の署名の証明書である。
func newWsFedStack(t *testing.T, configure ...func(*httpadapter.Deps)) (*echo.Echo, *[]spec.DomainEvent, *x509.Certificate) {
	t.Helper()
	var authn *authdomain.AuthenticationContext
	captured := &[]spec.DomainEvent{}
	module := wsfederation.NewPostgresModule(rows.Isolated(t))
	if err := module.RPRepo.Create(context.Background(), &wsfeddomain.WsFedRelyingParty{
		TenantID: tenancydomain.DefaultTenantID, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(), Wtrealm: wsfedRealm, ReplyURLs: []string{"https://rp.example/wsfed"},
		ClaimPolicy: claimdomain.ClaimMappingPolicy{
			NameID: claimdomain.NameIdConfiguration{Format: "urn:oasis:names:tc:SAML:2.0:nameid-format:persistent", SourceAttribute: "user_id"},
			Rules: []claimdomain.ClaimMappingRule{
				{ClaimType: "http://schemas.xmlsoap.org/claims/UPN", Source: claimdomain.ClaimSourceUserAttribute, SourceKey: "preferred_username", Required: true},
			},
		},
	}); err != nil {
		t.Fatal(err)
	}
	identity := idmanagement.NewPostgresModule(rows.Isolated(t))
	hasher := testing_passwords.NewHasher()
	passwordHash, err := hasher.Hash(wsfedPassword)
	if err != nil {
		t.Fatal(err)
	}
	sentinel, err := hasher.Hash("sentinel-password")
	if err != nil {
		t.Fatal(err)
	}
	if err := testing_put.User(context.Background(), identity.UserRepo, &userdomain.User{CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(), TenantID: tenancydomain.DefaultTenantID, ID: rows.ID("user-1"), PreferredUsername: "alice", PasswordHash: passwordHash}); err != nil {
		t.Fatal(err)
	}
	keys, certificate := wsfedSigner(t)
	deps := httpadapter.Deps{
		Issuer: wsfedIssuer, Contract: spec.CurrentRuntimeContract(),
		Emit:           func(event spec.DomainEvent) { *captured = append(*captured, event) },
		WsFederation:   module,
		UserRepo:       identity.UserRepo,
		AttrSchemaRepo: identity.AttrSchemaRepo,
		Authentication: authentication.Module{
			PasswordHasher: hasher, SentinelPasswordHash: sentinel, AuthnResolver: wsfedResolver{current: &authn},
		},
		OAuth2:           oauth2.Module{ClientAssertionReplayStore: oauth2.NewPostgresModule(rows.Isolated(t)).ClientAssertionReplayStore},
		SigningKeys:      keys,
		FederationSigner: keys.FederationSigner(),
	}
	for _, apply := range configure {
		apply(&deps)
	}
	e := echo.New()
	httpadapter.Register(e, deps)
	return e, captured, certificate
}

// wsfedEntraUser の sourceAnchor は、Entra の利用者の ImmutableID と同じ文字列である。
type wsfedEntraUser struct {
	id, upn, sourceAnchor string
}

var (
	wsfedEntraAdmin = wsfedEntraUser{rows.ID("admin-1"), "admin@local.example", ""}
	wsfedEntraAlice = wsfedEntraUser{rows.ID("alice-1"), "alice@contoso.com", "/xmWb4aLEdC0LQDAT8lk/w=="}
	// サブドメインの利用者は、親のドメインの IssuerUri で発行される。
	wsfedEntraCarol = wsfedEntraUser{rows.ID("carol-1"), "carol@corp.contoso.com", "ESIzRFVmd4iZqrvM3e7/AA=="}
)

// wsfedEntraStack は、Microsoft 365 のアプリとその連携を持つ組み立てと、行為者を差し替える関数である。
type wsfedEntraStack struct {
	e           *echo.Echo
	events      *[]spec.DomainEvent
	certificate *x509.Certificate
	actAs       func(userID string)
}

// newWsFedEntraStack は、Microsoft 365 のアプリ、そのドメインのない Entra の連携、users の割り当てを置き、
// 行為者を管理者にした組み立てを返す。configure は Register の直前に依存を足す。
func newWsFedEntraStack(t *testing.T, configure func(*httpadapter.Deps), users ...wsfedEntraUser) wsfedEntraStack {
	t.Helper()
	ctx := context.Background()
	current := &authdomain.AuthenticationContext{UserID: wsfedEntraAdmin.id, AuthTime: time.Now().Unix()}
	e, events, certificate := newWsFedStack(t, func(d *httpadapter.Deps) {
		if err := testing_put.UserAttributeSchema(ctx, d.AttrSchemaRepo, &userdomain.TenantUserAttributeSchema{
			TenantID: tenancydomain.DefaultTenantID,
			Attributes: []userdomain.UserAttributeDef{{
				Key: "object_guid", Type: idmdomain.AttributeTypeString, Unique: true, Visibility: idmdomain.AttrVisibilityAdminReadable,
			}},
		}); err != nil {
			t.Fatal(err)
		}
		all := append([]wsfedEntraUser{wsfedEntraAdmin}, users...)
		now := time.Now().UTC()
		d.Application = appModule(t)
		testapps.SeedUnlinked(t, rows.Isolated(t), &appdomain.Application{ //nolint:contextcheck,nolintlint // 準備の補助はテストの文脈から自分の文脈を作る。
			ID: wsfedEntraAppID, TenantID: tenancydomain.DefaultTenantID, Name: "Microsoft 365", Kind: appdomain.ApplicationFederated,
			Status: appdomain.ApplicationActive, CreatedAt: now, UpdatedAt: now,
			Protocol: &appdomain.ApplicationProtocol{Type: appdomain.ApplicationProtocolWsFed, Wtrealm: wsfedEntraRealm},
		})
		federateWsFedApplication(ctx, t, wsfedEntraAppID, wsfedEntraTenant)
		for _, u := range all {
			user := &userdomain.User{CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(), ID: u.id, TenantID: tenancydomain.DefaultTenantID, PreferredUsername: u.upn}
			if u == wsfedEntraAdmin {
				user.Roles = []string{"admin"}
			}
			if u.sourceAnchor != "" {
				anchor := u.sourceAnchor
				user.Attributes = map[string]userdomain.AttributeValue{"object_guid": {Type: idmdomain.AttributeTypeString, String: &anchor}}
			}
			if err := testing_put.User(ctx, d.UserRepo, user); err != nil {
				t.Fatal(err)
			}
			if err := d.Application.AssignmentRepo.Replace(ctx, &appdomain.ApplicationAssignment{
				TenantID: tenancydomain.DefaultTenantID, ApplicationID: wsfedEntraAppID, SubjectType: appdomain.AssignmentSubjectUser,
				SubjectID: u.id, Visibility: appdomain.AssignmentVisible, CreatedAt: now, UpdatedAt: now,
			}); err != nil {
				t.Fatal(err)
			}
		}
		d.Authentication.AuthnResolver = wsfedResolver{current: &current}
		if configure != nil {
			configure(d)
		}
	})
	return wsfedEntraStack{
		e: e, events: events, certificate: certificate,
		actAs: func(userID string) {
			current = &authdomain.AuthenticationContext{UserID: userID, AuthTime: time.Now().Unix(), AMR: []string{"pwd"}}
		},
	}
}

func wsfedDefaultRealmPath(path string) string {
	return "/realms/default" + path
}

func wsfedGet(e *echo.Echo, path string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, wsfedDefaultRealmPath(path), http.NoBody)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec
}

// wsfedConfigureEntra は、管理者の行為者でテストのアプリの連携にドメインを足す。
func wsfedConfigureEntra(e *echo.Echo, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, wsfedDefaultRealmPath(wsfedEntraDomains), strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec
}

func wsfedHasEvent(events []spec.DomainEvent, eventType string) bool {
	return wsfedCountEvents(events, eventType) > 0
}

func wsfedCountEvents(events []spec.DomainEvent, eventType string) int {
	count := 0
	for _, event := range events {
		if event.EventType() == eventType {
			count++
		}
	}
	return count
}

// wsfedAssertion は、自動 POST フォームの wresult か RSTR から Assertion を取り出す。
func wsfedAssertion(t *testing.T, body string, passive bool) *etree.Element {
	t.Helper()
	xml := body
	if passive {
		const marker = `name="wresult" value="`
		_, after, ok := strings.Cut(body, marker)
		end := strings.Index(after, `"`)
		if !ok || end < 0 {
			t.Fatalf("wresult hidden input missing: %s", body)
		}
		xml = html.UnescapeString(after[:end])
	}
	document := etree.NewDocument()
	if err := document.ReadFromString(xml); err != nil {
		t.Fatalf("parse token: %v", err)
	}
	assertion := document.FindElement("//Assertion")
	if assertion == nil {
		t.Fatalf("assertion missing: %s", body)
	}
	return assertion
}

// wsfedAssertionIDAttribute は SAML 1.1 と 2.0 で異なる ID 属性名を返す。
func wsfedAssertionIDAttribute(assertion *etree.Element) string {
	if assertion.SelectAttrValue("AssertionID", "") != "" {
		return "AssertionID"
	}
	return "ID"
}

// wsTrustUsernameTokenRST は、MessageID と UsernameToken を指定した、RP への有効な RST を作る。
func wsTrustUsernameTokenRST(messageID, username, password string) string {
	now := time.Now().UTC()
	return `<?xml version="1.0" encoding="utf-8"?>
<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"
  xmlns:a="http://www.w3.org/2005/08/addressing"
  xmlns:o="http://docs.oasis-open.org/wss/2004/01/oasis-200401-wss-wssecurity-secext-1.0.xsd"
  xmlns:u="http://docs.oasis-open.org/wss/2004/01/oasis-200401-wss-wssecurity-utility-1.0.xsd"
  xmlns:t="http://docs.oasis-open.org/ws-sx/ws-trust/200512"
  xmlns:wsp="http://schemas.xmlsoap.org/ws/2004/09/policy">
  <s:Header>
    <a:Action>http://docs.oasis-open.org/ws-sx/ws-trust/200512/RST/Issue</a:Action>
    <a:MessageID>` + messageID + `</a:MessageID>
    <a:To>https://idp.example/realms/default/trust/usernamemixed</a:To>
    <o:Security>
      <u:Timestamp>
        <u:Created>` + now.Format(time.RFC3339) + `</u:Created>
        <u:Expires>` + now.Add(5*time.Minute).Format(time.RFC3339) + `</u:Expires>
      </u:Timestamp>
      <o:UsernameToken>
        <o:Username>` + username + `</o:Username>
        <o:Password>` + password + `</o:Password>
      </o:UsernameToken>
    </o:Security>
  </s:Header>
  <s:Body>
    <t:RequestSecurityToken>
      <t:RequestType>http://docs.oasis-open.org/ws-sx/ws-trust/200512/Issue</t:RequestType>
      <wsp:AppliesTo>
        <a:EndpointReference>
          <a:Address>` + wsfedRealm + `</a:Address>
        </a:EndpointReference>
      </wsp:AppliesTo>
    </t:RequestSecurityToken>
  </s:Body>
</s:Envelope>`
}
