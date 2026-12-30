package server_http

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/oauth2/testing_oauth2"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	signingdomain "github.com/ambi/idmagic/idmagic/signingkeys/domain"

	"github.com/ambi/idmagic/idmagic/shared/spec"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	auditports "github.com/ambi/idmagic/idmagic/audit/ports"
	"github.com/ambi/idmagic/idmagic/authentication"
	"github.com/ambi/idmagic/idmagic/idmanagement"
	agentdomain "github.com/ambi/idmagic/idmagic/idmanagement/agent/domain"
	agentports "github.com/ambi/idmagic/idmagic/idmanagement/agent/ports"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	"github.com/ambi/idmagic/idmagic/oauth2"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
	"github.com/labstack/echo/v5"
)

var errSummarySourceFailure = errors.New("source unavailable")

type summaryAuditSource struct {
	auditports.AuditEventRepository
	err error
}

func (s summaryAuditSource) LatestByAttribute(context.Context, string, string, []string, []string) (map[string]time.Time, error) {
	return nil, s.err
}

type summaryFailingClients struct {
	oauthports.OAuth2ClientRepository
}

func (summaryFailingClients) FindByID(context.Context, string, string) (*oauthdomain.OAuth2Client, error) {
	return nil, errSummarySourceFailure
}

type summaryFailingConsents struct{ oauthports.ConsentRepository }

func (summaryFailingConsents) ListDelegationsForAgent(context.Context, string, string) ([]*oauthdomain.Consent, error) {
	return nil, errSummarySourceFailure
}

type summaryFailingAgents struct {
	agentports.AgentRepository
	bindingFailure bool
}

func (s summaryFailingAgents) FindByID(ctx context.Context, tenant, id string) (*agentdomain.Agent, error) {
	if !s.bindingFailure {
		return nil, errSummarySourceFailure
	}
	return s.AgentRepository.FindByID(ctx, tenant, id)
}

func (summaryFailingAgents) ListBindings(context.Context, string, string) ([]*agentdomain.AgentCredentialBinding, error) {
	return nil, errSummarySourceFailure
}

func summarySourceDeps(t *testing.T) Deps {
	t.Helper()
	d := Deps{IdManagement: idmanagement.NewPostgresModule(rows.Isolated(t)), OAuth2: oauth2.NewPostgresModule(rows.Isolated(t))}
	d.Audit.AuditEventRepo = summaryAuditSource{}
	d.OAuth2.ClientRepo = summaryHidingClient{OAuth2ClientRepository: d.OAuth2.ClientRepo}
	now := time.Now().UTC()
	if err := testing_put.User(t.Context(), d.IdManagement.UserRepo, &userdomain.User{CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(), ID: rows.ID("admin"), TenantID: tenancydomain.DefaultTenantID, PreferredUsername: "admin", Roles: []string{"admin"}, Lifecycle: userdomain.UserLifecycle{Status: idmdomain.UserStatusActive}}); err != nil {
		t.Fatal(err)
	}
	if err := testing_put.Agent(t.Context(), d.IdManagement.AgentRepo, &agentdomain.Agent{ID: rows.ID("agent"), TenantID: tenancydomain.DefaultTenantID, Name: "agent", OwnerUserID: rows.ID("admin"), Kind: idmdomain.AgentKindAutonomous, Status: idmdomain.AgentStatusActive, CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}
	// 外部キーがあるので束縛先の行は作り、読み取りからは隠して「欠落した束縛先」にする。
	mustSave(t, testing_oauth2.PutClient(t.Context(), d.OAuth2.ClientRepo, &oauthdomain.OAuth2Client{
		FapiProfile: oauthdomain.FapiNone, IDTokenSignedResponseAlg: signingdomain.SigAlgPS256, TenantID: tenancydomain.DefaultTenantID, ClientID: "missing-client", ClientType: spec.ClientConfidential,
		TokenEndpointAuthMethod: oauthdomain.AuthMethodClientSecretBasic,
		GrantTypes:              []spec.GrantType{spec.GrantClientCredentials}, CreatedAt: now, UpdatedAt: now,
	}))
	if _, err := d.IdManagement.AgentRepo.AddBinding(t.Context(), &agentdomain.AgentCredentialBinding{AgentID: rows.ID("agent"), ClientID: "missing-client", CreatedAt: now}); err != nil {
		t.Fatal(err)
	}
	return d
}

func readSummarySources(t *testing.T, d Deps) *httptest.ResponseRecorder {
	t.Helper()
	e := echo.New()
	registerAgentAccessSummary(e.Group(""), d, &support.Authenticator{
		Principals: d.IdManagement.Principals(),
		Sessions:   authentication.Module{AuthnResolver: authentication.DemoHeaderResolver{}}.SessionAuthentications(),
	})
	request := httptest.NewRequest(http.MethodGet, "/api/admin/v1/agents/"+rows.ID("agent")+"/access-summary", http.NoBody)
	request.Header.Set("X-Demo-Sub", rows.ID("admin"))
	request = request.WithContext(tenantports.WithTenant(request.Context(), &tenancydomain.Tenant{DisplayName: "Tenant", CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(), ID: tenancydomain.DefaultTenantID, Realm: "default"}, "", ""))
	recorder := httptest.NewRecorder()
	e.ServeHTTP(recorder, request)
	return recorder
}

//spec:covers REQ-IDMANAGEMENT-106: 材料の失敗と未配線は部分成功を返さない。
func TestAgentAccessSummaryRefusesIncompleteSources(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]func(*Deps){
		"agent read": func(d *Deps) {
			d.IdManagement.AgentRepo = summaryFailingAgents{AgentRepository: d.IdManagement.AgentRepo}
		},
		"bindings read": func(d *Deps) {
			d.IdManagement.AgentRepo = summaryFailingAgents{AgentRepository: d.IdManagement.AgentRepo, bindingFailure: true}
		},
		"client read":      func(d *Deps) { d.OAuth2.ClientRepo = summaryFailingClients{} },
		"consent read":     func(d *Deps) { d.OAuth2.ConsentRepo = summaryFailingConsents{} },
		"audit read":       func(d *Deps) { d.Audit.AuditEventRepo = summaryAuditSource{err: errSummarySourceFailure} },
		"missing agents":   func(d *Deps) { d.IdManagement.AgentRepo = nil },
		"missing clients":  func(d *Deps) { d.OAuth2.ClientRepo = nil },
		"missing consents": func(d *Deps) { d.OAuth2.ConsentRepo = nil },
		"missing audit":    func(d *Deps) { d.Audit.AuditEventRepo = nil },
	} {
		t.Run(name, func(t *testing.T) {
			d := summarySourceDeps(t)
			change(&d)
			response := readSummarySources(t, d)
			if response.Code != http.StatusInternalServerError {
				t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
			}
		})
	}
}

