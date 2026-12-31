package server_http_test

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"html"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/sharedsignals"

	"github.com/ambi/idmagic/idmagic/oauth2/testing_oauth2"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	sessionports "github.com/ambi/idmagic/idmagic/authentication/session/ports"

	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"

	"github.com/ambi/idmagic/idmagic/tenancy"

	"github.com/ambi/idmagic/idmagic/authentication"
	"github.com/ambi/idmagic/idmagic/jobs"
	jobsdomain "github.com/ambi/idmagic/idmagic/jobs/domain"
	jobsports "github.com/ambi/idmagic/idmagic/jobs/ports"
	"github.com/ambi/idmagic/idmagic/oauth2"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	logoutports "github.com/ambi/idmagic/idmagic/oauth2/logout/ports"
	httpadapter "github.com/ambi/idmagic/idmagic/shared/http/server_http"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"

	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/signingkeys"
	signingdomain "github.com/ambi/idmagic/idmagic/signingkeys/domain"
	"github.com/ambi/idmagic/idmagic/signingkeys/testing_keys"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"
	"github.com/jackc/pgx/v5"
	"github.com/labstack/echo/v5"
)

const (
	logoutE2EIssuer      = "https://idp.example"
	logoutE2ERefreshHash = "hash-logout-e2e"
)

type logoutE2EFixture struct {
	server              *httptest.Server
	sessionID, clientID string
	notifications       logoutports.LogoutNotificationStore
	jobs                jobsports.JobRepository
	signer              *oauth2.JWTSigner
	sessions            sessionports.SessionStore
	refresh             oauthports.RefreshTokenStore
}

