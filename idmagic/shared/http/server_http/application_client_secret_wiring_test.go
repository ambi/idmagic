package server_http_test

// docs/modules/oauth2/features/client.md の REQ-OAUTH2-036 と REQ-OAUTH2-037 が宣言する
// 通常経路のうち、ApplicationCatalog の管理 API で追加発行、失効、ローテーションした
// シークレットで、OAuth2 のトークンエンドポイント群のクライアント認証が通るかを観測する。
//
// この具体例が言っているのは「どの資格情報で /token の認証に成功するか」なので、管理 API だけを
// 組み立てたカタログのテストでは観測できない。管理 API と、その結果を受け取るトークン
// エンドポイントを組み立て地点で結ぶ。管理 API の振る舞いそのものは ApplicationCatalog のテストが
// 確かめる。
//
// 発行された平文のシークレットは応答からしか得られない。保存層を覗いて組み立て直すと、
// 「一度だけ返す」という当の性質が観測から消える。

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	"github.com/labstack/echo/v5"

	"github.com/ambi/idmagic/idmagic/authentication"
	"github.com/ambi/idmagic/idmagic/idmanagement"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	"github.com/ambi/idmagic/idmagic/oauth2"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	"github.com/ambi/idmagic/idmagic/saml"
	httpadapter "github.com/ambi/idmagic/idmagic/shared/http/server_http"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/signingkeys/testing_keys"
	"github.com/ambi/idmagic/idmagic/signinpolicy"
	"github.com/ambi/idmagic/idmagic/tenancy"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	"github.com/ambi/idmagic/idmagic/wsfederation"
)

const clientSecretCSRF = "client-secret-wiring"

type clientSecretFixture struct {
	e      *echo.Echo
	events *[]spec.DomainEvent
}

func newClientSecretFixture(t *testing.T) *clientSecretFixture {
	t.Helper()
	now := time.Now().UTC()
	users := idmanagement.NewPostgresModule(rows.Isolated(t)).UserRepo
	mustSave(t, testing_put.User(context.Background(), users, &userdomain.User{
		ID: rows.ID("admin"), TenantID: tenancydomain.DefaultTenantID, PreferredUsername: "admin",
		PasswordHash: "unused", Roles: []string{"admin"}, CreatedAt: now, UpdatedAt: now,
	}))
	tenants := tenancy.NewPostgresModule(rows.Isolated(t)).TenantRepo
	if err := testing_tenant.Put(context.Background(), tenants, &tenancydomain.Tenant{
		DisplayName: "Tenant", CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(), ID: tenancydomain.DefaultTenantID, Realm: tenancydomain.DefaultRealm,
		Status: tenancydomain.TenantStatusActive,
	}); err != nil {
		t.Fatal(err)
	}
	keyStore, err := testing_keys.NewDefaultTenantKeyStore(t, rows.Isolated(t))
	if err != nil {
		t.Fatal(err)
	}
	signer := oauth2.NewJWTSigner("http://idp.test", keyStore)
	policies := signinpolicy.NewPostgresModule(rows.Isolated(t))
	// 個別のサインインポリシーを保存しない構成を使う。
	policies.ApplicationRepo = nil
	events := &[]spec.DomainEvent{}
	e := echo.New()
	httpadapter.Register(e, httpadapter.Deps{
		Issuer:     "http://idp.test",
		TenantRepo: tenants,
		Emit:       func(event spec.DomainEvent) { *events = append(*events, event) },
		UserRepo:   users, GroupRepo: idmanagement.NewPostgresModule(rows.Isolated(t)).GroupRepo,
		Application: appModule(t), SignInPolicy: policies,
		Saml:         saml.Module{SPRepo: saml.NewPostgresModule(rows.Isolated(t)).SPRepo},
		WsFederation: wsfederation.NewPostgresModule(rows.Isolated(t)),
		OAuth2:       oauth2.NewPostgresModule(rows.Isolated(t)),
		KeyStore:     keyStore, TokenIssuer: signer, TokenIntrospector: signer,
		Authentication: authentication.Module{AuthnResolver: authentication.DemoHeaderResolver{}},
	})
	return &clientSecretFixture{e: e, events: events}
}

