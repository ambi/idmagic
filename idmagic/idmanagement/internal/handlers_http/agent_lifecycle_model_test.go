package handlers_http_test

// Agent のライフサイクルを、状態遷移表（マトリクス形式）から予測し、管理 API の正式な入口で
// 観測した結果と比べる。表は実行時に状態機械の一次情報 idmagic/idmanagement/testdata/
// AgentLifecycle.statemachine.json から読み、ここへ写さない。
//
// テストの側に置くのは、表が書かない対応だけである。操作の列の名前から HTTP 要求と、その操作の
// 遷移が発行するイベント（Active から Active への行が操作ごとに四つあるため）、括弧の条件から
// Agent の値、所有者、束縛の準備、状態の名前から AgentStatus の値への変換である。
// 対応のない名前が表に現れたら、黙って飛ばさずに失敗させる。

import (
	"context"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	agentdomain "github.com/ambi/idmagic/idmagic/idmanagement/agent/domain"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	pgstore "github.com/ambi/idmagic/idmagic/idmanagement/internal/testing_pgstore"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	"github.com/ambi/idmagic/idmagic/shared/testing_statematrix"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

const agentLifecycleSource = "../../testdata/AgentLifecycle.statemachine.json"

// agentLifecycleDescription は更新の操作が送る説明。条件はこれと同じか違う値を準備する。
const agentLifecycleDescription = "after"

var (
	agentLifecycleTarget = pgstore.ID("agent-lifecycle-model")
	// agentLifecycleOwner は対象の Agent の所有者。管理者と分けるのは、所有者の停止が
	// 操作する管理者のセッションを止めないためである。
	agentLifecycleOwner = pgstore.ID("agent-lifecycle-owner")
)

// agentLifecycleOperation は、状態遷移表の操作の列の一つを起こす手順と、その遷移が発行するイベントである。
type agentLifecycleOperation struct {
	send  func(m *agentLifecycleModel) *httptest.ResponseRecorder
	event string
}

var agentLifecycleOperations = map[string]agentLifecycleOperation{
	"更新":      {agentAdminRequest(http.MethodPatch, "", map[string]any{"description": agentLifecycleDescription}), "AgentUpdated"},
	"無効化":     {agentAdminRequest(http.MethodPost, "/disable", nil), "AgentDisabled"},
	"再有効化":    {agentAdminRequest(http.MethodPost, "/enable", nil), "AgentEnabled"},
	"停止":      {agentAdminRequest(http.MethodPost, "/kill", nil), "AgentKilled"},
	"削除":      {agentAdminRequest(http.MethodDelete, "", nil), "AgentDeleted"},
	"資格情報の束縛": {agentAdminRequest(http.MethodPost, "/credentials", map[string]any{"client_id": idmRefusalClient}), "AgentCredentialBound"},
	"束縛の解除":   {agentAdminRequest(http.MethodDelete, "/credentials/"+idmRefusalClient, nil), "AgentCredentialUnbound"},
	// 所有者の停止は、管理者が所有者の User を無効化する要求で起こす。直前に所有者を Active へ
	// 戻すのは、すでに止まった所有者の無効化は何もせず、Agent へ伝わらないためである。
	"所有者の停止に伴う無効化": {func(m *agentLifecycleModel) *httptest.ResponseRecorder {
		m.setOwnerStatus(idmdomain.UserStatusActive)
		return m.sendAdmin(http.MethodPost, "/api/admin/v1/users/"+agentLifecycleOwner+"/disable", nil)
	}, "AgentDisabled"},
}

// agentAdminRequest は、対象の Agent の管理 API の要求を管理者のセッションで送る手順を作る。
func agentAdminRequest(method, suffix string, body any) func(m *agentLifecycleModel) *httptest.ResponseRecorder {
	return func(m *agentLifecycleModel) *httptest.ResponseRecorder {
		return m.sendAdmin(method, "/api/admin/v1/agents/"+agentLifecycleTarget+suffix, body)
	}
}

// agentLifecycleConditions は、括弧の条件を、今の状態のまま成り立たせる準備である。
var agentLifecycleConditions = map[string]func(m *agentLifecycleModel){
	"":                func(*agentLifecycleModel) {},
	"値が変わる":           func(m *agentLifecycleModel) { m.setDescription("before") },
	"値が変わらない":         func(m *agentLifecycleModel) { m.setDescription(agentLifecycleDescription) },
	"所有者が Active":     func(m *agentLifecycleModel) { m.setOwnerStatus(idmdomain.UserStatusActive) },
	"所有者が Active でない": func(m *agentLifecycleModel) { m.setOwnerStatus(idmdomain.UserStatusDisabled) },
	"束縛していない":         func(m *agentLifecycleModel) { m.setBound(false) },
	"束縛している":          func(m *agentLifecycleModel) { m.setBound(true) },
	"同じ Agent に束縛済み":  func(m *agentLifecycleModel) { m.setBound(true) },
}

// agentLifecycleStatuses は表の状態の名前を AgentStatus にする。Deleted は行を物理削除するので値を持たない。
var agentLifecycleStatuses = map[string]idmdomain.AgentStatus{
	"Active":   idmdomain.AgentStatusActive,
	"Disabled": idmdomain.AgentStatusDisabled,
	"Killed":   idmdomain.AgentStatusKilled,
}

const agentLifecycleDeleted = "Deleted"

// 状態遷移表のすべての状態と操作の組、条件で分かれるセルはその条件ごとに、一度ずつ試す。
func TestAgentLifecycleFollowsTheStateMatrixInEveryCell(t *testing.T) {
	machine := readAgentLifecycle(t)
	for _, cell := range machine.Cells() {
		t.Run(fmt.Sprintf("%s/%s/%s", cell.State, cell.Operation, cell.Outcome.Condition), func(t *testing.T) {
			model := newAgentLifecycleModel(t, machine)
			model.seed(cell.State)
			model.apply(cell)
		})
	}
}

// 初期状態から操作を乱数で選び続け、各段で表の予測と実装を比べる。一つのセルだけでは
// 見えない、前の操作が残した値（停止した所有者、残った束縛など）による食い違いを探す。
func TestAgentLifecycleFollowsTheStateMatrixAlongRandomWalks(t *testing.T) {
	machine := readAgentLifecycle(t)
	const walks, steps = 8, 12
	for walk := range walks {
		t.Run(strconv.Itoa(walk), func(t *testing.T) {
			random := rand.New(rand.NewPCG(86874, uint64(walk)))
			model := newAgentLifecycleModel(t, machine)
			state := machine.Initial
			model.seed(state)
			for range steps {
				operation := machine.Operations[random.IntN(len(machine.Operations))]
				outcomes := machine.Outcomes(state, operation)
				cell := testing_statematrix.Cell{State: state, Operation: operation, Outcome: outcomes[random.IntN(len(outcomes))]}
				state = model.apply(cell)
				model.trail = append(model.trail, cell.String())
			}
		})
	}
}

func readAgentLifecycle(t *testing.T) testing_statematrix.Machine {
	t.Helper()
	machine, err := testing_statematrix.Load(agentLifecycleSource)
	if err != nil {
		t.Fatal(err)
	}
	for _, operation := range machine.Operations {
		if _, ok := agentLifecycleOperations[operation]; !ok {
			t.Fatalf("状態遷移表の操作 %q を起こす要求をテストが知らない", operation)
		}
	}
	for _, cell := range machine.Cells() {
		if _, ok := agentLifecycleConditions[cell.Outcome.Condition]; !ok {
			t.Fatalf("状態遷移表の条件 %q を作る方法をテストが知らない", cell.Outcome.Condition)
		}
	}
	for _, state := range machine.States {
		if _, ok := agentLifecycleStatuses[state]; !ok && state != agentLifecycleDeleted {
			t.Fatalf("状態遷移表の状態 %q に対応する AgentStatus がない", state)
		}
	}
	return machine
}

// agentLifecycleModel は一つの Agent を対象に、表の予測と管理 API の結果を比べる。
type agentLifecycleModel struct {
	t       *testing.T
	fixture *idmRefusalFixture
	machine testing_statematrix.Machine
	admin   string
	// trail は乱数の列でここまでに試したセル。失敗したときに再現の手がかりとして表示する。
	trail []string
}

func newAgentLifecycleModel(t *testing.T, machine testing_statematrix.Machine) *agentLifecycleModel {
	t.Helper()
	fixture := newIdmRefusalServer(t)
	now := time.Now().UTC()
	email := agentLifecycleOwner + "@example.test"
	fixture.users.Seed(&userdomain.User{
		ID: agentLifecycleOwner, TenantID: tenancydomain.DefaultTenantID, PreferredUsername: agentLifecycleOwner,
		Email: &email, EmailVerified: true, PasswordHash: "unused", Name: new(agentLifecycleOwner),
		Lifecycle: userdomain.UserLifecycle{Status: idmdomain.UserStatusActive},
		CreatedAt: now, UpdatedAt: now,
	})
	admin := fixture.seedSession(t, "sess-agent-lifecycle-model", tenancydomain.DefaultTenantID, idmRefusalAdmin)
	return &agentLifecycleModel{t: t, fixture: fixture, machine: machine, admin: admin}
}

// seed は対象の Agent を state で保存する。Deleted では保存しない。
func (m *agentLifecycleModel) seed(state string) {
	m.t.Helper()
	if state == agentLifecycleDeleted {
		return
	}
	now := time.Now().UTC()
	agent := &agentdomain.Agent{
		ID: agentLifecycleTarget, TenantID: tenancydomain.DefaultTenantID, Name: agentLifecycleTarget,
		Kind: idmdomain.AgentKindAutonomous, OwnerUserID: agentLifecycleOwner,
		Status: agentLifecycleStatuses[state], CreatedAt: now, UpdatedAt: now,
	}
	switch agent.Status {
	case idmdomain.AgentStatusDisabled:
		agent.DisabledAt = &now
	case idmdomain.AgentStatusKilled:
		agent.KilledAt = &now
	}
	if err := testing_put.Agent(context.Background(), m.fixture.agents, agent); err != nil {
		m.t.Fatal(err)
	}
}

// apply は cell の条件を準備して操作を一度起こし、表の予測と比べて、遷移後の状態を返す。
func (m *agentLifecycleModel) apply(cell testing_statematrix.Cell) string {
	m.t.Helper()
	operation := agentLifecycleOperations[cell.Operation]
	want, err := m.machine.Predict(cell, operation.event)
	if err != nil {
		m.t.Fatal(err)
	}
	agentLifecycleConditions[cell.Outcome.Condition](m)
	emitted := len(*m.fixture.events)
	response := operation.send(m)
	got := testing_statematrix.Observation{State: m.state(), Refusal: idmRefusalOf(m.t, response)}
	for _, event := range (*m.fixture.events)[emitted:] {
		got.Events = append(got.Events, event.EventType())
	}
	if diff := m.machine.Compare(want, got); diff != "" {
		m.t.Fatalf("%s 列=%v: %s（body=%s）", cell, m.trail, diff, response.Body.String())
	}
	return want.State
}

// state は保存された Agent の状態を表の名前で返す。行がなければ Deleted である。
func (m *agentLifecycleModel) state() string {
	m.t.Helper()
	agent := m.agent()
	if agent == nil {
		return agentLifecycleDeleted
	}
	for name, status := range agentLifecycleStatuses {
		if status == agent.Status {
			return name
		}
	}
	m.t.Fatalf("AgentStatus %q に対応する表の状態がない", agent.Status)
	return ""
}

func (m *agentLifecycleModel) agent() *agentdomain.Agent {
	m.t.Helper()
	agent, err := m.fixture.agents.FindByID(context.Background(), tenancydomain.DefaultTenantID, agentLifecycleTarget)
	if err != nil {
		m.t.Fatal(err)
	}
	return agent
}

func (m *agentLifecycleModel) sendAdmin(method, path string, body any) *httptest.ResponseRecorder {
	m.t.Helper()
	return m.fixture.send(m.t, idmRefusalRequest{method: method, path: path, body: body, sessionID: m.admin, csrf: idmRefusalCSRF})
}

// setDescription は Agent があれば説明を description にする。Deleted の Agent には準備するものがない。
func (m *agentLifecycleModel) setDescription(description string) {
	m.t.Helper()
	agent := m.agent()
	if agent == nil {
		return
	}
	agent.Description = &description
	if err := testing_put.Agent(context.Background(), m.fixture.agents, agent); err != nil {
		m.t.Fatal(err)
	}
}

func (m *agentLifecycleModel) setOwnerStatus(status idmdomain.UserStatus) {
	m.t.Helper()
	owner := m.fixture.user(m.t, agentLifecycleOwner)
	owner.Lifecycle.Status = status
	m.fixture.users.Seed(owner)
}

// setBound は対象の Agent とクライアントの束縛を作るか外す。Deleted の Agent には準備するものがない。
func (m *agentLifecycleModel) setBound(bound bool) {
	m.t.Helper()
	if m.agent() == nil {
		return
	}
	ctx := context.Background()
	var err error
	if bound {
		_, err = m.fixture.agents.AddBinding(ctx, &agentdomain.AgentCredentialBinding{
			AgentID: agentLifecycleTarget, ClientID: idmRefusalClient, CreatedAt: time.Now().UTC(),
		})
	} else {
		_, err = m.fixture.agents.RemoveBinding(ctx, tenancydomain.DefaultTenantID, agentLifecycleTarget, idmRefusalClient)
	}
	if err != nil {
		m.t.Fatal(err)
	}
}