func newLogoutE2EFixture(t *testing.T, mutate func(*oauthdomain.OAuth2Client)) logoutE2EFixture {
	t.Helper()
	clientRepo := oauth2.NewPostgresModule(rows.Isolated(t)).ClientRepo
	client := &oauthdomain.OAuth2Client{UpdatedAt: time.Now().UTC(), TenantID: tenancydomain.DefaultTenantID, ClientID: "00000000-0000-4000-8000-000000000001", ClientType: spec.ClientPublic, RedirectURIs: []string{"https://rp.example/callback"}, GrantTypes: []spec.GrantType{spec.GrantAuthorizationCode}, ResponseTypes: []spec.ResponseType{spec.ResponseTypeCode}, TokenEndpointAuthMethod: oauthdomain.AuthMethodNone, Scope: "openid", IDTokenSignedResponseAlg: signingdomain.SigAlgPS256, FapiProfile: oauthdomain.FapiNone, CreatedAt: time.Now().UTC()}
	mutate(client)
	mustSave(t, testing_oauth2.PutClient(context.Background(), clientRepo, client))
	sessions := pgAuthn(t).
		WithAccessRevocation(authentication.AccessRevocation{SessionTokens: oauth2.RevokeSessionTokensInTx, PasswordChanged: sharedsignals.RecordPasswordChangeInTx})
	sessionStore := sessions.SessionStore
	seedUserRow(t, rows.ID("alice"), "alice")
	sessionManager := authentication.Module{SessionStore: sessionStore}.NewSessionManager()
	authn, err := sessionManager.Create(testing_tenant.Default(context.Background()), rows.ID("alice"), []string{"pwd"}, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	refreshStore := oauth2.NewPostgresModule(rows.Isolated(t)).RefreshStore
	if err := refreshStore.Create(testing_tenant.Default(context.Background()), &oauthdomain.RefreshTokenRecord{
		ID: rows.ID("logout-e2e-rt"), TenantID: tenancydomain.DefaultTenantID, Hash: logoutE2ERefreshHash, FamilyID: rows.ID("logout-e2e-fam"),
		ClientID: client.ClientID, UserID: rows.ID("alice"), Scopes: []string{"openid", "offline_access"},
		IssuedAt: time.Now().UTC(), ExpiresAt: time.Now().Add(time.Hour), AbsoluteExpiresAt: time.Now().Add(24 * time.Hour),
		Sid: &authn.SessionID,
	}); err != nil {
		t.Fatal(err)
	}
	clientSessions := oauth2.NewPostgresModule(rows.Isolated(t)).ClientSessionStore
	if err := clientSessions.Upsert(testing_tenant.Default(context.Background()), &oauthdomain.ClientSession{TenantID: tenancydomain.DefaultTenantID, Sid: authn.SessionID, ClientID: client.ClientID, FirstIssuedAt: time.Now().UTC(), LastIssuedAt: time.Now().UTC()}); err != nil {
		t.Fatal(err)
	}
	notifications := oauth2.NewPostgresModule(rows.Isolated(t)).LogoutNotificationStore
	jobRepo := jobs.NewPostgresModule(rows.Isolated(t)).Repo
	keyStore, err := testing_keys.NewDefaultTenantKeyStore(t, rows.Isolated(t))
	if err != nil {
		t.Fatal(err)
	}
	signer := oauth2.NewJWTSigner(logoutE2EIssuer, keyStore)
	e := echo.New()
	sessions.SessionManager, sessions.AuthnResolver = sessionManager, sessionManager
	authnModule := sessions.
		WithLogoutRecord(func(ctx context.Context, tx pgx.Tx, logout sessionports.Logout) {
			oauth2.RecordLogoutInTx(ctx, tx, oauth2.EndedSession{TenantID: logout.TenantID, Sid: logout.SessionID, Subject: logout.Subject, Issuer: logout.Issuer, At: logout.At})
		})
	httpadapter.Register(e, httpadapter.Deps{Issuer: logoutE2EIssuer, Authentication: authnModule, OAuth2: oauth2.Module{ClientRepo: clientRepo, ClientSessionStore: clientSessions, LogoutNotificationStore: notifications, RefreshStore: refreshStore}, SigningKeys: signingkeys.Module{KeyStore: keyStore}, Jobs: jobs.Module{Repo: jobRepo, Enqueuer: jobs.NewEnqueuer(jobRepo, tenancy.NewPostgresModule(rows.Isolated(t)).QuotaRepo, func(spec.DomainEvent) {})}})
	server := httptest.NewServer(e)
	t.Cleanup(server.Close)
	return logoutE2EFixture{server: server, sessionID: authn.SessionID, clientID: client.ClientID, notifications: notifications, jobs: jobRepo, signer: signer, sessions: sessionStore, refresh: refreshStore}
}

// assertLocalLogoutSettled は、ローカルの失効が成立していることを読む。
// 配信の成否と無関係であることを主張するテストは、応答の形だけでなく
// この 2 つの効果を読まないと「配信が失敗したので失効もしなかった」実装を通す。
func (f logoutE2EFixture) assertLocalLogoutSettled(t *testing.T) {
	t.Helper()
	session, err := f.sessions.Find(testing_tenant.Default(context.Background()), f.sessionID, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if session != nil {
		t.Fatal("LoginSession が失効していない")
	}
	record, err := f.refresh.FindByHash(testing_tenant.Default(context.Background()), logoutE2ERefreshHash)
	if err != nil {
		t.Fatal(err)
	}
	if record == nil || !record.Revoked {
		t.Fatalf("同じ sid の RefreshTokenRecord が失効していない: %#v", record)
	}
}

func (f logoutE2EFixture) endSession(t *testing.T) *http.Response {
	t.Helper()
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	request, err := http.NewRequest(http.MethodGet, f.server.URL+"/realms/default/end_session", http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	request.AddCookie(&http.Cookie{Name: "__Secure-" + authentication.SessionCookie, Value: f.sessionID})
	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	return response
}

//spec:covers OIDC-FRONTCHANNEL-IFRAME: 本番配線の end_session 応答が参加済み RP の iframe を含む。
func TestEndSessionFrontChannelLogout_OIDC_FRONTCHANNEL_IFRAME(t *testing.T) {
	t.Parallel()
	fixture := newLogoutE2EFixture(t, func(client *oauthdomain.OAuth2Client) {
		uri := "https://rp.example/frontchannel-logout"
		client.FrontChannelLogoutURI = &uri
		client.FrontChannelLogoutSessionRequired = true
	})
	response := fixture.endSession(t)
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	decoded := html.UnescapeString(string(body))
	if response.StatusCode != http.StatusOK || !strings.Contains(decoded, "https://rp.example/frontchannel-logout?") || !strings.Contains(decoded, "iss=https%3A%2F%2Fidp.example%2Frealms%2Fdefault") || !strings.Contains(decoded, "sid="+fixture.sessionID) {
		t.Fatalf("status=%d body=%s", response.StatusCode, body)
	}
}

// runDeliveryWorker は、残された通知のジョブを投入し、本番と同じ handler と runner で配信する。
func (f logoutE2EFixture) runDeliveryWorker(t *testing.T, deliver logoutports.BackChannelLogoutClient) {
	t.Helper()
	registry := jobs.NewHandlerRegistry()
	oauth2.RegisterJobHandlers(registry, oauth2.JobHandlerDeps{Notifications: f.notifications, TokenSigner: f.signer, BackChannelClient: deliver, Now: time.Now})
	runner := jobs.NewRunner(jobs.RunnerConfig{WorkerID: "logout-e2e", Lane: jobsdomain.LaneLatencySensitive, PollInterval: time.Millisecond, LeaseDuration: time.Second, BackoffBase: time.Millisecond, BackoffCap: time.Millisecond}, jobs.RunnerDeps{Repo: f.jobs, Handlers: registry, Now: time.Now})
	workerCtx, cancelWorker := context.WithCancel(testing_tenant.Default(context.Background()))
	runnerDone := make(chan error, 1)
	go func() { runnerDone <- runner.Run(workerCtx) }()
	dispatch := oauth2.NewPostgresModule(rows.Isolated(t)).LogoutDispatcher(
		oauth2.DispatchJobs{EnqueuerInTx: jobs.NewEnqueuerInTx, QuotasInTx: tenancy.QuotaRepositoryInTx}, func(spec.DomainEvent) {})
	dispatcherDone := make(chan struct{})
	go func() {
		defer close(dispatcherDone)
		for ; workerCtx.Err() == nil; time.Sleep(time.Millisecond) {
			if _, err := dispatch(workerCtx, 10, time.Now().UTC()); err != nil && workerCtx.Err() == nil {
				t.Errorf("dispatch logout notifications: %v", err)
				return
			}
		}
	}()
	t.Cleanup(func() { cancelWorker(); <-runnerDone; <-dispatcherDone })
}

// awaitNotification は配信ジョブが指す LogoutNotification が条件を満たすまで待つ。
func (f logoutE2EFixture) awaitNotification(t *testing.T, accept func(*oauthdomain.LogoutNotification) bool) *oauthdomain.LogoutNotification {
	t.Helper()
	var last *oauthdomain.LogoutNotification
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
		queued, err := f.jobs.ListByTenantAndKinds(testing_tenant.Default(context.Background()), tenancydomain.DefaultTenantID, []jobsdomain.JobKind{oauthdomain.KindBackChannelLogoutDelivery}, 1)
		if err != nil {
			t.Fatal(err)
		}
		if len(queued) != 1 {
			continue
		}
		var params logoutports.BackChannelLogoutJobParams
		if err := json.Unmarshal(queued[0].Params, &params); err != nil {
			t.Fatal(err)
		}
		notification, err := f.notifications.FindByID(testing_tenant.Default(context.Background()), tenancydomain.DefaultTenantID, params.NotificationID)
		if err != nil {
			t.Fatal(err)
		}
		if notification == nil {
			continue
		}
		last = notification
		if accept(notification) {
			return notification
		}
	}
	t.Fatalf("LogoutNotification が条件を満たさなかった: %+v", last)
	return nil
}

// end_session は iframe を並べた 200 を返し、ローカルの失効はそれに影響されない。
//
//spec:covers OIDC-FRONTCHANNEL-BEST-EFFORT: 到達し得ない frontchannel_logout_uri でも、
func TestEndSessionFrontChannelUnreachable_OIDC_FRONTCHANNEL_BEST_EFFORT(t *testing.T) {
	// 閉じたポートを指す。ブラウザーがこの iframe を読み込めば必ず失敗する宛先である。
	const unreachable = "https://127.0.0.1:1/frontchannel-logout"
	fixture := newLogoutE2EFixture(t, func(client *oauthdomain.OAuth2Client) {
		uri := unreachable
		client.FrontChannelLogoutURI = &uri
	})
	response := fixture.endSession(t)
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK || !strings.Contains(html.UnescapeString(string(body)), unreachable) {
		t.Fatalf("status=%d body=%s", response.StatusCode, body)
	}
	fixture.assertLocalLogoutSettled(t)
}

// 失敗しても、ローカルセッションとリフレッシュトークンの失効は成立したままである。
//
//spec:covers OIDC-BACKCHANNEL-DELIVERY-RETRY: backchannel_logout_uri への配信が試行を使い切って
//spec:covers EX-OAUTH2-025-02, EX-OAUTH2-025-03: 配送が繰り返し失敗しても再試行が走り、最後は Failed へ確定し、ローカルのセッションと refresh トークンの失効は取り消されない。
func TestEndSessionBackChannelDeliveryExhausted_OIDC_BACKCHANNEL_DELIVERY_RETRY(t *testing.T) {
	t.Parallel()
	var attempts atomic.Int64
	rp := httptest.NewTLSServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
		attempts.Add(1)
		response.WriteHeader(http.StatusInternalServerError)
	}))
	defer rp.Close()
	fixture := newLogoutE2EFixture(t, func(client *oauthdomain.OAuth2Client) {
		client.BackChannelLogoutURI = &rp.URL
		client.BackChannelLogoutSessionRequired = true
	})
	fixture.runDeliveryWorker(t, oauth2.NewBackChannelLogoutClient(rp.Client()))
	fixture.endSession(t).Body.Close()

	notification := fixture.awaitNotification(t, func(n *oauthdomain.LogoutNotification) bool {
		return n.State == oauthdomain.LogoutNotificationFailed
	})
	if attempts.Load() < 2 {
		t.Fatalf("再試行されていない: attempts=%d notification=%+v", attempts.Load(), notification)
	}
	fixture.assertLocalLogoutSettled(t)
}

