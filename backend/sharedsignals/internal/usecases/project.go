package usecases

import (
	"context"
	"time"

	ssdomain "github.com/ambi/idmagic/backend/sharedsignals/domain"
	ssports "github.com/ambi/idmagic/backend/sharedsignals/ports"
)

// ProjectorDeps holds what ProjectAgentAccessRevoked needs to fan a local
// revocation out to registered Transmit streams.
type ProjectorDeps struct {
	StreamRepo            ssports.SsfStreamRepository
	TransmitterConfigRepo ssports.SsfTransmitterConfigRepository
	DeliveryRepo          ssports.SecurityEventDeliveryRepository
	Signer                ssports.SecurityEventTokenSigner
	// Issuer is the SET `iss` claim (idmagic's own issuer URL).
	Issuer string
}

// initiatingEntityForReason maps IdManagement/SharedSignals' RevocationReason
// to CaepEvent.InitiatingEntity. All current triggers originate
// from an admin console action (kill/disable/unbind/delete, owner disable/delete);
// InboundSecurityEvent is the one case that echoes an externally-received
// signal rather than a local admin decision.
func initiatingEntityForReason(reason ssdomain.RevocationReason) ssdomain.InitiatingEntity {
	if reason == ssdomain.RevocationReasonInboundSecurityEvent {
		return ssdomain.InitiatingEntityPolicy
	}
	return ssdomain.InitiatingEntityAdmin
}

// ProjectAgentAccessRevoked implements EcosystemPropagation (
// decision 6): it fans event out to every enabled Transmit SsfStream
// subscribed to session-revoked, builds and signs one SecurityEventToken per
// stream, and enqueues each as a pending SecurityEventDelivery for the
// retry/backoff delivery worker to pick up.
//
// This is deliberately a separate, best-effort step from LocalRevocation
// (AdvanceRevocationEpoch): ecosystem propagation must never block or delay
// the local epoch advance that already made the agent's tokens invalid.
// Callers must compose this at the wiring layer as a non-propagating
// (log-and-continue) reaction to AgentAccessRevoked, not inline inside the
// revocation call itself.
func ProjectAgentAccessRevoked(ctx context.Context, deps ProjectorDeps, event *ssdomain.AgentAccessRevoked) error {
	return projectSessionRevoked(ctx, deps, ssdomain.CaepEvent{
		EventType: ssdomain.CaepEventTypeSessionRevoked,
		Subject: ssdomain.SsfSubject{
			SubjectType: ssdomain.SsfSubjectTypeAgent, TenantID: event.TenantID, PrincipalID: event.AgentID,
		},
		Reason:           &event.Reason,
		EventTimestamp:   event.At,
		InitiatingEntity: initiatingEntityForReason(event.Reason),
	}, event.TenantID, event.At)
}

// ProjectUserAccessRevoked は User の失効を、ProjectAgentAccessRevoked と同じく購読するストリームへ
// 投影する。ローカルの失効の後に、切り離して呼ぶ (REQ-SHAREDSIGNALS-012)。
func ProjectUserAccessRevoked(ctx context.Context, deps ProjectorDeps, event *ssdomain.UserAccessRevoked) error {
	return projectSessionRevoked(ctx, deps, ssdomain.CaepEvent{
		EventType: ssdomain.CaepEventTypeSessionRevoked,
		Subject: ssdomain.SsfSubject{
			SubjectType: ssdomain.SsfSubjectTypeUser, TenantID: event.TenantID, PrincipalID: event.UserID,
		},
		Reason:           &event.Reason,
		EventTimestamp:   event.At,
		InitiatingEntity: event.InitiatingEntity,
	}, event.TenantID, event.At)
}

func projectSessionRevoked(ctx context.Context, deps ProjectorDeps, caepEvent ssdomain.CaepEvent, tenantID string, at time.Time) error {
	if deps.StreamRepo == nil {
		return nil
	}
	streams, err := deps.StreamRepo.ListAll(ctx, tenantID)
	if err != nil {
		return err
	}
	for _, stream := range streams {
		if stream.Direction != ssdomain.SsfStreamDirectionTransmit || !stream.IsEnabled() || !stream.Subscribes(caepEvent.EventType) {
			continue
		}
		if err := deliverToStream(ctx, deps, stream, caepEvent, at); err != nil {
			return err
		}
	}
	return nil
}

// ProjectAccountLifecycle は RISC の購読者へ利用者の状態変更を配送する。
func ProjectAccountLifecycle(ctx context.Context, deps ProjectorDeps, tenantID, userID string, kind ssdomain.CaepEventType, at time.Time) error {
	return projectSessionRevoked(ctx, deps, ssdomain.CaepEvent{EventType: kind, Subject: ssdomain.SsfSubject{SubjectType: ssdomain.SsfSubjectTypeUser, TenantID: tenantID, PrincipalID: userID}, EventTimestamp: at, InitiatingEntity: ssdomain.InitiatingEntityAdmin}, tenantID, at)
}

func deliverToStream(ctx context.Context, deps ProjectorDeps, stream *ssdomain.SsfStream, caepEvent ssdomain.CaepEvent, now time.Time) error {
	config, err := deps.TransmitterConfigRepo.FindByStream(ctx, stream.TenantID, stream.ID)
	if err != nil {
		return err
	}
	if config == nil {
		return nil
	}
	set, err := BuildAndSignSecurityEventToken(ctx, deps.Signer, deps.Issuer, config.Audience, caepEvent)
	if err != nil {
		return err
	}
	id, err := ssdomain.NewSecurityEventDeliveryID()
	if err != nil {
		return err
	}
	delivery := ssdomain.SecurityEventDelivery{
		ID: id, TenantID: stream.TenantID, StreamID: stream.ID, SetJTI: set.JTI, Set: set,
		Status: ssdomain.SecurityEventDeliveryStatusPending, CreatedAt: now,
	}
	if err := delivery.Validate(); err != nil {
		return err
	}
	return deps.DeliveryRepo.Save(ctx, &delivery)
}
