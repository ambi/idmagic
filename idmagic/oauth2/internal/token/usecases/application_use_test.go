package usecases

import (
	"context"
	"errors"
	"testing"
	"time"

	appdomain "github.com/ambi/idmagic/idmagic/application/domain"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	pgstore "github.com/ambi/idmagic/idmagic/oauth2/internal/testing_pgstore"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"
)

// fakeApplicationUse は、使用を続けてはならない (クライアント, 利用者) の組だけを拒否する。
// 組を消すことは、アプリケーションを再び有効にするか割り当てを戻すことに当たる。
type fakeApplicationUse struct {
	withdrawn map[[2]string]bool
	err       error
}

func (f *fakeApplicationUse) AllowsContinuedUse(_ context.Context, _ string, bindingType appdomain.ApplicationProtocolType, clientID, sub string) (bool, error) {
	if bindingType != appdomain.ApplicationProtocolOIDC {
		return false, errors.New("unexpected binding type")
	}
	if f.err != nil {
		return false, f.err
	}
	return !f.withdrawn[[2]string{clientID, sub}], nil
}

func (f *fakeApplicationUse) BoundApplicationActive(context.Context, string, appdomain.ApplicationProtocolType, string) (bool, error) {
	return f.err == nil, f.err
}

func (f *fakeApplicationUse) HasApplication(context.Context, string, appdomain.ApplicationProtocolType, string) (bool, error) {
	return f.err == nil, f.err
}

func seedApplicationUseClients(clients *pgstore.OAuth2ClientRepository) {
	for _, c := range []*oauthdomain.OAuth2Client{
		{ClientID: "mcp_client", ClientType: spec.ClientPublic},
		{ClientID: "console", ClientType: spec.ClientPublic, FirstParty: true},
	} {
		clients.Seed(c)
	}
}

//spec:covers REQ-OAUTH2-116: 無効なアプリケーションか割り当てのない利用者のアクセストークンは active=false になり、対象外のクライアントは変わらない
func TestIntrospectToken_ApplicationUseWithdrawn(t *testing.T) {
	ctx := tenantContext()
	now := time.Now().UTC()
	clients := pgstore.NewClientRepository(t)
	seedApplicationUseClients(clients)
	introspector := &fakeIntrospector{}
	apps := &fakeApplicationUse{withdrawn: map[[2]string]bool{
		{"mcp_client", "alice"}:      true,
		{"mcp_client", "mcp_client"}: true,
		{"console", "alice"}:         true,
		{"cimd_client", "alice"}:     true,
	}}
	deps := IntrospectDeps{
		Introspector: introspector, RefreshStore: pgstore.NewRefreshTokenStore(t),
		Clients: clients, Applications: apps,
	}
	cases := []struct {
		name          string
		clientID, sub string
		active        bool
	}{
		{"割り当てを外した利用者", "mcp_client", "alice", false},
		{"割り当てを持つ利用者", "mcp_client", "bob", true},
		{"サブジェクトがクライアント自身 (client_credentials)", "mcp_client", "mcp_client", true},
		{"first-party のクライアント", "console", "alice", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			introspector.result = &oauthports.IntrospectionResult{
				Active: true, ClientID: tc.clientID, Sub: tc.sub, Scope: "mcp:tools",
				Iat: now.Unix(), Exp: now.Add(time.Hour).Unix(),
			}
			resp, err := IntrospectToken(ctx, deps, IntrospectInput{Token: "t", TokenTypeHint: "access_token"}, now)
			if err != nil {
				t.Fatal(err)
			}
			if resp.Active != tc.active {
				t.Fatalf("active=%v, want %v", resp.Active, tc.active)
			}
			if !tc.active {
				assertOnlyInactive(t, resp)
			}
		})
	}

	// 再び有効にすると、同じトークンがまた通る。
	delete(apps.withdrawn, [2]string{"mcp_client", "alice"})
	introspector.result = &oauthports.IntrospectionResult{
		Active: true, ClientID: "mcp_client", Sub: "alice", Iat: now.Unix(), Exp: now.Add(time.Hour).Unix(),
	}
	resp, err := IntrospectToken(ctx, deps, IntrospectInput{Token: "t", TokenTypeHint: "access_token"}, now)
	if err != nil || !resp.Active {
		t.Fatalf("restored token: active=%v err=%v, want active", resp.Active, err)
	}
}

