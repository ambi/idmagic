// 管理者向け SsfStream ライフサイクル操作。SCL SharedSignals
// モジュールが所有する admin インターフェース群: ListSsfStreams / GetSsfStream /
// RegisterSsfTransmitterStream / RegisterSsfReceiverStream / UpdateSsfStream /
// DisableSsfStream / EnableSsfStream / DeleteSsfStream / ListSecurityEventDeliveries。
//
// すべての操作は tenantports.TenantID(ctx) のテナント境界に閉じる。
package usecases

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/ambi/idmagic/idmagic/shared/logging"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	ssdomain "github.com/ambi/idmagic/idmagic/sharedsignals/domain"
	ssports "github.com/ambi/idmagic/idmagic/sharedsignals/ports"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

// AdminStreamDeps holds what the admin SsfStream usecases need.
type AdminStreamDeps struct {
	StreamRepo            ssports.SsfStreamRepository
	TransmitterConfigRepo ssports.SsfTransmitterConfigRepository
	ReceiverConfigRepo    ssports.SsfReceiverConfigRepository
	DeliveryRepo          ssports.SecurityEventDeliveryRepository
	// QuotaRepo enforces the tenant's `ssf_streams` Hard Quota
	// (REQ-SHAREDSIGNALS-009). nil skips enforcement, matching this codebase's
	// other optional-by-construction quota ports.
	QuotaRepo tenantports.QuotaRepository
	// CheckDeliveryEndpoint は配送先の解決先を検査する。nil なら字句の検査だけを行う。
	CheckDeliveryEndpoint func(ctx context.Context, endpoint string) error
	Emit                  func(spec.DomainEvent) error
}

func checkDeliveryEndpoint(ctx context.Context, deps AdminStreamDeps, endpoint string) error {
	if deps.CheckDeliveryEndpoint != nil {
		if err := deps.CheckDeliveryEndpoint(ctx, endpoint); err != nil {
			return ErrDeliveryEndpointInvalid
		}
		return nil
	}
	if err := ssdomain.ValidateDeliveryEndpoint(endpoint); err != nil {
		return ErrDeliveryEndpointInvalid
	}
	return nil
}

// validateTransmitTypes は送信側のストリームの種類の指定を検査し、正規化した監査の種類を返す。
func validateTransmitTypes(eventTypes []ssdomain.CaepEventType, auditEventTypes []string) ([]string, error) {
	normalized, err := ssdomain.NormalizeAuditEventTypes(auditEventTypes)
	if err != nil {
		return nil, ErrEventTypeInvalid
	}
	if len(normalized) > 0 && len(eventTypes) == 0 {
		return normalized, nil
	}
	return normalized, validateEventTypes(eventTypes)
}

// checkStreamQuota reserves one `ssf_streams` slot before a stream row exists,
// and records the rejection as a QuotaExceeded audit event. Transmit and
// Receive share the one resource: direction is an attribute of the same set,
// not a separate budget.
func checkStreamQuota(ctx context.Context, deps AdminStreamDeps, tenantID string, now time.Time) error {
	if deps.QuotaRepo == nil {
		return nil
	}
	err := deps.QuotaRepo.CheckAndIncrement(ctx, tenantID, tenancydomain.ResourceSsfStreams, 1)
	if quotaErr, ok := errors.AsType[*tenancydomain.QuotaExceededError](err); ok {
		// The audit trail must not mask the rejection it records.
		_ = emit(deps.Emit, &tenancydomain.QuotaExceeded{
			At: now, TenantID: tenantID, Resource: quotaErr.Resource, HardLimit: true,
		})
	}
	return err
}

// releaseStreamQuota gives the reserved slot back when the stream never
// materializes (a later validation or persistence failure) or is deleted.
func releaseStreamQuota(ctx context.Context, deps AdminStreamDeps, tenantID string) {
	if deps.QuotaRepo == nil {
		return
	}
	if err := deps.QuotaRepo.Decrement(ctx, tenantID, tenancydomain.ResourceSsfStreams, 1); err != nil {
		logging.Error(ctx, "quota: failed to release the ssf_streams reservation", "error", err, "tenant_id", tenantID)
	}
}

