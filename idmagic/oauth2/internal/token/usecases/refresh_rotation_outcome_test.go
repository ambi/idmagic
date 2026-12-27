package usecases

// 主要ユースケース追跡: REQ-OAUTH2-006。
// 読み出した記録を Rotate で確定するまでの間に起きることを、ストアの包みで順序を固定して再現する。

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	"github.com/ambi/idmagic/idmagic/shared/security/entropy"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"
)

// interleavedRotation は、Rotate の直前に別の操作を割り込ませ、渡された子の記録を控える。
type interleavedRotation struct {
	oauthports.RefreshTokenStore
	before func(ctx context.Context)
	fail   error
	child  *oauthdomain.RefreshTokenRecord
}

func (s *interleavedRotation) Rotate(ctx context.Context, parentID string, next *oauthdomain.RefreshTokenRecord) (*oauthdomain.RefreshTokenRecord, error) {
	s.child = next
	if s.before != nil {
		s.before(ctx)
	}
	if s.fail != nil {
		return nil, s.fail
	}
	return s.RefreshTokenStore.Rotate(ctx, parentID, next)
}

type rotationOutcome struct {
	result *RefreshResult
	err    error
	events []string
	issuer *fakeTokenIssuer
	store  *interleavedRotation
}

func refreshWithInterleaving(t *testing.T, f refreshFixture, store *interleavedRotation, now time.Time) rotationOutcome {
	t.Helper()
	store.RefreshTokenStore = f.deps.RefreshStore
	f.deps.RefreshStore = store
	var events []string
	f.deps.Emit = func(e spec.DomainEvent) { events = append(events, e.EventType()) }
	result, err := RefreshTokens(testing_tenant.Default(context.Background()), f.deps, RefreshInput{ClientID: "client", RefreshToken: f.token}, now)
	return rotationOutcome{result: result, err: err, events: events, issuer: f.deps.TokenIssuer.(*fakeTokenIssuer), store: store}
}

func (o rotationOutcome) requireNothingIssued(t *testing.T) {
	t.Helper()
	if o.result != nil {
		t.Fatalf("トークンを返した: %+v", o.result)
	}
	if o.issuer.lastAccessTokenInput.Client != nil {
		t.Fatal("アクセストークンに署名した")
	}
	for _, issued := range []string{"RefreshTokenRotated", "AccessTokenIssued"} {
		if slices.Contains(o.events, issued) {
			t.Fatalf("%s を発行した: %v", issued, o.events)
		}
	}
	if o.store.child == nil {
		t.Fatal("組み立て: Rotate まで到達していない")
	}
	if got, err := o.store.FindByHash(testing_tenant.Default(context.Background()), o.store.child.Hash); err != nil || got != nil {
		t.Fatalf("新しいリフレッシュトークンを保存した: (%+v, %v)", got, err)
	}
}

func requireInvalidGrant(t *testing.T, err error) {
	t.Helper()
	if oe, ok := errors.AsType[*OAuthError](err); !ok || oe.Code != "invalid_grant" {
		t.Fatalf("invalid_grant のはず: %v", err)
	}
}

//spec:covers REQ-OAUTH2-006: 読み出したリフレッシュトークンがローテーションの確定前に削除されると、invalid_grant で拒否し、新しいリフレッシュトークンを保存せず、アクセストークンに署名せず、RefreshTokenRotated と AccessTokenIssued を発行しないこと。
func TestRefreshTokensRejectsWhenTheTokenIsDeletedBeforeRotation(t *testing.T) {
	now := time.Now().UTC()
	f := newRefreshFixture(t, nil, now, time.Hour)
	store := &interleavedRotation{}
	store.before = func(ctx context.Context) {
		if err := store.DeleteAllForSub(ctx, f.record.UserID); err != nil {
			t.Fatalf("DeleteAllForSub: %v", err)
		}
	}
	got := refreshWithInterleaving(t, f, store, now)
	requireInvalidGrant(t, got.err)
	got.requireNothingIssued(t)
}

//spec:covers REQ-OAUTH2-006: 並行のローテーションで後れると、invalid_grant で拒否し、後れた側の子を保存せず、トークンを発行せず、先に確定した子を含むファミリーを失効させること。
func TestRefreshTokensRevokesTheFamilyWhenAConcurrentRotationWins(t *testing.T) {
	now := time.Now().UTC()
	f := newRefreshFixture(t, nil, now, time.Hour)
	winner, err := oauthdomain.RotateRefreshToken(f.record, now, entropy.Crypto())
	if err != nil {
		t.Fatal(err)
	}
	store := &interleavedRotation{}
	store.before = func(ctx context.Context) {
		if rotated, err := store.RefreshTokenStore.Rotate(ctx, f.record.ID, winner.Record); err != nil || rotated == nil {
			t.Fatalf("先行のローテーション = (%+v, %v)", rotated, err)
		}
	}
	got := refreshWithInterleaving(t, f, store, now)
	requireInvalidGrant(t, got.err)
	got.requireNothingIssued(t)
	for _, hash := range []string{f.record.Hash, winner.Record.Hash} {
		if rec, err := store.FindByHash(testing_tenant.Default(context.Background()), hash); err != nil || rec == nil || !rec.Revoked {
			t.Fatalf("ファミリーの記録 = (%+v, %v)、失効するはず", rec, err)
		}
	}
}

//spec:covers REQ-OAUTH2-006: ローテーションの確定で保存先が失敗すると、その障害を invalid_grant に変えずに返し、トークンを発行せず、リフレッシュトークンを Active のまま残すこと。
func TestRefreshTokensKeepsTheFamilyWhenRotationFails(t *testing.T) {
	now := time.Now().UTC()
	f := newRefreshFixture(t, nil, now, time.Hour)
	unavailable := errors.New("storage unavailable")
	got := refreshWithInterleaving(t, f, &interleavedRotation{fail: unavailable}, now)
	if !errors.Is(got.err, unavailable) {
		t.Fatalf("保存先の障害を返すはず: %v", got.err)
	}
	got.requireNothingIssued(t)
	if rec, err := got.store.FindByHash(testing_tenant.Default(context.Background()), f.record.Hash); err != nil || rec == nil || rec.Rotated || rec.Revoked {
		t.Fatalf("リフレッシュトークン = (%+v, %v)、Active のまま残るはず", rec, err)
	}
}
