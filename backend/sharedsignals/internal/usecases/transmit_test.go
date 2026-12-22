package usecases_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/backend/shared/security/tokens_jose"
	ssdomain "github.com/ambi/idmagic/backend/sharedsignals/domain"
	"github.com/ambi/idmagic/backend/sharedsignals/internal/sign_jose"
	ssusecases "github.com/ambi/idmagic/backend/sharedsignals/internal/usecases"
	"github.com/ambi/idmagic/backend/signingkeys/testing_keys"
	tenancydomain "github.com/ambi/idmagic/backend/tenancy/domain"
	tenantports "github.com/ambi/idmagic/backend/tenancy/ports"
)

// TestBuildAndSignSecurityEventToken — RED: RFC 8417 の claims (iss/jti/iat/aud/
// events) を組み立て、SigningKeys の既存鍵で PS256 署名した compact JWT を返す
// (決定3/7、既存の JWT 署名鍵管理を再利用する)。
//
// おり、かつその署名がテナントの公開鍵で検証を通ることを固定する。claim の有無だけを
// 見ると、署名の付いていない 3 分割文字列でも通ってしまう。
//
//spec:covers RFC8417-SET-SIGNED: 発行した SET が jti/iat/iss/aud/events の 5 つを実際に載せて
func TestBuildAndSignSecurityEventToken(t *testing.T) {
	ctx := context.Background()
	keyStore, err := testing_keys.NewDefaultTenantKeyStore("tenant-a")
	if err != nil {
		t.Fatalf("NewInMemoryKeyStore: %v", err)
	}
	signer := &sign_jose.Signer{KeyStore: keyStore}
	reason := ssdomain.RevocationReasonAgentKilled
	event := ssdomain.CaepEvent{
		EventType:        ssdomain.CaepEventTypeSessionRevoked,
		Subject:          ssdomain.SsfSubject{SubjectType: ssdomain.SsfSubjectTypeAgent, TenantID: "tenant-a", PrincipalID: "agent_1"},
		Reason:           &reason,
		EventTimestamp:   time.Date(2026, 8, 8, 12, 0, 0, 0, time.UTC),
		InitiatingEntity: ssdomain.InitiatingEntityAdmin,
	}

	set, err := ssusecases.BuildAndSignSecurityEventToken(ctx, signer, "https://idp.example/tenant-a", "https://receiver.example/stream", event)
	if err != nil {
		t.Fatalf("BuildAndSignSecurityEventToken: %v", err)
	}
	if err := set.Validate(); err != nil {
		t.Fatalf("built SET fails Validate: %v", err)
	}
	if set.Issuer != "https://idp.example/tenant-a" || set.Audience != "https://receiver.example/stream" {
		t.Fatalf("unexpected iss/aud: %+v", set)
	}
	if set.JTI == "" || set.Compact == "" {
		t.Fatalf("expected non-empty JTI/Compact: %+v", set)
	}

	parts := strings.Split(set.Compact, ".")
	if len(parts) != 3 {
		t.Fatalf("expected a 3-part compact JWT, got %d parts", len(parts))
	}
	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatalf("decode payload: %v", err)
	}
	var payload map[string]any
	if err := json.Unmarshal(payloadBytes, &payload); err != nil {
		t.Fatalf("unmarshal payload: %v", err)
	}
	if payload["iss"] != "https://idp.example/tenant-a" || payload["aud"] != "https://receiver.example/stream" {
		t.Fatalf("payload iss/aud mismatch: %+v", payload)
	}
	if payload["jti"] != set.JTI {
		t.Fatalf("payload jti mismatch: %+v", payload)
	}
	iat, ok := payload["iat"].(float64)
	if !ok || int64(iat) != set.IssuedAt.Unix() {
		t.Fatalf("expected an iat claim equal to the SET's IssuedAt, got %+v", payload["iat"])
	}
	events, ok := payload["events"].(map[string]any)
	if !ok {
		t.Fatalf("expected an events claim map, got %T: %+v", payload["events"], payload)
	}
	eventClaims, ok := events["https://schemas.openid.net/secevent/caep/event-type/session-revoked"].(map[string]any)
	if !ok {
		t.Fatalf("expected the session-revoked event-type URI as key, got %+v", events)
	}
	if eventClaims["reason"] != "AgentKilled" {
		t.Fatalf("expected reason=AgentKilled in event claims, got %+v", eventClaims)
	}
	subject, ok := eventClaims["subject"].(map[string]any)
	if !ok || subject["principal_id"] != "agent_1" {
		t.Fatalf("expected subject.principal_id=agent_1, got %+v", eventClaims)
	}

	// 署名そのものを、受信側が使うのと同じ検証器に通す。テナントの公開鍵で検証を
	// 通ることが「署名済み」の観測であり、3 分割の形だけでは代わりにならない。
	key, err := keyStore.GetActiveKey(tenantports.WithTenant(ctx, &tenancydomain.Tenant{ID: "tenant-a"}, "", ""), time.Now().UTC())
	if err != nil {
		t.Fatalf("GetActiveKey: %v", err)
	}
	if _, err := tokens_jose.VerifySecurityEventToken(
		set.Compact, []map[string]any{key.PublicJWK},
		"https://idp.example/tenant-a", []string{"https://receiver.example/stream"},
	); err != nil {
		t.Fatalf("the issued SET does not verify against the tenant's public key: %v", err)
	}
}

