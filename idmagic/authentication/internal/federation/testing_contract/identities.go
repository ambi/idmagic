package testing_contract

import (
	"context"
	"errors"
	"testing"
	"time"

	federationdomain "github.com/ambi/idmagic/idmagic/authentication/internal/federation/domain"
	federationports "github.com/ambi/idmagic/idmagic/authentication/internal/federation/ports"
	"github.com/ambi/idmagic/idmagic/shared/testing_invariants"
	"github.com/ambi/idmagic/idmagic/shared/testing_roundtrip"
)

// IdentityFixture の ProviderID は TenantA の接続で、UserID と OtherUserID は TenantA の利用者である。
type IdentityFixture struct {
	Identities  federationports.IdentityRepository
	TenantA     string
	TenantB     string
	ProviderID  string
	UserID      string
	OtherUserID string
	Now         time.Time
}

// RunIdentities は、外部アイデンティティとの連携の保存先の約束を検査する。
func RunIdentities(t *testing.T, newFixture func(*testing.T) IdentityFixture) {
	t.Helper()
	for _, p := range []struct {
		name  string
		check func(*testing.T, IdentityFixture)
	}{
		{"連携の往復", identityRoundTrip},
		{"連携の衝突", identityConflict},
		{"連携のテナント", identityTenant},
		{"連携の解除", identityDelete},
	} {
		t.Run(p.name, func(t *testing.T) { p.check(t, newFixture(t)) })
	}
}

func createIdentity(t *testing.T, f IdentityFixture, subject, userID string) *federationdomain.FederatedIdentity {
	t.Helper()
	lastLogin := f.Now.Add(time.Minute)
	identity := &federationdomain.FederatedIdentity{
		TenantID: f.TenantA, ProviderID: f.ProviderID, ExternalSubject: subject, LocalUserID: userID, LinkedAt: f.Now, LastLoginAt: &lastLogin,
	}
	if err := f.Identities.Create(context.Background(), identity); err != nil {
		t.Fatalf("Create: %v", err)
	}
	return identity
}

// identityRoundTrip は、連携のすべての項目を外部の主体、利用者と接続、利用者の一覧のどれからも読み戻すことを確かめる。
// 連携のログインは外部の主体から利用者を引き、アカウントの画面は利用者の連携を一覧する。
//
//spec:covers REQ-AUTHENTICATION-001, REQ-AUTHENTICATION-003: 連携の接続、外部の主体、利用者、連携と最後のログインの時刻を、外部の主体、利用者と接続、利用者の一覧のどれからも読み戻すこと。
func identityRoundTrip(t *testing.T, f IdentityFixture) {
	t.Helper()
	ctx := context.Background()
	if got, err := f.Identities.FindBySubject(ctx, f.TenantA, f.ProviderID, "external"); err != nil || got != nil {
		t.Fatalf("連携の前の FindBySubject = (%+v, %v)", got, err)
	}
	identity := createIdentity(t, f, "external", f.UserID)
	testing_roundtrip.RequireFullyPopulated(t, *identity)
	bySubject, err := f.Identities.FindBySubject(ctx, f.TenantA, f.ProviderID, "external")
	if err != nil || bySubject == nil {
		t.Fatalf("FindBySubject = (%+v, %v)", bySubject, err)
	}
	testing_roundtrip.AssertEqual(t, *identity, *bySubject)
	byUser, err := f.Identities.FindByUserProvider(ctx, f.TenantA, f.ProviderID, f.UserID)
	if err != nil || byUser == nil {
		t.Fatalf("FindByUserProvider = (%+v, %v)", byUser, err)
	}
	testing_roundtrip.AssertEqual(t, *identity, *byUser)
	listed, err := f.Identities.ListByUser(ctx, f.TenantA, f.UserID)
	if err != nil || len(listed) != 1 {
		t.Fatalf("ListByUser = (%+v, %v)", listed, err)
	}
	testing_roundtrip.AssertEqual(t, *identity, *listed[0])
	testing_invariants.RequireRejected(t, *identity,
		func(i *federationdomain.FederatedIdentity) error { return f.Identities.Create(ctx, i) },
		func() (*federationdomain.FederatedIdentity, error) {
			return f.Identities.FindBySubject(ctx, f.TenantA, f.ProviderID, "external")
		})
	if got, err := f.Identities.FindByUserProvider(ctx, f.TenantA, f.ProviderID, f.OtherUserID); err != nil || got != nil {
		t.Fatalf("連携のない利用者の FindByUserProvider = (%+v, %v)", got, err)
	}
}

