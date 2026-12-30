package server_http_test

// 外部の観測の取り込みと確認を、製品と同じ `Register` の組み立てで確かめる。候補は IdManagement の
// 束縛と WorkloadIdentity の関連付けを読んで初めて決まるので、配線が欠けると候補の欠落として現れる。

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/oauth2/testing_oauth2"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	apitokendomain "github.com/ambi/idmagic/idmagic/apitoken/domain"
	agentdomain "github.com/ambi/idmagic/idmagic/idmanagement/agent/domain"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	stack "github.com/ambi/idmagic/idmagic/shared/http/testing_stack"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	workloaddomain "github.com/ambi/idmagic/idmagic/workloadidentity/domain"
)

// 取り込みのスコープの語彙は TypeSpec の値を独立に写す。製品の定数から作ると、語彙の誤りをテストと共有する。
const importScope = apitokendomain.Scope("agent-observations:import")

type observationCandidate struct {
	AgentID string   `json:"agent_id"`
	Reasons []string `json:"reasons"`
}

type observationEntry struct {
	ID               string                 `json:"id"`
	Issuer           string                 `json:"issuer"`
	Subject          string                 `json:"subject"`
	DisplayName      string                 `json:"display_name"`
	SourceTokenID    string                 `json:"source_token_id"`
	State            string                 `json:"state"`
	Stale            bool                   `json:"stale"`
	Candidates       []observationCandidate `json:"candidates"`
	ConfirmedAgentID string                 `json:"confirmed_agent_id"`
}

type observationFixture struct {
	s          *stack.Stack
	importer   string
	reader     string
	writer     string
	importerID string
}

func newObservationFixture(t *testing.T) *observationFixture {
	t.Helper()
	s := stack.New(t, stack.WithOAuth2Clients(), stack.WithTokenIssuance(), stack.WithApiTokens(), stack.WithAgentRevocation(), stack.WithAudit(), stack.WithAuthorizationCodeFlow())
	importer, metadata := s.IssueApiToken(t, "default", importScope)
	reader, _ := s.IssueApiToken(t, "default", apitokendomain.ScopeAgentsRead)
	writer, _ := s.IssueApiToken(t, "default", apitokendomain.ScopeAgentsWrite)
	return &observationFixture{s: s, importer: importer, reader: reader, writer: writer, importerID: metadata.ID}
}

func (f *observationFixture) request(t *testing.T, token, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	raw := []byte{}
	if body != nil {
		var err error
		if raw, err = json.Marshal(body); err != nil {
			t.Fatal(err)
		}
	}
	request := httptest.NewRequest(method, stack.Issuer+"/realms/default"+path, bytes.NewReader(raw))
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	f.s.Echo.ServeHTTP(recorder, request)
	return recorder
}

func observationInput(issuer, subject string, observedAt time.Time) map[string]any {
	return map[string]any{"issuer": issuer, "subject": subject, "observed_at": observedAt.Format(time.RFC3339)}
}

