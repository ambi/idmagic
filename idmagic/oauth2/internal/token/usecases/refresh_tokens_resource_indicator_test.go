package usecases

// refresh token ローテーションを跨いで resource indicator の
// audience 束縛を保持することを検証する。

import (
	"context"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/oauth2/testing_oauth2"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	"github.com/ambi/idmagic/idmagic/idmanagement"
	pgstore "github.com/ambi/idmagic/idmagic/oauth2/internal/testing_pgstore"

	"github.com/ambi/idmagic/idmagic/shared/security/entropy"

	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"
)

func newRefreshFixtureWithResource(t *testing.T, resource *string) refreshFixture {
	t.Helper()
	clientRepo := pgstore.NewClientRepository(t)
	userRepo := idmanagement.NewPostgresModule(pgstore.DB(t)).UserRepo
	refreshStore := pgstore.NewRefreshTokenStore(t)
	issuer := &fakeTokenIssuer{}
	now := time.Now().UTC()

	clientRepo.Seed(&oauthdomain.OAuth2Client{
		ClientID: "client", ClientType: spec.ClientConfidential,
		RedirectURIs:            []string{"https://client.example/cb"},
		GrantTypes:              []spec.GrantType{spec.GrantAuthorizationCode, spec.GrantRefreshToken},
		ResponseTypes:           []spec.ResponseType{spec.ResponseTypeCode},
		TokenEndpointAuthMethod: oauthdomain.AuthMethodClientSecretBasic,
		Scope:                   "openid offline_access",
		FapiProfile:             oauthdomain.FapiNone,
		CreatedAt:               now,
	})
	if err := testing_put.User(context.Background(), userRepo, &userdomain.User{
		TenantID: pgstore.DefaultTenant, ID: pgstore.ID("user"), PreferredUsername: "alice", PasswordHash: "hash",
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}

	gen, err := oauthdomain.GenerateInitialRefreshToken("client", pgstore.ID("user"), []string{"openid", "offline_access"}, nil, nil, resource, now, entropy.Crypto())
	if err != nil {
		t.Fatal(err)
	}
	gen.Record.TenantID = pgstore.DefaultTenant
	if err := refreshStore.Create(testing_tenant.Default(context.Background()), gen.Record); err != nil {
		t.Fatal(err)
	}
	servers := pgstore.NewMcpResourceServerRepository(t)
	if resource != nil {
		servers.Seed(&oauthdomain.McpResourceServer{ID: pgstore.ID("tools"), Resource: *resource, State: oauthdomain.McpResourceServerActive, DPoPRequired: new(false)})
	}

	return refreshFixture{
		deps: RefreshDeps{
			ClientRepo: clientRepo, UserRepo: userRepo,
			RefreshStore: refreshStore, TokenIssuer: issuer,
			McpResourceServerRepo: servers, Narrower: narrowerFor(servers),
		},
		token:  gen.Token,
		record: gen.Record,
	}
}

//spec:covers REQ-OAUTH2-010, REQ-OAUTH2-137: 発行するアクセスと refresh の束縛を分け、拒否した更新をローテーションしない。
func TestRefreshResourceDPoPPolicy(t *testing.T) {
	for _, required := range []bool{true, false} {
		t.Run(map[bool]string{true: "required", false: "bearer"}[required], func(t *testing.T) {
			ctx := testing_tenant.Default(t.Context())
			resource := "https://mcp.example.com/tools"
			f := newRefreshFixtureWithResource(t, &resource)
			server, err := f.deps.McpResourceServerRepo.FindByResource(ctx, f.record.TenantID, resource)
			if err != nil || server == nil {
				t.Fatalf("server=%v err=%v", server, err)
			}
			server.DPoPRequired = &required
			if err := testing_oauth2.PutMcpResourceServer(ctx, f.deps.McpResourceServerRepo, server); err != nil {
				t.Fatal(err)
			}
			in := RefreshInput{ClientID: "client", RefreshToken: f.token}
			if required {
				if out, err := RefreshTokens(ctx, f.deps, in, time.Now().UTC()); err == nil || out != nil {
					t.Fatalf("missing proof: out=%v err=%v", out, err)
				}
			}
			in.ProofJKT = "client-key"
			out, err := RefreshTokens(ctx, f.deps, in, time.Now().UTC())
			if err != nil {
				t.Fatal(err)
			}
			if out.TokenType != map[bool]string{true: "DPoP", false: "Bearer"}[required] {
				t.Fatalf("token=%+v", out)
			}
			in.RefreshToken, in.ProofJKT = out.RefreshToken, ""
			if out, err := RefreshTokens(ctx, f.deps, in, time.Now().UTC()); err == nil || out != nil {
				t.Fatalf("unbound refresh accepted: out=%v err=%v", out, err)
			}
			in.ProofJKT = "other-key"
			if _, err := RefreshTokens(ctx, f.deps, in, time.Now().UTC()); err == nil {
				t.Fatal("another key accepted")
			}
			in.ProofJKT = "client-key"
			if _, err := RefreshTokens(ctx, f.deps, in, time.Now().UTC()); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestRefreshTokens_preservesResourceBindingAcrossRotation(t *testing.T) {
	resource := "https://mcp.example.com/tools"
	f := newRefreshFixtureWithResource(t, &resource)
	now := time.Now().UTC()

	res, err := RefreshTokens(testing_tenant.Default(context.Background()), f.deps, RefreshInput{
		ClientID: "client", RefreshToken: f.token,
	}, now)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.AccessToken == "" || res.RefreshToken == "" {
		t.Fatalf("expected rotated tokens, got %+v", res)
	}

	issuer := f.deps.TokenIssuer.(*fakeTokenIssuer)
	if len(issuer.lastAccessTokenInput.Audiences) != 1 || issuer.lastAccessTokenInput.Audiences[0] != resource {
		t.Fatalf("expected rotated access token audience to stay bound to %q, got %v", resource, issuer.lastAccessTokenInput.Audiences)
	}

	// ローテーション後の RefreshTokenRecord も resource を保持しているはず。
	hash := oauthdomain.HashRefreshToken(res.RefreshToken)
	rotatedRec, err := f.deps.RefreshStore.FindByHash(testing_tenant.Default(context.Background()), hash)
	if err != nil || rotatedRec == nil {
		t.Fatalf("expected rotated refresh token record to be findable: %v", err)
	}
	if rotatedRec.Resource == nil || *rotatedRec.Resource != resource {
		t.Fatalf("expected rotated refresh token record to carry resource, got %v", rotatedRec.Resource)
	}
}

func TestRefreshTokens_noResourceBound_unaffected(t *testing.T) {
	f := newRefreshFixtureWithResource(t, nil)
	now := time.Now().UTC()

	res, err := RefreshTokens(testing_tenant.Default(context.Background()), f.deps, RefreshInput{
		ClientID: "client", RefreshToken: f.token,
	}, now)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	issuer := f.deps.TokenIssuer.(*fakeTokenIssuer)
	if len(issuer.lastAccessTokenInput.Audiences) != 0 {
		t.Fatalf("expected no explicit audience binding, got %v", issuer.lastAccessTokenInput.Audiences)
	}
	if res.AccessToken == "" {
		t.Fatal("access token missing")
	}
}
