package usecases

import (
	"context"
	"time"

	ssdomain "github.com/ambi/idmagic/idmagic/sharedsignals/domain"
	ssports "github.com/ambi/idmagic/idmagic/sharedsignals/ports"
)

// ProjectorDeps holds what ProjectAgentAccessRevoked needs to fan a local
// revocation out to registered Transmit streams.
type ProjectorDeps struct {
	StreamRepo   ssports.SsfStreamRepository
	DeliveryRepo ssports.SecurityEventDeliveryRepository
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
// decision 6): it fans event out to every Transmit SsfStream that is not
// disabled and subscribes to session-revoked, and enqueues one pending
// SecurityEventDelivery per stream. The delivery worker signs the content on
// each attempt.
//
// This is deliberately a separate, best-effort step from LocalRevocation
// (AdvanceRevocationEpoch): ecosystem propagation must never block or delay
// the local epoch advance that already made the agent's tokens invalid.
// Callers must compose this at the wiring layer as a non-propagating
// (log-and-continue) reaction to AgentAccessRevoked, not inline inside the
// revocation call itself.
func ProjectAgentAccessRevoked(ctx context.Context, deps ProjectorDeps, event *ssdomain.AgentAccessRevoked) error {
	return projectEvent(ctx, deps, ssdomain.CaepEvent{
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
	return projectEvent(ctx, deps, ssdomain.CaepEvent{
		EventType: ssdomain.CaepEventTypeSessionRevoked,
		Subject: ssdomain.SsfSubject{
			SubjectType: ssdomain.SsfSubjectTypeUser, TenantID: event.TenantID, PrincipalID: event.UserID,
		},
		Reason:           &event.Reason,
		EventTimestamp:   event.At,
		InitiatingEntity: event.InitiatingEntity,
	}, event.TenantID, event.At)
}

func projectEvent(ctx context.Context, deps ProjectorDeps, caepEvent ssdomain.CaepEvent, tenantID string, at time.Time) error {
	if deps.StreamRepo == nil {
		return nil
	}
	streams, err := deps.StreamRepo.ListAll(ctx, tenantID)
	if err != nil {
		return err
	}
	for _, stream := range streams {
		if !stream.KeepsDeliveries() || !stream.Subscribes(caepEvent.EventType) {
			continue
		}
		event := caepEvent
		if err := enqueue(ctx, deps.DeliveryRepo, stream, at, func(d *ssdomain.SecurityEventDelivery) { d.Event = &event }); err != nil {
			return err
		}
	}
	return nil
}

// ProjectAccountLifecycle は RISC の購読者へ利用者の状態変更を配送する。
func ProjectAccountLifecycle(ctx context.Context, deps ProjectorDeps, tenantID, userID string, kind ssdomain.CaepEventType, at time.Time) error {
	return projectEvent(ctx, deps, ssdomain.CaepEvent{EventType: kind, Subject: ssdomain.SsfSubject{SubjectType: ssdomain.SsfSubjectTypeUser, TenantID: tenantID, PrincipalID: userID}, EventTimestamp: at, InitiatingEntity: ssdomain.InitiatingEntityAdmin}, tenantID, at)
}

// enqueue は、content が内容を設定した pending の配送を一つ作る。
func enqueue(ctx context.Context, deliveries ssports.SecurityEventDeliveryRepository, stream *ssdomain.SsfStream, now time.Time, content func(*ssdomain.SecurityEventDelivery)) error {
	delivery, err := ssdomain.NewSecurityEventDelivery(stream.TenantID, stream.ID, now)
	if err != nil {
		return err
	}
	content(delivery)
	if err := delivery.Validate(); err != nil {
		return err
	}
	return deliveries.Create(ctx, delivery)
}
