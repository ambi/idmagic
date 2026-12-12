package handlers_http_test

// データのエクスポートのライフサイクルを、状態遷移表（マトリクス形式）から予測し、管理 API と
// worker の手順で観測した結果と比べる。表は実行時に状態機械の一次情報 backend/idmanagement/testdata/
// DataExportLifecycle.statemachine.json から読み、ここへ写さない。
//
// 生成の開始と終了は worker が起こす。worker は非同期に動くので、テストは worker の各段
// （ジョブの取得と生成、完了か失敗の報告、確定通知）を同じ保存層へ向けて一段ずつ呼び、待機で同期しない。
// 生成の成否は表の条件として終了の段で選ぶ。生成そのものは開始の段で成功させ、失敗の条件では
// worker が失敗を報告する手順を通す。生成器の失敗の分類は export_refusal_effects_test.go が扱う。
// 保持期限の経過は処理ではなく時間の経過なので、HTTP の入口が読むジョブの時刻を過去へずらして起こす。
//
// テストの側に置くのは、表が書かない対応だけである。操作の列の名前から HTTP 要求または worker の段、
// 括弧の条件から生成の成否と試行の上限の確認への変換である。対応のない名前が表に現れたら、
// 黙って飛ばさずに失敗させる。状態の名前は管理 API が返す status と同じ綴りである。

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/http"
	"slices"
	"strconv"
	"testing"
	"time"

	idmusecases "github.com/ambi/idmagic/backend/idmanagement/internal/usecases"
	jobsdomain "github.com/ambi/idmagic/backend/jobs/domain"
	jobsports "github.com/ambi/idmagic/backend/jobs/ports"
	"github.com/ambi/idmagic/backend/shared/testing_statematrix"
	tenancydomain "github.com/ambi/idmagic/backend/tenancy/domain"
)

const dataExportLifecycleSource = "../../testdata/DataExportLifecycle.statemachine.json"

const (
	dataExportCollection = "/api/admin/v1/users/exports"
	dataExportWorker     = "worker-data-export-model"
)

// dataExportLifecycleOperations は、状態遷移表の操作の列から、その操作を起こして拒否の応答を返す手順である。
var dataExportLifecycleOperations = map[string]func(m *dataExportLifecycleModel) string{
	"生成の開始":  (*dataExportLifecycleModel).claim,
	"生成の終了":  (*dataExportLifecycleModel).settle,
	"ダウンロード": func(m *dataExportLifecycleModel) string { return m.sendAdmin(http.MethodGet, "/file") },
	"取り消し":   func(m *dataExportLifecycleModel) string { return m.sendAdmin(http.MethodPost, "/cancel") },
	"保持期限の経過": func(m *dataExportLifecycleModel) string {
		m.clock.elapse(m.t, m.exportID, idmusecases.DataExportTTL+24*time.Hour)
		return ""
	},
}

// dataExportLifecycleConditions は、括弧の条件を今の状態のまま成り立たせる準備である。
// 成り立たせられなければ false を返す。
var dataExportLifecycleConditions = map[string]func(m *dataExportLifecycleModel) bool{
	"":        func(*dataExportLifecycleModel) bool { return true },
	"生成が成功した": func(m *dataExportLifecycleModel) bool { m.generationFails = false; return true },
	"生成が失敗し、試行が上限に達していない": func(m *dataExportLifecycleModel) bool { m.generationFails = true; return !m.lastAttempt() },
	"生成が失敗し、試行が上限に達した":    func(m *dataExportLifecycleModel) bool { m.generationFails = true; return m.lastAttempt() },
}

// dataExportUnreachable は、実装では条件を作れないセルと、その扱いを決める issue である。
// 作れるようになったらテストが失敗するので、そのときに項目を消す。
var dataExportUnreachable = map[string]string{
	// エクスポートは一試行で投入するので、失敗した試行が再試行へ戻ることがない。
	"running × 生成の終了（生成が失敗し、試行が上限に達していない）": "issue #140",
}

// dataExportUnemitted は、表が予測するが実装が発行しないイベントを、セルごとに置く。扱いは issue #140 が決める。
// 発行するようになったらテストが失敗するので、そのときに項目を消す。
var dataExportUnemitted = map[string]string{
	// 保持期限の経過は読み出しの時刻で決まる派生の状態であり、経過を記録する処理がない。
	"succeeded × 保持期限の経過（）": "DataExportExpired",
}

