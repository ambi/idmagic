package usecases_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	"github.com/ambi/idmagic/idmagic/shared/spec"
	ssdomain "github.com/ambi/idmagic/idmagic/sharedsignals/domain"
	ssusecases "github.com/ambi/idmagic/idmagic/sharedsignals/internal/usecases"
	ssports "github.com/ambi/idmagic/idmagic/sharedsignals/ports"
)

// fakePusher records Push calls and returns a scripted error (nil = success).
type fakePusher struct {
	err   error
	calls int
}

func (f *fakePusher) Push(_ context.Context, _, _, _ string) error {
	f.calls++
	return f.err
}

var deliveryTestTenantID = rows.ID("tenant-a")

func seedDelivery(t *testing.T, repo ssports.SecurityEventDeliveryRepository, streamID string, status ssdomain.SecurityEventDeliveryStatus, attemptCount int) {
	t.Helper()
	ensureStream(t, deliveryTestTenantID, streamID)
	id := rows.ID("d1")
	d := &ssdomain.SecurityEventDelivery{
		ID: id, TenantID: deliveryTestTenantID, StreamID: streamID, SetJTI: "jti_" + id,
		Event: &ssdomain.CaepEvent{
			EventType:      ssdomain.CaepEventTypeSessionRevoked,
			Subject:        ssdomain.SsfSubject{SubjectType: ssdomain.SsfSubjectTypeAgent, TenantID: deliveryTestTenantID, PrincipalID: rows.ID("agent_1")},
			EventTimestamp: time.Now().UTC(), InitiatingEntity: ssdomain.InitiatingEntityAdmin,
		},
		Status: status, AttemptCount: attemptCount, CreatedAt: time.Now().UTC(),
	}
	if err := repo.Save(context.Background(), d); err != nil {
		t.Fatalf("seed delivery %s: %v", id, err)
	}
}

// deliverDeps は、有効なストリーム stream_1 と orphan_stream を持つ配送の依存を返す。署名は形だけである。
func deliverDeps(t *testing.T, deliveries ssports.SecurityEventDeliveryRepository, configs ssports.SsfTransmitterConfigRepository, pusher ssports.SecurityEventPusher) ssusecases.DeliverDeps {
	t.Helper()
	streams := ssStores(t).StreamRepo
	for _, id := range []string{rows.ID("stream_1"), rows.ID("orphan_stream")} {
		if err := streams.Save(t.Context(), &ssdomain.SsfStream{
			ID: id, TenantID: deliveryTestTenantID, Direction: ssdomain.SsfStreamDirectionTransmit, Status: ssdomain.SsfStreamStatusEnabled,
			EventTypes: []ssdomain.CaepEventType{ssdomain.CaepEventTypeSessionRevoked}, CreatedAt: time.Now().UTC(),
		}); err != nil {
			t.Fatal(err)
		}
	}
	return ssusecases.DeliverDeps{
		DeliveryRepo: deliveries, TransmitterConfigRepo: configs, StreamRepo: streams, Pusher: pusher, Signer: &capturingSigner{},
		IssuerFor: func(context.Context, string) (string, error) { return "https://idp.example", nil },
	}
}

func seedConfigForStream(t *testing.T, repo ssports.SsfTransmitterConfigRepository, maxAttempts int) {
	t.Helper()
	streamID := rows.ID("stream_1")
	ensureStream(t, deliveryTestTenantID, streamID)
	if err := repo.Save(context.Background(), deliveryTestTenantID, &ssdomain.SsfTransmitterConfig{
		StreamID: streamID, DeliveryEndpoint: "https://receiver.example/" + streamID, Audience: "https://receiver.example/" + streamID,
		MaxDeliveryAttempts: maxAttempts,
	}); err != nil {
		t.Fatalf("seed config for %s: %v", streamID, err)
	}
}

