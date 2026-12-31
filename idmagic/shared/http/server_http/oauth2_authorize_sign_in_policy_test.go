package server_http_test

// テナントのデフォルトのサインインポリシー、Application の割り当て、Authentication の第二要素が、
// OAuth2 の認可要求に効くことを、組み立て地点の結線の上で確かめる。

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/signinpolicy/testing_signinpolicy"

	testapps "github.com/ambi/idmagic/idmagic/application/testing_applications"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	"github.com/ambi/idmagic/idmagic/application"
	appdomain "github.com/ambi/idmagic/idmagic/application/domain"
	"github.com/ambi/idmagic/idmagic/authentication"
	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	totpdomain "github.com/ambi/idmagic/idmagic/authentication/totp/domain"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	httpadapter "github.com/ambi/idmagic/idmagic/shared/http/server_http"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/signinpolicy"
	policydomain "github.com/ambi/idmagic/idmagic/signinpolicy/domain"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"
)

// テナント既定のサインインポリシーが拒否したとき、/authorize が実際に返す応答を測る。
// Token とは違い Authorize には 403 の経路が存在するが、本文は OAuth のエラー形
// (`{"error": ...}` + `application/json`) ではなく RFC 9457 Problem Details である。
// 契約の AuthorizeError403 はこの実測に一致していなければならない。
//
//spec:covers REQ-APPLICATION-016: first-party のクライアントで、テナントのデフォルトの規則が許可しないネットワークからの認可要求は、ステップアップ認証の機会なしに 403 の access_denied で止まり、認可コードを発行しない。
func TestAuthorizeDeniedBySignInPolicyReturnsProblemDetails403(t *testing.T) {
	now := time.Now().UTC()
	authn := &authdomain.AuthenticationContext{
		UserID: rows.ID("user_alice"), AuthTime: now.Unix(), AMR: []string{"pwd"},
	}
	policyRepo := signinpolicy.NewPostgresModule(rows.Isolated(t)).DefaultRepo
	// 到達不能な CIDR だけを許可することで、どの試験用の client IP でも拒否させる。
	if err := testing_signinpolicy.PutDefault(context.Background(), policyRepo, &policydomain.TenantDefaultSignInPolicy{
		TenantID: tenancydomain.DefaultTenantID,
		Rules: []policydomain.SignInRule{{
			RuleID: "deny-all-networks", Name: "office only", Enabled: true,
			Condition: policydomain.AccessCondition{NetworkAllowCIDRs: []string{"203.0.113.0/32"}},
		}},
	}); err != nil {
		t.Fatal(err)
	}

	e, emitted := newAuthorizeTestServer(t, authn, nil, func(deps *httpadapter.Deps) {
		deps.SignInPolicy.DefaultRepo = policyRepo
	})
	q := authorizeQuery(url.Values{})
	q.Set("client_id", authFirstPartyClientID)
	q.Set("scope", "openid profile idmagic.admin")
	rec := runAuthorize(t, e, q)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("status=%d body=%s, want 403", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/problem+json") {
		t.Fatalf("Content-Type=%q, want application/problem+json", ct)
	}
	var problem struct {
		Type   string `json:"type"`
		Status int    `json:"status"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil {
		t.Fatalf("decode problem: %v (body=%s)", err, rec.Body.String())
	}
	if problem.Type != "urn:idmagic:error:access_denied" || problem.Status != http.StatusForbidden {
		t.Fatalf("problem=%+v, want type urn:idmagic:error:access_denied and status 403", problem)
	}
	if strings.Contains(rec.Body.String(), `"error"`) {
		t.Fatalf("403 body must not be the OAuth error shape, got %s", rec.Body.String())
	}
	// 拒否が実際に何も通していないこと。状態を読み戻して、認可コードが 1 つも
	// 発行されていないことを確かめる。状態と文言の一方だけを見る試験は、拒否を
	// 書いてから操作を続行する実装にも通ってしまう。
	for _, event := range *emitted {
		if _, ok := event.(*oauthdomain.AuthorizationCodeIssued); ok {
			t.Fatalf("denied authorization issued an authorization code: %+v", event)
		}
	}
	if loc := rec.Header().Get("Location"); loc != "" {
		t.Fatalf("denied authorization must not redirect, got Location=%q", loc)
	}
}

// MFA を要求するポリシーに対し、第二要素を 1 つも持たず登録も開始できない利用者は
// 403 で止まる。ここも応答を書いたあとに拒否を伝えない形になっていた分岐である。
//
//spec:covers REQ-APPLICATION-016: first-party のクライアントで、テナントのデフォルトが MFA を要求し、利用者が第二要素を持たず登録も始められないとき、403 で止まり認可コードを発行しない。
func TestAuthorizeMfaRequiredWithoutSecondFactorIssuesNoCode(t *testing.T) {
	now := time.Now().UTC()
	authn := &authdomain.AuthenticationContext{
		UserID: rows.ID("user_alice"), AuthTime: now.Unix(), AMR: []string{"pwd"},
	}
	policyRepo := signinpolicy.NewPostgresModule(rows.Isolated(t)).DefaultRepo
	if err := testing_signinpolicy.PutDefault(context.Background(), policyRepo, &policydomain.TenantDefaultSignInPolicy{
		TenantID: tenancydomain.DefaultTenantID,
		Rules: []policydomain.SignInRule{{
			RuleID: "mfa-required", Name: "mfa", Enabled: true,
			RequiredAuthn: policydomain.RequiredAuthnLevel{Strength: policydomain.RequiredAuthnMfa},
		}},
	}); err != nil {
		t.Fatal(err)
	}

	e, emitted := newAuthorizeTestServer(t, authn, nil, func(deps *httpadapter.Deps) {
		deps.SignInPolicy.DefaultRepo = policyRepo
	})
	q := authorizeQuery(url.Values{})
	q.Set("client_id", authFirstPartyClientID)
	q.Set("scope", "openid profile idmagic.admin")
	rec := runAuthorize(t, e, q)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("status=%d body=%s, want 403", rec.Code, rec.Body.String())
	}
	for _, event := range *emitted {
		if _, ok := event.(*oauthdomain.AuthorizationCodeIssued); ok {
			t.Fatalf("refused authorization issued an authorization code: %+v", event)
		}
	}
	if loc := rec.Header().Get("Location"); loc != "" {
		t.Fatalf("refused authorization must not redirect, got Location=%q", loc)
	}
}

// 第二要素は持っているがセッションが引けず、ステップアップを開始できない場合。
// 401 を書いたあとに拒否を伝えない形になっていた 3 つめの分岐である。
//
//spec:covers REQ-APPLICATION-016: first-party のクライアントで、ステップアップ認証を始めるログインセッションが失効しているとき、401 で止まり認可コードを発行しない。
func TestAuthorizeStepUpWithExpiredSessionIssuesNoCode(t *testing.T) {
	now := time.Now().UTC()
	// AuthnResolver は認証済みの文脈を返すが、SessionManager の store は空なので
	// RequireFactor は「セッションなし」を返す。ステップアップを始められない状態。
	authn := &authdomain.AuthenticationContext{
		UserID: rows.ID("user_alice"), SessionID: "sess-gone", AuthTime: now.Unix(), AMR: []string{"pwd"},
	}
	policyRepo := signinpolicy.NewPostgresModule(rows.Isolated(t)).DefaultRepo
	if err := testing_signinpolicy.PutDefault(context.Background(), policyRepo, &policydomain.TenantDefaultSignInPolicy{
		TenantID: tenancydomain.DefaultTenantID,
		Rules: []policydomain.SignInRule{{
			RuleID: "mfa-required", Name: "mfa", Enabled: true,
			RequiredAuthn: policydomain.RequiredAuthnLevel{Strength: policydomain.RequiredAuthnMfa},
		}},
	}); err != nil {
		t.Fatal(err)
	}
	// TOTP を登録済みにして、secondFactorMethods を空でなくする。
	seedUserRow(t, rows.ID("user_alice"), "alice")
	factorRepo := pgAuthn(t).MfaFactorRepo
	secret := "JBSWY3DPEHPK3PXP"
	if err := factorRepo.Create(testing_tenant.Default(context.Background()), &totpdomain.MfaFactor{
		UserID: rows.ID("user_alice"), Type: spec.MfaFactorTOTP, Secret: &secret, CreatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}

	e, emitted := newAuthorizeTestServer(t, authn, nil, func(deps *httpadapter.Deps) {
		deps.SignInPolicy.DefaultRepo = policyRepo
		deps.Authentication.MfaFactorRepo = factorRepo
		deps.Authentication.SessionManager = authentication.Module{SessionStore: pgAuthn(t).SessionStore}.NewSessionManager()
	})
	q := authorizeQuery(url.Values{})
	q.Set("client_id", authFirstPartyClientID)
	q.Set("scope", "openid profile idmagic.admin")
	rec := runAuthorize(t, e, q)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d body=%s, want 401", rec.Code, rec.Body.String())
	}
	for _, event := range *emitted {
		if _, ok := event.(*oauthdomain.AuthorizationCodeIssued); ok {
			t.Fatalf("refused authorization issued an authorization code: %+v", event)
		}
	}
	if loc := rec.Header().Get("Location"); loc != "" {
		t.Fatalf("refused authorization must not redirect, got Location=%q", loc)
	}
}

// フェデレーションを OAuth2.Authorize で拒否し、`visibility=visible` の割り当てを先に置けば完了できること。
//
//spec:covers REQ-APPLICATION-011, EX-APPLICATION-011-01, EX-APPLICATION-011-02: 割り当てのない主体の
//spec:covers REQ-APPLICATION-012, EX-APPLICATION-012-01: hidden 割り当てでもフェデレーションを完了できること。ポータル一覧から外れる側は TestApplicationAdminCRUDAndAccountVisibility が固定する。
func TestAuthorizeAllowsHiddenApplicationAssignment(t *testing.T) {
	now := time.Now().UTC()
	authn := &authdomain.AuthenticationContext{UserID: rows.ID("user_alice"), AuthTime: now.Unix(), AMR: []string{"pwd"}}
	applications := appModule(t).Repo
	assignments := appModule(t).AssignmentRepo
	testapps.SeedUnlinked(t, rows.Isolated(t), &appdomain.Application{
		TenantID: tenancydomain.DefaultTenantID, ID: rows.ID("hidden-app"), Name: "Hidden application",
		Kind: appdomain.ApplicationFederated, Status: appdomain.ApplicationActive,
		Protocol:  &appdomain.ApplicationProtocol{Type: appdomain.ApplicationProtocolOIDC, ClientID: authClientID},
		CreatedAt: now, UpdatedAt: now,
	})
	// 割当ゲートは同意の後、コード発行の直前で効く。同意を先に成立させて
	// そこまで到達させる。first-party client はゲートを迂回するので通常の client を使う。
	granted := &oauthdomain.Consent{
		UserID: authn.UserID, ClientID: authClientID,
		Scopes:    []string{"openid", "profile"},
		State:     oauthdomain.ConsentGranted,
		GrantedAt: now, ExpiresAt: now.Add(time.Hour),
	}
	e, _ := newAuthorizeTestServer(t, authn, granted, func(deps *httpadapter.Deps) {
		deps.Application = application.Module{Repo: applications, AssignmentRepo: assignments}
	})
	linkOIDCApplication(t, rows.ID("hidden-app"), authClientID)

	// 割当ゲートが経路に入っていることを、まず未割当の拒否で確かめる。
	denied := runAuthorize(t, e, authorizeQuery(url.Values{}))
	if denied.Code != http.StatusForbidden && !strings.Contains(denied.Header().Get("Location"), "error=access_denied") {
		t.Fatalf("unassigned subject must be denied: status=%d location=%q body=%s",
			denied.Code, denied.Header().Get("Location"), denied.Body.String())
	}

	// visible 割当を先に置けばフェデレーションは完了する。拒否側だけを観測すると、
	// 何も通さない実装も同じテストを通ってしまう。
	if err := assignments.Replace(context.Background(), &appdomain.ApplicationAssignment{
		TenantID: tenancydomain.DefaultTenantID, ApplicationID: rows.ID("hidden-app"),
		SubjectType: appdomain.AssignmentSubjectUser, SubjectID: authn.UserID, Visibility: appdomain.AssignmentVisible,
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	visible := runAuthorize(t, e, authorizeQuery(url.Values{}))
	if !strings.Contains(visible.Header().Get("Location"), "code=") {
		t.Fatalf("visible assignment must allow the protocol: status=%d location=%q body=%s",
			visible.Code, visible.Header().Get("Location"), visible.Body.String())
	}

	// hidden 割当はポータルから隠すだけで、protocol の利用は許す。
	if err := assignments.Replace(context.Background(), &appdomain.ApplicationAssignment{
		TenantID: tenancydomain.DefaultTenantID, ApplicationID: rows.ID("hidden-app"),
		SubjectType: appdomain.AssignmentSubjectUser, SubjectID: authn.UserID, Visibility: appdomain.AssignmentHidden,
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	allowed := runAuthorize(t, e, authorizeQuery(url.Values{}))
	if !strings.Contains(allowed.Header().Get("Location"), "code=") {
		t.Fatalf("hidden assignment must still allow the protocol: status=%d location=%q body=%s",
			allowed.Code, allowed.Header().Get("Location"), allowed.Body.String())
	}
}

// defaultMfaPolicyWithTOTP は、テナントのデフォルトが MFA を要求し、user_alice が TOTP を
// 登録済みの状態を組み立てる。
func defaultMfaPolicyWithTOTP(t *testing.T, now time.Time) func(*httpadapter.Deps) {
	t.Helper()
	policyRepo := signinpolicy.NewPostgresModule(rows.Isolated(t)).DefaultRepo
	if err := testing_signinpolicy.PutDefault(context.Background(), policyRepo, &policydomain.TenantDefaultSignInPolicy{
		TenantID: tenancydomain.DefaultTenantID,
		Rules: []policydomain.SignInRule{{
			RuleID: "mfa-required", Name: "mfa", Enabled: true,
			RequiredAuthn: policydomain.RequiredAuthnLevel{Strength: policydomain.RequiredAuthnMfa},
		}},
	}); err != nil {
		t.Fatal(err)
	}
	seedUserRow(t, rows.ID("user_alice"), "alice")
	factorRepo := pgAuthn(t).MfaFactorRepo
	secret := "JBSWY3DPEHPK3PXP"
	if err := factorRepo.Create(testing_tenant.Default(context.Background()), &totpdomain.MfaFactor{
		UserID: rows.ID("user_alice"), Type: spec.MfaFactorTOTP, Secret: &secret, CreatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	return func(deps *httpadapter.Deps) {
		deps.SignInPolicy.DefaultRepo = policyRepo
		deps.Authentication.MfaFactorRepo = factorRepo
	}
}

//spec:covers REQ-APPLICATION-016: prompt=none の first-party の認可要求が、テナントのデフォルトの MFA の要求でステップアップ認証を必要とするとき、login_required を返し、認可コードを発行しない。
func TestAuthorizePromptNoneWithStepUpRequiredReturnsLoginRequired(t *testing.T) {
	now := time.Now().UTC()
	authn := &authdomain.AuthenticationContext{
		UserID: rows.ID("user_alice"), SessionID: "session_pwd", AuthTime: now.Unix(), AMR: []string{"pwd"},
	}
	e, emitted := newAuthorizeTestServer(t, authn, nil, defaultMfaPolicyWithTOTP(t, now))
	q := authorizeQuery(url.Values{"prompt": {"none"}})
	q.Set("client_id", authFirstPartyClientID)
	q.Set("scope", "openid profile idmagic.admin")
	rec := runAuthorize(t, e, q)

	if !strings.Contains(rec.Body.String()+rec.Header().Get("Location"), "login_required") {
		t.Fatalf("status=%d location=%q body=%s, want login_required", rec.Code, rec.Header().Get("Location"), rec.Body.String())
	}
	if strings.Contains(rec.Header().Get("Location"), "code=") {
		t.Fatalf("prompt=none step-up issued an authorization code: Location=%q", rec.Header().Get("Location"))
	}
	for _, event := range *emitted {
		if _, ok := event.(*oauthdomain.AuthorizationCodeIssued); ok {
			t.Fatalf("prompt=none step-up issued an authorization code: %+v", event)
		}
	}
}

//spec:covers REQ-APPLICATION-016: 外部の IdP でのサインインから first-party の認可を再開するとき、テナントのデフォルトが MFA を要求すれば第二要素の画面へ送り、認可コードを発行しない。
func TestAuthorizeResumeRequiresTheSecondFactorUnderTheTenantDefault(t *testing.T) {
	now := time.Now().UTC()
	seedUserRow(t, rows.ID("user_alice"), "alice")
	sessions := authentication.Module{SessionStore: pgAuthn(t).SessionStore}.NewSessionManager()
	authn, err := sessions.Create(testing_tenant.Default(context.Background()), rows.ID("user_alice"), []string{"federated"}, now)
	if err != nil {
		t.Fatal(err)
	}
	policy := defaultMfaPolicyWithTOTP(t, now)
	e, emitted := newAuthorizeTestServer(t, authn, nil, func(deps *httpadapter.Deps) {
		policy(deps)
		deps.Authentication.SessionManager = sessions
	})
	q := authorizeQuery(url.Values{"prompt": {"login"}})
	q.Set("client_id", authFirstPartyClientID)
	q.Set("scope", "openid profile idmagic.admin")
	start := runAuthorize(t, e, q)
	var transactionCookie *http.Cookie
	for _, cookie := range start.Result().Cookies() {
		if strings.Contains(cookie.Name, "idmagic_transaction") {
			transactionCookie = cookie
		}
	}
	if transactionCookie == nil {
		t.Fatalf("authorization transaction cookie was not set: status=%d", start.Code)
	}

	req := httptest.NewRequest(http.MethodGet, "/realms/default/authorize/resume", http.NoBody)
	req.AddCookie(transactionCookie)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/realms/default/totp" {
		t.Fatalf("resume status=%d Location=%q, want 303 to /realms/default/totp", rec.Code, rec.Header().Get("Location"))
	}
	for _, event := range *emitted {
		if _, ok := event.(*oauthdomain.AuthorizationCodeIssued); ok {
			t.Fatalf("resume issued an authorization code before the second factor: %+v", event)
		}
	}
}
