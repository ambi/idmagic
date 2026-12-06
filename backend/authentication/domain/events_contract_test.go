package domain

import (
	"reflect"
	"strings"
	"testing"
)

func TestAuthenticationEventPIIFieldsMatchPlaintextContract(t *testing.T) {
	t.Parallel()

	assertJSONFields(t, UserAuthenticated{}, []string{
		"tenantId", "userId", "amr", "sessionId", "clientId", "acr", "ip", "userAgent",
		"countryCode", "deviceFingerprint", "riskLevel", "riskSignals",
	})
	assertJSONFields(t, AuthenticationFailed{}, []string{
		"tenantId", "username", "reason", "sessionId", "clientId", "ip", "userAgent",
		"countryCode", "deviceFingerprint",
	})
	assertJSONFields(t, MfaChallengeIssued{}, []string{
		"tenantId", "userId", "factorTypes", "sessionId",
	})
}

func assertJSONFields(t *testing.T, event any, want []string) {
	t.Helper()

	typ := reflect.TypeOf(event)
	got := make([]string, 0, typ.NumField())
	for field := range typ.Fields() {
		jsonName, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		if jsonName != "-" {
			got = append(got, jsonName)
		}
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%s JSON fields = %v, want %v", typ.Name(), got, want)
	}
}
