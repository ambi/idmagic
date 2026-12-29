package handlers_http

import (
	"encoding/json"
	"errors"
	"math"
	"slices"
	"strconv"
	"time"

	"github.com/ambi/idmagic/idmagic/shared/clock"
	contract "github.com/ambi/idmagic/idmagic/shared/http/contract_http"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	ssdomain "github.com/ambi/idmagic/idmagic/sharedsignals/domain"
	ssusecases "github.com/ambi/idmagic/idmagic/sharedsignals/internal/usecases"

	"github.com/labstack/echo/v5"
)

// registerClientStreamRoutes は、外部の受信側が SSF 1.0 の標準の手順で使う接点を登録する。
func registerClientStreamRoutes(g *echo.Group, d Deps) {
	g.GET("/.well-known/ssf-configuration", d.handleTransmitterConfiguration)
	g.POST("/ssf/stream", d.handleCreateClientStream)
	g.GET("/ssf/stream", d.handleReadClientStream)
	g.PATCH("/ssf/stream", d.handleUpdateClientStream)
	g.PUT("/ssf/stream", d.handleReplaceClientStream)
	g.DELETE("/ssf/stream", d.handleDeleteClientStream)
	g.GET("/ssf/status", d.handleReadClientStreamStatus)
	g.POST("/ssf/status", d.handleUpdateClientStreamStatus)
	g.POST("/ssf/verify", d.handleVerifyClientStream)
}

// RegisterPathMetadata は、発行者のホストとパスの間に挟む URL の設定メタデータを、テナントを解決する
// グループの直下に登録する。
func RegisterPathMetadata(g *echo.Group, d Deps) {
	g.GET("/realms/:tenant_id", d.handleTransmitterPathConfiguration)
}

type authorizationScheme struct {
	SpecURN string `json:"spec_urn"`
}

type transmitterConfigurationResponse struct {
	SpecVersion              string                `json:"spec_version"`
	Issuer                   string                `json:"issuer"`
	JWKSURI                  string                `json:"jwks_uri"`
	DeliveryMethodsSupported []string              `json:"delivery_methods_supported"`
	ConfigurationEndpoint    string                `json:"configuration_endpoint"`
	StatusEndpoint           string                `json:"status_endpoint"`
	VerificationEndpoint     string                `json:"verification_endpoint"`
	AuthorizationSchemes     []authorizationScheme `json:"authorization_schemes"`
	DefaultSubjects          string                `json:"default_subjects"`
}

func (d Deps) transmitterConfiguration(c *echo.Context) transmitterConfigurationResponse {
	issuer := support.RequestIssuer(c, d.Issuer)
	return transmitterConfigurationResponse{
		SpecVersion: "1_0", Issuer: issuer, JWKSURI: issuer + "/jwks",
		DeliveryMethodsSupported: []string{ssusecases.DeliveryMethodPush},
		ConfigurationEndpoint:    issuer + "/ssf/stream", StatusEndpoint: issuer + "/ssf/status", VerificationEndpoint: issuer + "/ssf/verify",
		AuthorizationSchemes: []authorizationScheme{{SpecURN: "urn:ietf:rfc:6749"}}, DefaultSubjects: "ALL",
	}
}

func (d Deps) handleTransmitterConfiguration(c *echo.Context) error {
	return contract.GetSsfTransmitterConfiguration{}.Status200(c, contract.JSON(d.transmitterConfiguration(c)))
}

func (d Deps) handleTransmitterPathConfiguration(c *echo.Context) error {
	return contract.GetSsfTransmitterPathConfiguration{}.Status200(c, contract.JSON(d.transmitterConfiguration(c)))
}

// authenticateClient は、accepted のどれかを、トークンとクライアントの現在の許可の両方が持つことを確かめ、
// client_id を返す。許可を外した後も有効なトークンで操作を続けさせないためである (REQ-SHAREDSIGNALS-022)。
func (d Deps) authenticateClient(c *echo.Context, accepted ...string) (string, error) {
	token, err := d.AuthenticateClient(c, accepted...)
	if err != nil {
		return "", err
	}
	if d.ClientScopes == nil {
		return "", &support.InsufficientScopeError{Required: accepted[0]}
	}
	granted, err := d.ClientScopes(c.Request().Context(), support.RequestTenantID(c), token.ClientID)
	if err != nil {
		return "", err
	}
	if !slices.ContainsFunc(accepted, func(scope string) bool { return slices.Contains(granted, scope) }) {
		return "", &support.InsufficientScopeError{Required: accepted[0]}
	}
	return token.ClientID, nil
}

