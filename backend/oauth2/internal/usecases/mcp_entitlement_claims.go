package usecases

import (
	"context"
	"errors"

	oauthports "github.com/ambi/idmagic/backend/oauth2/ports"
	"github.com/ambi/idmagic/backend/shared/spec"
	tenantports "github.com/ambi/idmagic/backend/tenancy/ports"
)

// IssuerWithMcpEntitlements は、選択した接続先の現在の割当を ID トークンの署名直前に求める (REQ-OAUTH2-138)。
func IssuerWithMcpEntitlements(issuer oauthports.TokenIssuer, narrower TierScopeNarrower) oauthports.TokenIssuer {
	return entitlementIssuer{TokenIssuer: issuer, narrower: narrower}
}

type entitlementIssuer struct {
	oauthports.TokenIssuer
	narrower TierScopeNarrower
}

func (i entitlementIssuer) SignIDToken(ctx context.Context, in oauthports.IDTokenInput) (string, error) {
	if len(in.Client.McpEntitlementResourceIDs) == 0 {
		return i.TokenIssuer.SignIDToken(ctx, in)
	}
	tenantID := tenantports.TenantID(ctx)
	if i.narrower.Servers == nil || in.User == nil || in.User.TenantID != tenantID || in.Client.TenantID != tenantID {
		return "", ErrTierScopesUnavailable
	}
	in.McpEntitlements = []string{}
	for _, id := range in.Client.McpEntitlementResourceIDs {
		server, err := i.narrower.Servers.FindByID(ctx, tenantID, id)
		if err != nil {
			return "", errors.Join(ErrTierScopesUnavailable, err)
		}
		if server == nil || !server.IsActive() {
			continue
		}
		scopes, err := i.narrower.NarrowFor(ctx, server, TierPrincipal{Sub: in.User.ID}, spec.McpTierScopes)
		if err != nil {
			return "", err
		}
		for _, scope := range scopes {
			in.McpEntitlements = append(in.McpEntitlements, server.Resource+"#"+scope)
		}
	}
	return i.TokenIssuer.SignIDToken(ctx, in)
}
