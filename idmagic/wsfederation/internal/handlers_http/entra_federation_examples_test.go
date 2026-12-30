package handlers_http_test

// Entra のドメインフェデレーションを管理 API で構成し、Entra が送る形の受動的な要求と RST に、
// Entra が受け入れる Assertion を返すことを観測する。

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	testapps "github.com/ambi/idmagic/idmagic/application/testing_applications"

	"github.com/ambi/idmagic/idmagic/wsfederation"
	"github.com/jackc/pgx/v5"

	"github.com/ambi/idmagic/idmagic/shared/clock"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	"github.com/beevik/etree"

	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	wsfeddomain "github.com/ambi/idmagic/idmagic/wsfederation/domain"

	"github.com/labstack/echo/v5"
)

const (
	entraRealm       = "urn:federation:MicrosoftOnline"
	entraReply       = "https://login.microsoftonline.com/login.srf"
	fabrikamIssuer   = "http://fabrikam.com/adfs/services/trust/"
	contosoIssuer    = "urn:idmagic:entra:contoso.com"
	immutableIDClaim = "ImmutableID"
	// entraAppID は、テストの Microsoft 365 のアプリである。連携はアプリが所有するので、サーバーは最初から
	// このアプリのドメインのない連携を持つ。
	entraAppID = "3f6e3d0a-5b1c-4c8e-9a2d-7e5f6a1b2c3d"
	// entraPassivePath は、テストのアプリの受動のエンドポイントである。
	entraPassivePath = "/wsfed/entra/" + entraAppID
	// entraDomainsAPI は、テストのアプリの連携のドメインの管理 API である。
	entraDomainsAPI = "/api/admin/v1/wsfed/entra-federations/" + entraAppID + "/domains"
)

// switchResolver は、テストが行為者を差し替えられる AuthnResolver である。
type switchResolver struct {
	current **authdomain.AuthenticationContext
}

func (s switchResolver) Resolve(context.Context, authdomain.Headers) (*authdomain.AuthenticationContext, error) {
	return *s.current, nil
}

// entraUser の sourceAnchor は、Entra の利用者の ImmutableID と同じ文字列であり、そのまま NameID になる。
// 空の sourceAnchor は、属性を持たない利用者を表す。
type entraUser struct {
	id, upn, sourceAnchor string
}

var (
	entraAlice = entraUser{rows.ID("alice-1"), "alice@contoso.com", "/xmWb4aLEdC0LQDAT8lk/w=="}
	// サブドメインの利用者は、親のドメインの IssuerUri で発行される。
	entraCarol = entraUser{rows.ID("carol-1"), "carol@corp.contoso.com", "ESIzRFVmd4iZqrvM3e7/AA=="}
	// Entra Connect は文字列の sourceAnchor（employeeID など）をそのまま ImmutableID にする。
	entraDave = entraUser{rows.ID("dave-1"), "dave@fabrikam.com", "E-00042"}
	// フェデレーションしていないドメインの利用者。
	entraEve = entraUser{rows.ID("eve-1"), "eve@example.org", "8PHy8/T19vf4+fr7/P3+/w=="}
	// フェデレーションしていないドメインの管理者は、sourceAnchor を持たない。
	entraAdmin = entraUser{rows.ID("admin-1"), "admin@local.example", ""}
)

// protectedSourceAnchor は、Entra の sourceAnchor に使える属性の定義である。
func protectedSourceAnchor() userdomain.UserAttributeDef {
	return userdomain.UserAttributeDef{
		Key: "object_guid", Type: idmdomain.AttributeTypeString, Unique: true,
		Visibility: idmdomain.AttrVisibilityAdminReadable,
	}
}

// entraServer は、Entra のテストのサーバーと、行為者と属性スキーマを差し替える関数である。
type entraServer struct {
	e      *echo.Echo
	events *[]spec.DomainEvent
	actAs  func(userID string)
	schema func(def userdomain.UserAttributeDef)
}

// newEntraServerWith は、User と属性スキーマを組み立て地点と同じく一つの IdManagement のモジュールで
// 持ち、users を保存したサーバーを返す。行為者は最初は管理者である。
func newEntraServerWith(t *testing.T, def userdomain.UserAttributeDef, users ...entraUser) entraServer {
	t.Helper()
	return newEntraServerConfigured(t, def, nil, users...)
}

