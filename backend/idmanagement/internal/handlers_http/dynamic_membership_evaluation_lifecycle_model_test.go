package handlers_http_test

// 動的グループの全件の再評価のライフサイクルを、状態遷移表（マトリクス形式）から予測し、管理 API と
// worker の手順で観測した結果と比べる。表は実行時に状態機械の一次情報 backend/idmanagement/testdata/
// DynamicMembershipEvaluationLifecycle.statemachine.json から読み、ここへ写さない。
//
// 再評価は、管理者が規則を有効化したときに投入するジョブであり、状態はそのジョブの状態である。
// worker は非同期に動くので、テストは worker の各段（ジョブの取得、再評価の実行と完了か失敗の報告）を
// 同じ保存層へ向けて一段ずつ呼び、待機で同期しない。再評価の実行は報告の直前に行う。
// 失敗は、保存済みの規則が評価できない状態（参照する属性の定義が消えたときに起きる）で作る。
//
// テストの側に置くのは、表が書かない対応だけである。操作の列の名前から worker の段、括弧の条件から
// 規則と試行の準備への変換である。対応のない名前が表に現れたら、黙って飛ばさずに失敗させる。
// 状態の名前はジョブの status と同じ綴りである。

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math/rand/v2"
	"net/http"
	"slices"
	"strconv"
	"testing"
	"time"

	groupdomain "github.com/ambi/idmagic/backend/idmanagement/group/domain"
	groupusecases "github.com/ambi/idmagic/backend/idmanagement/internal/group/usecases"
	jobsdomain "github.com/ambi/idmagic/backend/jobs/domain"
	jobsports "github.com/ambi/idmagic/backend/jobs/ports"
	"github.com/ambi/idmagic/backend/shared/spec"
	"github.com/ambi/idmagic/backend/shared/testing_statematrix"
	tenancydomain "github.com/ambi/idmagic/backend/tenancy/domain"
)

const dynamicEvaluationLifecycleSource = "../../testdata/DynamicMembershipEvaluationLifecycle.statemachine.json"

const (
	dynamicEvaluationWorker = "worker-dynamic-evaluation-model"
	dynamicEvaluationRule   = `user.email.endsWith("@example.test")`
	// dynamicEvaluationBrokenRule は保存の検査を通らない式。保存層へ直接置いて、評価できない規則を作る。
	dynamicEvaluationBrokenRule = `user.no_such_attribute == "x"`
)

var dynamicEvaluationLifecycleOperations = map[string]func(m *dynamicEvaluationLifecycleModel){
	"実行の開始":     (*dynamicEvaluationLifecycleModel).claim,
	"全件の再評価の終了": (*dynamicEvaluationLifecycleModel).settle,
}

// dynamicEvaluationLifecycleConditions は、括弧の条件を今の状態のまま成り立たせる作り方を、名前ごとに置く。
// 一つの条件に複数の作り方があるときは、すべてのセルの網羅では作り方ごとに試し、乱数の列では一つを選ぶ。
// 作れなければ false を返す。
var dynamicEvaluationLifecycleConditions = map[string]map[string]func(m *dynamicEvaluationLifecycleModel) bool{
	"": {"": func(*dynamicEvaluationLifecycleModel) bool { return true }},
	"評価を終えた、または規則がない、無効である、バージョンが異なる": {
		"評価を終えた": func(m *dynamicEvaluationLifecycleModel) bool { m.setRule(dynamicEvaluationRule, true, 0); return true },
		"規則がない": func(m *dynamicEvaluationLifecycleModel) bool {
			if err := m.fixture.groups.Delete(context.Background(), tenancydomain.DefaultTenantID, idmRefusalDynamicGroup); err != nil {
				m.t.Fatal(err)
			}
			return true
		},
		"無効である":     func(m *dynamicEvaluationLifecycleModel) bool { m.setRule(dynamicEvaluationRule, false, 0); return true },
		"バージョンが異なる": func(m *dynamicEvaluationLifecycleModel) bool { m.setRule(dynamicEvaluationRule, true, 1); return true },
	},
	"失敗し、試行が上限に達していない": {"": func(m *dynamicEvaluationLifecycleModel) bool {
		m.setRule(dynamicEvaluationBrokenRule, true, 0)
		return !m.lastAttempt()
	}},
	"失敗し、試行が上限に達した": {"": func(m *dynamicEvaluationLifecycleModel) bool {
		m.setRule(dynamicEvaluationBrokenRule, true, 0)
		m.exhaustAttempts()
		return true
	}},
}

