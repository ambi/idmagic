package tokens_jose

import (
	"context"
	"testing"

	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	oauthports "github.com/ambi/idmagic/backend/oauth2/ports"
	"github.com/ambi/idmagic/backend/shared/spec"
	"github.com/ambi/idmagic/backend/signingkeys/testing_keys"
	"github.com/ambi/idmagic/backend/tenancy/testing_tenant"
)

//spec:covers REQ-OAUTH2-124: 割当に絞っていない段階のスコープを持つアクセストークンは署名しない。
func TestSignAccessTokenRefusesTierScopesThatWereNotNarrowed(t *testing.T) {
	ks, err := testing_keys.NewDefaultTenantKeyStore()
	if err != nil {
		t.Fatal(err)
	}
	signer := NewJWTSigner("https://idp.test", ks)
	ctx := testing_tenant.Default(context.Background())
	in := oauthports.AccessTokenInput{
		Client: &oauthdomain.OAuth2Client{ClientID: "client-1"}, Sub: "user-1",
		Scopes: []string{"files.read", spec.ScopeMcpWrite}, Audiences: []string{"https://mcp.example.com/mcp"},
	}
	if _, _, err := signer.SignAccessToken(ctx, in); err == nil {
		t.Fatal("signed tier scopes that were not narrowed")
	}
	in.TierScopesNarrowed = true
	token, _, err := signer.SignAccessToken(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	if claims := idTokenClaims(t, token); claims["scope"] != "files.read mcp.write" {
		t.Fatalf("scope = %v", claims["scope"])
	}
	in.Scopes, in.TierScopesNarrowed = []string{"files.read"}, false
	if _, _, err := signer.SignAccessToken(ctx, in); err != nil {
		t.Fatalf("a token without tier scopes was refused: %v", err)
	}
}
