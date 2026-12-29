package domain

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"
	"time"
)

//spec:covers REQ-SHAREDSIGNALS-017: https でない配送先、userinfo、非公開アドレスの字句を拒否する。
//spec:covers EX-SHAREDSIGNALS-017-01: メタデータの宛先を拒否する。
func TestValidateDeliveryEndpoint(t *testing.T) {
	cases := []struct {
		name, url string
		ok        bool
	}{
		{"public https", "https://hooks.example.com/in?x=1", true},
		{"http", "http://hooks.example.com/", false},
		{"no scheme", "hooks.example.com", false},
		{"userinfo", "https://user:pw@hooks.example.com/", false},
		{"metadata", "https://169.254.169.254/", false},
		{"loopback", "https://127.0.0.1/", false},
		{"ipv6 loopback", "https://[::1]/", false},
		{"mapped private", "https://[::ffff:10.0.0.1]/", false},
		{"localhost", "https://localhost/", false},
		{"localhost subdomain", "https://a.localhost./", false},
		{"too long", "https://a.example.com/" + string(make([]byte, 2048)), false},
		{"empty", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := ValidateDeliveryEndpoint(tc.url); (err == nil) != tc.ok {
				t.Fatalf("ValidateDeliveryEndpoint(%q) = %v, want ok=%v", tc.url, err, tc.ok)
			}
		})
	}
}

//spec:covers REQ-SHAREDSIGNALS-016: 本文は許可した識別子だけを含み、個人情報を含まない。
//spec:covers EX-SHAREDSIGNALS-016-01: 個人情報を含めない。
func TestNewAuditSetEventAllowlist(t *testing.T) {
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	event := NewAuditSetEvent("e1", "UserUpdated", "t1", at, map[string]any{
		"userId": "u1", "targetUserId": "u2", "username": "alice", "email": "a@example.com", "ipAddress": "1.2.3.4", "accessToken": "secret",
	})
	raw, err := json.Marshal(event)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"event_id":"e1","event_type":"UserUpdated","tenant_id":"t1","occurred_at":"2026-01-02T03:04:05Z","actor":{"type":"user","id":"u1"},"target_id":"u2"}`
	if string(raw) != want {
		t.Fatalf("event = %s", raw)
	}
}

//spec:covers REQ-SHAREDSIGNALS-016: sub_id は対象、行為者、テナントの順に選ぶ。
func TestAuditSubjectID(t *testing.T) {
	const issuer = "https://idp.example"
	for name, tc := range map[string]struct {
		event AuditSetEvent
		want  map[string]any
	}{
		"target": {AuditSetEvent{TenantID: "tenant", Actor: &AuditSetActor{ID: "actor"}, TargetID: "target"}, map[string]any{"format": "iss_sub", "iss": issuer, "sub": "target"}},
		"actor":  {AuditSetEvent{TenantID: "tenant", Actor: &AuditSetActor{ID: "actor"}}, map[string]any{"format": "iss_sub", "iss": issuer, "sub": "actor"}},
		"tenant": {AuditSetEvent{TenantID: "tenant"}, map[string]any{"format": "opaque", "id": "tenant"}},
	} {
		if got := tc.event.SubjectID(issuer); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: SubjectID = %v, want %v", name, got, tc.want)
		}
	}
}

//spec:covers REQ-SHAREDSIGNALS-015: 配送の結果のイベントは種類の指定にも購読にも入らない。
//spec:covers EX-SHAREDSIGNALS-015-02: 配送の結果のイベントは配送を生まない。
func TestAuditTypeSubscription(t *testing.T) {
	stream := SsfStream{AuditEventTypes: []string{AuditEventWildcard}}
	if !stream.SubscribesAudit("UserCreated") || stream.SubscribesAudit("SecurityEventDeliveryFailed") {
		t.Fatal("wildcard must match all but delivery outcomes")
	}
	got, err := NormalizeAuditEventTypes([]string{"UserCreated", "UserCreated", "LoginFailed"})
	if err != nil || len(got) != 2 {
		t.Fatalf("got %v err %v", got, err)
	}
	for _, bad := range [][]string{{"*", "UserCreated"}, {"SecurityEventTransmitted"}, {"lower"}, {""}} {
		if _, err := NormalizeAuditEventTypes(bad); !errors.Is(err, ErrAuditEventTypesInvalid) {
			t.Errorf("%v should be rejected: %v", bad, err)
		}
	}
}
