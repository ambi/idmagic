package handlers_http_test

// SharedSignals が宣言する具体例を、SharedSignals の経路だけを載せたサーバーで確かめる。
//
// SET は受信エンドポイントへ実際に署名したものを送る。Agent の停止が管理 API から
// 失効エポックと `/introspect` へ届くことは、組み立て地点のテストが確かめる。
// 受信側の検証器は製品と同じ `verify_jose` であり、外部の送信者の公開鍵をインライン
// JWKS として受信ストリームへ登録する。応答だけでは拒否の後に効果を残す実装を
// 見分けられないので、失効エポック、ストリーム、配送、クォータの利用量、イベントを
// 保存先から読み直す。

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	"github.com/labstack/echo/v5"

	"github.com/ambi/idmagic/idmagic/idmanagement"
	agentdomain "github.com/ambi/idmagic/idmagic/idmanagement/agent/domain"
	agentports "github.com/ambi/idmagic/idmagic/idmanagement/agent/ports"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	"github.com/ambi/idmagic/idmagic/sharedsignals"
	ssdomain "github.com/ambi/idmagic/idmagic/sharedsignals/domain"
	ssports "github.com/ambi/idmagic/idmagic/sharedsignals/ports"
	signingports "github.com/ambi/idmagic/idmagic/signingkeys/ports"
	"github.com/ambi/idmagic/idmagic/signingkeys/testing_keys"
	"github.com/ambi/idmagic/idmagic/tenancy"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

const (
	exampleIssuer = "http://idp.test"

	// 外部の送信者と、受信ストリームが受け付ける audience。
	trustedIssuer    = "https://issuer.example"
	receiverAudience = "https://idp.test/ssf"

	sessionRevokedURI = "https://schemas.openid.net/secevent/caep/event-type/session-revoked"
	// 送信者が名乗る鍵の識別子。偽造の事例は同じ識別子を別の鍵に名乗らせる。
	transmitterKID = "transmitter-key"
)

var (
	exampleAdmin    = rows.ID("admin")
	exampleNonAdmin = rows.ID("alice")
	// exampleOtherTenant は、realm が exampleOtherRealm のもう一方のテナントである。
	exampleOtherTenant = rows.ID("acme")

	// agentClientID は Agent に束縛するクライアントで、SET の主体を client_id から引く例で使う。
	agentClientID = rows.ID("agent-client")

	// 具体例が名指しする Agent。A1 は既定テナント、A2 はもう一方のテナントに置く。
	exampleAgentID     = rows.ID("A1")
	otherTenantAgentID = rows.ID("A2")
)

const exampleOtherRealm = "acme"

// countingTransmitterConfigs と countingReceiverConfigs は保存の回数を数える。
// 付随する設定は stream の id でしか引けないので、拒否した登録が設定だけを残して
// いないことは、保存が呼ばれた回数でしか読めない。
type countingTransmitterConfigs struct {
	ssports.SsfTransmitterConfigRepository
	mu    sync.Mutex
	saves int
}

func (r *countingTransmitterConfigs) Create(ctx context.Context, tenantID string, c *ssdomain.SsfTransmitterConfig) error {
	r.mu.Lock()
	r.saves++
	r.mu.Unlock()
	return r.SsfTransmitterConfigRepository.Create(ctx, tenantID, c)
}

type countingReceiverConfigs struct {
	ssports.SsfReceiverConfigRepository
	mu    sync.Mutex
	saves int
}

func (r *countingReceiverConfigs) Create(ctx context.Context, tenantID string, c *ssdomain.SsfReceiverConfig) error {
	r.mu.Lock()
	r.saves++
	r.mu.Unlock()
	return r.SsfReceiverConfigRepository.Create(ctx, tenantID, c)
}

type exampleStack struct {
	e                  *echo.Echo
	events             *eventLog
	agents             agentports.AgentRepository
	streams            ssports.SsfStreamRepository
	transmitterConfigs *countingTransmitterConfigs
	receiverConfigs    *countingReceiverConfigs
	deliveries         ssports.SecurityEventDeliveryRepository
	epochs             ssports.AgentRevocationEpochRepository
	received           *recordingReceivedEventRepository
	quotas             tenantports.QuotaRepository
	module             sharedsignals.Module
	keys               signingports.KeyStore
	// tokens と scopes は、受信側のクライアントのアクセストークンと、現在の許可である。
	tokens map[string]*support.AccessToken
	scopes map[string][]string
}