func ListSsfStreams(ctx context.Context, deps AdminStreamDeps) ([]*ssdomain.SsfStream, error) {
	return deps.StreamRepo.ListAll(ctx, tenantports.TenantID(ctx))
}

// GetSsfStream は別テナントの stream を未存在として扱う。
func GetSsfStream(ctx context.Context, deps AdminStreamDeps, id string) (*ssdomain.SsfStream, error) {
	stream, err := deps.StreamRepo.FindByID(ctx, tenantports.TenantID(ctx), id)
	if err != nil {
		return nil, err
	}
	if stream == nil {
		return nil, ErrStreamNotFound
	}
	return stream, nil
}

func validateEventTypes(types []ssdomain.CaepEventType) error {
	if len(types) == 0 {
		return ErrEventTypesEmpty
	}
	for _, t := range types {
		if !t.Valid() {
			return ErrEventTypeInvalid
		}
	}
	return nil
}

// registerTransmitterStream は、上限の枠を予約して送信側のストリームと設定を保存し、SsfStreamRegistered を
// 発行する。ストリームが生まれなければ枠を返す。設定の保存に失敗したら、送れないストリームを残さない。
func registerTransmitterStream(ctx context.Context, deps AdminStreamDeps, stream *ssdomain.SsfStream, config *ssdomain.SsfTransmitterConfig, now time.Time) error {
	id, err := ssdomain.NewSsfStreamID()
	if err != nil {
		return err
	}
	stream.ID, stream.Direction, stream.Status, stream.CreatedAt = id, ssdomain.SsfStreamDirectionTransmit, ssdomain.SsfStreamStatusEnabled, now
	config.StreamID = id
	if err := stream.Validate(); err != nil {
		return err
	}
	if err := config.Validate(); err != nil {
		return err
	}
	if err := checkStreamQuota(ctx, deps, stream.TenantID, now); err != nil {
		return err
	}
	if err := deps.StreamRepo.Save(ctx, stream); err != nil {
		releaseStreamQuota(ctx, deps, stream.TenantID)
		return err
	}
	if err := deps.TransmitterConfigRepo.Save(ctx, stream.TenantID, config); err != nil {
		cleanup := context.WithoutCancel(ctx)
		if deleteErr := deps.StreamRepo.Delete(cleanup, stream.TenantID, id); deleteErr != nil {
			return errors.Join(err, deleteErr)
		}
		releaseStreamQuota(cleanup, deps, stream.TenantID)
		return err
	}
	return emit(deps.Emit, &ssdomain.SsfStreamRegistered{At: now, TenantID: stream.TenantID, StreamID: id, Direction: ssdomain.SsfStreamDirectionTransmit})
}

// RegisterSsfTransmitterStreamInput mirrors SsfTransmitterStreamRegisterRequest.
type RegisterSsfTransmitterStreamInput struct {
	EventTypes            []ssdomain.CaepEventType
	AuditEventTypes       []string
	DeliveryEndpoint      string
	Audience              string
	DeliveryAuthorization *string
	MaxDeliveryAttempts   *int
}

