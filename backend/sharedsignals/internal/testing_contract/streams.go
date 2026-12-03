package testing_contract

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/ambi/idmagic/backend/shared/testing_roundtrip"
	ssdomain "github.com/ambi/idmagic/backend/sharedsignals/domain"
	ssports "github.com/ambi/idmagic/backend/sharedsignals/ports"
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
		{"連続失敗による無効化", streamAutoDisable},
		{"送信の設定", transmitterConfig},
		{"受信の設定", receiverConfig},
		{"配送の往復", deliveryRoundTrip},
		{"配送の取り出し", deliveryClaim},
		{"配送のやり直しと掃除", deliveryRedeliverAndPurge},
		{"受理の記録", receivedEvents},
		{"利用者の失効", userEpochs},
	} {
		t.Run(p.name, func(t *testing.T) { p.check(t, newFixture(t)) })
	}
}

// failureOwned は連続の失敗の記録を往復から外す。記録は RecordDeliveryFailure と RecordDeliverySuccess だけが更新する。
var failureOwned = []testing_roundtrip.Exempt{
	testing_roundtrip.Except("ConsecutiveFailures", "配送の結果だけが更新する"),
	testing_roundtrip.Except("FirstFailureAt", "配送の結果だけが更新する"),
}

func newStream(f StreamFixture, tenantID string, direction ssdomain.SsfStreamDirection) *ssdomain.SsfStream {
	return &ssdomain.SsfStream{
		ID: f.NewID(), TenantID: tenantID, Direction: direction, EventTypes: []ssdomain.CaepEventType{ssdomain.CaepEventTypeSessionRevoked},
		Status: ssdomain.SsfStreamStatusEnabled, CreatedAt: f.Now,
	}
}