// 状態遷移表のすべての状態と操作の組、条件で分かれるセルはその条件ごとに、一度ずつ試す。
func TestDataExportLifecycleFollowsTheStateMatrixInEveryCell(t *testing.T) {
	machine := readDataExportLifecycle(t)
	for _, cell := range machine.Cells() {
		t.Run(fmt.Sprintf("%s/%s/%s", cell.State, cell.Operation, cell.Outcome.Condition), func(t *testing.T) {
			model := newDataExportLifecycleModel(t, machine)
			model.seed(cell.State)
			reachable := dataExportLifecycleConditions[cell.Outcome.Condition](model)
			if _, known := dataExportUnreachable[cell.String()]; known == reachable {
				t.Fatalf("%s: 条件を作れるか=%v で、到達しないセルの一覧と食い違う", cell, reachable)
			}
			if reachable {
				model.apply(cell)
			}
		})
	}
}

// 初期状態から操作を乱数で選び続け、各段で表の予測と実装を比べる。一つのセルだけでは
// 見えない、前の操作が残した値（worker が持つ取得、経過した時間など）による食い違いを探す。
func TestDataExportLifecycleFollowsTheStateMatrixAlongRandomWalks(t *testing.T) {
	machine := readDataExportLifecycle(t)
	const walks, steps = 8, 12
	for walk := range walks {
		t.Run(strconv.Itoa(walk), func(t *testing.T) {
			random := rand.New(rand.NewPCG(86874, uint64(walk)))
			model := newDataExportLifecycleModel(t, machine)
			state := machine.Initial
			model.seed(state)
			for range steps {
				operation := machine.Operations[random.IntN(len(machine.Operations))]
				cell := model.reachableCell(random, state, operation)
				state = model.apply(cell)
				model.trail = append(model.trail, cell.String())
			}
		})
	}
}

func readDataExportLifecycle(t *testing.T) testing_statematrix.Machine {
	t.Helper()
	machine, err := testing_statematrix.Load(dataExportLifecycleSource)
	if err != nil {
		t.Fatal(err)
	}
	for _, operation := range machine.Operations {
		if dataExportLifecycleOperations[operation] == nil {
			t.Fatalf("状態遷移表の操作 %q を起こす手順をテストが知らない", operation)
		}
	}
	for _, cell := range machine.Cells() {
		if dataExportLifecycleConditions[cell.Outcome.Condition] == nil {
			t.Fatalf("状態遷移表の条件 %q を作る方法をテストが知らない", cell.Outcome.Condition)
		}
	}
	requireKnownCells(t, machine, dataExportUnreachable)
	requireKnownCells(t, machine, dataExportUnemitted)
	return machine
}

// dataExportLifecycleModel は一つのエクスポートを対象に、表の予測と、管理 API と worker の結果を比べる。
type dataExportLifecycleModel struct {
	t        *testing.T
	fixture  *idmRefusalFixture
	machine  testing_statematrix.Machine
	clock    *elapsingJobRepository
	admin    string
	exportID string
	// claimed は worker が取得して生成を終えたジョブと、その生成結果である。報告すると空に戻る。
	claimed *jobsdomain.Job
	result  json.RawMessage
	// generationFails は、終了の段で worker が生成の失敗を報告するか。
	generationFails bool
	trail           []string
}

func newDataExportLifecycleModel(t *testing.T, machine testing_statematrix.Machine) *dataExportLifecycleModel {
	t.Helper()
	fixture := newIdmRefusalServer(t)
	clock := &elapsingJobRepository{JobRepository: fixture.jobClock.JobRepository, elapsed: map[string]elapsedJob{}}
	fixture.jobClock.JobRepository = clock
	admin := fixture.seedSession(t, "sess-data-export-lifecycle-model", tenancydomain.DefaultTenantID, idmRefusalAdmin)
	return &dataExportLifecycleModel{t: t, fixture: fixture, machine: machine, clock: clock, admin: admin}
}

// dataExportSeedPaths は、各状態へ初期状態から至る操作と条件の列である。状態は公開の手順だけで作り、
// 保存層へ直接書かない。エクスポートの状態はジョブの状態と時刻から導くので、直接書くと
// 導出の誤りを素通りさせる。
var dataExportSeedPaths = map[string][][2]string{
	"queued":    nil,
	"running":   {{"生成の開始", ""}},
	"succeeded": {{"生成の開始", ""}, {"生成の終了", "生成が成功した"}},
	"failed":    {{"生成の開始", ""}, {"生成の終了", "生成が失敗し、試行が上限に達した"}},
	"canceled":  {{"取り消し", ""}},
	"expired":   {{"生成の開始", ""}, {"生成の終了", "生成が成功した"}, {"保持期限の経過", ""}},
}

