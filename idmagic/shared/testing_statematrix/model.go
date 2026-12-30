package testing_statematrix

import (
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// Subject は、状態機械に従う一つの記録と、その記録に操作を起こす入口である。
// 知らない状態、操作、条件を受け取ったら、黙って飛ばさずに t を失敗させる。
type Subject interface {
	// Seed は記録を state で置く。
	Seed(t *testing.T, state string)
	// Apply は cell の条件を今の記録に準備して操作を一度起こし、観測した結果を返す。
	Apply(t *testing.T, cell Cell) Observation
}

// Model は、一つの状態機械の表と実装を比べるテストである。
type Model struct {
	// Source は状態機械の一次情報のパスである。
	Source string
	// Seed は乱数の種である。
	Seed uint64
	// Event は、同じ二つの状態の間に複数の遷移がある表で、cell の遷移が発行するイベントを返す。
	// nil か空なら、遷移の表の行が一つだけであることを求める。
	Event func(cell Cell) string
	// Silent は、遷移の表の「イベント」の列のうち、ドメインイベントを発行しない契機である。
	// 予測から除く。
	Silent []string
	// Labels は、「イベント」の列のすべてが遷移の名前で、ドメインイベントではないことを表す。
	// イベントを比べない。
	Labels bool
	// Then は、セルの遷移に同じ要求の中で続く操作を、結果の条件ごとに示す。予測は続く操作の結果になる。
	Then map[string]string
	// Known は、表と違うと分かっている応答を、セルの文字列（Cell.String）ごとに示す。予測の応答を置き換えるので、
	// 実装か表を直すとテストが失敗し、ここから消すことになる。状態とイベントは置き換えない。
	Known map[string]string
	// New は、ほかの対象と記録を共有しない新しい対象を作る。
	New func(t *testing.T) Subject
}

// Check は、表のすべてのセルを一度ずつ試し、続けて初期状態から乱数で選んだ操作の列を試す。
// 操作の列は、一つのセルだけでは見えない、前の操作が残した値による食い違いを探す。
func (m Model) Check(t *testing.T) {
	t.Helper()
	machine, err := Load(m.Source)
	if err != nil {
		t.Fatal(err)
	}
	for name := range m.Known {
		if !slices.ContainsFunc(machine.Cells(), func(cell Cell) bool { return cell.String() == name }) {
			t.Fatalf("%s: 表に %q のセルがない", m.Source, name)
		}
	}
	if machine.Initial == "" {
		t.Fatalf("%s: 初期状態がない", m.Source)
	}
	for _, cell := range machine.Cells() {
		t.Run(cell.State+"/"+cell.Operation+"/"+cell.Outcome.Condition, func(t *testing.T) {
			subject := m.New(t)
			subject.Seed(t, cell.State)
			m.apply(t, machine, subject, cell, nil)
		})
	}
	const walks, steps = 8, 12
	for walk := range walks {
		t.Run("乱数の操作列/"+strconv.Itoa(walk), func(t *testing.T) {
			random := rand.New(rand.NewPCG(m.Seed, uint64(walk))) //nolint:gosec // 再現できる列を作るための乱数で、秘密の値には使わない。
			subject := m.New(t)
			state := machine.Initial
			subject.Seed(t, state)
			var trail []string
			for range steps {
				operation := machine.Operations[random.IntN(len(machine.Operations))]
				outcomes := machine.Outcomes(state, operation)
				cell := Cell{State: state, Operation: operation, Outcome: outcomes[random.IntN(len(outcomes))]}
				trail = append(trail, cell.String())
				state = m.apply(t, machine, subject, cell, trail)
			}
		})
	}
}

// apply は cell を一度試し、表の予測と比べて、遷移後の状態を返す。
func (m Model) apply(t *testing.T, machine Machine, subject Subject, cell Cell, trail []string) string {
	t.Helper()
	want := m.predict(t, machine, cell)
	got := subject.Apply(t, cell)
	if m.Labels {
		got.Events = nil
	}
	if diff := machine.Compare(want, got); diff != "" {
		t.Fatalf("%s 列=%v: %s", cell, trail, diff)
	}
	return want.State
}

func (m Model) predict(t *testing.T, machine Machine, cell Cell) Observation {
	t.Helper()
	event := ""
	if m.Event != nil && cell.Outcome.Kind == Transition {
		event = m.Event(cell)
	}
	want, err := machine.Predict(cell, event)
	if err != nil {
		t.Fatal(err)
	}
	if next, ok := m.Then[cell.Outcome.Condition]; ok {
		outcomes := machine.Outcomes(want.State, next)
		if len(outcomes) != 1 {
			t.Fatalf("%s に続く %s × %s の結果が %d 個ある。一つでなければ予測できない", cell, want.State, next, len(outcomes))
		}
		followed := m.predict(t, machine, Cell{State: want.State, Operation: next, Outcome: outcomes[0]})
		followed.Events = append(want.Events, followed.Events...)
		want = followed
	}
	if refusal, ok := m.Known[cell.String()]; ok {
		want.Refusal = refusal
	}
	want.Events = slices.DeleteFunc(slices.Clone(want.Events), func(event string) bool {
		return m.Labels || slices.Contains(m.Silent, event)
	})
	return want
}

// StateName は、実装の状態の値（`user_code_entered` など）を、表の状態の名前（`UserCodeEntered`）にする。
func StateName[S ~string](value S) string {
	var name strings.Builder
	for part := range strings.SplitSeq(string(value), "_") {
		if part != "" {
			name.WriteString(strings.ToUpper(part[:1]) + part[1:])
		}
	}
	return name.String()
}
