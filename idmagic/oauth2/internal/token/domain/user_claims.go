package domain

import (
	"slices"

	claimdomain "github.com/ambi/idmagic/idmagic/claimmapping/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	"github.com/ambi/idmagic/idmagic/shared/spec"
)

// ReleasedUserClaims は、UserInfo と ID トークンが同じ規則で開示する利用者のクレームを返す
// (REQ-OAUTH2-106)。sub はクライアントのクレームの対応付けの方針の NameID か、利用者の ID である。
// claims は sub を含まず、標準のクレーム、スコープが開示する属性、方針のクレームの順に、
// 先に決めた名前を後のものが上書きしない。policy の床に反する規則は error で拒否する。
func ReleasedUserClaims(u userdomain.User, defs []userdomain.UserAttributeDef, scopes []string, policy *claimdomain.ClaimMappingPolicy) (string, map[string]any, error) {
	sub := u.ID
	claims := map[string]any{}
	if slices.Contains(scopes, "profile") {
		putIfPresent(claims, "name", u.Name)
		putIfPresent(claims, "given_name", u.GivenName)
		putIfPresent(claims, "family_name", u.FamilyName)
		claims["preferred_username"] = u.PreferredUsername
		claims["updated_at"] = u.UpdatedAt.Unix()
	}
	if slices.Contains(scopes, "email") && u.Email != nil {
		claims["email"] = *u.Email
		claims["email_verified"] = u.EmailVerified
	}
	addMissing := func(name string, value any) {
		if _, exists := claims[name]; !exists && name != "sub" && name != spec.McpEntitlementsClaim {
			claims[name] = value
		}
	}
	for name, value := range userdomain.ClaimsForScopes(u, defs, scopes) {
		addMissing(name, value)
	}
	if policy != nil {
		result, err := claimdomain.IssueClaimsWithFloor(*policy, claimdomain.ResolveUserAttributes(u), defs)
		if err != nil {
			return "", nil, err
		}
		if result.NameIDValue != "" {
			sub = result.NameIDValue
		}
		for _, c := range result.Claims {
			if len(c.Values) == 1 {
				addMissing(c.ClaimType, c.Values[0])
			} else {
				addMissing(c.ClaimType, c.Values)
			}
		}
	}
	return sub, claims, nil
}

func putIfPresent(claims map[string]any, name string, value *string) {
	if value != nil {
		claims[name] = *value
	}
}
