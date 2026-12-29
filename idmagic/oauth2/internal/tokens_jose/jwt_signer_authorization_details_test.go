package tokens_jose

import (
	"context"
	"testing"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	"github.com/ambi/idmagic/idmagic/signingkeys/testing_keys"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"

	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
)

func TestSignAccessTokenIncludesAuthorizationDetails(t *testing.T) {
	ks, err := testing_keys.NewDefaultTenantKeyStore(t, rows.Isolated(t))
	if err != nil {
		t.Fatal(err)
	}
	signer := NewJWTSigner("https://idp.test", ks)

	token, _, err := signer.SignAccessToken(testing_tenant.Default(context.Background()), oauthports.AccessTokenInput{
		Client: &oauthdomain.OAuth2Client{ClientID: "c1"}, Sub: "user-1", Scopes: []string{"openid"},
		AuthorizationDetails: []spec.AuthorizationDetail{
			{Type: "payment_initiation", Actions: []string{"initiate"}, Fields: map[string]any{"instructedAmount": float64(100)}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	claims := idTokenClaims(t, token)
	details, ok := claims["authorization_details"].([]any)
	if !ok || len(details) != 1 {
		t.Fatalf("authorization_details claim missing or malformed: %#v", claims["authorization_details"])
	}
	first, _ := details[0].(map[string]any)
	if first["type"] != "payment_initiation" {
		t.Fatalf("unexpected detail type: %#v", first)
	}
}

func TestSignAccessTokenOmitsAuthorizationDetailsWhenAbsent(t *testing.T) {
	ks, err := testing_keys.NewDefaultTenantKeyStore(t, rows.Isolated(t))
	if err != nil {
		t.Fatal(err)
	}
	signer := NewJWTSigner("https://idp.test", ks)
	token, _, err := signer.SignAccessToken(testing_tenant.Default(context.Background()), oauthports.AccessTokenInput{
		Client: &oauthdomain.OAuth2Client{ClientID: "c1"}, Sub: "user-1", Scopes: []string{"openid"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, present := idTokenClaims(t, token)["authorization_details"]; present {
		t.Fatal("authorization_details claim must be omitted when no details are bound")
	}
}
