package usecases

import (
	"context"
	"errors"

	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

// IssuerWithMcpEntitlements は、選択した接続先の現在の割当を ID トークンの署名直前に求める (REQ-OAUTH2-138)。
func IssuerWithMcpEntitlements(issuer oauthports.TokenIssuer, narrower ScopeNarrower) oauthports.TokenIssuer {
	return entitlementIssuer{TokenIssuer: issuer, narrower: narrower}
}

type entitlementIssuer struct {
	oauthports.TokenIssuer
	narrower ScopeNarrower
}

func (i entitlementIssuer) SignIDToken(ctx context.Context, in oauthports.IDTokenInput) (string, error) {
	if len(in.Client.McpEntitlementResourceIDs) == 0 {
		return i.TokenIssuer.SignIDToken(ctx, in)
	}
	tenantID := tenantports.TenantID(ctx)
	if i.narrower.Servers == nil || in.User == nil || in.User.TenantID != tenantID || in.Client.TenantID != tenantID {
		return "", ErrAssignmentsUnavailable
	}
	in.McpEntitlements = []string{}
	for _, id := range in.Client.McpEntitlementResourceIDs {
		server, err := i.narrower.Servers.FindByID(ctx, tenantID, id)
		if err != nil {
			return "", errors.Join(ErrAssignmentsUnavailable, err)
		}
		if server == nil || !server.IsActive() {
			continue
		}
		scopes, err := i.narrower.NarrowFor(ctx, server, ScopePrincipal{Sub: in.User.ID}, server.Scopes)
		if errors.Is(err, ErrNotAssigned) {
			continue
		}
		if err != nil {
			return "", err
		}
		if len(server.Scopes) == 0 {
			// スコープのない接続先は、使えることだけを resource の値で表す。
			in.McpEntitlements = append(in.McpEntitlements, server.Resource)
		}
		for _, scope := range scopes {
			in.McpEntitlements = append(in.McpEntitlements, server.Resource+"#"+scope)
		}
	}
	return i.TokenIssuer.SignIDToken(ctx, in)
}
