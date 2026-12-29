// Package handlers_http は SharedSignals モジュールの管理 API を
// 所有する。SsfStream (transmitter/receiver) の CRUD と
// SecurityEventDelivery の一覧 (delivery health) を、テナント解決済みグループに
// 登録する。
package handlers_http

import (
	"context"
	"errors"
	"io"
	"time"

	agentports "github.com/ambi/idmagic/idmagic/idmanagement/agent/ports"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	contract "github.com/ambi/idmagic/idmagic/shared/http/contract_http"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	ssdomain "github.com/ambi/idmagic/idmagic/sharedsignals/domain"
	ssusecases "github.com/ambi/idmagic/idmagic/sharedsignals/internal/usecases"
	ssports "github.com/ambi/idmagic/idmagic/sharedsignals/ports"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"

	"github.com/labstack/echo/v5"
)

// maxSecurityEventTokenBytes bounds the inbound SET body on the public
// (unauthenticated) ReceiveSecurityEvent endpoint. Real SETs are a few KB;
// this is defense-in-depth against abuse, not a functional limit.
const maxSecurityEventTokenBytes = 64 * 1024

type Deps struct {
	support.Deps
	*support.Authenticator
	StreamRepo            ssports.SsfStreamRepository
	TransmitterConfigRepo ssports.SsfTransmitterConfigRepository
	ReceiverConfigRepo    ssports.SsfReceiverConfigRepository
	DeliveryRepo          ssports.SecurityEventDeliveryRepository
	ReceivedEventRepo     ssports.ReceivedSecurityEventRepository
	EpochRepo             ssports.AgentRevocationEpochRepository
	UserEpochRepo         ssports.UserRevocationEpochRepository
	Users                 userports.UserRepository
	EndUserSessions       func(ctx context.Context, userID string) error
	AgentRepo             agentports.AgentRepository
	Verifier              ssports.SecurityEventTokenVerifier
	QuotaRepo             tenantports.QuotaRepository
	CheckDeliveryEndpoint func(ctx context.Context, endpoint string) error
	// ClientScopes は、受信側のクライアントにいま許可しているスコープを返す。
	ClientScopes ssusecases.ClientScopes
	Emit         func(spec.DomainEvent) error
}

func (d Deps) adminDeps() ssusecases.AdminStreamDeps {
	return ssusecases.AdminStreamDeps{
		StreamRepo: d.StreamRepo, TransmitterConfigRepo: d.TransmitterConfigRepo,
		ReceiverConfigRepo: d.ReceiverConfigRepo, DeliveryRepo: d.DeliveryRepo,
		QuotaRepo: d.QuotaRepo, CheckDeliveryEndpoint: d.CheckDeliveryEndpoint, Emit: d.Emit,
	}
}

func (d Deps) receiveDeps() ssusecases.ReceiveDeps {
	return ssusecases.ReceiveDeps{
		StreamRepo: d.StreamRepo, ReceiverConfigRepo: d.ReceiverConfigRepo, ReceivedEventRepo: d.ReceivedEventRepo,
		EpochRepo: d.EpochRepo, UserEpochRepo: d.UserEpochRepo, AgentRepo: d.AgentRepo, Users: d.Users,
		EndUserSessions: d.EndUserSessions, Verifier: d.Verifier, Emit: d.Emit,
	}
}

