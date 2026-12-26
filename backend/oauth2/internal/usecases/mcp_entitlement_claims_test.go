package usecases

import (
	"context"
	"errors"
	"testing"

	userdomain "github.com/ambi/idmagic/backend/idmanagement/user/domain"
	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	oauthports "github.com/ambi/idmagic/backend/oauth2/ports"
)

type entitlementServerReader struct {
	oauthports.McpResourceServerRepository
	err error
}

func (r entitlementServerReader) FindByID(context.Context, string, string) (*oauthdomain.McpResourceServer, error) {
	return docsServer("docs.read"), r.err
}

type entitlementSigningRecorder struct {
	oauthports.TokenIssuer
	called bool
}

func (s *entitlementSigningRecorder) SignIDToken(context.Context, oauthports.IDTokenInput) (string, error) {
	s.called = true
	return "signed", nil
}

//spec:covers REQ-OAUTH2-138: 接続先か割当を読み取れない場合には ID トークンを署名しない。
func TestMCPEntitlementIssuerRefusesUnavailableAssignments(t *testing.T) {
	failure := errors.New("storage unavailable")
	for _, narrower := range []ScopeNarrower{
		{Servers: entitlementServerReader{err: failure}, Relations: &assignedRelations{}},
		{Servers: entitlementServerReader{}, Relations: &assignedRelations{err: failure}},
	} {
		signer := &entitlementSigningRecorder{}
		issuer := IssuerWithMcpEntitlements(signer, narrower)
		_, err := issuer.SignIDToken(narrowContext(), oauthports.IDTokenInput{
			Client: &oauthdomain.OAuth2Client{TenantID: "t1", McpEntitlementResourceIDs: []string{"srv"}},
			User:   &userdomain.User{TenantID: "t1", ID: "u1"},
		})
		if !errors.Is(err, ErrAssignmentsUnavailable) || signer.called {
			t.Fatalf("error=%v, signed=%v", err, signer.called)
		}
	}
}
