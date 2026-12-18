package handlers_http

import (
	"time"

	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	mcprules "github.com/ambi/idmagic/backend/shared/protocol/mcp/rules"
)

// permissionImpactResponse は権限の影響の外部形である。personal_data は不明を null で返す。
type permissionImpactResponse struct {
	Changes      string `json:"changes"`
	PersonalData *bool  `json:"personal_data"`
}

func toPermissionImpactResponse(p *oauthdomain.PermissionImpact) *permissionImpactResponse {
	if p == nil {
		return nil
	}
	return &permissionImpactResponse{Changes: p.Changes, PersonalData: p.PersonalData}
}

// toPermissionImpactResponses はキーごとの影響を写す。nil と空の区別を保つ。
func toPermissionImpactResponses(in map[string]*oauthdomain.PermissionImpact) map[string]*permissionImpactResponse {
	if in == nil {
		return nil
	}
	out := make(map[string]*permissionImpactResponse, len(in))
	for key, impact := range in {
		out[key] = toPermissionImpactResponse(impact)
	}
	return out
}

// agentGuardrailLimitsResponse はエージェントの guardrail の上限の外部形である。
type agentGuardrailLimitsResponse struct {
	AllowedResources                []string                            `json:"allowed_resources,omitzero"`
	AllowedAuthorizationDetailTypes []string                            `json:"allowed_authorization_detail_types,omitzero"`
	IssuanceRate                    *agentGuardrailIssuanceRateResponse `json:"issuance_rate,omitempty"`
	MaxTokenTTLSeconds              *int                                `json:"max_token_ttl_seconds,omitempty"`
	ExpiresAt                       *time.Time                          `json:"expires_at,omitempty"`
	MaxDelegationDepth              *int                                `json:"max_delegation_depth,omitempty"`
	RequireApproval                 bool                                `json:"require_approval,omitempty"`
	OnViolation                     agentGuardrailOnViolationResponse   `json:"on_violation,omitzero"`
}

type agentGuardrailIssuanceRateResponse struct {
	MaxIssuances  int `json:"max_issuances"`
	WindowSeconds int `json:"window_seconds"`
}

type agentGuardrailOnViolationResponse struct {
	AllowedResources                oauthdomain.AgentGuardrailViolationAction `json:"allowed_resources,omitempty"`
	AllowedAuthorizationDetailTypes oauthdomain.AgentGuardrailViolationAction `json:"allowed_authorization_detail_types,omitempty"`
	IssuanceRate                    oauthdomain.AgentGuardrailViolationAction `json:"issuance_rate,omitempty"`
	ExpiresAt                       oauthdomain.AgentGuardrailViolationAction `json:"expires_at,omitempty"`
}

func toAgentGuardrailLimitsResponse(l oauthdomain.AgentGuardrailLimits) agentGuardrailLimitsResponse {
	out := agentGuardrailLimitsResponse{
		AllowedResources:                l.AllowedResources,
		AllowedAuthorizationDetailTypes: l.AllowedAuthorizationDetailTypes,
		MaxTokenTTLSeconds:              l.MaxTokenTTLSeconds,
		ExpiresAt:                       l.ExpiresAt,
		MaxDelegationDepth:              l.MaxDelegationDepth,
		RequireApproval:                 l.RequireApproval,
		OnViolation: agentGuardrailOnViolationResponse{
			AllowedResources:                l.OnViolation.AllowedResources,
			AllowedAuthorizationDetailTypes: l.OnViolation.AllowedAuthorizationDetailTypes,
			IssuanceRate:                    l.OnViolation.IssuanceRate,
			ExpiresAt:                       l.OnViolation.ExpiresAt,
		},
	}
	if r := l.IssuanceRate; r != nil {
		out.IssuanceRate = &agentGuardrailIssuanceRateResponse{MaxIssuances: r.MaxIssuances, WindowSeconds: r.WindowSeconds}
	}
	return out
}

// crossAppAccessIssuePolicyResponse は ID-JAG の発行ポリシーの外部形である。
type crossAppAccessIssuePolicyResponse struct {
	TenantID                 string    `json:"tenant_id"`
	ID                       string    `json:"id"`
	ClientID                 string    `json:"client_id"`
	Audience                 string    `json:"audience"`
	RelyingPartyClientID     string    `json:"relying_party_client_id"`
	TargetClientID           string    `json:"target_client_id"`
	Resources                []string  `json:"resources"`
	Scopes                   []string  `json:"scopes"`
	AuthorizationDetailTypes []string  `json:"authorization_detail_types"`
	ReleaseEmail             bool      `json:"release_email"`
	CreatedAt                time.Time `json:"created_at"`
}

// crossAppAccessRedeemPolicyResponse は ID-JAG の受け入れポリシーの外部形である。
type crossAppAccessRedeemPolicyResponse struct {
	TenantID   string    `json:"tenant_id"`
	ID         string    `json:"id"`
	ProviderID string    `json:"provider_id"`
	ClientID   string    `json:"client_id"`
	Scopes     []string  `json:"scopes"`
	CreatedAt  time.Time `json:"created_at"`
}