// dynamicEvaluationUnemitted は、表が予測するが実装が発行しないイベントを、セル（と条件の作り方）ごとに置く。
// 扱いは issue #140 が決める。発行するようになったらテストが失敗するので、そのときに項目を消す。
var dynamicEvaluationUnemitted = map[string]string{
	// 再評価の開始と最終の失敗を記録するイベントを、実装は持たない。
	"queued × 実行の開始（）": "DynamicMembershipEvaluationStarted",
	"running × 全件の再評価の終了（失敗し、試行が上限に達した）": "DynamicMembershipEvaluationFailed",
	// 古いジョブは所属を変えずに成功し、REQ-IDMANAGEMENT-069 のとおりイベントを発行しない。表の遷移の行だけが食い違う。
	"running × 全件の再評価の終了（評価を終えた、または規則がない、無効である、バージョンが異なる）／規則がない":     "DynamicMembershipEvaluated",
	"running × 全件の再評価の終了（評価を終えた、または規則がない、無効である、バージョンが異なる）／無効である":     "DynamicMembershipEvaluated",
	"running × 全件の再評価の終了（評価を終えた、または規則がない、無効である、バージョンが異なる）／バージョンが異なる": "DynamicMembershipEvaluated",
}

// jobsOwnedEvents は、表に現れるが Jobs の worker が発行するイベントである。このテストは worker の
// 手順を写して呼ぶので、これを観測しても IdManagement の実装を確かめたことにならない。予測から除き、
// 発行の確認は Jobs の状態機械のテストに任せる。
var jobsOwnedEvents = []string{"JobRetried"}

// 状態遷移表のすべての状態と操作の組、条件で分かれるセルはその条件の作り方ごとに、一度ずつ試す。
func TestDynamicMembershipEvaluationLifecycleFollowsTheStateMatrixInEveryCell(t *testing.T) {
	machine := readDynamicEvaluationLifecycle(t)
	for _, cell := range machine.Cells() {
		arrangements := dynamicEvaluationLifecycleConditions[cell.Outcome.Condition]
		for _, way := range slices.Sorted(maps.Keys(arrangements)) {
			t.Run(fmt.Sprintf("%s/%s/%s/%s", cell.State, cell.Operation, cell.Outcome.Condition, way), func(t *testing.T) {
				model := newDynamicEvaluationLifecycleModel(t, machine)
				model.seed(cell.State)
				if !arrangements[way](model) {
					t.Fatalf("%s: 条件を作れない", cell)
				}
				model.apply(cell, way)
			})
		}
	}
}

// 初期状態から操作を乱数で選び続け、各段で表の予測と実装を比べる。一つのセルだけでは
// 見えない、前の操作が残した値（試行の回数、規則のバージョンなど）による食い違いを探す。
func TestDynamicMembershipEvaluationLifecycleFollowsTheStateMatrixAlongRandomWalks(t *testing.T) {
	machine := readDynamicEvaluationLifecycle(t)
	const walks, steps = 8, 12
	for walk := range walks {
		t.Run(strconv.Itoa(walk), func(t *testing.T) {
			random := rand.New(rand.NewPCG(86874, uint64(walk)))
			model := newDynamicEvaluationLifecycleModel(t, machine)
			state := machine.Initial
			model.seed(state)
			for range steps {
				operation := machine.Operations[random.IntN(len(machine.Operations))]
				cell, way := model.reachableCell(random, state, operation)
				state = model.apply(cell, way)
				model.trail = append(model.trail, dynamicEvaluationKey(cell, way))
			}
		})
	}
}