// refuseClient は、クライアントの認証と認可の拒否を書く。
func refuseClient(c *echo.Context, err error, r contract.Refusals) error {
	if errors.Is(err, support.ErrClientTokenRequired) {
		support.SetBearerChallenge(c, "", "")
		return r.Status401(c, contract.Problem("authentication_required", "An access token is required."))
	}
	if handled, result := contract.RefuseAccessToken(c, err, r); handled {
		return result
	}
	return err
}

type clientDeliveryRequest struct {
	Method              string  `json:"method"`
	EndpointURL         string  `json:"endpoint_url"`
	AuthorizationHeader *string `json:"authorization_header"`
}

func (r *clientDeliveryRequest) input() *ssusecases.ClientDelivery {
	if r == nil {
		return nil
	}
	return &ssusecases.ClientDelivery{Method: r.Method, EndpointURL: r.EndpointURL, Authorization: r.AuthorizationHeader}
}

type createClientStreamRequest struct {
	EventsRequested []string               `json:"events_requested"`
	Delivery        *clientDeliveryRequest `json:"delivery"`
	Description     string                 `json:"description"`
}

// audienceValue は、文字列か文字列の配列で届く aud である。
type audienceValue []string

func (a *audienceValue) UnmarshalJSON(raw []byte) error {
	var one string
	if err := json.Unmarshal(raw, &one); err == nil {
		*a = audienceValue{one}
		return nil
	}
	return json.Unmarshal(raw, (*[]string)(a))
}

type changeClientStreamRequest struct {
	StreamID                string                 `json:"stream_id"`
	EventsRequested         *[]string              `json:"events_requested"`
	Delivery                *clientDeliveryRequest `json:"delivery"`
	Description             *string                `json:"description"`
	Issuer                  *string                `json:"iss"`
	Audience                *audienceValue         `json:"aud"`
	EventsSupported         *[]string              `json:"events_supported"`
	EventsDelivered         *[]string              `json:"events_delivered"`
	MinVerificationInterval *int64                 `json:"min_verification_interval"`
}

type clientDeliveryResponse struct {
	Method      string `json:"method"`
	EndpointURL string `json:"endpoint_url"`
}

type clientStreamResponse struct {
	StreamID                string                 `json:"stream_id"`
	Issuer                  string                 `json:"iss"`
	Audience                string                 `json:"aud"`
	EventsSupported         []string               `json:"events_supported"`
	EventsRequested         []string               `json:"events_requested"`
	EventsDelivered         []string               `json:"events_delivered"`
	Delivery                clientDeliveryResponse `json:"delivery"`
	MinVerificationInterval int64                  `json:"min_verification_interval"`
	Description             string                 `json:"description,omitempty"`
}

func (d Deps) toClientStreamResponse(c *echo.Context, s *ssusecases.ClientStream) clientStreamResponse {
	return clientStreamResponse{
		StreamID: s.Stream.ID, Issuer: support.RequestIssuer(c, d.Issuer), Audience: s.Config.Audience,
		EventsSupported: ssusecases.SupportedEventURIs(), EventsRequested: s.Stream.EventsRequested, EventsDelivered: s.EventsDelivered(),
		Delivery:                clientDeliveryResponse{Method: ssusecases.DeliveryMethodPush, EndpointURL: s.Config.DeliveryEndpoint},
		MinVerificationInterval: int64(ssdomain.VerificationInterval / time.Second), Description: s.Stream.Description,
	}
}

// invalidClientRequest は、要求の値の誤りなら、その本文を返す。
func invalidClientRequest(err error) (contract.Body, bool) {
	if invalid, ok := errors.AsType[*ssusecases.InvalidStreamRequestError](err); ok {
		return contract.Problem("invalid_request", invalid.Detail), true
	}
	return contract.Body{}, false
}

