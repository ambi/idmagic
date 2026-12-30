package usecases_test

// セキュリティイベントの配送と SSF ストリームの状態遷移表から予測し、実装の結果と比べる。

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/ambi/idmagic/idmagic/shared/clock"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
	"github.com/ambi/idmagic/idmagic/shared/testing_statematrix"
	ssdomain "github.com/ambi/idmagic/idmagic/sharedsignals/domain"
	ssusecases "github.com/ambi/idmagic/idmagic/sharedsignals/internal/usecases"
	ssports "github.com/ambi/idmagic/idmagic/sharedsignals/ports"
)

//spec:covers REQ-SHAREDSIGNALS-006, REQ-SHAREDSIGNALS-013: SecurityEventDeliveryLifecycle の表のすべてのセルと乱数の操作列で、状態とイベントが表の予測と一致すること。
func TestSecurityEventDeliveryLifecycleFollowsTheStateMatrix(t *testing.T) {
	testing_statematrix.Model{
		Source: "../../testdata/SecurityEventDeliveryLifecycle.statemachine.json", Seed: 11224,
		// 再試行の時刻の到来は保存せずに時刻で判定し、イベントは次の試行の始めに発行する。Apply がそこで確かめる。
		Silent: []string{"SecurityEventDeliveryRetried"},
		New:    func(t *testing.T) testing_statematrix.Subject { t.Helper(); return newDeliverySubject(t) },
	}.Check(t)
}

// attemptLimit は、試行の回数の上限をテストが選べる設定の読み取りである。
type attemptLimit struct {
	ssports.SsfTransmitterConfigRepository
	limit int
}

func (r *attemptLimit) FindByStream(ctx context.Context, tenantID, streamID string) (*ssdomain.SsfTransmitterConfig, error) {
	config, err := r.SsfTransmitterConfigRepository.FindByStream(ctx, tenantID, streamID)
	if config != nil {
		config.MaxDeliveryAttempts = r.limit
	}
	return config, err
}

type deliverySubject struct {
	deps   ssusecases.DeliverDeps
	admin  ssusecases.AdminStreamDeps
	limit  *attemptLimit
	pusher *fakePusher
	now    time.Time
	events []string
}

func newDeliverySubject(t *testing.T) *deliverySubject {
	t.Helper()
	stores := ssStores(t)
	s := &deliverySubject{limit: &attemptLimit{SsfTransmitterConfigRepository: stores.TransmitterConfigRepo}, pusher: &fakePusher{}, now: clock.Now().Add(time.Minute)}
	seedConfigForStream(t, stores.TransmitterConfigRepo, 3)
	seedDelivery(t, stores.DeliveryRepo, rows.ID("stream_1"), ssdomain.SecurityEventDeliveryStatusPending, 0)
	emit := func(event spec.DomainEvent) error { s.events = append(s.events, event.EventType()); return nil }
	s.deps = deliverDeps(t, stores.DeliveryRepo, s.limit, s.pusher)
	s.deps.Emit, s.deps.RandomDelay = emit, func(limit time.Duration) time.Duration { return limit }
	s.admin = ssusecases.AdminStreamDeps{StreamRepo: s.deps.StreamRepo, DeliveryRepo: stores.DeliveryRepo, Emit: emit}
	return s
}

func (s *deliverySubject) delivery(t *testing.T) *ssdomain.SecurityEventDelivery {
	t.Helper()
	listed, err := s.deps.DeliveryRepo.ListByStream(t.Context(), deliveryTestTenantID, rows.ID("stream_1"))
	if err != nil || len(listed) != 1 {
		t.Fatalf("deliveries = %+v, err = %v", listed, err)
	}
	return listed[0]
}

// state は配送の状態を返す。再試行の時刻が到来した failed は、表の pending である。
func (s *deliverySubject) state(t *testing.T) string {
	t.Helper()
	d := s.delivery(t)
	if d.Status == ssdomain.SecurityEventDeliveryStatusFailed && !s.now.Before(*d.NextAttemptAt) {
		return "pending"
	}
	return string(d.Status)
}

func (s *deliverySubject) attempt(t *testing.T, result error, limit int) {
	t.Helper()
	// 連続の失敗によるストリームの自動停止は別の状態機械なので、失敗の数え直しで起こさない。
	if err := s.deps.StreamRepo.RecordDeliverySuccess(t.Context(), deliveryTestTenantID, rows.ID("stream_1")); err != nil {
		t.Fatal(err)
	}
	s.pusher.err, s.limit.limit = result, limit
	if _, err := ssusecases.ProcessDueDeliveries(t.Context(), s.deps, s.now, 10); err != nil {
		t.Fatal(err)
	}
}

var errReceiverDown = errors.New("receiver is down")

// 上限に届かない試行の上限と、一回の試行で使い切る上限である。
const (
	attemptsRemain    = 1000
	attemptsExhausted = 1
)