func (f *observationFixture) importBatch(t *testing.T, items ...map[string]any) map[string]int {
	t.Helper()
	recorder := f.request(t, f.importer, http.MethodPost, "/api/admin/v1/agent-observations/import", map[string]any{"observations": items})
	if recorder.Code != http.StatusOK {
		t.Fatalf("import status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	var counts map[string]int
	if err := json.Unmarshal(recorder.Body.Bytes(), &counts); err != nil {
		t.Fatal(err)
	}
	return counts
}

func (f *observationFixture) list(t *testing.T, query string) map[string]observationEntry {
	t.Helper()
	recorder := f.request(t, f.reader, http.MethodGet, "/api/admin/v1/agent-observations"+query, nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("list status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	var body struct {
		Observations []observationEntry `json:"observations"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	entries := map[string]observationEntry{}
	for _, entry := range body.Observations {
		entries[entry.Subject] = entry
	}
	return entries
}

func (f *observationFixture) seedAgent(t *testing.T, id string) {
	t.Helper()
	now := time.Now().UTC()
	if err := testing_put.Agent(context.Background(), f.s.Agents, &agentdomain.Agent{
		ID: rows.ID(id), TenantID: tenancydomain.DefaultTenantID, Name: id, Kind: idmdomain.AgentKindAutonomous,
		OwnerUserID: stack.UserID, Status: idmdomain.AgentStatusActive, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
}

//spec:covers REQ-IDMANAGEMENT-095: 別のテナントのトークンは要求先のテナントへ取り込めない
func TestAgentObservationImportRejectsForeignTenantToken(t *testing.T) {
	t.Parallel()
	f := newObservationFixture(t)
	body := map[string]any{"observations": []map[string]any{observationInput("https://discovery.example", "svc-1", time.Now().UTC())}}
	foreign, _ := f.s.IssueApiToken(t, stack.OtherRealm, importScope)
	if recorder := f.request(t, foreign, http.MethodPost, "/api/admin/v1/agent-observations/import", body); recorder.Code/100 == 2 {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if entries := f.list(t, ""); len(entries) != 0 {
		t.Fatalf("別のテナントのトークンの観測=%v", entries)
	}
}

//spec:covers REQ-IDMANAGEMENT-098: Workload binding と束縛だけが候補になり、同名は候補にならず、複数の候補も確定しない
func TestAgentObservationCandidatesUseRegisteredEvidenceOnly(t *testing.T) {
	t.Parallel()
	f := newObservationFixture(t)
	ctx := f.s.RealmContext(t, "default")
	now := time.Now().UTC()
	f.seedAgent(t, "bound")
	f.seedAgent(t, "workload")
	f.seedAgent(t, "same-name")
	f.seedAgent(t, "disabled-binding")
	hash := oauthdomain.HashClientSecret("observation-client-secret")
	if err := testing_oauth2.PutClient(ctx, f.s.Clients, &oauthdomain.OAuth2Client{
		TenantID: tenancydomain.DefaultTenantID, ClientID: "client-1", ClientType: spec.ClientConfidential,
		GrantTypes: []spec.GrantType{spec.GrantClientCredentials}, TokenEndpointAuthMethod: oauthdomain.AuthMethodClientSecretBasic,
		ClientSecretHash: &hash, IDTokenSignedResponseAlg: "RS256", FapiProfile: oauthdomain.FapiNone,
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.Agents.AddBinding(ctx, &agentdomain.AgentCredentialBinding{AgentID: rows.ID("bound"), ClientID: "client-1", CreatedAt: now}); err != nil {
		t.Fatal(err)
	}
	const issuer = "https://cluster.example"
	jwksURI := issuer + "/jwks"
	bundleID := rows.ID("observation-bundle")
	if err := f.s.WorkloadIdentity.TrustBundleRepo.Create(ctx, &workloaddomain.WorkloadTrustBundle{
		ID: bundleID, TenantID: tenancydomain.DefaultTenantID, Name: "bundle", Profile: workloaddomain.WorkloadTrustBundleProfileOIDC,
		TrustDomain: "cluster.example", Issuer: issuer, JWKSURI: &jwksURI,
		AcceptedAudiences: []string{stack.Issuer}, MaxSubjectTokenTTLSeconds: 300,
		Status: workloaddomain.WorkloadTrustBundleStatusEnabled, CreatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	for id, binding := range map[string]struct {
		agent, pattern string
		status         workloaddomain.AgentWorkloadBindingStatus
	}{
		"enabled":  {"workload", "spiffe://cluster/*", workloaddomain.AgentWorkloadBindingStatusEnabled},
		"both":     {"bound", "spiffe://cluster/both", workloaddomain.AgentWorkloadBindingStatusEnabled},
		"disabled": {"disabled-binding", "spiffe://disabled/off", workloaddomain.AgentWorkloadBindingStatusDisabled},
	} {
		if err := f.s.WorkloadIdentity.BindingRepo.Create(ctx, &workloaddomain.AgentWorkloadBinding{
			ID: rows.ID(id), TenantID: tenancydomain.DefaultTenantID, TrustBundleID: bundleID, SubjectPattern: binding.pattern,
			AgentID: rows.ID(binding.agent), Status: binding.status, CreatedAt: now,
		}); err != nil {
			t.Fatal(err)
		}
	}

	named := observationInput("https://saas.example", "by-name", now)
	named["display_name"] = "same-name"
	byClient := observationInput("https://saas.example", "by-client", now)
	byClient["external_registration_id"] = "client-1"
	ambiguous := observationInput(issuer, "spiffe://cluster/both", now)
	ambiguous["external_registration_id"] = "client-1"
	f.importBatch(t, named, byClient, ambiguous,
		observationInput(issuer, "spiffe://cluster/one", now),
		observationInput(issuer, "spiffe://disabled/off", now),
		observationInput("https://other-issuer.example", "spiffe://cluster/elsewhere", now),
	)

	entries := f.list(t, "")
	reasons := func(subject string) map[string][]string {
		out := map[string][]string{}
		for _, candidate := range entries[subject].Candidates {
			out[candidate.AgentID] = candidate.Reasons
		}
		return out
	}
	if got := entries["by-name"]; got.State != "unregistered" || len(got.Candidates) != 0 {
		t.Errorf("同名の観測=%+v", got)
	}
	if got := reasons("by-client"); !slices.Equal(got[rows.ID("bound")], []string{"client_binding"}) || entries["by-client"].State != "candidate" {
		t.Errorf("束縛の候補=%v state=%s", got, entries["by-client"].State)
	}
	if got := reasons("spiffe://cluster/one"); len(got) != 1 || !slices.Equal(got[rows.ID("workload")], []string{"workload_binding"}) {
		t.Errorf("Workload binding の候補=%v", got)
	}
	if got := entries["spiffe://disabled/off"]; got.State != "unregistered" {
		t.Errorf("Disabled の Workload binding が候補になった: %+v", got)
	}
	// パターンに一致する subject でも、issuer が異なる観測は Workload binding に一致しない。
	if got := entries["spiffe://cluster/elsewhere"]; got.State != "unregistered" {
		t.Errorf("別の issuer の観測が候補になった: %+v", got)
	}
	if got := reasons("spiffe://cluster/both"); !slices.Equal(got[rows.ID("bound")], []string{"workload_binding", "client_binding"}) {
		t.Errorf("二つの根拠の候補=%v", got)
	}

	t.Run("候補が一つでも自動で確定しない", func(t *testing.T) {
		if got := entries["by-client"].ConfirmedAgentID; got != "" {
			t.Fatalf("自動で確定した: %q", got)
		}
	})
	t.Run("未知の決定は 400", func(t *testing.T) {
		if recorder := f.request(t, f.reader, http.MethodGet, "/api/admin/v1/agent-observations?decision=retired", nil); recorder.Code != http.StatusBadRequest {
			t.Fatalf("status=%d", recorder.Code)
		}
	})
}