func (f *clientSecretFixture) admin(t *testing.T, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var payload []byte
	if body != nil {
		var err error
		if payload, err = json.Marshal(body); err != nil {
			t.Fatal(err)
		}
	}
	request := httptest.NewRequest(method, "/realms/default"+path, bytes.NewReader(payload))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", "http://idp.test")
	request.Header.Set("X-Demo-Sub", rows.ID("admin"))
	request.Header.Set(support.CSRFHeader, clientSecretCSRF)
	request.AddCookie(&http.Cookie{Name: support.CSRFCookie, Value: clientSecretCSRF})
	response := httptest.NewRecorder()
	f.e.ServeHTTP(response, request)
	return response
}

// createApplication は client_secret_basic で認証する confidential な OIDC アプリケーションを作り、
// その application id と client_id、最初のシークレットを返す。
func (f *clientSecretFixture) createApplication(t *testing.T) (applicationID, clientID, secret string) {
	t.Helper()
	response := f.admin(t, http.MethodPost, "/api/admin/v1/applications", map[string]any{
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
	return body.Application.ID, body.ClientID, body.ClientSecret
}

type secretCredential struct {
	CredentialID string  `json:"credential_id"`
	ExpiresAt    *string `json:"expires_at"`
	Status       string  `json:"status"`
}

func (f *clientSecretFixture) credentials(t *testing.T, applicationID string) []secretCredential {
	t.Helper()
	response := f.admin(t, http.MethodGet, "/api/admin/v1/applications/"+applicationID, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("detail status=%d body=%s", response.Code, response.Body.String())
	}
	var body struct {
		OIDC struct {
			Credentials []secretCredential `json:"secret_credentials"`
		} `json:"oidc"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body.OIDC.Credentials
}

func (f *clientSecretFixture) issueSecret(t *testing.T, applicationID string, days int) string {
	t.Helper()
	response := f.admin(t, http.MethodPost, "/api/admin/v1/applications/"+applicationID+"/oidc/client-secrets",
		map[string]any{"expires_in_days": days})
	if response.Code != http.StatusCreated {
		t.Fatalf("issue status=%d body=%s", response.Code, response.Body.String())
	}
	var body struct {
		ClientSecret string `json:"client_secret"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil || body.ClientSecret == "" {
		t.Fatalf("追加発行の応答が client_secret を運んでいない: %s", response.Body.String())
	}
	return body.ClientSecret
}

type rotatedSecret struct {
	ClientSecret string  `json:"client_secret"`
	GraceUntil   *string `json:"grace_until"`
	Credentials  []struct {
		CredentialID string `json:"credential_id"`
		Status       string `json:"status"`
		CreatedAt    string `json:"created_at"`
	} `json:"credentials"`
}

func (f *clientSecretFixture) rotateSecret(t *testing.T, applicationID string, graceDays int) rotatedSecret {
	t.Helper()
	response := f.admin(t, http.MethodPost, "/api/admin/v1/applications/"+applicationID+"/oidc/rotate-secret",
		map[string]any{"grace_days": graceDays})
	if response.Code != http.StatusOK || !strings.HasPrefix(response.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("rotate status=%d headers=%v body=%s", response.Code, response.Header(), response.Body.String())
	}
	var result rotatedSecret
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.ClientSecret == "" || len(result.Credentials) < 2 {
		t.Fatalf("ローテーションの応答が client_secret と資格情報一覧を運んでいない: %s", response.Body.String())
	}
	for _, credential := range result.Credentials {
		if at, err := time.Parse(time.RFC3339Nano, credential.CreatedAt); credential.CredentialID == "" || credential.Status == "" || err != nil || at.IsZero() {
			t.Fatalf("rotation credential=%+v", credential)
		}
	}
	return result
}

// authenticates は、そのシークレットでトークンエンドポイント群のクライアント認証が通るかを
// 返す。入口に `/introspect` を選ぶのは、この 1 つがグラント種別を要求しないためである。
// `/token` を使うと、認証が通ったかどうかとグラントが許可されているかどうかが同じ拒否に
// 混ざり、シークレットの有効性だけを読めない。
//
// 保存層のハッシュを突き合わせる形にはしない。照合を配線していない実装も通ってしまう。
func (f *clientSecretFixture) authenticates(t *testing.T, clientID, secret string) bool {
	t.Helper()
	form := url.Values{"token": {"not-a-real-token"}, "token_type_hint": {"access_token"}}
	request := httptest.NewRequest(http.MethodPost,
		"/realms/default/introspect", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.SetBasicAuth(clientID, secret)
	recorder := httptest.NewRecorder()
	f.e.ServeHTTP(recorder, request)
	if recorder.Code == http.StatusOK {
		return true
	}
	var problem struct {
		Error string `json:"error"`
	}
	_ = json.Unmarshal(recorder.Body.Bytes(), &problem)
	if problem.Error != "" && problem.Error != "invalid_client" {
		t.Fatalf("クライアント認証以外の理由で落ちた: status=%d body=%s",
			recorder.Code, recorder.Body.String())
	}
	return false
}

func (f *clientSecretFixture) countEvents(eventType string) int {
	count := 0
	for _, event := range *f.events {
		if event.EventType() == eventType {
			count++
		}
	}
	return count
}

func (f *clientSecretFixture) eventTypes() []string {
	types := make([]string, len(*f.events))
	for i, event := range *f.events {
		types[i] = event.EventType()
	}
	return types
}

// assertSecretEventsCarryNoSecret は、資格情報のイベントが平文も hash も運んでいない
// ことを、JSON 化した payload に対して確かめる。フィールドを列挙して読むと、後から
// 足されたフィールドで漏れても気づけない。
func assertSecretEventsCarryNoSecret(t *testing.T, events []spec.DomainEvent) {
	t.Helper()
	for _, event := range events {
		if !strings.HasPrefix(event.EventType(), "ClientSecret") {
			continue
		}
		encoded, err := json.Marshal(event)
		if err != nil {
			t.Fatal(err)
		}
		for _, forbidden := range []string{"secret_hash", "secretHash", "client_secret\"", "plaintext"} {
			if strings.Contains(string(encoded), forbidden) {
				t.Fatalf("%s が %q を運んでいる: %s", event.EventType(), forbidden, encoded)
			}
		}
	}
}

//spec:covers EX-OAUTH2-036-01: 追加発行は新しいシークレットを一度だけ返して既存の資格情報を変えず、新旧どちらでも /token の認証に成功し、以前の資格情報だけを失効させると以前だけが invalid_client になる。
func TestIssuingASecondClientSecretKeepsBothUsableUntilTheOldOneIsRevoked(t *testing.T) {
	t.Parallel()
	f := newClientSecretFixture(t)
	applicationID, clientID, legacySecret := f.createApplication(t)

	before := f.credentials(t, applicationID)
	if len(before) != 1 || before[0].Status != "active" || before[0].ExpiresAt != nil {
		t.Fatalf("追加発行前の資格情報=%+v, want 期限のない Active 1 件", before)
	}

	issued := f.issueSecret(t, applicationID, 90)
	if issued == legacySecret {
		t.Fatal("追加発行が既存のシークレットをそのまま返した")
	}

	// 追加発行は既存の資格情報の期限もステータスも動かさない。
	after := f.credentials(t, applicationID)
	if len(after) != 2 {
		t.Fatalf("追加発行後の資格情報=%+v, want 2 件", after)
	}
	var legacy *secretCredential
	for i := range after {
		if after[i].CredentialID == before[0].CredentialID {
			legacy = &after[i]
		}
	}
	if legacy == nil || legacy.Status != before[0].Status || legacy.ExpiresAt != nil {
		t.Fatalf("追加発行が既存の資格情報を変えた: before=%+v after=%+v", before[0], after)
	}

	// 新旧どちらでも認証に成功する。無停止の入れ替えはこれが成り立つときだけ言える。
	if !f.authenticates(t, clientID, legacySecret) {
		t.Fatal("追加発行で以前のシークレットが使えなくなった")
	}
	if !f.authenticates(t, clientID, issued) {
		t.Fatal("追加発行した新しいシークレットで認証できない")
	}

	// 以前の資格情報だけを失効させる。
	revoked := f.admin(t, http.MethodDelete,
		"/api/admin/v1/applications/"+applicationID+"/oidc/client-secrets/"+before[0].CredentialID, nil)
	if revoked.Code != http.StatusOK {
		t.Fatalf("revoke status=%d body=%s", revoked.Code, revoked.Body.String())
	}
	if f.authenticates(t, clientID, legacySecret) {
		t.Fatal("失効させたシークレットで認証できてしまう")
	}
	if !f.authenticates(t, clientID, issued) {
		t.Fatal("失効させていないシークレットまで使えなくなった")
	}

	assertSecretEventsCarryNoSecret(t, *f.events)
	for _, want := range []string{"ClientSecretIssued", "ClientSecretRevoked"} {
		if f.countEvents(want) == 0 {
			t.Fatalf("%s が発行されていない: %v", want, f.eventTypes())
		}
	}
}

//spec:covers EX-OAUTH2-037-01: ローテーションは新しいシークレットを一度だけ返し、grace_until までは新旧どちらでも認証でき、grace が無ければ以前のシークレットはその場で invalid_client になる。
//verify:operation RotateApplicationClientSecret: 200 JSON は新しいシークレット、猶予時刻と資格情報一覧を返し、猶予中は新旧が使える。
func TestRotatingAClientSecretHonoursTheGraceWindow(t *testing.T) {
	t.Parallel()
	f := newClientSecretFixture(t)
	applicationID, clientID, legacySecret := f.createApplication(t)

	rotated := f.rotateSecret(t, applicationID, 7)
	if rotated.ClientSecret == legacySecret {
		t.Fatal("ローテーションが以前のシークレットをそのまま返した")
	}
	if rotated.GraceUntil == nil {
		t.Fatalf("grace_days=7 のローテーションが grace_until を返さない: %+v", rotated)
	}

	// grace_until より前。猶予の意味は、両方が同時に通ることでしか読めない。
	if !f.authenticates(t, clientID, legacySecret) {
		t.Fatal("grace_until より前に以前のシークレットが使えなくなった")
	}
	if !f.authenticates(t, clientID, rotated.ClientSecret) {
		t.Fatal("ローテーションで得たシークレットで認証できない")
	}

	// grace_days=0 は grace_until を持たない。猶予の外側にいる状態がこれで作れる。
	// 時計を進める口は入口の外に無いので、境界の反対側はこの形で踏む。
	immediateFixture := newClientSecretFixture(t)
	immediateApplicationID, immediateClientID, immediateLegacySecret := immediateFixture.createApplication(t)
	immediate := immediateFixture.rotateSecret(t, immediateApplicationID, 0)
	if immediate.GraceUntil != nil {
		t.Fatalf("grace_days=0 が grace_until を返した: %+v", immediate)
	}
	if immediateFixture.authenticates(t, immediateClientID, immediateLegacySecret) {
		t.Fatal("猶予の外側にある以前のシークレットで認証できてしまう")
	}
	if !immediateFixture.authenticates(t, immediateClientID, immediate.ClientSecret) {
		t.Fatal("ローテーション後の新しいシークレットで認証できない")
	}

	for _, example := range []struct {
		fixture  *clientSecretFixture
		clientID string
	}{
		{fixture: f, clientID: clientID},
		{fixture: immediateFixture, clientID: immediateClientID},
	} {
		assertSecretEventsCarryNoSecret(t, *example.fixture.events)
		if example.fixture.countEvents("ClientSecretRotated") != 1 {
			t.Fatalf("ClientSecretRotated=%d 件, want 1: %v",
				example.fixture.countEvents("ClientSecretRotated"), example.fixture.eventTypes())
		}
		for _, event := range *example.fixture.events {
			rotatedEvent, ok := event.(*oauthdomain.ClientSecretRotated)
			if !ok {
				continue
			}
			if rotatedEvent.ActorUserID != rows.ID("admin") || rotatedEvent.ClientID != example.clientID {
				t.Fatalf("ClientSecretRotated が actor とクライアントを運んでいない: %+v", rotatedEvent)
			}
		}
	}
}