//spec:covers REQ-OAUTH2-025, EX-OAUTH2-025-01: 本番配線の end_session が TLS の RP へ署名済み logout token を配送し、LogoutNotification は Delivered になる。
//spec:covers OIDC-BACKCHANNEL-LOGOUT-SIGNING: RP が受け取った logout token が OP の署名鍵で検証できる。
func TestEndSessionBackChannelLogout_REQ_OAUTH2_025(t *testing.T) {
	t.Parallel()
	for _, alg := range []signingdomain.SignatureAlgorithm{signingdomain.SigAlgPS256, signingdomain.SigAlgRS256} {
		t.Run(string(alg), func(t *testing.T) { testEndSessionBackChannelAlgorithm(t, alg) })
	}
}

func testEndSessionBackChannelAlgorithm(t *testing.T, alg signingdomain.SignatureAlgorithm) {
	t.Helper()
	tokenCh := make(chan string, 1)
	rp := httptest.NewTLSServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		if err := request.ParseForm(); err != nil {
			response.WriteHeader(http.StatusBadRequest)
			return
		}
		tokenCh <- request.PostForm.Get("logout_token")
		response.WriteHeader(http.StatusNoContent)
	}))
	defer rp.Close()
	fixture := newLogoutE2EFixture(t, func(client *oauthdomain.OAuth2Client) {
		client.BackChannelLogoutURI = &rp.URL
		client.BackChannelLogoutSessionRequired = true
		client.IDTokenSignedResponseAlg = alg
	})
	fixture.runDeliveryWorker(t, oauth2.NewBackChannelLogoutClient(rp.Client()))
	fixture.endSession(t).Body.Close()
	select {
	case token := <-tokenCh:
		if header := jwtHeader(t, token); header["alg"] != string(alg) {
			t.Fatalf("logout token algorithm = %v, want %s", header, alg)
		}
		jwks := getJSON[map[string]any](t, http.DefaultClient, fixture.server.URL+"/realms/default/jwks")
		verifyRegisteredIDToken(t, jwks, token, string(alg))
		assertLogoutToken(t, fixture.signer, token, fixture.clientID, fixture.sessionID)
	case <-time.After(2 * time.Second):
		t.Fatal("RP did not receive a logout token")
	}
	fixture.awaitNotification(t, func(n *oauthdomain.LogoutNotification) bool {
		return n.State == oauthdomain.LogoutNotificationDelivered
	})
}

