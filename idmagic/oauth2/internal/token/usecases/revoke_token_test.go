package usecases

import (
	"context"
	"testing"
	"time"

	pgstore "github.com/ambi/idmagic/idmagic/oauth2/internal/testing_pgstore"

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