func newExampleStack(t *testing.T) *exampleStack {
	t.Helper()
	now := time.Now().UTC()
	users := idmanagement.NewPostgresModule(rows.Isolated(t)).UserRepo
	for _, user := range []*userdomain.User{
		{ID: exampleAdmin, PreferredUsername: exampleAdmin, Roles: []string{"admin"}},
		{ID: exampleNonAdmin, PreferredUsername: exampleNonAdmin},
	} {
		user.TenantID = tenancydomain.DefaultTenantID
		user.PasswordHash = "unused"
		user.Lifecycle = userdomain.UserLifecycle{Status: idmdomain.UserStatusActive}
		user.CreatedAt, user.UpdatedAt = now, now
		_ = testing_put.User(context.Background(), users, user)
	}

	quotas := tenancy.NewQuotaRepository(rows.Isolated(t))
	limit := 20
	if err := quotas.SetQuota(context.Background(), tenancydomain.DefaultTenantID, &tenancydomain.TenantQuota{SsfStreams: &limit}); err != nil {
		t.Fatalf("seed quota: %v", err)
	}

	stores := sharedsignals.NewPostgresModule(rows.Isolated(t))
	streams, deliveries := stores.StreamRepo, stores.DeliveryRepo
	s := &exampleStack{
		events: &eventLog{}, agents: idmanagement.NewPostgresModule(rows.Isolated(t)).AgentRepo,
		streams:            streams,
		transmitterConfigs: &countingTransmitterConfigs{SsfTransmitterConfigRepository: stores.TransmitterConfigRepo},
		receiverConfigs:    &countingReceiverConfigs{SsfReceiverConfigRepository: stores.ReceiverConfigRepo},
		deliveries:         deliveries,
		epochs:             stores.RevocationEpochRepo,
		received:           &recordingReceivedEventRepository{delegate: stores.ReceivedEventRepo},
		tokens:             map[string]*support.AccessToken{}, scopes: map[string][]string{},
		quotas: quotas,
	}
	keys, err := testing_keys.NewDefaultTenantKeyStore(t, rows.Isolated(t))
	if err != nil {
		t.Fatalf("key store: %v", err)
	}
	s.keys = keys
	s.module = sharedsignals.Module{
		RevocationEpochRepo: s.epochs, StreamRepo: s.streams,
		TransmitterConfigRepo: s.transmitterConfigs, ReceiverConfigRepo: s.receiverConfigs,
		DeliveryRepo: s.deliveries, ReceivedEventRepo: s.received,
	}
	s.e = newSharedSignalsServer(t, sharedSignalsServer{
		Module:       s.module,
		IdManagement: idmanagement.Module{UserRepo: users, GroupRepo: idmanagement.NewPostgresModule(rows.Isolated(t)).GroupRepo, AgentRepo: s.agents},
		QuotaRepo:    quotas, Emit: s.events.Record,
		AccessTokens: stubTokens(s.tokens),
		ClientScopes: s.clientScopes,
	})
	return s
}

// revokeKilledAgent は、A1 の強制終了を確定した IdManagement が渡すのと同じイベントを、
// SharedSignals の反応器へ渡す。管理 API の強制終了から反応器までの結線は組み立て地点の
// テストが確かめる。
func (s *exampleStack) revokeKilledAgent(t *testing.T) {
	t.Helper()
	reactor := s.module.AgentRevocationReactor(s.agents, s.events.Record)
	if err := reactor.React(context.Background(), &idmdomain.AgentKilled{
		At: time.Now().UTC(), TenantID: tenancydomain.DefaultTenantID, ActorUserID: exampleAdmin, AgentID: exampleAgentID,
	}); err != nil {
		t.Fatalf("react to the kill: %v", err)
	}
}

// request は sub として管理 API を呼ぶ。CSRF の二重送信と Origin は成立させておき、
// 拒否があれば管理者であるかどうかによるものだけになるようにする。
func (s *exampleStack) request(t *testing.T, sub, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var reader *bytes.Reader
	if body == nil {
		reader = bytes.NewReader(nil)
	} else {
		payload, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(payload)
	}
	req := httptest.NewRequest(method, "/realms/default"+path, reader)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", exampleIssuer)
	csrf, cookie := browserCSRF()
	req.Header.Set("X-Csrf-Token", csrf)
	req.Header.Set("X-Demo-Sub", sub)
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	s.e.ServeHTTP(rec, req)
	return rec
}

