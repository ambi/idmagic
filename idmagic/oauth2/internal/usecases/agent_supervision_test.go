package usecases_test

import (
	"context"
	"errors"
	"testing"
	"time"

	agentports "github.com/ambi/idmagic/idmagic/idmanagement/agent/ports"

	"github.com/ambi/idmagic/idmagic/idmanagement"
	pgstore "github.com/ambi/idmagic/idmagic/oauth2/internal/testing_pgstore"

	agentdomain "github.com/ambi/idmagic/idmagic/idmanagement/agent/domain"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	oauthusecases "github.com/ambi/idmagic/idmagic/oauth2/internal/usecases"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

// 承認を記録しない発行経路を通ってよいのは autonomous と確認できた Agent だけで、
// 判定は区分の否定形で行う。
//
// 列挙を網羅するだけのテストは未知の値を通してしまうので、区分そのものを未知の値で踏む。
//
//spec:covers EX-OAUTH2-050-02, EX-OAUTH2-050-03: autonomous だけが承認なしで通り、既知のどの値でもない区分は承認が必要な側へ倒れる。
func TestAgentRequiresHumanApproval(t *testing.T) {
	cases := []struct {
		name string
		kind idmdomain.AgentKind
		want bool
	}{
		{"Autonomous", idmdomain.AgentKindAutonomous, false},
		{"Supervised", idmdomain.AgentKindSupervised, true},
		{"UnknownKindFailsClosed", idmdomain.AgentKind("mystery"), true},
		{"EmptyKindFailsClosed", idmdomain.AgentKind(""), true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			agent := &agentdomain.Agent{ID: pgstore.ID("agent_1"), Kind: tc.kind}
			if got := oauthusecases.AgentRequiresHumanApproval(agent); got != tc.want {
				t.Fatalf("kind %q: expected %v, got %v", tc.kind, tc.want, got)
			}
		})
	}

	t.Run("NoAgentIsUnaffected", func(t *testing.T) {
		if oauthusecases.AgentRequiresHumanApproval(nil) {
			t.Fatal("expected a client with no bound agent to need no approval")
		}
	})
}