// TestProcessDueDeliveries_SuccessMarksDelivered — RED: push が成功したら
// delivered へ遷移し SecurityEventTransmitted を emit する。
func TestProcessDueDeliveries_SuccessMarksDelivered(t *testing.T) {
	ctx := context.Background()
	deliveryRepo := ssStores(t).DeliveryRepo
	configRepo := ssStores(t).TransmitterConfigRepo
	seedConfigForStream(t, configRepo, 3)
	seedDelivery(t, deliveryRepo, rows.ID("stream_1"), ssdomain.SecurityEventDeliveryStatusPending, 0)

	var emitted []spec.DomainEvent
	pusher := &fakePusher{}
	deps := deliverDeps(t, deliveryRepo, configRepo, pusher)
	deps.Emit = func(e spec.DomainEvent) error { emitted = append(emitted, e); return nil }
	now := time.Now().UTC()
	n, err := ssusecases.ProcessDueDeliveries(ctx, deps, now, 10)
	if err != nil {
		t.Fatalf("ProcessDueDeliveries: %v", err)
	}
	if n != 1 || pusher.calls != 1 {
		t.Fatalf("processed=%d pusher.calls=%d, want 1/1", n, pusher.calls)
	}

	deliveries, _ := deliveryRepo.ListByStream(ctx, rows.ID("tenant-a"), rows.ID("stream_1"))
	if len(deliveries) != 1 || deliveries[0].Status != ssdomain.SecurityEventDeliveryStatusDelivered || deliveries[0].DeliveredAt == nil {
		t.Fatalf("unexpected delivery state: %+v", deliveries)
	}
	if len(emitted) != 1 || emitted[0].EventType() != "SecurityEventTransmitted" {
		t.Fatalf("expected SecurityEventTransmitted, got %+v", emitted)
	}
}

// TestProcessDueDeliveries_FailureBelowMaxSchedulesBackoffRetry — RED: 失敗かつ
// max_delivery_attempts 未満なら failed へ遷移し next_attempt_at を exponential
// backoff で設定、SecurityEventDeliveryFailed を emit する。
func TestProcessDueDeliveries_FailureBelowMaxSchedulesBackoffRetry(t *testing.T) {
	ctx := context.Background()
	deliveryRepo := ssStores(t).DeliveryRepo
	configRepo := ssStores(t).TransmitterConfigRepo
	seedConfigForStream(t, configRepo, 5)
	seedDelivery(t, deliveryRepo, rows.ID("stream_1"), ssdomain.SecurityEventDeliveryStatusPending, 0)

	var emitted []spec.DomainEvent
	pusher := &fakePusher{err: errors.New("receiver unreachable")}
	deps := deliverDeps(t, deliveryRepo, configRepo, pusher)
	deps.Emit = func(e spec.DomainEvent) error { emitted = append(emitted, e); return nil }
	deps.RandomDelay = func(time.Duration) time.Duration { return time.Second }
	now := time.Now().UTC()
	if _, err := ssusecases.ProcessDueDeliveries(ctx, deps, now, 10); err != nil {
		t.Fatalf("ProcessDueDeliveries: %v", err)
	}

	deliveries, _ := deliveryRepo.ListByStream(ctx, rows.ID("tenant-a"), rows.ID("stream_1"))
	d := deliveries[0]
	if d.Status != ssdomain.SecurityEventDeliveryStatusFailed || d.AttemptCount != 1 {
		t.Fatalf("unexpected delivery state: %+v", d)
	}
	if d.NextAttemptAt == nil || !d.NextAttemptAt.After(now) {
		t.Fatalf("expected next_attempt_at scheduled in the future, got %+v", d.NextAttemptAt)
	}
	if d.LastError == nil || *d.LastError == "" {
		t.Fatalf("expected last_error to be recorded")
	}
	if len(emitted) != 1 || emitted[0].EventType() != "SecurityEventDeliveryFailed" {
		t.Fatalf("expected SecurityEventDeliveryFailed, got %+v", emitted)
	}
}

