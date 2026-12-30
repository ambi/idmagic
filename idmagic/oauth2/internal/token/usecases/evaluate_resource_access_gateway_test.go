package usecases

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/oauth2/testing_oauth2"

	accessports "github.com/ambi/idmagic/idmagic/accesscontrol/ports"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	pgstore "github.com/ambi/idmagic/idmagic/oauth2/internal/testing_pgstore"
)

//spec:covers REQ-OAUTH2-062, REQ-OAUTH2-143: 認証したクライアントを登録に持ち、resource が一致する有効な MCP サーバーだけを評価する
func TestEvaluateResourceAccessResolvesTheRegisteredServer(t *testing.T) {
	for name, tc := range map[string]struct {
		server func(*oauthdomain.McpResourceServer)
		in     func(*ResourceAccessRequest)
	}{
		"クライアントのない登録":     {server: func(s *oauthdomain.McpResourceServer) { s.ClientID = "" }},
		"クライアントのない登録と空の値": {server: func(s *oauthdomain.McpResourceServer) { s.ClientID = "" }, in: func(r *ResourceAccessRequest) { r.ClientID = "" }},
		"無効化した登録":         {server: func(s *oauthdomain.McpResourceServer) { s.State = oauthdomain.McpResourceServerDisabled }},
		"別のテナントの登録":       {in: func(r *ResourceAccessRequest) { r.TenantID = pgstore.ID("tenant-b") }},
		"resource がない":    {in: func(r *ResourceAccessRequest) { r.Resource = "" }},
		"登録のない resource":  {in: func(r *ResourceAccessRequest) { r.Resource = "https://missing.example/" }},
		"別のクライアント":        {in: func(r *ResourceAccessRequest) { r.ClientID = "other-client" }},
	} {
		t.Run(name, func(t *testing.T) {
			servers := evalServer(t)
			if tc.server != nil {
				server, err := servers.FindByID(context.Background(), evalTenant, evalServerID)
				if err != nil {
					t.Fatal(err)
				}
				tc.server(server)
				if err := testing_oauth2.PutMcpResourceServer(context.Background(), servers, server); err != nil {
					t.Fatal(err)
				}
			}
			in := evalRequest()
			if tc.in != nil {
				tc.in(&in)
			}
			relations := &evalRelations{decision: accessports.RelationDecision{Permitted: true}}
			decision, err := EvaluateResourceAccess(context.Background(), ResourceAccessDeps{
				Servers: servers, Tokens: evalTokens{result: evalAgentToken()}, Relations: relations, Approvals: pgstore.NewApprovalRequestStore(t),
			}, in, time.Now())
			if !errors.Is(err, ErrResourceServerNotRegistered) || decision.Permitted || len(relations.got) != 0 {
				t.Fatalf("decision=%+v err=%v checks=%+v", decision, err, relations.got)
			}
		})
	}
}