func readDynamicEvaluationLifecycle(t *testing.T) testing_statematrix.Machine {
	t.Helper()
	machine, err := testing_statematrix.Load(dynamicEvaluationLifecycleSource)
	if err != nil {
		t.Fatal(err)
	}
	for _, operation := range machine.Operations {
		if dynamicEvaluationLifecycleOperations[operation] == nil {
			t.Fatalf("状態遷移表の操作 %q を起こす手順をテストが知らない", operation)
		}
	}
	for _, cell := range machine.Cells() {
		if dynamicEvaluationLifecycleConditions[cell.Outcome.Condition] == nil {
			t.Fatalf("状態遷移表の条件 %q を作る方法をテストが知らない", cell.Outcome.Condition)
		}
	}
	requireKnownCells(t, machine, dynamicEvaluationUnemitted)
	return machine
}

// dynamicEvaluationLifecycleModel は一つの再評価のジョブを対象に、表の予測と、管理 API と worker の結果を比べる。
type dynamicEvaluationLifecycleModel struct {
	t       *testing.T
	fixture *idmRefusalFixture
	machine testing_statematrix.Machine
	admin   string
	jobID   string
	// group と version は、条件の準備で規則を作り直すための、有効化した時点の Group と規則のバージョンである。
	group   groupdomain.Group
	version int64
	// claimed は worker が取得したジョブである。報告すると空に戻る。
	claimed *jobsdomain.Job
	trail   []string
}

func newDynamicEvaluationLifecycleModel(t *testing.T, machine testing_statematrix.Machine) *dynamicEvaluationLifecycleModel {
	t.Helper()
	fixture := newIdmRefusalServer(t)
	admin := fixture.seedSession(t, "sess-dynamic-evaluation-lifecycle-model", tenancydomain.DefaultTenantID, idmRefusalAdmin)
	return &dynamicEvaluationLifecycleModel{t: t, fixture: fixture, machine: machine, admin: admin}
}

// dynamicEvaluationSeedPaths は、各状態へ初期状態から至る操作、条件、条件の作り方の列である。
var dynamicEvaluationSeedPaths = map[string][][3]string{
	"queued":    nil,
	"running":   {{"実行の開始", "", ""}},
	"succeeded": {{"実行の開始", "", ""}, {"全件の再評価の終了", "評価を終えた、または規則がない、無効である、バージョンが異なる", "評価を終えた"}},
	"failed":    {{"実行の開始", "", ""}, {"全件の再評価の終了", "失敗し、試行が上限に達した", ""}},
}

// seed は管理 API で規則を保存して有効化し、投入された再評価のジョブを state へ進める。
func (m *dynamicEvaluationLifecycleModel) seed(state string) {
	m.t.Helper()
	path, ok := dynamicEvaluationSeedPaths[state]
	if !ok {
		m.t.Fatalf("状態遷移表の状態 %q へ至る手順をテストが知らない", state)
	}
	rulePath := "/api/admin/v1/groups/" + idmRefusalDynamicGroup + "/dynamic-rule"
	for _, request := range []idmRefusalRequest{
		{method: http.MethodPut, path: rulePath, body: map[string]any{"expression": dynamicEvaluationRule}},
		{method: http.MethodPost, path: rulePath + "/enable"},
	} {
		request.sessionID, request.csrf = m.admin, idmRefusalCSRF
		if response := m.fixture.send(m.t, request); response.Code != http.StatusOK {
			m.t.Fatalf("前提が壊れている: %s %s が status=%d body=%s", request.method, request.path, response.Code, response.Body.String())
		}
	}
	jobs, err := m.fixture.jobs.ListByTenantAndKinds(context.Background(), tenancydomain.DefaultTenantID,
		[]jobsdomain.JobKind{jobsdomain.KindDynamicGroupReconcile}, 0)
	if err != nil {
		m.t.Fatal(err)
	}
	if len(jobs) != 1 {
		m.t.Fatalf("前提が壊れている: 有効化で投入した再評価のジョブが %d 件ある", len(jobs))
	}
	var params groupusecases.DynamicGroupReconcileParams
	if err := json.Unmarshal(jobs[0].Params, &params); err != nil {
		m.t.Fatal(err)
	}
	group, err := m.fixture.groups.FindByID(context.Background(), tenancydomain.DefaultTenantID, idmRefusalDynamicGroup)
	if err != nil || group == nil {
		m.t.Fatalf("前提が壊れている: 動的グループを読めない: %v", err)
	}
	m.jobID, m.version, m.group = jobs[0].ID, params.RuleVersion, *group
	for _, step := range path {
		dynamicEvaluationLifecycleConditions[step[1]][step[2]](m)
		dynamicEvaluationLifecycleOperations[step[0]](m)
	}
	if got := m.state(); got != state {
		m.t.Fatalf("前提が壊れている: %v の後の状態が %s で、%s でない", path, got, state)
	}
}