// TestBuildAndSignSecurityEventToken_OmitsReasonWhenNil — reason が nil の CAEP
// イベント (session-revoked 以外のイベント種別を想定) では reason claim を出さない。
func TestBuildAndSignSecurityEventToken_OmitsReasonWhenNil(t *testing.T) {
	ctx := context.Background()
	keyStore, err := testing_keys.NewDefaultTenantKeyStore("tenant-a")
	if err != nil {
		t.Fatalf("NewInMemoryKeyStore: %v", err)
	}
	signer := &sign_jose.Signer{KeyStore: keyStore}
	event := ssdomain.CaepEvent{
		EventType:        ssdomain.CaepEventTypeAssuranceLevelChange,
		Subject:          ssdomain.SsfSubject{SubjectType: ssdomain.SsfSubjectTypeAgent, TenantID: "tenant-a", PrincipalID: "agent_1"},
		EventTimestamp:   time.Now().UTC(),
		InitiatingEntity: ssdomain.InitiatingEntityPolicy,
	}

	set, err := ssusecases.BuildAndSignSecurityEventToken(ctx, signer, "https://idp.example/tenant-a", "https://receiver.example/stream", event)
	if err != nil {
		t.Fatalf("BuildAndSignSecurityEventToken: %v", err)
	}
	parts := strings.Split(set.Compact, ".")
	payloadBytes, _ := base64.RawURLEncoding.DecodeString(parts[1])
	var payload map[string]any
	_ = json.Unmarshal(payloadBytes, &payload)
	events, ok := payload["events"].(map[string]any)
	if !ok {
		t.Fatalf("expected an events claim map, got %T: %+v", payload["events"], payload)
	}
	eventClaims, ok := events["https://schemas.openid.net/secevent/caep/event-type/assurance-level-change"].(map[string]any)
	if !ok {
		t.Fatalf("expected the assurance-level-change event-type URI as key, got %+v", events)
	}
	if _, present := eventClaims["reason"]; present {
		t.Fatalf("expected no reason claim, got %+v", eventClaims)
	}
}

