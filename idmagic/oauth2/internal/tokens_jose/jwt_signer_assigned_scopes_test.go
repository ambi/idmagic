package tokens_jose

import (
	"context"
	"testing"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	"github.com/ambi/idmagic/idmagic/signingkeys/testing_keys"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"
)

//spec:covers REQ-OAUTH2-124: 接続先宛てのアクセストークンは、スコープを割当に絞っていなければ署名しない。
func TestSignAccessTokenRefusesResourceTokensThatWereNotNarrowed(t *testing.T) {
	ks, err := testing_keys.NewDefaultTenantKeyStore(t, rows.Isolated(t))
	if err != nil {
		t.Fatal(err)
	}
	signer := NewJWTSigner("https://idp.test", ks)
	ctx := testing_tenant.Default(context.Background())
	in := oauthports.AccessTokenInput{
		Client: &oauthdomain.OAuth2Client{ClientID: "client-1"}, Sub: "user-1",
		Scopes: []string{"docs.read"}, Audiences: []string{"https://mcp.example.com/mcp"},
	}
	if _, _, err := signer.SignAccessToken(ctx, in); err == nil {
		t.Fatal("signed a resource token whose scopes were not narrowed")
	}
	withoutScopes := in
	withoutScopes.Scopes = nil
	if _, _, err := signer.SignAccessToken(ctx, withoutScopes); err == nil {
		t.Fatal("signed a resource token without checking the assignment")
	}
	in.ScopesNarrowed = true
	token, _, err := signer.SignAccessToken(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	if claims := idTokenClaims(t, token); claims["scope"] != "docs.read" {
		t.Fatalf("scope = %v", claims["scope"])
	}
	in.Audiences, in.ScopesNarrowed = nil, false
	if _, _, err := signer.SignAccessToken(ctx, in); err != nil {
		t.Fatalf("a token without a resource was refused: %v", err)
	}
}
