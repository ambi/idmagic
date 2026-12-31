package testing_statematrix_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ambi/idmagic/idmagic/shared/testing_statematrix"
)

const fixture = "testdata/TaskLifecycle.statemachine.json"

func TestLoadReturnsTheMachineWithEveryCell(t *testing.T) {
	machine, err := testing_statematrix.Load(fixture)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"Ready", "Done"}; !reflect.DeepEqual(machine.States, want) {
		t.Fatalf("States=%v, want %v", machine.States, want)
	}
	if machine.Initial != "Ready" {
		t.Fatalf("Initial=%q, want Ready", machine.Initial)
	}
	if want := []string{"実行", "取り消し"}; !reflect.DeepEqual(machine.Operations, want) {
		t.Fatalf("Operations=%v, want %v", machine.Operations, want)
	}
	for _, tc := range []struct {
		state, operation string
		want             []testing_statematrix.Outcome
	}{
		{"Ready", "実行", []testing_statematrix.Outcome{{Kind: testing_statematrix.Transition, To: "Done"}}},
		{"Ready", "取り消し", []testing_statematrix.Outcome{
			{Kind: testing_statematrix.NoOp, Condition: "期限内"},
			{Kind: testing_statematrix.Refusal, Refusal: "409 task_expired", Condition: "期限後"},
		}},
		{"Done", "実行", []testing_statematrix.Outcome{{Kind: testing_statematrix.NoOp}}},
		{"Done", "取り消し", []testing_statematrix.Outcome{{Kind: testing_statematrix.Refusal, Refusal: "404 task_not_found"}}},
	} {
		if got := machine.Outcomes(tc.state, tc.operation); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("Outcomes(%s, %s)=%+v, want %+v", tc.state, tc.operation, got, tc.want)
		}
	}
}

func TestEventForNamesTheTransitionTableEvent(t *testing.T) {
	machine, err := testing_statematrix.Load(fixture)
	if err != nil {
		t.Fatal(err)
	}
	if event, ok := machine.EventFor("Ready", "Done"); !ok || event != "TaskDone" {
		t.Fatalf("EventFor(Ready, Done)=%q, %v, want TaskDone, true", event, ok)
	}
	if _, ok := machine.EventFor("Done", "Ready"); ok {
		t.Fatal("EventFor(Done, Ready) found a transition the table does not list")
	}
	if want := []string{"TaskDone"}; !reflect.DeepEqual(machine.Events(), want) {
		t.Fatalf("Events()=%v, want %v", machine.Events(), want)
	}
}

// 一次情報の形の誤りは `check-spec` も拒否するが、テストが誤った一次情報から予測を始めないよう、
// 読み取りでも予測に要る形を確かめる。
func TestLoadRejectsAMalformedSource(t *testing.T) {
	data, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	source := string(data)
	for _, tc := range []struct{ name, source, want string }{
		{"missing file", "", "no such file"},
		{"unknown field", strings.Replace(source, `"operations"`, `"extra": 1, "operations"`, 1), "extra"},
		{"unknown kind", strings.Replace(source, `"kind": "noop" }]`, `"kind": "skip" }]`, 1), "skip"},
		{"missing cell", strings.Replace(source, `"取り消し": [{ "kind": "refusal", "response": "404 task_not_found" }]`, `"取り消し": []`, 1), "Done × 取り消し"},
		{"missing row", strings.Replace(source, `"Done": {`, `"Gone": {`, 1), "Done"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "machine.statemachine.json")
			if tc.source != "" {
				if err := os.WriteFile(path, []byte(tc.source), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			_, err := testing_statematrix.Load(path)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err=%v, want an error naming %q", err, tc.want)
			}
		})
	}
}

func TestCellsListEveryOutcomeOfEveryCell(t *testing.T) {
	machine, err := testing_statematrix.Load(fixture)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, cell := range machine.Cells() {
		got = append(got, cell.String())
	}
	want := []string{"Ready × 実行（）", "Ready × 取り消し（期限内）", "Ready × 取り消し（期限後）", "Done × 実行（）", "Done × 取り消し（）"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Cells()=%v, want %v", got, want)
	}
}

