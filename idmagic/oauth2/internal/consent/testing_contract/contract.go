// Package testing_contract defines the shared consent repository contract.
// 約束ごとに関数を分け、頼るユースケースの判定と支える要件を各関数の注記に書く。
package testing_contract

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	consentports "github.com/ambi/idmagic/idmagic/oauth2/consent/ports"
	consentdomain "github.com/ambi/idmagic/idmagic/oauth2/internal/consent/domain"
	"github.com/ambi/idmagic/idmagic/shared/testing_invariants"
	"github.com/ambi/idmagic/idmagic/shared/testing_roundtrip"
)

// Fixture の利用者、クライアント、Agent はすべて TenantID に属する。OtherTenantID は分離を確かめる別のテナントである。
// アダプターが外部キーを持つなら、組み立て側が存在する主体を渡す。
type Fixture struct {
	Repository    consentports.ConsentRepository
	TenantID      string
	OtherTenantID string
	UserID        string
	OtherUserID   string
	ClientID      string
	OtherClientID string
	AgentID       string
	Now           time.Time
}

type NewFixture func(t *testing.T) Fixture

// clientCleaner は、アプリケーションの削除がリポジトリに求める操作である（oauth2.ApplicationDeletion）。
type clientCleaner interface {
	DeleteForClient(ctx context.Context, tenantID, clientID string) (int, error)
}

func Run(t *testing.T, newFixture NewFixture) {
	t.Helper()
	for _, p := range []struct {
		name  string
		check func(*testing.T, Fixture)
	}{
		{"往復", roundTrip},
		{"付与と更新の条件", grantAndRenew},
		{"撤回と削除の件数", revokeAndDelete},
		{"テナントの分離", tenantIsolation},
		{"一覧のページ", listPages},
		{"クライアントの削除", deleteForClient},
		{"代行の付与", agentDelegation},
	} {
		t.Run(p.name, func(t *testing.T) { p.check(t, newFixture(t)) })
	}
}

func consent(f Fixture, userID, clientID string) *consentdomain.Consent {
	return &consentdomain.Consent{
		UserID: userID, ClientID: clientID, Scopes: []string{"openid", "profile"}, State: consentdomain.ConsentGranted,
		GrantedAt: f.Now, ExpiresAt: f.Now.Add(1000 * 24 * time.Hour),
	}
}

func save(t *testing.T, f Fixture, c *consentdomain.Consent) {
	t.Helper()
	if err := f.Repository.Grant(context.Background(), f.TenantID, c); err != nil {
		t.Fatalf("Grant: %v", err)
	}
}

func find(t *testing.T, f Fixture, tenantID, userID, clientID string) *consentdomain.Consent {
	t.Helper()
	got, err := f.Repository.Find(context.Background(), tenantID, userID, clientID)
	if err != nil {
		t.Fatalf("Find: %v", err)
	}
	return got
}

// roundTrip は、保存した同意を読み戻すことを確かめる。認可エンドポイントは、読み出した同意の状態、期限、スコープで
// 同意の画面を省くかを決める。
//
//spec:covers REQ-OAUTH2-008: 保存した同意の利用者、クライアント、スコープ、状態、付与と期限の時刻を読み戻すこと。
func roundTrip(t *testing.T, f Fixture) {
	t.Helper()
	if got := find(t, f, f.TenantID, f.UserID, f.ClientID); got != nil {
		t.Fatalf("保存していない同意を返した: %+v", got)
	}
	c := consent(f, f.UserID, f.ClientID)
	save(t, f, c)
	got := find(t, f, f.TenantID, f.UserID, f.ClientID)
	if got == nil {
		t.Fatal("保存した同意を読めない")
	}
	testing_roundtrip.AssertEqual(t, *c, *got,
		testing_roundtrip.Except("AuthorizationDetails", "認可詳細を含む要求は毎回同意を求めるので、保存した同意の認可詳細はどの判定も読まない"))
	testing_invariants.RequireRejected(t, *c,
		func(c *consentdomain.Consent) error { return f.Repository.Grant(context.Background(), f.TenantID, c) },
		func() (*consentdomain.Consent, error) { return find(t, f, f.TenantID, f.UserID, f.ClientID), nil })
}

