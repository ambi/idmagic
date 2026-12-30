package usecases

import (
	"context"
	"testing"

	"github.com/ambi/idmagic/idmagic/oauth2/testing_oauth2"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"
)

//spec:covers REQ-OAUTH2-010, REQ-OAUTH2-137: 接続先の設定でアクセストークンだけを束縛し、証明不足で認可コードを消費しない。
func TestExchangeCodeResourceDPoPPolicy(t *testing.T) {
	for _, required := range []bool{true, false} {
		t.Run(map[bool]string{true: "required", false: "bearer"}[required], func(t *testing.T) {
			ctx := testing_tenant.Default(context.Background())
			f := newExchangeFixture(t, []string{"openid", "offline_access"})
			resource := "https://mcp.example.com/tools"
			f.code.Resource = &resource
			if err := f.replaceCode(ctx, f.code); err != nil {
				t.Fatal(err)
			}
			server, err := f.deps.McpResourceServerRepo.FindByResource(ctx, f.code.TenantID, resource)
			if err != nil || server == nil {
				t.Fatalf("server = %v, %v", server, err)
			}
			server.DPoPRequired = &required
			if err := testing_oauth2.PutMcpResourceServer(ctx, f.deps.McpResourceServerRepo, server); err != nil {
				t.Fatal(err)
			}
			in := exchangeInput("verifier-of-sufficient-length-ABCDEFGHIJKLMNOPQRSTUVWXYZ")
			if required {
				if out, err := ExchangeCodeForToken(ctx, f.deps, in); err == nil || out != nil {
					t.Fatalf("missing proof issued tokens: %v, %v", out, err)
				}
				if f.issuer.lastAccessTokenInput.Client != nil || len(*f.events) != 0 {
					t.Fatal("missing proof caused issuance")
				}
			}
			in.DpopJKT = "client-key"
			out, err := ExchangeCodeForToken(ctx, f.deps, in)
			if err != nil {
				t.Fatal(err)
			}
			want := map[bool]string{true: "DPoP", false: "Bearer"}[required]
			if out.TokenType != want || (f.issuer.lastAccessTokenInput.SenderConstraint != nil) != required {
				t.Fatalf("token = %s constraint=%+v", out.TokenType, f.issuer.lastAccessTokenInput.SenderConstraint)
			}
			record, err := f.refreshStore.FindByHash(ctx, oauthdomain.HashRefreshToken(out.RefreshToken))
			if err != nil || record == nil || record.SenderConstraint == nil || record.SenderConstraint.JKT != "client-key" {
				t.Fatalf("refresh binding = %+v, %v", record, err)
			}
		})
	}
}

