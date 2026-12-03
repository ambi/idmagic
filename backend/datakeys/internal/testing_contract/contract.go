// Package testing_contract defines the shared data-key lifecycle contract.
// 約束ごとに関数を分け、頼るユースケースの判定と支える要件を各関数の注記に書く。
package testing_contract

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	datakeysdomain "github.com/ambi/idmagic/backend/datakeys/internal/domain"
	datakeysports "github.com/ambi/idmagic/backend/datakeys/internal/ports"
	"github.com/ambi/idmagic/backend/shared/testing_roundtrip"
)

// Fixture の TenantID と OtherTenantID は、呼び出しごとに新しい、鍵のないテナントである。
type Fixture struct {
	Repository    datakeysports.DataKeyRepository
	TenantID      string
	OtherTenantID string
	Now           time.Time
}

type NewFixture func(t *testing.T) Fixture

func Run(t *testing.T, newFixture NewFixture) {
	t.Helper()
	for _, p := range []struct {
		name  string
		check func(*testing.T, Fixture)
	}{
		{"初回の生成", bootstrap},
		{"ローテーション", rotate},
		{"無効化", disable},
		{"破棄", destroy},
		{"テナントの分離", tenantIsolation},
	} {
		t.Run(p.name, func(t *testing.T) { p.check(t, newFixture(t)) })
	}
}

// lifecycleUnset は、まだ無効化も破棄もしていない版で空の時刻を充填の検査から外す。
var lifecycleUnset = []testing_roundtrip.Exempt{
	testing_roundtrip.Except("DisabledAt", "active の版は無効化していない"),
	testing_roundtrip.Except("DestroyedAt", "active の版は破棄していない"),
}

func bootstrapped(t *testing.T, f Fixture) *datakeysdomain.TenantDataEncryptionKey {
	t.Helper()
	v1, err := f.Repository.Bootstrap(context.Background(), f.TenantID, []byte("wrapped-1"), "master-1", f.Now)
	if err != nil || v1 == nil {
		t.Fatalf("Bootstrap = (%+v, %v)", v1, err)
	}
	return v1
}

func rotated(t *testing.T, f Fixture, at time.Time) (next, previous *datakeysdomain.TenantDataEncryptionKey) {
	t.Helper()
	next, previous, err := f.Repository.Rotate(context.Background(), f.TenantID, []byte("wrapped-2"), "master-2", at)
	if err != nil || next == nil || previous == nil {
		t.Fatalf("Rotate = (%+v, %+v, %v)", next, previous, err)
	}
	return next, previous
}

func findVersion(t *testing.T, f Fixture, version int) *datakeysdomain.TenantDataEncryptionKey {
	t.Helper()
	got, err := f.Repository.FindByVersion(context.Background(), f.TenantID, version)
	if err != nil || got == nil {
		t.Fatalf("FindByVersion(%d) = (%+v, %v)", version, got, err)
	}
	return got
}

// bootstrap は、初回の生成が版 1 を active で作り、その鍵素材とマスター鍵と時刻を active、版、一覧のどれからも
// 読み戻し、二度目の生成を拒むことを確かめる。暗号化は読み出した active の鍵素材をマスター鍵で開く。
//
//spec:covers REQ-DATAKEYS-001: 初回の生成は版 1 を active で作り、鍵素材、マスター鍵、作成と有効化の時刻を active、版、一覧のどれからも読み戻し、二度目の生成を拒むこと。
func bootstrap(t *testing.T, f Fixture) {
	t.Helper()
	ctx := context.Background()
	if got, err := f.Repository.FindActive(ctx, f.TenantID); got != nil || !errors.Is(err, datakeysdomain.ErrNoActiveDataKey) {
		t.Fatalf("生成の前の FindActive = (%+v, %v)、ErrNoActiveDataKey のはず", got, err)
	}
	v1 := bootstrapped(t, f)
	if v1.Version != 1 || v1.Status != datakeysdomain.DataKeyStatusActive {
		t.Fatalf("Bootstrap = %+v、版 1 の active のはず", v1)
	}
	testing_roundtrip.RequireFullyPopulated(t, *v1, lifecycleUnset...)
	active, err := f.Repository.FindActive(ctx, f.TenantID)
	if err != nil || active == nil {
		t.Fatalf("FindActive = (%+v, %v)", active, err)
	}
	testing_roundtrip.AssertEqual(t, *v1, *active)
	testing_roundtrip.AssertEqual(t, *v1, *findVersion(t, f, 1))
	all, err := f.Repository.ListAll(ctx, f.TenantID)
	if err != nil || len(all) != 1 {
		t.Fatalf("ListAll = (%+v, %v)", all, err)
	}
	testing_roundtrip.AssertEqual(t, *v1, *all[0])
	if _, err := f.Repository.Bootstrap(ctx, f.TenantID, []byte("wrapped-again"), "master-1", f.Now); !errors.Is(err, datakeysdomain.ErrDataKeyAlreadyBootstrapped) {
		t.Fatalf("二度目の Bootstrap = %v、ErrDataKeyAlreadyBootstrapped のはず", err)
	}
}

