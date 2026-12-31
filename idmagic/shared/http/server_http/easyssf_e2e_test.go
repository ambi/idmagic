//go:build easyssf

package server_http_test

// 独立した SSF の受信側である easyssf が、発行者の URL とクライアントの資格情報だけで接続を終えられることを
// 確かめる。実行と結果の読み方は docs/development/easyssf.md が定める。

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	"github.com/labstack/echo/v5"

	"github.com/ambi/idmagic/idmagic/authentication"
	"github.com/ambi/idmagic/idmagic/idmanagement"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	"github.com/ambi/idmagic/idmagic/oauth2"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	httpadapter "github.com/ambi/idmagic/idmagic/shared/http/server_http"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/sharedsignals"
	ssdomain "github.com/ambi/idmagic/idmagic/sharedsignals/domain"
	"github.com/ambi/idmagic/idmagic/sharedsignals/testing_push"
	"github.com/ambi/idmagic/idmagic/signingkeys"
	signingdomain "github.com/ambi/idmagic/idmagic/signingkeys/domain"
	"github.com/ambi/idmagic/idmagic/signingkeys/testing_keys"
	"github.com/ambi/idmagic/idmagic/tenancy"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

// loopbackReceiver は、公開の HTTPS の配送先として登録した宛先を、手元の受信側の待受けへ向ける。
type loopbackReceiver struct{ address atomic.Value }

func (r *loopbackReceiver) RoundTrip(request *http.Request) (*http.Response, error) {
	address, _ := r.address.Load().(string)
	forwarded := request.Clone(request.Context())
	forwarded.URL = &url.URL{Scheme: "http", Host: address, Path: request.URL.Path}
	return http.DefaultTransport.RoundTrip(forwarded)
}

