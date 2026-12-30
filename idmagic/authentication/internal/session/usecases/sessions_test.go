package usecases_test

// 主要ユースケース追跡: REQ-AUTHENTICATION-013。

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"

	pgstore "github.com/ambi/idmagic/idmagic/authentication/internal/testing_pgstore"

	trusteddeviceusecases "github.com/ambi/idmagic/idmagic/authentication/internal/trusteddevice/usecases"

	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	sessionusecases "github.com/ambi/idmagic/idmagic/authentication/internal/session/usecases"
	sessiondomain "github.com/ambi/idmagic/idmagic/authentication/session/domain"
	"github.com/ambi/idmagic/idmagic/shared/spec"
)

func seedSession(t *testing.T, store *pgstore.SessionRepository, id, sub string, authTime time.Time) {
	t.Helper()
	if err := store.Create(testing_tenant.Default(context.Background()), &sessiondomain.LoginSession{
		ID: id, TenantID: tenancydomain.DefaultTenantID, UserID: sub, AuthTime: authTime.Unix(),
		AMR: []string{"pwd"}, ACR: "urn:mace:incommon:iap:silver",
		ExpiresAt: authTime.Add(time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
}

//spec:covers REQ-AUTHENTICATION-013, EX-AUTHENTICATION-013-01: 自分の有効なセッションだけが新しい順に返り、現在のセッションに current が付くことを固定する。
func TestListSessionsMarksCurrentAndSortsDesc(t *testing.T) {
	ctx := testing_tenant.Default(context.Background())
	store := newSessionStore(t)
	base := time.Now().UTC().Truncate(time.Second)
	seedSession(t, store, pgstore.ID("s1"), pgstore.ID("alice"), base)
	seedSession(t, store, pgstore.ID("s2"), pgstore.ID("alice"), base.Add(time.Minute))
	seedSession(t, store, pgstore.ID("s3"), pgstore.ID("bob"), base.Add(2*time.Minute))

	views, err := sessionusecases.ListSessions(ctx, store, pgstore.ID("alice"), pgstore.ID("s2"), time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if len(views) != 2 {
		t.Fatalf("len(views)=%d, want 2", len(views))
	}
	// 新しい順: s2 が先頭。
	if views[0].ID != pgstore.ID("s2") || !views[0].Current {
		t.Fatalf("first view=%#v, want s2 current", views[0])
	}
	if views[1].ID != pgstore.ID("s1") || views[1].Current {
		t.Fatalf("second view=%#v, want s1 not current", views[1])
	}
}

//spec:covers REQ-AUTHENTICATION-013, EX-AUTHENTICATION-013-01: 自分のセッション 1 件の失効が一覧から消え SessionEnded を残すこと、他人のセッションには届かないことを固定する。
func TestRevokeOwnSessionRejectsOthersSession(t *testing.T) {
	ctx := testing_tenant.Default(context.Background())
	store := newSessionStore(t)
	base := time.Now().UTC().Truncate(time.Second)
	seedSession(t, store, pgstore.ID("s1"), pgstore.ID("alice"), base)
	seedSession(t, store, pgstore.ID("s2"), pgstore.ID("bob"), base)

	// alice が bob のセッションを失効しようとしても拒否される。
	if err := sessionusecases.RevokeOwnSession(ctx, sessionusecases.SessionDeps{Store: store},
		pgstore.ID("alice"), pgstore.ID("s2"), base); !errors.Is(err, sessionusecases.ErrSessionNotFound) {
		t.Fatalf("error=%v, want ErrSessionNotFound", err)
	}
	if sess, _ := store.Find(ctx, pgstore.ID("s2"), time.Now().UTC()); sess == nil {
		t.Fatal("bob's session was deleted")
	}

	// 自分のセッションは失効でき、SessionEnded が発火する。
	var events []spec.DomainEvent
	if err := sessionusecases.RevokeOwnSession(ctx, sessionusecases.SessionDeps{
		Store: store, Emit: func(e spec.DomainEvent) { events = append(events, e) },
	}, pgstore.ID("alice"), pgstore.ID("s1"), base); err != nil {
		t.Fatal(err)
	}
	if sess, _ := store.Find(ctx, pgstore.ID("s1"), time.Now().UTC()); sess != nil {
		t.Fatal("alice's session was not deleted")
	}
	if len(events) != 1 || events[0].EventType() != "SessionEnded" {
		t.Fatalf("unexpected events: %#v", events)
	}
}

//spec:covers REQ-AUTHENTICATION-013, EX-AUTHENTICATION-013-01: 現在以外のすべてを一括失効させると現在のセッションだけが残ることを固定する。
func TestRevokeOtherSessionsKeepsCurrent(t *testing.T) {
	ctx := testing_tenant.Default(context.Background())
	store := newSessionStore(t)
	base := time.Now().UTC().Truncate(time.Second)
	seedSession(t, store, pgstore.ID("s1"), pgstore.ID("alice"), base)
	seedSession(t, store, pgstore.ID("s2"), pgstore.ID("alice"), base.Add(time.Minute))
	seedSession(t, store, pgstore.ID("s3"), pgstore.ID("alice"), base.Add(2*time.Minute))

	var events []spec.DomainEvent
	revokedIDs, err := sessionusecases.RevokeOtherSessions(ctx, sessionusecases.SessionDeps{
		TrustedDevices: trusteddeviceusecases.UserDeviceRevoker{Repo: pgstore.NewTrustedDeviceRepository(t)},
		Store:          store, Emit: func(e spec.DomainEvent) { events = append(events, e) },
	}, pgstore.ID("alice"), pgstore.ID("s2"), base)
	if err != nil {
		t.Fatal(err)
	}
	remaining, _ := sessionusecases.ListSessions(ctx, store, pgstore.ID("alice"), pgstore.ID("s2"), time.Now().UTC())
	if len(remaining) != 1 || remaining[0].ID != pgstore.ID("s2") {
		t.Fatalf("remaining=%#v, want only s2", remaining)
	}
	if len(events) != 2 {
		t.Fatalf("len(events)=%d, want 2", len(events))
	}
	// oauth2 側の RevokeTokensBySid 呼び出し元 (account_sessions_handler) が失効対象の
	// sid 一覧をここから受け取る。
	if len(revokedIDs) != 2 || !slices.Contains(revokedIDs, pgstore.ID("s1")) || !slices.Contains(revokedIDs, pgstore.ID("s3")) {
		t.Fatalf("revokedIDs=%#v, want [s1 s3]", revokedIDs)
	}
}

// RP-Initiated Logout (/end_session) は所有者 (sub) を検証済みでない sid
// (id_token_hint または browser cookie 由来) から直接失効する。既に失効済み/未知の
// sid は Find が有効セッションのみ返すため自然に no-op (idempotent) になる。
func TestEndSessionRevokesBySidAndEmitsEvent(t *testing.T) {
	ctx := testing_tenant.Default(context.Background())
	store := newSessionStore(t)
	base := time.Now().UTC().Truncate(time.Second)
	seedSession(t, store, pgstore.ID("s1"), pgstore.ID("alice"), base)

	var events []spec.DomainEvent
	if err := sessionusecases.EndSession(ctx, sessionusecases.SessionDeps{
		Store: store, Emit: func(e spec.DomainEvent) { events = append(events, e) },
	}, pgstore.ID("s1"), base); err != nil {
		t.Fatal(err)
	}
	if sess, _ := store.Find(ctx, pgstore.ID("s1"), time.Now().UTC()); sess != nil {
		t.Fatal("s1 was not revoked")
	}
	if len(events) != 1 || events[0].EventType() != "SessionEnded" {
		t.Fatalf("unexpected events: %#v", events)
	}

	// idempotent: 2 回目 (Find は有効セッションのみ返すため) の呼び出しはイベントを
	// 再発行しない。
	events = nil
	if err := sessionusecases.EndSession(ctx, sessionusecases.SessionDeps{
		Store: store, Emit: func(e spec.DomainEvent) { events = append(events, e) },
	}, pgstore.ID("s1"), base); err != nil {
		t.Fatal(err)
	}
	if len(events) != 0 {
		t.Fatalf("expected no re-emission, got %#v", events)
	}
}

// admin 向け session 管理は self-service と対で、
// 既存の ListUserSignInActivity と同じアクセス制御パターン (TenantAdministrator,
// resource=User/input.user_id) を踏襲する。current マーカーは持たない。
//
//spec:covers REQ-AUTHENTICATION-021, EX-AUTHENTICATION-021-01: 管理者の一覧が対象ユーザーの有効なセッションだけを開始時刻の降順で返すことを固定する。
func TestAdminListSessionsHasNoCurrentMarker(t *testing.T) {
	ctx := testing_tenant.Default(context.Background())
	store := newSessionStore(t)
	base := time.Now().UTC().Truncate(time.Second)
	seedSession(t, store, pgstore.ID("s1"), pgstore.ID("alice"), base)
	seedSession(t, store, pgstore.ID("s2"), pgstore.ID("alice"), base.Add(time.Minute))
	seedSession(t, store, pgstore.ID("s3"), pgstore.ID("bob"), base)

	views, err := sessionusecases.AdminListSessions(ctx, store, pgstore.ID("alice"), time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if len(views) != 2 {
		t.Fatalf("len(views)=%d, want 2", len(views))
	}
	// 新しい順: s2 が先頭。
	if views[0].ID != pgstore.ID("s2") || views[1].ID != pgstore.ID("s1") {
		t.Fatalf("unexpected order: %#v", views)
	}
	if views[0].UserID != pgstore.ID("alice") {
		t.Fatalf("UserID=%q, want alice", views[0].UserID)
	}
}

//spec:covers REQ-AUTHENTICATION-021, EX-AUTHENTICATION-021-01: 管理者による 1 件の失効が revoke_reason=admin_revoke でセッションを失効させ、操作者を載せた SessionEnded を発行することを固定する。
func TestAdminRevokeSessionRejectsSessionOfOtherUser(t *testing.T) {
	ctx := testing_tenant.Default(context.Background())
	store := newSessionStore(t)
	base := time.Now().UTC().Truncate(time.Second)
	seedSession(t, store, pgstore.ID("s1"), pgstore.ID("alice"), base)

	// admin が bob 向けのURLで alice のセッションを失効しようとしても対象不一致で拒否。
	if err := sessionusecases.AdminRevokeSession(ctx, sessionusecases.SessionDeps{Store: store},
		pgstore.ID("admin-1"), pgstore.ID("bob"), pgstore.ID("s1"), base); !errors.Is(err, sessionusecases.ErrSessionNotFound) {
		t.Fatalf("error=%v, want ErrSessionNotFound", err)
	}
	if sess, _ := store.Find(ctx, pgstore.ID("s1"), time.Now().UTC()); sess == nil {
		t.Fatal("alice's session was revoked despite user_id mismatch")
	}

	var events []spec.DomainEvent
	if err := sessionusecases.AdminRevokeSession(ctx, sessionusecases.SessionDeps{
		Store: store, Emit: func(e spec.DomainEvent) { events = append(events, e) },
	}, pgstore.ID("admin-1"), pgstore.ID("alice"), pgstore.ID("s1"), base); err != nil {
		t.Fatal(err)
	}
	if sess, _ := store.Find(ctx, pgstore.ID("s1"), time.Now().UTC()); sess != nil {
		t.Fatal("alice's session was not revoked")
	}
	if len(events) != 1 || events[0].EventType() != "SessionEnded" {
		t.Fatalf("unexpected events: %#v", events)
	}
	ended, ok := events[0].(*authdomain.SessionEnded)
	if !ok || ended.ActorUserID != pgstore.ID("admin-1") {
		t.Fatalf("ActorUserID should be the admin, got %#v", events[0])
	}
	assertSessionEndScopeJSON(t, events[0], false)
	// 失効の理由は行に残る。本人による失効と管理者による失効を後から区別できるのは
	// この値だけなので、失効したことと併せて読む。
	revoked, err := store.FindOwned(ctx, pgstore.ID("s1"), pgstore.ID("alice"))
	if err != nil || revoked == nil {
		t.Fatalf("session=%#v err=%v", revoked, err)
	}
	if revoked.RevokeReason == nil || *revoked.RevokeReason != spec.SessionEndAdminRevoke {
		t.Fatalf("revoke_reason=%v, want %q", revoked.RevokeReason, spec.SessionEndAdminRevoke)
	}
}

//spec:covers REQ-AUTHENTICATION-021, EX-AUTHENTICATION-021-01: 管理者の全失効が対象ユーザーの残り全セッションを失効させ、他のユーザーには届かないことを固定する。
func TestAdminRevokeUserSessionsRevokesAllWithNoExclusion(t *testing.T) {
	ctx := testing_tenant.Default(context.Background())
	store := newSessionStore(t)
	base := time.Now().UTC().Truncate(time.Second)
	seedSession(t, store, pgstore.ID("s1"), pgstore.ID("alice"), base)
	seedSession(t, store, pgstore.ID("s2"), pgstore.ID("alice"), base.Add(time.Minute))
	seedSession(t, store, pgstore.ID("s3"), pgstore.ID("bob"), base)

	var events []spec.DomainEvent
	revokedIDs, err := sessionusecases.AdminRevokeUserSessions(ctx, sessionusecases.SessionDeps{
		TrustedDevices: trusteddeviceusecases.UserDeviceRevoker{Repo: pgstore.NewTrustedDeviceRepository(t)},
		Store:          store, Emit: func(event spec.DomainEvent) { events = append(events, event) },
	}, pgstore.ID("admin-1"), pgstore.ID("alice"), base)
	if err != nil {
		t.Fatal(err)
	}
	if len(revokedIDs) != 2 || !slices.Contains(revokedIDs, pgstore.ID("s1")) || !slices.Contains(revokedIDs, pgstore.ID("s2")) {
		t.Fatalf("revokedIDs=%#v, want [s1 s2]", revokedIDs)
	}
	remaining, _ := sessionusecases.AdminListSessions(ctx, store, pgstore.ID("alice"), time.Now().UTC())
	if len(remaining) != 0 {
		t.Fatalf("remaining=%#v, want none", remaining)
	}
	if sess, _ := store.Find(ctx, pgstore.ID("s3"), time.Now().UTC()); sess == nil {
		t.Fatal("bob's session must not be revoked")
	}
	if len(events) != 2 {
		t.Fatalf("events=%d, want 2", len(events))
	}
	for _, event := range events {
		assertSessionEndScopeJSON(t, event, true)
	}
}

func assertSessionEndScopeJSON(t *testing.T, event spec.DomainEvent, all bool) {
	t.Helper()
	raw, err := json.Marshal(event)
	if err != nil {
		t.Fatal(err)
	}
	var payload map[string]json.RawMessage
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatal(err)
	}
	value, present := payload["allSessions"]
	if present != all || (all && string(value) != "true") {
		t.Fatalf("allSessions=%s present=%v, want true only for all-session revocation=%v", value, present, all)
	}
}

func TestEndSessionUnknownSidIsNoop(t *testing.T) {
	ctx := testing_tenant.Default(context.Background())
	store := newSessionStore(t)
	var events []spec.DomainEvent
	if err := sessionusecases.EndSession(ctx, sessionusecases.SessionDeps{
		Store: store, Emit: func(e spec.DomainEvent) { events = append(events, e) },
	}, "unknown-sid", time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if len(events) != 0 {
		t.Fatalf("unexpected events: %#v", events)
	}
}

// 失効は tombstone なので、同じ対象への再送は成功する。
//
// 「成功として扱われ」だけを応答で読むと、2 度目に時刻を上書きする実装を通してしまう。
// 上書きされると、そのセッションがいつ切れたかという監査上の事実が失われる。
//
//spec:covers REQ-AUTHENTICATION-013, EX-AUTHENTICATION-013-03: 失効済みのセッションへ同じ失効を再送しても成功し、revoked_at が初回の値のまま変わらないことを固定する。
func TestRevokeOwnSessionIsIdempotentAndKeepsTheFirstRevokedAt(t *testing.T) {
	ctx := testing_tenant.Default(context.Background())
	store := newSessionStore(t)
	base := time.Now().UTC().Truncate(time.Second)
	seedSession(t, store, pgstore.ID("s1"), pgstore.ID("alice"), base)

	if err := sessionusecases.RevokeOwnSession(ctx, sessionusecases.SessionDeps{Store: store}, pgstore.ID("alice"), pgstore.ID("s1"), base); err != nil {
		t.Fatal(err)
	}
	first, err := store.FindOwned(ctx, pgstore.ID("s1"), pgstore.ID("alice"))
	if err != nil || first == nil || first.RevokedAt == nil {
		t.Fatalf("session=%#v err=%v", first, err)
	}
	firstRevokedAt := *first.RevokedAt

	var events []spec.DomainEvent
	if err := sessionusecases.RevokeOwnSession(ctx, sessionusecases.SessionDeps{
		Store: store, Emit: func(e spec.DomainEvent) { events = append(events, e) },
	}, pgstore.ID("alice"), pgstore.ID("s1"), base.Add(time.Minute)); err != nil {
		t.Fatalf("再送が失敗した: %v", err)
	}
	again, err := store.FindOwned(ctx, pgstore.ID("s1"), pgstore.ID("alice"))
	if err != nil || again == nil || again.RevokedAt == nil {
		t.Fatalf("session=%#v err=%v", again, err)
	}
	if !again.RevokedAt.Equal(firstRevokedAt) {
		t.Fatalf("revoked_at=%s, want %s (初回の値)", again.RevokedAt, firstRevokedAt)
	}
	// 2 度目は出来事ではないので、記録も増えない。
	if len(events) != 0 {
		t.Fatalf("再送で %#v が発行された", events)
	}
}

// newSessionStore は、テストの利用者を保存したデータベースのセッションの保存先を返す。
func newSessionStore(t *testing.T) *pgstore.SessionRepository {
	t.Helper()
	for _, user := range []string{"alice", "bob", "user-1", "user-alice"} {
		pgstore.SeedUsers(t, pgstore.DefaultTenant, pgstore.ID(user))
	}
	return pgstore.NewSessionRepository(t)
}
