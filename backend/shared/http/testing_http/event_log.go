package testing_http

import (
	"slices"
	"sync"
	"testing"

	"github.com/ambi/idmagic/backend/shared/spec"
)

// EventLog は `Deps.Emit` が受けたイベントを発行順に覚える。
//
// 宣言済みの具体例の `Then` は「どのイベントが発行されるか」で書かれていることが多く、
// 応答だけを読むテストは、状態は変えたが通知を出さない実装を通してしまう。
//
// 排他するのは、`httptest.Server` 越しに動かすテストが同じ log へ並行に書くためである。
type EventLog struct {
	mu     sync.Mutex
	events []spec.DomainEvent
}

// Record はイベントを 1 件加える。`Deps.Emit` へそのまま渡せる。
func (l *EventLog) Record(event spec.DomainEvent) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.events = append(l.events, event)
}

// Types は発行されたイベント型を発行順に返す。
func (l *EventLog) Types() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	types := make([]string, len(l.events))
	for i, event := range l.events {
		types[i] = event.EventType()
	}
	return types
}

// All は発行されたイベントを発行順に複製して返す。型だけでは「どの主体について
// 発行されたか」を読めない具体例のためにある。
func (l *EventLog) All() []spec.DomainEvent {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.events)
}

// AssertEmitted は、名指したイベント型がすべて発行されたことを確かめる。
func (l *EventLog) AssertEmitted(t *testing.T, eventTypes ...string) {
	t.Helper()
	emitted := l.Types()
	for _, want := range eventTypes {
		if !slices.Contains(emitted, want) {
			t.Fatalf("%s が発行されていない: %v", want, emitted)
		}
	}
}

// AssertNotEmitted は、拒否がそのイベントを 1 件も残していないことを確かめる。
func (l *EventLog) AssertNotEmitted(t *testing.T, eventTypes ...string) {
	t.Helper()
	emitted := l.Types()
	for _, unwanted := range eventTypes {
		if slices.Contains(emitted, unwanted) {
			t.Fatalf("%s が発行されている: %v", unwanted, emitted)
		}
	}
}