//spec:covers REQ-SHAREDSIGNALS-021, REQ-SHAREDSIGNALS-023, REQ-SHAREDSIGNALS-024, REQ-SHAREDSIGNALS-025, REQ-SHAREDSIGNALS-014, REQ-SHAREDSIGNALS-016, REQ-SHAREDSIGNALS-020, REQ-SHAREDSIGNALS-027: 実物の easyssf は、デフォルト以外のテナントの発行者とクライアントの資格情報だけで、ストリームを作り、検証イベントを受理し、一時停止の間に起きた失効を再開後に受理し、RISC、状態の通知、監査を含むすべての種類の SET を、警告を出さずに一度で受理する。
func TestEasyssfConnectsToIdMagic(t *testing.T) {
	command := os.Getenv("EASYSSF_RECEIVER")
	if command == "" {
		t.Fatal("EASYSSF_RECEIVER is required; run mise run test-easyssf")
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	base := "http://" + listener.Addr().String()
	now := time.Now().UTC()

	db := rows.Isolated(t)
	tenantID, userID, agentID := rows.ID("acme"), rows.ID("user-1"), rows.ID("agent-1")
	tenant := &tenancydomain.Tenant{UpdatedAt: time.Now().UTC(), ID: tenantID, Realm: "acme", DisplayName: "Acme", Status: tenancydomain.TenantStatusActive, CreatedAt: now}
	tenants := tenancy.NewPostgresModule(db)
	if err := tenants.TenantRepo.Create(ctx, tenant); err != nil {
		t.Fatal(err)
	}
	keys, err := testing_keys.NewDefaultTenantKeyStore(t, db, tenantID)
	if err != nil {
		t.Fatal(err)
	}
	oauth := oauth2.NewPostgresModule(db)
	signer := oauth2.NewJWTSigner(base, keys)
	oauth.TokenIssuer, oauth.TokenIntrospector = signer, signer
	const secret = "easyssf-secret"
	hash := oauthdomain.HashClientSecret(secret)
	if err := oauth.ClientRepo.Create(ctx, &oauthdomain.OAuth2Client{
		FapiProfile: oauthdomain.FapiNone, IDTokenSignedResponseAlg: signingdomain.SigAlgPS256, UpdatedAt: time.Now().UTC(), TenantID: tenantID, ClientID: "easyssf", ClientSecretHash: &hash, ClientType: spec.ClientConfidential,
		TokenEndpointAuthMethod: oauthdomain.AuthMethodClientSecretBasic, GrantTypes: []spec.GrantType{spec.GrantClientCredentials},
		Scope: "ssf.read ssf.manage", CreatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	idm, signals := idmanagement.NewPostgresModule(db), sharedsignals.NewPostgresModule(db)
	emit := func(spec.DomainEvent) {}
	const adminID = "8c6976e5-b541-4415-bde9-08bd4dee15df"
	for _, id := range []string{userID} {
		if err := idm.UserRepo.Create(ctx, &userdomain.User{
			ID: id, TenantID: tenantID, PreferredUsername: id, PasswordHash: "unused",
			Lifecycle: userdomain.UserLifecycle{Status: idmdomain.UserStatusActive}, CreatedAt: now, UpdatedAt: now,
		}); err != nil {
			t.Fatal(err)
		}
	}
	if err := idm.UserRepo.Create(ctx, &userdomain.User{
		ID: adminID, TenantID: tenantID, PreferredUsername: adminID, PasswordHash: "unused", Roles: []string{"admin"},
		Lifecycle: userdomain.UserLifecycle{Status: idmdomain.UserStatusActive}, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	sessions := pgAuthn(t).NewSessionManager()
	issuer := base + "/realms/acme"
	session, err := sessions.Create(tenantports.WithTenant(ctx, tenant, issuer, "/realms/acme"), adminID, []string{"pwd", "otp"}, now)
	if err != nil {
		t.Fatal(err)
	}
	e := echo.New()
	httpadapter.Register(e, httpadapter.Deps{
		Issuer: base, Contract: spec.CurrentRuntimeContract(), Emit: emit,
		TenantRepo: tenants.TenantRepo, Tenancy: tenants, IdManagement: idm,
		SigningKeys: signingkeys.Module{KeyStore: keys}, OAuth2: oauth, SharedSignals: signals,
		Authentication: authentication.Module{SessionManager: sessions, AuthnResolver: sessions},
	})
	server := &http.Server{Handler: e, ReadHeaderTimeout: 5 * time.Second}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })

	receiver := &loopbackReceiver{}
	deliver := signals.DeliveryProcessorWithPusher(testing_push.NewPusher(&http.Client{Transport: receiver}), sharedsignals.DeliverySources{
		Keys: keys, Issuer: func(context.Context, string) (string, error) { return issuer, nil }, ClientScopes: oauth.RegisteredClientScopes,
	}, func(spec.DomainEvent) error { return nil })
	go func() {
		for ctx.Err() == nil {
			if _, err := deliver(ctx, time.Now().UTC(), 100); err != nil && ctx.Err() == nil {
				t.Errorf("deliver: %v", err)
			}
			time.Sleep(50 * time.Millisecond)
		}
	}()

	admin := func(method, path, body string, want int) {
		t.Helper()
		request, err := http.NewRequestWithContext(ctx, method, issuer+"/api/admin/v1/shared-signals/streams/"+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Origin", base)
		request.Header.Set(support.CSRFHeader, "easyssf-csrf")
		request.AddCookie(&http.Cookie{Name: "__Secure-" + support.CSRFCookie, Value: "easyssf-csrf"})
		request.AddCookie(&http.Cookie{Name: "__Secure-" + authentication.SessionCookie, Value: session.SessionID})
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = response.Body.Close() }()
		if raw, _ := io.ReadAll(response.Body); response.StatusCode != want {
			t.Fatalf("%s %s: status=%d body=%s, want %d", method, path, response.StatusCode, raw, want)
		}
	}

	process := exec.CommandContext(ctx, command, issuer, "easyssf", secret)
	var receiverLog bytes.Buffer
	process.Stderr = &receiverLog
	t.Cleanup(func() { t.Logf("easyssf log:\n%s", receiverLog.String()) })
	stdin, err := process.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := process.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := process.Start(); err != nil {
		t.Fatal(err)
	}
	lines := bufio.NewScanner(stdout)
	expect := func(prefix string) string {
		t.Helper()
		if !lines.Scan() {
			t.Fatalf("the receiver ended before %s: %v", prefix, lines.Err())
		}
		t.Log(lines.Text())
		value, ok := strings.CutPrefix(lines.Text(), prefix)
		if !ok {
			t.Fatalf("receiver said %q, want %s", lines.Text(), prefix)
		}
		return strings.TrimSpace(value)
	}
	received := func(eventType, subjectIssuer, subject, detail string) {
		t.Helper()
		if got, want := expect("RECEIVED"), strings.Join([]string{eventType, subjectIssuer, subject, detail}, " "); got != want {
			t.Fatalf("received %q, want %q", got, want)
		}
	}
	proceed := func() {
		t.Helper()
		if _, err := io.WriteString(stdin, "\n"); err != nil {
			t.Fatal(err)
		}
	}

	receiver.address.Store(expect("LISTENING"))
	streamID := expect("REGISTERED")
	expect("VERIFIED")
	expect("PAUSED")
	reactor := signals.AgentRevocationReactor(idm.AgentRepo, emit)
	if err := reactor.React(ctx, &idmdomain.AgentKilled{At: time.Now().UTC(), TenantID: tenantID, ActorUserID: adminID, AgentID: agentID}); err != nil {
		t.Fatal(err)
	}
	// 配送のループが何周かする間、停止中の失効を送らないことを見る。
	time.Sleep(300 * time.Millisecond)
	proceed()
	expect("RESUMING")
	received("https://schemas.openid.net/secevent/caep/event-type/session-revoked", issuer, agentID, "agent_killed")

	const risc, updated = "https://schemas.openid.net/secevent/risc/event-type/", "https://schemas.openid.net/secevent/ssf/event-type/stream-updated"
	for _, kind := range []ssdomain.CaepEventType{ssdomain.RiscEventTypeAccountDisabled, ssdomain.RiscEventTypeAccountEnabled, ssdomain.RiscEventTypeAccountPurged} {
		if err := signals.ProjectAccountLifecycle(ctx, tenantID, userID, kind, time.Now().UTC()); err != nil {
			t.Fatal(err)
		}
	}
	received(risc+"account-disabled", issuer, userID, "-")
	received(risc+"account-enabled", issuer, userID, "-")
	received(risc+"account-purged", issuer, userID, "-")

	admin(http.MethodPost, streamID+"/disable", "", http.StatusNoContent)
	received(updated, "-", streamID, "disabled")
	admin(http.MethodPost, streamID+"/enable", "", http.StatusNoContent)
	received(updated, "-", streamID, "enabled")

	admin(http.MethodPatch, streamID, `{"audit_event_types":["*"]}`, http.StatusOK)
	auditID := rows.ID("audit-1")
	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := sharedsignals.CaptureAuditEventInTx(ctx, tx, sharedsignals.AuditCapture{
		EventID: auditID, EventType: "UserUpdated", TenantID: tenantID, OccurredAt: time.Now().UTC(), Payload: map[string]any{"userId": userID},
	}, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	received("urn:idmagic:secevent:audit:UserUpdated", issuer, userID, auditID)

	// 検証イベント、失効、RISC の 3 種類、状態の通知 2 件、監査の 8 件を、easyssf はどれも一度で受理した。
	var deliveries []*ssdomain.SecurityEventDelivery
	settled := func() bool {
		for _, d := range deliveries {
			if d.Status != ssdomain.SecurityEventDeliveryStatusDelivered || d.AttemptCount != 1 {
				return false
			}
		}
		return len(deliveries) == 8
	}
	for deadline := time.Now().Add(5 * time.Second); !settled(); time.Sleep(20 * time.Millisecond) {
		if deliveries, err = signals.DeliveryRepo.ListByStream(ctx, tenantID, streamID); err != nil {
			t.Fatal(err)
		}
		if time.Now().After(deadline) {
			for _, d := range deliveries {
				t.Errorf("delivery %s: status=%s attempts=%d", d.ID, d.Status, d.AttemptCount)
			}
			t.Fatal("want 8 deliveries accepted on the first attempt")
		}
	}

	proceed()
	expect("DELETED")
	if lines.Scan() {
		t.Fatalf("unexpected line after the deletion: %q", lines.Text())
	}
	if err := process.Wait(); err != nil {
		t.Fatal(err)
	}
	if stream, err := signals.StreamRepo.FindByID(ctx, tenantID, streamID); err != nil || stream != nil {
		t.Fatalf("stream = %+v err=%v, want it deleted", stream, err)
	}
	// INFO の行がなければログの出力が無効なので、警告がないことの根拠にならない。
	log := receiverLog.String()
	if !strings.Contains(log, "INFO ") {
		t.Fatal("easyssf wrote no log")
	}
	for _, problem := range []string{"WARN ", "ERROR ", "refused:", "Exception"} {
		if strings.Contains(log, problem) {
			t.Fatalf("easyssf reported %q", problem)
		}
	}
}
