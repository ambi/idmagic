package usecases

import (
	"context"
	"errors"
	"maps"
	"slices"
	"testing"
	"time"

	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	oauthports "github.com/ambi/idmagic/backend/oauth2/ports"
	"github.com/ambi/idmagic/backend/shared/spec"
)

type fakeMcpResourceServerRepo struct {
	byResource map[string]*oauthdomain.McpResourceServer
}

func newFakeMcpResourceServerRepo(servers ...*oauthdomain.McpResourceServer) *fakeMcpResourceServerRepo {
	r := &fakeMcpResourceServerRepo{byResource: map[string]*oauthdomain.McpResourceServer{}}
	for _, s := range servers {
		r.byResource[s.TenantID+"|"+s.Resource] = s
	}
	return r
}

func (r *fakeMcpResourceServerRepo) ListAll(context.Context, string) ([]*oauthdomain.McpResourceServer, error) {
	return slices.Collect(maps.Values(r.byResource)), nil
}

func (r *fakeMcpResourceServerRepo) FindByID(context.Context, string, string) (*oauthdomain.McpResourceServer, error) {
	return nil, nil //nolint:nilnil // unused by ResolveResourceIndicator tests
}

func (r *fakeMcpResourceServerRepo) FindByResource(_ context.Context, tenantID, resource string) (*oauthdomain.McpResourceServer, error) {
	return r.byResource[tenantID+"|"+resource], nil
}

func (r *fakeMcpResourceServerRepo) FindByClientID(context.Context, string, string) (*oauthdomain.McpResourceServer, error) {
	return nil, nil //nolint:nilnil // 束縛のない登録を表す。
}

func (r *fakeMcpResourceServerRepo) Save(context.Context, *oauthdomain.McpResourceServer) error {
	return nil
}

func (r *fakeMcpResourceServerRepo) Delete(context.Context, string, string) error { return nil }
func (r *fakeMcpResourceServerRepo) SaveIfUnchanged(context.Context, *oauthdomain.McpResourceServer, time.Time) (bool, error) {
	return false, nil
}

var _ oauthports.McpResourceServerRepository = (*fakeMcpResourceServerRepo)(nil)

//spec:covers REQ-OAUTH2-010, REQ-OAUTH2-137: 未指定、DPoP 不要、クライアントの必須設定と mTLS の組み合わせを検証する。
func TestResourceAccessTokenConstraint(t *testing.T) {
	dpop := &oauthdomain.SenderConstraint{Type: spec.SenderConstraintDPoP, JKT: "key"}
	mtls := &oauthdomain.SenderConstraint{Type: spec.SenderConstraintMTLS, X5TS256: "cert"}
	for _, tc := range []struct {
		name        string
		server      *oauthdomain.McpResourceServer
		client      *oauthdomain.OAuth2Client
		proof, want *oauthdomain.SenderConstraint
		reject      bool
	}{
		{name: "接続先なしの DPoP は維持", proof: dpop, want: dpop},
		{name: "未指定の接続先は証明が必須", server: &oauthdomain.McpResourceServer{}, reject: true},
		{name: "未指定の接続先に DPoP", server: &oauthdomain.McpResourceServer{}, proof: dpop, want: dpop},
		{name: "未指定の接続先に mTLS", server: &oauthdomain.McpResourceServer{}, proof: mtls, want: mtls},
		{name: "不要なら証明なしで Bearer", server: &oauthdomain.McpResourceServer{DPoPRequired: new(false)}},
		{name: "不要なら DPoP の証明を受けても Bearer", server: &oauthdomain.McpResourceServer{DPoPRequired: new(false)}, proof: dpop},
		{name: "不要でも mTLS は維持", server: &oauthdomain.McpResourceServer{DPoPRequired: new(false)}, proof: mtls, want: mtls},
		{name: "クライアントの DPoP 必須は解除しない", server: &oauthdomain.McpResourceServer{DPoPRequired: new(false)}, client: &oauthdomain.OAuth2Client{DpopBoundAccessTokens: true}, proof: dpop, reject: true},
		{name: "FAPI の必須制約は解除しない", server: &oauthdomain.McpResourceServer{DPoPRequired: new(false)}, client: &oauthdomain.OAuth2Client{FapiProfile: oauthdomain.FapiSecurityProfileV2}, proof: dpop, reject: true},
		{name: "mTLS でもクライアントの DPoP 必須は解除しない", server: &oauthdomain.McpResourceServer{DPoPRequired: new(false)}, client: &oauthdomain.OAuth2Client{DpopBoundAccessTokens: true}, proof: mtls, reject: true},
		{name: "必須の接続先でもクライアントの DPoP は mTLS で置き換えない", server: &oauthdomain.McpResourceServer{}, client: &oauthdomain.OAuth2Client{DpopBoundAccessTokens: true}, proof: mtls, reject: true},
		{name: "FAPI の mTLS は維持", server: &oauthdomain.McpResourceServer{DPoPRequired: new(false)}, client: &oauthdomain.OAuth2Client{FapiProfile: oauthdomain.FapiSecurityProfileV2}, proof: mtls, want: mtls},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ResourceAccessTokenConstraint(tc.server, tc.client, tc.proof)
			if (err != nil) != tc.reject || got != tc.want {
				t.Fatalf("constraint=%+v err=%v", got, err)
			}
		})
	}
}