func newEntraServerConfigured(t *testing.T, def userdomain.UserAttributeDef, configure func(*wsfedServer), users ...entraUser) entraServer {
	t.Helper()
	ctx := context.Background()
	current := &authdomain.AuthenticationContext{UserID: entraAdmin.id, AuthTime: clock.Now().Unix()}
	identity := idmModule(t)
	saveSchema := func(def userdomain.UserAttributeDef) {
		if err := testing_put.UserAttributeSchema(ctx, identity.AttrSchemaRepo, &userdomain.TenantUserAttributeSchema{
			TenantID: tenancydomain.DefaultTenantID, Attributes: []userdomain.UserAttributeDef{def},
		}); err != nil {
			t.Fatal(err)
		}
	}
	saveSchema(def)
	e, events, _ := newServerWithSigner(t, nil, func(s *wsfedServer) {
		for _, u := range append([]entraUser{entraAdmin}, users...) {
			user := &userdomain.User{ID: u.id, TenantID: tenancydomain.DefaultTenantID, PreferredUsername: u.upn}
			if u == entraAdmin {
				user.Roles = []string{"admin"}
			}
			if u.sourceAnchor != "" {
				anchor := u.sourceAnchor
				user.Attributes = map[string]userdomain.AttributeValue{
					"object_guid": {Type: idmdomain.AttributeTypeString, String: &anchor},
				}
			}
			seedUser(t, identity.UserRepo, user)
		}
		s.AttrSchemaRepo = identity.AttrSchemaRepo
		s.UserRepo = identity.UserRepo
		s.AuthnResolver = switchResolver{current: &current}
		seedEntraRelyingParty(t)
		if configure != nil {
			configure(s)
		}
	})
	return entraServer{
		e: e, events: events, schema: saveSchema,
		actAs: func(userID string) {
			current = &authdomain.AuthenticationContext{UserID: userID, AuthTime: clock.Now().Unix(), AMR: []string{"pwd"}}
		},
	}
}

func configureEntra(e *echo.Echo, body string) *httptest.ResponseRecorder {
	return doJSON(e, http.MethodPost, entraDomainsAPI, body)
}

// seedEntraRelyingParty は、Microsoft 365 のアプリの登録が作る、テストのアプリのドメインのない
// Entra の連携を保存先へ置く。登録は Application が所有するので、このモジュールのテストは保存先へ
// 直接置く。アプリのアクセスの判定は、組み立ての既定どおりすべての利用者を許可する。
func seedEntraRelyingParty(t *testing.T) {
	t.Helper()
	// 1 件のテストが複数のサーバーを組み立てても、連携は 1 回だけ作る。
	existing, err := testapps.Module(rows.Isolated(t)).Repo.FindByID(t.Context(), tenancydomain.DefaultTenantID, entraAppID)
	if err != nil {
		t.Fatal(err)
	}
	if existing != nil {
		return
	}
	seedWsFedApplication(t, entraAppID, wsfeddomain.EntraRealm)
	inTx(t, func(tx pgx.Tx) error {
		return wsfederation.CreateEntraInTx(t.Context(), tx, tenancydomain.DefaultTenantID, entraAppID, contosoTenantID)
	})
}

// newEntraServer は、contoso.com と fabrikam.com を管理 API でフェデレーションしたサーバーと、
// 行為者を差し替える関数を返す。
func newEntraServer(t *testing.T) (*echo.Echo, *[]spec.DomainEvent, func(userID string)) {
	t.Helper()
	s := newEntraServerWith(t, protectedSourceAnchor(), entraAlice, entraCarol, entraDave, entraEve)
	for _, body := range []string{
		`{"domain":"contoso.com","source_anchor_attribute":"object_guid"}`,
		`{"domain":"fabrikam.com","issuer_uri":"` + fabrikamIssuer + `","source_anchor_attribute":"object_guid"}`,
	} {
		if rec := configureEntra(s.e, body); rec.Code != http.StatusCreated {
			t.Fatalf("configure %s: status=%d body=%s", body, rec.Code, rec.Body.String())
		}
	}
	*s.events = nil
	return s.e, s.events, s.actAs
}