// grantAndRenew は、付与が撤回していない同意を書き換えず、更新が撤回した同意と存在しない同意を作り直さないことを確かめる。
// 付与の操作は、読んだ状態から使用量を予約し、この条件で状態が変わっていないことを確かめる。
//
//spec:covers REQ-TENANCY-050: 使用量を占める付与と占めない更新が、同時に確定した付与と撤回を上書きしないこと。
func grantAndRenew(t *testing.T, f Fixture) {
	t.Helper()
	ctx := context.Background()
	c := consent(f, f.UserID, f.ClientID)
	if err := f.Repository.Renew(ctx, f.TenantID, c); !errors.Is(err, consentports.ErrConsentNotHeld) {
		t.Fatalf("存在しない同意への Renew = %v、ErrConsentNotHeld のはず", err)
	}
	save(t, f, c)
	other := *c
	other.Scopes = []string{"openid"}
	testing_invariants.RequireCreateKeepsExisting(t, &other,
		func(v *consentdomain.Consent) error { return f.Repository.Grant(ctx, f.TenantID, v) },
		func() (*consentdomain.Consent, error) { return find(t, f, f.TenantID, f.UserID, f.ClientID), nil })
	if err := f.Repository.Renew(ctx, f.TenantID, &other); err != nil {
		t.Fatalf("Renew: %v", err)
	}
	if got := find(t, f, f.TenantID, f.UserID, f.ClientID); got == nil || !slices.Equal(got.Scopes, other.Scopes) {
		t.Fatalf("更新した同意 = %+v、スコープ %v のはず", got, other.Scopes)
	}
	if _, err := f.Repository.Revoke(ctx, f.TenantID, f.UserID, f.ClientID, f.Now); err != nil {
		t.Fatalf("Revoke: %v", err)
	}
	if err := f.Repository.Renew(ctx, f.TenantID, c); !errors.Is(err, consentports.ErrConsentNotHeld) {
		t.Fatalf("撤回した同意への Renew = %v、ErrConsentNotHeld のはず", err)
	}
	if got := find(t, f, f.TenantID, f.UserID, f.ClientID); got == nil || got.State != consentdomain.ConsentRevoked {
		t.Fatalf("撤回した同意 = %+v、Revoked のはず", got)
	}
	save(t, f, c)
	if got := find(t, f, f.TenantID, f.UserID, f.ClientID); got == nil || got.State != consentdomain.ConsentGranted || got.RevokedAt != nil {
		t.Fatalf("付与し直した同意 = %+v、Granted のはず", got)
	}
}

// revokeAndDelete は、撤回が最初の時刻を保ち、利用者の削除が使用量を占める行の件数を返すことを確かめる。
// 管理者の撤回と利用者の完全削除は、この件数で consents の使用量を減らす。
//
//spec:covers REQ-OAUTH2-031, REQ-IDMANAGEMENT-050: 撤回は最初の時刻を保ち、利用者の削除は撤回していない行（期限切れを含む）の件数を返して同意を消すこと。
func revokeAndDelete(t *testing.T, f Fixture) {
	t.Helper()
	ctx := context.Background()
	c := consent(f, f.UserID, f.ClientID)
	save(t, f, c)
	revokedAt := f.Now.Add(time.Minute)
	if revoked, err := f.Repository.Revoke(ctx, f.TenantID, c.UserID, c.ClientID, revokedAt); err != nil || !revoked {
		t.Fatalf("Revoke = (%v, %v)、撤回するはず", revoked, err)
	}
	if revoked, err := f.Repository.Revoke(ctx, f.TenantID, c.UserID, c.ClientID, revokedAt.Add(time.Minute)); err != nil || revoked {
		t.Fatalf("二度目の Revoke = (%v, %v)、何もしないはず", revoked, err)
	}
	got := find(t, f, f.TenantID, c.UserID, c.ClientID)
	if got == nil || got.State != consentdomain.ConsentRevoked || got.RevokedAt == nil || !got.RevokedAt.Equal(revokedAt) {
		t.Fatalf("撤回した同意 = %+v、最初の撤回の時刻 %v を保つはず", got, revokedAt)
	}
	if unrevoked, err := f.Repository.DeleteAllForSub(ctx, c.UserID); err != nil || unrevoked != 0 {
		t.Fatalf("撤回した同意の DeleteAllForSub = (%d, %v)、0 件のはず", unrevoked, err)
	}
	if got := find(t, f, f.TenantID, c.UserID, c.ClientID); got != nil {
		t.Fatalf("削除した同意が残る: %+v", got)
	}
	save(t, f, c)
	if unrevoked, err := f.Repository.DeleteAllForSub(ctx, c.UserID); err != nil || unrevoked != 1 {
		t.Fatalf("付与した同意の DeleteAllForSub = (%d, %v)、1 件のはず", unrevoked, err)
	}
	// 期限切れは保存した状態ではない。期限を過ぎた同意も Granted のまま読み戻し、呼び出し側が StateAt で判定する。
	expired := *c
	expired.GrantedAt, expired.ExpiresAt = f.Now.Add(-2*time.Hour), f.Now.Add(-time.Hour)
	save(t, f, &expired)
	got = find(t, f, f.TenantID, expired.UserID, expired.ClientID)
	if got == nil || got.State != consentdomain.ConsentGranted || got.StateAt(f.Now) != consentdomain.ConsentExpired {
		t.Fatalf("期限を過ぎた同意 = %+v、保存は Granted で判定は Expired のはず", got)
	}
	if unrevoked, err := f.Repository.DeleteAllForSub(ctx, c.UserID); err != nil || unrevoked != 1 {
		t.Fatalf("期限を過ぎた同意の DeleteAllForSub = (%d, %v)、1 件のはず", unrevoked, err)
	}
}