// seed はエクスポートを開始し、state へ至る操作を順に起こす。
func (m *dataExportLifecycleModel) seed(state string) {
	m.t.Helper()
	path, ok := dataExportSeedPaths[state]
	if !ok {
		m.t.Fatalf("状態遷移表の状態 %q へ至る手順をテストが知らない", state)
	}
	started := m.fixture.send(m.t, idmRefusalRequest{
		method: http.MethodPost, path: dataExportCollection, sessionID: m.admin, csrf: idmRefusalCSRF,
		body: map[string]any{"columns": []string{"preferred_username", "email"}},
	})
	m.exportID = startedExportID(m.t, started)
	for _, step := range path {
		dataExportLifecycleConditions[step[1]](m)
		dataExportLifecycleOperations[step[0]](m)
	}
	if got := m.state(); got != state {
		m.t.Fatalf("前提が壊れている: %v の後の状態が %s で、%s でない", path, got, state)
	}
}

// reachableCell は、state で operation を起こしたときの結果を乱数で選び、その条件を準備する。
// 実装で作れない条件の結果は選ばない。
func (m *dataExportLifecycleModel) reachableCell(random *rand.Rand, state, operation string) testing_statematrix.Cell {
	m.t.Helper()
	outcomes := slices.Clone(m.machine.Outcomes(state, operation))
	random.Shuffle(len(outcomes), func(i, j int) { outcomes[i], outcomes[j] = outcomes[j], outcomes[i] })
	for _, outcome := range outcomes {
		if dataExportLifecycleConditions[outcome.Condition](m) {
			return testing_statematrix.Cell{State: state, Operation: operation, Outcome: outcome}
		}
	}
	m.t.Fatalf("%s × %s 列=%v: どの結果の条件も作れない", state, operation, m.trail)
	return testing_statematrix.Cell{}
}

// apply は条件を準備済みの cell の操作を一度起こし、表の予測と比べて、遷移後の状態を返す。
func (m *dataExportLifecycleModel) apply(cell testing_statematrix.Cell) string {
	m.t.Helper()
	want, err := m.machine.Predict(cell, "")
	if err != nil {
		m.t.Fatal(err)
	}
	if unemitted, ok := dataExportUnemitted[cell.String()]; ok {
		want.Events = slices.DeleteFunc(want.Events, func(event string) bool { return event == unemitted })
	}
	emitted := len(*m.fixture.events)
	got := testing_statematrix.Observation{Refusal: dataExportLifecycleOperations[cell.Operation](m)}
	got.State = m.state()
	for _, event := range (*m.fixture.events)[emitted:] {
		got.Events = append(got.Events, event.EventType())
	}
	if diff := m.machine.Compare(want, got); diff != "" {
		m.t.Fatalf("%s 列=%v: %s", cell, m.trail, diff)
	}
	return want.State
}

// claim は worker の取得の段を起こす。対象のジョブを取得したら、worker と同じく生成まで進め、
// 結果を報告の段まで持つ。取得するジョブがなければ何もしない。
func (m *dataExportLifecycleModel) claim() string {
	m.t.Helper()
	ctx := context.Background()
	claimed, err := m.fixture.jobs.ClaimBatch(ctx, dataExportWorker, jobsdomain.LaneBulk, 10, time.Hour, time.Now().UTC())
	if err != nil {
		m.t.Fatal(err)
	}
	for _, job := range claimed {
		if job.ID != m.exportID {
			continue
		}
		result, err := idmusecases.DataExportHandler(m.fixture.exportJobDeps())(ctx, job)
		if err != nil {
			m.t.Fatalf("前提が壊れている: 生成が失敗した: %v", err)
		}
		m.claimed, m.result = job, result
	}
	return ""
}

// settle は worker の報告の段を起こす。持っているジョブの完了か失敗を報告し、保存できたら
// 確定通知を呼ぶ。取り消しなどでリースを失っていれば、worker と同じく何も報告しない。
func (m *dataExportLifecycleModel) settle() string {
	m.t.Helper()
	if m.claimed == nil {
		return ""
	}
	ctx := context.Background()
	now := time.Now().UTC()
	var settled *jobsdomain.Job
	var err error
	if m.generationFails {
		outcome := jobsports.FailOutcome{NextStatus: jobsdomain.StatusQueued, Error: "export_failed", RunAt: now}
		if m.lastAttempt() {
			outcome.NextStatus = jobsdomain.StatusFailed
		}
		settled, err = m.fixture.jobs.Fail(ctx, m.exportID, dataExportWorker, outcome, now)
	} else {
		settled, err = m.fixture.jobs.Complete(ctx, m.exportID, dataExportWorker, m.result, now)
	}
	m.claimed, m.result = nil, nil
	if errors.Is(err, jobsports.ErrJobLeaseLost) {
		return ""
	}
	if err != nil {
		m.t.Fatal(err)
	}
	idmusecases.DataExportSettlementHandler(m.fixture.exportJobDeps())(ctx, settled)
	return ""
}