// identityConflict は、同じ接続で一つの外部の主体を二人の利用者へ、一人の利用者を二つの外部の主体へ連携しないことを
// 確かめる。連携は一対一なので、外部の主体から引く利用者は一人に決まる。
//
//spec:covers REQ-AUTHENTICATION-001, REQ-AUTHENTICATION-002: 同じ接続で外部の主体と利用者のどちらかが連携済みなら、新しい連携を ErrLinkConflict で拒み、既存の連携を残すこと。
func identityConflict(t *testing.T, f IdentityFixture) {
	t.Helper()
	ctx := context.Background()
	createIdentity(t, f, "external", f.UserID)
	for _, conflict := range []*federationdomain.FederatedIdentity{
		{TenantID: f.TenantA, ProviderID: f.ProviderID, ExternalSubject: "external", LocalUserID: f.OtherUserID, LinkedAt: f.Now},
		{TenantID: f.TenantA, ProviderID: f.ProviderID, ExternalSubject: "other", LocalUserID: f.UserID, LinkedAt: f.Now},
	} {
		if err := f.Identities.Create(ctx, conflict); !errors.Is(err, federationports.ErrLinkConflict) {
			t.Fatalf("衝突する Create(%s, %s) = %v、ErrLinkConflict のはず", conflict.ExternalSubject, conflict.LocalUserID, err)
		}
	}
	if got, err := f.Identities.FindBySubject(ctx, f.TenantA, f.ProviderID, "external"); err != nil || got == nil || got.LocalUserID != f.UserID {
		t.Fatalf("衝突の後の FindBySubject = (%+v, %v)", got, err)
	}
	if got, err := f.Identities.FindBySubject(ctx, f.TenantA, f.ProviderID, "other"); err != nil || got != nil {
		t.Fatalf("拒んだ連携の FindBySubject = (%+v, %v)", got, err)
	}
}

// identityTenant は、別のテナントを指定した参照と解除が連携に届かないことを確かめる。
//
//spec:covers REQ-AUTHENTICATION-001: 別のテナントを指定した連携の取得、一覧、存在の確認、解除は連携に届かないこと。
func identityTenant(t *testing.T, f IdentityFixture) {
	t.Helper()
	ctx := context.Background()
	createIdentity(t, f, "external", f.UserID)
	if got, err := f.Identities.FindBySubject(ctx, f.TenantB, f.ProviderID, "external"); err != nil || got != nil {
		t.Fatalf("別のテナントの FindBySubject = (%+v, %v)", got, err)
	}
	if got, err := f.Identities.FindByUserProvider(ctx, f.TenantB, f.ProviderID, f.UserID); err != nil || got != nil {
		t.Fatalf("別のテナントの FindByUserProvider = (%+v, %v)", got, err)
	}
	if listed, err := f.Identities.ListByUser(ctx, f.TenantB, f.UserID); err != nil || len(listed) != 0 {
		t.Fatalf("別のテナントの ListByUser = (%+v, %v)", listed, err)
	}
	if exists, err := f.Identities.ExistsForProvider(ctx, f.TenantB, f.ProviderID); err != nil || exists {
		t.Fatalf("別のテナントの ExistsForProvider = (%v, %v)", exists, err)
	}
	if err := f.Identities.Delete(ctx, f.TenantB, f.ProviderID, f.UserID); err != nil {
		t.Fatalf("別のテナントの Delete: %v", err)
	}
	if got, err := f.Identities.FindBySubject(ctx, f.TenantA, f.ProviderID, "external"); err != nil || got == nil {
		t.Fatalf("別のテナントの Delete の後の連携 = (%+v, %v)、残るはず", got, err)
	}
}

// identityDelete は、解除が利用者の連携だけを消し、接続に連携が残る間だけ存在の確認が true を返すことを確かめる。
// 接続の削除は、連携が残る間は拒む。
//
//spec:covers REQ-AUTHENTICATION-003, REQ-AUTHENTICATION-037: 解除は指定した利用者の連携だけを消し、接続に連携が一つでも残る間は存在の確認が true を返し、すべて解除すると false を返すこと。
func identityDelete(t *testing.T, f IdentityFixture) {
	t.Helper()
	ctx := context.Background()
	if exists, err := f.Identities.ExistsForProvider(ctx, f.TenantA, f.ProviderID); err != nil || exists {
		t.Fatalf("連携の前の ExistsForProvider = (%v, %v)", exists, err)
	}
	createIdentity(t, f, "external", f.UserID)
	createIdentity(t, f, "other", f.OtherUserID)
	if err := f.Identities.Delete(ctx, f.TenantA, f.ProviderID, f.UserID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if got, err := f.Identities.FindBySubject(ctx, f.TenantA, f.ProviderID, "external"); err != nil || got != nil {
		t.Fatalf("解除した連携 = (%+v, %v)", got, err)
	}
	if got, err := f.Identities.FindBySubject(ctx, f.TenantA, f.ProviderID, "other"); err != nil || got == nil {
		t.Fatalf("ほかの利用者の連携 = (%+v, %v)、残るはず", got, err)
	}
	if exists, err := f.Identities.ExistsForProvider(ctx, f.TenantA, f.ProviderID); err != nil || !exists {
		t.Fatalf("連携の残る ExistsForProvider = (%v, %v)、true のはず", exists, err)
	}
	if err := f.Identities.Delete(ctx, f.TenantA, f.ProviderID, f.OtherUserID); err != nil {
		t.Fatalf("Delete other: %v", err)
	}
	if exists, err := f.Identities.ExistsForProvider(ctx, f.TenantA, f.ProviderID); err != nil || exists {
		t.Fatalf("すべて解除した ExistsForProvider = (%v, %v)、false のはず", exists, err)
	}
}
