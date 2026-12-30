package testing_contract

import (
	"context"
	"sync"
	"testing"
	"time"

	approvaldomain "github.com/ambi/idmagic/idmagic/oauth2/internal/approval/domain"
	approvalports "github.com/ambi/idmagic/idmagic/oauth2/internal/approval/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/shared/testing_invariants"
	"github.com/ambi/idmagic/idmagic/shared/testing_roundtrip"
)

// ApprovalFixture は承認ストアと、その外部キーを満たす利用者とクライアントである。Context は保存先のテナントを持ち、
// Other は別のテナントの文脈である。NewID は UUID を返す。
type ApprovalFixture struct {
	Store     approvalports.ApprovalRequestStore
	Context   context.Context
	Other     context.Context
	UserID    string
	OtherUser string
	ClientID  string
	NewID     func() string
}

// RunApprovalRequests は、承認ストアがバックチャネル認可と承認の画面に示す約束を検査する。
func RunApprovalRequests(t *testing.T, newFixture func(*testing.T) ApprovalFixture) {
	t.Helper()
	for _, p := range []struct {
		name  string
		check func(*testing.T, ApprovalFixture)
	}{
		{"往復", approvalRoundTrip},
		{"テナントの分離", approvalTenant},
		{"ポーリングの記録", approvalRecordPoll},
		{"本人の判断", approvalDecide},
		{"期限切れ", approvalExpire},
		{"一度だけの消費", approvalConsumeOnce},
		{"保留の一覧", approvalListPending},
		{"利用者の削除", approvalDeleteForSub},
	} {
		t.Run(p.name, func(t *testing.T) { p.check(t, newFixture(t)) })
	}
}

func contractNow() time.Time { return time.Now().UTC().Truncate(time.Microsecond) }

func newApproval(f ApprovalFixture, userID string, now time.Time) *approvaldomain.ApprovalRequest {
	id := f.NewID()
	return &approvaldomain.ApprovalRequest{
		ID: id, ClientID: f.ClientID, UserID: userID, Scopes: []string{"openid"}, State: spec.ApprovalPending,
		AuthReqIDHash: approvaldomain.HashAuthReqID(id), IntervalSeconds: 5, RequestedAt: now, ExpiresAt: now.Add(time.Minute),
	}
}

func saveApproval(t *testing.T, f ApprovalFixture, rec *approvaldomain.ApprovalRequest) {
	t.Helper()
	if err := f.Store.Create(f.Context, rec); err != nil {
		t.Fatalf("Save: %v", err)
	}
}

func findApproval(t *testing.T, f ApprovalFixture, id string) *approvaldomain.ApprovalRequest {
	t.Helper()
	got, err := f.Store.FindByID(f.Context, id)
	if err != nil {
		t.Fatalf("FindByID: %v", err)
	}
	return got
}

