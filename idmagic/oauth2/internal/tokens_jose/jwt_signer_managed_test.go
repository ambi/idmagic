package tokens_jose

import (
	"context"
	"testing"
	"time"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	"github.com/ambi/idmagic/idmagic/signingkeys/testing_keys"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"
)

func TestManagedAccessTokenUsesRFC9068ProfileAndExplicitExpiry(t *testing.T) {
	ks, err := testing_keys.NewDefaultTenantKeyStore(t, rows.Isolated(t))
	if err != nil {
		t.Fatal(err)
	}
	signer := NewJWTSigner("https://idp.test", ks)
	exp := time.Now().Add(24 * time.Hour).Unix()
	token, jti, err := signer.SignAccessToken(testing_tenant.Default(context.Background()), oauthports.AccessTokenInput{
		Client: &oauthdomain.OAuth2Client{ClientID: "idmagic-api-token"}, Sub: "user-1", Scopes: []string{"account:read"},
		Audiences: []string{"https://idp.test/realms/acme"}, ExpiresAt: exp, Managed: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	claims := idTokenClaims(t, token)
	if claims["token_use"] != "managed_api_token" || claims["client_id"] != "idmagic-api-token" || claims["jti"] != jti {
		t.Fatalf("claims=%+v", claims)
	}
	if int64(claims["exp"].(float64)) != exp {
		t.Fatalf("exp=%v", claims["exp"])
	}
	result, err := signer.IntrospectAccessToken(testing_tenant.Default(context.Background()), token)
	if err != nil || !result.Active || !result.Managed || result.Sub != "user-1" {
		t.Fatalf("result=%+v err=%v", result, err)
	}
}