// lastAttempt は、worker が持つ試行が上限に達しているかを返す。worker と同じく、取得した時点の試行の数で決める。
func (m *dataExportLifecycleModel) lastAttempt() bool {
	return m.claimed != nil && m.claimed.Attempts >= m.claimed.MaxAttempts
}

func (m *dataExportLifecycleModel) sendAdmin(method, suffix string) string {
	m.t.Helper()
	response := m.fixture.send(m.t, idmRefusalRequest{
		method: method, path: dataExportCollection + "/" + m.exportID + suffix, sessionID: m.admin, csrf: idmRefusalCSRF,
	})
	return idmRefusalOf(m.t, response)
}

// state は管理 API が返すエクスポートの status を返す。
func (m *dataExportLifecycleModel) state() string {
	m.t.Helper()
	response := m.fixture.send(m.t, idmRefusalRequest{
		method: http.MethodGet, path: dataExportCollection + "/" + m.exportID, sessionID: m.admin,
	})
	if response.Code != http.StatusOK {
		m.t.Fatalf("エクスポートを読めない: status=%d body=%s", response.Code, response.Body.String())
	}
	var body struct {
		Status string `json:"status"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		m.t.Fatal(err)
	}
	return body.Status
}

// elapsingJobRepository は、経過の前に書かれたジョブの時刻を、読み出すときに経過の分だけ過去へずらす装飾である。
// エクスポートの保持期限は読み出しの時刻とジョブの時刻の比較で決まり、HTTP のハンドラーは時計を
// 注入していない。期限の判定には触れないので、判定そのものを消すことはない。
// 経過の後に更新されたジョブ（経過の後の完了など）の更新時刻は、その更新の時点の時刻なのでずらさない。
type elapsingJobRepository struct {
	jobsports.JobRepository
	elapsed map[string]elapsedJob
}

// elapsedJob は一つのジョブに積み重ねた経過である。updatedAt は最後の経過の時点の更新時刻で、
// 保存された更新時刻がこれと異なれば、その後に更新されている。
type elapsedJob struct {
	created, updated time.Duration
	updatedAt        time.Time
}

// elapse は jobID のジョブにとって d だけ時間が過ぎたことにする。
func (r *elapsingJobRepository) elapse(t *testing.T, jobID string, d time.Duration) {
	t.Helper()
	job, err := r.JobRepository.Get(context.Background(), jobID)
	if err != nil {
		t.Fatal(err)
	}
	previous := r.elapsed[jobID]
	next := elapsedJob{created: previous.created + d, updated: d, updatedAt: job.UpdatedAt}
	if previous.updatedAt.Equal(job.UpdatedAt) {
		next.updated += previous.updated
	}
	r.elapsed[jobID] = next
}

func (r *elapsingJobRepository) Get(ctx context.Context, jobID string) (*jobsdomain.Job, error) {
	job, err := r.JobRepository.Get(ctx, jobID)
	if err != nil {
		return nil, err
	}
	return r.age(job), nil
}

func (r *elapsingJobRepository) ListByTenantAndKinds(ctx context.Context, tenantID string, kinds []jobsdomain.JobKind, limit int) ([]*jobsdomain.Job, error) {
	jobs, err := r.JobRepository.ListByTenantAndKinds(ctx, tenantID, kinds, limit)
	for index, job := range jobs {
		jobs[index] = r.age(job)
	}
	return jobs, err
}

func (r *elapsingJobRepository) age(job *jobsdomain.Job) *jobsdomain.Job {
	elapsed, ok := r.elapsed[job.ID]
	if !ok {
		return job
	}
	aged := *job
	aged.CreatedAt = job.CreatedAt.Add(-elapsed.created)
	if job.UpdatedAt.Equal(elapsed.updatedAt) {
		aged.UpdatedAt = job.UpdatedAt.Add(-elapsed.updated)
	}
	return &aged
}