func (s *exampleStack) admin(t *testing.T, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	return s.request(t, exampleAdmin, method, path, body)
}

func decodeID(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var body struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.ID == "" {
		t.Fatalf("response carries no id: %s (%v)", rec.Body.String(), err)
	}
	return body.ID
}

func (s *exampleStack) registerTransmitter(t *testing.T, endpoint string) string {
	t.Helper()
	rec := s.admin(t, http.MethodPost, "/api/admin/v1/shared-signals/streams/transmitter", map[string]any{
		"delivery_endpoint": endpoint, "audience": "https://receiver.example",
		"event_types": []string{string(ssdomain.CaepEventTypeSessionRevoked)},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("register transmitter status=%d body=%s", rec.Code, rec.Body.String())
	}
	return decodeID(t, rec)
}

func (s *exampleStack) registerReceiver(t *testing.T, key *transmitterKey) string {
	t.Helper()
	rec := s.admin(t, http.MethodPost, "/api/admin/v1/shared-signals/streams/receiver", receiverRequest(key))
	if rec.Code != http.StatusCreated {
		t.Fatalf("register receiver status=%d body=%s", rec.Code, rec.Body.String())
	}
	return decodeID(t, rec)
}

func receiverRequest(key *transmitterKey) map[string]any {
	return map[string]any{
		"trusted_issuer": trustedIssuer, "jwks": key.jwks(),
		"accepted_audiences": []string{receiverAudience}, "event_types": []string{string(ssdomain.CaepEventTypeSessionRevoked)},
	}
}

func (s *exampleStack) listStreams(t *testing.T) []*ssdomain.SsfStream {
	t.Helper()
	streams, err := s.streams.ListAll(context.Background(), tenancydomain.DefaultTenantID)
	if err != nil {
		t.Fatal(err)
	}
	return streams
}

func (s *exampleStack) findStream(t *testing.T, id string) *ssdomain.SsfStream {
	t.Helper()
	stream, err := s.streams.FindByID(context.Background(), tenancydomain.DefaultTenantID, id)
	if err != nil {
		t.Fatal(err)
	}
	return stream
}

// postSET は受信エンドポイントへ SET を 1 通送る。受信エンドポイントは公開の入口で
// あり、管理者の認証も CSRF も要らない。
func (s *exampleStack) postSET(t *testing.T, streamID, token string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/realms/default/ssf/streams/"+streamID+"/events", strings.NewReader(token))
	req.Header.Set("Content-Type", "application/secevent+jwt")
	rec := httptest.NewRecorder()
	s.e.ServeHTTP(rec, req)
	return rec
}

func assertSETRejected(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s, want 400", rec.Code, rec.Body.String())
	}
	var body struct {
		Err string `json:"err"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Err != "security_event_rejected" {
		t.Fatalf("body=%s, want err=security_event_rejected", rec.Body.String())
	}
}

// seedAgent は Active の Agent を置き、agentClientID のクライアントを束縛する。
func (s *exampleStack) seedAgent(t *testing.T, tenantID, agentID string) {
	t.Helper()
	now := time.Now().UTC()
	if err := testing_put.Agent(context.Background(), s.agents, &agentdomain.Agent{
		ID: agentID, TenantID: tenantID, Name: agentID, Kind: idmdomain.AgentKindAutonomous,
		OwnerUserID: ensureOwner(t, tenantID), Status: idmdomain.AgentStatusActive, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("seed agent: %v", err)
	}
	if tenantID != tenancydomain.DefaultTenantID {
		return
	}
	ensureClient(t, tenantID, agentClientID)
	if _, err := s.agents.AddBinding(context.Background(), &agentdomain.AgentCredentialBinding{
		AgentID: agentID, ClientID: agentClientID, CreatedAt: now,
	}); err != nil {
		t.Fatalf("seed binding: %v", err)
	}
}

func (s *exampleStack) epoch(t *testing.T, tenantID, agentID string) *ssdomain.AgentRevocationEpoch {
	t.Helper()
	epoch, err := s.epochs.FindByAgent(context.Background(), tenantID, agentID)
	if err != nil {
		t.Fatal(err)
	}
	return epoch
}

// transmitterKey は外部の送信者の署名鍵である。
type transmitterKey struct {
	private *rsa.PrivateKey
	kid     string
}

func newTransmitterKey(t *testing.T) *transmitterKey {
	t.Helper()
	private, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return &transmitterKey{private: private, kid: transmitterKID}
}

func (k *transmitterKey) jwks() map[string]any {
	jwk := map[string]any{
		"kty": "RSA",
		"n":   base64.RawURLEncoding.EncodeToString(k.private.N.Bytes()),
		"e":   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(k.private.E)).Bytes()),
	}
	jwk["kid"] = k.kid
	jwk["alg"] = "PS256"
	jwk["use"] = "sig"
	return map[string]any{"keys": []any{jwk}}
}

// sign は subject を持つ session-revoked の SET を PS256 で署名する。kid は鍵自身の
// ものを名乗るので、別の鍵に同じ kid を持たせれば「署名が不正な SET」になる。
func (k *transmitterKey) sign(t *testing.T, jti string, subject map[string]any) string {
	t.Helper()
	header, err := json.Marshal(map[string]any{"alg": "PS256", "kid": k.kid, "typ": "secevent+jwt"})
	if err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(map[string]any{
		"iss": trustedIssuer, "aud": receiverAudience, "jti": jti, "iat": time.Now().Unix(),
		"events": map[string]any{sessionRevokedURI: map[string]any{"subject": subject}},
	})
	if err != nil {
		t.Fatal(err)
	}
	input := base64.RawURLEncoding.EncodeToString(header) + "." + base64.RawURLEncoding.EncodeToString(payload)
	digest := sha256.Sum256([]byte(input))
	signature, err := rsa.SignPSS(rand.Reader, k.private, crypto.SHA256, digest[:], &rsa.PSSOptions{SaltLength: rsa.PSSSaltLengthEqualsHash})
	if err != nil {
		t.Fatal(err)
	}
	return input + "." + base64.RawURLEncoding.EncodeToString(signature)
}

func issSub(sub string) map[string]any {
	return map[string]any{"format": "iss_sub", "iss": trustedIssuer, "sub": sub}
}

// 登録した鍵の kid を名乗りながら別の鍵で署名した SET を拒否させる。同じ内容を登録した
// 鍵で署名し直すと受理されることを後に置くので、拒否の理由が署名だけであると読める。
//
//spec:covers EX-SHAREDSIGNALS-003-01: 署名が不正な SET は 400 security_event_rejected で拒否され、SecurityEventRejected が rejected_signature で発行され、Agent の失効エポックは作られず SecurityEventReceived も発行されない。
func TestSetWithAnInvalidSignatureIsRejectedWithoutRevoking(t *testing.T) {
	s := newExampleStack(t)
	s.seedAgent(t, tenancydomain.DefaultTenantID, exampleAgentID)
	trusted := newTransmitterKey(t)
	forger := newTransmitterKey(t)
	streamID := s.registerReceiver(t, trusted)

	assertSETRejected(t, s.postSET(t, streamID, forger.sign(t, "J-forged", issSub(exampleAgentID))))

	if got := s.events.rejections(); !slices.Equal(got, []ssdomain.SecurityEventVerificationResult{ssdomain.SecurityEventVerificationRejectedSignature}) {
		t.Fatalf("SecurityEventRejected results=%v, want [rejected_signature]", got)
	}
	if epoch := s.epoch(t, tenancydomain.DefaultTenantID, exampleAgentID); epoch != nil {
		t.Fatalf("a forged SET advanced the revocation epoch: %+v", epoch)
	}
	if n := s.events.count("SecurityEventReceived"); n != 0 {
		t.Fatalf("SecurityEventReceived emitted %d times for a forged SET", n)
	}

	if rec := s.postSET(t, streamID, trusted.sign(t, "J-genuine", issSub(exampleAgentID))); rec.Code != http.StatusAccepted {
		t.Fatalf("the same SET signed by the registered key: status=%d body=%s, want 202", rec.Code, rec.Body.String())
	}
	if s.epoch(t, tenancydomain.DefaultTenantID, exampleAgentID) == nil {
		t.Fatal("the genuinely signed SET did not advance the revocation epoch")
	}
}

// 受理済みの SET と同じトークンをもう一度送る。署名も内容も正しいので、拒否の理由は
// jti の再送だけである。
//
//spec:covers EX-SHAREDSIGNALS-004-01: 受理済みの jti を持つ SET の再送は 400 security_event_rejected で拒否され、SecurityEventRejected が rejected_replay で発行され、失効エポックも SecurityEventReceived も 1 回目のまま増えない。
func TestReplayedSetIsRejected(t *testing.T) {
	s := newExampleStack(t)
	s.seedAgent(t, tenancydomain.DefaultTenantID, exampleAgentID)
	key := newTransmitterKey(t)
	streamID := s.registerReceiver(t, key)
	token := key.sign(t, "J1", issSub(exampleAgentID))
	if rec := s.postSET(t, streamID, token); rec.Code != http.StatusAccepted {
		t.Fatalf("first delivery status=%d body=%s, want 202", rec.Code, rec.Body.String())
	}
	first := s.epoch(t, tenancydomain.DefaultTenantID, exampleAgentID)

	assertSETRejected(t, s.postSET(t, streamID, token))

	if got := s.events.rejections(); !slices.Equal(got, []ssdomain.SecurityEventVerificationResult{ssdomain.SecurityEventVerificationRejectedReplay}) {
		t.Fatalf("SecurityEventRejected results=%v, want [rejected_replay]", got)
	}
	if n := s.events.count("SecurityEventReceived"); n != 1 {
		t.Fatalf("SecurityEventReceived emitted %d times, want 1", n)
	}
	if again := s.epoch(t, tenancydomain.DefaultTenantID, exampleAgentID); again == nil || !again.AdvancedAt.Equal(first.AdvancedAt) {
		t.Fatalf("the replay moved the revocation epoch: first=%+v again=%+v", first, again)
	}
}

// 他テナントの Agent を、テナントを名乗る idmagic 独自の形式と、テナントを持たない
// RFC 9493 の形式の両方で名指す。どちらも受信ストリームのテナントでは解決できない。
//
//spec:covers EX-SHAREDSIGNALS-005-01: テナント "default" の受信ストリームへ送られた、テナント "acme" の Agent を subject とする SET は、形式によらず 400 security_event_rejected で拒否され、SecurityEventRejected が rejected_subject_unresolved で発行され、"acme" の Agent の失効エポックは作られない。
func TestSetNamingAnotherTenantsAgentIsRejected(t *testing.T) {
	subjects := map[string]map[string]any{
		"idmagic format naming the other tenant":  {"subject_type": "Agent", "tenant_id": exampleOtherTenant, "principal_id": otherTenantAgentID},
		"iss_sub naming the other tenant's agent": issSub(otherTenantAgentID),
	}
	for name, subject := range subjects {
		t.Run(name, func(t *testing.T) {
			s := newExampleStack(t)
			s.seedAgent(t, exampleOtherTenant, otherTenantAgentID)
			key := newTransmitterKey(t)
			streamID := s.registerReceiver(t, key)

			assertSETRejected(t, s.postSET(t, streamID, key.sign(t, "J-cross", subject)))

			if got := s.events.rejections(); !slices.Equal(got, []ssdomain.SecurityEventVerificationResult{ssdomain.SecurityEventVerificationRejectedSubjectUnresolved}) {
				t.Fatalf("SecurityEventRejected results=%v, want [rejected_subject_unresolved]", got)
			}
			if epoch := s.epoch(t, exampleOtherTenant, otherTenantAgentID); epoch != nil {
				t.Fatalf("another tenant's agent was revoked: %+v", epoch)
			}
		})
	}
}

// 無効化したストリームと、有効なまま残したストリームを並べる。有効なほうが受理し、
// 配送を作ることが対照になる。
//
//spec:covers EX-SHAREDSIGNALS-008-01: DisableSsfStream の後、受信ストリームへの正しい SET は 400 で拒否されて失効エポックを進めず、送信ストリームには強制終了による SecurityEventDelivery が作られない。同じ SET を再有効化した受信ストリームは受理し、有効な送信ストリームには配送が作られる。
func TestDisabledStreamNeitherReceivesNorTransmits(t *testing.T) {
	t.Run("receive", func(t *testing.T) {
		s := newExampleStack(t)
		s.seedAgent(t, tenancydomain.DefaultTenantID, exampleAgentID)
		key := newTransmitterKey(t)
		streamID := s.registerReceiver(t, key)
		if rec := s.admin(t, http.MethodPost, "/api/admin/v1/shared-signals/streams/"+streamID+"/disable", nil); rec.Code != http.StatusNoContent {
			t.Fatalf("disable status=%d body=%s", rec.Code, rec.Body.String())
		}
		token := key.sign(t, "J-disabled", issSub(exampleAgentID))

		assertSETRejected(t, s.postSET(t, streamID, token))
		if epoch := s.epoch(t, tenancydomain.DefaultTenantID, exampleAgentID); epoch != nil {
			t.Fatalf("a disabled stream applied a SET: %+v", epoch)
		}

		if rec := s.admin(t, http.MethodPost, "/api/admin/v1/shared-signals/streams/"+streamID+"/enable", nil); rec.Code != http.StatusNoContent {
			t.Fatalf("enable status=%d body=%s", rec.Code, rec.Body.String())
		}
		if rec := s.postSET(t, streamID, token); rec.Code != http.StatusAccepted {
			t.Fatalf("re-enabled stream: status=%d body=%s, want 202", rec.Code, rec.Body.String())
		}
	})

	t.Run("transmit", func(t *testing.T) {
		s := newExampleStack(t)
		disabled := s.registerTransmitter(t, "https://receiver.example/disabled")
		enabled := s.registerTransmitter(t, "https://receiver.example/enabled")
		if rec := s.admin(t, http.MethodPost, "/api/admin/v1/shared-signals/streams/"+disabled+"/disable", nil); rec.Code != http.StatusNoContent {
			t.Fatalf("disable status=%d body=%s", rec.Code, rec.Body.String())
		}
		s.seedAgent(t, tenancydomain.DefaultTenantID, exampleAgentID)

		s.revokeKilledAgent(t)

		for streamID, want := range map[string]int{disabled: 0, enabled: 1} {
			deliveries := s.eventDeliveries(t, streamID)
			if len(deliveries) != want {
				t.Fatalf("stream %s: %d deliveries, want %d", streamID, len(deliveries), want)
			}
		}
	})
}

// newStackAtStreamQuota は `ssf_streams` の上限 20 を、管理 API で登録した 20 本の
// ストリームで使い切った状態を作る。
func newStackAtStreamQuota(t *testing.T) *exampleStack {
	t.Helper()
	s := newExampleStack(t)
	for range 20 {
		s.registerTransmitter(t, "https://receiver.example/events")
	}
	if usage := s.streamUsage(t); usage != 20 {
		t.Fatalf("ssf_streams usage=%d after 20 registrations, want 20", usage)
	}
	return s
}

func (s *exampleStack) streamUsage(t *testing.T) int {
	t.Helper()
	usage, err := s.quotas.GetUsage(context.Background(), tenancydomain.DefaultTenantID)
	if err != nil {
		t.Fatal(err)
	}
	return usage.SsfStreams
}

func assertQuotaExceeded(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	var problem support.Problem
	if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil {
		t.Fatalf("decode problem: %v; body=%s", err, rec.Body.String())
	}
	if rec.Code != http.StatusUnprocessableEntity || problem.Type != "urn:idmagic:error:quota_exceeded" {
		t.Fatalf("status=%d type=%q, want 422 quota_exceeded", rec.Code, problem.Type)
	}
}

// 拒否された登録がストリームも付随する設定も残していないことを、ストリームの件数と
// 設定の保存回数で読む。
//
//spec:covers EX-SHAREDSIGNALS-009-01: 利用量が上限 20 に達したテナントでの RegisterSsfTransmitterStream は 422 quota_exceeded で拒否され、ストリームも送信側設定も作られず、QuotaExceeded が resource=ssf_streams で発行され、利用量は 20 のままである。
func TestTransmitterStreamRegistrationStopsAtTheHardQuota(t *testing.T) {
	s := newStackAtStreamQuota(t)
	configSaves := s.transmitterConfigs.saves

	assertQuotaExceeded(t, s.admin(t, http.MethodPost, "/api/admin/v1/shared-signals/streams/transmitter", map[string]any{
		"delivery_endpoint": "https://receiver.example/events", "audience": "https://receiver.example",
		"event_types": []string{string(ssdomain.CaepEventTypeSessionRevoked)},
	}))

	if n := len(s.listStreams(t)); n != 20 {
		t.Fatalf("streams=%d after the refused registration, want 20", n)
	}
	if s.transmitterConfigs.saves != configSaves {
		t.Fatalf("transmitter config saves went from %d to %d on a refused registration", configSaves, s.transmitterConfigs.saves)
	}
	var exceeded bool
	for _, event := range s.events.All() {
		if e, ok := event.(*tenancydomain.QuotaExceeded); ok && e.Resource == tenancydomain.ResourceSsfStreams && e.HardLimit {
			exceeded = true
		}
	}
	if !exceeded {
		t.Fatalf("QuotaExceeded(ssf_streams) was not emitted: %v", s.events.All())
	}
	if usage := s.streamUsage(t); usage != 20 {
		t.Fatalf("ssf_streams usage=%d after the refusal, want 20", usage)
	}
}

// 20 本はすべて送信側なので、受信側の登録が拒否されるのは送信側と上限を共有している
// ときだけである。
//
//spec:covers EX-SHAREDSIGNALS-009-02: 送信側のストリームで上限 20 を使い切ったテナントでは RegisterSsfReceiverStream も 422 quota_exceeded で拒否され、ストリームも受信側設定も作られない。
func TestReceiverStreamRegistrationSharesTheHardQuota(t *testing.T) {
	s := newStackAtStreamQuota(t)

	assertQuotaExceeded(t, s.admin(t, http.MethodPost, "/api/admin/v1/shared-signals/streams/receiver",
		receiverRequest(newTransmitterKey(t))))

	if n := len(s.listStreams(t)); n != 20 {
		t.Fatalf("streams=%d after the refused registration, want 20", n)
	}
	if s.receiverConfigs.saves != 0 {
		t.Fatalf("receiver config saved %d times on a refused registration", s.receiverConfigs.saves)
	}
}

//spec:covers EX-SHAREDSIGNALS-009-03: 上限 20 に達したテナントで DeleteSsfStream を呼ぶと、ストリームが消えて利用量が 19 に戻り、次の登録が 201 で成功して利用量が 20 に戻る。
func TestDeletingAStreamFreesTheHardQuota(t *testing.T) {
	s := newStackAtStreamQuota(t)
	victim := s.listStreams(t)[0].ID

	if rec := s.admin(t, http.MethodDelete, "/api/admin/v1/shared-signals/streams/"+victim, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("delete status=%d body=%s", rec.Code, rec.Body.String())
	}
	if s.findStream(t, victim) != nil {
		t.Fatalf("stream %s still exists after delete", victim)
	}
	if usage := s.streamUsage(t); usage != 19 {
		t.Fatalf("ssf_streams usage=%d after delete, want 19", usage)
	}

	s.registerReceiver(t, newTransmitterKey(t))
	if usage := s.streamUsage(t); usage != 20 {
		t.Fatalf("ssf_streams usage=%d after the next registration, want 20", usage)
	}
}

func assertAccessDenied(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	var problem support.Problem
	if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil {
		t.Fatalf("decode problem: %v; body=%s", err, rec.Body.String())
	}
	if rec.Code != http.StatusForbidden || problem.Type != "urn:idmagic:error:access_denied" || problem.Status != http.StatusForbidden || !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/problem+json") {
		t.Fatalf("status=%d type=%q body=%s, want 403 access_denied", rec.Code, problem.Type, rec.Body.String())
	}
}

// streamSnapshot は拒否の前後で比べるストリームの状態である。
type streamSnapshot struct {
	status     ssdomain.SsfStreamStatus
	eventTypes []ssdomain.CaepEventType
}

func (s *exampleStack) snapshot(t *testing.T) map[string]streamSnapshot {
	t.Helper()
	out := map[string]streamSnapshot{}
	for _, stream := range s.listStreams(t) {
		out[stream.ID] = streamSnapshot{status: stream.Status, eventTypes: slices.Clone(stream.EventTypes)}
	}
	return out
}

func assertSnapshotUnchanged(t *testing.T, before, after map[string]streamSnapshot) {
	t.Helper()
	if len(before) != len(after) {
		t.Fatalf("streams went from %d to %d", len(before), len(after))
	}
	for id, want := range before {
		got, ok := after[id]
		if !ok || got.status != want.status || !slices.Equal(got.eventTypes, want.eventTypes) {
			t.Fatalf("stream %s changed from %+v to %+v (present=%v)", id, want, got, ok)
		}
	}
}

var streamLifecycleEvents = []string{"SsfStreamRegistered", "SsfStreamUpdated", "SsfStreamDisabled", "SsfStreamEnabled", "SsfStreamDeleted"}

func (s *exampleStack) lifecycleEventCount() int {
	n := 0
	for _, eventType := range streamLifecycleEvents {
		n += s.events.count(eventType)
	}
	return n
}

// 管理者でない利用者の登録を、既存のストリームがある状態で拒否させる。
//
//spec:covers EX-SHAREDSIGNALS-011-01: admin ロールを持たない "alice" の送信側と受信側の登録はどちらも 403 access_denied で拒否され、ストリームは増えず、既存のストリームの状態も変わらず、SsfStreamRegistered も発行されない。
//verify:operation RegisterSsfTransmitterStream: 非管理者の登録は 403 access_denied の Problem Details で拒否され、状態とイベントを変えない。
//verify:operation RegisterSsfReceiverStream: 非管理者の登録は 403 access_denied の Problem Details で拒否され、状態とイベントを変えない。
func TestNonAdminCannotRegisterStreams(t *testing.T) {
	s := newExampleStack(t)
	s.registerTransmitter(t, "https://receiver.example/events")
	before := s.snapshot(t)
	events := s.lifecycleEventCount()

	assertAccessDenied(t, s.request(t, exampleNonAdmin, http.MethodPost, "/api/admin/v1/shared-signals/streams/transmitter", map[string]any{
		"delivery_endpoint": "https://receiver.example/events", "audience": "https://receiver.example",
		"event_types": []string{string(ssdomain.CaepEventTypeSessionRevoked)},
	}))
	assertAccessDenied(t, s.request(t, exampleNonAdmin, http.MethodPost, "/api/admin/v1/shared-signals/streams/receiver",
		receiverRequest(newTransmitterKey(t))))

	assertSnapshotUnchanged(t, before, s.snapshot(t))
	if n := s.lifecycleEventCount(); n != events {
		t.Fatalf("stream lifecycle events went from %d to %d on refused registrations", events, n)
	}
	if s.transmitterConfigs.saves != 1 || s.receiverConfigs.saves != 0 {
		t.Fatalf("config saves transmitter=%d receiver=%d, want 1 and 0", s.transmitterConfigs.saves, s.receiverConfigs.saves)
	}
}

// 有効と無効のストリームを 1 本ずつ置き、どちらの向きの状態変更も拒否させる。有効化の
// 拒否は無効なストリームに対してでなければ、何も変えない要求と見分けられない。
//
//spec:covers EX-SHAREDSIGNALS-011-02: admin ロールを持たない "alice" の無効化、有効化、更新、削除はすべて 403 access_denied で拒否され、ストリームの有無、状態、購読するイベント種別は変わらず、ストリームのライフサイクルイベントも発行されない。
//verify:operation UpdateSsfStream: 非管理者の更新は 403 access_denied の Problem Details で拒否され、状態とイベントを変えない。
//verify:operation DisableSsfStream: 非管理者の無効化は 403 access_denied の Problem Details で拒否され、状態とイベントを変えない。
//verify:operation EnableSsfStream: 非管理者の再有効化は 403 access_denied の Problem Details で拒否され、状態とイベントを変えない。
//verify:operation DeleteSsfStream: 非管理者の削除は 403 access_denied の Problem Details で拒否され、状態とイベントを変えない。
func TestNonAdminCannotChangeStreams(t *testing.T) {
	s := newExampleStack(t)
	enabled := s.registerTransmitter(t, "https://receiver.example/enabled")
	disabled := s.registerReceiver(t, newTransmitterKey(t))
	if rec := s.admin(t, http.MethodPost, "/api/admin/v1/shared-signals/streams/"+disabled+"/disable", nil); rec.Code != http.StatusNoContent {
		t.Fatalf("disable status=%d body=%s", rec.Code, rec.Body.String())
	}
	before := s.snapshot(t)
	events := s.lifecycleEventCount()

	for _, attempt := range []struct {
		method, path string
		body         any
	}{
		{http.MethodPost, enabled + "/disable", nil},
		{http.MethodPost, disabled + "/enable", nil},
		{http.MethodPatch, enabled, map[string]any{"event_types": []string{string(ssdomain.CaepEventTypeCredentialChange)}}},
		{http.MethodDelete, enabled, nil},
		{http.MethodDelete, disabled, nil},
	} {
		assertAccessDenied(t, s.request(t, exampleNonAdmin, attempt.method, "/api/admin/v1/shared-signals/streams/"+attempt.path, attempt.body))
	}

	assertSnapshotUnchanged(t, before, s.snapshot(t))
	if n := s.lifecycleEventCount(); n != events {
		t.Fatalf("stream lifecycle events went from %d to %d on refused changes", events, n)
	}
}
