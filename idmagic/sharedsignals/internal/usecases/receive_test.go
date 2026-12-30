package usecases_test

import (
	"context"
	"errors"
	"testing"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	"github.com/ambi/idmagic/idmagic/shared/clock"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	"github.com/ambi/idmagic/idmagic/idmanagement"
	agentports "github.com/ambi/idmagic/idmagic/idmanagement/agent/ports"

	agentdomain "github.com/ambi/idmagic/idmagic/idmanagement/agent/domain"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	ssdomain "github.com/ambi/idmagic/idmagic/sharedsignals/domain"
	ssusecases "github.com/ambi/idmagic/idmagic/sharedsignals/internal/usecases"
	ssports "github.com/ambi/idmagic/idmagic/sharedsignals/ports"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

// fakeVerifier scripts a Verify result/error for ReceiveSecurityEvent tests.
type fakeVerifier struct {
	result *ssports.VerifiedSecurityEvent
	err    error
}

func (f *fakeVerifier) Verify(context.Context, *ssdomain.SsfReceiverConfig, string) (*ssports.VerifiedSecurityEvent, error) {
	return f.result, f.err
}

func validAgentEvent(jti, tenantID, agentID string) *ssports.VerifiedSecurityEvent {
	return &ssports.VerifiedSecurityEvent{
		JTI: jti, Issuer: "https://transmitter.example", Audience: []string{"aud"}, IssuedAt: clock.Now(),
		Events: map[string]any{
			"https://schemas.openid.net/secevent/caep/event-type/session-revoked": map[string]any{
				"subject": map[string]any{"subject_type": "Agent", "tenant_id": tenantID, "principal_id": agentID},
			},
		},
	}
}

type receiveTestDeps struct {
	deps         ssusecases.ReceiveDeps
	streamRepo   ssports.SsfStreamRepository
	configRepo   ssports.SsfReceiverConfigRepository
	receivedRepo ssports.ReceivedSecurityEventRepository
	epochRepo    ssports.AgentRevocationEpochRepository
	agentRepo    agentports.AgentRepository
	events       *[]spec.DomainEvent
}

func newReceiveTestDeps(t *testing.T, verifier ssports.SecurityEventTokenVerifier) receiveTestDeps {
	t.Helper()
	events := &[]spec.DomainEvent{}
	d := receiveTestDeps{
		streamRepo: ssStores(t).StreamRepo, configRepo: ssStores(t).ReceiverConfigRepo,
		receivedRepo: ssStores(t).ReceivedEventRepo, epochRepo: ssStores(t).RevocationEpochRepo,
		agentRepo: idmanagement.NewPostgresModule(rows.Isolated(t)).AgentRepo, events: events,
	}
	d.deps = ssusecases.ReceiveDeps{
		StreamRepo: d.streamRepo, ReceiverConfigRepo: d.configRepo, ReceivedEventRepo: d.receivedRepo,
		EpochRepo: d.epochRepo, AgentRepo: d.agentRepo, Verifier: verifier,
		Emit: func(e spec.DomainEvent) error { *events = append(*events, e); return nil },
	}
	return d
}

var (
	receiveTestTenantID = rows.ID("tenant-a")
	receiveTestStreamID = rows.ID("stream-1")
)

func seedReceiveStream(t *testing.T, d receiveTestDeps, status ssdomain.SsfStreamStatus) {
	t.Helper()
	ctx := context.Background()
	if err := d.streamRepo.Create(ctx, &ssdomain.SsfStream{
		ID: receiveTestStreamID, TenantID: receiveTestTenantID, Direction: ssdomain.SsfStreamDirectionReceive,
		EventTypes: []ssdomain.CaepEventType{ssdomain.CaepEventTypeSessionRevoked}, Status: status, CreatedAt: clock.Now(),
	}); err != nil {
		t.Fatalf("seed stream: %v", err)
	}
	jwksURI := "https://transmitter.example/jwks"
	if err := d.configRepo.Create(ctx, receiveTestTenantID, &ssdomain.SsfReceiverConfig{
		StreamID: receiveTestStreamID, TrustedIssuer: "https://transmitter.example", JWKSURI: &jwksURI, AcceptedAudiences: []string{"aud"},
	}); err != nil {
		t.Fatalf("seed config: %v", err)
	}
}

// seedReceiveAgent は受信ストリームのテナントに Agent を 1 体置く。拒否のテストが
// 「失効エポックが進んでいない」ことを観測するには、進みうる相手が居る必要がある。
func seedReceiveAgent(t *testing.T, d receiveTestDeps, agentID string) {
	t.Helper()
	ensureOwner(t, receiveTestTenantID, rows.ID("owner_1"))
	now := clock.Now()
	if err := testing_put.Agent(context.Background(), d.agentRepo, &agentdomain.Agent{
		ID: agentID, TenantID: receiveTestTenantID, Name: agentID,
		Kind: idmdomain.AgentKindAutonomous, OwnerUserID: rows.ID("owner_1"), Status: idmdomain.AgentStatusActive,
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("seed agent: %v", err)
	}
}

func receiveTestCtx() context.Context {
	return tenantports.WithTenant(context.Background(), &tenancydomain.Tenant{ID: receiveTestTenantID}, "", "")
}

// TestReceiveSecurityEvent_RejectsDisabledOrMissingStream — RED: stream が
// 存在しない/Receive でない/無効なら ErrSecurityEventRejected、検証は呼ばれない。
func TestReceiveSecurityEvent_RejectsDisabledOrMissingStream(t *testing.T) {
	verifier := &fakeVerifier{}
	d := newReceiveTestDeps(t, verifier)
	ctx := receiveTestCtx()
	now := clock.Now()

	if err := ssusecases.ReceiveSecurityEvent(ctx, d.deps, "no-such-stream", "token", now); !errors.Is(err, ssusecases.ErrSecurityEventRejected) {
		t.Fatalf("expected ErrSecurityEventRejected, got %v", err)
	}

	seedReceiveStream(t, d, ssdomain.SsfStreamStatusDisabled)
	if err := ssusecases.ReceiveSecurityEvent(ctx, d.deps, receiveTestStreamID, "token", now); !errors.Is(err, ssusecases.ErrSecurityEventRejected) {
		t.Fatalf("expected ErrSecurityEventRejected for disabled stream, got %v", err)
	}
}

// TestReceiveSecurityEvent_RejectsOnVerificationFailure — RED: 署名/iss/aud 検証
// 失敗は ErrSecurityEventRejected を返し、対応する VerificationResult で
// ReceivedSecurityEvent を記録し SecurityEventRejected を emit する。
//
// 拒否の戻り値と監査だけを見ると、失効エポックを進めてから拒否を返す実装も通って
// しまうので、エポックが進んでいないことと accepted の受信記録が残っていないことを
// 併せて観測する。検証器そのものの拒否条件は tokens_jose 側の
// TestVerifySecurityEventToken が持つ。
//
//spec:covers RFC8417-SET-VERIFY: 検証を通らなかった SET が「反映されない」ことを固定する。
func TestReceiveSecurityEvent_RejectsOnVerificationFailure(t *testing.T) {
	failures := []struct {
		name  string
		err   error
		state ssdomain.SecurityEventVerificationResult
	}{
		{"issuer mismatch", ssports.ErrSecurityEventIssuerMismatch, ssdomain.SecurityEventVerificationRejectedUnknownIssuer},
		{"signature invalid", ssports.ErrSecurityEventSignatureInvalid, ssdomain.SecurityEventVerificationRejectedSignature},
		{"audience mismatch", ssports.ErrSecurityEventAudienceMismatch, ssdomain.SecurityEventVerificationRejectedAudience},
	}
	for _, failure := range failures {
		t.Run(failure.name, func(t *testing.T) {
			verifier := &fakeVerifier{err: failure.err}
			d := newReceiveTestDeps(t, verifier)
			ctx := receiveTestCtx()
			now := clock.Now()
			seedReceiveStream(t, d, ssdomain.SsfStreamStatusEnabled)
			seedReceiveAgent(t, d, rows.ID("agent_1"))

			if err := ssusecases.ReceiveSecurityEvent(ctx, d.deps, receiveTestStreamID, "bad-token", now); !errors.Is(err, ssusecases.ErrSecurityEventRejected) {
				t.Fatalf("expected ErrSecurityEventRejected, got %v", err)
			}
			if len(*d.events) != 1 {
				t.Fatalf("expected exactly one emitted event, got %+v", *d.events)
			}
			rejected, ok := (*d.events)[0].(*ssdomain.SecurityEventRejected)
			if !ok || rejected.VerificationResult != failure.state {
				t.Fatalf("expected SecurityEventRejected(%s), got %+v", failure.state, (*d.events)[0])
			}

			epoch, err := d.epochRepo.FindByAgent(context.Background(), receiveTestTenantID, rows.ID("agent_1"))
			if err != nil {
				t.Fatal(err)
			}
			if epoch != nil {
				t.Fatalf("an unverified SET advanced the revocation epoch: %+v", epoch)
			}
		})
	}
}

// TestReceiveSecurityEvent_RejectsReplay — RED: 既に受理済みの jti は
// rejected_replay として拒否する。
func TestReceiveSecurityEvent_RejectsReplay(t *testing.T) {
	verified := validAgentEvent("jti-1", receiveTestTenantID, rows.ID("agent_1"))
	verifier := &fakeVerifier{result: verified}
	d := newReceiveTestDeps(t, verifier)
	ctx := receiveTestCtx()
	now := clock.Now()
	seedReceiveStream(t, d, ssdomain.SsfStreamStatusEnabled)
	if _, err := d.receivedRepo.Record(context.Background(), &ssdomain.ReceivedSecurityEvent{
		ID: rows.ID("existing"), TenantID: receiveTestTenantID, StreamID: receiveTestStreamID, SetJTI: "jti-1", EventType: ssdomain.CaepEventTypeSessionRevoked,
		Subject:            ssdomain.SsfSubject{SubjectType: ssdomain.SsfSubjectTypeAgent, TenantID: receiveTestTenantID, PrincipalID: rows.ID("agent_1")},
		VerificationResult: ssdomain.SecurityEventVerificationAccepted, ReceivedAt: now,
	}); err != nil {
		t.Fatalf("seed prior received event: %v", err)
	}

	if err := ssusecases.ReceiveSecurityEvent(ctx, d.deps, receiveTestStreamID, "token", now); !errors.Is(err, ssusecases.ErrSecurityEventRejected) {
		t.Fatalf("expected ErrSecurityEventRejected, got %v", err)
	}
	rejected, ok := (*d.events)[len(*d.events)-1].(*ssdomain.SecurityEventRejected)
	if !ok || rejected.VerificationResult != ssdomain.SecurityEventVerificationRejectedReplay {
		t.Fatalf("expected rejected_replay, got %+v", (*d.events)[len(*d.events)-1])
	}
}

// TestReceiveSecurityEvent_RejectsUnresolvedSubject — RED: subject_type が
// Agent 以外、cross-tenant、または Agent が存在しない場合は
// rejected_subject_unresolved。
func TestReceiveSecurityEvent_RejectsUnresolvedSubject(t *testing.T) {
	t.Run("unknown agent", func(t *testing.T) {
		verified := validAgentEvent("jti-unknown", receiveTestTenantID, "no-such-agent")
		verifier := &fakeVerifier{result: verified}
		d := newReceiveTestDeps(t, verifier)
		ctx := receiveTestCtx()
		now := clock.Now()
		seedReceiveStream(t, d, ssdomain.SsfStreamStatusEnabled)

		if err := ssusecases.ReceiveSecurityEvent(ctx, d.deps, receiveTestStreamID, "token", now); !errors.Is(err, ssusecases.ErrSecurityEventRejected) {
			t.Fatalf("expected ErrSecurityEventRejected, got %v", err)
		}
		rejected := (*d.events)[len(*d.events)-1].(*ssdomain.SecurityEventRejected)
		if rejected.VerificationResult != ssdomain.SecurityEventVerificationRejectedSubjectUnresolved {
			t.Fatalf("expected rejected_subject_unresolved, got %+v", rejected)
		}
	})

	t.Run("cross-tenant subject", func(t *testing.T) {
		verified := validAgentEvent("jti-cross", rows.ID("tenant-b"), rows.ID("agent_1"))
		verifier := &fakeVerifier{result: verified}
		d := newReceiveTestDeps(t, verifier)
		ctx := receiveTestCtx()
		now := clock.Now()
		seedReceiveStream(t, d, ssdomain.SsfStreamStatusEnabled)

		if err := ssusecases.ReceiveSecurityEvent(ctx, d.deps, receiveTestStreamID, "token", now); !errors.Is(err, ssusecases.ErrSecurityEventRejected) {
			t.Fatalf("expected ErrSecurityEventRejected, got %v", err)
		}
	})
}

// TestReceiveSecurityEvent_AcceptsAndReflectsLocalRevocation — RED: 検証を通過した
// イベントは ReceivedSecurityEvent(accepted) を記録し、AdvanceRevocationEpoch で
// LocalRevocation へ反映し、SecurityEventReceived を emit する。
func TestReceiveSecurityEvent_AcceptsAndReflectsLocalRevocation(t *testing.T) {
	verified := validAgentEvent("jti-ok", receiveTestTenantID, rows.ID("agent_1"))
	verifier := &fakeVerifier{result: verified}
	d := newReceiveTestDeps(t, verifier)
	ctx := receiveTestCtx()
	now := clock.Now()
	seedReceiveStream(t, d, ssdomain.SsfStreamStatusEnabled)
	ensureOwner(t, receiveTestTenantID, rows.ID("user_1"))
	if err := testing_put.Agent(context.Background(), d.agentRepo, &agentdomain.Agent{
		ID: rows.ID("agent_1"), TenantID: receiveTestTenantID, Name: rows.ID("agent_1"), Kind: idmdomain.AgentKindAutonomous,
		OwnerUserID: rows.ID("user_1"), Status: idmdomain.AgentStatusActive, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("seed agent: %v", err)
	}

	if err := ssusecases.ReceiveSecurityEvent(ctx, d.deps, receiveTestStreamID, "token", now); err != nil {
		t.Fatalf("ReceiveSecurityEvent: %v", err)
	}

	replayed, err := d.receivedRepo.ExistsByJTI(context.Background(), receiveTestTenantID, receiveTestStreamID, "jti-ok")
	if err != nil || !replayed {
		t.Fatalf("expected the accepted event recorded for replay dedup, exists=%v err=%v", replayed, err)
	}
	epoch, err := d.epochRepo.FindByAgent(context.Background(), receiveTestTenantID, rows.ID("agent_1"))
	if err != nil || epoch == nil || epoch.Reason != ssdomain.RevocationReasonInboundSecurityEvent {
		t.Fatalf("expected epoch advanced with reason=InboundSecurityEvent, got %+v err=%v", epoch, err)
	}
	last := (*d.events)[len(*d.events)-1]
	if last.EventType() != "SecurityEventReceived" {
		t.Fatalf("expected the last emitted event to be SecurityEventReceived, got %s", last.EventType())
	}
}
