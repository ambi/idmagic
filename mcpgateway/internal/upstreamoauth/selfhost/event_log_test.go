package selfhost_test

import (
	"slices"
	"sync"

	"github.com/ambi/idmagic/mcpgateway/internal/shared/events"
)

// eventLog は発行されたイベントを発行順に覚える。
type eventLog struct {
	mu     sync.Mutex
	events []events.Event
}

func (l *eventLog) Record(event events.Event) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.events = append(l.events, event)
}

func (l *eventLog) All() []events.Event {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.events)
}