//spec:covers REQ-SHAREDSIGNALS-006: 配送の失敗後に指数上限から選んだ待ち時間を保存し、0 と上限の両端も受け入れる。
func TestProcessDueDeliveries_RandomizesRetryTime(t *testing.T) {
	for _, tc := range []struct {
		attempts int
		limit    time.Duration
	}{
		{0, 30 * time.Second},
		{1, time.Minute},
		{2, 2 * time.Minute},
		{5, 16 * time.Minute},
		{6, 30 * time.Minute},
		{49, 30 * time.Minute},
	} {
		for _, chosen := range []time.Duration{0, tc.limit / 2, tc.limit} {
			ctx := context.Background()
			repo := ssStores(t).DeliveryRepo
			configs := ssStores(t).TransmitterConfigRepo
			seedConfigForStream(t, configs, 100)
			seedDelivery(t, repo, rows.ID("stream_1"), ssdomain.SecurityEventDeliveryStatusPending, tc.attempts)
			now := time.Now().UTC()
			var limit time.Duration
			deps := deliverDeps(t, repo, configs, &fakePusher{err: errors.New("unavailable")})
			deps.RandomDelay = func(upper time.Duration) time.Duration { limit = upper; return chosen }
			_, err := ssusecases.ProcessDueDeliveries(ctx, deps, now, 10)
			if err != nil {
				t.Fatal(err)
			}
			deliveries, err := repo.ListByStream(ctx, deliveryTestTenantID, rows.ID("stream_1"))
			if err != nil || len(deliveries) != 1 {
				t.Fatalf("deliveries=%v err=%v", deliveries, err)
			}
			d := deliveries[0]
			if limit != tc.limit || d.NextAttemptAt == nil || !d.NextAttemptAt.Equal(now.Add(chosen)) ||
				d.Status != ssdomain.SecurityEventDeliveryStatusFailed || d.AttemptCount != tc.attempts+1 {
				t.Fatalf("attempts=%d limit=%v chosen=%v delivery=%+v", tc.attempts, limit, chosen, d)
			}
		}
	}
}

// TestProcessDueDeliveries_ExhaustingMaxAttemptsDeadLetters — RED: SCL シナリオ
// 「配送失敗は再試行され上限超過でdead_letterへ遷移する」: max_delivery_attempts=3
// で3回連続失敗すると3回目で dead_letter へ遷移する。
//
// イベント列を丸ごと比べるのは、最終失敗で SecurityEventDeliveryFailed を落とす実装と、
// 再試行のたびに SecurityEventDeliveryRetried を出さない実装を、最後のイベントだけを
// 見る表明では区別できないためである。
//
//spec:covers EX-SHAREDSIGNALS-006-01: 2 回の失敗は failed と次の試行時刻を残して Retried で再試行され、3 回目の失敗で dead_letter へ遷移し、3 回の失敗それぞれが Failed を、最終失敗が続けて DeadLettered を発行する。
func TestProcessDueDeliveries_ExhaustingMaxAttemptsDeadLetters(t *testing.T) {
	ctx := context.Background()
	deliveryRepo := ssStores(t).DeliveryRepo
	configRepo := ssStores(t).TransmitterConfigRepo
	seedConfigForStream(t, configRepo, 3)
	seedDelivery(t, deliveryRepo, rows.ID("stream_1"), ssdomain.SecurityEventDeliveryStatusPending, 0)

	var emitted []spec.DomainEvent
	pusher := &fakePusher{err: errors.New("receiver unreachable")}
	// 待ち時間は上限までの乱数なので、上限そのものを返して伸び方を決定的にする。
	deps := deliverDeps(t, deliveryRepo, configRepo, pusher)
	deps.Emit = func(e spec.DomainEvent) error { emitted = append(emitted, e); return nil }
	deps.RandomDelay = func(upper time.Duration) time.Duration { return upper }

	// now を毎回 1 時間ずつ進めて呼ぶ: backoff の上限 (30分) より確実に大きい
	// 間隔にすることで、直前の next_attempt_at が次の呼び出し時点で必ず due に
	// なるようにする。
	now := time.Now().UTC()

	// 1回目・2回目: failed へ。予定した再試行までの間隔も拾う。失敗するたびに
	// 待ち時間が伸びることは、時刻そのものではなく間隔でしか読めない。
	var delays []time.Duration
	for i := range 2 {
		if _, err := ssusecases.ProcessDueDeliveries(ctx, deps, now, 10); err != nil {
			t.Fatalf("attempt %d: ProcessDueDeliveries: %v", i+1, err)
		}
		scheduled, _ := deliveryRepo.ListByStream(ctx, rows.ID("tenant-a"), rows.ID("stream_1"))
		if scheduled[0].NextAttemptAt == nil {
			t.Fatalf("attempt %d: expected a failed delivery below the limit to be scheduled for retry, got %+v", i+1, scheduled[0])
		}
		delays = append(delays, scheduled[0].NextAttemptAt.Sub(now))
		now = now.Add(time.Hour)
	}
	mid, _ := deliveryRepo.ListByStream(ctx, rows.ID("tenant-a"), rows.ID("stream_1"))
	if mid[0].Status != ssdomain.SecurityEventDeliveryStatusFailed || mid[0].AttemptCount != 2 {
		t.Fatalf("expected failed/attempt=2 after 2 failures, got %+v", mid[0])
	}
	if delays[0] <= 0 || delays[1] <= delays[0] {
		t.Fatalf("retry delays = %v, want a positive delay that grows after the second failure", delays)
	}

	// 3回目: max_delivery_attempts に到達し dead_letter へ。
	if _, err := ssusecases.ProcessDueDeliveries(ctx, deps, now, 10); err != nil {
		t.Fatalf("attempt 3: ProcessDueDeliveries: %v", err)
	}
	final, _ := deliveryRepo.ListByStream(ctx, rows.ID("tenant-a"), rows.ID("stream_1"))
	if final[0].Status != ssdomain.SecurityEventDeliveryStatusDeadLetter || final[0].AttemptCount != 3 {
		t.Fatalf("expected dead_letter/attempt=3, got %+v", final[0])
	}
	if pusher.calls != 3 {
		t.Fatalf("expected 3 push attempts, got %d", pusher.calls)
	}
	if final[0].NextAttemptAt != nil {
		t.Fatalf("expected a dead-lettered delivery to have no next attempt, got %+v", final[0])
	}
	wantTypes := []string{
		"SecurityEventDeliveryFailed",
		"SecurityEventDeliveryRetried", "SecurityEventDeliveryFailed",
		"SecurityEventDeliveryRetried", "SecurityEventDeliveryFailed", "SecurityEventDeliveryDeadLettered",
	}
	if got := eventTypes(emitted); !slices.Equal(got, wantTypes) {
		t.Fatalf("events = %v, want %v", got, wantTypes)
	}
	var failedAttempts []int
	for _, event := range emitted {
		if failed, ok := event.(*ssdomain.SecurityEventDeliveryFailed); ok {
			failedAttempts = append(failedAttempts, failed.AttemptCount)
		}
	}
	if !slices.Equal(failedAttempts, []int{1, 2, 3}) {
		t.Fatalf("SecurityEventDeliveryFailed attempt counts = %v, want [1 2 3]", failedAttempts)
	}
}

