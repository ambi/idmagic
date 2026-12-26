package testing_contract

import (
	"context"
	"testing"
	"time"

	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
)

// ReplayFixture の Store は DPoP と client assertion の jti の予約である。
type ReplayFixture struct {
	Store   oauthports.DpopReplayStore
	Context context.Context
	Now     time.Time
}

// RunReplay は、jti の予約が窓のあいだだけ二度目を拒むことを確かめる。DPoP の証明とクライアントの assertion の
// 検証は、false を受け取れば再使用として拒否する。
//
//spec:covers REQ-OAUTH2-010: 同じ jti の予約は窓のあいだ一度だけ成立し、窓の終わりからは再び成立し、時刻のない予約はエラーになること。
func RunReplay(t *testing.T, newFixture func(*testing.T) ReplayFixture) {
	t.Helper()
	f := newFixture(t)
	jti, other := "jti-contract-"+newContractID(t), "jti-contract-"+newContractID(t)
	if ok, err := f.Store.RecordIfNew(f.Context, jti, 60, f.Now); err != nil || !ok {
		t.Fatalf("最初の予約 = (%v, %v)、true のはず", ok, err)
	}
	if ok, err := f.Store.RecordIfNew(f.Context, jti, 60, f.Now.Add(59*time.Second)); err != nil || ok {
		t.Fatalf("窓の中の二度目の予約 = (%v, %v)、false のはず", ok, err)
	}
	if ok, err := f.Store.RecordIfNew(f.Context, other, 60, f.Now); err != nil || !ok {
		t.Fatalf("別の jti の予約 = (%v, %v)、true のはず", ok, err)
	}
	if ok, err := f.Store.RecordIfNew(f.Context, jti, 60, f.Now.Add(time.Minute)); err != nil || !ok {
		t.Fatalf("窓の終わりの予約 = (%v, %v)、true のはず", ok, err)
	}
	if _, err := f.Store.RecordIfNew(f.Context, "jti-contract-"+newContractID(t), 60, time.Time{}); err == nil {
		t.Fatal("時刻のない予約が成功した")
	}
}

func newContractID(t *testing.T) string {
	t.Helper()
	id, err := spec.NewUUIDv4()
	if err != nil {
		t.Fatalf("NewUUIDv4: %v", err)
	}
	return id
}