//spec:covers REQ-IDMANAGEMENT-106: 多数の無関係な付与を含むテナントでも対象の材料だけを返し、欠落した束縛先を示す。
func TestAgentAccessSummaryWithLargeTenant(t *testing.T) {
	t.Parallel()
	d := summarySourceDeps(t)
	now := time.Now().UTC()
	// 100 人の利用者と 100 体のエージェントの組で、10000 件の無関係な付与を作る。
	var users, agents []string
	for i := range 100 {
		userID, agentID := rows.ID(fmt.Sprintf("user-%d", i)), rows.ID(fmt.Sprintf("unrelated-agent-%d", i))
		users, agents = append(users, userID), append(agents, agentID)
		mustSave(t, testing_put.User(t.Context(), d.IdManagement.UserRepo, &userdomain.User{ID: userID, TenantID: tenancydomain.DefaultTenantID, PreferredUsername: fmt.Sprintf("user-%d", i), CreatedAt: now, UpdatedAt: now}))
		mustSave(t, testing_put.Agent(t.Context(), d.IdManagement.AgentRepo, &agentdomain.Agent{ID: agentID, TenantID: tenancydomain.DefaultTenantID, Name: fmt.Sprintf("unrelated-%d", i), OwnerUserID: rows.ID("admin"), Kind: idmdomain.AgentKindAutonomous, Status: idmdomain.AgentStatusActive, CreatedAt: now, UpdatedAt: now}))
	}
	for _, userID := range users {
		for _, agentID := range agents {
			mustSave(t, testing_oauth2.PutAgentDelegation(t.Context(), d.OAuth2.ConsentRepo, tenancydomain.DefaultTenantID, &oauthdomain.Consent{UserID: userID, AgentID: agentID, Scopes: []string{"private"}, State: oauthdomain.ConsentGranted, GrantedAt: now, ExpiresAt: now.Add(time.Hour)}))
		}
	}
	started := time.Now()
	response := readSummarySources(t, d)
	t.Logf("10000 unrelated grants: response took %s, %d bytes", time.Since(started), response.Body.Len())
	var body agentAccessSummary
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &body) != nil {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	if len(body.Delegations) != 0 || len(body.Clients) != 1 || !body.Clients[0].Missing || len(body.Clients[0].Scopes) != 0 {
		t.Fatalf("materials=%+v", body)
	}
	if response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("cache-control=%q", response.Header().Get("Cache-Control"))
	}
}

// summaryHidingClient は、束縛先のクライアントの行がないときと同じく、何も返さない。
type summaryHidingClient struct {
	oauthports.OAuth2ClientRepository
}

func (r summaryHidingClient) FindByID(ctx context.Context, tenantID, clientID string) (*oauthdomain.OAuth2Client, error) {
	if clientID == "missing-client" {
		return nil, nil //nolint:nilnil // 行がないときの保存先の返し方に合わせる。
	}
	return r.OAuth2ClientRepository.FindByID(ctx, tenantID, clientID)
}