// tenantIsolation は、別のテナントを指定した参照と変更が、同意に届かないことを確かめる。管理 API は利用者とクライアントの
// 組を URL から受け取り、要求のテナントだけをリポジトリへ渡すので、テナントの照合はリポジトリが行う。
//
//spec:covers REQ-OAUTH2-038: 別のテナントを指定した同意と代行の付与の取得は見つからず、撤回と利用の記録は同意を変えないこと。
func tenantIsolation(t *testing.T, f Fixture) {
	t.Helper()
	ctx := context.Background()
	c := consent(f, f.UserID, f.ClientID)
	save(t, f, c)
	grant := consent(f, f.UserID, "")
	grant.AgentID = f.AgentID
	if err := f.Repository.GrantAgentDelegation(ctx, f.TenantID, grant); err != nil {
		t.Fatalf("GrantAgentDelegation: %v", err)
	}
	if got := find(t, f, f.OtherTenantID, f.UserID, f.ClientID); got != nil {
		t.Fatalf("別のテナントの Find が同意を返した: %+v", got)
	}
	if got, err := f.Repository.FindAgentDelegation(ctx, f.OtherTenantID, f.UserID, f.AgentID); err != nil || got != nil {
		t.Fatalf("別のテナントの FindAgentDelegation = (%+v, %v)", got, err)
	}
	if revoked, err := f.Repository.Revoke(ctx, f.OtherTenantID, f.UserID, f.ClientID, f.Now); err != nil || revoked {
		t.Fatalf("別のテナントの Revoke = (%v, %v)、何もしないはず", revoked, err)
	}
	if revoked, err := f.Repository.RevokeAgentDelegation(ctx, f.OtherTenantID, f.UserID, f.AgentID, f.Now); err != nil || revoked {
		t.Fatalf("別のテナントの RevokeAgentDelegation = (%v, %v)、何もしないはず", revoked, err)
	}
	if err := f.Repository.TouchAgentDelegation(ctx, f.OtherTenantID, f.UserID, f.AgentID, f.Now); err != nil {
		t.Fatalf("別のテナントの TouchAgentDelegation: %v", err)
	}
	if got := find(t, f, f.TenantID, f.UserID, f.ClientID); got == nil || got.RevokedAt != nil {
		t.Fatalf("別のテナントの撤回の後の同意 = %+v、撤回されないはず", got)
	}
	if got, err := f.Repository.FindAgentDelegation(ctx, f.TenantID, f.UserID, f.AgentID); err != nil || got == nil || got.RevokedAt != nil || got.LastUsedAt != nil {
		t.Fatalf("別のテナントの操作の後の代行の付与 = (%+v, %v)、変わらないはず", got, err)
	}
	for name, list := range map[string]func() ([]*consentdomain.Consent, error){
		"FindAll": func() ([]*consentdomain.Consent, error) { return f.Repository.FindAll(ctx, f.OtherTenantID) },
		"ListPage": func() ([]*consentdomain.Consent, error) {
			return f.Repository.ListPage(ctx, f.OtherTenantID, "", "", 100)
		},
		"ListAgentDelegations": func() ([]*consentdomain.Consent, error) {
			return f.Repository.ListAgentDelegations(ctx, f.OtherTenantID, f.UserID)
		},
		"ListDelegationsForAgent": func() ([]*consentdomain.Consent, error) {
			return f.Repository.ListDelegationsForAgent(ctx, f.OtherTenantID, f.AgentID)
		},
	} {
		got, err := list()
		if err != nil {
			t.Fatalf("別のテナントの %s: %v", name, err)
		}
		for _, row := range got {
			if row.UserID == f.UserID {
				t.Fatalf("別のテナントの %s が同意を返した: %+v", name, row)
			}
		}
	}
}

