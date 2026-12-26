package usecases

import (
	"testing"
	"time"

	accessports "github.com/ambi/idmagic/idmagic/accesscontrol/ports"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
)

func externalWorkloadToken(sub string) *oauthports.IntrospectionResult {
	return &oauthports.IntrospectionResult{
		Active: true, JTI: "jti-" + sub, Sub: sub, ClientID: sub, Scope: "docs:read docs:write", Aud: []string{evalResource},
		PrincipalType: oauthdomain.PrincipalTypeExternalWorkload,
		WAG:           &oauthdomain.WAGIssuance{ProviderID: "p1", PolicyID: "pol1", ProviderRevision: 1},
	}
}

//spec:covers REQ-OAUTH2-115: 関係の判定へ発行ポリシーを主体、行為者なしで渡し、承認が要る操作は起票せず approval_required で拒否する
func TestExternalWorkloadGetsNoApproval(t *testing.T) {
	now := time.Now().UTC()
	approvals := approvedStore(t, now)
	relations := &evalRelations{decision: accessports.RelationDecision{Permitted: true}}
	in := approvedRequest("key", `{"amount":1}`)
	in.ApprovalStart = true
	decision, err := EvaluateResourceAccess(evalTenantContext(), ResourceAccessDeps{
		Servers: evalServer(t), Tokens: evalTokens{result: externalWorkloadToken("wag:one")},
		Relations: relations, Approvals: approvals,
		ApprovalURL: "https://idp.example/account/approvals",
	}, in, now)
	if err != nil || decision.Permitted || decision.StartedApproval != nil || decision.Reasons[0] != oauthdomain.ReasonApprovalRequired {
		t.Fatalf("approval: decision=%+v err=%v", decision, err)
	}
	check := relations.got[0]
	if check.Subject != (accessports.PrincipalRef{Type: oauthdomain.PrincipalTypeWAGPolicy, ID: "p1/pol1"}) || len(check.Actors) != 0 {
		t.Fatalf("relation check = %+v", check)
	}
}
