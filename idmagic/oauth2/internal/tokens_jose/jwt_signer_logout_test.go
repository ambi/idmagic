package tokens_jose

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
	"time"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	logoutports "github.com/ambi/idmagic/idmagic/oauth2/logout/ports"
	"github.com/ambi/idmagic/idmagic/signingkeys/testing_keys"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"
)

// back-channel logout イベントを運び、nonce を運ばないことを固定する。
//
//spec:covers OIDC-BACKCHANNEL-LOGOUT-TOKEN: logout token が iss、sub、aud、iat、jti、sid と
func TestSignLogoutToken_REQ_OAUTH2_025(t *testing.T) {
	keyStore, err := testing_keys.NewDefaultTenantKeyStore(t, rows.Isolated(t))
	if err != nil {
		t.Fatal(err)
	}
	token, err := NewJWTSigner("https://unused.example", keyStore).SignLogoutToken(testing_tenant.Default(context.Background()), logoutports.LogoutTokenInput{Issuer: "https://idp.example/realms/default", Subject: "alice", Audience: "client-1", Sid: "session-1", JTI: "logout-1", IssuedAt: time.Unix(1_700_000_000, 0).UTC()})
	if err != nil {
		t.Fatal(err)
	}
	if header := idTokenHeader(t, token); header["alg"] != "PS256" {
		t.Fatalf("legacy logout job algorithm: %v", header)
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatalf("parts=%d", len(parts))
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatal(err)
	}
	var claims map[string]any
	if err := json.Unmarshal(payload, &claims); err != nil {
		t.Fatal(err)
	}
	if claims["iss"] != "https://idp.example/realms/default" || claims["sub"] != "alice" || claims["aud"] != "client-1" || claims["sid"] != "session-1" || claims["jti"] != "logout-1" || claims["iat"] != float64(1_700_000_000) {
		t.Fatalf("claims=%+v", claims)
	}
	if _, exists := claims["nonce"]; exists {
		t.Fatal("logout token contains nonce")
	}
	events, ok := claims["events"].(map[string]any)
	if !ok || events["http://schemas.openid.net/event/backchannel-logout"] == nil {
		t.Fatalf("events=%+v", claims["events"])
	}
}