func RegisterSsfTransmitterStream(ctx context.Context, deps AdminStreamDeps, in RegisterSsfTransmitterStreamInput, now time.Time) (*ssdomain.SsfStream, error) {
	tenantID := tenantports.TenantID(ctx)
	auditEventTypes, err := validateTransmitTypes(in.EventTypes, in.AuditEventTypes)
	if err != nil {
		return nil, err
	}
	in.AuditEventTypes = auditEventTypes
	if in.DeliveryEndpoint == "" || !strings.HasPrefix(in.DeliveryEndpoint, "https://") {
		return nil, ErrDeliveryEndpointInvalid
	}
	if err := checkDeliveryEndpoint(ctx, deps, in.DeliveryEndpoint); err != nil {
		return nil, err
	}
	if in.Audience == "" {
		return nil, ErrAudienceRequired
	}
	maxAttempts := ssdomain.DefaultMaxDeliveryAttempts
	if in.MaxDeliveryAttempts != nil && *in.MaxDeliveryAttempts > 0 {
		maxAttempts = *in.MaxDeliveryAttempts
	}
	stream := &ssdomain.SsfStream{TenantID: tenantID, EventTypes: in.EventTypes, AuditEventTypes: in.AuditEventTypes}
	config := &ssdomain.SsfTransmitterConfig{
		DeliveryEndpoint: in.DeliveryEndpoint, Audience: in.Audience,
		DeliveryAuthorization: in.DeliveryAuthorization, MaxDeliveryAttempts: maxAttempts,
	}
	if err := registerTransmitterStream(ctx, deps, stream, config, now); err != nil {
		return nil, err
	}
	return stream, nil
}

// saveReceiverStream は quota 予約後の永続化をまとめる。
func saveReceiverStream(
	ctx context.Context, deps AdminStreamDeps, tenantID string,
	in RegisterSsfReceiverStreamInput, now time.Time,
) (*ssdomain.SsfStream, error) {
	id, err := ssdomain.NewSsfStreamID()
	if err != nil {
		return nil, err
	}
	stream := &ssdomain.SsfStream{
		ID: id, TenantID: tenantID, Direction: ssdomain.SsfStreamDirectionReceive,
		EventTypes: in.EventTypes, Status: ssdomain.SsfStreamStatusEnabled, CreatedAt: now,
	}
	if err := stream.Validate(); err != nil {
		return nil, err
	}
	config := &ssdomain.SsfReceiverConfig{
		StreamID: id, TrustedIssuer: in.TrustedIssuer, JWKSURI: in.JWKSURI, JWKS: in.JWKS,
		AcceptedAudiences: in.AcceptedAudiences,
	}
	if err := config.Validate(); err != nil {
		return nil, err
	}
	if err := deps.StreamRepo.Save(ctx, stream); err != nil {
		return nil, err
	}
	if err := deps.ReceiverConfigRepo.Save(ctx, tenantID, config); err != nil {
		return nil, err
	}
	return stream, nil
}

// RegisterSsfReceiverStreamInput mirrors SsfReceiverStreamRegisterRequest.
type RegisterSsfReceiverStreamInput struct {
	EventTypes        []ssdomain.CaepEventType
	TrustedIssuer     string
	JWKSURI           *string
	JWKS              map[string]any
	AcceptedAudiences []string
}

func RegisterSsfReceiverStream(ctx context.Context, deps AdminStreamDeps, in RegisterSsfReceiverStreamInput, now time.Time) (*ssdomain.SsfStream, error) {
	tenantID := tenantports.TenantID(ctx)
	if err := validateEventTypes(in.EventTypes); err != nil {
		return nil, err
	}
	for _, kind := range in.EventTypes {
		if kind.IsRISC() {
			return nil, ErrEventTypeInvalid
		}
	}
	if in.TrustedIssuer == "" || !strings.HasPrefix(in.TrustedIssuer, "https://") {
		return nil, ErrTrustedIssuerInvalid
	}
	if in.JWKSURI == nil && in.JWKS == nil {
		return nil, ErrJWKSSourceRequired
	}
	if len(in.AcceptedAudiences) == 0 {
		return nil, ErrAcceptedAudiencesEmpty
	}
	if err := checkStreamQuota(ctx, deps, tenantID, now); err != nil {
		return nil, err
	}
	stream, err := saveReceiverStream(ctx, deps, tenantID, in, now)
	if err != nil {
		releaseStreamQuota(ctx, deps, tenantID)
		return nil, err
	}
	id := stream.ID
	if err := emit(deps.Emit, &ssdomain.SsfStreamRegistered{At: now, TenantID: tenantID, StreamID: id, Direction: ssdomain.SsfStreamDirectionReceive}); err != nil {
		return nil, err
	}
	return stream, nil
}

