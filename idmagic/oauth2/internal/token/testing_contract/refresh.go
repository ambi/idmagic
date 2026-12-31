package testing_contract

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	tokendomain "github.com/ambi/idmagic/idmagic/oauth2/internal/token/domain"
	tokenports "github.com/ambi/idmagic/idmagic/oauth2/internal/token/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/shared/testing_invariants"
	"github.com/ambi/idmagic/idmagic/shared/testing_roundtrip"
)

// RefreshGrantee は、リフレッシュトークンを受け取るクライアントと利用者の組である。
// アダプターは外部キーを持つので、組み立て側が存在するクライアントと利用者を渡す。
type RefreshGrantee struct {
	TenantID string
	ClientID string
	UserID   string
}

// RefreshFixture の Other は Owner と別のテナントに属し、テナントと所有者の分離を確かめるのに使う。
type RefreshFixture struct {
	Store tokenports.RefreshTokenStore
	Owner RefreshGrantee
	Other RefreshGrantee
	Now   time.Time
}

type NewRefreshFixture func(t *testing.T) RefreshFixture

// refreshClientCleaner は、アプリケーションの削除がストアに求める操作である（oauth2.ApplicationDeletion）。
type refreshClientCleaner interface {
	DeleteForClient(ctx context.Context, tenantID, clientID string) error
}

