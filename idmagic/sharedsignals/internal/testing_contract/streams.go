package testing_contract

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/shared/testing_invariants"
	"github.com/ambi/idmagic/idmagic/shared/testing_roundtrip"
	ssdomain "github.com/ambi/idmagic/idmagic/sharedsignals/domain"
	ssports "github.com/ambi/idmagic/idmagic/sharedsignals/ports"
)

// StreamFixture の TenantA と TenantB は存在するテナントで、UserID は TenantA の利用者である。NewID は UUID を返す。
type StreamFixture struct {
	Streams      ssports.SsfStreamRepository
	Transmitters ssports.SsfTransmitterConfigRepository
	Receivers    ssports.SsfReceiverConfigRepository
	Deliveries   ssports.SecurityEventDeliveryRepository
	Received     ssports.ReceivedSecurityEventRepository
	UserEpochs   ssports.UserRevocationEpochRepository
	TenantA      string
	TenantB      string
	UserID       string
	Now          time.Time
	NewID        func() string
}

// RunStreams は、ストリーム、送受信の設定、配送、受理の記録、利用者の失効の保存先の約束を検査する。
func RunStreams(t *testing.T, newFixture func(*testing.T) StreamFixture) {
	t.Helper()
	for _, p := range []struct {
		name  string
		check func(*testing.T, StreamFixture)
	}{
		{"ストリームの往復", streamRoundTrip},
		{"ストリームのテナント", streamTenant},
		{"状態の変更", streamStatusChange},
		{"状態の変更と配送", streamStatusDeliveries},
		{"クライアントのストリーム", clientStream},
		{"検証の間隔", verificationInterval},
		{"連続失敗による一時停止", streamAutoPause},
		{"送信の設定", transmitterConfig},
		{"受信の設定", receiverConfig},
		{"配送の往復", deliveryRoundTrip},
		{"試行の結果", deliveryAttempt},
		{"配送の取り出し", deliveryClaim},
		{"配送のやり直しと掃除", deliveryRedeliverAndPurge},
		{"受理の記録", receivedEvents},
		{"利用者の失効", userEpochs},
	} {
		t.Run(p.name, func(t *testing.T) { p.check(t, newFixture(t)) })
	}
}

// operationOwned は保存が書かない項目を往復から外す。
var operationOwned = []testing_roundtrip.Exempt{
	testing_roundtrip.Except("ConsecutiveFailures", "配送の結果だけが更新する"),
	testing_roundtrip.Except("FirstFailureAt", "配送の結果だけが更新する"),
	testing_roundtrip.Except("LastVerificationAt", "検証の予約だけが更新する"),
}

func newStream(f StreamFixture, tenantID string, direction ssdomain.SsfStreamDirection) *ssdomain.SsfStream {
	return &ssdomain.SsfStream{
		ID: f.NewID(), TenantID: tenantID, Direction: direction, EventTypes: []ssdomain.CaepEventType{ssdomain.CaepEventTypeSessionRevoked},
		Status: ssdomain.SsfStreamStatusEnabled, CreatedAt: f.Now,
	}
}

func saveStream(t *testing.T, f StreamFixture, s *ssdomain.SsfStream) {
	t.Helper()
	if err := f.Streams.Create(context.Background(), s); err != nil {
		t.Fatalf("Save stream: %v", err)
	}
}

// neverChange は、対象がないときに呼ばれてはならない change を返す。
func neverChange[T any](t *testing.T) func(*T) error {
	t.Helper()
	return func(got *T) error {
		t.Errorf("対象がないのに change を呼んだ: %+v", got)
		return nil
	}
}

func findStream(t *testing.T, f StreamFixture, tenantID, id string) *ssdomain.SsfStream {
	t.Helper()
	got, err := f.Streams.FindByID(context.Background(), tenantID, id)
	if err != nil {
		t.Fatalf("FindByID: %v", err)
	}
	return got
}

// streamRoundTrip は、ストリームのすべての項目を ID と一覧から読み戻し、削除で消えることを確かめる。配送と受理は
// 読み出したストリームの向き、状態、購読で判定する。
//
//spec:covers REQ-SHAREDSIGNALS-008, REQ-SHAREDSIGNALS-019: ストリームの向き、購読するイベント、状態、監査の購読をすべて ID と一覧から読み戻し、保存は配送の結果が更新する連続失敗の記録を変えず、削除で消えること。
func streamRoundTrip(t *testing.T, f StreamFixture) {
	t.Helper()
	ctx := context.Background()
	updatedAt, firstFailure := f.Now.Add(time.Minute), f.Now.Add(2*time.Minute)
	full := newStream(f, f.TenantA, ssdomain.SsfStreamDirectionTransmit)
	full.EventTypes = []ssdomain.CaepEventType{ssdomain.CaepEventTypeSessionRevoked, ssdomain.CaepEventTypeCredentialChange}
	full.Status, full.UpdatedAt, full.AuditEventTypes = ssdomain.SsfStreamStatusDisabled, &updatedAt, []string{"UserCreated"}
	full.StatusChangedBy, full.StatusReason = ssdomain.SsfStreamStatusActorAdmin, "maintenance"
	full.ClientID, full.EventsRequested, full.Description = "client-"+full.ID, []string{"https://example.com/unknown"}, "receiver"
	testing_roundtrip.RequireFullyPopulated(t, *full, operationOwned...)
	saveStream(t, f, full)
	got := findStream(t, f, f.TenantA, full.ID)
	if got == nil {
		t.Fatal("保存したストリームを読めない")
	}
	testing_roundtrip.AssertEqual(t, *full, *got, operationOwned...)
	testing_invariants.RequireRejected(t, *full,
		func(s *ssdomain.SsfStream) error { return f.Streams.Create(ctx, s) },
		func() (*ssdomain.SsfStream, error) { return f.Streams.FindByID(ctx, f.TenantA, full.ID) })
	// 連続の失敗の記録は配送の結果だけが更新する。保存は記録を書かず、既存の記録を消さない。
	if got.ConsecutiveFailures != 0 || got.FirstFailureAt != nil {
		t.Fatalf("新しいストリームの失敗の記録 = (%d, %v)、記録なしのはず", got.ConsecutiveFailures, got.FirstFailureAt)
	}
	if _, err := f.Streams.RecordDeliveryFailure(ctx, f.TenantA, full.ID, firstFailure); err != nil {
		t.Fatalf("RecordDeliveryFailure: %v", err)
	}
	forged := *full
	forged.ConsecutiveFailures, forged.FirstFailureAt = 0, nil
	forged.Status, forged.StatusChangedBy, forged.StatusReason = ssdomain.SsfStreamStatusEnabled, ssdomain.SsfStreamStatusActorReceiver, ""
	testing_invariants.RequireCreateKeepsExisting(t, &forged,
		func(s *ssdomain.SsfStream) error { return f.Streams.Create(ctx, s) },
		func() (*ssdomain.SsfStream, error) { return f.Streams.FindByID(ctx, f.TenantA, full.ID) })
	testing_invariants.RequireUpdateLocksRow(t, func(during func()) error {
		_, err := f.Streams.Update(ctx, f.TenantA, full.ID, func(*ssdomain.SsfStream) error { during(); return nil })
		return err
	})
	// 更新は設定だけを書く。change が状態と失敗の記録を書き換えても、保存しない。
	changedAt := f.Now.Add(3 * time.Minute)
	want := *findStream(t, f, f.TenantA, full.ID)
	want.EventTypes, want.AuditEventTypes, want.EventsRequested = []ssdomain.CaepEventType{ssdomain.CaepEventTypeSessionRevoked}, []string{"UserDeleted"}, []string{"https://example.com/other"}
	want.Description, want.UpdatedAt = "changed", &changedAt
	if _, err := f.Streams.Update(ctx, f.TenantA, full.ID, func(s *ssdomain.SsfStream) error {
		*s = want
		s.ConsecutiveFailures, s.FirstFailureAt = 0, nil
		s.Status, s.StatusChangedBy, s.StatusReason = forged.Status, forged.StatusChangedBy, forged.StatusReason
		return nil
	}); err != nil {
		t.Fatalf("Update: %v", err)
	}
	testing_roundtrip.AssertEqual(t, want, *findStream(t, f, f.TenantA, full.ID))
	testing_invariants.RequireRejected(t, want,
		func(invalid *ssdomain.SsfStream) error {
			_, err := f.Streams.Update(ctx, f.TenantA, full.ID, func(s *ssdomain.SsfStream) error { *s = *invalid; return nil })
			return err
		},
		func() (*ssdomain.SsfStream, error) { return f.Streams.FindByID(ctx, f.TenantA, full.ID) })
	got = findStream(t, f, f.TenantA, full.ID)
	if got == nil || got.ConsecutiveFailures != 1 || got.FirstFailureAt == nil || !got.FirstFailureAt.Equal(firstFailure) {
		t.Fatalf("再保存の後の失敗の記録 = %+v、(1, %v) のままのはず", got, firstFailure)
	}
	// 状態は ChangeStatus だけが変える。古い読み取りからの保存で、管理者の停止を外さない。
	if got.Status != full.Status || got.StatusChangedBy != full.StatusChangedBy || got.StatusReason != full.StatusReason {
		t.Fatalf("再保存の後の状態 = %+v、%s のままのはず", got, full.Status)
	}
	all, err := f.Streams.ListAll(ctx, f.TenantA)
	if err != nil {
		t.Fatalf("ListAll: %v", err)
	}
	index := slices.IndexFunc(all, func(s *ssdomain.SsfStream) bool { return s.ID == full.ID })
	if index < 0 {
		t.Fatalf("ListAll にストリームがない: %+v", all)
	}
	testing_roundtrip.AssertEqual(t, *got, *all[index])
	if deleted, err := f.Streams.Delete(ctx, f.TenantA, full.ID); err != nil || !deleted {
		t.Fatalf("Delete = (%v, %v)、削除したはず", deleted, err)
	}
	if deleted, err := f.Streams.Delete(ctx, f.TenantA, full.ID); err != nil || deleted {
		t.Fatalf("二度目の Delete = (%v, %v)、何も削除しないはず", deleted, err)
	}
	if updated, err := f.Streams.Update(ctx, f.TenantA, full.ID, neverChange[ssdomain.SsfStream](t)); err != nil || updated != nil {
		t.Fatalf("削除したストリームの Update = (%+v, %v)", updated, err)
	}
	if got := findStream(t, f, f.TenantA, full.ID); got != nil {
		t.Fatalf("削除したストリームが残る: %+v", got)
	}
}

