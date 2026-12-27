package handlers_http_test

// 外部の観測の取り込みと確認、Agent の棚卸しを、IdManagement の経路だけで確かめる。
// 候補が WorkloadIdentity の関連付けと OAuth2 のクライアントの束縛から決まること、最終のトークン発行が
// 監査から届くこと、別のテナントのトークンの拒否は、組み立て地点のテストが確かめる。

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	apitokendomain "github.com/ambi/idmagic/idmagic/apitoken/domain"
	agentdomain "github.com/ambi/idmagic/idmagic/idmanagement/agent/domain"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	pgstore "github.com/ambi/idmagic/idmagic/idmanagement/internal/testing_pgstore"
	"github.com/ambi/idmagic/idmagic/idmanagement/internal/testing_server"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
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

// agentActivity は、Agent ごとの最新の発行時刻を固定で返す。
type agentActivity map[string]time.Time

func (a agentActivity) LastTokenIssuedAt(context.Context, string, []string) (map[string]time.Time, error) {
	return a, nil
}

// noWorkloadSubjects は、どの subject にも Agent を関連付けていない WorkloadIdentity を演じる。
type noWorkloadSubjects struct{}

func (noWorkloadSubjects) AgentsForSubject(context.Context, string, string, string) ([]string, error) {
	return nil, nil
}

type observationFixture struct {
	*idmRefusalFixture

	importer string
	reader   string
	writer   string
}

func newObservationFixture(t *testing.T) *observationFixture {
	t.Helper()
	f := newIdmRefusalServer(t, func(s *testing_server.Server) {
		s.Module.AgentObservationRepo = pgstore.NewAgentObservationRepository(t)
		s.Routes.WorkloadSubjects = noWorkloadSubjects{}
		s.Routes.AgentActivity = agentActivity{pgstore.ID("used"): time.Now().UTC()}
	})
	return &observationFixture{
		idmRefusalFixture: f,
		importer:          f.issueApiToken(t, idmRefusalAdmin, importScope),
		reader:            f.issueApiToken(t, idmRefusalAdmin, apitokendomain.ScopeAgentsRead),
		writer:            f.issueApiToken(t, idmRefusalAdmin, apitokendomain.ScopeAgentsWrite),
	}
}

func (f *observationFixture) request(t *testing.T, token, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	return f.send(t, idmRefusalRequest{method: method, path: path, body: body, bearer: token})
}

func (f *observationFixture) saveAgent(t *testing.T, id, tenantID string, createdAt time.Time) {
	t.Helper()
	if err := f.agents.Save(context.Background(), &agentdomain.Agent{
		ID: pgstore.ID(id), TenantID: tenantID, Name: id, Kind: idmdomain.AgentKindAutonomous,
		OwnerUserID: idmRefusalAdmin, Status: idmdomain.AgentStatusActive, CreatedAt: createdAt, UpdatedAt: createdAt,
	}); err != nil {
		t.Fatal(err)
	}
}

func (f *observationFixture) seedAgent(t *testing.T, id string) {
	t.Helper()
	f.saveAgent(t, id, tenancydomain.DefaultTenantID, time.Now().UTC())
}

