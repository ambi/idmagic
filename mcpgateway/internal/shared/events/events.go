// Package events は、MCP Gateway のモジュールが発行し、監査ログへ書くイベントの形を定める。
// イベントは Gateway のログだけへ届き、IdMagic の監査の契約には含まれない。
package events

import (
	"encoding/json"
	"time"
)

// Event は監査ログへ書く一つの事実である。
type Event interface {
	EventType() string
	OccurredAt() time.Time
}

// Marshal は、イベントの項目に type と occurredAt を加えた JSON を返す。
func Marshal(event Event) ([]byte, error) {
	payload, err := json.Marshal(event)
	if err != nil {
		return nil, err
	}
	var wire map[string]any
	if err := json.Unmarshal(payload, &wire); err != nil {
		return nil, err
	}
	wire["type"] = event.EventType()
	wire["occurredAt"] = event.OccurredAt().UTC().Format(time.RFC3339Nano)
	return json.Marshal(wire)
}
