package handlers_http

import (
	"time"

	"github.com/ambi/idmagic/idmagic/applicationcatalog/internal/templates"
	claimdomain "github.com/ambi/idmagic/idmagic/claimmapping/domain"
	policydomain "github.com/ambi/idmagic/idmagic/signinpolicy/domain"
	policyusecases "github.com/ambi/idmagic/idmagic/signinpolicy/usecases"
)

// claimMappingRuleResponse は claim 規則の外部形であり、OIDC、WS-Fed、SAML の設定と
// テンプレートの表示が共有する。
type claimMappingRuleResponse struct {
	ClaimType  string                         `json:"claim_type"`
	Source     claimdomain.ClaimMappingSource `json:"source"`
	SourceKey  string                         `json:"source_key,omitempty"`
	FixedValue string                         `json:"fixed_value,omitempty"`
	Required   bool                           `json:"required,omitempty"`
}

// nonNilRules は claim 規則を写し、nil を空の配列に正規化する。claim 規則を持たない
// RP/SP の JSON が null ではなく [] になり、UI 側の .length 参照が安全になる。
func nonNilRules(rules []claimdomain.ClaimMappingRule) []claimMappingRuleResponse {
	out := make([]claimMappingRuleResponse, len(rules))
	for i, rule := range rules {
		out[i] = claimMappingRuleResponse{
			ClaimType: rule.ClaimType, Source: rule.Source, SourceKey: rule.SourceKey,
			FixedValue: rule.FixedValue, Required: rule.Required,
		}
	}
	return out
}

// appSignInPolicyResponse はアプリのサインインポリシーの外部形である。
type appSignInPolicyResponse struct {
	TenantID      string                    `json:"tenant_id"`
	ApplicationID string                    `json:"application_id"`
	Rules         []policyusecases.RuleView `json:"rules"`
	CreatedAt     time.Time                 `json:"created_at"`
	UpdatedAt     time.Time                 `json:"updated_at"`
}

// tenantDefaultSignInPolicyResponse はテナントの既定のサインインポリシーの外部形である。
type tenantDefaultSignInPolicyResponse struct {
	TenantID  string                    `json:"tenant_id"`
	Rules     []policyusecases.RuleView `json:"rules"`
	CreatedAt time.Time                 `json:"created_at"`
	UpdatedAt time.Time                 `json:"updated_at"`
}

func toAppSignInPolicyResponse(p *policydomain.AppSignInPolicy) *appSignInPolicyResponse {
	if p == nil {
		return nil
	}
	return &appSignInPolicyResponse{
		TenantID: p.TenantID, ApplicationID: p.ApplicationID, Rules: policyusecases.RuleViews(p.Rules),
		CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt,
	}
}

func toTenantDefaultSignInPolicyResponse(p *policydomain.TenantDefaultSignInPolicy) *tenantDefaultSignInPolicyResponse {
	if p == nil {
		return nil
	}
	return &tenantDefaultSignInPolicyResponse{
		TenantID: p.TenantID, Rules: policyusecases.RuleViews(p.Rules), CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt,
	}
}

// templateTextResponse はテンプレートの日英の文言の外部形である。
type templateTextResponse struct {
	Ja string `json:"ja"`
	En string `json:"en"`
}

type templateInputResponse struct {
	Key     string                `json:"key"`
	Label   templateTextResponse  `json:"label"`
	Help    templateTextResponse  `json:"help"`
	Format  templates.InputFormat `json:"format"`
	Example string                `json:"example"`
}

func toTemplateTextResponse(t templates.Text) templateTextResponse {
	return templateTextResponse{Ja: t.Ja, En: t.En}
}

// toTemplateInputResponses はテンプレートの入力を写し、nil を空の配列に正規化する。
func toTemplateInputResponses(inputs []templates.Input) []templateInputResponse {
	out := make([]templateInputResponse, len(inputs))
	for i, input := range inputs {
		out[i] = templateInputResponse{
			Key: input.Key, Label: toTemplateTextResponse(input.Label), Help: toTemplateTextResponse(input.Help),
			Format: input.Format, Example: input.Example,
		}
	}
	return out
}
