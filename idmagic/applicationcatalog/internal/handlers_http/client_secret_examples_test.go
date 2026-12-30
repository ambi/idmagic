package handlers_http_test

// docs/modules/oauth2/features/client.md の REQ-OAUTH2-036 と REQ-OAUTH2-037 が宣言する
// クライアントのシークレットの管理を、カタログの管理 API から観測する。
//
// 発行したシークレットで /token の認証に成功するかは、カタログの管理 API と OAuth2 の
// トークンエンドポイントを結んだ振る舞いなので、組み立て地点のテストが確かめる。
//
// 発行された平文のシークレットは応答からしか得られない。保存層を覗いて組み立て直すと、
// 「一度だけ返す」という当の性質が観測から消える。

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	"github.com/ambi/idmagic/idmagic/shared/clock"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	"github.com/ambi/idmagic/idmagic/idmanagement"

	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"

	"github.com/labstack/echo/v5"

	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	"github.com/ambi/idmagic/idmagic/oauth2"

	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/signinpolicy"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

type secretExampleFixture struct {
	e       *echo.Echo
	clients oauthports.OAuth2ClientRepository
	events  *[]spec.DomainEvent
	csrf    string
	cookie  *http.Cookie
	oauth   oauth2.Module
}

func newSecretExampleFixture(t *testing.T) *secretExampleFixture {
	t.Helper()
	return newSecretExampleFixtureWithQuota(t, nil)
}

func newSecretExampleFixtureWithQuota(t *testing.T, quota tenantports.QuotaRepository) *secretExampleFixture {
	t.Helper()
	return newSecretExampleFixtureWithPolicy(t, quota, newCatalogSignInPolicyModule(t))
}

func newSecretExampleFixtureWithPolicy(t *testing.T, quota tenantports.QuotaRepository, policies signinpolicy.Module) *secretExampleFixture {
	t.Helper()
	now := clock.Now()
	users := idmModule(t).UserRepo
	_ = testing_put.User(context.Background(), users, &userdomain.User{
		ID: rows.ID("admin"), TenantID: tenancydomain.DefaultTenantID, PreferredUsername: "admin",
		PasswordHash: "unused", Roles: []string{"admin"}, CreatedAt: now, UpdatedAt: now,
	})

	tenants := tenants(t)
	if err := testing_tenant.Put(context.Background(), tenants, &tenancydomain.Tenant{
		ID: tenancydomain.DefaultTenantID, Realm: tenancydomain.DefaultRealm,
		DisplayName: "Default", CreatedAt: now, UpdatedAt: now,
		Status: tenancydomain.TenantStatusActive,
	}); err != nil {
		t.Fatal(err)
	}

	clients := oauth2Module(t).ClientRepo
	state := oauth2Module(t)
	state.ClientRepo = clients
	events := &[]spec.DomainEvent{}
	e := newCatalogServer(t, catalogServer{
		Emit:        func(event spec.DomainEvent) { *events = append(*events, event) },
		TenantRepo:  tenants,
		Application: newCatalogApplicationModule(t), SignInPolicy: policies,
		Saml:         samlModule(t),
		WsFederation: wsfedModule(t),
		OAuth2:       state,
		IdManagement: idmanagement.Module{UserRepo: users, GroupRepo: idmModule(t).GroupRepo},
		QuotaRepo:    quota,
	})
	csrf, cookie := appCSRF(t, e)
	return &secretExampleFixture{e: e, clients: clients, events: events, csrf: csrf, cookie: cookie, oauth: state}
}

