package testing_contract

import (
	"testing"
	"time"

	authorizationdomain "github.com/ambi/idmagic/idmagic/oauth2/internal/authorization/domain"
	authorizationports "github.com/ambi/idmagic/idmagic/oauth2/internal/authorization/ports"
	"github.com/ambi/idmagic/idmagic/shared/testing_invariants"
	"github.com/ambi/idmagic/idmagic/shared/testing_roundtrip"
)

type PARFixture struct {
	Store   authorizationports.PARStore
	Tenants Tenants
	Now     time.Time
}

// RunPAR は、PAR のストアが認可エンドポイントに示す約束を検査する。
func RunPAR(t *testing.T, newFixture func(*testing.T) PARFixture) {
	t.Helper()
	run(t, newFixture,
		promise[PARFixture]{"往復", parRoundTrip},
		promise[PARFixture]{"単回の消費", parConsumeOnce},
		promise[PARFixture]{"発行したテナント", parTenant},
	)
}

func newPAR(t *testing.T, f PARFixture) *authorizationdomain.PARRecord {
	t.Helper()
	return &authorizationdomain.PARRecord{
		RequestURI: "urn:ietf:params:oauth:request_uri:" + newUUID(t), TenantID: f.Tenants.Owner.ID, ClientID: newUUID(t),
		Parameters: map[string]string{"scope": "openid", "redirect_uri": "https://client.example.test/cb"},
		IssuedAt:   f.Now, ExpiresAt: f.Now.Add(time.Minute),
	}
}

func savePAR(t *testing.T, f PARFixture, rec *authorizationdomain.PARRecord) {
	t.Helper()
	if err := f.Store.Create(f.Tenants.In(f.Tenants.Owner), rec); err != nil {
		t.Fatalf("Save: %v", err)
	}
}

// parRoundTrip は、保存した要求のすべての項目を読み戻すことを確かめる。認可エンドポイントは、PAR に保存した
// パラメーターだけから要求を作り直し、クライアントとテナントを照合する。
//
//spec:covers REQ-OAUTH2-009: PAR の記録がクライアント、パラメーター、期限、使用済みの印をすべて保存して読み戻すこと。
func parRoundTrip(t *testing.T, f PARFixture) {
	t.Helper()
	ctx := f.Tenants.In(f.Tenants.Owner)
	if got, err := f.Store.Find(ctx, "urn:ietf:params:oauth:request_uri:unknown"); err != nil || got != nil {
		t.Fatalf("存在しない request_uri の Find = (%+v, %v)", got, err)
	}
	full := newPAR(t, f)
	full.Used = true
	testing_roundtrip.RequireFullyPopulated(t, *full)
	want := *full
	savePAR(t, f, full)
	got, err := f.Store.Find(ctx, full.RequestURI)
	if err != nil || got == nil {
		t.Fatalf("Find = (%+v, %v)", got, err)
	}
	testing_roundtrip.AssertEqual(t, want, *got)
	testing_invariants.RequireRejected(t, want, func(p *authorizationdomain.PARRecord) error { return f.Store.Create(ctx, p) }, func() (*authorizationdomain.PARRecord, error) { return f.Store.Find(ctx, want.RequestURI) })
	recreated := want
	recreated.Used = false
	testing_invariants.RequireCreateKeepsExisting(t, &recreated, func(p *authorizationdomain.PARRecord) error { return f.Store.Create(ctx, p) }, func() (*authorizationdomain.PARRecord, error) { return f.Store.Find(ctx, want.RequestURI) })
}

// parConsumeOnce は、期限内の要求が一度だけ消費されることを確かめる。認可エンドポイントは、nil を受け取れば
// request_uri を無効または使用済みとして拒否する。
//
//spec:covers REQ-OAUTH2-009: request_uri は期限内に一度だけ消費でき、二度目と期限切れの消費は nil を返すこと。
func parConsumeOnce(t *testing.T, f PARFixture) {
	t.Helper()
	ctx := f.Tenants.In(f.Tenants.Owner)
	rec := newPAR(t, f)
	savePAR(t, f, rec)
	consumed, err := f.Store.Consume(ctx, rec.RequestURI, f.Now)
	if err != nil || consumed == nil || !consumed.Used || consumed.ClientID != rec.ClientID || consumed.Parameters["scope"] != "openid" {
		t.Fatalf("Consume = (%+v, %v)", consumed, err)
	}
	if again, err := f.Store.Consume(ctx, rec.RequestURI, f.Now); err != nil || again != nil {
		t.Fatalf("二度目の Consume = (%+v, %v)、nil のはず", again, err)
	}
	if got, err := f.Store.Find(ctx, rec.RequestURI); err != nil || got == nil || !got.Used {
		t.Fatalf("消費した記録 = (%+v, %v)", got, err)
	}
	expired := newPAR(t, f)
	expired.ExpiresAt = f.Now
	savePAR(t, f, expired)
	if got, err := f.Store.Consume(ctx, expired.RequestURI, f.Now); err != nil || got != nil {
		t.Fatalf("期限ちょうどの Consume = (%+v, %v)、nil のはず", got, err)
	}
}

// parTenant は、別のテナントで提示した request_uri を、認可エンドポイントが拒否できることを確かめる。
// 認可エンドポイントは消費した記録のテナントが要求のテナントと異なれば拒否するので、ストアは他テナントの要求を
// 消費しないか、発行したテナントを付けて返す。
//
//spec:covers REQ-OAUTH2-009: 別のテナントで消費した request_uri は、見つからないか、発行したテナントを持つこと。
func parTenant(t *testing.T, f PARFixture) {
	t.Helper()
	rec := newPAR(t, f)
	savePAR(t, f, rec)
	got, err := f.Store.Consume(f.Tenants.In(f.Tenants.Other), rec.RequestURI, f.Now)
	if err != nil {
		t.Fatalf("別のテナントの Consume: %v", err)
	}
	if got != nil && got.TenantID != f.Tenants.Owner.ID {
		t.Fatalf("別のテナントで消費した記録が要求のテナントを持つ: %+v", got)
	}
}