// RegisterRoutes はテナント解決済みグループに SharedSignals 管理 API と、
// 外部 transmitter からの inbound SET を受理する public エンドポイントを登録する。
func RegisterRoutes(g *echo.Group, d Deps) {
	g.GET("/api/admin/v1/shared-signals/streams", d.handleListStreams)
	g.POST("/api/admin/v1/shared-signals/streams/transmitter", d.handleRegisterTransmitterStream)
	g.POST("/api/admin/v1/shared-signals/streams/receiver", d.handleRegisterReceiverStream)
	g.GET("/api/admin/v1/shared-signals/streams/:stream_id", d.handleGetStream)
	g.PATCH("/api/admin/v1/shared-signals/streams/:stream_id", d.handleUpdateStream)
	g.POST("/api/admin/v1/shared-signals/streams/:stream_id/disable", d.handleDisableStream)
	g.POST("/api/admin/v1/shared-signals/streams/:stream_id/enable", d.handleEnableStream)
	g.DELETE("/api/admin/v1/shared-signals/streams/:stream_id", d.handleDeleteStream)
	g.GET("/api/admin/v1/shared-signals/streams/:stream_id/deliveries", d.handleListSecurityEventDeliveries)
	g.POST("/api/admin/v1/shared-signals/streams/:stream_id/deliveries/redeliver", d.handleRedeliverDeadLetteredDeliveries)
	g.POST("/ssf/streams/:stream_id/events", d.handleReceiveSecurityEvent)
	registerClientStreamRoutes(g, d)
}

// handleReceiveSecurityEvent は SCL ReceiveSecurityEvent (access: public):
// 外部 transmitter が push する Security Event Token をそのまま request body
// (compact JWT, RFC 8417) として受理する。管理 API と異なり RequireAdmin/CSRF は
// 課さない — 認可は SsfReceiverConfig の trusted_issuer/JWKS 検証そのものが担う。
func (d Deps) handleReceiveSecurityEvent(c *echo.Context) error {
	body, err := io.ReadAll(io.LimitReader(c.Request().Body, maxSecurityEventTokenBytes+1))
	if err != nil {
		return err
	}
	// 拒否の本文は RFC 8935 の 2.3 節が定める err と description である。この接点を Problem Details の外に
	// 置いている理由がその標準なので、欄の名前も標準どおりでなければ、例外扱いの根拠が成り立たない。
	r := contract.ReceiveSecurityEvent{}
	if len(body) > maxSecurityEventTokenBytes {
		return r.Status413(c, contract.JSON(map[string]string{"err": "security_event_token_too_large", "description": "The Security Event Token exceeds the accepted size."}))
	}
	err = ssusecases.ReceiveSecurityEvent(c.Request().Context(), d.receiveDeps(), c.Param("stream_id"), string(body), clock.Now())
	switch {
	case errors.Is(err, ssusecases.ErrStreamNotFound):
		return r.Status404(c, contract.JSON(map[string]string{"err": "ssf_stream_not_found", "description": "The SSF stream does not exist."}))
	case errors.Is(err, ssusecases.ErrSecurityEventRejected):
		return r.Status400(c, contract.JSON(map[string]string{"err": "security_event_rejected", "description": "The Security Event Token was rejected."}))
	case err != nil:
		return err
	}
	return r.Status202(c, contract.NoContent())
}

// ---- SsfStream ----