func assertLogoutToken(t *testing.T, signer *oauth2.JWTSigner, token, audience, sid string) {
	t.Helper()
	ctx := tenantports.WithTenant(context.Background(), &tenancydomain.Tenant{DisplayName: "Tenant", CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(), ID: tenancydomain.DefaultTenantID, Realm: "default"}, logoutE2EIssuer+"/realms/default", "/realms/default")
	claims, err := signer.VerifyIDTokenHint(ctx, token)
	if err != nil {
		t.Fatal(err)
	}
	if claims.Subject != rows.ID("alice") || claims.Audience != audience || claims.Sid != sid {
		t.Fatalf("claims=%+v", claims)
	}
}

// ブラウザーが強制する CSP の下でも通知と遷移が成り立つ応答を返し、通知の到達を待たずに
// ローカルの失効を確定させる。応答の HTML だけを読むと、CSP が iframe とスクリプトを
// 拒む実装を通してしまうので、ヘッダーと本文の両方を読む。
//
//spec:covers REQ-OAUTH2-023 OIDC-FRONTCHANNEL-IFRAME OIDC-FRONTCHANNEL-BEST-EFFORT
func TestEndSessionFrontChannelLogoutAllowsFramesAndRedirectUnderCSP(t *testing.T) {
	t.Parallel()
	fixture := newLogoutE2EFixture(t, func(client *oauthdomain.OAuth2Client) {
		uri := "https://rp.example:8443/frontchannel-logout"
		client.FrontChannelLogoutURI = &uri
		client.FrontChannelLogoutSessionRequired = true
	})
	response := fixture.endSession(t)
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	page := string(body)
	csp := response.Header.Get("Content-Security-Policy")
	scriptHash := sha256.Sum256([]byte(support.FrontChannelLogoutScript))
	for _, want := range []string{
		"default-src 'none'",
		"frame-ancestors 'none'",
		"frame-src https://rp.example:8443",
		"script-src 'sha256-" + base64.StdEncoding.EncodeToString(scriptHash[:]) + "'",
	} {
		if !strings.Contains(csp, want) {
			t.Errorf("CSP lacks %q: %q", want, csp)
		}
	}
	if response.StatusCode != http.StatusOK ||
		!strings.Contains(page, "<script>"+support.FrontChannelLogoutScript+"</script>") ||
		!strings.Contains(page, `id="continue" href="/status?state=signed-out"`) {
		t.Fatalf("status=%d body=%s", response.StatusCode, page)
	}
	fixture.assertLocalLogoutSettled(t)
}