// approvalRoundTrip は、ID と auth_req_id のどちらで引いても保存したすべての項目を読み戻すことを確かめる。承認の画面は
// 読み出した要求のクライアント、Agent、スコープ、認可詳細、バインディングメッセージ、ツールを利用者へ示し、
// トークンの発行と評価は状態、時刻、使用権で判定する。auth_req_id を持つ要求とリソースサーバーが起票した要求は
// 項目が両立しないので、経路ごとに確かめる。
//
//spec:covers REQ-OAUTH2-041, REQ-OAUTH2-093: 承認リクエストが利用者へ示す項目と、発行と評価の判定に使う項目を、ID と auth_req_id のどちらから引いてもすべて読み戻すこと。
func approvalRoundTrip(t *testing.T, f ApprovalFixture) {
	t.Helper()
	now := contractNow()
	agent, message, server, digest := f.NewID(), "Pay 100 JPY", "mcp-contract", "digest-contract"
	const byContext = "保存は文脈のテナントを記録するので、入力の値を使わない"
	polled, decided, consumed := now.Add(time.Second), now.Add(2*time.Second), now.Add(3*time.Second)
	full := newApproval(f, f.UserID, now)
	full.ToolName, full.AgentID, full.BindingMessage = "transfer", &agent, &message
	full.AuthorizationDetails = []spec.AuthorizationDetail{{
		Type: "payment_initiation", Locations: []string{"https://rs.example.test"}, Actions: []string{"initiate"},
		Datatypes: []string{"account"}, Identifier: "payment-1", Privileges: []string{"admin"}, Fields: map[string]any{"currency": "JPY"},
	}}
	full.State, full.Initiator = spec.ApprovalConsumed, approvaldomain.InitiatedByClientBackchannel
	full.LastPolledAt, full.DecidedAt, full.ConsumedAt = &polled, &decided, &consumed
	full.Use = &approvaldomain.ApprovalUse{KeyHash: "key-contract", ClaimedAt: consumed}
	started := *full
	started.ID, started.Initiator, started.ResourceServerID, started.OperationDigest = f.NewID(), approvaldomain.InitiatedByResourceServer, &server, &digest
	started.AuthReqIDHash, started.IntervalSeconds = "", 0
	const byBackchannel, byServer = "リソースサーバーの起票だけが持つ", "auth_req_id で待つ要求だけが持つ"
	testing_roundtrip.RequireFullyPopulated(t, *full, testing_roundtrip.Except("TenantID", byContext),
		testing_roundtrip.Except("ResourceServerID", byBackchannel), testing_roundtrip.Except("OperationDigest", byBackchannel))
	testing_roundtrip.RequireFullyPopulated(t, started, testing_roundtrip.Except("TenantID", byContext),
		testing_roundtrip.Except("AuthReqIDHash", byServer), testing_roundtrip.Except("IntervalSeconds", byServer))
	saveApproval(t, f, &started)
	if got := findApproval(t, f, started.ID); got == nil {
		t.Fatal("リソースサーバーが起票した要求を ID で読めない")
	} else {
		started.TenantID = got.TenantID
		testing_roundtrip.AssertEqual(t, started, *got)
	}
	saveApproval(t, f, full)
	got := findApproval(t, f, full.ID)
	if got == nil {
		t.Fatal("保存した要求を ID で読めない")
	}
	full.TenantID = got.TenantID
	testing_roundtrip.AssertEqual(t, *full, *got)
	got, err := f.Store.FindByAuthReqIDHash(f.Context, full.AuthReqIDHash)
	if err != nil || got == nil {
		t.Fatalf("FindByAuthReqIDHash = (%+v, %v)", got, err)
	}
	testing_roundtrip.AssertEqual(t, *full, *got)
	for _, valid := range []approvaldomain.ApprovalRequest{*full, started} {
		testing_invariants.RequireRejected(t, valid, func(rec *approvaldomain.ApprovalRequest) error { return f.Store.Create(f.Context, rec) }, func() (*approvaldomain.ApprovalRequest, error) { return findApproval(t, f, valid.ID), nil })
		recreated := valid
		recreated.ExpiresAt = recreated.ExpiresAt.Add(time.Minute)
		testing_invariants.RequireCreateKeepsExisting(t, &recreated, func(rec *approvaldomain.ApprovalRequest) error { return f.Store.Create(f.Context, rec) }, func() (*approvaldomain.ApprovalRequest, error) { return findApproval(t, f, valid.ID), nil })
	}
}