type ssfStreamResponse struct {
	ID         string   `json:"id"`
	TenantID   string   `json:"tenant_id"`
	Direction  string   `json:"direction"`
	EventTypes []string `json:"event_types"`
	// AuditEventTypes は空でも配列で返す。受信側のストリームでは常に空である。
	AuditEventTypes []string   `json:"audit_event_types"`
	Status          string     `json:"status"`
	StatusChangedBy string     `json:"status_changed_by,omitempty"`
	StatusReason    string     `json:"status_reason,omitempty"`
	ClientID        string     `json:"client_id,omitempty"`
	Description     string     `json:"description,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       *time.Time `json:"updated_at,omitempty"`
}

func toSsfStreamResponse(s *ssdomain.SsfStream) ssfStreamResponse {
	auditEventTypes := s.AuditEventTypes
	if auditEventTypes == nil {
		auditEventTypes = []string{}
	}
	return ssfStreamResponse{
		ID: s.ID, TenantID: s.TenantID, Direction: string(s.Direction), EventTypes: caepEventTypesToStrings(s.EventTypes), AuditEventTypes: auditEventTypes,
		Status: string(s.Status), StatusChangedBy: string(s.StatusChangedBy), StatusReason: s.StatusReason,
		ClientID: s.ClientID, Description: s.Description, CreatedAt: s.CreatedAt, UpdatedAt: s.UpdatedAt,
	}
}

func caepEventTypesToStrings(types []ssdomain.CaepEventType) []string {
	out := make([]string, len(types))
	for i, t := range types {
		out[i] = string(t)
	}
	return out
}

func caepEventTypesFromStrings(values []string) []ssdomain.CaepEventType {
	out := make([]ssdomain.CaepEventType, len(values))
	for i, v := range values {
		out[i] = ssdomain.CaepEventType(v)
	}
	return out
}

type registerTransmitterStreamRequest struct {
	EventTypes            []string `json:"event_types"`
	AuditEventTypes       []string `json:"audit_event_types"`
	DeliveryEndpoint      string   `json:"delivery_endpoint"`
	Audience              string   `json:"audience"`
	DeliveryAuthorization *string  `json:"delivery_authorization"`
	MaxDeliveryAttempts   *int     `json:"max_delivery_attempts"`
}

type registerReceiverStreamRequest struct {
	EventTypes        []string       `json:"event_types"`
	TrustedIssuer     string         `json:"trusted_issuer"`
	JWKSURI           *string        `json:"jwks_uri"`
	JWKS              map[string]any `json:"jwks"`
	AcceptedAudiences []string       `json:"accepted_audiences"`
}

type updateStreamRequest struct {
	EventTypes      *[]string `json:"event_types"`
	AuditEventTypes *[]string `json:"audit_event_types"`
}

func (d Deps) handleListStreams(c *echo.Context) error {
	r := contract.ListSsfStreams{}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	streams, err := ssusecases.ListSsfStreams(c.Request().Context(), d.adminDeps())
	if err != nil {
		return err
	}
	out := make([]ssfStreamResponse, len(streams))
	for i, s := range streams {
		out[i] = toSsfStreamResponse(s)
	}
	return r.Status200(c, contract.JSON(map[string]any{"streams": out}))
}

func (d Deps) handleGetStream(c *echo.Context) error {
	r := contract.GetSsfStream{}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	stream, err := ssusecases.GetSsfStream(c.Request().Context(), d.adminDeps(), c.Param("stream_id"))
	if body, ok := streamMissing(err); ok {
		return r.Status404(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(toSsfStreamResponse(stream)))
}

func (d Deps) handleRegisterTransmitterStream(c *echo.Context) error {
	r := contract.RegisterSsfTransmitterStream{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	var req registerTransmitterStreamRequest
	if err := support.DecodeJSON(c.Request(), &req); err != nil {
		return r.Status400(c, problemInvalidJSONBody)
	}
	stream, err := ssusecases.RegisterSsfTransmitterStream(c.Request().Context(), d.adminDeps(), ssusecases.RegisterSsfTransmitterStreamInput{
		EventTypes: caepEventTypesFromStrings(req.EventTypes), AuditEventTypes: req.AuditEventTypes, DeliveryEndpoint: req.DeliveryEndpoint,
		Audience: req.Audience, DeliveryAuthorization: req.DeliveryAuthorization, MaxDeliveryAttempts: req.MaxDeliveryAttempts,
	}, clock.Now())
	if body, ok := invalidStream(err); ok {
		return r.Status422(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status201(c, contract.JSON(toSsfStreamResponse(stream)))
}

func (d Deps) handleRegisterReceiverStream(c *echo.Context) error {
	r := contract.RegisterSsfReceiverStream{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	var req registerReceiverStreamRequest
	if err := support.DecodeJSON(c.Request(), &req); err != nil {
		return r.Status400(c, problemInvalidJSONBody)
	}
	stream, err := ssusecases.RegisterSsfReceiverStream(c.Request().Context(), d.adminDeps(), ssusecases.RegisterSsfReceiverStreamInput{
		EventTypes: caepEventTypesFromStrings(req.EventTypes), TrustedIssuer: req.TrustedIssuer,
		JWKSURI: req.JWKSURI, JWKS: req.JWKS, AcceptedAudiences: req.AcceptedAudiences,
	}, clock.Now())
	if body, ok := invalidStream(err); ok {
		return r.Status422(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status201(c, contract.JSON(toSsfStreamResponse(stream)))
}

func (d Deps) handleUpdateStream(c *echo.Context) error {
	r := contract.UpdateSsfStream{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	var req updateStreamRequest
	if err := support.DecodeJSON(c.Request(), &req); err != nil {
		return r.Status400(c, problemInvalidJSONBody)
	}
	var eventTypes *[]ssdomain.CaepEventType
	if req.EventTypes != nil {
		converted := caepEventTypesFromStrings(*req.EventTypes)
		eventTypes = &converted
	}
	stream, err := ssusecases.UpdateSsfStream(c.Request().Context(), d.adminDeps(), c.Param("stream_id"), ssusecases.UpdateSsfStreamInput{
		EventTypes: eventTypes, AuditEventTypes: req.AuditEventTypes,
	}, clock.Now())
	if body, ok := streamMissing(err); ok {
		return r.Status404(c, body)
	}
	if body, ok := invalidStream(err); ok {
		return r.Status422(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(toSsfStreamResponse(stream)))
}

func (d Deps) handleDisableStream(c *echo.Context) error {
	return d.changeStreamStatus(c, contract.DisableSsfStream{}, func(id string, now time.Time) error {
		_, err := ssusecases.DisableSsfStream(c.Request().Context(), d.adminDeps(), id, now)
		return err
	})
}

func (d Deps) handleEnableStream(c *echo.Context) error {
	return d.changeStreamStatus(c, contract.EnableSsfStream{}, func(id string, now time.Time) error {
		_, err := ssusecases.EnableSsfStream(c.Request().Context(), d.adminDeps(), id, now)
		return err
	})
}

func (d Deps) handleDeleteStream(c *echo.Context) error {
	return d.changeStreamStatus(c, contract.DeleteSsfStream{}, func(id string, now time.Time) error {
		return ssusecases.DeleteSsfStream(c.Request().Context(), d.adminDeps(), id, now)
	})
}

// statusChangeResponses は、ストリームを無効、有効、削除にする操作の型が満たす。
type statusChangeResponses interface {
	Status204(c *echo.Context, body contract.Body) error
	Status404(c *echo.Context, body contract.Body) error
}

func (d Deps) changeStreamStatus(c *echo.Context, r statusChangeResponses, action func(id string, now time.Time) error) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	err := action(c.Param("stream_id"), clock.Now())
	if body, ok := streamMissing(err); ok {
		return r.Status404(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status204(c, contract.NoContent())
}

// ---- SecurityEventDelivery ----

type securityEventDeliveryResponse struct {
	ID            string     `json:"id"`
	TenantID      string     `json:"tenant_id"`
	StreamID      string     `json:"stream_id"`
	SetJTI        string     `json:"set_jti"`
	Status        string     `json:"status"`
	AttemptCount  int        `json:"attempt_count"`
	NextAttemptAt *time.Time `json:"next_attempt_at,omitempty"`
	LastError     *string    `json:"last_error,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
	DeliveredAt   *time.Time `json:"delivered_at,omitempty"`
}