// 未知の区分は読んだ値のまま記録して拒否し、どの Agent も束縛されていないクライアントは
// 区分の判定を行わずに通る。
//
//spec:covers EX-OAUTH2-050-01, EX-OAUTH2-050-03, EX-OAUTH2-050-04: 承認を記録しない発行経路は Supervised な Agent を unauthorized_client で拒否してトークンを発行せず、判断の根拠とした区分を AgentApprovalRequired へ残す。
func TestResolveIssuableAgentWithoutApproval(t *testing.T) {
	ctx := tenantContext(tenancydomain.DefaultTenantID)
	now := time.Now().UTC()

	seed := func(t *testing.T, kind idmdomain.AgentKind) (oauthusecases.AgentIssuanceDeps, *[]spec.DomainEvent) {
		t.Helper()
		module := idmanagement.NewPostgresModule(pgstore.DB(t)) //nolint:contextcheck // DB はテストの文脈から自分の文脈を作る。
		agentRepo, userRepo := module.AgentRepo, module.UserRepo
		pgstore.SeedClients(t, tenancydomain.DefaultTenantID, "agent_client") //nolint:contextcheck // DB はテストの文脈から自分の文脈を作る。
		if err := userRepo.Save(ctx, &userdomain.User{
			ID: pgstore.ID("owner_1"), TenantID: tenancydomain.DefaultTenantID, PreferredUsername: "owner_1",
			Lifecycle: userdomain.UserLifecycle{Status: idmdomain.UserStatusActive, StatusChangedAt: &now},
			CreatedAt: now, UpdatedAt: now,
		}); err != nil {
			t.Fatalf("seed owner: %v", err)
		}
		if err := agentRepo.Save(ctx, &agentdomain.Agent{
			ID: pgstore.ID("agent_1"), TenantID: tenancydomain.DefaultTenantID, Name: "agent_1",
			Kind: kind, OwnerUserID: pgstore.ID("owner_1"), Status: idmdomain.AgentStatusActive,
			CreatedAt: now, UpdatedAt: now,
		}); err != nil {
			t.Fatalf("seed agent: %v", err)
		}
		if _, err := agentRepo.AddBinding(ctx, &agentdomain.AgentCredentialBinding{
			AgentID: pgstore.ID("agent_1"), ClientID: "agent_client", CreatedAt: now,
		}); err != nil {
			t.Fatalf("seed binding: %v", err)
		}
		events := &[]spec.DomainEvent{}
		return oauthusecases.AgentIssuanceDeps{
			AgentRepo: agentRepo, UserRepo: userRepo,
			Emit: func(e spec.DomainEvent) { *events = append(*events, e) },
		}, events
	}

	t.Run("SupervisedRejected", func(t *testing.T) {
		deps, events := seed(t, idmdomain.AgentKindSupervised)
		_, err := oauthusecases.ResolveIssuableAgentWithoutApproval(ctx, deps, "agent_client", "client_credentials", now)
		var oauthErr *oauthusecases.OAuthError
		if !errors.As(err, &oauthErr) || oauthErr.Code != "unauthorized_client" {
			t.Fatalf("expected unauthorized_client, got %v", err)
		}
		if len(*events) != 1 {
			t.Fatalf("expected one audit event, got %d", len(*events))
		}
		required, ok := (*events)[0].(*oauthdomain.AgentApprovalRequired)
		if !ok {
			t.Fatalf("expected AgentApprovalRequired, got %T", (*events)[0])
		}
		if required.AgentID != pgstore.ID("agent_1") || required.ClientID != "agent_client" ||
			required.Kind != string(idmdomain.AgentKindSupervised) || required.GrantType != "client_credentials" {
			t.Fatalf("audit event lost the grounds of the decision: %+v", required)
		}
	})

	t.Run("UnknownKindRecordsTheValueAsRead", func(t *testing.T) {
		deps, events := seed(t, idmdomain.AgentKindAutonomous)
		deps.AgentRepo = unknownKindAgents{deps.AgentRepo}
		if _, err := oauthusecases.ResolveIssuableAgentWithoutApproval(ctx, deps, "agent_client", "client_credentials", now); err == nil {
			t.Fatal("expected an unknown kind to fail closed")
		}
		required, ok := (*events)[0].(*oauthdomain.AgentApprovalRequired)
		if !ok || required.Kind != "mystery" {
			t.Fatalf("expected the kind to be recorded as read, got %+v", (*events)[0])
		}
	})

	t.Run("AutonomousIssues", func(t *testing.T) {
		deps, events := seed(t, idmdomain.AgentKindAutonomous)
		agent, err := oauthusecases.ResolveIssuableAgentWithoutApproval(ctx, deps, "agent_client", "client_credentials", now)
		if err != nil {
			t.Fatalf("expected an autonomous agent to be unaffected: %v", err)
		}
		if agent == nil || agent.ID != pgstore.ID("agent_1") {
			t.Fatalf("expected the bound agent, got %v", agent)
		}
		if len(*events) != 0 {
			t.Fatalf("expected no refusal event, got %v", *events)
		}
	})

	t.Run("UnboundClientIsUnaffected", func(t *testing.T) {
		deps, _ := seed(t, idmdomain.AgentKindSupervised)
		agent, err := oauthusecases.ResolveIssuableAgentWithoutApproval(ctx, deps, "plain_client", "client_credentials", now)
		if err != nil || agent != nil {
			t.Fatalf("expected a client with no bound agent to be unaffected, got %v %v", agent, err)
		}
	})
}

// unknownKindAgents は、保存先が未知の区分をそのまま返した場合を作る。
// PostgreSQL の保存先は読み取り時に未知の区分をエラーにするので、行を書いてもこの判定まで届かない。
type unknownKindAgents struct{ agentports.AgentRepository }

func (r unknownKindAgents) FindByClientID(ctx context.Context, tenantID, clientID string) (*agentdomain.Agent, error) {
	agent, err := r.AgentRepository.FindByClientID(ctx, tenantID, clientID)
	if agent != nil {
		agent.Kind = "mystery"
	}
	return agent, err
}