func saveStream(t *testing.T, f StreamFixture, s *ssdomain.SsfStream) {
	t.Helper()
	if err := f.Streams.Save(context.Background(), s); err != nil {
		t.Fatalf("Save stream: %v", err)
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
	testing_roundtrip.RequireFullyPopulated(t, *full, failureOwned...)
	saveStream(t, f, full)
	got := findStream(t, f, f.TenantA, full.ID)
	if got == nil {
		t.Fatal("保存したストリームを読めない")
	}
	testing_roundtrip.AssertEqual(t, *full, *got, failureOwned...)
	// 連続の失敗の記録は配送の結果だけが更新する。保存は記録を書かず、既存の記録を消さない。
	if got.ConsecutiveFailures != 0 || got.FirstFailureAt != nil {
		t.Fatalf("新しいストリームの失敗の記録 = (%d, %v)、記録なしのはず", got.ConsecutiveFailures, got.FirstFailureAt)
	}
	if _, err := f.Streams.RecordDeliveryFailure(ctx, f.TenantA, full.ID, firstFailure); err != nil {
		t.Fatalf("RecordDeliveryFailure: %v", err)
	}
	forged := *full
	forged.ConsecutiveFailures, forged.FirstFailureAt = 0, nil
	saveStream(t, f, &forged)
	got = findStream(t, f, f.TenantA, full.ID)
	if got == nil || got.ConsecutiveFailures != 1 || got.FirstFailureAt == nil || !got.FirstFailureAt.Equal(firstFailure) {
		t.Fatalf("再保存の後の失敗の記録 = %+v、(1, %v) のままのはず", got, firstFailure)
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
	if err := f.Streams.Delete(ctx, f.TenantA, full.ID); err != nil {
		t.Fatalf("Delete: %v", err)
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
	if err := f.Streams.Delete(ctx, f.TenantB, s.ID); err != nil {
		t.Fatalf("別のテナントの Delete: %v", err)
	}
	if got := findStream(t, f, f.TenantA, s.ID); got == nil || got.ConsecutiveFailures != 0 {
		t.Fatalf("別のテナントの操作の後のストリーム = %+v、変わらないはず", got)
	}
}

// streamAutoDisable は、連続の失敗が回数と経過時間の両方の閾値に達したときだけストリームを無効にし、成功が記録を
// 消すことを確かめる。配送のジョブは true を受け取ったときだけ無効化を通知する。
//
//spec:covers REQ-SHAREDSIGNALS-018: 連続の失敗が回数と経過時間の閾値に達したときに一度だけ有効なストリームを無効にして true を返し、成功は失敗の記録を消すこと。
func streamAutoDisable(t *testing.T, f StreamFixture) {
	t.Helper()
	ctx := context.Background()
	s := newStream(f, f.TenantA, ssdomain.SsfStreamDirectionTransmit)
	saveStream(t, f, s)
	for i := range ssdomain.AutoDisableFailures - 1 {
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
	for i := range ssdomain.AutoDisableFailures - 1 {
		if disabled, err := f.Streams.RecordDeliveryFailure(ctx, f.TenantA, s.ID, f.Now); err != nil || disabled {
			t.Fatalf("%d 回目の RecordDeliveryFailure = (%v, %v)", i+1, disabled, err)
		}
	}
	// 回数は閾値に達しても、最初の失敗から閾値の時間が経っていなければ無効にしない。
	if disabled, err := f.Streams.RecordDeliveryFailure(ctx, f.TenantA, s.ID, f.Now.Add(ssdomain.AutoDisableElapsed-time.Second)); err != nil || disabled {
		t.Fatalf("時間の閾値の前の RecordDeliveryFailure = (%v, %v)、false のはず", disabled, err)
	}
	if disabled, err := f.Streams.RecordDeliveryFailure(ctx, f.TenantA, s.ID, f.Now.Add(ssdomain.AutoDisableElapsed)); err != nil || !disabled {
		t.Fatalf("両方の閾値に達した RecordDeliveryFailure = (%v, %v)、true のはず", disabled, err)
	}
	if disabled, err := f.Streams.RecordDeliveryFailure(ctx, f.TenantA, s.ID, f.Now.Add(2*ssdomain.AutoDisableElapsed)); err != nil || disabled {
		t.Fatalf("無効にした後の RecordDeliveryFailure = (%v, %v)、false のはず", disabled, err)
	}
	if got := findStream(t, f, f.TenantA, s.ID); got == nil || got.Status != ssdomain.SsfStreamStatusDisabled {
		t.Fatalf("無効にしたストリーム = %+v", got)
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
	if err := f.Transmitters.Save(ctx, f.TenantA, config); err != nil {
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
	if err := f.Transmitters.Delete(ctx, f.TenantB, s.ID); err != nil {
		t.Fatalf("別のテナントの Delete: %v", err)
	}
	if kept, err := f.Transmitters.FindByStream(ctx, f.TenantA, s.ID); err != nil || kept == nil {
		t.Fatalf("別のテナントの Delete の後の設定 = (%+v, %v)", kept, err)
	}
	if err := f.Transmitters.Delete(ctx, f.TenantA, s.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if gone, err := f.Transmitters.FindByStream(ctx, f.TenantA, s.ID); err != nil || gone != nil {
		t.Fatalf("削除した設定 = (%+v, %v)", gone, err)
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
	if err := f.Receivers.Save(ctx, f.TenantA, config); err != nil {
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
	if err := f.Receivers.Delete(ctx, f.TenantA, s.ID); err != nil {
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
		Set: ssdomain.SecurityEventToken{
			JTI: jti, Issuer: "https://idmagic.example/", Audience: "https://receiver.example/", IssuedAt: createdAt, Compact: "header.payload.signature",
			Event: ssdomain.CaepEvent{
				EventType: ssdomain.CaepEventTypeSessionRevoked, Subject: ssdomain.SsfSubject{SubjectType: ssdomain.SsfSubjectTypeUser, TenantID: s.TenantID, PrincipalID: f.UserID},
				Reason: &reason, EventTimestamp: createdAt, InitiatingEntity: ssdomain.InitiatingEntityAdmin,
			},
		},
	}
}

func saveDelivery(t *testing.T, f StreamFixture, d *ssdomain.SecurityEventDelivery) {
	t.Helper()
	if err := f.Deliveries.Save(context.Background(), d); err != nil {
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
	audit := testing_roundtrip.Except("AuditEvent", "配送は CAEP の SET か監査の記録のどちらか一方を運び、監査の配送は監査の記録と同じ確定で作る")
	testing_roundtrip.RequireFullyPopulated(t, *full, audit)
	saveDelivery(t, f, full)
	listed := listDeliveries(t, f, f.TenantA, s.ID)
	if len(listed) != 1 {
		t.Fatalf("ListByStream = %+v、1 件のはず", listed)
	}
	testing_roundtrip.AssertEqual(t, *full, *listed[0], audit)
	if leaked := listDeliveries(t, f, f.TenantB, s.ID); len(leaked) != 0 {
		t.Fatalf("別のテナントの ListByStream = %+v", leaked)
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
// 期限より前の終端の配送だけを消すことを確かめる。
//
//spec:covers REQ-SHAREDSIGNALS-013: 配信不能の配送のやり直しは指定したテナントとストリームの dead_letter だけを pending に一度だけ戻し、掃除は期限より前の終端の配送だけを消すこと。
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
	old := newDelivery(f, s, ssdomain.SecurityEventDeliveryStatusDelivered, f.Now.Add(-48*time.Hour))
	saveDelivery(t, f, old)
	if _, err := f.Deliveries.PurgeSettled(ctx, f.Now.Add(-time.Hour)); err != nil {
		t.Fatalf("PurgeSettled: %v", err)
	}
	listed := listDeliveries(t, f, f.TenantA, s.ID)
	if slices.ContainsFunc(listed, func(d *ssdomain.SecurityEventDelivery) bool { return d.ID == old.ID }) {
		t.Fatal("期限より前の配送済みの配送が残る")
	}
	if len(listed) != 2 {
		t.Fatalf("掃除の後の配送 = %+v、未完了の 2 件が残るはず", listed)
	}
	if listed := listDeliveries(t, f, f.TenantA, other.ID); len(listed) != 1 {
		t.Fatalf("期限の後の dead_letter = %+v、残るはず", listed)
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
	if err := f.Received.Save(ctx, &ssdomain.ReceivedSecurityEvent{
		ID: f.NewID(), TenantID: f.TenantA, StreamID: s.ID, SetJTI: jti, EventType: ssdomain.CaepEventTypeSessionRevoked,
		Subject: ssdomain.SsfSubject{SubjectType: ssdomain.SsfSubjectTypeUser, TenantID: f.TenantA, PrincipalID: f.UserID}, VerificationResult: ssdomain.SecurityEventVerificationAccepted,
		ReceivedAt: f.Now, ReflectedAt: &reflected,
	}); err != nil {
		t.Fatalf("Save: %v", err)
	}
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