// entraRST は、Entra のリッチクライアントが送る AppliesTo の RST を作る。
func entraRST(t *testing.T, messageID, upn string) string {
	t.Helper()
	out := strings.Replace(wsTrustRST(clock.Now(), messageID, entraRealm),
		"https://idp.example/realms/default/trust/usernamemixed", "https://idp.example/realms/default"+entraPassivePath+"/trust/usernamemixed", 1)
	if !strings.Contains(out, "<o:Username>alice</o:Username>") {
		t.Fatal("RST にユーザー名の要素が無い")
	}
	return strings.Replace(out, "<o:Username>alice</o:Username>", "<o:Username>"+upn+"</o:Username>", 1)
}

// entraAssertion は、受動的な応答か RSTR から SAML 1.1 の Assertion を取り出す。
func entraAssertion(t *testing.T, body string, passive bool) *etree.Element {
	t.Helper()
	xml := body
	if passive {
		xml = wresultFromPassiveForm(t, body)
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

func attributeValue(assertion *etree.Element, name string) string {
	for _, attr := range assertion.FindElements("./AttributeStatement/Attribute") {
		if attr.SelectAttrValue("AttributeName", "") == name {
			if value := attr.FindElement("./AttributeValue"); value != nil {
				return value.Text()
			}
		}
	}
	return ""
}

//spec:covers REQ-WSFEDERATION-002: Entra が送る wtrealm の受動的な要求に、利用者の UPN のドメインの IssuerUri を発行者とし、audience を urn:federation:MicrosoftOnline とし、ImmutableID を NameID と ImmutableID のクレームに、UPN を UPN のクレームに持つ Assertion を login.srf へ返すこと。
//spec:covers REQ-WSFEDERATION-004: Entra の AppliesTo の RST に、利用者の UPN のドメインの IssuerUri を発行者とし、audience を urn:federation:MicrosoftOnline とする同じ形の Assertion を返すこと。
//spec:covers ENTRA-FED-REALM, ENTRA-FED-ISSUER, ENTRA-FED-NAMEID, ENTRA-CLAIMS-USER, ENTRA-MULTIDOMAIN-SUBDOMAIN: Entra の realm の受動的な要求と RST に、ドメイン（サブドメインは親のドメイン）の IssuerUri を発行者とし、Entra を audience とし、ImmutableID を NameID と ImmutableID のクレームに、UPN を UPN のクレームに持つ Assertion を返すこと。
func TestEntraFederation_IssuesForTheRealmEntraSendsWithTheDomainIssuer(t *testing.T) {
	for _, tc := range []struct {
		user       entraUser
		wantIssuer string
	}{
		{entraAlice, contosoIssuer},
		{entraCarol, contosoIssuer},
		{entraDave, fabrikamIssuer},
	} {
		for _, passive := range []bool{true, false} {
			name := tc.user.upn + "/active"
			if passive {
				name = tc.user.upn + "/passive"
			}
			t.Run(name, func(t *testing.T) {
				e, _, actAs := newEntraServer(t)
				actAs(tc.user.id)
				var body string
				if passive {
					rec := get(e, entraPassivePath+"?wa=wsignin1.0&wtrealm="+entraRealm+"&wctx=entra-ctx")
					if rec.Code != http.StatusOK {
						t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
					}
					if !strings.Contains(rec.Body.String(), `action="`+entraReply+`"`) {
						t.Fatalf("form does not post to %s: %s", entraReply, rec.Body.String())
					}
					body = rec.Body.String()
				} else {
					rec := postWsTrustSOAPTo(e, defaultRealmPath(entraPassivePath+"/trust/usernamemixed"), entraRST(t, "urn:uuid:entra-"+tc.user.id, tc.user.upn))
					if rec.Code != http.StatusOK {
						t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
					}
					body = rec.Body.String()
				}
				assertion := entraAssertion(t, body, passive)
				if got := assertion.SelectAttrValue("Issuer", ""); got != tc.wantIssuer {
					t.Fatalf("Issuer = %q, want %q", got, tc.wantIssuer)
				}
				if got := assertion.FindElement("./Conditions/AudienceRestrictionCondition/Audience"); got == nil || got.Text() != entraRealm {
					t.Fatalf("Audience = %v, want %q", got, entraRealm)
				}
				if got := assertion.FindElement("./AttributeStatement/Subject/NameIdentifier"); got == nil || got.Text() != tc.user.sourceAnchor {
					t.Fatalf("NameIdentifier = %v, want %q", got, tc.user.sourceAnchor)
				}
				if got := attributeValue(assertion, "UPN"); got != tc.user.upn {
					t.Fatalf("UPN = %q, want %q", got, tc.user.upn)
				}
				if got := attributeValue(assertion, immutableIDClaim); got != tc.user.sourceAnchor {
					t.Fatalf("ImmutableID = %q, want %q", got, tc.user.sourceAnchor)
				}
			})
		}
	}
}

//spec:covers REQ-WSFEDERATION-002: UPN がフェデレーションしたどのドメインにも属さない利用者には、500 で拒否して WsFedSignInRejected を発行し、トークンを発行しないこと。
//spec:covers REQ-WSFEDERATION-004: UPN がフェデレーションしたどのドメインにも属さない利用者の RST は、500 で拒否して WsTrustTokenRejected を発行し、トークンを発行しないこと。
func TestEntraFederation_RefusesAUserOutsideTheFederatedDomains(t *testing.T) {
	e, events, actAs := newEntraServer(t)
	actAs(entraEve.id)
	passive := get(e, entraPassivePath+"?wa=wsignin1.0&wtrealm="+entraRealm)
	if passive.Code != http.StatusInternalServerError || !hasEvent(*events, "WsFedSignInRejected") {
		t.Fatalf("passive status=%d body=%s events=%v, want 500 and WsFedSignInRejected", passive.Code, passive.Body.String(), *events)
	}
	assertNoPassiveTokenIssued(t, passive, *events)
	active := postWsTrustSOAPTo(e, defaultRealmPath(entraPassivePath+"/trust/usernamemixed"), entraRST(t, "urn:uuid:entra-eve", entraEve.upn))
	if active.Code != http.StatusInternalServerError || !hasEvent(*events, "WsTrustTokenRejected") {
		t.Fatalf("active status=%d body=%s, want 500 and WsTrustTokenRejected", active.Code, active.Body.String())
	}
	assertNoWsTrustTokenIssued(t, active, *events, 0)
}

//spec:covers REQ-WSFEDERATION-001: Entra の構成は、テナントに一つの urn:federation:MicrosoftOnline の RP にドメインと IssuerUri の組を足し、新しいドメインには 201、構成済みのドメインには 200 を返し、別のドメインと同じ IssuerUri を 400 の invalid_request で拒否すること。
//spec:covers ENTRA-MULTIDOMAIN-ISSUER-URI: 別のドメインと同じ IssuerUri の構成を拒否し、既存のドメインを残すこと。
func TestEntraFederation_KeepsOneRelyingPartyWithADomainPerIssuer(t *testing.T) {
	e, _, _ := newEntraServer(t)
	again := doJSON(e, http.MethodPost, entraDomainsAPI, `{"domain":"fabrikam.com","issuer_uri":"`+fabrikamIssuer+`","source_anchor_attribute":"object_guid"}`)
	if again.Code != http.StatusOK {
		t.Fatalf("reconfigure status=%d body=%s, want 200", again.Code, again.Body.String())
	}
	clash := doJSON(e, http.MethodPost, entraDomainsAPI, `{"domain":"northwind.com","issuer_uri":"`+fabrikamIssuer+`","source_anchor_attribute":"object_guid"}`)
	if clash.Code != http.StatusBadRequest || !strings.Contains(clash.Body.String(), "urn:idmagic:error:invalid_request") {
		t.Fatalf("clash status=%d body=%s, want 400 invalid_request", clash.Code, clash.Body.String())
	}
	list := get(e, "/api/admin/v1/wsfed/relying-parties").Body.String()
	if strings.Count(list, `"entra_profile"`) != 1 || !strings.Contains(list, `"wtrealm":"`+entraRealm+`"`) {
		t.Fatalf("want one Entra RP for %s: %s", entraRealm, list)
	}
	for _, want := range []string{`"domain":"contoso.com"`, `"domain":"fabrikam.com"`, `"issuer_uri":"` + fabrikamIssuer + `"`} {
		if !strings.Contains(list, want) {
			t.Fatalf("Entra RP missing %s: %s", want, list)
		}
	}
	if strings.Contains(list, "northwind.com") {
		t.Fatalf("refused domain was stored: %s", list)
	}
}