// streamTenant は、別のテナントを指定した参照、失敗の記録、削除がストリームに届かないことを確かめる。
//
//spec:covers REQ-SHAREDSIGNALS-005, REQ-SHAREDSIGNALS-011: 別のテナントを指定したストリームの取得、一覧、失敗の記録、削除はストリームに届かないこと。
func streamTenant(t *testing.T, f StreamFixture) {
	t.Helper()
	ctx := context.Background()
	s := newStream(f, f.TenantA, ssdomain.SsfStreamDirectionReceive)
	saveStream(t, f, s)
	if got := findStream(t, f, f.TenantB, s.ID); got != nil {
		t.Fatalf("別のテナントの FindByID = %+v", got)
	}
	if listed, err := f.Streams.ListAll(ctx, f.TenantB); err != nil || slices.ContainsFunc(listed, func(o *ssdomain.SsfStream) bool { return o.ID == s.ID }) {
		t.Fatalf("別のテナントの ListAll = (%+v, %v)", listed, err)
	}
	if disabled, err := f.Streams.RecordDeliveryFailure(ctx, f.TenantB, s.ID, f.Now); err != nil || disabled {
		t.Fatalf("別のテナントの RecordDeliveryFailure = (%v, %v)", disabled, err)
	}
	if deleted, err := f.Streams.Delete(ctx, f.TenantB, s.ID); err != nil || deleted {
		t.Fatalf("別のテナントの Delete = (%v, %v)", deleted, err)
	}
	if updated, err := f.Streams.Update(ctx, f.TenantB, s.ID, neverChange[ssdomain.SsfStream](t)); err != nil || updated != nil {
		t.Fatalf("別のテナントの Update = (%+v, %v)", updated, err)
	}
	if got := findStream(t, f, f.TenantA, s.ID); got == nil || got.ConsecutiveFailures != 0 {
		t.Fatalf("別のテナントの操作の後のストリーム = %+v、変わらないはず", got)
	}
}

func changeStatus(t *testing.T, f StreamFixture, id string, status ssdomain.SsfStreamStatus, actor ssdomain.SsfStreamStatusActor) *ssdomain.StatusChangeResult {
	t.Helper()
	result, err := f.Streams.ChangeStatus(context.Background(), f.TenantA, id, ssdomain.StatusChange{Status: status, Actor: actor, Reason: "by " + string(actor), At: f.Now.Add(time.Hour)})
	if err != nil {
		t.Fatalf("ChangeStatus: %v", err)
	}
	return result
}

