// Resource Indicators (RFC 8707) の共通検証。Authorize / PushAuthorizationRequest /
// Token(authorization_code redemption) / Token(token-exchange) から呼ばれる。
package usecases

import (
	"context"

	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	oauthports "github.com/ambi/idmagic/backend/oauth2/ports"
	"github.com/ambi/idmagic/backend/shared/spec"
)

func nonEmpty(values []string) []string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		if value != "" {
			out = append(out, value)
		}
	}
	return out
}

// ResolveResourceIndicator は resource パラメータを検証し、対応する Active な
// McpResourceServer を返す。
//
//   - resources が空 (resource 未指定) の場合は (nil, nil) を返し、呼び出し側は
//     従来どおり client_id を audience とする発行を続ける (後方互換)。
//   - resources が複数、または tenant 内に登録された Active な McpResourceServer が
//
// 見つからない場合は fail-closed で invalid_target を返す。
//   - requestedScopes が resource の許可 scope (allowlist) と段階のスコープの部分集合でない場合は
//     invalid_scope を返す。offline_access はリソースへの権限ではないので比べない。
func ResolveResourceIndicator(
	ctx context.Context,
	repo oauthports.McpResourceServerRepository,
	tenantID string,
	resources []string,
	requestedScopes []string,
) (*oauthdomain.McpResourceServer, error) {
	values := nonEmpty(resources)
	if len(values) == 0 {
		return nil, nil //nolint:nilnil // resource 未指定は「audience 限定なし」を表す正常系
	}
	if len(values) > 1 {
		return nil, NewOAuthError("invalid_target", "only one resource can be specified (1 token = 1 resource)")
	}
	resource := values[0]
	if repo == nil {
		return nil, NewOAuthError("invalid_target", "The resource is not registered.")
	}
	mcp, err := repo.FindByResource(ctx, tenantID, resource)
	if err != nil {
		return nil, err
	}
	if mcp == nil || !mcp.IsActive() {
		return nil, NewOAuthError("invalid_target", "The resource is not registered or is disabled.")
	}
	for _, scope := range requestedScopes {
		if !mcp.AllowsScope(scope) {
			return nil, NewOAuthError("invalid_scope", "request exceeds allowed scope of the resource")
		}
	}
	return mcp, nil
}

func ResourceAccessTokenConstraint(server *oauthdomain.McpResourceServer, client *oauthdomain.OAuth2Client, proof *oauthdomain.SenderConstraint) (*oauthdomain.SenderConstraint, *OAuthError) {
	if server == nil {
		return proof, nil
	}
	if client != nil && client.DpopBoundAccessTokens && (proof == nil || proof.Type != spec.SenderConstraintDPoP || proof.JKT == "") {
		return nil, NewOAuthError("invalid_request", "The client requires a DPoP-bound access token.")
	}
	if proof != nil && proof.Type == spec.SenderConstraintMTLS && proof.X5TS256 != "" {
		return proof, nil
	}
	if server.RequiresDPoP() {
		if proof == nil || proof.Type != spec.SenderConstraintDPoP || proof.JKT == "" {
			return nil, NewOAuthError("invalid_request", "The resource requires a DPoP- or mTLS-bound access token.")
		}
		return proof, nil
	}
	if client != nil && (client.DpopBoundAccessTokens || client.UsesFapi2SecurityProfile()) {
		return nil, NewOAuthError("invalid_request", "The resource cannot accept the client-required sender constraint.")
	}
	return nil, nil
}

func ResolveAccessTokenConstraint(ctx context.Context, repo oauthports.McpResourceServerRepository, tenantID string, resources []string, client *oauthdomain.OAuth2Client, proof *oauthdomain.SenderConstraint) (*oauthdomain.SenderConstraint, error) {
	constraint := proof
	for i, resource := range resources {
		server, err := ResolveResourceIndicator(ctx, repo, tenantID, []string{resource}, nil)
		if err != nil {
			return nil, err
		}
		next, bindingErr := ResourceAccessTokenConstraint(server, client, proof)
		if bindingErr != nil {
			return nil, bindingErr
		}
		if i > 0 && (constraint == nil) != (next == nil) {
			return nil, NewOAuthError("invalid_target", "The resources require incompatible sender constraints.")
		}
		constraint = next
	}
	return constraint, nil
}
