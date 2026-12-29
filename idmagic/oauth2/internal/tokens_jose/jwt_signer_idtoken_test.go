package tokens_jose

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	"github.com/ambi/idmagic/idmagic/signingkeys/testing_keys"

	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	claimdomain "github.com/ambi/idmagic/idmagic/claimmapping/domain"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"

	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
)

func idTokenClaims(t *testing.T, token string) map[string]any {
	t.Helper()
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatalf("malformed jwt: %q", token)
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatal(err)
	}
	var claims map[string]any
	if err := json.Unmarshal(raw, &claims); err != nil {
		t.Fatal(err)
	}
	return claims
}

func idTokenTestUser() *userdomain.User {
	name := "Carol Q"
	nick := "cici"
	phone := "+819012345678"
	return &userdomain.User{
		ID: "user-1", TenantID: tenancydomain.DefaultTenantID, PreferredUsername: "carol", Name: &name,
		Lifecycle: userdomain.UserLifecycle{Status: idmdomain.UserStatusActive},
		Attributes: map[string]userdomain.AttributeValue{
			"nickname":     {Type: idmdomain.AttributeTypeString, String: &nick},
			"phone_number": {Type: idmdomain.AttributeTypeString, String: &phone},
		},
	}
}

func TestSignIDTokenIncludesAttributeClaimsByScope(t *testing.T) {
	ks, err := testing_keys.NewDefaultTenantKeyStore(t, rows.Isolated(t))
	if err != nil {
		t.Fatal(err)
	}
	signer := NewJWTSigner("https://idp.test", ks)
	resolve := func(_ context.Context, _ string) ([]userdomain.UserAttributeDef, error) {
		return userdomain.BuiltinUserAttributeDefs(), nil
	}

	token, err := signer.SignIDToken(testing_tenant.Default(context.Background()), oauthports.IDTokenInput{
		Client: &oauthdomain.OAuth2Client{ClientID: "c1"}, User: idTokenTestUser(),
		Scopes: []string{"openid", "profile", "phone"}, ResolveAttributeDefs: resolve,
	})
	if err != nil {
		t.Fatal(err)
	}
	claims := idTokenClaims(t, token)
	if claims["name"] != "Carol Q" {
		t.Fatalf("standard profile claim missing: %#v", claims)
	}
	if claims["nickname"] != "cici" {
		t.Fatalf("nickname attribute claim missing: %#v", claims)
	}
	if claims["phone_number"] != "+819012345678" {
		t.Fatalf("phone_number attribute claim missing: %#v", claims)
	}
}

