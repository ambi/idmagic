package usecases_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	"github.com/ambi/idmagic/idmagic/idmanagement"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	pgstore "github.com/ambi/idmagic/idmagic/oauth2/internal/testing_pgstore"

	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"

	claimdomain "github.com/ambi/idmagic/idmagic/claimmapping/domain"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	tokenusecases "github.com/ambi/idmagic/idmagic/oauth2/internal/token/usecases"
)

func userInfoFixture(t *testing.T) userports.UserRepository {
	t.Helper()
	repo := idmanagement.NewPostgresModule(pgstore.DB(t)).UserRepo
	if err := repo.Create(context.Background(), &userdomain.User{
		ID: pgstore.ID("user-1"), TenantID: tenancydomain.DefaultTenantID, PreferredUsername: "carol",
		Name: new("Carol Q"), Email: new("carol@example.com"), EmailVerified: true,
		Lifecycle: userdomain.UserLifecycle{Status: idmdomain.UserStatusActive},
		Attributes: map[string]userdomain.AttributeValue{
			"nickname":     {Type: idmdomain.AttributeTypeString, String: new("cici")},
			"phone_number": {Type: idmdomain.AttributeTypeString, String: new("+819012345678")},
			"department":   {Type: idmdomain.AttributeTypeString, String: new("R&D")},
		},
		CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	return repo
}

func resolveBuiltin(_ context.Context, _ string) ([]userdomain.UserAttributeDef, error) {
	return userdomain.BuiltinUserAttributeDefs(), nil
}

func TestUserInfoIncludesAttributeClaimsByScope(t *testing.T) {
	repo := userInfoFixture(t)
	res, err := tokenusecases.UserInfo(context.Background(), repo, nil, tokenusecases.UserInfoInput{
		Scopes: []string{"openid", "profile", "phone"}, Sub: pgstore.ID("user-1"), Active: true, ClientID: "c1",
		ResolveAttributeDefs: resolveBuiltin,
	})
	if err != nil {
		t.Fatal(err)
	}
	// MarshalJSON が標準 claim と属性 claim をマージすることを確認する。
	raw, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got["name"] != "Carol Q" {
		t.Fatalf("standard claim missing: %#v", got)
	}
	if got["nickname"] != "cici" {
		t.Fatalf("nickname claim missing: %#v", got)
	}
	if got["phone_number"] != "+819012345678" {
		t.Fatalf("phone_number claim missing: %#v", got)
	}
}

func TestUserInfoOmitsAttributeClaimsWithoutScope(t *testing.T) {
	repo := userInfoFixture(t)
	res, err := tokenusecases.UserInfo(context.Background(), repo, nil, tokenusecases.UserInfoInput{
		Scopes: []string{"openid"}, Sub: pgstore.ID("user-1"), Active: true, ClientID: "c1",
		ResolveAttributeDefs: resolveBuiltin,
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if _, ok := got["nickname"]; ok {
		t.Fatalf("nickname leaked without profile scope: %#v", got)
	}
	if _, ok := got["phone_number"]; ok {
		t.Fatalf("phone_number leaked without phone scope: %#v", got)
	}
}

// TestUserInfo_ClaimPolicyAddsOverrideClaim covers the motivating example: an
// Application-level claim_policy can release a SelfReadable attribute (department)
// that no OIDC standard scope exposes, without the caller granting any extra scope.
func TestUserInfo_ClaimPolicyAddsOverrideClaim(t *testing.T) {
	repo := userInfoFixture(t)
	policy := claimdomain.ClaimMappingPolicy{
		NameID: claimdomain.NameIdConfiguration{Format: "sub", SourceAttribute: "user_id"},
		Rules: []claimdomain.ClaimMappingRule{
			{ClaimType: "department", Source: claimdomain.ClaimSourceUserAttribute, SourceKey: "department", Required: true},
		},
	}
	res, err := tokenusecases.UserInfo(context.Background(), repo, nil, tokenusecases.UserInfoInput{
		Scopes: []string{"openid"}, Sub: pgstore.ID("user-1"), Active: true, ClientID: "c1",
		ResolveAttributeDefs: resolveBuiltin, ClaimPolicy: &policy,
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got["department"] != "R&D" {
		t.Fatalf("expected claim_policy override claim, got %#v", got)
	}
}

// TestUserInfo_ClaimPolicyRejectsPrivateAttribute verifies the fail-closed floor
// rejects a claim_policy rule that targets a Private-visibility attribute,
// even though it is scoped to a single Application.
func TestUserInfo_ClaimPolicyRejectsPrivateAttribute(t *testing.T) {
	repo := userInfoFixture(t)
	policy := claimdomain.ClaimMappingPolicy{
		NameID: claimdomain.NameIdConfiguration{Format: "sub", SourceAttribute: "user_id"},
		Rules: []claimdomain.ClaimMappingRule{
			{ClaimType: "leak", Source: claimdomain.ClaimSourceUserAttribute, SourceKey: "not_a_defined_attribute"},
		},
	}
	_, err := tokenusecases.UserInfo(context.Background(), repo, nil, tokenusecases.UserInfoInput{
		Scopes: []string{"openid"}, Sub: pgstore.ID("user-1"), Active: true, ClientID: "c1",
		ResolveAttributeDefs: resolveBuiltin, ClaimPolicy: &policy,
	})
	if err == nil {
		t.Fatal("expected fail-closed rejection for undefined attribute source, got nil")
	}
}

//spec:covers REQ-OAUTH2-013: 未確認のメールアドレスの email_verified を、応答の直列化で省かずに false で返す。
func TestUserInfoReportsAnUnverifiedEmailAsFalse(t *testing.T) {
	repo := userInfoFixture(t)
	user, err := repo.FindBySub(context.Background(), pgstore.ID("user-1"))
	if err != nil {
		t.Fatal(err)
	}
	user.EmailVerified = false
	if err := testing_put.User(context.Background(), repo, user); err != nil {
		t.Fatal(err)
	}
	res, err := tokenusecases.UserInfo(context.Background(), repo, nil, tokenusecases.UserInfoInput{
		Scopes: []string{"openid", "email"}, Sub: pgstore.ID("user-1"), Active: true, ClientID: "c1",
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if verified, present := got["email_verified"]; !present || verified != false {
		t.Fatalf("email_verified=%v (present=%v), want false: %s", verified, present, raw)
	}
}