// UpdateSsfStreamInput mirrors SsfStreamUpdateRequest: event_types のみ更新可能、
// 省略 (nil) は現状維持。
type UpdateSsfStreamInput struct {
	EventTypes      *[]ssdomain.CaepEventType
	AuditEventTypes *[]string
}

func UpdateSsfStream(ctx context.Context, deps AdminStreamDeps, id string, in UpdateSsfStreamInput, now time.Time) (*ssdomain.SsfStream, error) {
	tenantID := tenantports.TenantID(ctx)
	stream, err := deps.StreamRepo.FindByID(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	if stream == nil {
		return nil, ErrStreamNotFound
	}
	if in.EventTypes == nil && in.AuditEventTypes == nil {
		return stream, nil
	}
	updated := *stream
	if in.EventTypes != nil {
		updated.EventTypes = *in.EventTypes
	}
	if in.AuditEventTypes != nil {
		// 監査の配送は送信側だけが持つ。
		if stream.Direction != ssdomain.SsfStreamDirectionTransmit && len(*in.AuditEventTypes) > 0 {
			return nil, ErrEventTypeInvalid
		}
		updated.AuditEventTypes = *in.AuditEventTypes
	}
	normalized, err := validateTransmitTypes(updated.EventTypes, updated.AuditEventTypes)
	if err != nil {
		return nil, err
	}
	updated.AuditEventTypes = normalized
	updated.UpdatedAt = &now
	if err := updated.Validate(); err != nil {
		return nil, err
	}
	if err := deps.StreamRepo.Save(ctx, &updated); err != nil {
		return nil, err
	}
	if err := emit(deps.Emit, &ssdomain.SsfStreamUpdated{At: now, TenantID: tenantID, StreamID: id}); err != nil {
		return nil, err
	}
	return &updated, nil
}

func DisableSsfStream(ctx context.Context, deps AdminStreamDeps, id string, now time.Time) (*ssdomain.SsfStream, error) {
	return setStreamStatus(ctx, deps, id, ssdomain.SsfStreamStatusDisabled, now)
}

func EnableSsfStream(ctx context.Context, deps AdminStreamDeps, id string, now time.Time) (*ssdomain.SsfStream, error) {
	return setStreamStatus(ctx, deps, id, ssdomain.SsfStreamStatusEnabled, now)
}

func setStreamStatus(ctx context.Context, deps AdminStreamDeps, id string, status ssdomain.SsfStreamStatus, now time.Time) (*ssdomain.SsfStream, error) {
	tenantID := tenantports.TenantID(ctx)
	stream, err := deps.StreamRepo.FindByID(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	if stream == nil {
		return nil, ErrStreamNotFound
	}
	result, err := deps.StreamRepo.ChangeStatus(ctx, tenantID, id, ssdomain.StatusChange{
		Status: status, Actor: ssdomain.SsfStreamStatusActorAdmin, At: now,
	})
	if err != nil {
		return nil, err
	}
	if result == nil {
		return nil, ErrStreamNotFound
	}
	stream.Status, stream.StatusChangedBy, stream.StatusReason, stream.UpdatedAt = status, ssdomain.SsfStreamStatusActorAdmin, "", &now
	if result.Previous == status {
		return stream, nil
	}
	if stream.Direction == ssdomain.SsfStreamDirectionTransmit {
		if err := notifyStreamUpdated(ctx, deps.DeliveryRepo, stream, status, "", now); err != nil {
			return nil, err
		}
	}
	if err := emit(deps.Emit, statusChangedEvent(tenantID, id, status, now)); err != nil {
		return nil, err
	}
	return stream, nil
}

// statusChangedEvent は、管理者か受信側による状態の変更のイベントを返す。
func statusChangedEvent(tenantID, id string, status ssdomain.SsfStreamStatus, now time.Time) spec.DomainEvent {
	switch status {
	case ssdomain.SsfStreamStatusDisabled:
		return &ssdomain.SsfStreamDisabled{At: now, TenantID: tenantID, StreamID: id}
	case ssdomain.SsfStreamStatusPaused:
		return &ssdomain.SsfStreamPaused{At: now, TenantID: tenantID, StreamID: id}
	default:
		return &ssdomain.SsfStreamEnabled{At: now, TenantID: tenantID, StreamID: id}
	}
}

// DeleteSsfStream は SsfStream を削除し、付随する Transmitter/ReceiverConfig を
// 先に cascade 削除する (DB の ON DELETE CASCADE と併せた二重の保証)。
func DeleteSsfStream(ctx context.Context, deps AdminStreamDeps, id string, now time.Time) error {
	tenantID := tenantports.TenantID(ctx)
	stream, err := deps.StreamRepo.FindByID(ctx, tenantID, id)
	if err != nil {
		return err
	}
	if stream == nil {
		return ErrStreamNotFound
	}
	if stream.Direction == ssdomain.SsfStreamDirectionTransmit {
		if err := deps.TransmitterConfigRepo.Delete(ctx, tenantID, id); err != nil {
			return err
		}
	} else {
		if err := deps.ReceiverConfigRepo.Delete(ctx, tenantID, id); err != nil {
			return err
		}
	}
	if err := deps.StreamRepo.Delete(ctx, tenantID, id); err != nil {
		return err
	}
	releaseStreamQuota(ctx, deps, tenantID)
	return emit(deps.Emit, &ssdomain.SsfStreamDeleted{At: now, TenantID: tenantID, StreamID: id})
}

// ListSecurityEventDeliveries は direction=Transmit の stream の配送状況
// (pending/delivered/failed/dead_letter) を返す。delivery health 確認用 (T004 の
// projector/delivery worker が生成・更新する)。
func ListSecurityEventDeliveries(ctx context.Context, deps AdminStreamDeps, streamID string) ([]*ssdomain.SecurityEventDelivery, error) {
	tenantID := tenantports.TenantID(ctx)
	stream, err := deps.StreamRepo.FindByID(ctx, tenantID, streamID)
	if err != nil {
		return nil, err
	}
	if stream == nil {
		return nil, ErrStreamNotFound
	}
	return deps.DeliveryRepo.ListByStream(ctx, tenantID, streamID)
}

// RedeliverDeadLetteredDeliveries は stream の dead_letter の配送を pending へ戻し、
// 戻した件数を返す (REQ-SHAREDSIGNALS-013)。SET は作り直さないので、受信側は同じ jti で
// 重複を見分けられる。戻した後のイベントの失敗は残りの発行を止めず、まとめて返す。
func RedeliverDeadLetteredDeliveries(ctx context.Context, deps AdminStreamDeps, streamID string, now time.Time) (int, error) {
	tenantID := tenantports.TenantID(ctx)
	stream, err := deps.StreamRepo.FindByID(ctx, tenantID, streamID)
	if err != nil {
		return 0, err
	}
	if stream == nil {
		return 0, ErrStreamNotFound
	}
	if !stream.IsEnabled() {
		return 0, ErrStreamDisabled
	}
	redelivered, err := deps.DeliveryRepo.RedeliverDeadLettered(ctx, tenantID, streamID)
	if err != nil {
		return 0, err
	}
	var emitErrs []error
	for _, d := range redelivered {
		emitErrs = append(emitErrs, emit(deps.Emit, &ssdomain.SecurityEventDeliveryRedeliveryRequested{
			At: now, TenantID: tenantID, StreamID: streamID, SetJTI: d.SetJTI,
		}))
	}
	return len(redelivered), errors.Join(emitErrs...)
}