var (
	problemStreamIDRequired = contract.Problem("invalid_request", "stream_id is required.")
	problemStreamHeld       = contract.Problem("ssf_stream_held_by_administrator", "An administrator disabled the SSF stream.")
)

func (d Deps) handleCreateClientStream(c *echo.Context) error {
	r := contract.CreateSsfStreamConfiguration{}
	clientID, err := d.authenticateClient(c, ssdomain.ScopeManage)
	if err != nil {
		return refuseClient(c, err, r)
	}
	var req createClientStreamRequest
	if err := support.DecodeJSON(c.Request(), &req); err != nil {
		return r.Status400(c, problemInvalidJSONBody)
	}
	stream, err := ssusecases.CreateClientStream(c.Request().Context(), d.adminDeps(), clientID, ssusecases.CreateClientStreamInput{
		EventsRequested: req.EventsRequested, Delivery: req.Delivery.input(), Description: req.Description,
	}, clock.Now())
	if body, ok := invalidClientRequest(err); ok {
		return r.Status400(c, body)
	}
	if errors.Is(err, ssdomain.ErrClientStreamExists) {
		return r.Status409(c, contract.Problem("ssf_stream_already_exists", "The client already has an SSF stream."))
	}
	if err != nil {
		return err
	}
	return r.Status201(c, contract.JSON(d.toClientStreamResponse(c, stream)))
}

