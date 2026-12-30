package usecases_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	ssdb "github.com/ambi/idmagic/idmagic/sharedsignals/internal/db_postgres"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
	ssports "github.com/ambi/idmagic/idmagic/sharedsignals/ports"

	"github.com/ambi/idmagic/idmagic/shared/spec"
	ssdomain "github.com/ambi/idmagic/idmagic/sharedsignals/domain"
	ssusecases "github.com/ambi/idmagic/idmagic/sharedsignals/internal/usecases"
)

type auditFixture struct {
	streams    ssports.SsfStreamRepository
	configs    ssports.SsfTransmitterConfigRepository
	deliveries ssports.SecurityEventDeliveryRepository
	signer     *capturingSigner
	pusher     *fakePusher
	emitted    *[]spec.DomainEvent
	deps       ssusecases.DeliverDeps
	stream     *ssdomain.SsfStream
	now        time.Time
}

func newAuditFixture(t *testing.T, auditTypes []string) *auditFixture {
	t.Helper()
	ctx := context.Background()
	now := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	streams, deliveries := ssStores(t).StreamRepo, ssStores(t).DeliveryRepo
	f := &auditFixture{
		streams: streams, configs: ssStores(t).TransmitterConfigRepo,
		deliveries: deliveries, signer: &capturingSigner{}, pusher: &fakePusher{},
		emitted: &[]spec.DomainEvent{}, now: now,
	}
	f.stream = &ssdomain.SsfStream{ID: rows.ID("s1"), TenantID: rows.ID("tenant-a"), Direction: ssdomain.SsfStreamDirectionTransmit, AuditEventTypes: auditTypes, Status: ssdomain.SsfStreamStatusEnabled, CreatedAt: now}
	if err := f.streams.Create(ctx, f.stream); err != nil {
		t.Fatal(err)
	}
	if err := f.configs.Create(ctx, rows.ID("tenant-a"), &ssdomain.SsfTransmitterConfig{StreamID: rows.ID("s1"), DeliveryEndpoint: "https://receiver.example", Audience: "aud", MaxDeliveryAttempts: 8}); err != nil {
		t.Fatal(err)
	}
	f.deps = ssusecases.DeliverDeps{
		DeliveryRepo: f.deliveries, TransmitterConfigRepo: f.configs, StreamRepo: f.streams, Pusher: f.pusher,
		Signer:    f.signer,
		IssuerFor: func(context.Context, string) (string, error) { return "https://idp.example", nil },
		Emit:      func(e spec.DomainEvent) error { *f.emitted = append(*f.emitted, e); return nil },
	}
	return f
}