// RunRefresh は、リフレッシュトークンのストアが呼び出し側へ示す約束を検査する。
// 約束ごとの根拠（どのユースケースのどの判定が頼るか）は各関数の注記に書く。
func RunRefresh(t *testing.T, newFixture NewRefreshFixture) {
	t.Helper()
	for _, promise := range []struct {
		name  string
		check func(*testing.T, RefreshFixture)
	}{
		{"往復", refreshRoundTrip},
		{"発行したテナント", refreshTenant},
		{"ローテーションの単回消費", refreshRotationConsumesOnce},
		{"ファミリーの失効", refreshRevokeFamily},
		{"セッションの失効", refreshRevokeBySid},
		{"付与の失効", refreshRevokeForGrant},
		{"利用者の削除", refreshDeleteForSub},
		{"クライアントの削除", refreshDeleteForClient},
	} {
		t.Run(promise.name, func(t *testing.T) { promise.check(t, newFixture(t)) })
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

// newRefresh は、同じデータベースで繰り返し実行しても ID とハッシュが衝突しない記録を作る。
func newRefresh(t *testing.T, f RefreshFixture, grantee RefreshGrantee, familyID string) *tokendomain.RefreshTokenRecord {
	t.Helper()
	id := newUUID(t)
	hash := "refresh-hash-contract-" + id
	if familyID == "" {
		familyID = id
	}
	return &tokendomain.RefreshTokenRecord{
		ID: id, TenantID: grantee.TenantID, Hash: hash, FamilyID: familyID,
		ClientID: grantee.ClientID, UserID: grantee.UserID, Scopes: []string{"openid", "offline_access"},
		IssuedAt: f.Now, ExpiresAt: f.Now.Add(24 * time.Hour), AbsoluteExpiresAt: f.Now.Add(48 * time.Hour),
	}
}

func saveRefresh(t *testing.T, f RefreshFixture, rec *tokendomain.RefreshTokenRecord) {
	t.Helper()
	if err := f.Store.Create(context.Background(), rec); err != nil {
		t.Fatalf("Save %s: %v", rec.ID, err)
	}
}

func findRefresh(t *testing.T, f RefreshFixture, hash string) *tokendomain.RefreshTokenRecord {
	t.Helper()
	got, err := f.Store.FindByHash(context.Background(), hash)
	if err != nil {
		t.Fatalf("FindByHash %s: %v", hash, err)
	}
	return got
}

// refreshRoundTrip は、保存したすべての項目を読み戻すことを確かめる。リフレッシュ、イントロスペクション、
// 失効の各ユースケースは、読み出した記録の所有者、ファミリー、期限、状態、スコープ、リソース、送信者制約、
// sid、元の認証を判定と発行にそのまま使う。
//
//spec:covers REQ-OAUTH2-006: リフレッシュトークンの記録が親、スコープ、リソース、送信者制約、sid、元の認証の auth_time、amr、acr を含むすべての項目を保存して読み戻し、値のない記録は値のないまま読めること。
func refreshRoundTrip(t *testing.T, f RefreshFixture) {
	t.Helper()
	if got := findRefresh(t, f, "refresh-hash-contract-unknown"); got != nil {
		t.Fatalf("存在しないハッシュで記録を返した: %+v", got)
	}

	parent := newRefresh(t, f, f.Owner, "")
	saveRefresh(t, f, parent)
	got := findRefresh(t, f, parent.Hash)
	if got == nil {
		t.Fatal("保存した記録を読めない")
	}
	if got.AuthTime != nil || got.AMR != nil || got.ACR != nil || got.Sid != nil || got.Resource != nil || got.SenderConstraint != nil || got.ParentID != nil {
		t.Fatalf("値のない項目に値が現れた: %+v", got)
	}
	testing_roundtrip.AssertEqual(t, *parent, *got)

	authTime, acr, sid, resource := f.Now.Add(-time.Hour).Unix(), "urn:idmagic:acr:mfa", newUUID(t), "https://mcp.example.test/"
	full := newRefresh(t, f, f.Owner, parent.FamilyID)
	full.ParentID = &parent.ID
	full.Revoked, full.Rotated = true, true
	full.SenderConstraint = &tokendomain.SenderConstraint{Type: spec.SenderConstraintDPoP, JKT: "jkt-contract", X5TS256: "x5t-contract"}
	full.Sid, full.Resource = &sid, &resource
	full.AuthTime, full.AMR, full.ACR = &authTime, []string{"pwd", "otp"}, &acr
	full.ExpiresAt, full.AbsoluteExpiresAt = f.Now.Add(time.Hour), f.Now.Add(2*time.Hour)
	testing_roundtrip.RequireFullyPopulated(t, *full)
	saveRefresh(t, f, full)
	got = findRefresh(t, f, full.Hash)
	if got == nil {
		t.Fatal("全項目を埋めた記録を読めない")
	}
	testing_roundtrip.AssertEqual(t, *full, *got)
	testing_invariants.RequireRejected(t, *full, func(r *tokendomain.RefreshTokenRecord) error { return f.Store.Create(context.Background(), r) }, func() (*tokendomain.RefreshTokenRecord, error) { return findRefresh(t, f, full.Hash), nil })
	recreated := *full
	recreated.Revoked, recreated.Rotated = false, false
	testing_invariants.RequireCreateKeepsExisting(t, &recreated, func(r *tokendomain.RefreshTokenRecord) error { return f.Store.Create(context.Background(), r) }, func() (*tokendomain.RefreshTokenRecord, error) { return findRefresh(t, f, full.Hash), nil })
}

// refreshTenant は、読み出した記録が発行したテナントを持つことを確かめる。FindByHash はテナントで絞らずに引くので、
// 他テナントのトークンの拒否（リフレッシュ、イントロスペクション、失効）は、この属性だけに頼る。
//
//spec:covers REQ-OAUTH2-034: テナントで絞らずに引いたリフレッシュトークンの記録が、テナントごとに発行したテナントを持つこと。
func refreshTenant(t *testing.T, f RefreshFixture) {
	t.Helper()
	if f.Owner.TenantID == f.Other.TenantID {
		t.Fatal("組み立て: Other は Owner と別のテナントにする")
	}
	for _, grantee := range []RefreshGrantee{f.Owner, f.Other} {
		rec := newRefresh(t, f, grantee, "")
		saveRefresh(t, f, rec)
		if got := findRefresh(t, f, rec.Hash); got == nil || got.TenantID != grantee.TenantID {
			t.Fatalf("テナント %s で発行した記録 = %+v", grantee.TenantID, got)
		}
	}
}

// refreshRotationConsumesOnce は、ローテーションが親を一度だけ消費することを確かめる。
// リフレッシュは、Rotate が nil を返したら並行のローテーションに後れたか、読み出した後に親が削除されたとみなして
// ファミリーを失効させ、読み出した Rotated で再利用を検出する。エラーはストレージ障害として扱う。
//
//spec:covers REQ-OAUTH2-006: ローテーションは親を Rotated にして子を保存し、Rotated、Revoked、または存在しない親のローテーションはエラーなしに nil を返して子を保存しないこと。
func refreshRotationConsumesOnce(t *testing.T, f RefreshFixture) {
	t.Helper()
	ctx := context.Background()
	parent := newRefresh(t, f, f.Owner, "")
	saveRefresh(t, f, parent)
	child := newRefresh(t, f, f.Owner, parent.FamilyID)
	child.ParentID = &parent.ID
	rotated, err := f.Store.Rotate(ctx, parent.ID, child)
	if err != nil || rotated == nil || rotated.ID != child.ID {
		t.Fatalf("Rotate = (%+v, %v)", rotated, err)
	}
	if got := findRefresh(t, f, parent.Hash); got == nil || !got.Rotated || got.Revoked {
		t.Fatalf("ローテーションした親 = %+v、Rotated だけになるはず", got)
	}
	got := findRefresh(t, f, child.Hash)
	if got == nil {
		t.Fatal("ローテーションで保存した子を読めない")
	}
	testing_roundtrip.AssertEqual(t, *child, *got)

	late := newRefresh(t, f, f.Owner, parent.FamilyID)
	late.ParentID = &parent.ID
	if again, err := f.Store.Rotate(ctx, parent.ID, late); err != nil || again != nil {
		t.Fatalf("消費済みの親の Rotate = (%+v, %v)、nil のはず", again, err)
	}
	if got := findRefresh(t, f, late.Hash); got != nil {
		t.Fatalf("後れたローテーションの子が保存された: %+v", got)
	}

	revoked := newRefresh(t, f, f.Owner, "")
	revoked.Revoked = true
	saveRefresh(t, f, revoked)
	orphan := newRefresh(t, f, f.Owner, revoked.FamilyID)
	orphan.ParentID = &revoked.ID
	if again, err := f.Store.Rotate(ctx, revoked.ID, orphan); err != nil || again != nil {
		t.Fatalf("失効した親の Rotate = (%+v, %v)、nil のはず", again, err)
	}
	if got := findRefresh(t, f, orphan.Hash); got != nil {
		t.Fatalf("失効した親から子が保存された: %+v", got)
	}

	missingParentID := newUUID(t)
	fatherless := newRefresh(t, f, f.Owner, "")
	fatherless.ParentID = &missingParentID
	if again, err := f.Store.Rotate(ctx, missingParentID, fatherless); err != nil || again != nil {
		t.Fatalf("存在しない親の Rotate = (%+v, %v)、エラーなしの nil のはず", again, err)
	}
	if got := findRefresh(t, f, fatherless.Hash); got != nil {
		t.Fatalf("存在しない親から子が保存された: %+v", got)
	}
}

// refreshRevokeFamily は、ファミリーの失効が同じファミリーだけを Revoked にし、新たに失効させた ID を
// 一度だけ返すことを確かめる。失効のユースケースは返った ID ごとに TokenRevoked を発行する。
//
//spec:covers REQ-OAUTH2-006, REQ-OAUTH2-019: ファミリーの失効は同じファミリーの記録だけを Revoked にし、新たに失効させた ID を昇順で一度だけ返すこと。
func refreshRevokeFamily(t *testing.T, f RefreshFixture) {
	t.Helper()
	ctx := context.Background()
	first := newRefresh(t, f, f.Owner, "")
	second := newRefresh(t, f, f.Owner, first.FamilyID)
	second.ParentID = &first.ID
	bystander := newRefresh(t, f, f.Owner, "")
	for _, rec := range []*tokendomain.RefreshTokenRecord{first, second, bystander} {
		saveRefresh(t, f, rec)
	}
	want := []string{first.ID, second.ID}
	slices.Sort(want)
	ids, err := f.Store.RevokeFamily(ctx, first.FamilyID)
	if err != nil || !slices.Equal(ids, want) {
		t.Fatalf("RevokeFamily = (%v, %v)、%v のはず", ids, err, want)
	}
	for _, rec := range []*tokendomain.RefreshTokenRecord{first, second} {
		if got := findRefresh(t, f, rec.Hash); got == nil || !got.Revoked {
			t.Fatalf("失効させたファミリーの記録 = %+v", got)
		}
	}
	if got := findRefresh(t, f, bystander.Hash); got == nil || got.Revoked {
		t.Fatalf("別のファミリーの記録 = %+v、失効しないはず", got)
	}
	if ids, err := f.Store.RevokeFamily(ctx, first.FamilyID); err != nil || len(ids) != 0 {
		t.Fatalf("二度目の RevokeFamily = (%v, %v)、空のはず", ids, err)
	}
}

// refreshRevokeBySid は、セッションの失効がテナントの同じ sid を持つすべてのファミリーの記録を失効させ、
// 別のテナントの記録とほかの記録に触れないことを確かめる。sid はローテーション後も残るので、ファミリーをたどらない。
//
//spec:covers REQ-OAUTH2-024: セッションの失効は同じ sid を持つ全ファミリーのリフレッシュトークンを Revoked にし、別のテナントの記録、sid の異なる記録、sid のない記録を残し、繰り返しても失敗せず、並行なローテーションが有効な記録を残さないこと。
func refreshRevokeBySid(t *testing.T, f RefreshFixture) {
	t.Helper()
	ctx := context.Background()
	sid, otherSid := newUUID(t), newUUID(t)
	first, second, otherTenant, otherSession, noSession := newRefresh(t, f, f.Owner, ""), newRefresh(t, f, f.Owner, ""), newRefresh(t, f, f.Other, ""), newRefresh(t, f, f.Owner, ""), newRefresh(t, f, f.Owner, "")
	first.Sid, second.Sid, otherTenant.Sid, otherSession.Sid = &sid, &sid, &sid, &otherSid
	for _, rec := range []*tokendomain.RefreshTokenRecord{first, second, otherTenant, otherSession, noSession} {
		saveRefresh(t, f, rec)
	}
	for range 2 {
		if err := f.Store.RevokeBySid(ctx, f.Owner.TenantID, sid); err != nil {
			t.Fatalf("RevokeBySid: %v", err)
		}
	}
	for _, rec := range []*tokendomain.RefreshTokenRecord{first, second} {
		if got := findRefresh(t, f, rec.Hash); got == nil || !got.Revoked {
			t.Fatalf("sid を共有する記録 = %+v、失効するはず", got)
		}
	}
	for _, rec := range []*tokendomain.RefreshTokenRecord{otherTenant, otherSession, noSession} {
		if got := findRefresh(t, f, rec.Hash); got == nil || got.Revoked {
			t.Fatalf("テナントか sid の異なる記録 = %+v、失効しないはず", got)
		}
	}
	refreshRevokeDuringRotation(t, f, &sid, func() error { return f.Store.RevokeBySid(ctx, f.Owner.TenantID, sid) })
}

// refreshRevokeForGrant は、同意の撤回が、利用者とクライアントの組のすべてのファミリーを失効させ、ほかの組と
// 別のテナントの記録に触れないことを確かめる。並行なローテーションが残した子も失効させる。
//
//spec:covers REQ-OAUTH2-032: 利用者とクライアントの組のすべてのリフレッシュトークンを Revoked にして新たに失効させた ID を一度だけ返し、ほかの利用者の記録を残し、並行なローテーションが有効な記録を残さないこと。
func refreshRevokeForGrant(t *testing.T, f RefreshFixture) {
	t.Helper()
	ctx := context.Background()
	// ほかの約束の検査が同じ組に残した記録を先に失効させる。
	if _, err := f.Store.RevokeForGrant(ctx, f.Owner.TenantID, f.Owner.UserID, f.Owner.ClientID); err != nil {
		t.Fatalf("RevokeForGrant: %v", err)
	}
	first, second, bystander := newRefresh(t, f, f.Owner, ""), newRefresh(t, f, f.Owner, ""), newRefresh(t, f, f.Other, "")
	for _, rec := range []*tokendomain.RefreshTokenRecord{first, second, bystander} {
		saveRefresh(t, f, rec)
	}
	want := []string{first.ID, second.ID}
	slices.Sort(want)
	ids, err := f.Store.RevokeForGrant(ctx, f.Owner.TenantID, f.Owner.UserID, f.Owner.ClientID)
	if err != nil || !slices.Equal(ids, want) {
		t.Fatalf("RevokeForGrant = (%v, %v)、%v のはず", ids, err, want)
	}
	if ids, err := f.Store.RevokeForGrant(ctx, f.Owner.TenantID, f.Owner.UserID, f.Owner.ClientID); err != nil || len(ids) != 0 {
		t.Fatalf("二度目の RevokeForGrant = (%v, %v)、空のはず", ids, err)
	}
	if got := findRefresh(t, f, bystander.Hash); got == nil || got.Revoked {
		t.Fatalf("ほかの利用者の記録 = %+v、失効しないはず", got)
	}
	refreshRevokeDuringRotation(t, f, nil, func() error {
		_, err := f.Store.RevokeForGrant(ctx, f.Owner.TenantID, f.Owner.UserID, f.Owner.ClientID)
		return err
	})
}

// refreshRevokeDuringRotation は、sid の記録のローテーションと並行する withdraw が、有効な子を残さないことを確かめる。
func refreshRevokeDuringRotation(t *testing.T, f RefreshFixture, sid *string, withdraw func() error) {
	t.Helper()
	for range 20 {
		parent := newRefresh(t, f, f.Owner, "")
		parent.Sid = sid
		saveRefresh(t, f, parent)
		child := newRefresh(t, f, f.Owner, parent.FamilyID)
		child.ParentID, child.Sid = &parent.ID, sid
		var wg sync.WaitGroup
		wg.Go(func() {
			if _, err := f.Store.Rotate(context.Background(), parent.ID, child); err != nil {
				t.Errorf("Rotate: %v", err)
			}
		})
		wg.Go(func() {
			if err := withdraw(); err != nil {
				t.Errorf("失効: %v", err)
			}
		})
		wg.Wait()
		// ローテーションが失効より後に始まれば親が Revoked なので子を作れず、先に始まれば子も失効する。
		if got := findRefresh(t, f, child.Hash); got != nil && !got.Revoked {
			t.Fatalf("並行なローテーションの子 = %+v、有効なまま残った", got)
		}
	}
}

// refreshDeleteForSub は、利用者の完全削除が、その利用者の記録だけを消すことを確かめる。
// 親子の記録が同じ利用者に属するので、ファミリーごと消える。
//
//spec:covers REQ-IDMANAGEMENT-050: 利用者の完全削除はその利用者のリフレッシュトークンをファミリーごと消し、ほかの利用者の記録を残すこと。
func refreshDeleteForSub(t *testing.T, f RefreshFixture) {
	t.Helper()
	parent := newRefresh(t, f, f.Owner, "")
	saveRefresh(t, f, parent)
	child := newRefresh(t, f, f.Owner, parent.FamilyID)
	child.ParentID = &parent.ID
	if _, err := f.Store.Rotate(context.Background(), parent.ID, child); err != nil {
		t.Fatalf("Rotate: %v", err)
	}
	other := newRefresh(t, f, f.Other, "")
	saveRefresh(t, f, other)
	if err := f.Store.DeleteAllForSub(context.Background(), f.Owner.UserID); err != nil {
		t.Fatalf("DeleteAllForSub: %v", err)
	}
	for _, rec := range []*tokendomain.RefreshTokenRecord{parent, child} {
		if got := findRefresh(t, f, rec.Hash); got != nil {
			t.Fatalf("削除した利用者の記録が残る: %+v", got)
		}
	}
	if got := findRefresh(t, f, other.Hash); got == nil {
		t.Fatal("ほかの利用者の記録が消えた")
	}
}

// refreshDeleteForClient は、アプリケーションの削除が、そのクライアントの記録だけを消すことを確かめる。
//
//spec:covers REQ-OAUTH2-035: クライアントの削除はそのクライアントのリフレッシュトークンを消し、ほかのクライアントの記録を残すこと。
func refreshDeleteForClient(t *testing.T, f RefreshFixture) {
	t.Helper()
	cleaner, ok := f.Store.(refreshClientCleaner)
	if !ok {
		t.Fatalf("%T はアプリケーションの削除に要る DeleteForClient を持たない", f.Store)
	}
	owned, other := newRefresh(t, f, f.Owner, ""), newRefresh(t, f, f.Other, "")
	saveRefresh(t, f, owned)
	saveRefresh(t, f, other)
	if err := cleaner.DeleteForClient(context.Background(), f.Owner.TenantID, f.Owner.ClientID); err != nil {
		t.Fatalf("DeleteForClient: %v", err)
	}
	if got := findRefresh(t, f, owned.Hash); got != nil {
		t.Fatalf("削除したクライアントの記録が残る: %+v", got)
	}
	if got := findRefresh(t, f, other.Hash); got == nil {
		t.Fatal("ほかのクライアントの記録が消えた")
	}
}
