package server_http_test

// Agent の停止が、SharedSignals の失効エポック、イベント、送信ストリームの配送、`/introspect` の
// 判定のすべてへ届くことを確かめる。
//
// 停止は IdManagement の管理 API、失効エポックと配送は SharedSignals、発行済みのトークンの判定は
// OAuth2 が持つので、三つを結んだ組み立て地点で確かめる。SET の検証とストリームの管理は
// SharedSignals のテストが確かめる。

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	stack "github.com/ambi/idmagic/idmagic/shared/http/testing_stack"
	tokensjose "github.com/ambi/idmagic/idmagic/shared/security/tokens_jose"
	ssdomain "github.com/ambi/idmagic/idmagic/sharedsignals/domain"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

// newAgentSignalsFixture は A1 を束縛し、管理者のログインセッションも使える組み立てを返す。
func newAgentSignalsFixture(t *testing.T) *agentRevocationFixture {
	t.Helper()
	return newAgentRevocationFixtureWith(t, []stack.Option{stack.WithAuthorizationCodeFlow()}, fixtureAgentA1)
}

// registerTransmitter は管理 API で送信ストリームを登録する。SharedSignals の管理 API は
// API アクセストークンを受けないので、管理者のログインセッションで呼ぶ。
func (f *agentRevocationFixture) registerTransmitter(t *testing.T, endpoint string) string {
	t.Helper()
	payload, err := json.Marshal(map[string]any{
		"delivery_endpoint": endpoint, "audience": "https://receiver.example",
		"event_types": []string{string(ssdomain.CaepEventTypeSessionRevoked)},
	})
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost,
		stack.Issuer+"/realms/default/api/admin/v1/shared-signals/streams/transmitter", bytes.NewReader(payload))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", stack.Issuer)
	request.Header.Set(support.CSRFHeader, "agent-signals-csrf")
	request.AddCookie(&http.Cookie{Name: "__Secure-" + support.CSRFCookie, Value: "agent-signals-csrf"})
	request.AddCookie(f.s.AdminSessionCookie(t, "default"))
	recorder := httptest.NewRecorder()
	f.s.Echo.ServeHTTP(recorder, request)
	var body struct {
		ID string `json:"id"`
	}
	if recorder.Code != http.StatusCreated || json.Unmarshal(recorder.Body.Bytes(), &body) != nil || body.ID == "" {
		t.Fatalf("register transmitter status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	return body.ID
}

func (f *agentRevocationFixture) epoch(t *testing.T, agentID string) *ssdomain.AgentRevocationEpoch {
	t.Helper()
	epoch, err := f.s.RevocationEpochs.FindByAgent(context.Background(), tenancydomain.DefaultTenantID, agentID)
	if err != nil {
		t.Fatal(err)
	}
	return epoch
}

// reissueAt は製品が発行した access token と同じ claim を持ち、iat だけを issuedAt に
// 置いたトークンを、製品と同じ署名鍵で作る。発行時刻は秒単位なので、エポックの後に
// 発行したトークンを時計を待たずに作るにはこうするしかない。
func (f *agentRevocationFixture) reissueAt(t *testing.T, token string, issuedAt time.Time) string {
	t.Helper()
	raw, err := base64.RawURLEncoding.DecodeString(strings.Split(token, ".")[1])
	if err != nil {
		t.Fatal(err)
	}
	var claims map[string]any
	if err := json.Unmarshal(raw, &claims); err != nil {
		t.Fatal(err)
	}
	claims["iat"] = issuedAt.Unix()
	claims["jti"] = "reissued-" + strings.ReplaceAll(issuedAt.Format(time.RFC3339Nano), ":", "")
	key, err := f.s.KeyStore.GetActiveKey(f.s.RealmContext(t, "default"), time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	reissued, err := tokensjose.SignPS256(key.PrivateKey, key.Kid, map[string]string{"typ": "at+jwt"}, claims)
	if err != nil {
		t.Fatal(err)
	}
	return reissued
}

// killA1 は管理者として A1 の KillAgent を呼び、呼ぶ直前と直後の時刻を返す。
func (f *agentRevocationFixture) killA1(t *testing.T) (time.Time, time.Time) {
	t.Helper()
	before := time.Now().UTC()
	f.admin(t, http.MethodPost, "/api/admin/v1/agents/"+fixtureAgentA1+"/kill", nil)
	return before, time.Now().UTC()
}

// assertA1Revoked は、停止が A1 の失効エポックを reason で [before, after] の時刻まで進め、
// RevocationEpochAdvanced と AgentAccessRevoked を A1 について発行したことを確かめる。
func (f *agentRevocationFixture) assertA1Revoked(t *testing.T, reason ssdomain.RevocationReason, before, after time.Time) {
	t.Helper()
	epoch := f.epoch(t, fixtureAgentA1)
	if epoch == nil || epoch.Epoch.Before(before) || epoch.Epoch.After(after) || epoch.Reason != reason {
		t.Fatalf("epoch=%+v, want reason=%s within [%s, %s]", epoch, reason, before, after)
	}
	var advanced, revoked bool
	for _, event := range f.s.Events.All() {
		switch e := event.(type) {
		case *ssdomain.RevocationEpochAdvanced:
			advanced = advanced || (e.AgentID == fixtureAgentA1 && e.Epoch.Equal(epoch.Epoch) && e.Reason == reason)
		case *ssdomain.AgentAccessRevoked:
			revoked = revoked || (e.AgentID == fixtureAgentA1 && e.Reason == reason)
		}
	}
	if !advanced || !revoked {
		t.Fatalf("RevocationEpochAdvanced=%v AgentAccessRevoked=%v; events=%v", advanced, revoked, f.s.Events.Types())
	}
}

func (f *agentRevocationFixture) deliveries(t *testing.T, streamID string) []*ssdomain.SecurityEventDelivery {
	t.Helper()
	deliveries, err := f.s.SharedSignals.DeliveryRepo.ListByStream(context.Background(), tenancydomain.DefaultTenantID, streamID)
	if err != nil {
		t.Fatal(err)
	}
	return deliveries
}

// 強制終了の前に `/token` が発行したトークンを、強制終了の前後で `/introspect` へ
// 問い合わせる。前で active=true を観測しておくので、false が強制終了の結果だと読める。
//
//spec:covers EX-SHAREDSIGNALS-001-01: KillAgent が失効エポックを要求の時刻へ進めて RevocationEpochAdvanced と AgentAccessRevoked を発行し、強制終了の前に `/token` が発行したトークンの `/introspect` が active=true から active=false へ変わる。
func TestKillAgentRevokesTokensIssuedBeforeIt(t *testing.T) {
	t.Parallel()
	f := newAgentSignalsFixture(t)
	at1 := f.clientCredentials(t, agentClientID(fixtureAgentA1))
	f.requireActive(t, "A1 のトークン", at1)

	before, after := f.killA1(t)

	f.assertA1Revoked(t, ssdomain.RevocationReasonAgentKilled, before, after)
	if body := f.s.Introspect(t, "default", at1); body["active"] != false || len(body) != 1 {
		t.Fatalf("after kill introspection=%v, want only active=false", body)
	}
}

// 無効化から再有効化した後に発行したトークンは、同じ Agent のものでも失効対象にしない。
// 比較の向きを取り違えた実装を見分けるため、無効化の前に発行したトークンが無効のままで
// あることも同じテストで観測する。強制終了は一方向の終端で、発行時の Agent が Active で
// なければエポックによらず無効になる (REQ-OAUTH2-012) ので、この対照には使えない。
//
//spec:covers EX-SHAREDSIGNALS-001-02: DisableAgent が失効エポックを進めた後に EnableAgent で再有効化すると、`issued_at` が新しいエポックより後のトークンは `/introspect` で active=true と client_id を返し、エポックより前のトークンは active=false のままである。
func TestTokenIssuedAfterTheEpochStaysActive(t *testing.T) {
	t.Parallel()
	f := newAgentSignalsFixture(t)
	at1 := f.clientCredentials(t, agentClientID(fixtureAgentA1))

	for _, action := range []string{"disable", "enable"} {
		f.admin(t, http.MethodPost, "/api/admin/v1/agents/"+fixtureAgentA1+"/"+action, nil)
	}

	epoch := f.epoch(t, fixtureAgentA1)
	if epoch == nil || epoch.Reason != ssdomain.RevocationReasonAgentDisabled {
		t.Fatalf("epoch=%+v, want reason=AgentDisabled", epoch)
	}
	body := f.s.Introspect(t, "default", f.reissueAt(t, at1, epoch.Epoch.Add(time.Second)))
	if body["active"] != true || body["client_id"] != agentClientID(fixtureAgentA1) {
		t.Fatalf("token issued after the epoch: introspection=%v, want active=true for %s", body, agentClientID(fixtureAgentA1))
	}
	f.requireInactive(t, "エポックより前に発行したトークン", at1)
}

// 受信側に到達できない送信ストリームがある状態で強制終了する。強制終了の応答が返った
// 時点で、配送はまだ 1 度も試みられていない。
//
//spec:covers EX-SHAREDSIGNALS-007-01: 受信側へ到達できない送信ストリームがあっても、KillAgent の応答の時点で失効エポックは進んでトークンの `/introspect` は active=false を返し、そのストリームの SecurityEventDelivery は試行 0 回の pending として配送待ちの一覧に載る。
func TestKillAdvancesTheEpochWhileTheReceiverIsUnreachable(t *testing.T) {
	t.Parallel()
	f := newAgentSignalsFixture(t)
	streamID := f.registerTransmitter(t, "https://unreachable.invalid/events")
	at1 := f.clientCredentials(t, agentClientID(fixtureAgentA1))

	before, after := f.killA1(t)

	f.assertA1Revoked(t, ssdomain.RevocationReasonAgentKilled, before, after)
	f.requireInactive(t, "強制終了した A1 のトークン", at1)
	deliveries := f.deliveries(t, streamID)
	if len(deliveries) != 1 || deliveries[0].Status != ssdomain.SecurityEventDeliveryStatusPending || deliveries[0].AttemptCount != 0 {
		t.Fatalf("deliveries=%+v, want one pending delivery with no attempt", deliveries)
	}
	now := time.Now().UTC()
	due, err := f.s.SharedSignals.DeliveryRepo.ClaimDue(context.Background(), now, now.Add(time.Minute), 10, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(due) != 1 || due[0].ID != deliveries[0].ID {
		t.Fatalf("due=%+v, want the pending delivery to be due for an attempt", due)
	}
}

// 削除は Agent の行を消す。削除の確定より後に動く反応器がエポックを記録でき、Agent を引かずに
// SET の主体を組めることを、管理 API の削除から観測する。
//
//spec:covers REQ-SHAREDSIGNALS-001, EX-SHAREDSIGNALS-001-03: DeleteAgent が失効エポックを理由 AgentDeleted で削除の時刻へ進めて RevocationEpochAdvanced と AgentAccessRevoked を発行し、送信ストリームに主体が削除した Agent、reason が AgentDeleted、initiating_entity が admin の pending の配送を作り、削除の前に発行したトークンの `/introspect` が active=false を返す。
func TestDeletingAgentPropagatesRevocation(t *testing.T) {
	t.Parallel()
	f := newAgentSignalsFixture(t)
	streamID := f.registerTransmitter(t, "https://receiver.example/events")
	at1 := f.clientCredentials(t, agentClientID(fixtureAgentA1))
	f.requireActive(t, "A1 のトークン", at1)

	before := time.Now().UTC().Add(-time.Second)
	f.admin(t, http.MethodDelete, "/api/admin/v1/agents/"+fixtureAgentA1, nil)
	after := time.Now().UTC().Add(time.Second)

	f.assertA1Revoked(t, ssdomain.RevocationReasonAgentDeleted, before, after)
	deliveries := f.deliveries(t, streamID)
	if len(deliveries) != 1 || deliveries[0].Status != ssdomain.SecurityEventDeliveryStatusPending {
		t.Fatalf("deliveries=%+v, want one pending delivery", deliveries)
	}
	set := deliveries[0].Event
	if set == nil || set.Subject.PrincipalID != fixtureAgentA1 || set.Reason == nil || *set.Reason != ssdomain.RevocationReasonAgentDeleted || set.InitiatingEntity != ssdomain.InitiatingEntityAdmin {
		t.Fatalf("SET event=%+v, want subject A1, reason AgentDeleted, initiating_entity admin", set)
	}
	f.requireInactive(t, "削除した A1 のトークン", at1)
}
