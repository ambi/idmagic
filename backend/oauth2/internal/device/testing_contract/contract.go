// Package testing_contract は、デバイス認可のストアの共有契約を定める。
// 約束ごとに関数を分け、頼るユースケースの判定と支える要件を各関数の注記に書く。
package testing_contract

import (
	"context"
	"testing"
	"time"

	devicedomain "github.com/ambi/idmagic/backend/oauth2/internal/device/domain"
	deviceports "github.com/ambi/idmagic/backend/oauth2/internal/device/ports"
	"github.com/ambi/idmagic/backend/shared/spec"
	"github.com/ambi/idmagic/backend/shared/testing_roundtrip"
	tenancydomain "github.com/ambi/idmagic/backend/tenancy/domain"
	tenantports "github.com/ambi/idmagic/backend/tenancy/ports"
)

// Fixture の Other は Owner と別のテナントである。UserID と OtherUserID は承認する利用者で、
// アダプターが外部キーを持つなら組み立て側が存在する利用者を渡す。
type Fixture struct {
	Store       deviceports.DeviceCodeStore
	Owner       *tenancydomain.Tenant
	Other       *tenancydomain.Tenant
	UserID      string
	OtherUserID string
	Now         time.Time
}

func (f Fixture) in(tenant *tenancydomain.Tenant) context.Context {
	return tenantports.WithTenant(context.Background(), tenant, "", "")
}

// Run は、デバイス認可のストアがデバイスフローに示す約束を検査する。
func Run(t *testing.T, newFixture func(*testing.T) Fixture) {
	t.Helper()
	for _, p := range []struct {
		name  string
		check func(*testing.T, Fixture)
	}{
		{"往復", roundTrip},
		{"発行したテナント", tenant},
		{"承認とポーリングの記録", update},
		{"単回の交換", exchangeOnce},
		{"利用者の削除", deleteForSub},
	} {
		t.Run(p.name, func(t *testing.T) { p.check(t, newFixture(t)) })
	}
}

func newUUID(t *testing.T) string {
	t.Helper()
	id, err := spec.NewUUIDv4()
	if err != nil {
		t.Fatalf("NewUUIDv4: %v", err)
	}
	return id
}

func newDevice(t *testing.T, f Fixture) *devicedomain.DeviceAuthorization {
	t.Helper()
	id := newUUID(t)
	return &devicedomain.DeviceAuthorization{
		DeviceCodeHash: "device-hash-" + id, TenantID: f.Owner.ID, UserCode: "UC-" + id, ClientID: newUUID(t),
		Scopes: []string{"openid"}, State: spec.DeviceFlowIssued, IntervalSeconds: 5, IssuedAt: f.Now, ExpiresAt: f.Now.Add(10 * time.Minute),
	}
}

func save(t *testing.T, f Fixture, rec *devicedomain.DeviceAuthorization) {
	t.Helper()
	if err := f.Store.Save(f.in(f.Owner), rec); err != nil {
		t.Fatalf("Save: %v", err)
	}
}

func byHash(t *testing.T, f Fixture, hash string) *devicedomain.DeviceAuthorization {
	t.Helper()
	got, err := f.Store.FindByDeviceCodeHash(f.in(f.Owner), hash)
	if err != nil {
		t.Fatalf("FindByDeviceCodeHash: %v", err)
	}
	return got
}

func approve(f Fixture, rec *devicedomain.DeviceAuthorization, userID string) {
	authTime := f.Now.Unix()
	rec.State, rec.UserID, rec.AuthTime = spec.DeviceFlowApproved, &userID, &authTime
}

// roundTrip は、二つの鍵のどちらで引いても、保存したすべての項目を読み戻すことを確かめる。交換は、読み出した記録の
// テナント、クライアント、期限、状態、ポーリングの時刻と間隔で応答を決め、承認した利用者、認証の時刻、スコープで発行する。
//
//spec:covers REQ-OAUTH2-027: デバイス認可の記録がデバイスコードと利用者コードのどちらから引いてもすべての項目を読み戻すこと。
func roundTrip(t *testing.T, f Fixture) {
	t.Helper()
	if got := byHash(t, f, "device-hash-unknown"); got != nil {
		t.Fatalf("存在しないデバイスコードで記録を返した: %+v", got)
	}
	polled, family := f.Now.Add(-time.Second), newUUID(t)
	full := newDevice(t, f)
	approve(f, full, f.UserID)
	full.LastPolledAt, full.IssuedFamilyID = &polled, &family
	testing_roundtrip.RequireFullyPopulated(t, *full)
	save(t, f, full)
	got := byHash(t, f, full.DeviceCodeHash)
	if got == nil {
		t.Fatal("保存した記録をデバイスコードで読めない")
	}
	testing_roundtrip.AssertEqual(t, *full, *got)
	got, err := f.Store.FindByUserCode(f.in(f.Owner), full.UserCode)
	if err != nil || got == nil {
		t.Fatalf("FindByUserCode = (%+v, %v)", got, err)
	}
	testing_roundtrip.AssertEqual(t, *full, *got)
}