func (s *deliverySubject) Seed(t *testing.T, state string) {
	t.Helper()
	switch state {
	case "pending":
	case "delivered":
		s.attempt(t, nil, attemptsRemain)
	case "failed":
		s.attempt(t, errReceiverDown, attemptsRemain)
	case "dead_letter":
		s.attempt(t, errReceiverDown, attemptsExhausted)
	default:
		t.Fatalf("表の状態 %q を置く方法をテストが知らない", state)
	}
}

func (s *deliverySubject) Apply(t *testing.T, cell testing_statematrix.Cell) testing_statematrix.Observation {
	t.Helper()
	before := s.delivery(t)
	s.events = nil
	var preceding []string
	switch cell.Operation {
	case "配送の試行":
		if cell.State == "pending" && before.Status == ssdomain.SecurityEventDeliveryStatusFailed {
			preceding = append(preceding, "SecurityEventDeliveryRetried")
		}
		switch cell.Outcome.Condition {
		case "", "受信側が受理":
			s.attempt(t, nil, attemptsRemain)
		case "失敗し、試行の回数が上限未満":
			s.attempt(t, errReceiverDown, attemptsRemain)
		case "失敗し、試行の回数が上限":
			// 上限に達した試行も、失敗のイベントを発行してから dead_letter のイベントを発行する。
			preceding = append(preceding, "SecurityEventDeliveryFailed")
			s.attempt(t, errReceiverDown, attemptsExhausted)
		default:
			t.Fatalf("表の条件 %q を作る方法をテストが知らない", cell.Outcome.Condition)
		}
	case "再試行の時刻の到来":
		if before.NextAttemptAt != nil && s.now.Before(*before.NextAttemptAt) {
			s.now = *before.NextAttemptAt
		} else {
			s.now = s.now.Add(time.Hour)
		}
	case "管理者によるやり直し":
		if _, err := ssusecases.RedeliverDeadLetteredDeliveries(deliveryAdminCtx(), s.admin, rows.ID("stream_1"), s.now); err != nil {
			t.Fatal(err)
		}
	default:
		t.Fatalf("表の操作 %q を起こす方法をテストが知らない", cell.Operation)
	}
	for _, want := range preceding {
		if len(s.events) == 0 || s.events[0] != want {
			t.Fatalf("%s: events = %v、先に %s を発行するはずである", cell, s.events, want)
		}
		s.events = s.events[1:]
	}
	return testing_statematrix.Observation{State: s.state(t), Events: s.events}
}

func deliveryAdminCtx() context.Context { return adminStreamTestCtx() }

//spec:covers REQ-SHAREDSIGNALS-011, REQ-SHAREDSIGNALS-024: SsfStreamLifecycle の表のすべてのセルと乱数の操作列で、管理者と受信側の操作の結果、状態、イベントが表の予測と一致すること。
func TestSsfStreamLifecycleFollowsTheStateMatrix(t *testing.T) {
	testing_statematrix.Model{
		Source: "../../testdata/SsfStreamLifecycle.statemachine.json", Seed: 11225,
		Event: func(cell testing_statematrix.Cell) string {
			return map[string]string{"無効化": "SsfStreamDisabled", "再有効化": "SsfStreamEnabled", "一時停止": "SsfStreamPaused", "削除": "SsfStreamDeleted"}[cell.Operation]
		},
		New: func(t *testing.T) testing_statematrix.Subject { t.Helper(); return newStreamSubject(t) },
	}.Check(t)
}

const modelClient = "model-client"

// streamSubject は、受信側のクライアントが作った送信側のストリームである。SET の受信は、同じ状態に置いた
// 受信側のストリームで確かめる。
type streamSubject struct {
	deps     ssusecases.AdminStreamDeps
	events   *[]spec.DomainEvent
	receiver *receiveTestDeps
	verifier *fakeVerifier
	id       string
	now      time.Time
	// byClient は、管理者と受信側のどちらでもよい操作を、交互に起こすために使う。
	byClient bool
}

func newStreamSubject(t *testing.T) *streamSubject {
	t.Helper()
	s := &streamSubject{id: rows.ID("model-stream"), now: clock.Now()}
	s.deps, s.events = newAdminStreamDeps(t)
	if err := s.deps.StreamRepo.Create(t.Context(), &ssdomain.SsfStream{
		ID: s.id, TenantID: rows.ID("tenant-a"), Direction: ssdomain.SsfStreamDirectionTransmit, Status: ssdomain.SsfStreamStatusEnabled,
		EventTypes: []ssdomain.CaepEventType{ssdomain.CaepEventTypeSessionRevoked}, ClientID: modelClient, CreatedAt: s.now,
	}); err != nil {
		t.Fatal(err)
	}
	return s
}

func (s *streamSubject) client(status ssdomain.SsfStreamStatus) error {
	_, err := ssusecases.ChangeClientStreamStatus(adminStreamTestCtx(), s.deps, modelClient, s.id, status, "", s.now)
	return err
}

func (s *streamSubject) enable(byClient bool) error {
	if byClient {
		return s.client(ssdomain.SsfStreamStatusEnabled)
	}
	_, err := ssusecases.EnableSsfStream(adminStreamTestCtx(), s.deps, s.id, s.now)
	return err
}