// scriptedPusher は呼ばれた順に errs の要素を返す。尽きた後は成功する。
type scriptedPusher struct {
	errs  []error
	calls int
}

func (p *scriptedPusher) Push(context.Context, string, string, string) error {
	p.calls++
	if p.calls <= len(p.errs) {
		return p.errs[p.calls-1]
	}
	return nil
}

// 上限の 3 回目で配送が成功した場合は、上限に達していても dead_letter にしない。
// 試行回数で先に dead_letter を決めてから配送する実装は、ここで delivered を失う。
//
//spec:covers EX-SHAREDSIGNALS-006-02: 2 回失敗した配送が 3 回目で成功すると、上限の試行であっても delivered へ遷移して配達時刻を残し、SecurityEventTransmitted を発行して DeadLettered を発行しない。
func TestProcessDueDeliveries_SuccessOnTheLastAllowedAttemptDelivers(t *testing.T) {
	ctx := context.Background()
	deliveryRepo := ssStores(t).DeliveryRepo
	configRepo := ssStores(t).TransmitterConfigRepo
	seedConfigForStream(t, configRepo, 3)
	seedDelivery(t, deliveryRepo, rows.ID("stream_1"), ssdomain.SecurityEventDeliveryStatusPending, 0)

	var emitted []spec.DomainEvent
	unreachable := errors.New("receiver unreachable")
	pusher := &scriptedPusher{errs: []error{unreachable, unreachable}}
	deps := deliverDeps(t, deliveryRepo, configRepo, pusher)
	deps.Emit = func(e spec.DomainEvent) error { emitted = append(emitted, e); return nil }
	now := time.Now().UTC()
	for attempt := range 3 {
		if _, err := ssusecases.ProcessDueDeliveries(ctx, deps, now, 10); err != nil {
			t.Fatalf("attempt %d: ProcessDueDeliveries: %v", attempt+1, err)
		}
		now = now.Add(time.Hour)
	}

	deliveries, _ := deliveryRepo.ListByStream(ctx, rows.ID("tenant-a"), rows.ID("stream_1"))
	d := deliveries[0]
	if d.Status != ssdomain.SecurityEventDeliveryStatusDelivered || d.AttemptCount != 3 || d.DeliveredAt == nil {
		t.Fatalf("expected delivered on the 3rd attempt, got %+v", d)
	}
	if pusher.calls != 3 {
		t.Fatalf("push calls = %d, want 3", pusher.calls)
	}
	wantTypes := []string{
		"SecurityEventDeliveryFailed",
		"SecurityEventDeliveryRetried", "SecurityEventDeliveryFailed",
		"SecurityEventDeliveryRetried", "SecurityEventTransmitted",
	}
	if got := eventTypes(emitted); !slices.Equal(got, wantTypes) {
		t.Fatalf("events = %v, want %v", got, wantTypes)
	}
}

