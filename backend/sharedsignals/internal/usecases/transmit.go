package usecases

import (
	"context"
	"time"

	"github.com/ambi/idmagic/backend/shared/spec"
	ssdomain "github.com/ambi/idmagic/backend/sharedsignals/domain"
	ssports "github.com/ambi/idmagic/backend/sharedsignals/ports"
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

// BuildAndSignSecurityEventToken builds a RFC 8417 Security Event Token for
// event and signs it via signer, which reuses SigningKeys' existing
// rotation/JWKS distribution instead of introducing separate SET key
// material (decisions 3/7). signer is a port
// (ports.SecurityEventTokenSigner): the actual JWT signing package lives in
// the adapters layer (sign_jose), so this use_cases-layer function never
// imports it directly.
func BuildAndSignSecurityEventToken(ctx context.Context, signer ssports.SecurityEventTokenSigner, issuer, audience string, event ssdomain.CaepEvent) (ssdomain.SecurityEventToken, error) {
	jti, err := spec.NewUUIDv4()
	if err != nil {
		return ssdomain.SecurityEventToken{}, err
	}
	now := time.Now().UTC()

	eventClaims := map[string]any{
		"subject": map[string]any{
			"subject_type": event.Subject.SubjectType,
			"tenant_id":    event.Subject.TenantID,
			"principal_id": event.Subject.PrincipalID,
		},
		"event_timestamp":   event.EventTimestamp.Unix(),
		"initiating_entity": string(event.InitiatingEntity),
	}
	if event.Reason != nil {
		eventClaims["reason"] = caepRevocationReason(*event.Reason)
	}
	claims := map[string]any{
		"iss":    issuer,
		"jti":    jti,
		"iat":    now.Unix(),
		"aud":    audience,
		"sub_id": ssdomain.OpaqueSubjectID(event.Subject.PrincipalID),
		"events": map[string]any{caepEventTypeURI(event.EventType): eventClaims},
	}
	if event.EventType.IsRISC() {
		claims["sub_id"] = map[string]any{"format": "iss_sub", "iss": issuer, "sub": event.Subject.PrincipalID}
		claims["events"] = map[string]any{caepEventTypeURI(event.EventType): map[string]any{}}
		claims["toe"] = float64(event.EventTimestamp.UnixMicro()) / 1e6
	}
	compact, err := signer.Sign(ctx, event.Subject.TenantID, claims)
	if err != nil {
		return ssdomain.SecurityEventToken{}, err
	}

	set := ssdomain.SecurityEventToken{
		JTI: jti, Issuer: issuer, Audience: audience, IssuedAt: now, Event: event, Compact: compact,
	}
	if err := set.Validate(); err != nil {
		return ssdomain.SecurityEventToken{}, err
	}
	return set, nil
}

// caepRevocationReason は管理 API の表記から SET の従来の理由表記へ写す。
// 対応表は docs/modules/sharedsignals/standards.md の「SET の理由表記」が定める。
func caepRevocationReason(reason ssdomain.RevocationReason) string {
	switch reason {
	case ssdomain.RevocationReasonAgentKilled:
		return "AgentKilled"
	case ssdomain.RevocationReasonAgentDisabled:
		return "AgentDisabled"
	case ssdomain.RevocationReasonAgentCredentialUnbound:
		return "AgentCredentialUnbound"
	case ssdomain.RevocationReasonAgentDeleted:
		return "AgentDeleted"
	case ssdomain.RevocationReasonOwnerDisabled:
		return "OwnerDisabled"
	case ssdomain.RevocationReasonOwnerDeleted:
		return "OwnerDeleted"
	case ssdomain.RevocationReasonManualAdmin:
		return "ManualAdmin"
	case ssdomain.RevocationReasonUserDisabled:
		return "UserDisabled"
	case ssdomain.RevocationReasonUserSoftDeleted:
		return "UserSoftDeleted"
	case ssdomain.RevocationReasonUserDeleted:
		return "UserDeleted"
	case ssdomain.RevocationReasonSessionRevoked:
		return "SessionRevoked"
	case ssdomain.RevocationReasonPasswordChanged:
		return "PasswordChanged"
	case ssdomain.RevocationReasonAuthenticatorChanged:
		return "AuthenticatorChanged"
	case ssdomain.RevocationReasonRefreshTokenReuse:
		return "RefreshTokenReuse"
	case ssdomain.RevocationReasonInboundSecurityEvent:
		return "InboundSecurityEvent"
	default:
		return string(reason)
	}
}

// SignAuditSecurityEventToken は監査の配送の SET を署名する。jti は配送の行が持つ値を使う。
func SignAuditSecurityEventToken(ctx context.Context, signer ssports.SecurityEventTokenSigner, issuer, audience, jti string, event ssdomain.AuditSetEvent) (string, error) {
	eventClaims := map[string]any{
		"event_timestamp": event.OccurredAt.Unix(),
		"audit_event_id":  event.EventID,
		"tenant_id":       event.TenantID,
	}
	if event.Actor != nil {
		eventClaims["actor"] = map[string]any{"type": event.Actor.Type, "id": event.Actor.ID}
	}
	if event.TargetID != "" {
		eventClaims["target_id"] = event.TargetID
	}
	return signer.Sign(ctx, event.TenantID, map[string]any{
		"iss":    issuer,
		"jti":    jti,
		"iat":    time.Now().UTC().Unix(),
		"aud":    audience,
		"sub_id": event.SubjectID(),
		"events": map[string]any{ssdomain.AuditSetEventURIPrefix + event.EventType: eventClaims},
	})
}