// reachableCell は、state で operation を起こしたときの結果と条件の作り方を乱数で選び、条件を準備する。
func (m *dynamicEvaluationLifecycleModel) reachableCell(random *rand.Rand, state, operation string) (testing_statematrix.Cell, string) {
	m.t.Helper()
	outcomes := slices.Clone(m.machine.Outcomes(state, operation))
	random.Shuffle(len(outcomes), func(i, j int) { outcomes[i], outcomes[j] = outcomes[j], outcomes[i] })
	for _, outcome := range outcomes {
		arrangements := dynamicEvaluationLifecycleConditions[outcome.Condition]
		ways := slices.Sorted(maps.Keys(arrangements))
		way := ways[random.IntN(len(ways))]
		if arrangements[way](m) {
			return testing_statematrix.Cell{State: state, Operation: operation, Outcome: outcome}, way
		}
	}
	m.t.Fatalf("%s × %s 列=%v: どの結果の条件も作れない", state, operation, m.trail)
	return testing_statematrix.Cell{}, ""
}

// apply は条件を準備済みの cell の操作を一度起こし、表の予測と比べて、遷移後の状態を返す。
func (m *dynamicEvaluationLifecycleModel) apply(cell testing_statematrix.Cell, way string) string {
	m.t.Helper()
	want, err := m.machine.Predict(cell, "")
	if err != nil {
		m.t.Fatal(err)
	}
	unemitted := dynamicEvaluationUnemitted[dynamicEvaluationKey(cell, way)]
	want.Events = slices.DeleteFunc(want.Events, func(event string) bool {
		return event == unemitted || slices.Contains(jobsOwnedEvents, event)
	})
	emitted := len(*m.fixture.events)
	dynamicEvaluationLifecycleOperations[cell.Operation](m)
	got := testing_statematrix.Observation{State: m.state()}
	for _, event := range (*m.fixture.events)[emitted:] {
		got.Events = append(got.Events, event.EventType())
	}
	if diff := m.machine.Compare(want, got); diff != "" {
		m.t.Fatalf("%s 列=%v: %s", dynamicEvaluationKey(cell, way), m.trail, diff)
	}
	return want.State
}

func dynamicEvaluationKey(cell testing_statematrix.Cell, way string) string {
	if way == "" {
		return cell.String()
	}
	return cell.String() + "／" + way
}

// claim は worker の取得の段を起こす。取得するジョブがなければ何もしない。
func (m *dynamicEvaluationLifecycleModel) claim() {
	m.t.Helper()
	claimed, err := m.fixture.jobs.ClaimBatch(context.Background(), dynamicEvaluationWorker, jobsdomain.LaneBulk, 10, time.Hour, time.Now().UTC())
	if err != nil {
		m.t.Fatal(err)
	}
	for _, job := range claimed {
		if job.ID == m.jobID {
			m.claimed = job
		}
	}
}