// streamStatusChange は、状態の変更が変更者と理由を残し、管理者の停止を管理者だけが外せることを確かめる。
//
//spec:covers REQ-SHAREDSIGNALS-024: 状態の変更は前の状態を返して変更者と理由を残し、管理者が止めたストリームを受信側と System は変えも消しもせず、別のテナントと存在しないストリームには届かないこと。
func streamStatusChange(t *testing.T, f StreamFixture) {
	t.Helper()
	ctx := context.Background()
	s := newStream(f, f.TenantA, ssdomain.SsfStreamDirectionTransmit)
	saveStream(t, f, s)
	if _, err := f.Streams.RecordDeliveryFailure(ctx, f.TenantA, s.ID, f.Now); err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct {
		status            ssdomain.SsfStreamStatus
		actor             ssdomain.SsfStreamStatusActor
		previous, current ssdomain.SsfStreamStatus
		applied           bool
	}{
		{ssdomain.SsfStreamStatusPaused, ssdomain.SsfStreamStatusActorReceiver, ssdomain.SsfStreamStatusEnabled, ssdomain.SsfStreamStatusPaused, true},
		{ssdomain.SsfStreamStatusDisabled, ssdomain.SsfStreamStatusActorAdmin, ssdomain.SsfStreamStatusPaused, ssdomain.SsfStreamStatusDisabled, true},
		{ssdomain.SsfStreamStatusEnabled, ssdomain.SsfStreamStatusActorReceiver, ssdomain.SsfStreamStatusDisabled, ssdomain.SsfStreamStatusDisabled, false},
		{ssdomain.SsfStreamStatusPaused, ssdomain.SsfStreamStatusActorSystem, ssdomain.SsfStreamStatusDisabled, ssdomain.SsfStreamStatusDisabled, false},
		{ssdomain.SsfStreamStatusEnabled, ssdomain.SsfStreamStatusActorAdmin, ssdomain.SsfStreamStatusDisabled, ssdomain.SsfStreamStatusEnabled, true},
		{ssdomain.SsfStreamStatusDisabled, ssdomain.SsfStreamStatusActorReceiver, ssdomain.SsfStreamStatusEnabled, ssdomain.SsfStreamStatusDisabled, true},
		{ssdomain.SsfStreamStatusEnabled, ssdomain.SsfStreamStatusActorReceiver, ssdomain.SsfStreamStatusDisabled, ssdomain.SsfStreamStatusEnabled, true},
	} {
		result := changeStatus(t, f, s.ID, step.status, step.actor)
		got := findStream(t, f, f.TenantA, s.ID)
		if result == nil || result.Previous != step.previous || result.Applied != step.applied || got.Status != step.current {
			t.Fatalf("%s による %s = (%+v, %s)、want %+v", step.actor, step.status, result, got.Status, step)
		}
		if step.applied && (got.StatusChangedBy != step.actor || got.StatusReason != "by "+string(step.actor) || got.UpdatedAt == nil || !got.UpdatedAt.Equal(f.Now.Add(time.Hour))) {
			t.Fatalf("変更の記録 = %+v", got)
		}
	}
	if got := findStream(t, f, f.TenantA, s.ID); got.ConsecutiveFailures != 0 || got.FirstFailureAt != nil {
		t.Fatalf("再有効化の後の失敗の記録 = %+v、消えるはず", got)
	}
	if result, err := f.Streams.ChangeStatus(ctx, f.TenantB, s.ID, ssdomain.StatusChange{Status: ssdomain.SsfStreamStatusPaused, Actor: ssdomain.SsfStreamStatusActorAdmin, At: f.Now}); err != nil || result != nil {
		t.Fatalf("別のテナントの ChangeStatus = (%+v, %v)、nil のはず", result, err)
	}

	changeStatus(t, f, s.ID, ssdomain.SsfStreamStatusDisabled, ssdomain.SsfStreamStatusActorAdmin)
	if deleted, err := f.Streams.DeleteUnlessHeld(ctx, f.TenantA, s.ID); err != nil || deleted {
		t.Fatalf("管理者が止めたストリームの DeleteUnlessHeld = (%v, %v)", deleted, err)
	}
	changeStatus(t, f, s.ID, ssdomain.SsfStreamStatusEnabled, ssdomain.SsfStreamStatusActorAdmin)
	if deleted, err := f.Streams.DeleteUnlessHeld(ctx, f.TenantB, s.ID); err != nil || deleted {
		t.Fatalf("別のテナントの DeleteUnlessHeld = (%v, %v)", deleted, err)
	}
	if deleted, err := f.Streams.DeleteUnlessHeld(ctx, f.TenantA, s.ID); err != nil || !deleted || findStream(t, f, f.TenantA, s.ID) != nil {
		t.Fatalf("DeleteUnlessHeld = (%v, %v)、消えるはず", deleted, err)
	}
}

// streamStatusDeliveries は、一時停止が配送を保持し、再有効化が待ち時間をなくし、無効化が未送信の配送を捨てることを
// 確かめる。Stream Updated Event だけは停止中も取り出せる。
//
//spec:covers REQ-SHAREDSIGNALS-018, REQ-SHAREDSIGNALS-008: 一時停止の間は Stream Updated Event だけを取り出して残りを保持し、再有効化で待ち時間なく取り出し、無効化は未送信の配送を捨てて終端の配送と Stream Updated Event を残すこと。
func streamStatusDeliveries(t *testing.T, f StreamFixture) {
	t.Helper()
	ctx := context.Background()
	s, other := newStream(f, f.TenantA, ssdomain.SsfStreamDirectionTransmit), newStream(f, f.TenantA, ssdomain.SsfStreamDirectionTransmit)
	saveStream(t, f, s)
	saveStream(t, f, other)
	base, later := f.Now.Add(-48*time.Hour), f.Now.Add(time.Hour)
	pending, waiting, dead := newDelivery(f, s, ssdomain.SecurityEventDeliveryStatusPending, base), newDelivery(f, s, ssdomain.SecurityEventDeliveryStatusFailed, base.Add(time.Second)), newDelivery(f, s, ssdomain.SecurityEventDeliveryStatusDeadLetter, base)
	waiting.NextAttemptAt = &later
	update := controlDelivery(f, s, base.Add(2*time.Second))
	update.StreamUpdate = &ssdomain.StreamUpdatedEvent{Status: ssdomain.SsfStreamStatusPaused}
	otherPending := newDelivery(f, other, ssdomain.SecurityEventDeliveryStatusPending, later.Add(time.Hour))
	otherPending.NextAttemptAt = &later
	for _, d := range []*ssdomain.SecurityEventDelivery{pending, waiting, dead, update, otherPending} {
		saveDelivery(t, f, d)
	}
	claim := func(perStream int) []string {
		t.Helper()
		claimed, err := f.Deliveries.ClaimDue(ctx, f.Now, f.Now.Add(time.Minute), perStream, 1000)
		if err != nil {
			t.Fatalf("ClaimDue: %v", err)
		}
		slices.SortFunc(claimed, func(a, b *ssdomain.SecurityEventDelivery) int { return a.CreatedAt.Compare(b.CreatedAt) })
		ids := []string{}
		for _, d := range claimed {
			if d.StreamID == s.ID {
				ids = append(ids, d.ID)
			}
		}
		return ids
	}

	changeStatus(t, f, s.ID, ssdomain.SsfStreamStatusPaused, ssdomain.SsfStreamStatusActorSystem)
	if got := claim(1); !slices.Equal(got, []string{update.ID}) {
		t.Fatalf("一時停止中の取り出し = %v、%s だけのはず", got, update.ID)
	}
	if got := listDeliveries(t, f, f.TenantA, s.ID); len(got) != 4 {
		t.Fatalf("一時停止中の配送 = %d 件、すべて残るはず", len(got))
	}
	changeStatus(t, f, s.ID, ssdomain.SsfStreamStatusEnabled, ssdomain.SsfStreamStatusActorReceiver)
	if got := claim(10); !slices.Equal(got, []string{pending.ID, waiting.ID, update.ID}) {
		t.Fatalf("再有効化の後の取り出し = %v、作成順にすべてのはず", got)
	}
	// すでに enabled のストリームを enabled にしても、再試行の待ち時間を縮めない。
	changeStatus(t, f, s.ID, ssdomain.SsfStreamStatusEnabled, ssdomain.SsfStreamStatusActorReceiver)
	if got := claim(10); len(got) != 0 {
		t.Fatalf("状態の変わらない有効化の後の取り出し = %v", got)
	}

	changeStatus(t, f, s.ID, ssdomain.SsfStreamStatusDisabled, ssdomain.SsfStreamStatusActorAdmin)
	kept := map[string]bool{}
	for _, d := range listDeliveries(t, f, f.TenantA, s.ID) {
		kept[d.ID] = true
	}
	if len(kept) != 2 || !kept[dead.ID] || !kept[update.ID] {
		t.Fatalf("無効化の後の配送 = %v、dead_letter と Stream Updated Event だけのはず", kept)
	}
	if err := f.Deliveries.DiscardUndelivered(ctx, f.TenantB, s.ID); err != nil || len(listDeliveries(t, f, f.TenantA, s.ID)) != 2 {
		t.Fatalf("別のテナントの DiscardUndelivered が届いた: %v", err)
	}
	if err := f.Deliveries.DiscardUndelivered(ctx, f.TenantA, s.ID); err != nil {
		t.Fatalf("DiscardUndelivered: %v", err)
	}
	if got := listDeliveries(t, f, f.TenantA, s.ID); len(got) != 1 || got[0].ID != dead.ID {
		t.Fatalf("DiscardUndelivered の後の配送 = %+v", got)
	}
	if got := listDeliveries(t, f, f.TenantA, other.ID); len(got) != 1 || got[0].NextAttemptAt == nil || !got[0].NextAttemptAt.Equal(later) {
		t.Fatalf("ほかのストリームの配送 = %+v、変わらないはず", got)
	}
}

