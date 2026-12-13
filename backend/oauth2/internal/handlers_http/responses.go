package handlers_http

import (
	"time"

	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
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
	Tool                      *resourceAccessToolResponse      `json:"tool,omitempty"`
	ResourceType              string                           `json:"resource_type"`
	Relation                  string                           `json:"relation"`
	Scopes                    []string                         `json:"scopes"`
	AuthorizationDetailType   string                           `json:"authorization_detail_type,omitempty"`
	RequiresApprovedOperation bool                             `json:"requires_approved_operation,omitempty"`
	Condition                 *resourceAccessConditionResponse `json:"condition,omitempty"`
	Limits                    []resourceAccessLimitResponse    `json:"limits,omitempty"`
	TokenExchangeResources    []string                         `json:"token_exchange_resources,omitempty"`
}

type resourceAccessToolResponse struct {
	Impact               *permissionImpactResponse `json:"impact,omitempty"`
	ID                   string                    `json:"id,omitempty"`
	AssignmentResourceID string                    `json:"assignment_resource_id,omitempty"`
	Name                 string                    `json:"name"`
	DisplayName          string                    `json:"display_name"`
	ResourceIDArgument   string                    `json:"resource_id_argument,omitempty"`
}

// resourceAccessConditionResponse は条件の外部形である。version は式から導いたバージョンであり、
// 画面が編集の競合を検出するのに使う。
type resourceAccessConditionResponse struct {
	DenyWhen            string `json:"deny_when,omitempty"`
	RequireApprovalWhen string `json:"require_approval_when,omitempty"`
	ApprovalDetailType  string `json:"approval_detail_type,omitempty"`
	Version             string `json:"version"`
}

type resourceAccessLimitResponse struct {
	By            []oauthdomain.ResourceAccessLimitUnit `json:"by,omitempty"`
	MaxRequests   int                                   `json:"max_requests"`
	WindowSeconds int                                   `json:"window_seconds"`
}

func toResourceAccessRuleResponse(r oauthdomain.ResourceAccessRule) resourceAccessRuleResponse {
	out := resourceAccessRuleResponse{
		ResourceType: r.ResourceType, Relation: r.Relation, Scopes: r.Scopes,
		AuthorizationDetailType: r.AuthorizationDetailType, RequiresApprovedOperation: r.RequiresApprovedOperation,
		TokenExchangeResources: r.TokenExchangeResources,
	}
	if t := r.Tool; t != nil {
		out.Tool = &resourceAccessToolResponse{
			Impact: toPermissionImpactResponse(t.Impact), ID: t.ID, AssignmentResourceID: t.AssignmentResourceID,
			Name: t.Name, DisplayName: t.DisplayName, ResourceIDArgument: t.ResourceIDArgument,
		}
	}
	if c := r.Condition; c != nil {
		out.Condition = &resourceAccessConditionResponse{
			DenyWhen: c.DenyWhen, RequireApprovalWhen: c.RequireApprovalWhen, ApprovalDetailType: c.ApprovalDetailType,
			Version: c.Version(),
		}
	}
	if r.Limits != nil {
		out.Limits = make([]resourceAccessLimitResponse, len(r.Limits))
		for i, limit := range r.Limits {
			out.Limits[i] = resourceAccessLimitResponse{
				By: limit.By, MaxRequests: limit.MaxRequests, WindowSeconds: limit.WindowSeconds,
			}
		}
	}
	return out
}

// hostedMcpConfigurationResponse は IdMagic が代理する MCP サーバーの設定の外部形である。
type hostedMcpConfigurationResponse struct {
	UpstreamURL    string   `json:"upstream_url"`
	Authentication string   `json:"authentication"`
	ConnectorID    string   `json:"connector_id,omitempty"`
	AllowedOrigins []string `json:"allowed_origins,omitempty"`
}

func toHostedMcpConfigurationResponse(h *oauthdomain.HostedMcpConfiguration) *hostedMcpConfigurationResponse {
	if h == nil {
		return nil
	}
	return &hostedMcpConfigurationResponse{
		UpstreamURL: h.UpstreamURL, Authentication: h.Authentication, ConnectorID: h.ConnectorID, AllowedOrigins: h.AllowedOrigins,
	}
}

// authorizationDetailsSchemaResponse は authorization_details の型の検査規則の外部形である。
type authorizationDetailsSchemaResponse struct {
	Rules []authorizationDetailFieldRuleResponse `json:"rules"`
}

type authorizationDetailFieldRuleResponse struct {
	Name      string                                        `json:"name"`
	Semantics oauthdomain.AuthorizationDetailFieldSemantics `json:"semantics"`
	Required  bool                                          `json:"required"`
	Allowed   []string                                      `json:"allowed,omitempty"`
}

func toAuthorizationDetailsSchemaResponse(s oauthdomain.AuthorizationDetailsSchema) authorizationDetailsSchemaResponse {
	out := authorizationDetailsSchemaResponse{}
	if s.Rules != nil {
		out.Rules = make([]authorizationDetailFieldRuleResponse, len(s.Rules))
		for i, rule := range s.Rules {
			out.Rules[i] = authorizationDetailFieldRuleResponse{
				Name: rule.Name, Semantics: rule.Semantics, Required: rule.Required, Allowed: rule.Allowed,
			}
		}
	}
	return out
}
