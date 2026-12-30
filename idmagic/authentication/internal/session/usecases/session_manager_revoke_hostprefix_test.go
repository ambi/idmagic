package usecases_test

import (
	"context"
	"testing"
	"time"

	pgstore "github.com/ambi/idmagic/idmagic/authentication/internal/testing_pgstore"

	sessionusecases "github.com/ambi/idmagic/idmagic/authentication/internal/session/usecases"
	sessiondomain "github.com/ambi/idmagic/idmagic/authentication/session/domain"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

type cookieLocation struct {
	issuer, prefix string
	style          tenancydomain.TenantEndpointStyle
	cookieName     string
}

func (l cookieLocation) context() context.Context {
	return tenantports.WithTenant(context.Background(),
		&tenancydomain.Tenant{ID: pgstore.DefaultTenant, EndpointStyle: l.style}, l.issuer, l.prefix)
}

func cookieLocations() map[string]cookieLocation {
	return map[string]cookieLocation{
		"subdomain tenant":       {"https://acme.idp.test", "", tenancydomain.TenantEndpointStyleSubdomain, "__Host-" + sessionusecases.SessionCookie},
		"path tenant over HTTPS": {"https://idp.test/realms/acme", "/realms/acme", tenancydomain.TenantEndpointStylePath, "__Secure-" + sessionusecases.SessionCookie},
		"path tenant over HTTP":  {"http://idp.test/realms/acme", "/realms/acme", tenancydomain.TenantEndpointStylePath, sessionusecases.SessionCookie},
	}
}

// Revoke が発行した名前の接頭辞を見落とすと、サインアウトは成功を返したままサーバー側の
// セッションが生き続け、Cookie を復元すれば再び認証できてしまう。返り値ではなく効果で検査する。
//
//spec:covers REQ-AUTHENTICATION-035: テナントの形式と発行者の URL で決まる名前の Cookie から、参照と失効が同じセッションを読むこと。
func TestRevokeHonorsTheCookieNameOfTheTenant(t *testing.T) {
	for name, location := range cookieLocations() {
		t.Run(name, func(t *testing.T) {
			store := newSessionStore(t)
			ctx := location.context()
			now := time.Now().UTC()
			session := &sessiondomain.LoginSession{
				ID: pgstore.ID("sid-under-test"), TenantID: pgstore.DefaultTenant, UserID: pgstore.ID("user-1"),
				AMR: []string{"pwd"}, ACR: "urn:mace:incommon:iap:silver", AuthTime: now.Unix(), ExpiresAt: now.Add(time.Hour),
			}
			if err := store.Create(ctx, session); err != nil {
				t.Fatalf("save session: %v", err)
			}

			manager := sessionusecases.NewSessionManager(store)
			header := "other=x; " + location.cookieName + "=" + session.ID + "; foo=bar"
			if resolved := manager.SessionIDFromCookie(ctx, header); resolved != session.ID {
				t.Fatalf("SessionIDFromCookie=%q, want %s", resolved, session.ID)
			}
			if err := manager.Revoke(ctx, header); err != nil {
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

// 接頭辞のない Cookie は平文の HTTP から書き込めるので、HTTPS のテナントでは読まない。
func TestSessionCookieWithAnotherPrefixIsIgnored(t *testing.T) {
	manager := sessionusecases.NewSessionManager(nil)
	for name, location := range cookieLocations() {
		for otherName, other := range cookieLocations() {
			if other.cookieName == location.cookieName {
				continue
			}
			t.Run(name+" receives the cookie of "+otherName, func(t *testing.T) {
				planted := other.cookieName + "=planted"
				if got := manager.SessionIDFromCookie(location.context(), planted); got != "" {
					t.Fatalf("SessionIDFromCookie=%q, want empty", got)
				}
				if got := manager.SessionIDFromCookie(location.context(), planted+"; "+location.cookieName+"=own"); got != "own" {
					t.Fatalf("SessionIDFromCookie=%q, want own", got)
				}
			})
		}
	}
}