// approvalTenant は、別のテナントの文脈から要求を引けず、変えられないことを確かめる。承認ストアは文脈のテナントで絞り、
// ユースケースは読み出した要求のテナントを照合しない。
//
//spec:covers REQ-OAUTH2-043: 別のテナントの文脈からは承認リクエストを引けず、ポーリング、判断、消費、期限切れのどれも成立しないこと。
func approvalTenant(t *testing.T, f ApprovalFixture) {
	t.Helper()
	now := contractNow()
	rec := newApproval(f, f.UserID, now)
	saveApproval(t, f, rec)
	if got, err := f.Store.FindByID(f.Other, rec.ID); err != nil || got != nil {
		t.Fatalf("別のテナントの FindByID = (%+v, %v)", got, err)
	}
	if got, err := f.Store.FindByAuthReqIDHash(f.Other, rec.AuthReqIDHash); err != nil || got != nil {
		t.Fatalf("別のテナントの FindByAuthReqIDHash = (%+v, %v)", got, err)
	}
	if got, _, err := f.Store.RecordPoll(f.Other, rec.AuthReqIDHash, now); err != nil || got != nil {
		t.Fatalf("別のテナントの RecordPoll = (%+v, %v)", got, err)
	}
	if got, err := f.Store.Decide(f.Other, rec.ID, f.UserID, spec.ApprovalEventApprove, now); err != nil || got != nil {
		t.Fatalf("別のテナントの Decide = (%+v, %v)", got, err)
	}
	if got := findApproval(t, f, rec.ID); got == nil || got.State != spec.ApprovalPending || got.LastPolledAt != nil {
		t.Fatalf("別のテナントの操作の後の要求 = %+v、変わらないはず", got)
	}
}

// approvalRecordPoll は、保留中の要求のポーリングを記録し、間隔より短いポーリングで間隔を延ばすことを確かめる。
//
//spec:covers REQ-OAUTH2-041: 保留中の承認リクエストのポーリングは時刻を記録し、間隔より短いポーリングは間隔を延ばして tooFast を返すこと。
func approvalRecordPoll(t *testing.T, f ApprovalFixture) {
	t.Helper()
	now := contractNow()
	rec := newApproval(f, f.UserID, now)
	saveApproval(t, f, rec)
	if got, tooFast, err := f.Store.RecordPoll(f.Context, rec.AuthReqIDHash, now); err != nil || tooFast || got == nil || got.LastPolledAt == nil || !got.LastPolledAt.Equal(now) {
		t.Fatalf("最初の RecordPoll = (%+v, %v, %v)", got, tooFast, err)
	}
	polled, tooFast, err := f.Store.RecordPoll(f.Context, rec.AuthReqIDHash, now.Add(time.Second))
	if err != nil || !tooFast || polled == nil || polled.IntervalSeconds != 10 {
		t.Fatalf("短い間隔の RecordPoll = (%+v, %v, %v)", polled, tooFast, err)
	}
	if got := findApproval(t, f, rec.ID); got == nil || got.IntervalSeconds != 10 || got.State != spec.ApprovalPending {
		t.Fatalf("ポーリングを記録した要求 = %+v", got)
	}
}

// approvalDecide は、本人だけが期限内の保留中の要求を一度だけ判断できることを確かめる。nil は比較交換の条件が
// もう成り立たないことを示し、判断の画面はそれを拒否として扱う。
//
//spec:covers REQ-OAUTH2-043: 承認リクエストを判断できるのは本人だけで、保留中かつ期限内の要求に一度だけ成立し、判断の時刻を記録すること。
func approvalDecide(t *testing.T, f ApprovalFixture) {
	t.Helper()
	now := contractNow()
	rec := newApproval(f, f.UserID, now)
	saveApproval(t, f, rec)
	if got, err := f.Store.Decide(f.Context, rec.ID, f.OtherUser, spec.ApprovalEventApprove, now); err != nil || got != nil {
		t.Fatalf("本人でない Decide = (%+v, %v)、nil のはず", got, err)
	}
	decided, err := f.Store.Decide(f.Context, rec.ID, f.UserID, spec.ApprovalEventApprove, now.Add(time.Second))
	if err != nil || decided == nil || decided.State != spec.ApprovalApproved || decided.DecidedAt == nil || !decided.DecidedAt.Equal(now.Add(time.Second)) {
		t.Fatalf("Decide = (%+v, %v)", decided, err)
	}
	if got := findApproval(t, f, rec.ID); got == nil || got.State != spec.ApprovalApproved || got.DecidedAt == nil {
		t.Fatalf("判断した要求 = %+v", got)
	}
	if got, err := f.Store.Decide(f.Context, rec.ID, f.UserID, spec.ApprovalEventDeny, now.Add(2*time.Second)); err != nil || got != nil {
		t.Fatalf("判断済みの要求の Decide = (%+v, %v)、nil のはず", got, err)
	}
	late := newApproval(f, f.UserID, now)
	saveApproval(t, f, late)
	if got, err := f.Store.Decide(f.Context, late.ID, f.UserID, spec.ApprovalEventApprove, late.ExpiresAt); err != nil || got != nil {
		t.Fatalf("期限ちょうどの Decide = (%+v, %v)、nil のはず", got, err)
	}
}