func TestSignIDTokenIncludesSidWhenPresent(t *testing.T) {
	// browser session に束縛された発行では sid claim を含める。
	ks, err := testing_keys.NewDefaultTenantKeyStore(t, rows.Isolated(t))
	if err != nil {
		t.Fatal(err)
	}
	signer := NewJWTSigner("https://idp.test", ks)
	token, err := signer.SignIDToken(testing_tenant.Default(context.Background()), oauthports.IDTokenInput{
		Client: &oauthdomain.OAuth2Client{ClientID: "c1"}, User: idTokenTestUser(),
		Scopes: []string{"openid"}, Sid: "session-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	claims := idTokenClaims(t, token)
	if claims["sid"] != "session-1" {
		t.Fatalf("sid claim missing: %#v", claims)
	}
}

func TestSignIDTokenOmitsSidWhenAbsent(t *testing.T) {
	// client_credentials 等 browser session を持たない発行では sid claim を含めない。
	ks, err := testing_keys.NewDefaultTenantKeyStore(t, rows.Isolated(t))
	if err != nil {
		t.Fatal(err)
	}
	signer := NewJWTSigner("https://idp.test", ks)
	token, err := signer.SignIDToken(testing_tenant.Default(context.Background()), oauthports.IDTokenInput{
		Client: &oauthdomain.OAuth2Client{ClientID: "c1"}, User: idTokenTestUser(),
		Scopes: []string{"openid"},
	})
	if err != nil {
		t.Fatal(err)
	}
	claims := idTokenClaims(t, token)
	if _, ok := claims["sid"]; ok {
		t.Fatalf("sid claim must be absent: %#v", claims)
	}
}

func TestSignIDTokenOmitsAttributeClaimsWithoutScope(t *testing.T) {
	ks, err := testing_keys.NewDefaultTenantKeyStore(t, rows.Isolated(t))
	if err != nil {
		t.Fatal(err)
	}
	signer := NewJWTSigner("https://idp.test", ks)
	resolve := func(_ context.Context, _ string) ([]userdomain.UserAttributeDef, error) {
		return userdomain.BuiltinUserAttributeDefs(), nil
	}

	token, err := signer.SignIDToken(testing_tenant.Default(context.Background()), oauthports.IDTokenInput{
		Client: &oauthdomain.OAuth2Client{ClientID: "c1"}, User: idTokenTestUser(),
		Scopes: []string{"openid"}, ResolveAttributeDefs: resolve,
	})
	if err != nil {
		t.Fatal(err)
	}
	claims := idTokenClaims(t, token)
	if _, ok := claims["nickname"]; ok {
		t.Fatalf("nickname leaked without profile scope: %#v", claims)
	}
	if _, ok := claims["phone_number"]; ok {
		t.Fatalf("phone_number leaked without phone scope: %#v", claims)
	}
}

// TestSignIDTokenClaimPolicyAddsOverrideClaim: a client's per-application
// claim_policy can release attributes standard OIDC scopes never expose.
func TestSignIDTokenClaimPolicyAddsOverrideClaim(t *testing.T) {
	ks, err := testing_keys.NewDefaultTenantKeyStore(t, rows.Isolated(t))
	if err != nil {
		t.Fatal(err)
	}
	signer := NewJWTSigner("https://idp.test", ks)
	resolve := func(_ context.Context, _ string) ([]userdomain.UserAttributeDef, error) {
		return userdomain.BuiltinUserAttributeDefs(), nil
	}
	user := idTokenTestUser()
	user.Attributes["department"] = userdomain.AttributeValue{Type: idmdomain.AttributeTypeString, String: new("R&D")}
	policy := claimdomain.ClaimMappingPolicy{
		NameID: claimdomain.NameIdConfiguration{Format: "sub", SourceAttribute: "user_id"},
		Rules: []claimdomain.ClaimMappingRule{
			{ClaimType: "department", Source: claimdomain.ClaimSourceUserAttribute, SourceKey: "department", Required: true},
		},
	}

	token, err := signer.SignIDToken(testing_tenant.Default(context.Background()), oauthports.IDTokenInput{
		Client: &oauthdomain.OAuth2Client{ClientID: "c1"}, User: user,
		Scopes: []string{"openid"}, ResolveAttributeDefs: resolve, ClaimPolicy: &policy,
	})
	if err != nil {
		t.Fatal(err)
	}
	claims := idTokenClaims(t, token)
	if claims["department"] != "R&D" {
		t.Fatalf("expected claim_policy override claim, got %#v", claims)
	}
}

//spec:covers REQ-OAUTH2-138: 属性と既存の対応付けの値で予約済みの段階のクレームを作ったり上書きしたりできない。
func TestSignIDTokenProtectsMCPEntitlementClaim(t *testing.T) {
	ks, err := testing_keys.NewDefaultTenantKeyStore(t, rows.Isolated(t))
	if err != nil {
		t.Fatal(err)
	}
	signer := NewJWTSigner("https://idp.test", ks)
	user := idTokenTestUser()
	user.Attributes["entitlements"] = userdomain.AttributeValue{Type: idmdomain.AttributeTypeString, String: new("forged")}
	resolve := func(context.Context, string) ([]userdomain.UserAttributeDef, error) {
		return []userdomain.UserAttributeDef{{
			Key: "entitlements", Type: idmdomain.AttributeTypeString, Visibility: idmdomain.AttrVisibilityClaimExposed,
			ClaimName: new(spec.McpEntitlementsClaim),
		}}, nil
	}
	policy := &claimdomain.ClaimMappingPolicy{
		NameID: claimdomain.NameIdConfiguration{Format: "sub", SourceAttribute: "user_id"},
		Rules:  []claimdomain.ClaimMappingRule{{ClaimType: spec.McpEntitlementsClaim, Source: claimdomain.ClaimSourceFixed, FixedValue: "forged"}},
	}
	in := oauthports.IDTokenInput{
		Client: &oauthdomain.OAuth2Client{ClientID: "c1"}, User: user,
		Scopes: []string{"openid", "custom_attribute"}, ResolveAttributeDefs: resolve, ClaimPolicy: policy,
	}
	ctx := testing_tenant.Default(t.Context())
	token, err := signer.SignIDToken(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	if _, exists := idTokenClaims(t, token)[spec.McpEntitlementsClaim]; exists {
		t.Fatal("unconfigured client received a forged entitlement claim")
	}
	in.Client.McpEntitlementResourceIDs = []string{"srv"}
	in.McpEntitlements = []string{"https://mcp.example/#docs.read"}
	token, err = signer.SignIDToken(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	claim, ok := idTokenClaims(t, token)[spec.McpEntitlementsClaim].([]any)
	if !ok || !slices.Equal(claim, []any{"https://mcp.example/#docs.read"}) {
		t.Fatalf("entitlements=%v, want evaluated stage", claim)
	}
}

// TestSignIDTokenClaimPolicyRejectsPrivateAttribute verifies the fail-closed floor
// rejects issuance when a claim_policy rule targets an undefined/Private
// attribute.
func TestSignIDTokenClaimPolicyRejectsPrivateAttribute(t *testing.T) {
	ks, err := testing_keys.NewDefaultTenantKeyStore(t, rows.Isolated(t))
	if err != nil {
		t.Fatal(err)
	}
	signer := NewJWTSigner("https://idp.test", ks)
	resolve := func(_ context.Context, _ string) ([]userdomain.UserAttributeDef, error) {
		return userdomain.BuiltinUserAttributeDefs(), nil
	}
	policy := claimdomain.ClaimMappingPolicy{
		NameID: claimdomain.NameIdConfiguration{Format: "sub", SourceAttribute: "user_id"},
		Rules: []claimdomain.ClaimMappingRule{
			{ClaimType: "leak", Source: claimdomain.ClaimSourceUserAttribute, SourceKey: "not_a_defined_attribute"},
		},
	}

	_, err = signer.SignIDToken(testing_tenant.Default(context.Background()), oauthports.IDTokenInput{
		Client: &oauthdomain.OAuth2Client{ClientID: "c1"}, User: idTokenTestUser(),
		Scopes: []string{"openid"}, ResolveAttributeDefs: resolve, ClaimPolicy: &policy,
	})
	if err == nil {
		t.Fatal("expected fail-closed rejection for undefined attribute source, got nil")
	}
}

// クレームの対応付けの方針が出す同名のクレームに置き換わらない。
//
//spec:covers REQ-OAUTH2-107: ID トークンは typ ヘッダーを持たず、本文の token_use が id_token であり、
func TestSignIDTokenMarksItsTypeWithTokenUse(t *testing.T) {
	ks, err := testing_keys.NewDefaultTenantKeyStore(t, rows.Isolated(t))
	if err != nil {
		t.Fatal(err)
	}
	signer := NewJWTSigner("https://idp.test", ks)
	resolve := func(_ context.Context, _ string) ([]userdomain.UserAttributeDef, error) {
		return userdomain.BuiltinUserAttributeDefs(), nil
	}
	user := idTokenTestUser()
	user.Attributes["department"] = userdomain.AttributeValue{Type: idmdomain.AttributeTypeString, String: new("access_token")}
	policy := claimdomain.ClaimMappingPolicy{
		NameID: claimdomain.NameIdConfiguration{Format: "sub", SourceAttribute: "user_id"},
		Rules: []claimdomain.ClaimMappingRule{
			{ClaimType: "token_use", Source: claimdomain.ClaimSourceUserAttribute, SourceKey: "department", Required: true},
		},
	}

	token, err := signer.SignIDToken(testing_tenant.Default(context.Background()), oauthports.IDTokenInput{
		Client: &oauthdomain.OAuth2Client{ClientID: "c1"}, User: user,
		Scopes: []string{"openid"}, ResolveAttributeDefs: resolve, ClaimPolicy: &policy,
	})
	if err != nil {
		t.Fatal(err)
	}
	rawHeader, err := base64.RawURLEncoding.DecodeString(strings.Split(token, ".")[0])
	if err != nil {
		t.Fatal(err)
	}
	var header map[string]any
	if err := json.Unmarshal(rawHeader, &header); err != nil {
		t.Fatal(err)
	}
	if typ, present := header["typ"]; present {
		t.Fatalf("ID Token header carries typ=%v", typ)
	}
	if use := idTokenClaims(t, token)["token_use"]; use != "id_token" {
		t.Fatalf("token_use=%v, want id_token", use)
	}
}

//spec:covers REQ-OAUTH2-106: profile のスコープでは、UserInfo と同じく given_name、family_name、updated_at も載せる。
func TestSignIDTokenCarriesTheProfileClaimsOfUserInfo(t *testing.T) {
	ks, err := testing_keys.NewDefaultTenantKeyStore(t, rows.Isolated(t))
	if err != nil {
		t.Fatal(err)
	}
	signer := NewJWTSigner("https://idp.test", ks)
	user := idTokenTestUser()
	user.GivenName, user.FamilyName = new("Carol"), new("Q")
	user.UpdatedAt = time.Unix(1_700_000_000, 0).UTC()

	token, err := signer.SignIDToken(testing_tenant.Default(context.Background()), oauthports.IDTokenInput{
		Client: &oauthdomain.OAuth2Client{ClientID: "c1"}, User: user, Scopes: []string{"openid", "profile"},
	})
	if err != nil {
		t.Fatal(err)
	}
	claims := idTokenClaims(t, token)
	if claims["given_name"] != "Carol" || claims["family_name"] != "Q" || claims["updated_at"] != float64(1_700_000_000) {
		t.Fatalf("profile claims differ from UserInfo: %#v", claims)
	}
}