// clientStream は、一つのクライアントが持てるストリームをテナントごとに一つに限ることを確かめる。
//
//spec:covers REQ-SHAREDSIGNALS-023: 同じテナントの同じクライアントの二つ目の保存だけを拒否し、管理者のストリームと別のテナントは妨げないこと。
func clientStream(t *testing.T, f StreamFixture) {
	t.Helper()
	ctx := context.Background()
	clientID := "client-" + f.NewID()
	first, second := newStream(f, f.TenantA, ssdomain.SsfStreamDirectionTransmit), newStream(f, f.TenantA, ssdomain.SsfStreamDirectionTransmit)
	first.ClientID, second.ClientID = clientID, clientID
	saveStream(t, f, first)
	if err := f.Streams.Create(ctx, second); !errors.Is(err, ssdomain.ErrClientStreamExists) {
		t.Fatalf("二つ目の Save = %v、ErrClientStreamExists のはず", err)
	}
	if got := findStream(t, f, f.TenantA, second.ID); got != nil {
		t.Fatalf("拒否したストリームが残る: %+v", got)
	}
	saveStream(t, f, newStream(f, f.TenantA, ssdomain.SsfStreamDirectionTransmit))
	saveStream(t, f, newStream(f, f.TenantA, ssdomain.SsfStreamDirectionTransmit))
	elsewhere := newStream(f, f.TenantB, ssdomain.SsfStreamDirectionTransmit)
	elsewhere.ClientID = clientID
	saveStream(t, f, elsewhere)
}

// verificationInterval は、検証の予約が間隔ごとに一つだけ成功することを確かめる。
//
//spec:covers REQ-SHAREDSIGNALS-025: 検証の予約は、前の予約から間隔が過ぎたときだけ成功し、別のテナントからは成功しないこと。
func verificationInterval(t *testing.T, f StreamFixture) {
	t.Helper()
	ctx := context.Background()
	s := newStream(f, f.TenantA, ssdomain.SsfStreamDirectionTransmit)
	saveStream(t, f, s)
	for _, step := range []struct {
		tenant string
		at     time.Duration
		want   bool
	}{
		{f.TenantB, 0, false}, {f.TenantA, 0, true}, {f.TenantA, time.Minute - time.Second, false}, {f.TenantA, time.Minute, true}, {f.TenantA, time.Minute + time.Second, false},
	} {
		if got, err := f.Streams.ReserveVerification(ctx, step.tenant, s.ID, f.Now.Add(step.at), time.Minute); err != nil || got != step.want {
			t.Fatalf("%v 後の ReserveVerification = (%v, %v)、%v のはず", step.at, got, err, step.want)
		}
	}
	if _, err := f.Streams.Update(ctx, f.TenantA, s.ID, func(got *ssdomain.SsfStream) error { got.LastVerificationAt = nil; return nil }); err != nil {
		t.Fatalf("Update: %v", err)
	}
	if got := findStream(t, f, f.TenantA, s.ID); got.LastVerificationAt == nil || !got.LastVerificationAt.Equal(f.Now.Add(time.Minute)) {
		t.Fatalf("更新の後の検証の時刻 = %v、消えないはず", got.LastVerificationAt)
	}
}

// streamAutoPause は、連続の失敗が回数と経過時間の両方の閾値に達したときだけストリームを一時停止し、成功が記録を
// 消すことを確かめる。配送のジョブは true を受け取ったときだけ停止を通知する。
//
//spec:covers REQ-SHAREDSIGNALS-018: 連続の失敗が回数と経過時間の閾値に達したときに一度だけ有効なストリームを paused にして true を返し、成功は失敗の記録を消すこと。
func streamAutoPause(t *testing.T, f StreamFixture) {
	t.Helper()
	ctx := context.Background()
	s := newStream(f, f.TenantA, ssdomain.SsfStreamDirectionTransmit)
	saveStream(t, f, s)
	for i := range ssdomain.AutoPauseFailures - 1 {
		if disabled, err := f.Streams.RecordDeliveryFailure(ctx, f.TenantA, s.ID, f.Now.Add(time.Duration(i)*time.Second)); err != nil || disabled {
			t.Fatalf("%d 回目の RecordDeliveryFailure = (%v, %v)、閾値の前は false のはず", i+1, disabled, err)
		}
	}
	if err := f.Streams.RecordDeliverySuccess(ctx, f.TenantA, s.ID); err != nil {
		t.Fatalf("RecordDeliverySuccess: %v", err)
	}
	if got := findStream(t, f, f.TenantA, s.ID); got == nil || got.ConsecutiveFailures != 0 || got.FirstFailureAt != nil {
		t.Fatalf("成功の後のストリーム = %+v、失敗の記録は消えるはず", got)
	}
	for i := range ssdomain.AutoPauseFailures - 1 {
		if disabled, err := f.Streams.RecordDeliveryFailure(ctx, f.TenantA, s.ID, f.Now); err != nil || disabled {
			t.Fatalf("%d 回目の RecordDeliveryFailure = (%v, %v)", i+1, disabled, err)
		}
	}
	// 回数は閾値に達しても、最初の失敗から閾値の時間が経っていなければ止めない。
	if disabled, err := f.Streams.RecordDeliveryFailure(ctx, f.TenantA, s.ID, f.Now.Add(ssdomain.AutoPauseElapsed-time.Second)); err != nil || disabled {
		t.Fatalf("時間の閾値の前の RecordDeliveryFailure = (%v, %v)、false のはず", disabled, err)
	}
	if disabled, err := f.Streams.RecordDeliveryFailure(ctx, f.TenantA, s.ID, f.Now.Add(ssdomain.AutoPauseElapsed)); err != nil || !disabled {
		t.Fatalf("両方の閾値に達した RecordDeliveryFailure = (%v, %v)、true のはず", disabled, err)
	}
	if disabled, err := f.Streams.RecordDeliveryFailure(ctx, f.TenantA, s.ID, f.Now.Add(2*ssdomain.AutoPauseElapsed)); err != nil || disabled {
		t.Fatalf("停止した後の RecordDeliveryFailure = (%v, %v)、false のはず", disabled, err)
	}
	if got := findStream(t, f, f.TenantA, s.ID); got == nil || got.Status != ssdomain.SsfStreamStatusPaused ||
		got.StatusChangedBy != ssdomain.SsfStreamStatusActorSystem || got.StatusReason == "" {
		t.Fatalf("停止したストリーム = %+v", got)
	}
}

