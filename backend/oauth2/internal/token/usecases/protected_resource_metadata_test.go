package usecases

import (
	"context"
	"slices"
	"testing"

	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
)

//spec:covers REQ-OAUTH2-126: scopes_supported は三つの段階のスコープと登録のスコープを重複なく返す。
func TestBuildProtectedResourceMetadata_registeredActive(t *testing.T) {
	rs := &oauthdomain.McpResourceServer{
		TenantID: "tenant-1", ID: "rs-1",
		Resource: "https://mcp.example.com/tools", Name: "Tools",
		Scopes: []string{"docs.read", "docs.write"}, State: oauthdomain.McpResourceServerActive,
	}
	repo := newFakeMcpResourceServerRepo(rs)
	meta, err := BuildProtectedResourceMetadata(context.Background(), repo, "tenant-1", "https://mcp.example.com/tools", "https://idp.example.com")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if meta.Resource != "https://mcp.example.com/tools" {
		t.Fatalf("unexpected resource: %q", meta.Resource)
	}
	if len(meta.AuthorizationServers) != 1 || meta.AuthorizationServers[0] != "https://idp.example.com" {
		t.Fatalf("unexpected authorization_servers: %v", meta.AuthorizationServers)
	}
	if want := []string{"mcp.read", "mcp.write", "mcp.destructive", "docs.read", "docs.write"}; !slices.Equal(meta.ScopesSupported, want) {
		t.Fatalf("scopes_supported = %v, want %v", meta.ScopesSupported, want)
	}
	if len(meta.BearerMethodsSupported) == 0 {
		t.Fatal("expected bearer_methods_supported to be non-empty")
	}
}

func TestBuildProtectedResourceMetadata_unregistered_rejectedAsInvalidTarget(t *testing.T) {
	repo := newFakeMcpResourceServerRepo()
	_, err := BuildProtectedResourceMetadata(context.Background(), repo, "tenant-1", "https://mcp.example.com/unknown", "https://idp.example.com")
	assertOAuthError(t, err, "invalid_target")
}

func TestBuildProtectedResourceMetadata_disabled_rejectedAsInvalidTarget(t *testing.T) {
	rs := &oauthdomain.McpResourceServer{
		TenantID: "tenant-1", ID: "rs-1",
		Resource: "https://mcp.example.com/tools", Name: "Tools",
		Scopes: []string{"docs.read"}, State: oauthdomain.McpResourceServerDisabled,
	}
	repo := newFakeMcpResourceServerRepo(rs)
	_, err := BuildProtectedResourceMetadata(context.Background(), repo, "tenant-1", "https://mcp.example.com/tools", "https://idp.example.com")
	assertOAuthError(t, err, "invalid_target")
}
