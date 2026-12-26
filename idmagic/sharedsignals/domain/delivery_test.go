package domain_test

import (
	"testing"
	"time"

	ssdomain "github.com/ambi/idmagic/idmagic/sharedsignals/domain"
)

func validCaepEvent() ssdomain.CaepEvent {
	return ssdomain.CaepEvent{
		EventType: ssdomain.CaepEventTypeSessionRevoked,
		Subject: ssdomain.SsfSubject{
			SubjectType: ssdomain.SsfSubjectTypeAgent,
			TenantID:    "tenant-a",
			PrincipalID: "agent_1",
		},
		EventTimestamp:   time.Now().UTC(),
		InitiatingEntity: ssdomain.InitiatingEntityAdmin,
	}
}

func validDelivery() ssdomain.SecurityEventDelivery {
	event := validCaepEvent()
	return ssdomain.SecurityEventDelivery{
		ID:        "delivery_1",
		TenantID:  "tenant-a",
		StreamID:  "stream_1",
		SetJTI:    "jti_1",
		Event:     &event,
		Status:    ssdomain.SecurityEventDeliveryStatusPending,
		CreatedAt: time.Now().UTC(),
	}
}

// TestSecurityEventDeliveryValidateHappyAndFailure — scenario
// `配送失敗は再試行され上限超過でdead_letterへ遷移する` の前提となる構造的妥当性を検証する。
func TestSecurityEventDeliveryValidateHappyAndFailure(t *testing.T) {
	cases := []struct {
		name    string
		mutate  func(*ssdomain.SecurityEventDelivery)
		wantErr bool
	}{
		{"ok", func(*ssdomain.SecurityEventDelivery) {}, false},
		{"bad status", func(d *ssdomain.SecurityEventDelivery) { d.Status = ssdomain.SecurityEventDeliveryStatus("x") }, true},
		{"negative attempt count", func(d *ssdomain.SecurityEventDelivery) { d.AttemptCount = -1 }, true},
		{"invalid event", func(d *ssdomain.SecurityEventDelivery) { d.Event.EventType = "x" }, true},
		{"no content", func(d *ssdomain.SecurityEventDelivery) { d.Event = nil }, true},
		{"two contents", func(d *ssdomain.SecurityEventDelivery) { d.Verification = &ssdomain.VerificationEvent{} }, true},
		{"verification", func(d *ssdomain.SecurityEventDelivery) {
			d.Event, d.Verification = nil, &ssdomain.VerificationEvent{}
		}, false},
		{"invalid stream update", func(d *ssdomain.SecurityEventDelivery) {
			d.Event, d.StreamUpdate = nil, &ssdomain.StreamUpdatedEvent{Status: "x"}
		}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d := validDelivery()
			c.mutate(&d)
			err := d.Validate()
			if c.wantErr && err == nil {
				t.Fatalf("expected error, got nil")
			}
			if !c.wantErr && err != nil {
				t.Fatalf("expected valid, got %v", err)
			}
		})
	}
}

func TestSecurityEventDeliveryIsSettled(t *testing.T) {
	d := validDelivery()
	if d.IsSettled() {
		t.Fatal("pending delivery must not be terminal")
	}
	d.Status = ssdomain.SecurityEventDeliveryStatusDelivered
	if !d.IsSettled() {
		t.Fatal("delivered must be terminal")
	}
	d.Status = ssdomain.SecurityEventDeliveryStatusDeadLetter
	if !d.IsSettled() {
		t.Fatal("dead_letter must be terminal")
	}
	d.Status = ssdomain.SecurityEventDeliveryStatusFailed
	if d.IsSettled() {
		t.Fatal("failed must not be terminal (still retryable)")
	}
}