func (f *auditFixture) capture(t *testing.T, id, eventType string) {
	t.Helper()
	event := ssdomain.NewAuditSetEvent(id, eventType, rows.ID("tenant-a"), f.now, map[string]any{"userId": "u1", "targetUserId": "u2", "email": "a@example.com"})
	db := rows.Isolated(t)
	tx, err := db.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := ssdb.CaptureAuditEventInTx(t.Context(), tx, event, f.now); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func (f *auditFixture) setStatus(t *testing.T, status ssdomain.SsfStreamStatus) {
	t.Helper()
	if _, err := f.streams.ChangeStatus(t.Context(), rows.ID("tenant-a"), rows.ID("s1"), ssdomain.StatusChange{Status: status, Actor: ssdomain.SsfStreamStatusActorReceiver, At: f.now}); err != nil {
		t.Fatal(err)
	}
}

func (f *auditFixture) countEvents(eventType string) int {
	n := 0
	for _, e := range *f.emitted {
		if e.EventType() == eventType {
			n++
		}
	}
	return n
}

func (f *auditFixture) list(t *testing.T) []*ssdomain.SecurityEventDelivery {
	t.Helper()
	deliveries, err := f.deliveries.ListByStream(context.Background(), rows.ID("tenant-a"), rows.ID("s1"))
	if err != nil {
		t.Fatal(err)
	}
	return deliveries
}

//spec:covers REQ-SHAREDSIGNALS-016: 署名する claims は許可した識別子だけで、再試行で jti が変わらず、成功のイベントを発行しない。
func TestAuditDeliverySignsMinimalSet(t *testing.T) {
	f := newAuditFixture(t, []string{"*"})
	f.capture(t, "e1", "UserUpdated")
	f.pusher.err = errors.New("receiver unreachable")
	if _, err := ssusecases.ProcessDueDeliveries(context.Background(), f.deps, f.now, 10); err != nil {
		t.Fatal(err)
	}
	firstJTI := f.signer.claims["jti"]
	claims := f.signer.claims
	events := claims["events"].(map[string]any)
	body, ok := events["urn:idmagic:secevent:audit:UserUpdated"].(map[string]any)
	if !ok {
		t.Fatalf("events = %#v", events)
	}
	if body["audit_event_id"] != "e1" || body["target_id"] != "u2" || body["tenant_id"] != rows.ID("tenant-a") {
		t.Fatalf("body = %#v", body)
	}
	if strings.Contains(fmt.Sprint(claims), "a@example.com") {
		t.Fatalf("claims contain personal data: %v", claims)
	}
	if !reflect.DeepEqual(claims["sub_id"], map[string]any{"format": "iss_sub", "iss": "https://idp.example", "sub": "u2"}) || claims["aud"] != "aud" || claims["iss"] != "https://idp.example" {
		t.Fatalf("claims = %#v", claims)
	}
	f.pusher.err = nil
	if _, err := ssusecases.ProcessDueDeliveries(context.Background(), f.deps, f.now.Add(time.Minute), 10); err != nil {
		t.Fatal(err)
	}
	if f.signer.claims["jti"] != firstJTI {
		t.Fatal("jti changed between attempts")
	}
	got := f.list(t)
	if got[0].Status != ssdomain.SecurityEventDeliveryStatusDelivered {
		t.Fatalf("delivery = %+v", got[0])
	}
	for _, e := range *f.emitted {
		if e.EventType() == "SecurityEventTransmitted" || e.EventType() == "SecurityEventDeliveryRetried" {
			t.Fatalf("emitted %s for an audit delivery", e.EventType())
		}
	}
}

//spec:covers REQ-SHAREDSIGNALS-015: 購読の種類、状態、向きで配送を作るかが決まる。
//spec:covers EX-SHAREDSIGNALS-015-02: 配送の結果のイベントは配送を生まない。
func TestCaptureSelectsSubscribedStreams(t *testing.T) {
	f := newAuditFixture(t, []string{"UserCreated"})
	f.capture(t, "other", "GroupCreated")
	f.capture(t, "outcome", "SecurityEventDeliveryFailed")
	if got := f.list(t); len(got) != 0 {
		t.Fatalf("deliveries = %d", len(got))
	}
	f.capture(t, "match", "UserCreated")
	if got := f.list(t); len(got) != 1 || got[0].AuditEvent == nil || got[0].AuditEvent.EventID != "match" || got[0].SetJTI == "" {
		t.Fatalf("deliveries = %+v", got)
	}
	f.setStatus(t, ssdomain.SsfStreamStatusPaused)
	f.capture(t, "while-paused", "UserCreated")
	if got := f.list(t); len(got) != 2 {
		t.Fatalf("captured while paused: %d", len(got))
	}
	f.setStatus(t, ssdomain.SsfStreamStatusDisabled)
	f.capture(t, "while-disabled", "UserCreated")
	if got := f.list(t); len(got) != 0 {
		t.Fatalf("captured or held while disabled: %d", len(got))
	}
}

//spec:covers REQ-SHAREDSIGNALS-018, EX-SHAREDSIGNALS-018-01, EX-SHAREDSIGNALS-018-02: 閾値で一時停止し、停止中の監査も保持し、再有効化で保持した配送をすべて作成順に送る。
//spec:covers SSF10-STATUS-NO-TRANSMIT: 一時停止中は Stream Updated Event だけを送る。
//spec:covers REQ-SHAREDSIGNALS-027, EX-SHAREDSIGNALS-027-01, SSF10-STREAM-UPDATED: 自動の停止を Stream Updated Event で知らせる。
func TestConsecutiveFailuresPauseTheStreamAndHoldDeliveries(t *testing.T) {
	f := newAuditFixture(t, []string{"*"})
	f.pusher.err = errors.New("receiver unreachable")
	now := f.now
	process := func() {
		t.Helper()
		if _, err := ssusecases.ProcessDueDeliveries(context.Background(), f.deps, now, 100); err != nil {
			t.Fatal(err)
		}
	}
	for i := range ssdomain.AutoPauseFailures {
		f.now = now
		f.capture(t, fmt.Sprintf("e%02d", i), "UserCreated")
		process()
		now = now.Add(4 * time.Minute)
	}
	stream, err := f.streams.FindByID(context.Background(), rows.ID("tenant-a"), rows.ID("s1"))
	if err != nil || stream.Status != ssdomain.SsfStreamStatusPaused || stream.StatusChangedBy != ssdomain.SsfStreamStatusActorSystem {
		t.Fatalf("stream = %+v err=%v", stream, err)
	}
	if f.countEvents("SsfStreamAutoPaused") != 1 || f.countEvents("SsfStreamAutoDisabled") != 0 {
		t.Fatalf("events = %v", eventTypes(*f.emitted))
	}
	f.now = now
	f.capture(t, "while-paused", "UserCreated")

	f.pusher.err = nil
	calls := f.pusher.calls
	now = now.Add(2 * time.Hour)
	process()
	process()
	if f.pusher.calls != calls+1 {
		t.Fatalf("sent %d while paused, want only the stream-updated event", f.pusher.calls-calls)
	}
	updated, ok := f.signer.claims["events"].(map[string]any)[streamUpdatedURI].(map[string]any)
	if !ok || updated["status"] != "paused" {
		t.Fatalf("claims = %v", f.signer.claims)
	}

	admin := ssusecases.AdminStreamDeps{StreamRepo: f.streams, DeliveryRepo: f.deliveries, Emit: f.deps.Emit}
	if _, err := ssusecases.EnableSsfStream(adminStreamTestCtx(), admin, rows.ID("s1"), now); err != nil {
		t.Fatal(err)
	}
	stream, _ = f.streams.FindByID(context.Background(), rows.ID("tenant-a"), rows.ID("s1"))
	if stream.ConsecutiveFailures != 0 || stream.FirstFailureAt != nil {
		t.Fatalf("failures not cleared: %+v", stream)
	}
	for range 4 {
		process()
	}
	for _, d := range f.list(t) {
		if d.AuditEvent != nil && d.Status != ssdomain.SecurityEventDeliveryStatusDelivered && d.Status != ssdomain.SecurityEventDeliveryStatusDeadLetter {
			t.Fatalf("held delivery did not resume: %+v", d)
		}
		if d.AuditEvent != nil && d.AuditEvent.EventID == "while-paused" && d.Status != ssdomain.SecurityEventDeliveryStatusDelivered {
			t.Fatalf("the event captured while paused was lost: %+v", d)
		}
	}
}

// 前の成功で連続の失敗は途切れる。同じ周に成功と失敗が続いても、失敗は 1 回から数え直す。
//
//spec:covers REQ-SHAREDSIGNALS-018: 受理された配送は、その周の後の失敗より前に連続の失敗の記録を消す。
func TestAcceptedDeliveryResetsTheFailureCountWithinACycle(t *testing.T) {
	f := newAuditFixture(t, []string{"*"})
	for range 5 {
		if _, err := f.streams.RecordDeliveryFailure(t.Context(), rows.ID("tenant-a"), rows.ID("s1"), f.now); err != nil {
			t.Fatal(err)
		}
	}
	f.capture(t, "e1", "UserCreated")
	f.now = f.now.Add(time.Second)
	f.capture(t, "e2", "UserCreated")
	f.deps.Pusher = &scriptedPusher{errs: []error{nil, errors.New("down")}}
	if _, err := ssusecases.ProcessDueDeliveries(t.Context(), f.deps, f.now, 100); err != nil {
		t.Fatal(err)
	}
	if stream, _ := f.streams.FindByID(t.Context(), rows.ID("tenant-a"), rows.ID("s1")); stream.ConsecutiveFailures != 1 {
		t.Fatalf("consecutive failures = %d, want 1", stream.ConsecutiveFailures)
	}
}

// statusChangingPusher は最初の配送の間にストリームを無効化する。
type statusChangingPusher struct {
	f     *auditFixture
	t     *testing.T
	calls int
}

func (p *statusChangingPusher) Push(ctx context.Context, _, _, _ string) error {
	p.calls++
	if _, err := p.f.streams.ChangeStatus(ctx, rows.ID("tenant-a"), rows.ID("s1"), ssdomain.StatusChange{
		Status: ssdomain.SsfStreamStatusDisabled, Actor: ssdomain.SsfStreamStatusActorReceiver, At: p.f.now,
	}); err != nil {
		p.t.Error(err)
	}
	return errors.New("down")
}

//spec:covers REQ-SHAREDSIGNALS-008, SSF10-STATUS-NO-TRANSMIT: 送信の間に無効化したストリームの配送を、試行の結果の保存で戻さない。
func TestDisablingDuringAPushDoesNotResurrectTheDelivery(t *testing.T) {
	f := newAuditFixture(t, []string{"*"})
	f.capture(t, "e1", "UserCreated")
	f.capture(t, "e2", "UserCreated")
	pusher := &statusChangingPusher{f: f, t: t}
	f.deps.Pusher = pusher
	if _, err := ssusecases.ProcessDueDeliveries(t.Context(), f.deps, f.now, 100); err != nil {
		t.Fatal(err)
	}
	if got := f.list(t); len(got) != 0 || pusher.calls != 1 {
		t.Fatalf("calls=%d deliveries=%+v", pusher.calls, got)
	}
}

func (f *auditFixture) ownByClient(t *testing.T, scopes ssusecases.ClientScopes) {
	t.Helper()
	if _, err := f.streams.Delete(t.Context(), rows.ID("tenant-a"), rows.ID("s1")); err != nil {
		t.Fatal(err)
	}
	f.stream.ClientID = rows.ID("client-1")
	if err := f.streams.Create(t.Context(), f.stream); err != nil {
		t.Fatal(err)
	}
	// ストリームを削除すると送信設定も消えるので、作り直す。
	if err := f.configs.Create(t.Context(), rows.ID("tenant-a"), &ssdomain.SsfTransmitterConfig{StreamID: rows.ID("s1"), DeliveryEndpoint: "https://receiver.example", Audience: "aud", MaxDeliveryAttempts: 8}); err != nil {
		t.Fatal(err)
	}
	f.deps.ClientScopes = scopes
}

//spec:covers REQ-SHAREDSIGNALS-026, EX-SHAREDSIGNALS-026-01, REQ-SHAREDSIGNALS-027: クライアントが消えたか許可を失ったストリームは、接続せずに無効化し、配送を捨て、Stream Updated Event を作らない。
func TestLostClientPermissionDisablesTheStream(t *testing.T) {
	for name, scopes := range map[string][]string{"deleted": nil, "read only": {"ssf.read"}} {
		t.Run(name, func(t *testing.T) {
			f := newAuditFixture(t, []string{"*"})
			f.ownByClient(t, func(_ context.Context, tenantID, clientID string) ([]string, error) {
				if tenantID != rows.ID("tenant-a") || clientID != rows.ID("client-1") {
					t.Fatalf("looked up %s/%s", tenantID, clientID)
				}
				return scopes, nil
			})
			f.capture(t, "e1", "UserCreated")
			for range 2 {
				if _, err := ssusecases.ProcessDueDeliveries(t.Context(), f.deps, f.now, 100); err != nil {
					t.Fatal(err)
				}
			}
			stream, _ := f.streams.FindByID(t.Context(), rows.ID("tenant-a"), rows.ID("s1"))
			if f.pusher.calls != 0 || stream.Status != ssdomain.SsfStreamStatusDisabled || stream.StatusChangedBy != ssdomain.SsfStreamStatusActorSystem {
				t.Fatalf("calls=%d stream=%+v", f.pusher.calls, stream)
			}
			if got := f.list(t); len(got) != 0 {
				t.Fatalf("deliveries = %+v", got)
			}
			if got := eventTypes(*f.emitted); len(got) != 1 || got[0] != "SsfStreamAutoDisabled" {
				t.Fatalf("events = %v", got)
			}
		})
	}
}

//spec:covers REQ-SHAREDSIGNALS-026: 許可を確かめられない間は接続せず、試行の回数を使わず、確かめられたら送る。
func TestUnverifiablePermissionKeepsTheDelivery(t *testing.T) {
	f := newAuditFixture(t, []string{"*"})
	f.ownByClient(t, nil)
	f.capture(t, "e1", "UserCreated")
	unavailable := func(context.Context, string, string) ([]string, error) { return nil, errors.New("storage down") }
	now := f.now
	for _, scopes := range []ssusecases.ClientScopes{nil, unavailable} {
		f.deps.ClientScopes = scopes
		if _, err := ssusecases.ProcessDueDeliveries(t.Context(), f.deps, now, 100); err == nil {
			t.Fatal("want the failure to be reported")
		}
		got := f.list(t)
		if f.pusher.calls != 0 || len(got) != 1 || got[0].AttemptCount != 0 || got[0].Status != ssdomain.SecurityEventDeliveryStatusPending {
			t.Fatalf("calls=%d deliveries=%+v", f.pusher.calls, got)
		}
		now = now.Add(time.Hour)
	}
	f.deps.ClientScopes = func(context.Context, string, string) ([]string, error) { return []string{"ssf.manage"}, nil }
	if _, err := ssusecases.ProcessDueDeliveries(t.Context(), f.deps, now, 100); err != nil || f.pusher.calls != 1 {
		t.Fatalf("calls=%d err=%v", f.pusher.calls, err)
	}
}

//spec:covers REQ-SHAREDSIGNALS-018: 失敗したらそのストリームの残りを送らず、残りの試行の回数を使わない。
func TestDeliveryStopsAtFirstFailurePerStream(t *testing.T) {
	f := newAuditFixture(t, []string{"*"})
	for i := range 5 {
		f.capture(t, fmt.Sprintf("e%d", i), "UserCreated")
	}
	f.pusher.err = errors.New("receiver unreachable")
	if _, err := ssusecases.ProcessDueDeliveries(context.Background(), f.deps, f.now, 100); err != nil {
		t.Fatal(err)
	}
	if f.pusher.calls != 1 {
		t.Fatalf("calls = %d", f.pusher.calls)
	}
	attempts := 0
	for _, d := range f.list(t) {
		attempts += d.AttemptCount
	}
	if attempts != 1 {
		t.Fatalf("attempts = %d", attempts)
	}
}
