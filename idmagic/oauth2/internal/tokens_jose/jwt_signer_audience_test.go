package tokens_jose

import (
	"context"
	"testing"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	"github.com/ambi/idmagic/idmagic/signingkeys/testing_keys"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"

	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

// resource を指定しない発行は、scope からデフォルトの資源を推定して aud に入れる (RFC 9068 §3)。
// レルムの IdMagic API の識別子は iss と同じレルムの発行者識別子なので、署名器のデフォルト値
// ではなくテナント文脈の発行者識別子が aud に入ることを読む。
//
//spec:covers REQ-OAUTH2-001, RFC9068-DEFAULT-AUDIENCE: resource を指定しない発行では、account または SSF のスコープを含めば aud がテナント文脈の発行者識別子に、含まなければ client_id になり、resource の指定は推定より優先する。
func TestAccessTokenWithoutResourceInfersAudienceFromScope(t *testing.T) {
	ks, err := testing_keys.NewDefaultTenantKeyStore(t, rows.Isolated(t), rows.ID("acme"))
	if err != nil {
		t.Fatal(err)
	}
	signer := NewJWTSigner("https://idp.test", ks)
	const realmAPI = "https://idp.test/realms/acme"
	ctx := tenantports.WithTenant(context.Background(), &tenancydomain.Tenant{ID: rows.ID("acme")}, realmAPI, "/realms/acme")

	for _, tc := range []struct {
		name      string
		scopes    []string
		audiences []string
		want      any
	}{
		{name: "account スコープはレルムの IdMagic API", scopes: []string{"openid", "account:read"}, want: realmAPI},
		{name: "細かい account スコープも同じ", scopes: []string{"account:mfa:write"}, want: realmAPI},
		{name: "SSF のスコープもレルムの IdMagic API", scopes: []string{"ssf.manage"}, want: realmAPI},
		{name: "account スコープが無ければ client_id", scopes: []string{"openid", "idmagic.account"}, want: "c1"},
		{name: "resource の指定は推定より優先する", scopes: []string{"account:read"}, audiences: []string{"https://mcp.example"}, want: "https://mcp.example"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			token, _, err := signer.SignAccessToken(ctx, oauthports.AccessTokenInput{
				Client: &oauthdomain.OAuth2Client{ClientID: "c1"}, Sub: "user-1",
				Scopes: tc.scopes, Audiences: tc.audiences, ScopesNarrowed: true,
			})
			if err != nil {
				t.Fatal(err)
			}
			if got := idTokenClaims(t, token)["aud"]; got != tc.want {
				t.Fatalf("aud=%#v, want %#v", got, tc.want)
			}
		})
	}
}
