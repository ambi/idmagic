package server_http_test

// IdManagement の管理 API の操作が、ほかのモジュールの状態へ届く結線を確かめる。
// 管理 API の振る舞いそのものは IdManagement のテストが、IdManagement の経路だけで確かめる。

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/oauth2/testing_oauth2"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	signingdomain "github.com/ambi/idmagic/idmagic/signingkeys/domain"

	"github.com/ambi/idmagic/idmagic/shared/spec"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	"github.com/labstack/echo/v5"

	"github.com/ambi/idmagic/idmagic/authentication"
	recoverydomain "github.com/ambi/idmagic/idmagic/authentication/recovery/domain"
	recoveryports "github.com/ambi/idmagic/idmagic/authentication/recovery/ports"
	webauthndomain "github.com/ambi/idmagic/idmagic/authentication/webauthn/domain"
	webauthnports "github.com/ambi/idmagic/idmagic/authentication/webauthn/ports"
	"github.com/ambi/idmagic/idmagic/idmanagement"
	agentdomain "github.com/ambi/idmagic/idmagic/idmanagement/agent/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	"github.com/ambi/idmagic/idmagic/oauth2"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	httpadapter "github.com/ambi/idmagic/idmagic/shared/http/server_http"
	"github.com/ambi/idmagic/idmagic/shared/security/testing_passwords"
	"github.com/ambi/idmagic/idmagic/sharedsignals"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

// idmWiringServer は、X-Demo-Sub の管理者で IdManagement の管理 API を呼ぶ組み立てである。
type idmWiringServer struct {
	e      *echo.Echo
	csrf   string
	cookie *http.Cookie
}