// approvalExpire は、期限を過ぎた保留中と承認済みの要求だけを Expired にすることを確かめる。ポーリングは期限の後に
// Expire を呼び、nil なら状態を変えずに応答する。
//
//spec:covers REQ-OAUTH2-042: 期限切れは期限を過ぎた保留中と承認済みの承認リクエストだけを Expired にし、期限内と判断済みの拒否には何もしないこと。
func approvalExpire(t *testing.T, f ApprovalFixture) {
	t.Helper()
	now := contractNow()
	pending, approved, denied := newApproval(f, f.UserID, now), newApproval(f, f.UserID, now), newApproval(f, f.UserID, now)
	for _, rec := range []*approvaldomain.ApprovalRequest{pending, approved, denied} {
		saveApproval(t, f, rec)
	}
	if _, err := f.Store.Decide(f.Context, approved.ID, f.UserID, spec.ApprovalEventApprove, now); err != nil {
		t.Fatalf("Decide approve: %v", err)
	}
	if _, err := f.Store.Decide(f.Context, denied.ID, f.UserID, spec.ApprovalEventDeny, now); err != nil {
		t.Fatalf("Decide deny: %v", err)
	}
	if got, err := f.Store.Expire(f.Context, pending.AuthReqIDHash, pending.ExpiresAt.Add(-time.Microsecond)); err != nil || got != nil {
		t.Fatalf("期限内の Expire = (%+v, %v)、nil のはず", got, err)
	}
	for _, rec := range []*approvaldomain.ApprovalRequest{pending, approved} {
		got, err := f.Store.Expire(f.Context, rec.AuthReqIDHash, rec.ExpiresAt)
		if err != nil || got == nil || got.State != spec.ApprovalExpired {
			t.Fatalf("期限ちょうどの Expire = (%+v, %v)", got, err)
		}
		if stored := findApproval(t, f, rec.ID); stored == nil || stored.State != spec.ApprovalExpired {
			t.Fatalf("期限切れにした要求 = %+v", stored)
		}
	}
	if got, err := f.Store.Expire(f.Context, denied.AuthReqIDHash, denied.ExpiresAt); err != nil || got != nil {
		t.Fatalf("拒否した要求の Expire = (%+v, %v)、nil のはず", got, err)
	}
	if got := findApproval(t, f, denied.ID); got == nil || got.State != spec.ApprovalDenied {
		t.Fatalf("拒否した要求 = %+v、Denied のままのはず", got)
	}
}