// settle は worker の実行と報告の段を起こす。持っているジョブの再評価を実行し、成功なら完了を、
// 失敗なら worker と同じく試行の数で再試行か最終の失敗を報告する。
func (m *dynamicEvaluationLifecycleModel) settle() {
	m.t.Helper()
	if m.claimed == nil {
		return
	}
	ctx := context.Background()
	now := time.Now().UTC()
	result, runErr := groupusecases.DynamicGroupReconcileHandler(m.reconcileDeps())(ctx, m.claimed)
	var err error
	if runErr == nil {
		_, err = m.fixture.jobs.Complete(ctx, m.jobID, dynamicEvaluationWorker, result, now)
	} else {
		outcome := jobsports.FailOutcome{NextStatus: jobsdomain.StatusQueued, Error: runErr.Error(), RunAt: now}
		if m.lastAttempt() {
			outcome.NextStatus = jobsdomain.StatusFailed
		}
		_, err = m.fixture.jobs.Fail(ctx, m.jobID, dynamicEvaluationWorker, outcome, now)
	}
	m.claimed = nil
	if err != nil && !errors.Is(err, jobsports.ErrJobLeaseLost) {
		m.t.Fatal(err)
	}
}

// exhaustAttempts は、持っているジョブの失敗と再取得を、試行が上限に達するまで繰り返す。
// 最後の試行での失敗という条件を作るための準備であり、途中の失敗は比べない。
func (m *dynamicEvaluationLifecycleModel) exhaustAttempts() {
	m.t.Helper()
	for m.claimed != nil && !m.lastAttempt() {
		now := time.Now().UTC()
		if _, err := m.fixture.jobs.Fail(context.Background(), m.jobID, dynamicEvaluationWorker, jobsports.FailOutcome{
			NextStatus: jobsdomain.StatusQueued, Error: "prepared failure", RunAt: now,
		}, now); err != nil {
			m.t.Fatal(err)
		}
		m.claimed = nil
		m.claim()
	}
	if m.claimed == nil {
		m.t.Fatal("前提が壊れている: 最後の試行のジョブを取得できない")
	}
}

func (m *dynamicEvaluationLifecycleModel) lastAttempt() bool {
	return m.claimed != nil && m.claimed.Attempts >= m.claimed.MaxAttempts
}

func (m *dynamicEvaluationLifecycleModel) reconcileDeps() groupusecases.DynamicGroupDeps {
	return groupusecases.DynamicGroupDeps{
		GroupRepo: m.fixture.groups, UserRepo: m.fixture.users, SchemaRepo: m.fixture.schemas,
		Emit: func(event spec.DomainEvent) error { *m.fixture.events = append(*m.fixture.events, event); return nil },
	}
}

// setRule は Group と規則を、有効化した時点のバージョンから versionOffset だけ進めたバージョンで置き直す。
// 規則の保存の検査を通さずに保存層へ書くのは、評価できない規則や、有効化を伴わないバージョンの進みを作るためである。
func (m *dynamicEvaluationLifecycleModel) setRule(expression string, enabled bool, versionOffset int64) {
	m.t.Helper()
	ctx := context.Background()
	group := m.group
	if err := m.fixture.groups.Save(ctx, &group); err != nil {
		m.t.Fatal(err)
	}
	now := time.Now().UTC()
	if err := m.fixture.groups.SaveDynamicRule(ctx, &groupdomain.DynamicGroupRule{
		TenantID: tenancydomain.DefaultTenantID, GroupID: idmRefusalDynamicGroup, Expression: expression,
		Version: m.version + versionOffset, Enabled: enabled, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		m.t.Fatal(err)
	}
}

// state は再評価のジョブの status を返す。
func (m *dynamicEvaluationLifecycleModel) state() string {
	m.t.Helper()
	job, err := m.fixture.jobs.Get(context.Background(), m.jobID)
	if err != nil {
		m.t.Fatal(err)
	}
	return string(job.Status)
}
