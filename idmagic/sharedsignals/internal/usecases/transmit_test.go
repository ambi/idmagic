package usecases_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/shared/clock"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
	ssports "github.com/ambi/idmagic/idmagic/sharedsignals/ports"

	"github.com/ambi/idmagic/idmagic/shared/security/tokens_jose"
	ssdomain "github.com/ambi/idmagic/idmagic/sharedsignals/domain"
	"github.com/ambi/idmagic/idmagic/sharedsignals/internal/sign_jose"
	ssusecases "github.com/ambi/idmagic/idmagic/sharedsignals/internal/usecases"
	signingdomain "github.com/ambi/idmagic/idmagic/signingkeys/domain"
	signingports "github.com/ambi/idmagic/idmagic/signingkeys/ports"
	"github.com/ambi/idmagic/idmagic/signingkeys/testing_keys"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

const (
	sessionRevokedURI = "https://schemas.openid.net/secevent/caep/event-type/session-revoked"
	verificationURI   = "https://schemas.openid.net/secevent/ssf/event-type/verification"
	streamUpdatedURI  = "https://schemas.openid.net/secevent/ssf/event-type/stream-updated"
	tenantIssuer      = "https://idp.example/realms/tenant-a"
	setAudience       = "https://receiver.example/aud"
)

// recordingPusher は届いた SET を記録する。
type recordingPusher struct {
	err  error
	sets []string
}

func (p *recordingPusher) Push(_ context.Context, _, _, compact string) error {
	p.sets = append(p.sets, compact)
	return p.err
}

// transmitFixture は、実際の鍵で署名して配送する組み立てである。
type transmitFixture struct {
	streams    ssports.SsfStreamRepository
	deliveries ssports.SecurityEventDeliveryRepository
	keys       signingports.KeyStore
	pusher     *recordingPusher
	deps       ssusecases.DeliverDeps
	now        time.Time
}