func observationInput(subject string, observedAt time.Time) map[string]any {
	return map[string]any{"issuer": "https://discovery.example", "subject": subject, "observed_at": observedAt.Format(time.RFC3339)}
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

// agentSnapshot は、観測が変えてはならない管理台帳の値を読む。
func (f *observationFixture) agentSnapshot(t *testing.T) string {
	t.Helper()
	ctx := context.Background()
	agents, err := f.agents.ListAll(ctx, tenancydomain.DefaultTenantID)
	if err != nil {
		t.Fatal(err)
	}
	slices.SortFunc(agents, func(a, b *agentdomain.Agent) int {
		if a.ID < b.ID {
			return -1
		}
		return 1
	})
	snapshot := ""
	for _, agent := range agents {
		bindings, err := f.agents.ListBindings(ctx, tenancydomain.DefaultTenantID, agent.ID)
		if err != nil {
			t.Fatal(err)
		}
		snapshot += fmt.Sprintf("%s|%s|%s|%s|%d\n", agent.ID, agent.Name, agent.OwnerUserID, agent.Status, len(bindings))
	}
	return snapshot
}

//spec:covers REQ-IDMANAGEMENT-101: 取り込み、確認、除外、再開が Agent、所有者、束縛を変えず、Agent を作らない
//spec:covers REQ-IDMANAGEMENT-099: 確認、別の決定の拒否、同じ確認の無作用、Agent の削除による解除
//spec:covers REQ-IDMANAGEMENT-100: 除外と再開
func TestAgentObservationImportAndConfirmGrantNothing(t *testing.T) {
	f := newObservationFixture(t)
	f.seedAgent(t, "known")
	f.seedAgent(t, "other")
	before := f.agentSnapshot(t)
	now := time.Now().UTC()

	item := observationInput("svc-1", now)
	item["responsible_candidate"] = "attacker@example.com"
	item["resources"] = []string{"crm"}
	if counts := f.importBatch(t, item); counts["created"] != 1 {
		t.Fatalf("counts=%v", counts)
	}
	entry := f.list(t, "")["svc-1"]
	if entry.State != "unregistered" || entry.Stale || entry.SourceTokenID != f.importer {
		t.Fatalf("取り込み直後の観測=%+v", entry)
	}
	if got := f.agentSnapshot(t); got != before {
		t.Fatalf("取り込みが台帳を変えた:\n%s\nwant\n%s", got, before)
	}

	path := "/api/admin/v1/agent-observations/" + entry.ID
	confirm := func(agentID string) *httptest.ResponseRecorder {
		return f.request(t, f.writer, http.MethodPost, path+"/confirm", map[string]any{"agent_id": agentID})
	}
	if recorder := confirm(pgstore.ID("known")); recorder.Code != http.StatusOK {
		t.Fatalf("confirm status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	confirmed := f.list(t, "?decision=confirmed")["svc-1"]
	if confirmed.State != "confirmed" || confirmed.ConfirmedAgentID != pgstore.ID("known") {
		t.Fatalf("確認後の観測=%+v", confirmed)
	}
	if got := f.agentSnapshot(t); got != before {
		t.Fatalf("確認が台帳を変えた:\n%s\nwant\n%s", got, before)
	}

	inventory := decodeConfirmedObservations(t, f.request(t, f.reader, http.MethodGet, agentInventoryPath, nil))
	if !slices.Equal(inventory[pgstore.ID("known")], []string{"svc-1"}) || len(inventory[pgstore.ID("other")]) != 0 {
		t.Fatalf("棚卸しの確認した観測=%v", inventory)
	}

	if recorder := confirm(pgstore.ID("known")); recorder.Code != http.StatusOK {
		t.Fatalf("同じ確認 status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if recorder := confirm(pgstore.ID("other")); recorder.Code != http.StatusConflict {
		t.Fatalf("別の確認 status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if recorder := f.request(t, f.writer, http.MethodPost, path+"/exclude", nil); recorder.Code != http.StatusConflict {
		t.Fatalf("確認済みの除外 status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if got := f.list(t, "")["svc-1"].ConfirmedAgentID; got != pgstore.ID("known") {
		t.Fatalf("拒否の後の確認先=%q", got)
	}
	if recorder := confirm("missing-agent"); recorder.Code != http.StatusConflict {
		t.Fatalf("確認済みへの未知の Agent status=%d", recorder.Code)
	}

	if recorder := f.request(t, f.writer, http.MethodPost, path+"/reopen", nil); recorder.Code != http.StatusOK {
		t.Fatalf("reopen status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if got := f.list(t, "?decision=pending")["svc-1"].State; got != "unregistered" {
		t.Fatalf("再開後の状態=%q", got)
	}
	if recorder := confirm("missing-agent"); recorder.Code != http.StatusNotFound {
		t.Fatalf("未知の Agent status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if recorder := f.request(t, f.writer, http.MethodPost, path+"/exclude", nil); recorder.Code != http.StatusOK {
		t.Fatalf("exclude status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if recorder := confirm(pgstore.ID("known")); recorder.Code != http.StatusConflict {
		t.Fatalf("除外済みの確認 status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	f.importBatch(t, observationInput("svc-1", now.Add(time.Minute)))
	if got := f.list(t, "")["svc-1"].State; got != "excluded" {
		t.Fatalf("再観測が除外を解いた: %q", got)
	}
	if got := f.agentSnapshot(t); got != before {
		t.Fatalf("除外と再開が台帳を変えた:\n%s\nwant\n%s", got, before)
	}

	t.Run("確認した Agent を削除すると未決定へ戻る", func(t *testing.T) {
		if recorder := f.request(t, f.writer, http.MethodPost, path+"/reopen", nil); recorder.Code != http.StatusOK {
			t.Fatalf("reopen status=%d", recorder.Code)
		}
		if recorder := confirm(pgstore.ID("other")); recorder.Code != http.StatusOK {
			t.Fatalf("confirm status=%d", recorder.Code)
		}
		if recorder := f.request(t, f.writer, http.MethodDelete, "/api/admin/v1/agents/"+pgstore.ID("other"), nil); recorder.Code != http.StatusNoContent {
			t.Fatalf("delete status=%d body=%s", recorder.Code, recorder.Body.String())
		}
		if got := f.list(t, "")["svc-1"]; got.State != "unregistered" || got.ConfirmedAgentID != "" {
			t.Fatalf("削除後の観測=%+v", got)
		}
	})
}

func decodeConfirmedObservations(t *testing.T, recorder *httptest.ResponseRecorder) map[string][]string {
	t.Helper()
	if recorder.Code != http.StatusOK {
		t.Fatalf("inventory status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	var body struct {
		Agents []struct {
			Agent struct {
				ID string `json:"id"`
			} `json:"agent"`
			ConfirmedObservations *[]struct {
				Subject string `json:"subject"`
			} `json:"confirmed_observations"`
		} `json:"agents"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	out := map[string][]string{}
	for _, entry := range body.Agents {
		if entry.ConfirmedObservations == nil {
			t.Fatalf("%s に confirmed_observations が無い", entry.Agent.ID)
		}
		for _, observation := range *entry.ConfirmedObservations {
			out[entry.Agent.ID] = append(out[entry.Agent.ID], observation.Subject)
		}
	}
	return out
}

//spec:covers REQ-IDMANAGEMENT-095: 専用のスコープのトークンだけが取り込め、取り込みのトークンは一覧と決定に届かない
//spec:covers REQ-IDMANAGEMENT-025: agent-observations:import は取り込みだけを許可する
func TestAgentObservationImportAuthorization(t *testing.T) {
	f := newObservationFixture(t)
	f.seedAgent(t, "known")
	now := time.Now().UTC()
	body := map[string]any{"observations": []map[string]any{observationInput("svc-1", now)}}
	const importPath = "/api/admin/v1/agent-observations/import"

	t.Run("ほかのスコープのトークンは取り込めない", func(t *testing.T) {
		for name, token := range map[string]string{"agents:read": f.reader, "agents:write": f.writer} {
			if recorder := f.request(t, token, http.MethodPost, importPath, body); recorder.Code != http.StatusForbidden {
				t.Errorf("%s status=%d body=%s", name, recorder.Code, recorder.Body.String())
			}
		}
	})
	t.Run("セッションは取り込めない", func(t *testing.T) {
		recorder := f.send(t, idmRefusalRequest{
			method: http.MethodPost, path: importPath, body: body, csrf: idmRefusalCSRF,
			sessionID: f.seedSession(t, "observation-admin", tenancydomain.DefaultTenantID, idmRefusalAdmin),
		})
		if recorder.Code != http.StatusForbidden {
			t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
		}
	})
	t.Run("拒否は観測を残さない", func(t *testing.T) {
		if entries := f.list(t, ""); len(entries) != 0 {
			t.Fatalf("拒否の後の観測=%v", entries)
		}
	})
	if counts := f.importBatch(t, observationInput("svc-1", now)); counts["created"] != 1 {
		t.Fatalf("counts=%v", counts)
	}
	id := f.list(t, "")["svc-1"].ID
	t.Run("取り込みのトークンは一覧と決定と Agent の操作に届かない", func(t *testing.T) {
		for _, request := range []struct {
			method, path string
			body         any
		}{
			{http.MethodGet, "/api/admin/v1/agent-observations", nil},
			{http.MethodPost, "/api/admin/v1/agent-observations/" + id + "/confirm", map[string]any{"agent_id": pgstore.ID("known")}},
			{http.MethodPost, "/api/admin/v1/agent-observations/" + id + "/exclude", nil},
			{http.MethodPost, "/api/admin/v1/agent-observations/" + id + "/reopen", nil},
			{http.MethodGet, "/api/admin/v1/agents", nil},
		} {
			if recorder := f.request(t, f.importer, request.method, request.path, request.body); recorder.Code != http.StatusForbidden {
				t.Errorf("%s %s status=%d", request.method, request.path, recorder.Code)
			}
		}
	})
	t.Run("agents:read は決定できず、別のテナントの Agent には確認できない", func(t *testing.T) {
		if recorder := f.request(t, f.reader, http.MethodPost, "/api/admin/v1/agent-observations/"+id+"/exclude", nil); recorder.Code != http.StatusForbidden {
			t.Errorf("reader status=%d", recorder.Code)
		}
		f.saveAgent(t, "foreign", idmRefusalOtherTenant, now)
		recorder := f.request(t, f.writer, http.MethodPost, "/api/admin/v1/agent-observations/"+id+"/confirm", map[string]any{"agent_id": pgstore.ID("foreign")})
		if recorder.Code != http.StatusNotFound {
			t.Errorf("foreign agent status=%d body=%s", recorder.Code, recorder.Body.String())
		}
	})
}

//spec:covers REQ-IDMANAGEMENT-096: 上限の両側、不正な項目は全件を拒否し、一件も保存しない
func TestAgentObservationBatchLimitsRejectWholeBatch(t *testing.T) {
	f := newObservationFixture(t)
	now := time.Now().UTC()
	const importPath = "/api/admin/v1/agent-observations/import"
	post := func(items []map[string]any) *httptest.ResponseRecorder {
		return f.request(t, f.importer, http.MethodPost, importPath, map[string]any{"observations": items})
	}
	batch := func(n int) []map[string]any {
		items := make([]map[string]any, n)
		for i := range items {
			items[i] = observationInput(fmt.Sprintf("svc-%d", i), now)
		}
		return items
	}
	good := observationInput("good", now)
	for name, items := range map[string][]map[string]any{
		"空のバッチ":      batch(0),
		"101 件":      batch(101),
		"空の subject": {good, observationInput("  ", now)},
		"未来の時刻":      {good, observationInput("future", now.Add(6*time.Minute))},
	} {
		t.Run(name+"は 422 で一件も保存しない", func(t *testing.T) {
			if recorder := post(items); recorder.Code != http.StatusUnprocessableEntity {
				t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
			}
			if entries := f.list(t, ""); len(entries) != 0 {
				t.Fatalf("拒否の後の観測=%v", entries)
			}
		})
	}
	t.Run("100 件は受け付ける", func(t *testing.T) {
		if recorder := post(batch(100)); recorder.Code != http.StatusOK {
			t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
		}
	})
}

func decodeProblemType(t *testing.T, recorder *httptest.ResponseRecorder) string {
	t.Helper()
	var problem struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &problem); err != nil {
		t.Fatalf("problem body=%s err=%v", recorder.Body.String(), err)
	}
	return problem.Type
}

//verify:operation ImportAgentObservations: 件数の応答本文、422 の Problem Details と状態コード
//verify:operation ListAgentObservations: 観測の応答本文の項目、400 の Problem Details と状態コード
//verify:operation ConfirmAgentObservation: 決定後の応答本文、404 と 409 の Problem Details と状態コード
//verify:operation ExcludeAgentObservation: 決定後の応答本文、404 の Problem Details と状態コード
//verify:operation ReopenAgentObservation: 戻した後の応答本文、404 の Problem Details と状態コード
func TestAgentObservationHTTPContracts(t *testing.T) {
	f := newObservationFixture(t)
	f.seedAgent(t, "known")
	now := time.Now().UTC().Truncate(time.Second)
	const base = "/api/admin/v1/agent-observations"

	first := map[string]any{
		"issuer": " https://discovery.example ", "subject": "svc-1", "external_registration_id": "ext-1",
		"display_name": "Service", "resources": []string{"crm"}, "responsible_candidate": "c@example.com",
		"observed_at": now.Format(time.RFC3339),
	}
	if got := f.importBatch(t, first); got["created"] != 1 || got["updated"] != 0 || got["unchanged"] != 0 {
		t.Fatalf("初回の件数=%v", got)
	}
	if got := f.importBatch(t, first); got["created"] != 0 || got["updated"] != 0 || got["unchanged"] != 1 {
		t.Fatalf("再送の件数=%v", got)
	}
	invalid := f.request(t, f.importer, http.MethodPost, base+"/import", map[string]any{"observations": []any{}})
	if invalid.Code != http.StatusUnprocessableEntity || decodeProblemType(t, invalid) != "urn:idmagic:error:agent_observation_batch_invalid" {
		t.Fatalf("空のバッチ status=%d body=%s", invalid.Code, invalid.Body.String())
	}
	invalid = f.request(t, f.importer, http.MethodPost, base+"/import", map[string]any{"observations": []map[string]any{{"issuer": "i", "subject": "s"}}})
	if invalid.Code != http.StatusUnprocessableEntity || decodeProblemType(t, invalid) != "urn:idmagic:error:agent_observation_invalid" {
		t.Fatalf("時刻のない項目 status=%d body=%s", invalid.Code, invalid.Body.String())
	}

	listed := f.request(t, f.reader, http.MethodGet, base, nil)
	var page struct {
		Observations []map[string]any `json:"observations"`
	}
	if err := json.Unmarshal(listed.Body.Bytes(), &page); err != nil || listed.Code != http.StatusOK || len(page.Observations) != 1 {
		t.Fatalf("一覧 status=%d body=%s err=%v", listed.Code, listed.Body.String(), err)
	}
	entry := page.Observations[0]
	normalizeTimes(entry)
	for key, want := range map[string]any{
		"issuer": "https://discovery.example", "subject": "svc-1", "external_registration_id": "ext-1",
		"display_name": "Service", "responsible_candidate": "c@example.com", "observed_at": now.Format(time.RFC3339),
		"source_token_id": f.importer, "state": "unregistered", "stale": false,
	} {
		if entry[key] != want {
			t.Errorf("%s=%v、want %v", key, entry[key], want)
		}
	}
	if candidates, ok := entry["candidates"].([]any); !ok || len(candidates) != 0 {
		t.Errorf("candidates=%v", entry["candidates"])
	}
	if _, present := entry["confirmed_agent_id"]; present {
		t.Errorf("未決定に confirmed_agent_id がある: %v", entry)
	}
	id := entry["id"].(string)

	expectState := func(recorder *httptest.ResponseRecorder, state string) {
		t.Helper()
		var body observationEntry
		if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil || recorder.Code != http.StatusOK || body.State != state || body.ID != id {
			t.Fatalf("status=%d body=%s、want state=%s", recorder.Code, recorder.Body.String(), state)
		}
	}
	expectProblem := func(recorder *httptest.ResponseRecorder, status int, problem string) {
		t.Helper()
		if recorder.Code != status || decodeProblemType(t, recorder) != "urn:idmagic:error:"+problem {
			t.Fatalf("status=%d body=%s、want %d %s", recorder.Code, recorder.Body.String(), status, problem)
		}
	}
	const missing = base + "/00000000-0000-4000-8000-000000000000"
	expectProblem(f.request(t, f.writer, http.MethodPost, missing+"/confirm", map[string]any{"agent_id": pgstore.ID("known")}), http.StatusNotFound, "agent_observation_not_found")
	expectProblem(f.request(t, f.writer, http.MethodPost, missing+"/exclude", nil), http.StatusNotFound, "agent_observation_not_found")
	expectProblem(f.request(t, f.writer, http.MethodPost, missing+"/reopen", nil), http.StatusNotFound, "agent_observation_not_found")
	expectProblem(f.request(t, f.writer, http.MethodPost, base+"/"+id+"/confirm", map[string]any{"agent_id": "absent"}), http.StatusNotFound, "agent_not_found")
	expectState(f.request(t, f.writer, http.MethodPost, base+"/"+id+"/confirm", map[string]any{"agent_id": pgstore.ID("known")}), "confirmed")
	expectProblem(f.request(t, f.writer, http.MethodPost, base+"/"+id+"/exclude", nil), http.StatusConflict, "agent_observation_already_decided")
	expectState(f.request(t, f.writer, http.MethodPost, base+"/"+id+"/reopen", nil), "unregistered")
	expectState(f.request(t, f.writer, http.MethodPost, base+"/"+id+"/exclude", nil), "excluded")
	bad := f.request(t, f.reader, http.MethodGet, base+"?decision=retired", nil)
	expectProblem(bad, http.StatusBadRequest, "invalid_request")
}

const agentInventoryPath = "/api/admin/v1/agent-inventory"

//spec:covers REQ-IDMANAGEMENT-094: 所見による絞り込み、dormant_days の範囲、スコープとテナントの境界
func TestAgentInventoryFiltersWithinTheTenant(t *testing.T) {
	f := newObservationFixture(t)
	longAgo := time.Now().UTC().Add(-200 * 24 * time.Hour)
	// クライアントは一つの Agent にだけ束縛できる。
	for id, clientID := range map[string]string{"used": idmRefusalClient, "unused": idmRefusalSecretClient} {
		f.saveAgent(t, id, tenancydomain.DefaultTenantID, longAgo)
		if _, err := f.agents.AddBinding(t.Context(), &agentdomain.AgentCredentialBinding{AgentID: pgstore.ID(id), ClientID: clientID, CreatedAt: longAgo}); err != nil {
			t.Fatal(err)
		}
	}
	f.saveAgent(t, "bare", tenancydomain.DefaultTenantID, time.Now().UTC())
	f.saveAgent(t, "foreign", idmRefusalOtherTenant, longAgo)

	list := func(t *testing.T, query string) []string {
		t.Helper()
		recorder := f.request(t, f.reader, http.MethodGet, agentInventoryPath+query, nil)
		if recorder.Code != http.StatusOK {
			t.Fatalf("inventory status=%d body=%s", recorder.Code, recorder.Body.String())
		}
		var body struct {
			Agents []struct {
				Agent struct {
					ID string `json:"id"`
				} `json:"agent"`
			} `json:"agents"`
		}
		if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		ids := make([]string, len(body.Agents))
		for i, entry := range body.Agents {
			ids[i] = entry.Agent.ID
		}
		slices.Sort(ids)
		return ids
	}
	for name, tc := range map[string]struct {
		query string
		want  []string
	}{
		"別のテナントの Agent を返さない":       {"", sortedIDs(idmRefusalAgent, pgstore.ID("bare"), pgstore.ID("unused"), pgstore.ID("used"))},
		"未束縛で絞り込む":                  {"?finding=unbound", sortedIDs(idmRefusalAgent, pgstore.ID("bare"))},
		"休眠で絞り込む":                   {"?finding=dormant", []string{pgstore.ID("unused")}},
		"dormant_days を延ばすと休眠でなくなる": {"?finding=dormant&dormant_days=365", []string{}},
	} {
		t.Run(name, func(t *testing.T) {
			if got := list(t, tc.query); !slices.Equal(got, tc.want) {
				t.Fatalf("棚卸し=%v、want %v", got, tc.want)
			}
		})
	}
	t.Run("agents:read のないトークンは 403", func(t *testing.T) {
		usersOnly := f.issueApiToken(t, idmRefusalAdmin, apitokendomain.ScopeUsersRead)
		if recorder := f.request(t, usersOnly, http.MethodGet, agentInventoryPath, nil); recorder.Code != http.StatusForbidden {
			t.Fatalf("status=%d body=%s、want 403", recorder.Code, recorder.Body.String())
		}
	})
	for name, query := range map[string]string{
		"dormant_days が 0":   "?dormant_days=0",
		"dormant_days が 366": "?dormant_days=366",
		"未知の所見":              "?finding=retired",
	} {
		t.Run(name+"は 400", func(t *testing.T) {
			if recorder := f.request(t, f.reader, http.MethodGet, agentInventoryPath+query, nil); recorder.Code != http.StatusBadRequest {
				t.Fatalf("status=%d body=%s、want 400", recorder.Code, recorder.Body.String())
			}
		})
	}
}

func sortedIDs(ids ...string) []string {
	slices.Sort(ids)
	return ids
}
