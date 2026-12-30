package usecases

import (
	"context"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/oauth2/testing_oauth2"

	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	"github.com/ambi/idmagic/idmagic/idmanagement"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	pgstore "github.com/ambi/idmagic/idmagic/oauth2/internal/testing_pgstore"
	"github.com/ambi/idmagic/idmagic/shared/kernel"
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
		"同意で直接得たトークン":         {client: agentClient, scopes: []string{"read", "write"}, allowed: true},
		"ほかのクライアントで得たトークン":    {client: plainClient, scopes: []string{"read", "write"}},
		"交換を経たトークン":           {client: agentClient, scopes: []string{"read", "write"}, exchanged: true},
		"同意を超えるスコープ":          {client: agentClient, scopes: []string{"write"}},
		"撤回した同意":              {client: agentClient, scopes: []string{"read", "write"}, revoked: true},
		"ほかの Agent が交換するトークン": {client: agentClient, scopes: []string{"read", "write"}, anotherActing: true},
	} {
		t.Run(name, func(t *testing.T) {
			subject := dpopSubject()
			subject.ClientID, subject.AgentID = tc.client, pgstore.ID("A1")
			if tc.exchanged {
				subject.Act = map[string]any{"sub": agentClient}
			}
			c := newGrantCase(t, subject)
			c.deps.AgentRepo = idmanagement.NewPostgresModule(pgstore.DB(t)).AgentRepo
			seedSupervisionAgent(t, c.deps.AgentRepo, pgstore.ID("A1"), agentClient, idmdomain.AgentKindAutonomous)
			if tc.anotherActing {
				seedSupervisionAgent(t, c.deps.AgentRepo, pgstore.ID("A2"), "client", idmdomain.AgentKindAutonomous)
			}
			pgstore.SeedUsers(t, kernel.DefaultTenantID, pgstore.ID("user-1"))
			pgstore.SeedClients(t, kernel.DefaultTenantID, plainClient)
			consents := pgstore.NewConsentRepository(t)
			c.deps.Consents = consents
			// ほかのクライアントへの同意も置き、クライアントの同意があるだけでは通らないことを確かめる。
			for _, clientID := range []string{agentClient, plainClient} {
				consent := &oauthdomain.Consent{
					UserID: pgstore.ID("user-1"), ClientID: clientID, Scopes: tc.scopes, State: oauthdomain.ConsentGranted,
					GrantedAt: c.now, ExpiresAt: c.now.Add(time.Hour),
				}
				if err := testing_oauth2.PutConsent(testing_tenant.Default(context.Background()), consents, kernel.DefaultTenantID, consent); err != nil {
					t.Fatal(err)
				}
			}
			if tc.revoked {
				if _, err := consents.Revoke(testing_tenant.Default(context.Background()), kernel.DefaultTenantID, pgstore.ID("user-1"), agentClient, c.now); err != nil {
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