func toCrossAppAccessIssuePolicyResponse(p *oauthdomain.CrossAppAccessIssuePolicy) *crossAppAccessIssuePolicyResponse {
	if p == nil {
		return nil
	}
	return &crossAppAccessIssuePolicyResponse{
		TenantID: p.TenantID, ID: p.ID, ClientID: p.ClientID, Audience: p.Audience,
		RelyingPartyClientID: p.RelyingPartyClientID, TargetClientID: p.TargetClientID,
		Resources: p.Resources, Scopes: p.Scopes, AuthorizationDetailTypes: p.AuthorizationDetailTypes,
		ReleaseEmail: p.ReleaseEmail, CreatedAt: p.CreatedAt,
	}
}

func toCrossAppAccessIssuePolicyResponses(policies []*oauthdomain.CrossAppAccessIssuePolicy) []*crossAppAccessIssuePolicyResponse {
	if policies == nil {
		return nil
	}
	out := make([]*crossAppAccessIssuePolicyResponse, len(policies))
	for i, p := range policies {
		out[i] = toCrossAppAccessIssuePolicyResponse(p)
	}
	return out
}

func toCrossAppAccessRedeemPolicyResponse(p *oauthdomain.CrossAppAccessRedeemPolicy) *crossAppAccessRedeemPolicyResponse {
	if p == nil {
		return nil
	}
	return &crossAppAccessRedeemPolicyResponse{
		TenantID: p.TenantID, ID: p.ID, ProviderID: p.ProviderID, ClientID: p.ClientID, Scopes: p.Scopes, CreatedAt: p.CreatedAt,
	}
}

func toCrossAppAccessRedeemPolicyResponses(policies []*oauthdomain.CrossAppAccessRedeemPolicy) []*crossAppAccessRedeemPolicyResponse {
	if policies == nil {
		return nil
	}
	out := make([]*crossAppAccessRedeemPolicyResponse, len(policies))
	for i, p := range policies {
		out[i] = toCrossAppAccessRedeemPolicyResponse(p)
	}
	return out
}

// catalogToolResponse は MCP サーバーから受け取ったツールの外部形である。
type catalogToolResponse struct {
	Name        string   `json:"name"`
	Title       string   `json:"title,omitempty"`
	Description string   `json:"description,omitempty"`
	Arguments   []string `json:"arguments,omitempty"`
}

func toCatalogToolResponse(t oauthdomain.CatalogTool) catalogToolResponse {
	return catalogToolResponse{Name: t.Name, Title: t.Title, Description: t.Description, Arguments: t.Arguments}
}

// toCatalogToolResponses はツールの列を写し、nil を空の配列に正規化する。
func toCatalogToolResponses(tools []oauthdomain.CatalogTool) []catalogToolResponse {
	out := make([]catalogToolResponse, len(tools))
	for i, t := range tools {
		out[i] = toCatalogToolResponse(t)
	}
	return out
}

// resourceAccessRuleResponse は MCP リソースサーバーのアクセス規則の外部形である。
type resourceAccessRuleResponse struct {
	Tool         *resourceAccessToolResponse `json:"tool,omitempty"`
	ResourceType string                      `json:"resource_type"`
	Relation     string                      `json:"relation"`
	Scopes       []string                    `json:"scopes"`
}

type resourceAccessToolResponse struct {
	Impact      *permissionImpactResponse `json:"impact,omitempty"`
	ID          string                    `json:"id,omitempty"`
	Name        string                    `json:"name"`
	DisplayName string                    `json:"display_name"`
}

func toResourceAccessRuleResponse(r oauthdomain.ResourceAccessRule) resourceAccessRuleResponse {
	out := resourceAccessRuleResponse{ResourceType: r.ResourceType, Relation: r.Relation, Scopes: r.Scopes}
	if t := r.Tool; t != nil {
		out.Tool = &resourceAccessToolResponse{
			Impact: toPermissionImpactResponse(t.Impact), ID: t.ID, Name: t.Name, DisplayName: t.DisplayName,
		}
	}
	return out
}

// gatewayRulesResponse はマネージド型の Gateway の規則の外部形である。version は規則の内容から導き、
// 評価の記録の gatewayRuleVersion と照らせる (REQ-OAUTH2-123)。
type gatewayRulesResponse struct {
	Tools   map[string]mcprules.ToolRule `json:"tools"`
	Version string                       `json:"version"`
}

// hostedMcpConfigurationResponse は IdMagic が代理する MCP サーバーの設定の外部形である。
type hostedMcpConfigurationResponse struct {
	UpstreamURL    string                `json:"upstream_url"`
	Authentication string                `json:"authentication"`
	ConnectorID    string                `json:"connector_id,omitempty"`
	AllowedOrigins []string              `json:"allowed_origins,omitempty"`
	GatewayRules   *gatewayRulesResponse `json:"gateway_rules,omitempty"`
}

func toHostedMcpConfigurationResponse(h *oauthdomain.HostedMcpConfiguration) *hostedMcpConfigurationResponse {
	if h == nil {
		return nil
	}
	out := &hostedMcpConfigurationResponse{
		UpstreamURL: h.UpstreamURL, Authentication: h.Authentication, ConnectorID: h.ConnectorID, AllowedOrigins: h.AllowedOrigins,
	}
	// 保存した規則は検証を通っている。読めなければ版を示さず、規則も示さない。
	if set, err := h.Rules(); err == nil {
		out.GatewayRules = &gatewayRulesResponse{Tools: set.Tools(), Version: set.Version()}
	}
	return out
}