// approvalConsumeOnce は、承認済みの要求の消費が並行の呼び出しでも一つだけ成立することを確かめる。トークンの発行は
// 消費が成立した呼び出しだけが行う。
//
//spec:covers REQ-OAUTH2-041, REQ-OAUTH2-042: 承認済みの承認リクエストの消費は並行でも一度だけ成立して消費の時刻を記録し、保留中の要求は消費できないこと。
func approvalConsumeOnce(t *testing.T, f ApprovalFixture) {
	t.Helper()
	now := contractNow()
	rec := newApproval(f, f.UserID, now)
	saveApproval(t, f, rec)
	if got, err := f.Store.Consume(f.Context, rec.AuthReqIDHash, now); err != nil || got != nil {
		t.Fatalf("保留中の Consume = (%+v, %v)、nil のはず", got, err)
	}
	if _, err := f.Store.Decide(f.Context, rec.ID, f.UserID, spec.ApprovalEventApprove, now); err != nil {
		t.Fatalf("Decide: %v", err)
	}
	var wg sync.WaitGroup
	results := make([]*approvaldomain.ApprovalRequest, 4)
	errs := make([]error, len(results))
	for i := range results {
		wg.Go(func() { results[i], errs[i] = f.Store.Consume(f.Context, rec.AuthReqIDHash, now.Add(time.Second)) })
	}
	wg.Wait()
	successes := 0
	for i, consumed := range results {
		if errs[i] != nil {
			t.Fatalf("Consume: %v", errs[i])
		}
		if consumed != nil {
			successes++
			if consumed.State != spec.ApprovalConsumed || consumed.ConsumedAt == nil {
				t.Fatalf("消費した要求 = %+v", consumed)
			}
		}
	}
	if successes != 1 {
		t.Fatalf("消費が %d 回成立した、一度のはず", successes)
	}
}

// approvalListPending は、承認の画面の一覧が、本人の、保留中で期限内の要求だけを返すことを確かめる。
//
//spec:covers REQ-OAUTH2-043: 保留の一覧は本人の保留中で期限内の承認リクエストだけを返し、ほかの利用者、判断済み、期限切れの要求を含めないこと。
func approvalListPending(t *testing.T, f ApprovalFixture) {
	t.Helper()
	now := contractNow()
	pending, decided, expired, other := newApproval(f, f.UserID, now), newApproval(f, f.UserID, now), newApproval(f, f.UserID, now), newApproval(f, f.OtherUser, now)
	expired.ExpiresAt = now
	for _, rec := range []*approvaldomain.ApprovalRequest{pending, decided, expired, other} {
		saveApproval(t, f, rec)
	}
	if _, err := f.Store.Decide(f.Context, decided.ID, f.UserID, spec.ApprovalEventDeny, now); err != nil {
		t.Fatalf("Decide: %v", err)
	}
	listed, err := f.Store.ListPendingForUser(f.Context, f.UserID, now)
	if err != nil {
		t.Fatalf("ListPendingForUser: %v", err)
	}
	found := false
	for _, rec := range listed {
		switch rec.ID {
		case pending.ID:
			found = true
		case decided.ID, expired.ID, other.ID:
			t.Fatalf("保留の一覧に含めない要求 %s が現れた", rec.ID)
		}
		if rec.UserID != f.UserID {
			t.Fatalf("ほかの利用者の要求が現れた: %+v", rec)
		}
	}
	if !found {
		t.Fatalf("保留中の要求が一覧にない: %+v", listed)
	}
}

// approvalDeleteForSub は、利用者の完全削除が、その利用者の要求だけを消すことを確かめる。
//
//spec:covers REQ-IDMANAGEMENT-050: 利用者の完全削除はその利用者の承認リクエストを消し、ほかの利用者の要求を残すこと。
func approvalDeleteForSub(t *testing.T, f ApprovalFixture) {
	t.Helper()
	now := contractNow()
	owned, other := newApproval(f, f.UserID, now), newApproval(f, f.OtherUser, now)
	saveApproval(t, f, owned)
	saveApproval(t, f, other)
	if err := f.Store.DeleteAllForSub(f.Context, f.UserID); err != nil {
		t.Fatalf("DeleteAllForSub: %v", err)
	}
	if got := findApproval(t, f, owned.ID); got != nil {
		t.Fatalf("削除した利用者の要求が残る: %+v", got)
	}
	if got, err := f.Store.FindByAuthReqIDHash(f.Context, owned.AuthReqIDHash); err != nil || got != nil {
		t.Fatalf("削除した利用者の要求が auth_req_id で残る: (%+v, %v)", got, err)
	}
	if got := findApproval(t, f, other.ID); got == nil {
		t.Fatal("ほかの利用者の要求が消えた")
	}
}