// rotate は、ローテーションが新しい版を active にし、前の版を鍵素材を保ったまま retiring へ下げ、一覧を新しい順に返す
// ことを確かめる。復号は暗号文の版で retiring の鍵素材を読む。
//
//spec:covers REQ-DATAKEYS-002, REQ-DATAKEYS-008: ローテーションは新しい版を active にし、前の版を鍵素材を保ったまま retiring へ下げ、一覧は新しい順に返し、active のないテナントでは ErrNoActiveDataKey で拒むこと。
func rotate(t *testing.T, f Fixture) {
	t.Helper()
	ctx := context.Background()
	if _, _, err := f.Repository.Rotate(ctx, f.TenantID, []byte("wrapped"), "master-1", f.Now); !errors.Is(err, datakeysdomain.ErrNoActiveDataKey) {
		t.Fatalf("生成の前の Rotate = %v、ErrNoActiveDataKey のはず", err)
	}
	v1 := bootstrapped(t, f)
	v2, previous := rotated(t, f, f.Now.Add(time.Minute))
	if v2.Version != 2 || v2.Status != datakeysdomain.DataKeyStatusActive || string(v2.WrappedDEK) != "wrapped-2" || v2.MasterKeyID != "master-2" {
		t.Fatalf("Rotate の新しい版 = %+v", v2)
	}
	if previous.Version != 1 || previous.Status != datakeysdomain.DataKeyStatusRetiring {
		t.Fatalf("Rotate の前の版 = %+v、retiring のはず", previous)
	}
	if active, err := f.Repository.FindActive(ctx, f.TenantID); err != nil || active == nil || active.Version != 2 {
		t.Fatalf("FindActive = (%+v, %v)、版 2 のはず", active, err)
	}
	stored := findVersion(t, f, 1)
	if stored.Status != datakeysdomain.DataKeyStatusRetiring || !bytes.Equal(stored.WrappedDEK, v1.WrappedDEK) || stored.MasterKeyID != v1.MasterKeyID {
		t.Fatalf("retiring の版 1 = %+v、鍵素材を保つはず", stored)
	}
	all, err := f.Repository.ListAll(ctx, f.TenantID)
	if err != nil || len(all) != 2 || all[0].Version != 2 || all[1].Version != 1 {
		t.Fatalf("ListAll = (%+v, %v)、新しい順のはず", all, err)
	}
}

// disable は、retiring の版だけを無効化し、active と知らない版と無効化済みの版を拒むことを確かめる。
//
//spec:covers REQ-DATAKEYS-003, REQ-DATAKEYS-004, REQ-DATAKEYS-009: 無効化は retiring の版を disabled にして時刻を記録し、active の版は ErrDataKeyIsActive、無効化済みの版は ErrDataKeyNotDisableable、知らない版は ErrDataKeyNotFound で拒むこと。
func disable(t *testing.T, f Fixture) {
	t.Helper()
	ctx := context.Background()
	bootstrapped(t, f)
	rotated(t, f, f.Now.Add(time.Minute))
	if _, err := f.Repository.Disable(ctx, f.TenantID, 2, f.Now); !errors.Is(err, datakeysdomain.ErrDataKeyIsActive) {
		t.Fatalf("active の Disable = %v、ErrDataKeyIsActive のはず", err)
	}
	if got, err := f.Repository.Disable(ctx, f.TenantID, 3, f.Now); got != nil || !errors.Is(err, datakeysdomain.ErrDataKeyNotFound) {
		t.Fatalf("知らない版の Disable = (%+v, %v)、ErrDataKeyNotFound のはず", got, err)
	}
	at := f.Now.Add(2 * time.Minute)
	disabled, err := f.Repository.Disable(ctx, f.TenantID, 1, at)
	if err != nil || disabled == nil || disabled.Status != datakeysdomain.DataKeyStatusDisabled || disabled.DisabledAt == nil || !disabled.DisabledAt.Equal(at) {
		t.Fatalf("retiring の Disable = (%+v, %v)", disabled, err)
	}
	if stored := findVersion(t, f, 1); stored.Status != datakeysdomain.DataKeyStatusDisabled || stored.DisabledAt == nil || !stored.DisabledAt.Equal(at) || len(stored.WrappedDEK) == 0 {
		t.Fatalf("無効化した版 = %+v、鍵素材を残すはず", stored)
	}
	if _, err := f.Repository.Disable(ctx, f.TenantID, 1, at); !errors.Is(err, datakeysdomain.ErrDataKeyNotDisableable) {
		t.Fatalf("無効化済みの Disable = %v、ErrDataKeyNotDisableable のはず", err)
	}
}