func TestResolveResourceIndicator_noResourceRequested_returnsNilNil(t *testing.T) {
	repo := newFakeMcpResourceServerRepo()
	got, err := ResolveResourceIndicator(context.Background(), repo, "tenant-1", nil, nil)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if got != nil {
		t.Fatalf("expected nil McpResourceServer when no resource requested, got %+v", got)
	}
}

func TestResolveResourceIndicator_multipleResources_rejectedAsInvalidTarget(t *testing.T) {
	repo := newFakeMcpResourceServerRepo()
	_, err := ResolveResourceIndicator(context.Background(), repo, "tenant-1",
		[]string{"https://mcp.example.com/a", "https://mcp.example.com/b"}, nil)
	assertOAuthError(t, err, "invalid_target")
}

func TestResolveResourceIndicator_unregisteredResource_rejectedAsInvalidTarget(t *testing.T) {
	repo := newFakeMcpResourceServerRepo()
	_, err := ResolveResourceIndicator(context.Background(), repo, "tenant-1",
		[]string{"https://mcp.example.com/unknown"}, nil)
	assertOAuthError(t, err, "invalid_target")
}

func TestResolveResourceIndicator_disabledResource_rejectedAsInvalidTarget(t *testing.T) {
	repo := newFakeMcpResourceServerRepo(&oauthdomain.McpResourceServer{
		TenantID: "tenant-1", ID: "rs-1",
		Resource: "https://mcp.example.com/tools", Name: "Tools",
		Scopes: []string{"docs.read"}, State: oauthdomain.McpResourceServerDisabled,
	})
	_, err := ResolveResourceIndicator(context.Background(), repo, "tenant-1",
		[]string{"https://mcp.example.com/tools"}, nil)
	assertOAuthError(t, err, "invalid_target")
}

func TestResolveResourceIndicator_registeredActive_returnsResourceServer(t *testing.T) {
	rs := &oauthdomain.McpResourceServer{
		TenantID: "tenant-1", ID: "rs-1",
		Resource: "https://mcp.example.com/tools", Name: "Tools",
		Scopes: []string{"docs.read", "docs.write"}, State: oauthdomain.McpResourceServerActive,
	}
	repo := newFakeMcpResourceServerRepo(rs)
	got, err := ResolveResourceIndicator(context.Background(), repo, "tenant-1",
		[]string{"https://mcp.example.com/tools"}, []string{"docs.read"})
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if got == nil || got.ID != "rs-1" {
		t.Fatalf("expected rs-1 to be resolved, got %+v", got)
	}
}

func TestResolveResourceIndicator_scopeExceedsResourceAllowlist_rejectedAsInvalidScope(t *testing.T) {
	rs := &oauthdomain.McpResourceServer{
		TenantID: "tenant-1", ID: "rs-1",
		Resource: "https://mcp.example.com/tools", Name: "Tools",
		Scopes: []string{"docs.read"}, State: oauthdomain.McpResourceServerActive,
	}
	repo := newFakeMcpResourceServerRepo(rs)
	_, err := ResolveResourceIndicator(context.Background(), repo, "tenant-1",
		[]string{"https://mcp.example.com/tools"}, []string{"docs.read", "mcp.admin"})
	assertOAuthError(t, err, "invalid_scope")
}

func TestResolveResourceIndicator_crossTenantResource_rejectedAsInvalidTarget(t *testing.T) {
	rs := &oauthdomain.McpResourceServer{
		TenantID: "tenant-other", ID: "rs-1",
		Resource: "https://mcp.example.com/tools", Name: "Tools",
		Scopes: []string{"docs.read"}, State: oauthdomain.McpResourceServerActive,
	}
	repo := newFakeMcpResourceServerRepo(rs)
	_, err := ResolveResourceIndicator(context.Background(), repo, "tenant-1",
		[]string{"https://mcp.example.com/tools"}, nil)
	assertOAuthError(t, err, "invalid_target")
}

func assertOAuthError(t *testing.T, err error, wantCode string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected an OAuthError with code %q, got nil", wantCode)
	}
	oe, ok := errors.AsType[*OAuthError](err)
	if !ok {
		t.Fatalf("expected *OAuthError, got %T: %v", err, err)
	}
	if oe.Code != wantCode {
		t.Fatalf("expected code %q, got %q", wantCode, oe.Code)
	}
}