func TestExchangeCodeForToken_noResourceBound_audienceUnaffected(t *testing.T) {
	f := newExchangeFixture(t, []string{"openid"})
	out, err := ExchangeCodeForToken(testing_tenant.Default(context.Background()), f.deps,
		exchangeInput("verifier-of-sufficient-length-ABCDEFGHIJKLMNOPQRSTUVWXYZ"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out.AccessToken == "" {
		t.Fatal("access token missing")
	}
	if len(f.issuer.lastAccessTokenInput.Audiences) != 0 {
		t.Fatalf("expected no explicit audience binding, got %v", f.issuer.lastAccessTokenInput.Audiences)
	}
}

func TestExchangeCodeForToken_resourceBoundAtAuthorize_audienceBoundAtRedemption(t *testing.T) {
	f := newExchangeFixture(t, []string{"openid"})
	resource := "https://mcp.example.com/tools"
	f.code.Resource = &resource
	if err := f.replaceCode(testing_tenant.Default(context.Background()), f.code); err != nil {
		t.Fatal(err)
	}

	var emitted []spec.DomainEvent
	f.deps.Emit = func(e spec.DomainEvent) { emitted = append(emitted, e) }

	out, err := ExchangeCodeForToken(testing_tenant.Default(context.Background()), f.deps,
		exchangeInput("verifier-of-sufficient-length-ABCDEFGHIJKLMNOPQRSTUVWXYZ"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out.AccessToken == "" {
		t.Fatal("access token missing")
	}
	if len(f.issuer.lastAccessTokenInput.Audiences) != 1 || f.issuer.lastAccessTokenInput.Audiences[0] != resource {
		t.Fatalf("expected audience to be bound to %q, got %v", resource, f.issuer.lastAccessTokenInput.Audiences)
	}

	found := false
	for _, e := range emitted {
		if e.EventType() == "ResourceScopedTokenIssued" {
			found = true
		}
	}
	if !found {
		t.Fatal("expected ResourceScopedTokenIssued to be emitted")
	}
}

//spec:covers RFC8707-ALL-PATHS: 認可コードの交換の経路で、認可時に束縛した対象と異なる resource を invalid_target で拒否する。
func TestExchangeCodeForToken_tokenRequestResourceMismatch_rejectedAsInvalidTarget(t *testing.T) {
	f := newExchangeFixture(t, []string{"openid"})
	resource := "https://mcp.example.com/tools"
	f.code.Resource = &resource
	if err := f.replaceCode(testing_tenant.Default(context.Background()), f.code); err != nil {
		t.Fatal(err)
	}

	in := exchangeInput("verifier-of-sufficient-length-ABCDEFGHIJKLMNOPQRSTUVWXYZ")
	in.Resource = []string{"https://mcp.example.com/different"}
	_, err := ExchangeCodeForToken(testing_tenant.Default(context.Background()), f.deps, in)
	assertOAuthError(t, err, "invalid_target")
}

func TestExchangeCodeForToken_tokenRequestResourceWithoutAuthorizeBinding_rejectedAsInvalidTarget(t *testing.T) {
	f := newExchangeFixture(t, []string{"openid"})
	// f.code.Resource は nil (authorize 時に resource 指定なし)。
	in := exchangeInput("verifier-of-sufficient-length-ABCDEFGHIJKLMNOPQRSTUVWXYZ")
	in.Resource = []string{"https://mcp.example.com/tools"}
	_, err := ExchangeCodeForToken(testing_tenant.Default(context.Background()), f.deps, in)
	assertOAuthError(t, err, "invalid_target")
}

// authorize 時に束縛された resource は発行される RefreshTokenRecord にも
// 伝播し、後続のローテーションで audience 限定を保持できるようにする。
func TestExchangeCodeForToken_resourceBoundAtAuthorize_propagatesToRefreshTokenRecord(t *testing.T) {
	f := newExchangeFixture(t, []string{"openid", "offline_access"})
	resource := "https://mcp.example.com/tools"
	f.code.Resource = &resource
	if err := f.replaceCode(testing_tenant.Default(context.Background()), f.code); err != nil {
		t.Fatal(err)
	}
	out, err := ExchangeCodeForToken(testing_tenant.Default(context.Background()), f.deps,
		exchangeInput("verifier-of-sufficient-length-ABCDEFGHIJKLMNOPQRSTUVWXYZ"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out.RefreshToken == "" {
		t.Fatal("refresh token missing")
	}
	hash := oauthdomain.HashRefreshToken(out.RefreshToken)
	rec, err := f.refreshStore.FindByHash(testing_tenant.Default(context.Background()), hash)
	if err != nil || rec == nil {
		t.Fatalf("expected refresh token record to be findable: %v", err)
	}
	if rec.Resource == nil || *rec.Resource != resource {
		t.Fatalf("expected refresh token record to carry resource, got %v", rec.Resource)
	}
}

func TestExchangeCodeForToken_tokenRequestResourceMatching_accepted(t *testing.T) {
	f := newExchangeFixture(t, []string{"openid"})
	resource := "https://mcp.example.com/tools"
	f.code.Resource = &resource
	if err := f.replaceCode(testing_tenant.Default(context.Background()), f.code); err != nil {
		t.Fatal(err)
	}
	in := exchangeInput("verifier-of-sufficient-length-ABCDEFGHIJKLMNOPQRSTUVWXYZ")
	in.Resource = []string{resource}
	out, err := ExchangeCodeForToken(testing_tenant.Default(context.Background()), f.deps, in)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out.AccessToken == "" {
		t.Fatal("access token missing")
	}
}