//spec:covers REQ-SYSTEM-035, REQ-SHAREDSIGNALS-014: 管理 API の理由は小文字でも、署名後の SET は従来の理由表記を保持する。
func TestRevocationReasonWireRepresentations(t *testing.T) {
	keyStore, err := testing_keys.NewDefaultTenantKeyStore("tenant-a")
	if err != nil {
		t.Fatal(err)
	}
	ctx := tenantports.WithTenant(t.Context(), &tenancydomain.Tenant{ID: "tenant-a"}, "", "")
	key, err := keyStore.GetActiveKey(ctx, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	signer := &sign_jose.Signer{KeyStore: keyStore}
	for _, tc := range []struct {
		reason   ssdomain.RevocationReason
		api, set string
	}{
		{ssdomain.RevocationReasonAgentKilled, "agent_killed", "AgentKilled"},
		{ssdomain.RevocationReasonAgentDisabled, "agent_disabled", "AgentDisabled"},
		{ssdomain.RevocationReasonAgentCredentialUnbound, "agent_credential_unbound", "AgentCredentialUnbound"},
		{ssdomain.RevocationReasonAgentDeleted, "agent_deleted", "AgentDeleted"},
		{ssdomain.RevocationReasonOwnerDisabled, "owner_disabled", "OwnerDisabled"},
		{ssdomain.RevocationReasonOwnerDeleted, "owner_deleted", "OwnerDeleted"},
		{ssdomain.RevocationReasonManualAdmin, "manual_admin", "ManualAdmin"},
		{ssdomain.RevocationReasonUserDisabled, "user_disabled", "UserDisabled"},
		{ssdomain.RevocationReasonUserSoftDeleted, "user_soft_deleted", "UserSoftDeleted"},
		{ssdomain.RevocationReasonUserDeleted, "user_deleted", "UserDeleted"},
		{ssdomain.RevocationReasonSessionRevoked, "session_revoked", "SessionRevoked"},
		{ssdomain.RevocationReasonPasswordChanged, "password_changed", "PasswordChanged"},
		{ssdomain.RevocationReasonAuthenticatorChanged, "authenticator_changed", "AuthenticatorChanged"},
		{ssdomain.RevocationReasonRefreshTokenReuse, "refresh_token_reuse", "RefreshTokenReuse"},
		{ssdomain.RevocationReasonInboundSecurityEvent, "inbound_security_event", "InboundSecurityEvent"},
	} {
		t.Run(tc.api, func(t *testing.T) {
			apiJSON, err := json.Marshal(tc.reason)
			if err != nil || string(apiJSON) != `"`+tc.api+`"` || !tc.reason.Valid() {
				t.Fatalf("API reason=%s, valid=%v, error=%v", apiJSON, tc.reason.Valid(), err)
			}
			event := ssdomain.CaepEvent{
				EventType: ssdomain.CaepEventTypeSessionRevoked,
				Subject:   ssdomain.SsfSubject{SubjectType: ssdomain.SsfSubjectTypeAgent, TenantID: "tenant-a", PrincipalID: "agent-1"},
				Reason:    &tc.reason, EventTimestamp: time.Now().UTC(), InitiatingEntity: ssdomain.InitiatingEntityAdmin,
			}
			set, err := ssusecases.BuildAndSignSecurityEventToken(ctx, signer, "https://issuer.example", "https://receiver.example", event)
			if err != nil {
				t.Fatal(err)
			}
			claims, err := tokens_jose.VerifySecurityEventToken(set.Compact, []map[string]any{key.PublicJWK}, "https://issuer.example", []string{"https://receiver.example"})
			if err != nil {
				t.Fatal(err)
			}
			events := claims.Payload["events"].(map[string]any)
			payload := events["https://schemas.openid.net/secevent/caep/event-type/session-revoked"].(map[string]any)
			if payload["reason"] != tc.set {
				t.Fatalf("SET reason=%v, want %s", payload["reason"], tc.set)
			}
		})
	}
}

//spec:covers REQ-SHAREDSIGNALS-014: 署名する claims の最上位に opaque の sub_id がある。
//spec:covers EX-SHAREDSIGNALS-014-01: 失効の SET。
//spec:covers SSF10-SUB-ID: 最上位の sub_id が opaque の形式で、sub を含まない。
func TestSignedSetCarriesSubID(t *testing.T) {
	signer := &capturingSigner{}
	event := ssdomain.CaepEvent{
		EventType:        ssdomain.CaepEventTypeSessionRevoked,
		Subject:          ssdomain.SsfSubject{SubjectType: ssdomain.SsfSubjectTypeAgent, TenantID: "tenant-a", PrincipalID: "A1"},
		EventTimestamp:   time.Unix(1700000000, 0),
		InitiatingEntity: ssdomain.InitiatingEntityAdmin,
	}
	if _, err := ssusecases.BuildAndSignSecurityEventToken(context.Background(), signer, "https://idp.example", "aud", event); err != nil {
		t.Fatal(err)
	}
	subID, ok := signer.claims["sub_id"].(map[string]any)
	if !ok || subID["format"] != "opaque" || subID["id"] != "A1" {
		t.Fatalf("sub_id = %#v", signer.claims["sub_id"])
	}
	if _, present := signer.claims["sub"]; present {
		t.Fatal("sub must not be present")
	}
}

type capturingSigner struct{ claims map[string]any }

func (s *capturingSigner) Sign(_ context.Context, _ string, claims map[string]any) (string, error) {
	s.claims = claims
	return "signed", nil
}