// createApplication は client_secret_basic で認証する confidential な OIDC アプリケーションを
// 作り、その application id と client_id を返す。作成の応答が最初のシークレットを運ぶことも確かめる。
func (f *secretExampleFixture) createApplication(t *testing.T) (applicationID, clientID string) {
	t.Helper()
	response := adminJSON(t, f.e, http.MethodPost, "/api/admin/v1/applications", f.csrf, f.cookie,
		map[string]any{
			"name": "Billing", "type": "oidc",
			"redirect_uris": []string{"https://billing.example/callback"},
			"client_type":   "confidential", "token_endpoint_auth_method": "client_secret_basic",
		})
	if response.Code != http.StatusCreated {
		t.Fatalf("create status=%d body=%s", response.Code, response.Body.String())
	}
	var body struct {
		Application struct {
			ID string `json:"id"`
		} `json:"application"`
		ClientID     string `json:"client_id"`
		ClientSecret string `json:"client_secret"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.ClientID == "" || body.ClientSecret == "" {
		t.Fatalf("作成の応答が client_id と client_secret を運んでいない: %s", response.Body.String())
	}
	return body.Application.ID, body.ClientID
}

func (f *secretExampleFixture) issueSecret(t *testing.T, applicationID string, days int) string {
	t.Helper()
	response := adminJSON(t, f.e, http.MethodPost,
		"/api/admin/v1/applications/"+applicationID+"/oidc/client-secrets", f.csrf, f.cookie,
		map[string]any{"expires_in_days": days})
	if response.Code != http.StatusCreated {
		t.Fatalf("issue status=%d body=%s", response.Code, response.Body.String())
	}
	var body struct {
		ClientSecret string                      `json:"client_secret"`
		Credential   applicationSecretCredential `json:"credential"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Credential.Status != "active" || body.Credential.ExpiresAt == nil {
		t.Fatalf("追加発行した資格情報=%+v, want Active かつ expires_at あり", body.Credential)
	}
	expiresAt, err := time.Parse(time.RFC3339, *body.Credential.ExpiresAt)
	if err != nil {
		t.Fatalf("expires_at を時刻として読めない %q: %v", *body.Credential.ExpiresAt, err)
	}
	if delta := time.Until(expiresAt) - time.Duration(days)*24*time.Hour; delta > time.Hour || delta < -time.Hour {
		t.Fatalf("expires_at=%s は要求した %d 日後から %v ずれている", expiresAt, days, delta)
	}
	return body.ClientSecret
}

func (f *secretExampleFixture) credentials(t *testing.T, applicationID string) []applicationSecretCredential {
	t.Helper()
	response := adminJSON(t, f.e, http.MethodGet,
		"/api/admin/v1/applications/"+applicationID, f.csrf, f.cookie, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("detail status=%d body=%s", response.Code, response.Body.String())
	}
	var body struct {
		OIDC struct {
			Credentials []applicationSecretCredential `json:"secret_credentials"`
		} `json:"oidc"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body.OIDC.Credentials
}

func (f *secretExampleFixture) eventTypes() []string {
	types := make([]string, len(*f.events))
	for i, event := range *f.events {
		types[i] = event.EventType()
	}
	return types
}

func (f *secretExampleFixture) countEvents(eventType string) int {
	count := 0
	for _, event := range *f.events {
		if event.EventType() == eventType {
			count++
		}
	}
	return count
}

//spec:covers EX-OAUTH2-036-06: すでに Revoked の資格情報をもう一度失効させる要求は冪等に成功し、ClientSecretRevoked を重ねて発行しない。
func TestRevokingAnAlreadyRevokedClientSecretEmitsNoSecondEvent(t *testing.T) {
	f := newSecretExampleFixture(t)
	applicationID, _ := f.createApplication(t)
	before := f.credentials(t, applicationID)
	f.issueSecret(t, applicationID, 90)

	path := "/api/admin/v1/applications/" + applicationID +
		"/oidc/client-secrets/" + before[0].CredentialID
	if first := adminJSON(t, f.e, http.MethodDelete, path, f.csrf, f.cookie, nil); first.Code != http.StatusOK {
		t.Fatalf("1 回目の失効 status=%d body=%s", first.Code, first.Body.String())
	}
	afterFirst := f.countEvents("ClientSecretRevoked")
	if afterFirst != 1 {
		t.Fatalf("1 回目の失効で ClientSecretRevoked が %d 件: %v", afterFirst, f.eventTypes())
	}

	if second := adminJSON(t, f.e, http.MethodDelete, path, f.csrf, f.cookie, nil); second.Code != http.StatusOK {
		t.Fatalf("2 回目の失効 status=%d body=%s", second.Code, second.Body.String())
	}
	if got := f.countEvents("ClientSecretRevoked"); got != afterFirst {
		t.Fatalf("冪等な再失効が ClientSecretRevoked を %d 件へ増やした: %v", got, f.eventTypes())
	}
}