// listPages は、管理者の一覧が (利用者, クライアント) の昇順のキーセットで前後のページを返すことを確かめる。
//
//spec:covers REQ-OAUTH2-031: 同意の一覧は (利用者, クライアント) の昇順に、キーセットの後と前のページを上限まで返すこと。
func listPages(t *testing.T, f Fixture) {
	t.Helper()
	ctx := context.Background()
	for _, user := range []string{f.UserID, f.OtherUserID} {
		for _, client := range []string{f.ClientID, f.OtherClientID} {
			save(t, f, consent(f, user, client))
		}
	}
	keys := func(rows []*consentdomain.Consent) [][2]string {
		out := make([][2]string, 0, len(rows))
		for _, row := range rows {
			out = append(out, [2]string{row.UserID, row.ClientID})
		}
		return out
	}
	all, err := f.Repository.ListPage(ctx, f.TenantID, "", "", 100)
	if err != nil {
		t.Fatalf("ListPage: %v", err)
	}
	ordered := keys(all)
	if len(ordered) != 4 || !slices.IsSortedFunc(ordered, func(a, b [2]string) int {
		if a[0] != b[0] {
			return compare(a[0], b[0])
		}
		return compare(a[1], b[1])
	}) {
		t.Fatalf("ListPage = %v、4 件の昇順のはず", ordered)
	}
	after, err := f.Repository.ListPage(ctx, f.TenantID, ordered[0][0], ordered[0][1], 2)
	if err != nil || !slices.Equal(keys(after), ordered[1:3]) {
		t.Fatalf("先頭の後の ListPage = (%v, %v)、%v のはず", keys(after), err, ordered[1:3])
	}
	before, err := f.Repository.ListPageBefore(ctx, f.TenantID, ordered[3][0], ordered[3][1], 2)
	if err != nil {
		t.Fatalf("ListPageBefore: %v", err)
	}
	got := keys(before)
	slices.SortFunc(got, func(a, b [2]string) int {
		if a[0] != b[0] {
			return compare(a[0], b[0])
		}
		return compare(a[1], b[1])
	})
	if !slices.Equal(got, ordered[1:3]) {
		t.Fatalf("末尾の前の ListPageBefore = %v、%v のはず", keys(before), ordered[1:3])
	}
}

func compare(a, b string) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// deleteForClient は、アプリケーションの削除が、そのクライアントの同意だけを消して件数を返すことを確かめる。
//
//spec:covers REQ-OAUTH2-035: クライアントの削除はそのクライアントへの同意を消して件数を返し、ほかのクライアントへの同意を残すこと。
func deleteForClient(t *testing.T, f Fixture) {
	t.Helper()
	cleaner, ok := f.Repository.(clientCleaner)
	if !ok {
		t.Fatalf("%T はアプリケーションの削除に要る DeleteForClient を持たない", f.Repository)
	}
	save(t, f, consent(f, f.UserID, f.ClientID))
	save(t, f, consent(f, f.OtherUserID, f.ClientID))
	save(t, f, consent(f, f.UserID, f.OtherClientID))
	deleted, err := cleaner.DeleteForClient(context.Background(), f.TenantID, f.ClientID)
	if err != nil || deleted != 2 {
		t.Fatalf("DeleteForClient = (%d, %v)、2 件のはず", deleted, err)
	}
	for _, user := range []string{f.UserID, f.OtherUserID} {
		if got := find(t, f, f.TenantID, user, f.ClientID); got != nil {
			t.Fatalf("削除したクライアントへの同意が残る: %+v", got)
		}
	}
	if got := find(t, f, f.TenantID, f.UserID, f.OtherClientID); got == nil {
		t.Fatal("ほかのクライアントへの同意が消えた")
	}
}

