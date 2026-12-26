package usecases

import (
	ssdomain "github.com/ambi/idmagic/idmagic/sharedsignals/domain"
)

// caepEventTypeURIs maps CaepEventType to the CAEP event-type URI used as
// the key of the RFC 8417 `events` claim.
var caepEventTypeURIs = map[ssdomain.CaepEventType]string{
	ssdomain.CaepEventTypeSessionRevoked:       "https://schemas.openid.net/secevent/caep/event-type/session-revoked",
	ssdomain.CaepEventTypeTokenClaimsChange:    "https://schemas.openid.net/secevent/caep/event-type/token-claims-change",
	ssdomain.CaepEventTypeCredentialChange:     "https://schemas.openid.net/secevent/caep/event-type/credential-change",
	ssdomain.CaepEventTypeAssuranceLevelChange: "https://schemas.openid.net/secevent/caep/event-type/assurance-level-change",
	ssdomain.RiscEventTypeAccountDisabled:      "https://schemas.openid.net/secevent/risc/event-type/account-disabled",
	ssdomain.RiscEventTypeAccountEnabled:       "https://schemas.openid.net/secevent/risc/event-type/account-enabled",
	ssdomain.RiscEventTypeAccountPurged:        "https://schemas.openid.net/secevent/risc/event-type/account-purged",
}

func caepEventTypeURI(t ssdomain.CaepEventType) string {
	if uri, ok := caepEventTypeURIs[t]; ok {
		return uri
	}
	return string(t)
}

// caepEventTypeFromURI is the reverse of caepEventTypeURI, used when parsing
// an inbound SET's `events` claim (usecases.ReceiveSecurityEvent).
func caepEventTypeFromURI(uri string) ssdomain.CaepEventType {
	for t, u := range caepEventTypeURIs {
		if u == uri {
			return t
		}
	}
	return ssdomain.CaepEventType(uri)
}

// SSF 1.0 の制御イベントの URI。
const (
	verificationEventURI  = "https://schemas.openid.net/secevent/ssf/event-type/verification"
	streamUpdatedEventURI = "https://schemas.openid.net/secevent/ssf/event-type/stream-updated"
)

// securityEventClaims は配送の内容から SET のクレームを作る。jti と iat は配送の行から取るので、
// 何度署名しても同じ内容になる。
func securityEventClaims(d *ssdomain.SecurityEventDelivery, issuer, audience string) map[string]any {
	claims := map[string]any{"iss": issuer, "aud": audience, "jti": d.SetJTI, "iat": d.CreatedAt.Unix()}
	switch {
	case d.AuditEvent != nil:
		claims["sub_id"] = d.AuditEvent.SubjectID(issuer)
		claims["events"] = map[string]any{ssdomain.AuditSetEventURIPrefix + d.AuditEvent.EventType: auditEventClaims(*d.AuditEvent)}
	case d.Verification != nil:
		event := map[string]any{}
		if d.Verification.State != nil {
			event["state"] = *d.Verification.State
		}
		claims["sub_id"] = ssdomain.OpaqueSubjectID(d.StreamID)
		claims["events"] = map[string]any{verificationEventURI: event}
	case d.StreamUpdate != nil:
		event := map[string]any{"status": string(d.StreamUpdate.Status)}
		if d.StreamUpdate.Reason != "" {
			event["reason"] = d.StreamUpdate.Reason
		}
		claims["sub_id"] = ssdomain.OpaqueSubjectID(d.StreamID)
		claims["events"] = map[string]any{streamUpdatedEventURI: event}
	case d.Event != nil:
		claims["sub_id"] = ssdomain.IssSubSubjectID(issuer, d.Event.Subject.PrincipalID)
		event := map[string]any{}
		if d.Event.EventType.IsRISC() {
			claims["toe"] = float64(d.Event.EventTimestamp.UnixMicro()) / 1e6
		} else {
			event = caepEventClaims(*d.Event)
		}
		claims["events"] = map[string]any{caepEventTypeURI(d.Event.EventType): event}
	}
	return claims
}

func caepEventClaims(event ssdomain.CaepEvent) map[string]any {
	claims := map[string]any{
		"event_timestamp":   event.EventTimestamp.Unix(),
		"initiating_entity": string(event.InitiatingEntity),
	}
	if event.Reason != nil {
		claims["reason_admin"] = map[string]any{"en": string(*event.Reason)}
	}
	return claims
}

func auditEventClaims(event ssdomain.AuditSetEvent) map[string]any {
	claims := map[string]any{
		"event_timestamp": event.OccurredAt.Unix(),
		"audit_event_id":  event.EventID,
		"tenant_id":       event.TenantID,
	}
	if event.Actor != nil {
		claims["actor"] = map[string]any{"type": event.Actor.Type, "id": event.Actor.ID}
	}
	if event.TargetID != "" {
		claims["target_id"] = event.TargetID
	}
	return claims
}