// transmitterConfig は、送信の設定のすべての項目を読み戻し、別のテナントから引けず、削除で消えることを確かめる。
//
//spec:covers REQ-SHAREDSIGNALS-006, REQ-SHAREDSIGNALS-017: 送信の設定の配送先、宛先、認可、試行の上限を読み戻し、別のテナントからは見つからず、削除で消えること。
func transmitterConfig(t *testing.T, f StreamFixture) {
	t.Helper()
	ctx := context.Background()
	s := newStream(f, f.TenantA, ssdomain.SsfStreamDirectionTransmit)
	saveStream(t, f, s)
	authorization := "Bearer token"
	config := &ssdomain.SsfTransmitterConfig{StreamID: s.ID, DeliveryEndpoint: "https://receiver.example/events", Audience: "https://receiver.example/", DeliveryAuthorization: &authorization, MaxDeliveryAttempts: 7}
	testing_roundtrip.RequireFullyPopulated(t, *config)
	if err := f.Transmitters.Create(ctx, f.TenantA, config); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := f.Transmitters.FindByStream(ctx, f.TenantA, s.ID)
	if err != nil || got == nil {
		t.Fatalf("FindByStream = (%+v, %v)", got, err)
	}
	testing_roundtrip.AssertEqual(t, *config, *got)
	if leaked, err := f.Transmitters.FindByStream(ctx, f.TenantB, s.ID); err != nil || leaked != nil {
		t.Fatalf("別のテナントの FindByStream = (%+v, %v)", leaked, err)
	}
	testing_invariants.RequireRejected(t, *config,
		func(c *ssdomain.SsfTransmitterConfig) error { return f.Transmitters.Create(ctx, f.TenantA, c) },
		func() (*ssdomain.SsfTransmitterConfig, error) {
			return f.Transmitters.FindByStream(ctx, f.TenantA, s.ID)
		})
	other := *config
	other.DeliveryEndpoint, other.DeliveryAuthorization, other.MaxDeliveryAttempts = "https://moved.example/events", nil, 3
	testing_invariants.RequireCreateKeepsExisting(t, &other,
		func(c *ssdomain.SsfTransmitterConfig) error { return f.Transmitters.Create(ctx, f.TenantA, c) },
		func() (*ssdomain.SsfTransmitterConfig, error) {
			return f.Transmitters.FindByStream(ctx, f.TenantA, s.ID)
		})
	testing_invariants.RequireUpdateLocksRow(t, func(during func()) error {
		_, err := f.Transmitters.Update(ctx, f.TenantA, s.ID, func(*ssdomain.SsfTransmitterConfig) error { during(); return nil })
		return err
	})
	if updated, err := f.Transmitters.Update(ctx, f.TenantB, s.ID, neverChange[ssdomain.SsfTransmitterConfig](t)); err != nil || updated != nil {
		t.Fatalf("別のテナントの Update = (%+v, %v)", updated, err)
	}
	update := func(next *ssdomain.SsfTransmitterConfig) error {
		_, err := f.Transmitters.Update(ctx, f.TenantA, s.ID, func(c *ssdomain.SsfTransmitterConfig) error { *c = *next; return nil })
		return err
	}
	if err := update(&other); err != nil {
		t.Fatalf("Update: %v", err)
	}
	if got, err = f.Transmitters.FindByStream(ctx, f.TenantA, s.ID); err != nil || got == nil {
		t.Fatalf("Update の後の FindByStream = (%+v, %v)", got, err)
	}
	testing_roundtrip.AssertEqual(t, other, *got)
	testing_invariants.RequireRejected(t, other, update,
		func() (*ssdomain.SsfTransmitterConfig, error) {
			return f.Transmitters.FindByStream(ctx, f.TenantA, s.ID)
		})
	if _, err := f.Streams.Delete(ctx, f.TenantA, s.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if gone, err := f.Transmitters.FindByStream(ctx, f.TenantA, s.ID); err != nil || gone != nil {
		t.Fatalf("ストリームを削除した後の設定 = (%+v, %v)", gone, err)
	}
	if updated, err := f.Transmitters.Update(ctx, f.TenantA, s.ID, neverChange[ssdomain.SsfTransmitterConfig](t)); err != nil || updated != nil {
		t.Fatalf("ない設定の Update = (%+v, %v)", updated, err)
	}
}

// receiverConfig は、受信の設定のすべての項目を読み戻し、別のテナントから引けず、削除で消えることを確かめる。受理は読み出した
// 発行者、鍵、宛先で SET を検証する。
//
//spec:covers REQ-SHAREDSIGNALS-003, REQ-SHAREDSIGNALS-005: 受信の設定の発行者、鍵の URI と鍵、受け付ける宛先を読み戻し、別のテナントからは見つからず、削除で消えること。
func receiverConfig(t *testing.T, f StreamFixture) {
	t.Helper()
	ctx := context.Background()
	s := newStream(f, f.TenantA, ssdomain.SsfStreamDirectionReceive)
	saveStream(t, f, s)
	jwksURI := "https://transmitter.example/jwks"
	config := &ssdomain.SsfReceiverConfig{
		StreamID: s.ID, TrustedIssuer: "https://transmitter.example", JWKSURI: &jwksURI,
		JWKS: map[string]any{"keys": []any{map[string]any{"kty": "EC", "kid": "k1"}}}, AcceptedAudiences: []string{"https://idmagic.example/"},
	}
	testing_roundtrip.RequireFullyPopulated(t, *config)
	if err := f.Receivers.Create(ctx, f.TenantA, config); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := f.Receivers.FindByStream(ctx, f.TenantA, s.ID)
	if err != nil || got == nil {
		t.Fatalf("FindByStream = (%+v, %v)", got, err)
	}
	testing_roundtrip.AssertEqual(t, *config, *got)
	if leaked, err := f.Receivers.FindByStream(ctx, f.TenantB, s.ID); err != nil || leaked != nil {
		t.Fatalf("別のテナントの FindByStream = (%+v, %v)", leaked, err)
	}
	testing_invariants.RequireRejected(t, *config,
		func(c *ssdomain.SsfReceiverConfig) error { return f.Receivers.Create(ctx, f.TenantA, c) },
		func() (*ssdomain.SsfReceiverConfig, error) { return f.Receivers.FindByStream(ctx, f.TenantA, s.ID) })
	other := *config
	other.TrustedIssuer = "https://other.example"
	testing_invariants.RequireCreateKeepsExisting(t, &other,
		func(c *ssdomain.SsfReceiverConfig) error { return f.Receivers.Create(ctx, f.TenantA, c) },
		func() (*ssdomain.SsfReceiverConfig, error) { return f.Receivers.FindByStream(ctx, f.TenantA, s.ID) })
	if _, err := f.Streams.Delete(ctx, f.TenantA, s.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if gone, err := f.Receivers.FindByStream(ctx, f.TenantA, s.ID); err != nil || gone != nil {
		t.Fatalf("削除した設定 = (%+v, %v)", gone, err)
	}
}

func newDelivery(f StreamFixture, s *ssdomain.SsfStream, status ssdomain.SecurityEventDeliveryStatus, createdAt time.Time) *ssdomain.SecurityEventDelivery {
	reason := ssdomain.RevocationReasonManualAdmin
	jti := f.NewID()
	return &ssdomain.SecurityEventDelivery{
		ID: f.NewID(), TenantID: s.TenantID, StreamID: s.ID, SetJTI: jti, Status: status, CreatedAt: createdAt,
		Event: &ssdomain.CaepEvent{
			EventType: ssdomain.CaepEventTypeSessionRevoked, Subject: ssdomain.SsfSubject{SubjectType: ssdomain.SsfSubjectTypeUser, TenantID: s.TenantID, PrincipalID: f.UserID},
			Reason: &reason, EventTimestamp: createdAt, InitiatingEntity: ssdomain.InitiatingEntityAdmin,
		},
	}
}

func saveDelivery(t *testing.T, f StreamFixture, d *ssdomain.SecurityEventDelivery) {
	t.Helper()
	if err := f.Deliveries.Create(context.Background(), d); err != nil {
		t.Fatalf("Save delivery: %v", err)
	}
}

func listDeliveries(t *testing.T, f StreamFixture, tenantID, streamID string) []*ssdomain.SecurityEventDelivery {
	t.Helper()
	got, err := f.Deliveries.ListByStream(context.Background(), tenantID, streamID)
	if err != nil {
		t.Fatalf("ListByStream: %v", err)
	}
	return got
}

// deliveryRoundTrip は、配送の SET、状態、試行、エラー、時刻をすべて読み戻し、別のテナントの一覧に現れないことを確かめる。
// 配送のジョブは読み出した SET を送り、試行の回数で dead_letter への遷移を決める。
//
//spec:covers REQ-SHAREDSIGNALS-006, REQ-SHAREDSIGNALS-014: 配送の SET の内容、状態、試行の回数、次の試行、最後のエラー、配送の時刻をすべて読み戻し、別のテナントの一覧に現れないこと。
func deliveryRoundTrip(t *testing.T, f StreamFixture) {
	t.Helper()
	s := newStream(f, f.TenantA, ssdomain.SsfStreamDirectionTransmit)
	saveStream(t, f, s)
	next, lastError, delivered := f.Now.Add(time.Minute), "timeout", f.Now.Add(2*time.Minute)
	full := newDelivery(f, s, ssdomain.SecurityEventDeliveryStatusDelivered, f.Now)
	full.AttemptCount, full.NextAttemptAt, full.LastError, full.DeliveredAt = 2, &next, &lastError, &delivered
	exclusive := []testing_roundtrip.Exempt{
		testing_roundtrip.Except("AuditEvent", "配送の内容は一つだけで、監査の配送は監査の記録と同じ確定で作る"),
		testing_roundtrip.Except("Verification", "配送の内容は一つだけである"),
		testing_roundtrip.Except("StreamUpdate", "配送の内容は一つだけである"),
	}
	testing_roundtrip.RequireFullyPopulated(t, *full, exclusive...)
	saveDelivery(t, f, full)
	listed := listDeliveries(t, f, f.TenantA, s.ID)
	if len(listed) != 1 {
		t.Fatalf("ListByStream = %+v、1 件のはず", listed)
	}
	testing_roundtrip.AssertEqual(t, *full, *listed[0])
	testing_invariants.RequireRejected(t, *full,
		func(d *ssdomain.SecurityEventDelivery) error { return f.Deliveries.Create(context.Background(), d) },
		func() (*ssdomain.SecurityEventDelivery, error) { return listDeliveries(t, f, f.TenantA, s.ID)[0], nil })
	recreated := *full
	recreated.Status, recreated.AttemptCount, recreated.DeliveredAt = ssdomain.SecurityEventDeliveryStatusPending, 0, nil
	testing_invariants.RequireCreateKeepsExisting(t, &recreated,
		func(d *ssdomain.SecurityEventDelivery) error { return f.Deliveries.Create(context.Background(), d) },
		func() (*ssdomain.SecurityEventDelivery, error) { return listDeliveries(t, f, f.TenantA, s.ID)[0], nil })
	if leaked := listDeliveries(t, f, f.TenantB, s.ID); len(leaked) != 0 {
		t.Fatalf("別のテナントの ListByStream = %+v", leaked)
	}

	state := "state"
	verification, noState, update := controlDelivery(f, s, f.Now.Add(time.Second)), controlDelivery(f, s, f.Now.Add(2*time.Second)), controlDelivery(f, s, f.Now.Add(3*time.Second))
	verification.Verification = &ssdomain.VerificationEvent{State: &state}
	noState.Verification = &ssdomain.VerificationEvent{}
	update.StreamUpdate = &ssdomain.StreamUpdatedEvent{Status: ssdomain.SsfStreamStatusPaused, Reason: "why"}
	want := []*ssdomain.SecurityEventDelivery{verification, noState, update}
	for _, d := range want {
		saveDelivery(t, f, d)
	}
	listed = listDeliveries(t, f, f.TenantA, s.ID)
	if len(listed) != 4 {
		t.Fatalf("ListByStream = %+v、4 件のはず", listed)
	}
	for i, d := range want {
		testing_roundtrip.AssertEqual(t, *d, *listed[i+1])
	}
}

// controlDelivery は、内容を持たない pending の配送を返す。
func controlDelivery(f StreamFixture, s *ssdomain.SsfStream, createdAt time.Time) *ssdomain.SecurityEventDelivery {
	return &ssdomain.SecurityEventDelivery{
		ID: f.NewID(), TenantID: s.TenantID, StreamID: s.ID, SetJTI: f.NewID(),
		Status: ssdomain.SecurityEventDeliveryStatusPending, CreatedAt: createdAt,
	}
}

// deliveryClaim は、期限の来た未完了の配送だけを、ストリームごとの上限まで取り出して次の試行を貸し出しの終わりへ進め、
// 二度目の取り出しが同じ配送を返さないことを確かめる。
//
//spec:covers REQ-SHAREDSIGNALS-006: 配送の取り出しは期限の来た pending と failed だけをストリームごとの上限まで返して次の試行を貸し出しの終わりへ進め、貸し出し中の配送を二度返さないこと。
func deliveryClaim(t *testing.T, f StreamFixture) {
	t.Helper()
	ctx := context.Background()
	s := newStream(f, f.TenantA, ssdomain.SsfStreamDirectionTransmit)
	saveStream(t, f, s)
	// 取り出しはテナントをまたぐので、ほかの検査の配送より前の時刻に置く。
	base := f.Now.Add(-24 * time.Hour)
	future := f.Now.Add(time.Hour)
	first, second, third := newDelivery(f, s, ssdomain.SecurityEventDeliveryStatusPending, base), newDelivery(f, s, ssdomain.SecurityEventDeliveryStatusFailed, base.Add(time.Second)), newDelivery(f, s, ssdomain.SecurityEventDeliveryStatusPending, base.Add(2*time.Second))
	settled, notDue := newDelivery(f, s, ssdomain.SecurityEventDeliveryStatusDelivered, base), newDelivery(f, s, ssdomain.SecurityEventDeliveryStatusPending, base)
	second.NextAttemptAt, notDue.NextAttemptAt = &base, &future
	for _, d := range []*ssdomain.SecurityEventDelivery{first, second, third, settled, notDue} {
		saveDelivery(t, f, d)
	}
	lease := f.Now.Add(5 * time.Minute)
	claimed, err := f.Deliveries.ClaimDue(ctx, f.Now, lease, 2, 1000)
	if err != nil {
		t.Fatalf("ClaimDue: %v", err)
	}
	mine := map[string]bool{}
	for _, d := range claimed {
		if d.StreamID != s.ID {
			continue
		}
		mine[d.ID] = true
		if d.NextAttemptAt == nil || !d.NextAttemptAt.Equal(lease) {
			t.Fatalf("取り出した配送の次の試行 = %v、%v のはず", d.NextAttemptAt, lease)
		}
	}
	if len(mine) != 2 || !mine[first.ID] || !mine[second.ID] {
		t.Fatalf("取り出した配送 = %v、古い順の 2 件 (%s, %s) のはず", mine, first.ID, second.ID)
	}
	again, err := f.Deliveries.ClaimDue(ctx, f.Now, lease, 2, 1000)
	if err != nil {
		t.Fatalf("ClaimDue again: %v", err)
	}
	for _, d := range again {
		if d.StreamID == s.ID && d.ID != third.ID {
			t.Fatalf("貸し出し中または対象外の配送 %s を二度目に取り出した", d.ID)
		}
	}
}

// deliveryRedeliverAndPurge は、配信不能の配送のやり直しが指定したストリームの dead_letter だけを一度だけ戻し、掃除が
// 状態を問わず期限より前の配送だけを消すことを確かめる。
//
//spec:covers REQ-SHAREDSIGNALS-013, REQ-SHAREDSIGNALS-018: 配信不能の配送のやり直しは指定したテナントとストリームの dead_letter だけを pending に一度だけ戻し、掃除は状態を問わず期限より前の配送だけを消すこと。
func deliveryRedeliverAndPurge(t *testing.T, f StreamFixture) {
	t.Helper()
	ctx := context.Background()
	s, other := newStream(f, f.TenantA, ssdomain.SsfStreamDirectionTransmit), newStream(f, f.TenantA, ssdomain.SsfStreamDirectionTransmit)
	saveStream(t, f, s)
	saveStream(t, f, other)
	dead, otherDead, pending := newDelivery(f, s, ssdomain.SecurityEventDeliveryStatusDeadLetter, f.Now), newDelivery(f, other, ssdomain.SecurityEventDeliveryStatusDeadLetter, f.Now), newDelivery(f, s, ssdomain.SecurityEventDeliveryStatusPending, f.Now)
	for _, d := range []*ssdomain.SecurityEventDelivery{dead, otherDead, pending} {
		saveDelivery(t, f, d)
	}
	if moved, err := f.Deliveries.RedeliverDeadLettered(ctx, f.TenantB, s.ID); err != nil || len(moved) != 0 {
		t.Fatalf("別のテナントの RedeliverDeadLettered = (%+v, %v)", moved, err)
	}
	moved, err := f.Deliveries.RedeliverDeadLettered(ctx, f.TenantA, s.ID)
	if err != nil || len(moved) != 1 || moved[0].ID != dead.ID || moved[0].Status != ssdomain.SecurityEventDeliveryStatusPending {
		t.Fatalf("RedeliverDeadLettered = (%+v, %v)", moved, err)
	}
	if again, err := f.Deliveries.RedeliverDeadLettered(ctx, f.TenantA, s.ID); err != nil || len(again) != 0 {
		t.Fatalf("二度目の RedeliverDeadLettered = (%+v, %v)", again, err)
	}
	if listed := listDeliveries(t, f, f.TenantA, other.ID); len(listed) != 1 || listed[0].Status != ssdomain.SecurityEventDeliveryStatusDeadLetter {
		t.Fatalf("ほかのストリームの配送 = %+v、dead_letter のままのはず", listed)
	}
	old, oldPending := newDelivery(f, s, ssdomain.SecurityEventDeliveryStatusDelivered, f.Now.Add(-48*time.Hour)), newDelivery(f, s, ssdomain.SecurityEventDeliveryStatusPending, f.Now.Add(-48*time.Hour))
	saveDelivery(t, f, old)
	saveDelivery(t, f, oldPending)
	if _, err := f.Deliveries.PurgeCreatedBefore(ctx, f.Now.Add(-time.Hour)); err != nil {
		t.Fatalf("PurgeCreatedBefore: %v", err)
	}
	listed := listDeliveries(t, f, f.TenantA, s.ID)
	if slices.ContainsFunc(listed, func(d *ssdomain.SecurityEventDelivery) bool { return d.ID == old.ID || d.ID == oldPending.ID }) {
		t.Fatal("期限より前の配送が残る")
	}
	if len(listed) != 2 {
		t.Fatalf("掃除の後の配送 = %+v、未完了の 2 件が残るはず", listed)
	}
	if listed := listDeliveries(t, f, f.TenantA, other.ID); len(listed) != 1 {
		t.Fatalf("期限の後の dead_letter = %+v、残るはず", listed)
	}
}

// deliveryAttempt は、試行の結果が既存の配送にだけ書かれることを確かめる。
//
//spec:covers REQ-SHAREDSIGNALS-006, REQ-SHAREDSIGNALS-018: 試行の結果の保存は状態、回数、次の試行、エラー、配送の時刻だけを変え、送信の間に捨てた配送と別のテナントの配送を作りも変えもしないこと。
func deliveryAttempt(t *testing.T, f StreamFixture) {
	t.Helper()
	ctx := context.Background()
	s := newStream(f, f.TenantA, ssdomain.SsfStreamDirectionTransmit)
	saveStream(t, f, s)
	saved := newDelivery(f, s, ssdomain.SecurityEventDeliveryStatusPending, f.Now)
	saveDelivery(t, f, saved)
	next, lastError, delivered := f.Now.Add(time.Minute), "timeout", f.Now.Add(2*time.Minute)
	attempted := *saved
	attempted.Status, attempted.AttemptCount, attempted.NextAttemptAt, attempted.LastError, attempted.DeliveredAt = ssdomain.SecurityEventDeliveryStatusFailed, 1, &next, &lastError, &delivered
	elsewhere := attempted
	elsewhere.TenantID = f.TenantB
	if saved, err := f.Deliveries.SaveAttempt(ctx, &elsewhere); err != nil || saved {
		t.Fatalf("別のテナントの SaveAttempt: %v", err)
	}
	testing_roundtrip.AssertEqual(t, *saved, *listDeliveries(t, f, f.TenantA, s.ID)[0])
	if saved, err := f.Deliveries.SaveAttempt(ctx, &attempted); err != nil || !saved {
		t.Fatalf("SaveAttempt: %v", err)
	}
	testing_roundtrip.AssertEqual(t, attempted, *listDeliveries(t, f, f.TenantA, s.ID)[0])
	testing_invariants.RequireRejected(t, attempted,
		func(d *ssdomain.SecurityEventDelivery) error { _, err := f.Deliveries.SaveAttempt(ctx, d); return err },
		func() (*ssdomain.SecurityEventDelivery, error) { return listDeliveries(t, f, f.TenantA, s.ID)[0], nil })
	if err := f.Deliveries.DiscardUndelivered(ctx, f.TenantA, s.ID); err != nil {
		t.Fatalf("DiscardUndelivered: %v", err)
	}
	if saved, err := f.Deliveries.SaveAttempt(ctx, &attempted); err != nil || saved {
		t.Fatalf("捨てた配送の SaveAttempt: %v", err)
	}
	if got := listDeliveries(t, f, f.TenantA, s.ID); len(got) != 0 {
		t.Fatalf("捨てた配送が戻った: %+v", got)
	}
	for _, status := range []ssdomain.SecurityEventDeliveryStatus{ssdomain.SecurityEventDeliveryStatusDelivered, ssdomain.SecurityEventDeliveryStatusDeadLetter} {
		finished := newDelivery(f, s, status, f.Now)
		saveDelivery(t, f, finished)
		late := *finished
		late.Status, late.AttemptCount, late.NextAttemptAt = ssdomain.SecurityEventDeliveryStatusFailed, 1, &next
		if saved, err := f.Deliveries.SaveAttempt(ctx, &late); err != nil || saved {
			t.Fatalf("%s の配送の SaveAttempt = (%v, %v)、書かないはず", status, saved, err)
		}
		for _, d := range listDeliveries(t, f, f.TenantA, s.ID) {
			if d.ID == finished.ID && d.Status != status {
				t.Fatalf("%s の配送が %s に変わった", status, d.Status)
			}
		}
	}
}

// receivedEvents は、同じストリームの同じ jti を重複として検知し、ほかのストリームとテナントでは検知しないことを確かめる。
//
//spec:covers REQ-SHAREDSIGNALS-004, REQ-SHAREDSIGNALS-005: 受理した SET の jti は同じストリームでだけ重複として検知し、ほかのストリームと別のテナントでは検知しないこと。
func receivedEvents(t *testing.T, f StreamFixture) {
	t.Helper()
	ctx := context.Background()
	s, other := newStream(f, f.TenantA, ssdomain.SsfStreamDirectionReceive), newStream(f, f.TenantA, ssdomain.SsfStreamDirectionReceive)
	saveStream(t, f, s)
	saveStream(t, f, other)
	jti := f.NewID()
	if exists, err := f.Received.ExistsByJTI(ctx, f.TenantA, s.ID, jti); err != nil || exists {
		t.Fatalf("受理の前の ExistsByJTI = (%v, %v)", exists, err)
	}
	reflected := f.Now.Add(time.Second)
	event := ssdomain.ReceivedSecurityEvent{
		ID: f.NewID(), TenantID: f.TenantA, StreamID: s.ID, SetJTI: jti, EventType: ssdomain.CaepEventTypeSessionRevoked,
		Subject: ssdomain.SsfSubject{SubjectType: ssdomain.SsfSubjectTypeUser, TenantID: f.TenantA, PrincipalID: f.UserID}, VerificationResult: ssdomain.SecurityEventVerificationAccepted,
		ReceivedAt: f.Now, ReflectedAt: &reflected,
	}
	if recorded, err := f.Received.Record(ctx, &event); err != nil || !recorded {
		t.Fatalf("Record = (%v, %v)、書いたはず", recorded, err)
	}
	again := event
	again.ID = f.NewID()
	if recorded, err := f.Received.Record(ctx, &again); err != nil || recorded {
		t.Fatalf("同じ jti の Record = (%v, %v)、書かないはず", recorded, err)
	}
	// 受信の記録を読み戻す操作はないので、保存を拒否することだけを確かめる。
	testing_invariants.RequireRejected(t, event,
		func(e *ssdomain.ReceivedSecurityEvent) error { _, err := f.Received.Record(ctx, e); return err },
		func() (*ssdomain.ReceivedSecurityEvent, error) { return &event, nil })
	if exists, err := f.Received.ExistsByJTI(ctx, f.TenantA, s.ID, jti); err != nil || !exists {
		t.Fatalf("受理した jti の ExistsByJTI = (%v, %v)、true のはず", exists, err)
	}
	if exists, err := f.Received.ExistsByJTI(ctx, f.TenantA, other.ID, jti); err != nil || exists {
		t.Fatalf("ほかのストリームの ExistsByJTI = (%v, %v)、false のはず", exists, err)
	}
	if exists, err := f.Received.ExistsByJTI(ctx, f.TenantB, s.ID, jti); err != nil || exists {
		t.Fatalf("別のテナントの ExistsByJTI = (%v, %v)、false のはず", exists, err)
	}
}

// userEpochs は、利用者の失効の時刻が単調に進み、別のテナントから引けないことを確かめる。イントロスペクションは
// 読み出した時刻より前に発行したトークンを無効と判定する。
//
//spec:covers REQ-SHAREDSIGNALS-012: 利用者の失効の時刻と理由と元のイベントを読み戻し、後の時刻へだけ進み、別のテナントからは見つからないこと。
func userEpochs(t *testing.T, f StreamFixture) {
	t.Helper()
	ctx := context.Background()
	if got, err := f.UserEpochs.FindByUser(ctx, f.TenantA, f.UserID); err != nil || got != nil {
		t.Fatalf("失効の前の FindByUser = (%+v, %v)", got, err)
	}
	source := f.NewID()
	first := ssdomain.UserRevocationEpoch{UserID: f.UserID, TenantID: f.TenantA, Epoch: f.Now, Reason: ssdomain.RevocationReasonUserDisabled, AdvancedAt: f.Now.Add(time.Second), SourceEventID: &source}
	testing_roundtrip.RequireFullyPopulated(t, first)
	if err := f.UserEpochs.Advance(ctx, first); err != nil {
		t.Fatalf("Advance: %v", err)
	}
	got, err := f.UserEpochs.FindByUser(ctx, f.TenantA, f.UserID)
	if err != nil || got == nil {
		t.Fatalf("FindByUser = (%+v, %v)", got, err)
	}
	testing_roundtrip.AssertEqual(t, first, *got)
	testing_invariants.RequireRejected(t, first,
		func(e *ssdomain.UserRevocationEpoch) error { return f.UserEpochs.Advance(ctx, *e) },
		func() (*ssdomain.UserRevocationEpoch, error) {
			return f.UserEpochs.FindByUser(ctx, f.TenantA, f.UserID)
		})
	stale := first
	stale.Epoch, stale.Reason = f.Now, ssdomain.RevocationReasonPasswordChanged
	if err := f.UserEpochs.Advance(ctx, stale); !errors.Is(err, ssdomain.ErrEpochNotAdvancing) {
		t.Fatalf("進まない Advance = %v、ErrEpochNotAdvancing のはず", err)
	}
	later := first
	later.Epoch, later.Reason = f.Now.Add(time.Minute), ssdomain.RevocationReasonPasswordChanged
	if err := f.UserEpochs.Advance(ctx, later); err != nil {
		t.Fatalf("後の Advance: %v", err)
	}
	if got, err := f.UserEpochs.FindByUser(ctx, f.TenantA, f.UserID); err != nil || got == nil || !got.Epoch.Equal(later.Epoch) || got.Reason != later.Reason {
		t.Fatalf("進めた失効 = (%+v, %v)", got, err)
	}
	if leaked, err := f.UserEpochs.FindByUser(ctx, f.TenantB, f.UserID); err != nil || leaked != nil {
		t.Fatalf("別のテナントの FindByUser = (%+v, %v)", leaked, err)
	}
}