// newIdmWiringServer は、admin と regular の User を置き、deps を組み立て地点で結線する。
// CSRF の組は Authentication のアカウントの経路から受け取る。
func newIdmWiringServer(t *testing.T, deps httpadapter.Deps) *idmWiringServer {
	t.Helper()
	users := idmanagement.NewPostgresModule(rows.Isolated(t)).WithPasswordHistory(authentication.PasswordHistoryWriterInTx).UserRepo
	now := time.Now().UTC()
	for _, user := range []*userdomain.User{
		{
			ID: rows.ID("admin"), TenantID: tenancydomain.DefaultTenantID, PreferredUsername: "admin", PasswordHash: "unused",
			Roles: []string{"admin"}, CreatedAt: now, UpdatedAt: now,
		},
		{
			ID: rows.ID(rows.ID("regular")), TenantID: tenancydomain.DefaultTenantID, PreferredUsername: "regular", PasswordHash: "unused",
			CreatedAt: now, UpdatedAt: now,
		},
	} {
		if err := testing_put.User(context.Background(), users, user); err != nil {
			t.Fatal(err)
		}
	}
	deps.Issuer = "http://idp.test"
	deps.UserRepo = users
	deps.Authentication.AuthnResolver = authentication.DemoHeaderResolver{}
	if deps.OAuth2.ClientRepo == nil {
		deps.OAuth2.ClientRepo = oauth2.NewPostgresModule(rows.Isolated(t)).ClientRepo
	}
	if deps.OAuth2.ConsentRepo == nil {
		deps.OAuth2.ConsentRepo = oauth2.NewPostgresModule(rows.Isolated(t)).ConsentRepo
	}
	if deps.IdManagement.AgentRepo == nil {
		deps.IdManagement.AgentRepo = idmanagement.NewPostgresModule(rows.Isolated(t)).AgentRepo
	}
	if deps.IdManagement.GroupRepo == nil {
		deps.IdManagement.GroupRepo = idmanagement.NewPostgresModule(rows.Isolated(t)).GroupRepo
	}
	e := echo.New()
	httpadapter.Register(e, deps)

	request := httptest.NewRequest(http.MethodGet, "/realms/default/api/auth/account", http.NoBody)
	request.Header.Set("X-Demo-Sub", rows.ID("admin"))
	response := httptest.NewRecorder()
	e.ServeHTTP(response, request)
	var body struct {
		CSRFToken string `json:"csrf_token"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil || response.Code != http.StatusOK {
		t.Fatalf("account status=%d body=%s err=%v", response.Code, response.Body.String(), err)
	}
	cookies := response.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("csrf cookie missing")
	}
	return &idmWiringServer{e: e, csrf: body.CSRFToken, cookie: cookies[0]}
}

// admin は、管理者として default テナントの path へ JSON の要求を送る。
func (s *idmWiringServer) admin(t *testing.T, method, path string, body any) *httptest.ResponseRecorder {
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
	request.Header.Set("X-Csrf-Token", s.csrf)
	request.Header.Set("X-Demo-Sub", rows.ID("admin"))
	request.AddCookie(s.cookie)
	response := httptest.NewRecorder()
	s.e.ServeHTTP(response, request)
	return response
}

// createdID は、作成の応答から id を読む。
func createdID(t *testing.T, response *httptest.ResponseRecorder) string {
	t.Helper()
	if response.Code != http.StatusCreated {
		t.Fatalf("create status=%d body=%s", response.Code, response.Body.String())
	}
	var created struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &created); err != nil || created.ID == "" {
		t.Fatalf("decode created id: %v body=%s", err, response.Body.String())
	}
	return created.ID
}

// credentialCascadeFixture は消去する利用者と、消去しない対照の利用者に、同じ形の資格情報を
// 置く。対照が無いと、sub で絞らず全件消す実装も同じように緑になる。
type credentialCascadeFixture struct {
	credentials webauthnports.WebAuthnCredentialRepository
	recovery    recoveryports.RecoveryCodeRepository
}

func (f *credentialCascadeFixture) seed(t *testing.T, sub string) {
	t.Helper()
	ctx := context.Background()
	now := time.Date(2026, 9, 8, 12, 0, 0, 0, time.UTC)
	label := "YubiKey " + sub
	if err := f.credentials.Create(ctx, &webauthndomain.WebAuthnCredential{
		CredentialID: "credential-" + sub, UserID: sub,
		PublicKey: "cG9zdC1xdWFudHVtLXB1YmxpYy1rZXk", Label: &label, CreatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := f.recovery.ReplaceAll(ctx, sub, []*recoverydomain.RecoveryCode{
		{UserID: sub, CodeHash: "hash-a-" + sub, GeneratedAt: now},
		{UserID: sub, CodeHash: "hash-b-" + sub, GeneratedAt: now},
	}); err != nil {
		t.Fatal(err)
	}
}

// counts は、その利用者にまだ引ける資格情報の数を返す。WebAuthn の側は
// BeginWebAuthnAssertion / FinishWebAuthnAssertion が ErrWebAuthnNoCredential を返すかどうかを
// 決める述語そのものである。
func (f *credentialCascadeFixture) counts(t *testing.T, sub string) (int, int) {
	t.Helper()
	ctx := context.Background()
	credentials, err := f.credentials.ListBySub(ctx, sub)
	if err != nil {
		t.Fatal(err)
	}
	codes, err := f.recovery.ListBySub(ctx, sub)
	if err != nil {
		t.Fatal(err)
	}
	return len(credentials), len(codes)
}

// 消去の到達先は、組み立て地点が Authentication の資格情報の消去を IdManagement の経路へ渡して
// 初めて届く。IdManagement のテストは消去を何もしないダブルで満たすので、写し漏れはここでだけ見える。
//
//spec:covers GDPR-ERASURE: 管理 API の消去要求が、Authentication が持つ WebAuthn 資格情報とリカバリコードまで届く。
func TestAdminUserAPIPurgeDestroysWebAuthnCredentialsAndRecoveryCodes(t *testing.T) {
	fixture := &credentialCascadeFixture{
		credentials: pgAuthn(t).WebAuthnCredentialRepo,
		recovery:    pgAuthn(t).RecoveryCodeRepo,
	}
	server := newIdmWiringServer(t, httpadapter.Deps{
		Authentication: authentication.Module{
			PasswordHasher:         testing_passwords.NewHasher(),
			WebAuthnCredentialRepo: fixture.credentials,
			RecoveryCodeRepo:       fixture.recovery,
		},
	})

	createdUser := createdID(t, server.admin(t, http.MethodPost, "/api/admin/v1/users", map[string]any{
		"preferred_username": "erasure-subject",
		"password":           "initial-password-9182",
		"email":              "erasure.subject@example.com",
	}))
	fixture.seed(t, createdUser)
	// 対照。消去要求の対象ではないので、資格情報は 1 つも減ってはならない。
	fixture.seed(t, rows.ID("regular"))

	if credentials, codes := fixture.counts(t, createdUser); credentials != 1 || codes != 2 {
		t.Fatalf("消去前の資格情報 webauthn=%d recovery=%d, want 1 と 2", credentials, codes)
	}

	del := server.admin(t, http.MethodDelete, "/api/admin/v1/users/"+createdUser+"?purge=true",
		map[string]any{"reason": "erasure request"})
	if del.Code != http.StatusNoContent {
		t.Fatalf("delete status=%d body=%s", del.Code, del.Body.String())
	}

	if credentials, codes := fixture.counts(t, createdUser); credentials != 0 || codes != 0 {
		t.Fatalf("消去後に残った資格情報 webauthn=%d recovery=%d, want どちらも 0", credentials, codes)
	}
	// credential id を知っていても引けない。
	if found, err := fixture.credentials.FindByCredentialID(
		context.Background(), "credential-"+createdUser,
	); err != nil || found != nil {
		t.Fatalf("消去後も credential id から引ける: %+v err=%v", found, err)
	}

	if credentials, codes := fixture.counts(t, rows.ID("regular")); credentials != 1 || codes != 2 {
		t.Fatalf("対照の利用者の資格情報が消えた webauthn=%d recovery=%d, want 1 と 2", credentials, codes)
	}
}

// **200 だけでは足りない。** 具体例が言うのは「レスポンスに含まれる」であって
// 「要求が通る」ではないので、同意を 1 件与えたうえで応答の中身を読み、
// プロフィールが呼び出し元のものであることまで確かめる。
//
// 本人のデータエクスポートの同意は、組み立て地点が OAuth2 の同意を IdManagement の表示値へ写して
// 渡す。IdManagement のテストは決まった同意を返すダブルを渡すので、OAuth2 に保存した同意が届くことは
// ここで確かめる。
//
//spec:covers EX-IDMANAGEMENT-018-01: 自己サービスのデータエクスポートが、呼び出し元のプロフィールと同意の一覧の両方を運ぶこと。
func TestAccountDataExport(t *testing.T) {
	clients := oauth2.NewPostgresModule(rows.Isolated(t)).ClientRepo
	consents := oauth2.NewPostgresModule(rows.Isolated(t)).ConsentRepo
	server := newIdmWiringServer(t, httpadapter.Deps{OAuth2: oauth2.Module{ClientRepo: clients, ConsentRepo: consents}})

	clientName := "Client One"
	if err := testing_oauth2.PutClient(context.Background(), clients, &oauthdomain.OAuth2Client{
		FapiProfile: oauthdomain.FapiNone, IDTokenSignedResponseAlg: signingdomain.SigAlgPS256, TenantID: tenancydomain.DefaultTenantID, ClientID: "client-1", ClientName: &clientName, ClientType: spec.ClientPublic,
		GrantTypes: []spec.GrantType{spec.GrantDeviceCode}, TokenEndpointAuthMethod: oauthdomain.AuthMethodNone, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	if err := testing_oauth2.PutConsent(context.Background(), consents, tenancydomain.DefaultTenantID, &oauthdomain.Consent{
		UserID: rows.ID(rows.ID("regular")), ClientID: "client-1",
		Scopes: []string{"openid", "profile"}, GrantedAt: now, ExpiresAt: now.Add(time.Hour),
		State: oauthdomain.ConsentGranted,
	}); err != nil {
		t.Fatal(err)
	}

	request := httptest.NewRequest(http.MethodGet, "/realms/default/api/account/v1/data-export", http.NoBody)
	request.Header.Set("X-Demo-Sub", rows.ID(rows.ID("regular")))
	response := httptest.NewRecorder()
	server.e.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("export data status=%d body=%s", response.Code, response.Body.String())
	}
	var exported struct {
		Profile struct {
			ID string `json:"id"`
		} `json:"profile"`
		Consents []struct {
			ClientID string   `json:"client_id"`
			Scopes   []string `json:"scopes"`
		} `json:"consents"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &exported); err != nil {
		t.Fatalf("decode export: %v body=%s", err, response.Body.String())
	}
	if exported.Profile.ID != rows.ID("regular") {
		t.Fatalf("エクスポートが呼び出し元のプロフィールでない: %+v", exported.Profile)
	}
	if len(exported.Consents) != 1 || exported.Consents[0].ClientID != "client-1" {
		t.Fatalf("同意の一覧が含まれていない: %+v", exported.Consents)
	}
}