func (s *streamSubject) disable(byClient bool) error {
	if byClient {
		return s.client(ssdomain.SsfStreamStatusDisabled)
	}
	_, err := ssusecases.DisableSsfStream(adminStreamTestCtx(), s.deps, s.id, s.now)
	return err
}

func (s *streamSubject) remove(byClient bool) error {
	if byClient {
		return ssusecases.DeleteClientStream(adminStreamTestCtx(), s.deps, modelClient, s.id, s.now)
	}
	return ssusecases.DeleteSsfStream(adminStreamTestCtx(), s.deps, s.id, s.now)
}

func (s *streamSubject) Seed(t *testing.T, state string) {
	t.Helper()
	var err error
	switch state {
	case "enabled":
	case "paused":
		err = s.client(ssdomain.SsfStreamStatusPaused)
	case "disabled":
		err = s.disable(true)
	case "deleted":
		err = s.remove(false)
	default:
		t.Fatalf("表の状態 %q を置く方法をテストが知らない", state)
	}
	if err != nil {
		t.Fatal(err)
	}
}

// stopBy は、止まったストリームを、管理者か受信側が止めたことにする。
func (s *streamSubject) stopBy(t *testing.T, client bool) {
	t.Helper()
	if err := errors.Join(s.enable(false), s.disable(client)); err != nil {
		t.Fatal(err)
	}
}

func (s *streamSubject) Apply(t *testing.T, cell testing_statematrix.Cell) testing_statematrix.Observation {
	t.Helper()
	s.byClient = !s.byClient
	byClient := s.byClient
	switch cell.Outcome.Condition {
	case "", "受信側のストリーム", "送信側のストリーム":
	case "管理者が止めたストリームへの受信側の要求":
		s.stopBy(t, false)
		byClient = true
	case "それ以外":
		// 一時停止は受信側だけが求める。ほかの操作では、管理者が止めたストリームを管理者が動かすことも試す。
		byClient = byClient || cell.Operation == "一時停止"
		s.stopBy(t, byClient)
	default:
		t.Fatalf("表の条件 %q を作る方法をテストが知らない", cell.Outcome.Condition)
	}
	*s.events = nil
	var err error
	switch cell.Operation {
	case "無効化":
		err = s.disable(byClient)
	case "再有効化":
		err = s.enable(byClient)
	case "一時停止":
		err = s.client(ssdomain.SsfStreamStatusPaused)
	case "削除":
		err = s.remove(byClient)
	case "SET の受信":
		err = s.receive(t, cell)
	default:
		t.Fatalf("表の操作 %q を起こす方法をテストが知らない", cell.Operation)
	}
	observed := testing_statematrix.Observation{State: "deleted"}
	switch {
	case err == nil:
	case errors.Is(err, ssusecases.ErrStreamHeld):
		observed.Refusal = "403 ssf_stream_held_by_administrator"
	case errors.Is(err, ssusecases.ErrStreamNotFound):
		observed.Refusal = "404 ssf_stream_not_found"
	case errors.Is(err, ssusecases.ErrSecurityEventRejected):
		observed.Refusal = "400 security_event_rejected"
	default:
		t.Fatal(err)
	}
	stream, err := s.deps.StreamRepo.FindByID(t.Context(), rows.ID("tenant-a"), s.id)
	if err != nil {
		t.Fatal(err)
	}
	if stream != nil {
		observed.State = string(stream.Status)
	}
	for _, event := range *s.events {
		observed.Events = append(observed.Events, event.EventType())
	}
	return observed
}

// receive は、有効なら受理される SET を一つ送る。
func (s *streamSubject) receive(t *testing.T, cell testing_statematrix.Cell) error {
	t.Helper()
	if s.receiver == nil {
		s.verifier = &fakeVerifier{}
		receiver := newReceiveTestDeps(t, s.verifier)
		s.receiver = &receiver
		seedReceiveStream(t, receiver, ssdomain.SsfStreamStatusEnabled)
		seedReceiveAgent(t, receiver, rows.ID("agent_1"))
	}
	s.verifier.result = validAgentEvent(uuid.NewV4().String(), receiveTestTenantID, rows.ID("agent_1"))
	target := receiveTestStreamID
	var err error
	switch {
	case cell.State == "paused" || cell.Outcome.Condition == "送信側のストリーム":
		// 一時停止は送信側のストリームだけが取る。
		target = s.id
	case cell.State == "disabled":
		_, err = ssusecases.DisableSsfStream(receiveTestCtx(), s.deps, target, s.now)
	case cell.State == "enabled":
		_, err = ssusecases.EnableSsfStream(receiveTestCtx(), s.deps, target, s.now)
	case cell.State == "deleted":
		if err = ssusecases.DeleteSsfStream(receiveTestCtx(), s.deps, target, s.now); errors.Is(err, ssusecases.ErrStreamNotFound) {
			err = nil
		}
	}
	if err != nil {
		t.Fatal(err)
	}
	*s.events = nil
	return ssusecases.ReceiveSecurityEvent(receiveTestCtx(), s.receiver.deps, target, "token", s.now)
}