// destroy は、retiring か disabled の指定した版だけの鍵素材を消し、active と破棄済みの版を拒むことを確かめる。
//
//spec:covers REQ-DATAKEYS-005: 破棄は retiring か disabled の指定した版の鍵素材を消して時刻を記録し、ほかの版の鍵素材を残し、active の版は ErrDataKeyIsActive、破棄済みの版は ErrDataKeyNotDestroyable で拒むこと。
func destroy(t *testing.T, f Fixture) {
	t.Helper()
	ctx := context.Background()
	bootstrapped(t, f)
	rotated(t, f, f.Now.Add(time.Minute))
	if _, err := f.Repository.Destroy(ctx, f.TenantID, 2, f.Now); !errors.Is(err, datakeysdomain.ErrDataKeyIsActive) {
		t.Fatalf("active の Destroy = %v、ErrDataKeyIsActive のはず", err)
	}
	if got, err := f.Repository.Destroy(ctx, f.TenantID, 3, f.Now); got != nil || !errors.Is(err, datakeysdomain.ErrDataKeyNotFound) {
		t.Fatalf("知らない版の Destroy = (%+v, %v)、ErrDataKeyNotFound のはず", got, err)
	}
	at := f.Now.Add(3 * time.Minute)
	destroyed, err := f.Repository.Destroy(ctx, f.TenantID, 1, at)
	if err != nil || destroyed == nil || destroyed.Status != datakeysdomain.DataKeyStatusDestroyed || destroyed.WrappedDEK != nil || destroyed.DestroyedAt == nil || !destroyed.DestroyedAt.Equal(at) {
		t.Fatalf("Destroy = (%+v, %v)", destroyed, err)
	}
	if stored := findVersion(t, f, 1); stored.Status != datakeysdomain.DataKeyStatusDestroyed || len(stored.WrappedDEK) != 0 {
		t.Fatalf("破棄した版 = %+v、鍵素材のないはず", stored)
	}
	if active := findVersion(t, f, 2); string(active.WrappedDEK) != "wrapped-2" {
		t.Fatalf("active の版の鍵素材 = %q、残るはず", active.WrappedDEK)
	}
	if _, err := f.Repository.Destroy(ctx, f.TenantID, 1, at); !errors.Is(err, datakeysdomain.ErrDataKeyNotDestroyable) {
		t.Fatalf("破棄済みの Destroy = %v、ErrDataKeyNotDestroyable のはず", err)
	}
}

// tenantIsolation は、別のテナントを指定した参照と状態の変更が鍵に届かないことを確かめる。
//
//spec:covers REQ-DATAKEYS-001, REQ-DATAKEYS-003: 別のテナントを指定した鍵の取得、一覧、無効化、破棄は鍵に届かないこと。
func tenantIsolation(t *testing.T, f Fixture) {
	t.Helper()
	ctx := context.Background()
	bootstrapped(t, f)
	rotated(t, f, f.Now.Add(time.Minute))
	if got, err := f.Repository.FindActive(ctx, f.OtherTenantID); got != nil || !errors.Is(err, datakeysdomain.ErrNoActiveDataKey) {
		t.Fatalf("別のテナントの FindActive = (%+v, %v)", got, err)
	}
	if got, err := f.Repository.FindByVersion(ctx, f.OtherTenantID, 1); got != nil || !errors.Is(err, datakeysdomain.ErrDataKeyNotFound) {
		t.Fatalf("別のテナントの FindByVersion = (%+v, %v)", got, err)
	}
	if all, err := f.Repository.ListAll(ctx, f.OtherTenantID); err != nil || len(all) != 0 {
		t.Fatalf("別のテナントの ListAll = (%+v, %v)", all, err)
	}
	if _, err := f.Repository.Disable(ctx, f.OtherTenantID, 1, f.Now); !errors.Is(err, datakeysdomain.ErrDataKeyNotFound) {
		t.Fatalf("別のテナントの Disable = %v、ErrDataKeyNotFound のはず", err)
	}
	if _, err := f.Repository.Destroy(ctx, f.OtherTenantID, 1, f.Now); !errors.Is(err, datakeysdomain.ErrDataKeyNotFound) {
		t.Fatalf("別のテナントの Destroy = %v、ErrDataKeyNotFound のはず", err)
	}
	if stored := findVersion(t, f, 1); stored.Status != datakeysdomain.DataKeyStatusRetiring {
		t.Fatalf("別のテナントの操作の後の版 1 = %+v、retiring のままのはず", stored)
	}
}
