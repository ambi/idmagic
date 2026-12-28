package usecases_test

import (
	"context"
	"testing"
	"time"

	pgstore "github.com/ambi/idmagic/idmagic/authentication/internal/testing_pgstore"

	sessionusecases "github.com/ambi/idmagic/idmagic/authentication/internal/session/usecases"
	sessiondomain "github.com/ambi/idmagic/idmagic/authentication/session/domain"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"
)

// TestRevokeHonorsHostPrefixedCookie は REQ-AUTHENTICATION-035 を、返り値ではなく効果で検査する。
//
// サブドメイン形式のテナントでは support_http.TenantCookieName がセッション Cookie を
// "__Host-idmagic_session" として発行する。Revoke がこの接頭辞を見落とすと、サインアウトは
// 成功を返したままサーバー側のセッションが生き続け、Cookie を復元すれば再び認証できてしまう。
func TestRevokeHonorsHostPrefixedCookie(t *testing.T) {
	for name, cookieName := range map[string]string{
		"subdomain tenant": "__Host-" + sessionusecases.SessionCookie,
		"path tenant":      sessionusecases.SessionCookie,
	} {
		t.Run(name, func(t *testing.T) {
			store := newSessionStore(t)
			ctx := testing_tenant.Default(context.Background())
			now := time.Now().UTC()

			session := &sessiondomain.LoginSession{
				ID:       pgstore.ID("sid-under-test"),
				TenantID: pgstore.DefaultTenant,
				UserID:   pgstore.ID("user-1"),
				AMR:      []string{"pwd"}, ACR: "urn:mace:incommon:iap:silver", AuthTime: now.Unix(),
				ExpiresAt: now.Add(time.Hour),
			}
			if err := store.Save(ctx, session); err != nil {
				t.Fatalf("save session: %v", err)
			}

			manager := sessionusecases.NewSessionManager(store)
			if err := manager.Revoke(ctx, cookieName+"="+session.ID); err != nil {
				t.Fatalf("revoke: %v", err)
			}

			// 失効が起きたことは、応答ではなく状態を読み戻して確かめる。
			found, err := store.Find(ctx, session.ID, time.Now().UTC())
			if err != nil {
				t.Fatalf("find after revoke: %v", err)
			}
			if found != nil {
				t.Fatalf("sign-out left the session active: %+v", found)
			}
		})
	}
}

// TestSessionEntryPointsResolveTheSameCookie は、Cookie 名の選択が 1 か所に集約されていることを
// 呼び出し側から検査する。同じヘッダに対して 3 つの入口が同じセッションを指さなければならない。
func TestSessionEntryPointsResolveTheSameCookie(t *testing.T) {
	first, second := pgstore.ID("sid-1"), pgstore.ID("sid-2")
	headers := map[string]string{
		"host prefixed only": "__Host-" + sessionusecases.SessionCookie + "=" + first,
		"plain only":         sessionusecases.SessionCookie + "=" + first,
		"both present":       "__Host-" + sessionusecases.SessionCookie + "=" + first + "; " + sessionusecases.SessionCookie + "=" + second,
		"with noise":         "other=x; __Host-" + sessionusecases.SessionCookie + "=" + first + "; foo=bar",
	}
	for name, header := range headers {
		t.Run(name, func(t *testing.T) {
			store := newSessionStore(t)
			ctx := testing_tenant.Default(context.Background())
			now := time.Now().UTC()

			manager := sessionusecases.NewSessionManager(store)
			resolved := manager.SessionIDFromCookie(header)
			if resolved != first {
				t.Fatalf("SessionIDFromCookie=%q, want %s", resolved, first)
			}

			session := &sessiondomain.LoginSession{
				ID: resolved, TenantID: pgstore.DefaultTenant, UserID: pgstore.ID("user-1"),
				AMR: []string{"pwd"}, ACR: "urn:mace:incommon:iap:silver", AuthTime: now.Unix(), ExpiresAt: now.Add(time.Hour),
			}
			if err := store.Save(ctx, session); err != nil {
				t.Fatalf("save session: %v", err)
			}
			if err := manager.Revoke(ctx, header); err != nil {
				t.Fatalf("revoke: %v", err)
			}
			found, err := store.Find(ctx, resolved, time.Now().UTC())
			if err != nil {
				t.Fatalf("find after revoke: %v", err)
			}
			if found != nil {
				t.Fatalf("Revoke resolved a different cookie than SessionIDFromCookie: %+v", found)
			}
		})
	}
}