// tenant は、別のテナントから引いた記録を、承認と交換が拒否できることを確かめる。どちらも読み出した記録のテナントが
// 要求のテナントと異なれば拒否するので、ストアは他テナントの記録を返さないか、発行したテナントを付けて返す。
//
//spec:covers REQ-OAUTH2-027: 別のテナントから引いたデバイスコードと利用者コードは、見つからないか、発行したテナントを持つこと。
func tenant(t *testing.T, f Fixture) {
	t.Helper()
	rec := newDevice(t, f)
	save(t, f, rec)
	other := f.in(f.Other)
	byDevice, err := f.Store.FindByDeviceCodeHash(other, rec.DeviceCodeHash)
	if err != nil {
		t.Fatalf("別のテナントの FindByDeviceCodeHash: %v", err)
	}
	byUser, err := f.Store.FindByUserCode(other, rec.UserCode)
	if err != nil {
		t.Fatalf("別のテナントの FindByUserCode: %v", err)
	}
	for _, got := range []*devicedomain.DeviceAuthorization{byDevice, byUser} {
		if got != nil && got.TenantID != f.Owner.ID {
			t.Fatalf("別のテナントから引いた記録が要求のテナントを持つ: %+v", got)
		}
	}
}

// update は、承認とポーリングの更新を読み戻すことを確かめる。
//
//spec:covers REQ-OAUTH2-027: 承認で結び付けた利用者と認証の時刻、ポーリングの時刻と延ばした間隔を更新して読み戻すこと。
func update(t *testing.T, f Fixture) {
	t.Helper()
	rec := newDevice(t, f)
	save(t, f, rec)
	polled := f.Now.Add(time.Second)
	rec.State, rec.LastPolledAt, rec.IntervalSeconds = spec.DeviceFlowUserCodeEntered, &polled, 10
	if err := f.Store.Update(f.in(f.Owner), rec); err != nil {
		t.Fatalf("Update: %v", err)
	}
	if got := byHash(t, f, rec.DeviceCodeHash); got == nil || got.State != spec.DeviceFlowUserCodeEntered || got.LastPolledAt == nil || !got.LastPolledAt.Equal(polled) || got.IntervalSeconds != 10 {
		t.Fatalf("ポーリングを記録した記録 = %+v", got)
	}
	approve(f, rec, f.UserID)
	if err := f.Store.Update(f.in(f.Owner), rec); err != nil {
		t.Fatalf("Update approved: %v", err)
	}
	got := byHash(t, f, rec.DeviceCodeHash)
	if got == nil {
		t.Fatal("承認した記録を読めない")
	}
	testing_roundtrip.AssertEqual(t, *rec, *got)
}

// exchangeOnce は、承認済みの記録だけが一度だけ交換されることを確かめる。交換は、nil を受け取れば並行の交換に後れたと
// みなして拒否する。
//
//spec:covers REQ-OAUTH2-027: 交換は Approved の記録を一度だけ Exchanged にし、承認前、二度目、未知の記録には nil を返すこと。
func exchangeOnce(t *testing.T, f Fixture) {
	t.Helper()
	ctx := f.in(f.Owner)
	pending := newDevice(t, f)
	save(t, f, pending)
	if got, err := f.Store.Exchange(ctx, pending.DeviceCodeHash); err != nil || got != nil {
		t.Fatalf("承認前の Exchange = (%+v, %v)、nil のはず", got, err)
	}
	approved := newDevice(t, f)
	approve(f, approved, f.UserID)
	save(t, f, approved)
	exchanged, err := f.Store.Exchange(ctx, approved.DeviceCodeHash)
	if err != nil || exchanged == nil || exchanged.State != spec.DeviceFlowExchanged || exchanged.UserID == nil || *exchanged.UserID != f.UserID || exchanged.AuthTime == nil {
		t.Fatalf("Exchange = (%+v, %v)", exchanged, err)
	}
	if got := byHash(t, f, approved.DeviceCodeHash); got == nil || got.State != spec.DeviceFlowExchanged {
		t.Fatalf("交換した記録 = %+v", got)
	}
	if again, err := f.Store.Exchange(ctx, approved.DeviceCodeHash); err != nil || again != nil {
		t.Fatalf("二度目の Exchange = (%+v, %v)、nil のはず", again, err)
	}
	if missing, err := f.Store.Exchange(ctx, "device-hash-unknown"); err != nil || missing != nil {
		t.Fatalf("未知の Exchange = (%+v, %v)", missing, err)
	}
}

// deleteForSub は、利用者の完全削除が、その利用者を結び付けた記録だけを消すことを確かめる。
//
//spec:covers REQ-IDMANAGEMENT-050: 利用者の完全削除はその利用者のデバイス認可を消し、ほかの利用者と未承認の記録を残すこと。
func deleteForSub(t *testing.T, f Fixture) {
	t.Helper()
	owned, other, pending := newDevice(t, f), newDevice(t, f), newDevice(t, f)
	approve(f, owned, f.UserID)
	approve(f, other, f.OtherUserID)
	for _, rec := range []*devicedomain.DeviceAuthorization{owned, other, pending} {
		save(t, f, rec)
	}
	if err := f.Store.DeleteAllForSub(f.in(f.Owner), f.UserID); err != nil {
		t.Fatalf("DeleteAllForSub: %v", err)
	}
	if got := byHash(t, f, owned.DeviceCodeHash); got != nil {
		t.Fatalf("削除した利用者の記録が残る: %+v", got)
	}
	for _, rec := range []*devicedomain.DeviceAuthorization{other, pending} {
		if got := byHash(t, f, rec.DeviceCodeHash); got == nil {
			t.Fatalf("ほかの記録 %s が消えた", rec.DeviceCodeHash)
		}
	}
}