func eventTypes(events []spec.DomainEvent) []string {
	types := make([]string, len(events))
	for i, event := range events {
		types[i] = event.EventType()
	}
	return types
}

// TestProcessDueDeliveries_RetryEmitsRetriedBeforeOutcome — RED: 直前が failed
// だった delivery を再試行するときは、結果イベントの前に
// SecurityEventDeliveryRetried を emit する。
func TestProcessDueDeliveries_RetryEmitsRetriedBeforeOutcome(t *testing.T) {
	ctx := context.Background()
	deliveryRepo := ssStores(t).DeliveryRepo
	configRepo := ssStores(t).TransmitterConfigRepo
	seedConfigForStream(t, configRepo, 5)
	seedDelivery(t, deliveryRepo, rows.ID("stream_1"), ssdomain.SecurityEventDeliveryStatusFailed, 1)

	var emitted []spec.DomainEvent
	pusher := &fakePusher{}
	deps := deliverDeps(t, deliveryRepo, configRepo, pusher)
	deps.Emit = func(e spec.DomainEvent) error { emitted = append(emitted, e); return nil }
	if _, err := ssusecases.ProcessDueDeliveries(ctx, deps, time.Now().UTC(), 10); err != nil {
		t.Fatalf("ProcessDueDeliveries: %v", err)
	}
	if len(emitted) != 2 || emitted[0].EventType() != "SecurityEventDeliveryRetried" || emitted[1].EventType() != "SecurityEventTransmitted" {
		t.Fatalf("expected [Retried, Transmitted], got %+v", emitted)
	}
}

// TestProcessDueDeliveries_MissingTransmitterConfigFailsClosed — RED: stream の
// SsfTransmitterConfig が消えている (整合性が崩れたデータ) 場合は push を試みず
// 通常の失敗として扱う (エラーで batch 全体を止めない)。
func TestProcessDueDeliveries_MissingTransmitterConfigFailsClosed(t *testing.T) {
	ctx := context.Background()
	deliveryRepo := ssStores(t).DeliveryRepo
	configRepo := ssStores(t).TransmitterConfigRepo // no config seeded
	seedDelivery(t, deliveryRepo, rows.ID("orphan_stream"), ssdomain.SecurityEventDeliveryStatusPending, 0)

	pusher := &fakePusher{}
	deps := deliverDeps(t, deliveryRepo, configRepo, pusher)
	if _, err := ssusecases.ProcessDueDeliveries(ctx, deps, time.Now().UTC(), 10); err != nil {
		t.Fatalf("ProcessDueDeliveries: %v", err)
	}
	if pusher.calls != 0 {
		t.Fatalf("expected push not to be attempted without a transmitter config, got %d calls", pusher.calls)
	}
	deliveries, _ := deliveryRepo.ListByStream(ctx, rows.ID("tenant-a"), rows.ID("orphan_stream"))
	if deliveries[0].Status != ssdomain.SecurityEventDeliveryStatusFailed {
		t.Fatalf("expected failed status, got %+v", deliveries[0])
	}
}