func toSecurityEventDeliveryResponse(d *ssdomain.SecurityEventDelivery) securityEventDeliveryResponse {
	return securityEventDeliveryResponse{
		ID: d.ID, TenantID: d.TenantID, StreamID: d.StreamID, SetJTI: d.SetJTI, Status: string(d.Status),
		AttemptCount: d.AttemptCount, NextAttemptAt: d.NextAttemptAt, LastError: d.LastError,
		CreatedAt: d.CreatedAt, DeliveredAt: d.DeliveredAt,
	}
}

func (d Deps) handleListSecurityEventDeliveries(c *echo.Context) error {
	r := contract.ListSecurityEventDeliveries{}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	deliveries, err := ssusecases.ListSecurityEventDeliveries(c.Request().Context(), d.adminDeps(), c.Param("stream_id"))
	if body, ok := streamMissing(err); ok {
		return r.Status404(c, body)
	}
	if err != nil {
		return err
	}
	out := make([]securityEventDeliveryResponse, len(deliveries))
	for i, del := range deliveries {
		out[i] = toSecurityEventDeliveryResponse(del)
	}
	return r.Status200(c, contract.JSON(map[string]any{"deliveries": out}))
}

func (d Deps) handleRedeliverDeadLetteredDeliveries(c *echo.Context) error {
	r := contract.RedeliverDeadLetteredDeliveries{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	count, err := ssusecases.RedeliverDeadLetteredDeliveries(c.Request().Context(), d.adminDeps(), c.Param("stream_id"), clock.Now())
	if body, ok := streamMissing(err); ok {
		return r.Status404(c, body)
	}
	if body, ok := streamDisabled(err); ok {
		return r.Status409(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(map[string]any{"redelivered_count": count}))
}

// 管理 API は汎用 API なので、既定の envelope である RFC 9457 Problem Details を使う
// (docs/design/application/api-guidelines.md の「エラーレスポンスの形式」)。inbound SET receiver は形式が違うので
// writeReceivedSecurityEventError を使う。どの状態コードで書くかは、操作が宣言した型のメソッドで選ぶ。
var problemInvalidJSONBody = contract.Problem("invalid_request", "The JSON request body is invalid.")

// streamMissing は、対象の SSF ストリームがなければ、その本文を返す。
func streamMissing(err error) (contract.Body, bool) {
	if errors.Is(err, ssusecases.ErrStreamNotFound) {
		return contract.Problem("ssf_stream_not_found", "The SSF stream does not exist."), true
	}
	return contract.Body{}, false
}

// streamDisabled は、SSF ストリームが無効にされていれば、その本文を返す。
func streamDisabled(err error) (contract.Body, bool) {
	if errors.Is(err, ssusecases.ErrStreamDisabled) {
		return contract.Problem("ssf_stream_disabled", "The SSF stream is disabled."), true
	}
	return contract.Body{}, false
}

// invalidStream は、ストリームの設定が意味の検証に失敗していれば、その本文を返す。
func invalidStream(err error) (contract.Body, bool) {
	switch {
	case errors.Is(err, ssusecases.ErrEventTypesEmpty):
		return contract.Problem("ssf_stream_event_types_required", "event_types must not be empty."), true
	case errors.Is(err, ssusecases.ErrEventTypeInvalid):
		return contract.Problem("ssf_stream_event_type_invalid", "event_types contains an unknown CAEP event type."), true
	case errors.Is(err, ssusecases.ErrDeliveryEndpointInvalid):
		return contract.Problem("ssf_transmitter_delivery_endpoint_invalid", "delivery_endpoint is required and must be an https URL."), true
	case errors.Is(err, ssusecases.ErrAudienceRequired):
		return contract.Problem("ssf_transmitter_audience_required", "audience is required."), true
	case errors.Is(err, ssusecases.ErrTrustedIssuerInvalid):
		return contract.Problem("ssf_receiver_trusted_issuer_invalid", "trusted_issuer is required and must be an https URL."), true
	case errors.Is(err, ssusecases.ErrJWKSSourceRequired):
		return contract.Problem("ssf_receiver_jwks_required", "jwks_uri or jwks is required."), true
	case errors.Is(err, ssusecases.ErrAcceptedAudiencesEmpty):
		return contract.Problem("ssf_receiver_accepted_audiences_required", "accepted_audiences must not be empty."), true
	}
	return contract.Body{}, false
}

// writeSecurityEventReceiverError は inbound SET receiver
// (POST /ssf/streams/:stream_id/events) のエラーを返す。この endpoint の応答形式は
// RFC 8935 §2.3 が固定しており、汎用 API の Problem Details を適用しない
// (docs/design/application/api-guidelines.md の「標準準拠の例外」)。
