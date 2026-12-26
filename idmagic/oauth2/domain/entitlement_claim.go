package domain

import (
	"strings"

	claimdomain "github.com/ambi/idmagic/idmagic/claimmapping/domain"
	"github.com/ambi/idmagic/idmagic/shared/spec"
)

// ValidateEntitlementClaimRules は、OIDC の規則が発行器の MCP の割当のクレームを占めないことを確かめる。
func ValidateEntitlementClaimRules(rules []claimdomain.ClaimMappingRule) error {
	for _, rule := range rules {
		if strings.EqualFold(strings.TrimSpace(rule.ClaimType), spec.McpEntitlementsClaim) {
			return &claimdomain.ClaimReleaseDeniedError{Reason: "The MCP entitlement claim is reserved."}
		}
	}
	return nil
}
