package usecases

import (
	"context"
	"testing"
	"time"

	"github.com/ambi/idmagic/backend/idmanagement"
	idmdomain "github.com/ambi/idmagic/backend/idmanagement/domain"
	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	oauth2memory "github.com/ambi/idmagic/backend/oauth2/internal/db_memory"
	"github.com/ambi/idmagic/backend/shared/kernel"
)

//spec:covers REQ-OAUTH2-060: 本人が Agent のクライアントに与えた同意は、その同意で直接発行したトークンの、その Agent による代行だけを許す。ほかのクライアントで得たトークン、交換を経たトークン、同意を超えるスコープ、撤回した同意、ほかの Agent の代行は許さない
func TestConsentToTheAgentClientPermitsOnlyThatAgentsDirectTokens(t *testing.T) {
	const agentClient, plainClient = "agent-client", "plain-client"
	for name, tc := range map[string]struct {
		client        string
		scopes        []string
		revoked       bool
		exchanged     bool
		anotherActing bool
		allowed       bool
	}{
		"同意で直接得たトークン":         {client: agentClient, scopes: []string{"read", "mcp.read"}, allowed: true},
		"ほかのクライアントで得たトークン":    {client: plainClient, scopes: []string{"read", "mcp.read"}},
		"交換を経たトークン":           {client: agentClient, scopes: []string{"read", "mcp.read"}, exchanged: true},
		"同意を超えるスコープ":          {client: agentClient, scopes: []string{"mcp.read"}},
		"撤回した同意":              {client: agentClient, scopes: []string{"read", "mcp.read"}, revoked: true},
		"ほかの Agent が交換するトークン": {client: agentClient, scopes: []string{"read", "mcp.read"}, anotherActing: true},
	} {
		t.Run(name, func(t *testing.T) {
			subject := dpopSubject()
			subject.ClientID, subject.AgentID = tc.client, "A1"
			if tc.exchanged {
				subject.Act = map[string]any{"sub": agentClient}
			}
			c := newGrantCase(t, subject)
			c.deps.AgentRepo = idmanagement.NewMemoryModule().AgentRepo
			seedSupervisionAgent(t, c.deps.AgentRepo, "A1", agentClient, idmdomain.AgentKindAutonomous)
			if tc.anotherActing {
				seedSupervisionAgent(t, c.deps.AgentRepo, "A2", "client", idmdomain.AgentKindAutonomous)
			}
			consents := oauth2memory.NewConsentRepository()
			c.deps.Consents = consents
			// ほかのクライアントへの同意も置き、クライアントの同意があるだけでは通らないことを確かめる。
			for _, clientID := range []string{agentClient, plainClient} {
				consent := &oauthdomain.Consent{
					UserID: "user-1", ClientID: clientID, Scopes: tc.scopes, State: oauthdomain.ConsentGranted,
					GrantedAt: c.now, ExpiresAt: c.now.Add(time.Hour),
				}
				if err := consents.Save(context.Background(), kernel.DefaultTenantID, consent); err != nil {
					t.Fatal(err)
				}
			}
			if tc.revoked {
				if err := consents.Revoke(context.Background(), kernel.DefaultTenantID, "user-1", agentClient, c.now); err != nil {
					t.Fatal(err)
				}
			}
			_, err := c.exchange()
			if tc.allowed {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			requireOAuthCode(t, err, "invalid_grant")
			if c.deps.TokenIssuer.(*recordingIssuer).calls != 0 {
				t.Fatal("代行の付与なしにトークンを発行した")
			}
		})
	}
}