func (d Deps) handleReadClientStream(c *echo.Context) error {
	r := contract.ReadSsfStreamConfiguration{}
	clientID, err := d.authenticateClient(c, ssdomain.ScopeRead, ssdomain.ScopeManage)
	if err != nil {
		return refuseClient(c, err, r)
	}
	ctx := c.Request().Context()
	if !c.QueryParams().Has("stream_id") {
		streams, err := ssusecases.ListClientStreams(ctx, d.adminDeps(), clientID)
		if err != nil {
			return err
		}
		out := make([]clientStreamResponse, len(streams))
		for i, s := range streams {
			out[i] = d.toClientStreamResponse(c, s)
		}
		return r.Status200(c, contract.JSON(out))
	}
	stream, err := ssusecases.GetClientStream(ctx, d.adminDeps(), clientID, c.QueryParam("stream_id"))
	if body, ok := streamMissing(err); ok {
		return r.Status404(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(d.toClientStreamResponse(c, stream)))
}

// changeResponses は、ストリームの設定を更新か置換する操作の型が満たす。
type changeResponses interface {
	contract.Refusals
	Status200(c *echo.Context, body contract.Body) error
	Status400(c *echo.Context, body contract.Body) error
	Status404(c *echo.Context, body contract.Body) error
}

func (d Deps) handleUpdateClientStream(c *echo.Context) error {
	return d.changeClientStream(c, contract.UpdateSsfStreamConfiguration{}, false)
}

func (d Deps) handleReplaceClientStream(c *echo.Context) error {
	return d.changeClientStream(c, contract.ReplaceSsfStreamConfiguration{}, true)
}

func (d Deps) changeClientStream(c *echo.Context, r changeResponses, replace bool) error {
	clientID, err := d.authenticateClient(c, ssdomain.ScopeManage)
	if err != nil {
		return refuseClient(c, err, r)
	}
	var req changeClientStreamRequest
	if err := support.DecodeJSON(c.Request(), &req); err != nil {
		return r.Status400(c, problemInvalidJSONBody)
	}
	if req.StreamID == "" {
		return r.Status400(c, problemStreamIDRequired)
	}
	stream, err := ssusecases.ChangeClientStream(c.Request().Context(), d.adminDeps(), clientID, support.RequestIssuer(c, d.Issuer), ssusecases.ChangeClientStreamInput{
		StreamID: req.StreamID, Replace: replace, EventsRequested: req.EventsRequested, Delivery: req.Delivery.input(), Description: req.Description,
		Issuer: req.Issuer, Audience: (*[]string)(req.Audience), EventsSupported: req.EventsSupported,
		EventsDelivered: req.EventsDelivered, MinVerificationInterval: req.MinVerificationInterval,
	}, clock.Now())
	if body, ok := streamMissing(err); ok {
		return r.Status404(c, body)
	}
	if body, ok := invalidClientRequest(err); ok {
		return r.Status400(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(d.toClientStreamResponse(c, stream)))
}

func (d Deps) handleDeleteClientStream(c *echo.Context) error {
	r := contract.DeleteSsfStreamConfiguration{}
	clientID, err := d.authenticateClient(c, ssdomain.ScopeManage)
	if err != nil {
		return refuseClient(c, err, r)
	}
	err = ssusecases.DeleteClientStream(c.Request().Context(), d.adminDeps(), clientID, c.QueryParam("stream_id"), clock.Now())
	if body, ok := streamMissing(err); ok {
		return r.Status404(c, body)
	}
	if errors.Is(err, ssusecases.ErrStreamHeld) {
		return r.Status403(c, problemStreamHeld)
	}
	if err != nil {
		return err
	}
	return r.Status204(c, contract.NoContent())
}

type clientStreamStatus struct {
	StreamID string `json:"stream_id"`
	Status   string `json:"status"`
	Reason   string `json:"reason,omitempty"`
}

func toClientStreamStatus(s *ssdomain.SsfStream) clientStreamStatus {
	return clientStreamStatus{StreamID: s.ID, Status: string(s.Status), Reason: s.StatusReason}
}

func (d Deps) handleReadClientStreamStatus(c *echo.Context) error {
	r := contract.ReadSsfStreamStatus{}
	clientID, err := d.authenticateClient(c, ssdomain.ScopeRead, ssdomain.ScopeManage)
	if err != nil {
		return refuseClient(c, err, r)
	}
	stream, err := ssusecases.GetClientStreamStatus(c.Request().Context(), d.adminDeps(), clientID, c.QueryParam("stream_id"))
	if body, ok := streamMissing(err); ok {
		return r.Status404(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(toClientStreamStatus(stream)))
}

func (d Deps) handleUpdateClientStreamStatus(c *echo.Context) error {
	r := contract.UpdateSsfStreamStatus{}
	clientID, err := d.authenticateClient(c, ssdomain.ScopeManage)
	if err != nil {
		return refuseClient(c, err, r)
	}
	var req clientStreamStatus
	if err := support.DecodeJSON(c.Request(), &req); err != nil {
		return r.Status400(c, problemInvalidJSONBody)
	}
	if req.StreamID == "" {
		return r.Status400(c, problemStreamIDRequired)
	}
	stream, err := ssusecases.ChangeClientStreamStatus(c.Request().Context(), d.adminDeps(), clientID, req.StreamID, ssdomain.SsfStreamStatus(req.Status), req.Reason, clock.Now())
	if body, ok := streamMissing(err); ok {
		return r.Status404(c, body)
	}
	if body, ok := invalidClientRequest(err); ok {
		return r.Status400(c, body)
	}
	if errors.Is(err, ssusecases.ErrStreamHeld) {
		return r.Status403(c, problemStreamHeld)
	}
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(toClientStreamStatus(stream)))
}

type verifyClientStreamRequest struct {
	StreamID string  `json:"stream_id"`
	State    *string `json:"state"`
}

func (d Deps) handleVerifyClientStream(c *echo.Context) error {
	r := contract.VerifySsfStream{}
	clientID, err := d.authenticateClient(c, ssdomain.ScopeManage)
	if err != nil {
		return refuseClient(c, err, r)
	}
	var req verifyClientStreamRequest
	if err := support.DecodeJSON(c.Request(), &req); err != nil {
		return r.Status400(c, problemInvalidJSONBody)
	}
	if req.StreamID == "" {
		return r.Status400(c, problemStreamIDRequired)
	}
	err = ssusecases.VerifyClientStream(c.Request().Context(), d.adminDeps(), clientID, req.StreamID, req.State, clock.Now())
	if body, ok := streamMissing(err); ok {
		return r.Status404(c, body)
	}
	if body, ok := invalidClientRequest(err); ok {
		return r.Status400(c, body)
	}
	if limited, ok := errors.AsType[*ssusecases.VerificationRateLimitedError](err); ok {
		c.Response().Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(limited.RetryAfter.Seconds()))))
		return r.Status429(c, contract.Problem("rate_limited", "Verification was requested too frequently."))
	}
	if err != nil {
		return err
	}
	return r.Status204(c, contract.NoContent())
}
