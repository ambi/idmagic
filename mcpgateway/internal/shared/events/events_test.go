package events

import (
	"testing"
	"time"
)

type linked struct {
	ConnectorID string `json:"connectorId"`
	at          time.Time
}

func (linked) EventType() string       { return "Linked" }
func (e linked) OccurredAt() time.Time { return e.at }

func TestMarshalAddsTheTypeAndTheUTCTime(t *testing.T) {
	at := time.Date(2026, 1, 2, 9, 0, 0, 0, time.FixedZone("JST", 9*60*60))
	raw, err := Marshal(linked{ConnectorID: "c1", at: at})
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"connectorId":"c1","occurredAt":"2026-01-02T00:00:00Z","type":"Linked"}`; string(raw) != want {
		t.Fatalf("got %s; want %s", raw, want)
	}
}
