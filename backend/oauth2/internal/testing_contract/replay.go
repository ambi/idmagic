package testing_contract

import (
	"context"
	"testing"
	"time"

	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	oauthports "github.com/ambi/idmagic/backend/oauth2/ports"
	"github.com/ambi/idmagic/backend/shared/spec"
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

// TokenExchangeGrantFixture の Other は Context と別のテナントの文脈である。
type TokenExchangeGrantFixture struct {
	Store   oauthports.TokenExchangeGrantStore
	Context context.Context
	Other   context.Context
	Now     time.Time
}

// RunTokenExchangeGrants は、交換の許可が、全項目の一致する期限内の要求に一度だけ使えることを確かめる。
// Token Exchange は、Claim が false なら許可を確かめられないとして拒否する。
//
//spec:covers REQ-OAUTH2-079: 交換の許可はクライアント、subject_token、宛先が一致する期限内の要求に一度だけ使え、一致しない要求、別のテナント、期限切れは消費しないこと。
func RunTokenExchangeGrants(t *testing.T, newFixture func(*testing.T) TokenExchangeGrantFixture) {
	t.Helper()
	f := newFixture(t)
	hash := oauthdomain.HashTokenExchangeGrant("grant-contract-" + newContractID(t))
	grant := oauthdomain.TokenExchangeGrant{ClientID: newContractID(t), SubjectTokenID: newContractID(t), Resource: "https://rs.example.test", ExpiresAt: f.Now.Add(time.Minute)}
	if err := f.Store.Save(f.Context, hash, grant); err != nil {
		t.Fatalf("Save: %v", err)
	}
	for name, mismatch := range map[string]oauthdomain.TokenExchangeGrant{
		"クライアント":        {ClientID: "other", SubjectTokenID: grant.SubjectTokenID, Resource: grant.Resource},
		"subject_token": {ClientID: grant.ClientID, SubjectTokenID: "other", Resource: grant.Resource},
		"宛先":            {ClientID: grant.ClientID, SubjectTokenID: grant.SubjectTokenID, Resource: "https://other.example.test"},
	} {
		if ok, err := f.Store.Claim(f.Context, hash, mismatch, f.Now); err != nil || ok {
			t.Fatalf("%s の異なる Claim = (%v, %v)、false のはず", name, ok, err)
		}
	}
	if ok, err := f.Store.Claim(f.Other, hash, grant, f.Now); err != nil || ok {
		t.Fatalf("別のテナントの Claim = (%v, %v)、false のはず", ok, err)
	}
	if ok, err := f.Store.Claim(f.Context, hash, grant, grant.ExpiresAt); err != nil || ok {
		t.Fatalf("期限ちょうどの Claim = (%v, %v)、false のはず", ok, err)
	}
	if ok, err := f.Store.Claim(f.Context, hash, grant, f.Now); err != nil || !ok {
		t.Fatalf("一致する Claim = (%v, %v)、true のはず", ok, err)
	}
	if ok, err := f.Store.Claim(f.Context, hash, grant, f.Now); err != nil || ok {
		t.Fatalf("二度目の Claim = (%v, %v)、false のはず", ok, err)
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
