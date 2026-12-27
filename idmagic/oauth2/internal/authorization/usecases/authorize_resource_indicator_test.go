package usecases

import (
	"context"
	"testing"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	pgstore "github.com/ambi/idmagic/idmagic/oauth2/internal/testing_pgstore"
	"github.com/ambi/idmagic/idmagic/shared/kernel"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"
)

func authorizeDepsWithResourceServer(t *testing.T, servers ...*oauthdomain.McpResourceServer) AuthorizeDeps {
	t.Helper()
	deps := newAuthorizeDeps(t, false)
	deps.McpResourceServerRepo = newFakeMcpResourceServerRepo(servers...)
	return deps
}

func TestAuthorize_noResource_unaffected(t *testing.T) {
	in := validAuthorizeInput()
	out, err := Authorize(testing_tenant.Default(context.Background()), authorizeDepsWithResourceServer(t), in)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if out.Request.Resource != nil {
		t.Fatalf("expected nil Resource when not requested, got %v", *out.Request.Resource)
	}
}

func TestAuthorize_registeredActiveResource_boundOnRequest(t *testing.T) {
	rs := &oauthdomain.McpResourceServer{
		TenantID: kernel.DefaultTenantID, ID: pgstore.ID("rs-1"),
		Resource: "https://mcp.example.com/tools", Name: "Tools",
		Scopes: []string{"openid"}, State: oauthdomain.McpResourceServerActive,
	}
	in := validAuthorizeInput()
	in.Resource = []string{"https://mcp.example.com/tools"}
	out, err := Authorize(testing_tenant.Default(context.Background()), authorizeDepsWithResourceServer(t, rs), in)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if out.Request.Resource == nil || *out.Request.Resource != "https://mcp.example.com/tools" {
		t.Fatalf("expected Resource to be bound, got %v", out.Request.Resource)
	}
}

//spec:covers RFC8707-ALL-PATHS: 認可の経路で、未登録の resource を fail-closed で拒否する。
func TestAuthorize_unregisteredResource_rejectedFailClosed(t *testing.T) {
	in := validAuthorizeInput()
	in.Resource = []string{"https://mcp.example.com/unknown"}
	_, err := Authorize(testing_tenant.Default(context.Background()), authorizeDepsWithResourceServer(t), in)
	assertOAuthError(t, err, "invalid_target")
}

func TestAuthorize_multipleResources_rejectedFailClosed(t *testing.T) {
	in := validAuthorizeInput()
	in.Resource = []string{"https://mcp.example.com/a", "https://mcp.example.com/b"}
	_, err := Authorize(testing_tenant.Default(context.Background()), authorizeDepsWithResourceServer(t), in)
	assertOAuthError(t, err, "invalid_target")
}