//spec:covers REQ-OAUTH2-116: アプリケーションか割り当てを読めない場合はトークンを有効として返さない
func TestIntrospectToken_ApplicationUseLookupFailureIsNotActive(t *testing.T) {
	now := time.Now().UTC()
	clients := pgstore.NewClientRepository(t)
	seedApplicationUseClients(clients)
	resp, err := IntrospectToken(tenantContext(), IntrospectDeps{
		Introspector: &fakeIntrospector{result: &oauthports.IntrospectionResult{
			Active: true, ClientID: "mcp_client", Sub: "alice", Iat: now.Unix(), Exp: now.Add(time.Hour).Unix(),
		}},
		RefreshStore: pgstore.NewRefreshTokenStore(t),
		Clients:      clients,
		Applications: &fakeApplicationUse{err: errors.New("assignments unavailable")},
	}, IntrospectInput{Token: "t", TokenTypeHint: "access_token"}, now)
	if err == nil && resp.Active {
		t.Fatal("割り当てを読めないトークンを active=true で返した")
	}
}

//spec:covers REQ-OAUTH2-116: 割り当てのない利用者のリフレッシュトークンはイントロスペクションで active=false、リフレッシュで invalid_grant になり、ローテーションも失効もしない
func TestRefreshTokens_ApplicationUseWithdrawn(t *testing.T) {
	ctx := testing_tenant.Default(context.Background())
	now := time.Now().UTC()
	f := newRefreshFixture(t, nil, now, time.Hour)
	apps := &fakeApplicationUse{withdrawn: map[[2]string]bool{{"client", pgstore.ID("user")}: true}}
	f.deps.Applications = apps
	introspect := func() bool {
		t.Helper()
		resp, err := IntrospectToken(ctx, IntrospectDeps{
			Introspector: &fakeIntrospector{}, RefreshStore: f.deps.RefreshStore,
			Clients: f.deps.ClientRepo, Applications: apps,
		}, IntrospectInput{Token: f.token, TokenTypeHint: "refresh_token"}, now)
		if err != nil {
			t.Fatal(err)
		}
		if !resp.Active {
			assertOnlyInactive(t, resp)
		}
		return resp.Active
	}

	if introspect() {
		t.Fatal("割り当てのない利用者のリフレッシュトークンを active=true で返した")
	}
	_, err := RefreshTokens(ctx, f.deps, RefreshInput{ClientID: "client", RefreshToken: f.token}, now)
	if oe, ok := errors.AsType[*OAuthError](err); !ok || oe.Code != "invalid_grant" {
		t.Fatalf("err=%v, want invalid_grant", err)
	}
	rec, err := f.deps.RefreshStore.FindByHash(ctx, oauthdomain.HashRefreshToken(f.token))
	if err != nil {
		t.Fatal(err)
	}
	if rec.Rotated || rec.Revoked {
		t.Fatalf("rejected refresh changed the token: rotated=%v revoked=%v", rec.Rotated, rec.Revoked)
	}

	// 割り当てを戻すと、同じリフレッシュトークンがまた通る。
	delete(apps.withdrawn, [2]string{"client", pgstore.ID("user")})
	if !introspect() {
		t.Fatal("割り当てを戻した後のリフレッシュトークンが active=false のまま")
	}
	if _, err := RefreshTokens(ctx, f.deps, RefreshInput{ClientID: "client", RefreshToken: f.token}, now); err != nil {
		t.Fatalf("refresh after restoring the assignment: %v", err)
	}
}

//spec:covers REQ-OAUTH2-116: アプリケーションか割り当てを読めない場合はリフレッシュを許可しない
func TestRefreshTokens_ApplicationUseLookupFailureRejects(t *testing.T) {
	ctx := testing_tenant.Default(context.Background())
	now := time.Now().UTC()
	f := newRefreshFixture(t, nil, now, time.Hour)
	f.deps.Applications = &fakeApplicationUse{err: errors.New("assignments unavailable")}
	if _, err := RefreshTokens(ctx, f.deps, RefreshInput{ClientID: "client", RefreshToken: f.token}, now); err == nil {
		t.Fatal("割り当てを読めないのにリフレッシュを許可した")
	}
	rec, err := f.deps.RefreshStore.FindByHash(ctx, oauthdomain.HashRefreshToken(f.token))
	if err != nil {
		t.Fatal(err)
	}
	if rec.Rotated || rec.Revoked {
		t.Fatalf("failed lookup changed the token: rotated=%v revoked=%v", rec.Rotated, rec.Revoked)
	}
}
