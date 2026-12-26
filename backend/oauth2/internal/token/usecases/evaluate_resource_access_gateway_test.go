package usecases

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	accessports "github.com/ambi/idmagic/backend/accesscontrol/ports"
	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	"github.com/ambi/idmagic/backend/oauth2/internal/db_memory"
	oauthports "github.com/ambi/idmagic/backend/oauth2/ports"
	"github.com/ambi/idmagic/backend/shared/protocol/mcp/rules"
)

const aggregateResource = "https://idp.example/mcp/all"

// aggregateRepos は rs-1 を上流 docs に、rs-all を集約 all に持つマネージド型の Gateway を置く。
func aggregateRepos(t *testing.T, members ...oauthdomain.McpGatewayAggregationMember) (oauthports.McpResourceServerRepository, oauthports.McpGatewayRepository) {
	t.Helper()
	servers := evalServer(t)
	if err := servers.Save(context.Background(), &oauthdomain.McpResourceServer{
		TenantID: evalTenant, ID: "rs-all", Resource: aggregateResource, Name: "all", Scopes: []string{"docs:read", "docs:write"},
		State: oauthdomain.McpResourceServerActive,
	}); err != nil {
		t.Fatal(err)
	}
	if len(members) == 0 {
		members = []oauthdomain.McpGatewayAggregationMember{{UpstreamPath: "docs"}}
	}
	gateways := db_memory.NewMcpGatewayRepository()
	if err := gateways.Create(context.Background(), &oauthdomain.McpGateway{
		TenantID: evalTenant, ID: "gateway-1", Name: "gateway", Hosting: oauthdomain.McpGatewayManaged, ClientID: evalClient,
		Upstreams: []oauthdomain.McpGatewayUpstream{
			{Path: "docs", ResourceServerID: "rs-1", UpstreamURL: "https://docs.example/mcp", Authentication: "upstream_oauth", ConnectorID: "c"},
			{Path: "other", ResourceServerID: "rs-other", UpstreamURL: "https://other.example/mcp", Authentication: "upstream_oauth", ConnectorID: "c"},
		},
		Aggregations: []oauthdomain.McpGatewayAggregation{{Path: "all", ResourceServerID: "rs-all", Members: members}},
	}); err != nil {
		t.Fatal(err)
	}
	return servers, gateways
}

//spec:covers REQ-OAUTH2-062: Gateway のクライアントの Gateway の上流か集約のうち、resource が一致する有効な接続先だけを評価する
func TestEvaluateResourceAccessResolvesTheGatewayUpstream(t *testing.T) {
	disabled := evalServer(t)
	if err := disabled.Save(context.Background(), &oauthdomain.McpResourceServer{
		TenantID: evalTenant, ID: "rs-1", Resource: evalResource, Name: "rs", Scopes: []string{"docs:read"},
		State: oauthdomain.McpResourceServerDisabled,
	}); err != nil {
		t.Fatal(err)
	}
	unbound := evalServer(t)
	if err := unbound.Save(context.Background(), &oauthdomain.McpResourceServer{
		TenantID: evalTenant, ID: "rs-2", Resource: "https://unbound.example/", Name: "unbound", Scopes: []string{},
		State: oauthdomain.McpResourceServerActive,
	}); err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		servers  oauthports.McpResourceServerRepository
		gateways oauthports.McpGatewayRepository
		mutate   func(*ResourceAccessRequest)
	}{
		"Gateway のないクライアント": {evalServer(t), db_memory.NewMcpGatewayRepository(), nil},
		"resource がない":      {evalServer(t), evalGateway(t, ""), func(r *ResourceAccessRequest) { r.Resource = "" }},
		"登録のない resource":    {evalServer(t), evalGateway(t, ""), func(r *ResourceAccessRequest) { r.Resource = "https://missing.example/" }},
		"Gateway が中継しない接続先": {unbound, evalGateway(t, ""), func(r *ResourceAccessRequest) { r.Resource = "https://unbound.example/" }},
		"無効化した接続先":          {disabled, evalGateway(t, ""), nil},
		"別のクライアント":          {evalServer(t), evalGateway(t, ""), func(r *ResourceAccessRequest) { r.ClientID = "other-client" }},
	} {
		t.Run(name, func(t *testing.T) {
			relations := &evalRelations{decision: accessports.RelationDecision{Permitted: true}}
			in := evalRequest()
			if tc.mutate != nil {
				tc.mutate(&in)
			}
			decision, err := EvaluateResourceAccess(context.Background(), ResourceAccessDeps{
				Servers: tc.servers, Gateways: tc.gateways, Tokens: evalTokens{result: evalAgentToken()}, Relations: relations,
			}, in, time.Now())
			if !errors.Is(err, ErrResourceServerNotRegistered) || decision.Permitted || len(relations.got) != 0 {
				t.Fatalf("decision=%+v err=%v checks=%+v", decision, err, relations.got)
			}
		})
	}
}

