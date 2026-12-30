package usecases

import (
	"context"
	"testing"
	"time"

	pgstore "github.com/ambi/idmagic/idmagic/oauth2/internal/testing_pgstore"
	"github.com/ambi/idmagic/idmagic/shared/security/entropy"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"
)

type staticIntrospector struct {
	result *oauthports.IntrospectionResult
}

type recordingManagedRevoker struct{ jti string }

func (r *recordingManagedRevoker) RevokeByJTI(_ context.Context, _, jti string, _ time.Time) error {
	r.jti = jti
	return nil
}

func (s staticIntrospector) IntrospectAccessToken(
	context.Context,
	string,
) (*oauthports.IntrospectionResult, error) {
	return s.result, nil
}

func TestRevokeAccessTokenAddsOwnedJTIToDenylist(t *testing.T) {
	ctx := testing_tenant.Default(context.Background())
	denylist := pgstore.NewAccessTokenDenylist(t)
	expiresAt := time.Now().Add(time.Minute)
	err := RevokeToken(ctx, RevokeDeps{
		RefreshStore: pgstore.NewRefreshTokenStore(t),
		Introspector: staticIntrospector{result: &oauthports.IntrospectionResult{
			Active: true, JTI: "jti-1", ClientID: "client", Exp: expiresAt.Unix(),
		}},
		AccessTokenDenylist: denylist,
	}, "client", "header.payload.signature", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	revoked, err := denylist.IsRevoked(ctx, "jti-1", time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if !revoked {
		t.Fatal("access token jti was not denylisted")
	}
}

func TestRevokeManagedAccessTokenUpdatesLifecycleRecord(t *testing.T) {
	revoker := &recordingManagedRevoker{}
	err := RevokeToken(testing_tenant.Default(context.Background()), RevokeDeps{
		RefreshStore:        pgstore.NewRefreshTokenStore(t),
		Introspector:        staticIntrospector{result: &oauthports.IntrospectionResult{Active: true, Managed: true, JTI: "managed-jti", ClientID: "idmagic-api-token", Exp: time.Now().Add(time.Hour).Unix()}},
		AccessTokenDenylist: pgstore.NewAccessTokenDenylist(t), ManagedTokenRevoker: revoker,
	}, "idmagic-api-token", "jwt", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if revoker.jti != "managed-jti" {
		t.Fatalf("revoked jti = %q", revoker.jti)
	}
}

// §3: session revoke は sid を共有する全 family/client の RefreshTokenRecord を
// 一括で失効させる。
func TestRevokeTokensBySidRevokesAllFamiliesAndClients(t *testing.T) {
	ctx := testing_tenant.Default(context.Background())
	store := pgstore.NewRefreshTokenStore(t)
	pgstore.SeedUsers(t, pgstore.DefaultTenant, pgstore.ID("user-1"), pgstore.ID("user-2"))
	pgstore.SeedClients(t, pgstore.DefaultTenant, "client-a", "client-b")
	sid := pgstore.ID("session-1")
	otherSid := pgstore.ID("session-2")

	genA, err := oauthdomain.GenerateInitialRefreshToken("client-a", pgstore.ID("user-1"), []string{"openid"}, nil, &sid, nil, time.Now(), entropy.Crypto())
	if err != nil {
		t.Fatal(err)
	}
	genA.Record.TenantID = pgstore.DefaultTenant
	if err := store.Create(ctx, genA.Record); err != nil {
		t.Fatal(err)
	}
	genB, err := oauthdomain.GenerateInitialRefreshToken("client-b", pgstore.ID("user-1"), []string{"openid"}, nil, &sid, nil, time.Now(), entropy.Crypto())
	if err != nil {
		t.Fatal(err)
	}
	genB.Record.TenantID = pgstore.DefaultTenant
	if err := store.Create(ctx, genB.Record); err != nil {
		t.Fatal(err)
	}
	genOther, err := oauthdomain.GenerateInitialRefreshToken("client-a", pgstore.ID("user-2"), []string{"openid"}, nil, &otherSid, nil, time.Now(), entropy.Crypto())
	if err != nil {
		t.Fatal(err)
	}
	genOther.Record.TenantID = pgstore.DefaultTenant
	if err := store.Create(ctx, genOther.Record); err != nil {
		t.Fatal(err)
	}

	if err := RevokeTokensBySid(ctx, RevokeDeps{RefreshStore: store}, sid, time.Now()); err != nil {
		t.Fatal(err)
	}

	recA, err := store.FindByHash(ctx, oauthdomain.HashRefreshToken(genA.Token))
	if err != nil {
		t.Fatal(err)
	}
	if recA == nil || !recA.Revoked {
		t.Fatal("client-a token was not revoked")
	}
	recB, err := store.FindByHash(ctx, oauthdomain.HashRefreshToken(genB.Token))
	if err != nil {
		t.Fatal(err)
	}
	if recB == nil || !recB.Revoked {
		t.Fatal("client-b token was not revoked")
	}
	recOther, err := store.FindByHash(ctx, oauthdomain.HashRefreshToken(genOther.Token))
	if err != nil {
		t.Fatal(err)
	}
	if recOther == nil || recOther.Revoked {
		t.Fatal("token belonging to a different sid must not be revoked")
	}

	// idempotent: 2 回目の呼び出しもエラーなく成功する。
	if err := RevokeTokensBySid(ctx, RevokeDeps{RefreshStore: store}, sid, time.Now()); err != nil {
		t.Fatal(err)
	}
}

func TestRevokeAccessTokenIgnoresOtherClient(t *testing.T) {
	ctx := testing_tenant.Default(context.Background())
	denylist := pgstore.NewAccessTokenDenylist(t)
	err := RevokeToken(ctx, RevokeDeps{
		RefreshStore: pgstore.NewRefreshTokenStore(t),
		Introspector: staticIntrospector{result: &oauthports.IntrospectionResult{
			Active: true, JTI: "jti-1", ClientID: "owner", Exp: time.Now().Add(time.Minute).Unix(),
		}},
		AccessTokenDenylist: denylist,
	}, "attacker", "header.payload.signature", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	revoked, err := denylist.IsRevoked(ctx, "jti-1", time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if revoked {
		t.Fatal("another client's access token was revoked")
	}
}