// agentDelegation は、代行の付与が置き換えで利用の時刻を保ち、撤回と利用の記録を読み戻すことを確かめる。
// 代行の評価は、読み出した付与の状態、期限、スコープで許可を決める。
//
//spec:covers REQ-OAUTH2-061: 代行の付与は置き換えても利用の時刻を保ち、撤回と利用の記録を読み戻し、クライアントの同意の一覧に現れないこと。
func agentDelegation(t *testing.T, f Fixture) {
	t.Helper()
	ctx := context.Background()
	grant := consent(f, f.UserID, "")
	grant.AgentID = f.AgentID
	if err := f.Repository.GrantAgentDelegation(ctx, f.TenantID, grant); err != nil {
		t.Fatalf("GrantAgentDelegation: %v", err)
	}
	got, err := f.Repository.FindAgentDelegation(ctx, f.TenantID, f.UserID, f.AgentID)
	if err != nil || got == nil {
		t.Fatalf("FindAgentDelegation = (%+v, %v)", got, err)
	}
	testing_roundtrip.AssertEqual(t, *grant, *got,
		testing_roundtrip.Except("AuthorizationDetails", "代行の付与は認可詳細を持たない"))
	testing_invariants.RequireRejected(t, *grant,
		func(c *consentdomain.Consent) error { return f.Repository.GrantAgentDelegation(ctx, f.TenantID, c) },
		func() (*consentdomain.Consent, error) {
			return f.Repository.FindAgentDelegation(ctx, f.TenantID, f.UserID, f.AgentID)
		})
	usedAt := f.Now.Add(time.Minute)
	if err := f.Repository.TouchAgentDelegation(ctx, f.TenantID, f.UserID, f.AgentID, usedAt); err != nil {
		t.Fatalf("TouchAgentDelegation: %v", err)
	}
	grant.Scopes = []string{"openid"}
	if err := f.Repository.GrantAgentDelegation(ctx, f.TenantID, grant); !errors.Is(err, consentports.ErrConsentHeld) {
		t.Fatalf("撤回していない付与への GrantAgentDelegation = %v、ErrConsentHeld のはず", err)
	}
	if err := f.Repository.RenewAgentDelegation(ctx, f.TenantID, grant); err != nil {
		t.Fatalf("RenewAgentDelegation: %v", err)
	}
	got, err = f.Repository.FindAgentDelegation(ctx, f.TenantID, f.UserID, f.AgentID)
	if err != nil || got == nil || got.LastUsedAt == nil || !got.LastUsedAt.Equal(usedAt) || !slices.Equal(got.Scopes, []string{"openid"}) {
		t.Fatalf("置き換えた付与 = (%+v, %v)、利用の時刻を保つはず", got, err)
	}
	if revoked, err := f.Repository.RevokeAgentDelegation(ctx, f.TenantID, f.UserID, f.AgentID, usedAt); err != nil || !revoked {
		t.Fatalf("RevokeAgentDelegation = (%v, %v)、撤回するはず", revoked, err)
	}
	if revoked, err := f.Repository.RevokeAgentDelegation(ctx, f.TenantID, f.UserID, f.AgentID, usedAt.Add(time.Minute)); err != nil || revoked {
		t.Fatalf("二度目の RevokeAgentDelegation = (%v, %v)、何もしないはず", revoked, err)
	}
	if err := f.Repository.RenewAgentDelegation(ctx, f.TenantID, grant); !errors.Is(err, consentports.ErrConsentNotHeld) {
		t.Fatalf("撤回した付与への RenewAgentDelegation = %v、ErrConsentNotHeld のはず", err)
	}
	got, err = f.Repository.FindAgentDelegation(ctx, f.TenantID, f.UserID, f.AgentID)
	if err != nil || got == nil || got.State != consentdomain.ConsentRevoked || got.RevokedAt == nil || !got.RevokedAt.Equal(usedAt) {
		t.Fatalf("撤回した付与 = (%+v, %v)", got, err)
	}
	if err := f.Repository.GrantAgentDelegation(ctx, f.TenantID, grant); err != nil {
		t.Fatalf("撤回した後の GrantAgentDelegation: %v", err)
	}
	if got, err = f.Repository.FindAgentDelegation(ctx, f.TenantID, f.UserID, f.AgentID); err != nil || got == nil || got.State != consentdomain.ConsentGranted {
		t.Fatalf("付与し直した付与 = (%+v, %v)、Granted のはず", got, err)
	}
	clients, err := f.Repository.FindAll(ctx, f.TenantID)
	if err != nil {
		t.Fatalf("FindAll: %v", err)
	}
	for _, row := range clients {
		if row.AgentID != "" {
			t.Fatalf("代行の付与がクライアントの同意の一覧に現れた: %+v", row)
		}
	}
}