type activeAgentTokenIntrospector struct {
	result *oauthports.IntrospectionResult
}

func (i activeAgentTokenIntrospector) IntrospectAccessToken(context.Context, string) (*oauthports.IntrospectionResult, error) {
	return i.result, nil
}

// KillAgent の HTTP から、IdManagement が発行する停止のイベントが SharedSignals の失効の反応器へ届き、
// 失効エポックが進むことまでを通す。反応器の単体ではなく、SharedSignals.Module を配線したときに
// `kill-switchは既発行トークンをintrospectionで即時無効化する` の前提が成り立つことを確かめる。
//
//spec:covers REQ-SHAREDSIGNALS-001: TestAdminAgentKill_AdvancesRevocationEpoch は composition-root wiring
func TestAdminAgentKill_AdvancesRevocationEpoch(t *testing.T) {
	agentRepo := idmanagement.NewPostgresModule(rows.Isolated(t)).AgentRepo
	epochRepo := sharedsignals.NewPostgresModule(rows.Isolated(t)).RevocationEpochRepo
	server := newIdmWiringServer(t, httpadapter.Deps{
		IdManagement:  idmanagement.Module{AgentRepo: agentRepo},
		SharedSignals: sharedsignals.Module{RevocationEpochRepo: epochRepo},
	})

	agentID := createdID(t, server.admin(t, http.MethodPost, "/api/admin/v1/agents",
		map[string]any{"name": "kill-me", "kind": "autonomous"}))
	kill := server.admin(t, http.MethodPost, "/api/admin/v1/agents/"+agentID+"/kill", nil)
	if kill.Code != http.StatusNoContent {
		t.Fatalf("kill agent status=%d body=%s", kill.Code, kill.Body.String())
	}

	epoch, err := epochRepo.FindByAgent(context.Background(), tenancydomain.DefaultTenantID, agentID)
	if err != nil {
		t.Fatalf("FindByAgent: %v", err)
	}
	if epoch == nil {
		t.Fatal("expected KillAgent to advance the agent's revocation epoch via the composed reactor, got none")
	}
	now := time.Now().UTC()
	mustSave(t, testing_oauth2.PutClient(context.Background(), oauth2.NewPostgresModule(rows.Isolated(t)).ClientRepo, &oauthdomain.OAuth2Client{
		FapiProfile: oauthdomain.FapiNone, IDTokenSignedResponseAlg: signingdomain.SigAlgPS256, TenantID: tenancydomain.DefaultTenantID, ClientID: "agent-client", ClientType: spec.ClientConfidential,
		TokenEndpointAuthMethod: oauthdomain.AuthMethodClientSecretBasic,
		GrantTypes:              []spec.GrantType{spec.GrantClientCredentials}, CreatedAt: now, UpdatedAt: now,
	}))
	if _, err := agentRepo.AddBinding(context.Background(), &agentdomain.AgentCredentialBinding{
		AgentID: agentID, ClientID: "agent-client", CreatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	ctx := tenantports.WithTenant(context.Background(), &tenancydomain.Tenant{DisplayName: "Tenant", CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(), ID: tenancydomain.DefaultTenantID}, "", "")
	accessTokens := oauth2.Module{TokenIntrospector: activeAgentTokenIntrospector{result: &oauthports.IntrospectionResult{
		Active: true, Sub: agentID, ClientID: "agent-client", JTI: "issued-before-kill", Iat: epoch.Epoch.Add(-time.Second).Unix(), Exp: now.Add(time.Hour).Unix(),
	}}}.ResourceAccessTokens(agentRepo, epochRepo, nil, nil, nil)
	verified, err := accessTokens.IntrospectAccessToken(ctx, "issued-before-kill")
	if err != nil {
		t.Fatal(err)
	}
	if verified != nil {
		t.Fatalf("verified=%+v, want the token revoked after kill", verified)
	}
}
