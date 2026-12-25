package usecases

import (
	"context"

	agentports "github.com/ambi/idmagic/backend/idmanagement/agent/ports"
	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	oauthports "github.com/ambi/idmagic/backend/oauth2/ports"
)

// agentConsent は、本人が Agent のクライアントに認可画面で与えた同意である。その同意で得たトークンについてだけ、
// Agent への代行の付与の代わりになる (REQ-OAUTH2-060)。ゼロ値は、代わりになる同意がないことを表す。
type agentConsent struct {
	agentID string
	consent *oauthdomain.Consent
}

// consentToAgentClient は、clientID に束縛した Agent と、sub がそのクライアントに与えた同意を返す。
func consentToAgentClient(
	ctx context.Context, consents oauthports.ConsentRepository, agents agentports.AgentRepository, tenantID, sub, clientID string,
) (agentConsent, error) {
	if consents == nil || agents == nil || clientID == "" {
		return agentConsent{}, nil
	}
	agent, err := agents.FindByClientID(ctx, tenantID, clientID)
	if err != nil || agent == nil {
		return agentConsent{}, err
	}
	consent, err := consents.Find(ctx, tenantID, sub, clientID)
	if err != nil || consent == nil {
		return agentConsent{}, err
	}
	return agentConsent{agentID: agent.ID, consent: consent}, nil
}

// grants は、agentID の代行を許し得る付与を返す。
func (c agentConsent) grants(delegation *oauthdomain.Consent, agentID string) []*oauthdomain.Consent {
	var out []*oauthdomain.Consent
	if delegation != nil {
		out = append(out, delegation)
	}
	if c.consent != nil && c.agentID == agentID {
		out = append(out, c.consent)
	}
	return out
}

// originalActor は、act の連鎖の最も内側の行為者を返す。登録済みの Gateway の交換は、元のトークンのクライアントを
// そこに置く (REQ-OAUTH2-048)。
func originalActor(act map[string]any) string {
	for {
		nested, ok := act["act"].(map[string]any)
		if !ok {
			sub, _ := act["sub"].(string)
			return sub
		}
		act = nested
	}
}