func newTransmitFixture(t *testing.T) *transmitFixture {
	t.Helper()
	keys, err := testing_keys.NewDefaultTenantKeyStore(t, rows.Isolated(t), rows.ID("tenant-a"))
	if err != nil {
		t.Fatal(err)
	}
	streams, deliveries := ssStores(t).StreamRepo, ssStores(t).DeliveryRepo
	configs := ssStores(t).TransmitterConfigRepo
	f := &transmitFixture{streams: streams, deliveries: deliveries, keys: keys, pusher: &recordingPusher{}, now: time.Date(2026, 8, 8, 12, 0, 0, 0, time.UTC)}
	if err := streams.Create(t.Context(), &ssdomain.SsfStream{
		ID: rows.ID("s1"), TenantID: rows.ID("tenant-a"), Direction: ssdomain.SsfStreamDirectionTransmit, Status: ssdomain.SsfStreamStatusEnabled,
		EventTypes: ssdomain.TransmittableEventTypes, CreatedAt: f.now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := configs.Create(t.Context(), rows.ID("tenant-a"), &ssdomain.SsfTransmitterConfig{StreamID: rows.ID("s1"), DeliveryEndpoint: "https://receiver.example", Audience: setAudience, MaxDeliveryAttempts: 8}); err != nil {
		t.Fatal(err)
	}
	f.deps = ssusecases.DeliverDeps{
		DeliveryRepo: deliveries, TransmitterConfigRepo: configs, StreamRepo: streams, Pusher: f.pusher,
		Signer:    &sign_jose.Signer{KeyStore: keys},
		IssuerFor: func(context.Context, string) (string, error) { return tenantIssuer, nil },
	}
	return f
}

// send は、content を内容とする配送を一つ送り、受信側に届いた SET を ssf_signing の公開鍵で検証して返す。
func (f *transmitFixture) send(t *testing.T, content func(*ssdomain.SecurityEventDelivery)) map[string]any {
	t.Helper()
	d := &ssdomain.SecurityEventDelivery{ID: rows.ID("d-" + t.Name()), TenantID: rows.ID("tenant-a"), StreamID: rows.ID("s1"), SetJTI: "jti-1", Status: ssdomain.SecurityEventDeliveryStatusPending, CreatedAt: f.now}
	content(d)
	if err := d.Validate(); err != nil {
		t.Fatal(err)
	}
	if err := f.deliveries.Create(t.Context(), d); err != nil {
		t.Fatal(err)
	}
	if _, err := ssusecases.ProcessDueDeliveries(t.Context(), f.deps, f.now, 10); err != nil {
		t.Fatal(err)
	}
	if len(f.pusher.sets) == 0 {
		t.Fatal("no SET was sent")
	}
	return f.verified(t, f.pusher.sets[len(f.pusher.sets)-1])
}

func (f *transmitFixture) ssfKey(t *testing.T) *signingdomain.SigningKey {
	t.Helper()
	ctx := signingports.WithKeyUsage(tenantports.WithTenantID(t.Context(), rows.ID("tenant-a")), signingdomain.KeyUsageSsfSigning)
	key, err := f.keys.GetActiveKey(ctx, clock.Now())
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func (f *transmitFixture) verified(t *testing.T, compact string) map[string]any {
	t.Helper()
	claims, err := tokens_jose.VerifySecurityEventToken(compact, []map[string]any{f.ssfKey(t).PublicJWK}, tenantIssuer, []string{setAudience})
	if err != nil {
		t.Fatalf("the SET does not verify against the ssf_signing key: %v", err)
	}
	return claims.Payload
}

func jwtHeader(t *testing.T, compact string) map[string]any {
	t.Helper()
	raw, err := base64.RawURLEncoding.DecodeString(strings.Split(compact, ".")[0])
	if err != nil {
		t.Fatal(err)
	}
	var header map[string]any
	if err := json.Unmarshal(raw, &header); err != nil {
		t.Fatal(err)
	}
	return header
}

func caepDelivery(eventType ssdomain.CaepEventType, subjectType, principal string, reason *ssdomain.RevocationReason, at time.Time) func(*ssdomain.SecurityEventDelivery) {
	return func(d *ssdomain.SecurityEventDelivery) {
		d.Event = &ssdomain.CaepEvent{
			EventType: eventType, Subject: ssdomain.SsfSubject{SubjectType: subjectType, TenantID: rows.ID("tenant-a"), PrincipalID: principal},
			Reason: reason, EventTimestamp: at, InitiatingEntity: ssdomain.InitiatingEntityAdmin,
		}
	}
}

// クレームの全体を比べるので、独自の subject、sub、exp が残る実装はここで落ちる。
//
//spec:covers RFC8417-SET-SIGNED: 送った SET が jti、iat、iss、aud、events を持ち、テナントの公開鍵で検証できる。
//spec:covers REQ-SHAREDSIGNALS-014, CAEPINTEROP-RS256: SET を ssf_signing の 2048 ビット以上の鍵の RS256 で署名する。
//spec:covers EX-SHAREDSIGNALS-014-01, SSF10-SUB-ID, CAEPINTEROP-SUBJECT, CAEPINTEROP-REASON-ADMIN: 失効の SET は最上位の iss_sub の主体と空でない reason_admin を持ち、イベントの中に主体を持たない。
func TestSessionRevokedSetFollowsTheInteroperabilityProfile(t *testing.T) {
	for _, subjectType := range []string{ssdomain.SsfSubjectTypeAgent, ssdomain.SsfSubjectTypeUser} {
		t.Run(subjectType, func(t *testing.T) {
			f := newTransmitFixture(t)
			reason := ssdomain.RevocationReasonAgentKilled
			occurred := f.now.Add(-time.Minute)
			payload := f.send(t, caepDelivery(ssdomain.CaepEventTypeSessionRevoked, subjectType, "principal-1", &reason, occurred))
			want := map[string]any{
				"iss": tenantIssuer, "aud": setAudience, "jti": "jti-1", "iat": float64(f.now.Unix()),
				"sub_id": map[string]any{"format": "iss_sub", "iss": tenantIssuer, "sub": "principal-1"},
				"events": map[string]any{sessionRevokedURI: map[string]any{
					"event_timestamp": float64(occurred.Unix()), "initiating_entity": "admin", "reason_admin": map[string]any{"en": "agent_killed"},
				}},
			}
			if !reflect.DeepEqual(payload, want) {
				t.Fatalf("payload = %#v\nwant %#v", payload, want)
			}
			header := jwtHeader(t, f.pusher.sets[0])
			if header["alg"] != "RS256" || header["typ"] != "secevent+jwt" || header["kid"] != f.ssfKey(t).Kid {
				t.Fatalf("header = %v", header)
			}
			modulus, err := base64.RawURLEncoding.DecodeString(f.ssfKey(t).PublicJWK["n"].(string))
			if err != nil || len(modulus)*8 < 2048 {
				t.Fatalf("modulus bits = %d, err=%v", len(modulus)*8, err)
			}
		})
	}
}

//spec:covers REQ-SYSTEM-035, REQ-SHAREDSIGNALS-014: 管理 API のすべての理由を、同じ値で reason_admin に載せる。
func TestRevocationReasonsUseTheAdminAPIValues(t *testing.T) {
	f := newTransmitFixture(t)
	for reason, api := range map[ssdomain.RevocationReason]string{
		ssdomain.RevocationReasonAgentKilled:            "agent_killed",
		ssdomain.RevocationReasonAgentDisabled:          "agent_disabled",
		ssdomain.RevocationReasonAgentCredentialUnbound: "agent_credential_unbound",
		ssdomain.RevocationReasonAgentDeleted:           "agent_deleted",
		ssdomain.RevocationReasonOwnerDisabled:          "owner_disabled",
		ssdomain.RevocationReasonOwnerDeleted:           "owner_deleted",
		ssdomain.RevocationReasonManualAdmin:            "manual_admin",
		ssdomain.RevocationReasonUserDisabled:           "user_disabled",
		ssdomain.RevocationReasonUserSoftDeleted:        "user_soft_deleted",
		ssdomain.RevocationReasonUserDeleted:            "user_deleted",
		ssdomain.RevocationReasonSessionRevoked:         "session_revoked",
		ssdomain.RevocationReasonPasswordChanged:        "password_changed",
		ssdomain.RevocationReasonAuthenticatorChanged:   "authenticator_changed",
		ssdomain.RevocationReasonRefreshTokenReuse:      "refresh_token_reuse",
		ssdomain.RevocationReasonInboundSecurityEvent:   "inbound_security_event",
	} {
		t.Run(api, func(t *testing.T) {
			if apiJSON, err := json.Marshal(reason); err != nil || string(apiJSON) != `"`+api+`"` || !reason.Valid() {
				t.Fatalf("API reason=%s, valid=%v, error=%v", apiJSON, reason.Valid(), err)
			}
			payload := f.send(t, caepDelivery(ssdomain.CaepEventTypeSessionRevoked, ssdomain.SsfSubjectTypeUser, "u", &reason, f.now))
			event := payload["events"].(map[string]any)[sessionRevokedURI].(map[string]any)
			if !reflect.DeepEqual(event["reason_admin"], map[string]any{"en": api}) {
				t.Fatalf("reason_admin = %v", event["reason_admin"])
			}
		})
	}
}

//spec:covers REQ-SHAREDSIGNALS-020: RISC の SET は標準の URI、iss_sub の主体、発生時刻の toe を持つ。
func TestRiscSetCarriesTheTimeOfTheEvent(t *testing.T) {
	f := newTransmitFixture(t)
	occurred := f.now.Add(-90 * time.Second)
	payload := f.send(t, caepDelivery(ssdomain.RiscEventTypeAccountPurged, ssdomain.SsfSubjectTypeUser, rows.ID("user-one"), nil, occurred))
	if payload["toe"] != float64(occurred.Unix()) ||
		!reflect.DeepEqual(payload["events"], map[string]any{"https://schemas.openid.net/secevent/risc/event-type/account-purged": map[string]any{}}) ||
		!reflect.DeepEqual(payload["sub_id"], map[string]any{"format": "iss_sub", "iss": tenantIssuer, "sub": rows.ID("user-one")}) {
		t.Fatalf("payload = %#v", payload)
	}
}

//spec:covers REQ-SHAREDSIGNALS-014, SSF10-SUB-ID, SSF10-VERIFICATION: 検証イベントと Stream Updated Event はストリームを opaque の主体とし、state と status と reason をそのまま持つ。
func TestControlEventsNameTheStream(t *testing.T) {
	state := `opaque "state" 値`
	for name, tc := range map[string]struct {
		content func(*ssdomain.SecurityEventDelivery)
		events  map[string]any
	}{
		"verification": {func(d *ssdomain.SecurityEventDelivery) {
			d.Verification = &ssdomain.VerificationEvent{State: &state}
		}, map[string]any{verificationURI: map[string]any{"state": state}}},
		"verification without state": {func(d *ssdomain.SecurityEventDelivery) {
			d.Verification = &ssdomain.VerificationEvent{}
		}, map[string]any{verificationURI: map[string]any{}}},
		"stream updated": {func(d *ssdomain.SecurityEventDelivery) {
			d.StreamUpdate = &ssdomain.StreamUpdatedEvent{Status: ssdomain.SsfStreamStatusPaused, Reason: "why"}
		}, map[string]any{streamUpdatedURI: map[string]any{"status": "paused", "reason": "why"}}},
		"stream updated without reason": {func(d *ssdomain.SecurityEventDelivery) {
			d.StreamUpdate = &ssdomain.StreamUpdatedEvent{Status: ssdomain.SsfStreamStatusEnabled}
		}, map[string]any{streamUpdatedURI: map[string]any{"status": "enabled"}}},
	} {
		t.Run(name, func(t *testing.T) {
			payload := newTransmitFixture(t).send(t, tc.content)
			if !reflect.DeepEqual(payload["events"], tc.events) || !reflect.DeepEqual(payload["sub_id"], map[string]any{"format": "opaque", "id": rows.ID("s1")}) {
				t.Fatalf("payload = %#v", payload)
			}
		})
	}
}

// 保持した配送の再開までに鍵が替わっても、受信側は公開中の鍵で検証できる。
//
//spec:covers REQ-SHAREDSIGNALS-013, REQ-SHAREDSIGNALS-014: 再試行は jti と iat を含む内容を変えず、試行の時点の有効な鍵で署名し直す。
func TestRetrySignsTheSameContentWithTheCurrentKey(t *testing.T) {
	f := newTransmitFixture(t)
	f.pusher.err = errors.New("down")
	reason := ssdomain.RevocationReasonUserDisabled
	before := f.send(t, caepDelivery(ssdomain.CaepEventTypeSessionRevoked, ssdomain.SsfSubjectTypeUser, "u", &reason, f.now))
	oldKid := jwtHeader(t, f.pusher.sets[0])["kid"]
	ctx := signingports.WithKeyUsage(tenantports.WithTenantID(t.Context(), rows.ID("tenant-a")), signingdomain.KeyUsageSsfSigning)
	if _, err := f.keys.Rotate(ctx, clock.Now(), time.Hour); err != nil {
		t.Fatal(err)
	}
	f.pusher.err = nil
	if _, err := ssusecases.ProcessDueDeliveries(t.Context(), f.deps, f.now.Add(time.Hour), 10); err != nil {
		t.Fatal(err)
	}
	if len(f.pusher.sets) != 2 {
		t.Fatalf("sent %d SETs", len(f.pusher.sets))
	}
	if after := f.verified(t, f.pusher.sets[1]); !reflect.DeepEqual(before, after) {
		t.Fatalf("content changed: %v -> %v", before, after)
	}
	if jwtHeader(t, f.pusher.sets[1])["kid"] == oldKid {
		t.Fatal("the retry reused the retired key")
	}
}

//spec:covers REQ-SHAREDSIGNALS-014: 発行者を決められなければ送らず、内部の詳細を残さずに失敗として記録する。
func TestDeliveryFailsWithoutATenantIssuer(t *testing.T) {
	for name, issuer := range map[string]func(context.Context, string) (string, error){
		"error": func(context.Context, string) (string, error) { return "", errors.New("dial tcp 10.0.0.1:5432") },
		"empty": func(context.Context, string) (string, error) { return "", nil },
	} {
		t.Run(name, func(t *testing.T) {
			f := newTransmitFixture(t)
			f.deps.IssuerFor = issuer
			if err := f.deliveries.Create(t.Context(), &ssdomain.SecurityEventDelivery{
				ID: rows.ID("d"), TenantID: rows.ID("tenant-a"), StreamID: rows.ID("s1"), SetJTI: "j", Status: ssdomain.SecurityEventDeliveryStatusPending,
				CreatedAt: f.now, Verification: &ssdomain.VerificationEvent{},
			}); err != nil {
				t.Fatal(err)
			}
			if _, err := ssusecases.ProcessDueDeliveries(t.Context(), f.deps, f.now, 10); err != nil {
				t.Fatal(err)
			}
			got, _ := f.deliveries.ListByStream(t.Context(), rows.ID("tenant-a"), rows.ID("s1"))
			if len(f.pusher.sets) != 0 || got[0].Status != ssdomain.SecurityEventDeliveryStatusFailed || got[0].AttemptCount != 1 ||
				got[0].LastError == nil || strings.Contains(*got[0].LastError, "10.0.0.1") {
				t.Fatalf("sent=%d delivery=%+v", len(f.pusher.sets), got[0])
			}
		})
	}
}

type capturingSigner struct{ claims map[string]any }

func (s *capturingSigner) Sign(_ context.Context, _ string, claims map[string]any) (string, error) {
	s.claims = claims
	return "signed", nil
}