func TestPredictNamesTheStateAndEventsTheCellDescribes(t *testing.T) {
	machine, err := testing_statematrix.Load(fixture)
	if err != nil {
		t.Fatal(err)
	}
	cells := machine.Cells()
	for _, tc := range []struct {
		cell  testing_statematrix.Cell
		event string
		want  testing_statematrix.Observation
	}{
		{cells[0], "", testing_statematrix.Observation{State: "Done", Events: []string{"TaskDone"}}},
		{cells[0], "TaskDone", testing_statematrix.Observation{State: "Done", Events: []string{"TaskDone"}}},
		{cells[1], "", testing_statematrix.Observation{State: "Ready"}},
		{cells[2], "", testing_statematrix.Observation{State: "Ready", Refusal: "409 task_expired"}},
	} {
		got, err := machine.Predict(tc.cell, tc.event)
		if err != nil || !reflect.DeepEqual(got, tc.want) {
			t.Errorf("Predict(%s, %q)=%+v, %v, want %+v", tc.cell, tc.event, got, err, tc.want)
		}
	}
	if _, err := machine.Predict(cells[0], "TaskCanceled"); err == nil {
		t.Error("Predict accepted an event the transition table does not list")
	}
}

// 同じ二つの状態の間に複数の行がある表では、イベントを選ばずに予測しない。
func TestPredictRefusesToGuessAmongTransitionsBetweenTheSameStates(t *testing.T) {
	machine := testing_statematrix.Machine{Transitions: []testing_statematrix.TransitionRow{
		{From: "Active", Event: "Updated", To: "Active"},
		{From: "Active", Event: "Enabled", To: "Active"},
	}}
	cell := testing_statematrix.Cell{State: "Active", Operation: "再有効化", Outcome: testing_statematrix.Outcome{Kind: testing_statematrix.Transition, To: "Active"}}
	if _, err := machine.Predict(cell, ""); err == nil {
		t.Fatal("Predict chose one of two transitions between the same states")
	}
	got, err := machine.Predict(cell, "Enabled")
	if err != nil || !reflect.DeepEqual(got.Events, []string{"Enabled"}) {
		t.Fatalf("Predict(Enabled)=%+v, %v, want the Enabled event", got, err)
	}
}

// 「Effects」が遷移の表の別のイベントを名指す遷移は、そのイベントを先に発行すると予測する。
// 行のイベント自身と、表のイベントではない文面は、予測に加えない。
func TestPredictPlacesAnotherTableEventNamedByTheEffectsFirst(t *testing.T) {
	machine := testing_statematrix.Machine{Transitions: []testing_statematrix.TransitionRow{
		{From: "Ready", Event: "Failed", To: "Waiting", Effects: "Failed"},
		{From: "Ready", Event: "GaveUp", To: "Dead", Effects: "Failed"},
		{From: "Ready", Event: "Finished", To: "Done", Effects: "結果を保存する"},
	}}
	for to, want := range map[string][]string{"Waiting": {"Failed"}, "Dead": {"Failed", "GaveUp"}, "Done": {"Finished"}} {
		cell := testing_statematrix.Cell{State: "Ready", Operation: "実行", Outcome: testing_statematrix.Outcome{Kind: testing_statematrix.Transition, To: to}}
		got, err := machine.Predict(cell, "")
		if err != nil || !reflect.DeepEqual(got.Events, want) {
			t.Errorf("Predict(%s)=%+v, %v, want events %v", cell, got, err, want)
		}
	}
}

func TestCompareNamesEachDifferenceAndIgnoresEventsOutsideTheTable(t *testing.T) {
	machine, err := testing_statematrix.Load(fixture)
	if err != nil {
		t.Fatal(err)
	}
	want := testing_statematrix.Observation{State: "Done", Events: []string{"TaskDone"}}
	if diff := machine.Compare(want, testing_statematrix.Observation{State: "Done", Events: []string{"Audited", "TaskDone"}}); diff != "" {
		t.Fatalf("Compare reported %q for an event outside the table", diff)
	}
	for _, tc := range []struct {
		name string
		got  testing_statematrix.Observation
		want string
	}{
		{"refusal", testing_statematrix.Observation{Refusal: "409 task_expired", State: "Done", Events: []string{"TaskDone"}}, "応答"},
		{"state", testing_statematrix.Observation{State: "Ready", Events: []string{"TaskDone"}}, "状態"},
		{"missing event", testing_statematrix.Observation{State: "Done"}, "イベント"},
		{"repeated event", testing_statematrix.Observation{State: "Done", Events: []string{"TaskDone", "TaskDone"}}, "イベント"},
	} {
		if diff := machine.Compare(want, tc.got); !strings.Contains(diff, tc.want) {
			t.Errorf("%s: Compare=%q, want a difference naming %s", tc.name, diff, tc.want)
		}
	}
}
