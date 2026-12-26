package usecases

import (
	"testing"
	"time"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	oauth2memory "github.com/ambi/idmagic/idmagic/oauth2/internal/db_memory"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

func parDepsWithResourceServer(servers ...*oauthdomain.McpResourceServer) (PARDeps, *oauth2memory.OAuth2ClientRepository) {
	clientRepo := oauth2memory.NewClientRepository()
	deps := PARDeps{
		ClientRepo:            clientRepo,
		Store:                 oauth2memory.NewPARStore(),
		AuthzDetailTypeRepo:   oauth2memory.NewAuthorizationDetailTypeRepository(),
		McpResourceServerRepo: newFakeMcpResourceServerRepo(servers...),
	}
	return deps, clientRepo
}

//spec:covers RFC8707-ALL-PATHS: PAR の経路で、未登録の resource を fail-closed で拒否する。
func TestPushAuthorizationRequest_unregisteredResource_rejectedFailClosed(t *testing.T) {
	ctx := tenantContext()
	deps, clientRepo := parDepsWithResourceServer()
	clientRepo.Seed(&oauthdomain.OAuth2Client{
		TenantID: tenancydomain.DefaultTenantID, ClientID: "client-1",
		RedirectURIs: []string{"https://example.com/cb"},
		GrantTypes:   []spec.GrantType{spec.GrantAuthorizationCode},
	})

	_, err := PushAuthorizationRequest(ctx, deps, PARInput{
		ClientID:   "client-1",
		Parameters: map[string]string{"response_type": "code"},
		Resource:   []string{"https://mcp.example.com/unknown"},
	}, time.Now().UTC())
	assertOAuthError(t, err, "invalid_target")
}

func TestPushAuthorizationRequest_registeredResource_accepted(t *testing.T) {
	ctx := tenantContext()
	rs := &oauthdomain.McpResourceServer{
		TenantID: tenancydomain.DefaultTenantID, ID: "rs-1",
		Resource: "https://mcp.example.com/tools", Name: "Tools",
		Scopes: []string{"docs.read"}, State: oauthdomain.McpResourceServerActive,
	}
	deps, clientRepo := parDepsWithResourceServer(rs)
	clientRepo.Seed(&oauthdomain.OAuth2Client{
		TenantID: tenancydomain.DefaultTenantID, ClientID: "client-1",
		RedirectURIs: []string{"https://example.com/cb"},
		GrantTypes:   []spec.GrantType{spec.GrantAuthorizationCode},
	})

	res, err := PushAuthorizationRequest(ctx, deps, PARInput{
		ClientID:   "client-1",
		Parameters: map[string]string{"response_type": "code", "scope": "docs.read"},
		Resource:   []string{"https://mcp.example.com/tools"},
	}, time.Now().UTC())
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if res.RequestURI == "" {
		t.Fatal("expected request_uri to be issued")
	}
}
