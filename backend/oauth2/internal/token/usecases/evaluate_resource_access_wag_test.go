package usecases

import (
	"context"
	"testing"

	accessports "github.com/ambi/idmagic/backend/accesscontrol/ports"
	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	oauthports "github.com/ambi/idmagic/backend/oauth2/ports"
)

func externalWorkloadToken(sub string) *oauthports.IntrospectionResult {
	return &oauthports.IntrospectionResult{
		Active: true, JTI: "jti-" + sub, Sub: sub, ClientID: sub, Scope: "docs:read", Aud: []string{evalResource},
		PrincipalType: oauthdomain.PrincipalTypeExternalWorkload,
		WAG:           &oauthdomain.WAGIssuance{ProviderID: "p1", PolicyID: "pol1", ProviderRevision: 1},
	}
}

//spec:covers REQ-OAUTH2-115: 関係の判定へ発行ポリシーを主体、行為者なしで渡し、Agent の単位の上限を外部主体ごとに数え、利用者の上限を適用しない
func TestExternalWorkloadEvaluationUsesThePolicyAndCountsPerWorkload(t *testing.T) {
	agentLimit := oauthdomain.ResourceAccessLimit{By: []oauthdomain.ResourceAccessLimitUnit{oauthdomain.ResourceAccessLimitByAgent}, MaxRequests: 1, WindowSeconds: 60}
	userLimit := oauthdomain.ResourceAccessLimit{By: []oauthdomain.ResourceAccessLimitUnit{oauthdomain.ResourceAccessLimitByUser}, MaxRequests: 1, WindowSeconds: 30}
	rule := limitedRule(agentLimit, userLimit)
	limiter := newRecordingLimiter()
	relations := &evalRelations{decision: accessports.RelationDecision{Permitted: true}}
	evaluate := func(token *oauthports.IntrospectionResult) ResourceAccessDecision {
		t.Helper()
		decision, err := EvaluateResourceAccess(context.Background(), ResourceAccessDeps{
			Servers: evalServer(t, rule), Tokens: evalTokens{result: token}, Relations: relations, Limiter: limiter,
		}, evalRequest(), limitNow)
		if err != nil {
			t.Fatal(err)
		}
		return decision
	}
	if decision := evaluate(externalWorkloadToken("wag:one")); !decision.Permitted {
		t.Fatalf("first call: %+v", decision)
	}
	check := relations.got[0]
	if check.Subject != (accessports.PrincipalRef{Type: oauthdomain.PrincipalTypeWAGPolicy, ID: "p1/pol1"}) || len(check.Actors) != 0 {
		t.Fatalf("relation check = %+v", check)
	}
	if decision := evaluate(externalWorkloadToken("wag:one")); decision.Permitted || decision.Reasons[0] != oauthdomain.ReasonLimitExceeded {
		t.Fatalf("second call of the same workload: %+v", decision)
	}
	if decision := evaluate(externalWorkloadToken("wag:two")); !decision.Permitted {
		t.Fatalf("another workload of the same policy: %+v", decision)
	}
	for _, window := range limiter.windows {
		if window == userLimit.WindowSeconds {
			t.Fatal("a user limit was counted for an external workload")
		}
	}
}

//spec:covers REQ-OAUTH2-115: 承認が要る操作は起票せず approval_required で拒否し、交換の許可を求める評価には許可を出さない
func TestExternalWorkloadGetsNoApprovalOrExchangeGrant(t *testing.T) {
	approvals := approvedStore(t, limitNow)
	in := approvedRequest("key", `{"amount":1}`)
	in.ApprovalStart = true
	decision, err := EvaluateResourceAccess(evalTenantContext(), ResourceAccessDeps{
		Servers: evalServer(t, approvedRule()), Tokens: evalTokens{result: externalWorkloadToken("wag:one")},
		Relations: &evalRelations{decision: accessports.RelationDecision{Permitted: true}}, Approvals: approvals,
		ApprovalURL: "https://idp.example/account/approvals",
	}, in, limitNow)
	if err != nil || decision.Permitted || decision.StartedApproval != nil || decision.Reasons[0] != oauthdomain.ReasonApprovalRequired {
		t.Fatalf("approval: decision=%+v err=%v", decision, err)
	}

	exchange := evalRule
	exchange.TokenExchangeResources = []string{"https://downstream.example/"}
	request := evalRequest()
	request.TokenExchangeResource = "https://downstream.example/"
	grants := &recordingGrantStore{}
	decision, err = EvaluateResourceAccess(context.Background(), ResourceAccessDeps{
		Servers: evalServer(t, exchange), Tokens: evalTokens{result: externalWorkloadToken("wag:one")},
		Relations: &evalRelations{decision: accessports.RelationDecision{Permitted: true}}, Grants: grants,
	}, request, limitNow)
	if err != nil || decision.Permitted || decision.TokenExchangeGrant != "" || decision.Reasons[0] != oauthdomain.ReasonTokenExchangeNotPermitted || grants.saved != 0 {
		t.Fatalf("exchange: decision=%+v err=%v saved=%d", decision, err, grants.saved)
	}
}

type recordingGrantStore struct {
	failingGrantStore
	saved int
}

func (s *recordingGrantStore) Save(context.Context, string, oauthdomain.TokenExchangeGrant) error {
	s.saved++
	return nil
}