// stageByServer は接続先ごとに割当の有無を返す関係の判定である。
type stageByServer struct {
	denied map[string]bool
	got    []string
}

func (s *stageByServer) CheckRelation(_ context.Context, check accessports.RelationCheck) (accessports.RelationDecision, error) {
	s.got = append(s.got, check.ResourceID)
	if s.denied[check.ResourceID] {
		return accessports.RelationDecision{Reasons: []string{reasonOperationAssignmentRequired}}, nil
	}
	return accessports.RelationDecision{Permitted: true}, nil
}

func aggregateRequest() ResourceAccessRequest {
	in := evalRequest()
	in.ResourceID = "search"
	in.AggregateResource, in.AggregateToolName = aggregateResource, "docs_search"
	return in
}

func aggregateToken() *oauthports.IntrospectionResult {
	token := evalAgentToken()
	token.Aud = []string{aggregateResource}
	return token
}

//spec:covers REQ-OAUTH2-131: 集約の tools/call は、提示トークンの aud が集約の接続先を含み、集約と上流の両方の割当があるときだけ許可する
func TestEvaluateAggregatedToolCallRequiresBothAssignments(t *testing.T) {
	servers, gateways := aggregateRepos(t)
	evaluate := func(token *oauthports.IntrospectionResult, relations accessports.RelationChecker, in ResourceAccessRequest) (ResourceAccessDecision, error) {
		return EvaluateResourceAccess(context.Background(), ResourceAccessDeps{
			Servers: servers, Gateways: gateways, Tokens: evalTokens{result: token}, Relations: relations,
		}, in, time.Now())
	}
	both := &stageByServer{}
	decision, err := evaluate(aggregateToken(), both, aggregateRequest())
	if err != nil || !decision.Permitted || !slices.Equal(both.got, []string{"rs-1", "rs-all"}) {
		t.Fatalf("both assigned: %+v %v checks=%v", decision, err, both.got)
	}
	for name, denied := range map[string]string{"上流の割当がない": "rs-1", "集約の割当がない": "rs-all"} {
		decision, err := evaluate(aggregateToken(), &stageByServer{denied: map[string]bool{denied: true}}, aggregateRequest())
		if err != nil || decision.Permitted {
			t.Errorf("%s: %+v %v", name, decision, err)
		}
	}
	// 上流宛てのトークンは集約の URL では使えない。
	upstreamToken := evalAgentToken()
	if decision, err := evaluate(upstreamToken, &stageByServer{}, aggregateRequest()); err != nil || decision.Permitted ||
		!slices.Equal(decision.Reasons, []string{oauthdomain.ReasonTokenRejected}) {
		t.Fatalf("upstream token: %+v %v", decision, err)
	}
}

//spec:covers REQ-OAUTH2-131: 集約に載らない上流への評価は、集約の接続先の評価として扱わない
func TestEvaluateAggregatedRequestRejectsUnlistedUpstream(t *testing.T) {
	servers, gateways := aggregateRepos(t, oauthdomain.McpGatewayAggregationMember{UpstreamPath: "other"})
	_, err := EvaluateResourceAccess(context.Background(), ResourceAccessDeps{
		Servers: servers, Gateways: gateways, Tokens: evalTokens{result: aggregateToken()}, Relations: &stageByServer{},
	}, aggregateRequest(), time.Now())
	if !errors.Is(err, ErrResourceServerNotRegistered) {
		t.Fatalf("err = %v", err)
	}
}

//spec:covers REQ-OAUTH2-131: 集約の承認の明細は、集約の接続先と名前空間付きのツール名で示す
func TestAggregatedApprovalRemediationNamesTheAggregate(t *testing.T) {
	servers, gateways := aggregateRepos(t)
	in := aggregateRequest()
	in.OperationParameters = `{"q":"x"}`
	in.GatewayRule = gatewayRule(rules.RequireApproval)
	decision, err := EvaluateResourceAccess(context.Background(), ResourceAccessDeps{
		Servers: servers, Gateways: gateways, Tokens: evalTokens{result: aggregateToken()}, Relations: &stageByServer{},
	}, in, time.Now())
	if err != nil || decision.Permitted || len(decision.Remediation) != 1 {
		t.Fatalf("decision=%+v err=%v", decision, err)
	}
	detail := decision.Remediation[0]
	if !slices.Equal(detail.Locations, []string{aggregateResource}) || detail.Identifier != "docs_search" || detail.Type != oauthdomain.ApprovedOperationDetailType {
		t.Fatalf("remediation=%+v", detail)
	}
}
