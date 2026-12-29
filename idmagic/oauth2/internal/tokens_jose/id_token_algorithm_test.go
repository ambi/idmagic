package tokens_jose

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
	"time"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	jose "github.com/ambi/idmagic/idmagic/shared/security/tokens_jose"
	signingdomain "github.com/ambi/idmagic/idmagic/signingkeys/domain"
	signingports "github.com/ambi/idmagic/idmagic/signingkeys/ports"
	"github.com/ambi/idmagic/idmagic/signingkeys/testing_keys"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"
)

//spec:covers REQ-OAUTH2-104, REQ-SIGNINGKEYS-015: 発行時にもプロファイルを強制し、RS256 の ID トークンを hint と交換だけが受け入れ、用途や方式の異なる鍵では検証しないこと。
func TestIDTokenAlgorithmsAreBoundToClientProfileAndKeyUsage(t *testing.T) {
	store, err := testing_keys.NewDefaultTenantKeyStore(t, rows.Isolated(t))
	if err != nil {
		t.Fatal(err)
	}
	ctx := testing_tenant.Default(context.Background())
	signer := NewJWTSigner("https://idp.test", store)
	for _, tc := range []struct {
		name, alg, profile, want string
	}{
		{"default", "", "none", "RS256"},
		{"rs256", "RS256", "none", "RS256"},
		{"ps256", "PS256", "none", "PS256"},
		{"fapi-ps256", "PS256", "fapi_2_security_profile", "PS256"},
		{"fapi-rs256", "RS256", "fapi_2_security_profile", ""},
		{"fapi-default", "", "fapi_2_security_profile", ""},
		{"none", "none", "none", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			token, err := signer.SignIDToken(ctx, oauthports.IDTokenInput{
				Client: &oauthdomain.OAuth2Client{ClientID: "rp", IDTokenSignedResponseAlg: signingdomain.SignatureAlgorithm(tc.alg), FapiProfile: oauthdomain.FapiProfile(tc.profile)},
				User:   idTokenTestUser(), Scopes: []string{"openid"}, AuthTime: time.Now().Unix(), Sid: "session",
			})
			if tc.want == "" {
				if err == nil || token != "" {
					t.Fatalf("invalid algorithm issued a token: %q err=%v", token, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if header := idTokenHeader(t, token); header["alg"] != tc.want {
				t.Fatalf("header=%v, want %s", header, tc.want)
			}
			if hint, err := signer.VerifyIDTokenHint(ctx, token); err != nil || hint.Subject != idTokenTestUser().ID || hint.Sid != "session" {
				t.Fatalf("hint=%+v err=%v", hint, err)
			}
			if assertion, err := signer.VerifyIDTokenAssertion(ctx, token); err != nil || assertion.Subject != idTokenTestUser().ID {
				t.Fatalf("assertion=%+v err=%v", assertion, err)
			}
			if tc.want == "RS256" {
				if introspection, err := signer.IntrospectAccessToken(ctx, token); err != nil || introspection.Active {
					t.Fatalf("RS256 ID token accepted as access token: %+v err=%v", introspection, err)
				}
			}
		})
	}
	claims := map[string]any{"iss": "https://idp.test", "sub": "user-1", "aud": "rp", "exp": time.Now().Add(time.Hour).Unix(), "token_use": "id_token"}
	for _, tc := range []struct {
		usage signingdomain.KeyUsage
		alg   string
	}{
		{signingdomain.KeyUsageIdJagSigning, "RS256"},
		{signingdomain.KeyUsageSigning, "RS256"},
		{signingdomain.KeyUsageSsfSigning, "RS256"},
		{signingdomain.KeyUsage("oidc_signing"), "PS256"},
	} {
		key, err := store.GetActiveKey(signingports.WithKeyUsage(ctx, tc.usage), time.Now().UTC())
		if err != nil {
			t.Fatal(err)
		}
		token, err := jose.SignJWT(key.PrivateKey, tc.alg, map[string]any{"kid": key.Kid}, claims)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := signer.VerifyIDTokenHint(ctx, token); err == nil {
			t.Errorf("hint accepted usage=%s alg=%s", tc.usage, tc.alg)
		}
		if _, err := signer.VerifyIDTokenAssertion(ctx, token); err == nil {
			t.Errorf("assertion accepted usage=%s alg=%s", tc.usage, tc.alg)
		}
	}
}

func idTokenHeader(t *testing.T, token string) map[string]any {
	t.Helper()
	part, _, _ := strings.Cut(token, ".")
	raw, err := base64.RawURLEncoding.DecodeString(part)
	if err != nil {
		t.Fatal(err)
	}
	var header map[string]any
	if err := json.Unmarshal(raw, &header); err != nil {
		t.Fatal(err)
	}
	return header
}
