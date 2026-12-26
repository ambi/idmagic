package handlers_http

import (
	"errors"
	"strconv"

	contract "github.com/ambi/idmagic/idmagic/shared/http/contract_http"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	directorydomain "github.com/ambi/idmagic/idmagic/sourcing/internal/directory/domain"
	directoryusecases "github.com/ambi/idmagic/idmagic/sourcing/internal/directory/usecases"
	"github.com/labstack/echo/v5"
)

func (h handler) registerEncryption(c *echo.Context) error {
	r := contract.RegisterDirectoryEncryptionCapability{}
	connector, ok, err := h.authenticateConnector(c, r)
	if !ok {
		return err
	}
	var request struct {
		JWK map[string]any `json:"jwk"`
	}
	if err := support.DecodeJSON(c.Request(), &request); err != nil {
		return r.Status400(c, invalidRequest("invalid encryption capability"))
	}
	kid, err := h.deps.Delegation.RegisterEncryption(c.Request().Context(), connector, request.JWK)
	if errors.Is(err, directoryusecases.ErrInvalidKey) {
		return r.Status400(c, invalidRequest("a separate public P-256 key is required"))
	}
	if body, ok := delegationUnavailable(err); ok {
		return r.Status409(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(map[string]string{"key_id": kid}))
}

func (h handler) pollPasswordChallenge(c *echo.Context) error {
	r := contract.PollDirectoryPasswordChallenge{}
	connector, ok, err := h.authenticateConnector(c, r)
	if !ok {
		return err
	}
	challenge, err := h.deps.Delegation.Poll(c.Request().Context(), connector)
	if body, ok := delegationUnavailable(err); ok {
		return r.Status409(c, body)
	}
	if err != nil {
		return err
	}
	c.Response().Header().Set("Cache-Control", "no-store")
	if challenge == nil {
		return r.Status204(c, contract.NoContent())
	}
	return r.Status200(c, contract.JSON(toPasswordChallengeResponse(challenge)))
}

func (h handler) completePasswordChallenge(c *echo.Context) error {
	r := contract.CompleteDirectoryPasswordChallenge{}
	connector, ok, err := h.authenticateConnector(c, r)
	if !ok {
		return err
	}
	var request struct {
		Result directorydomain.PasswordResult `json:"result"`
	}
	if err := support.DecodeJSON(c.Request(), &request); err != nil || !request.Result.Valid() {
		return r.Status400(c, invalidRequest("invalid password result"))
	}
	err = h.deps.Delegation.Complete(c.Request().Context(), connector, c.Param("challenge_id"), request.Result)
	if body, ok := delegationUnavailable(err); ok {
		return r.Status409(c, body)
	}
	if err != nil {
		return err
	}
	c.Response().Header().Set("Cache-Control", "no-store")
	return r.Status204(c, contract.NoContent())
}

func (h handler) configureDelegation(c *echo.Context) error {
	if err := h.requireAdministratorChange(c); err != nil {
		return err
	}
	r := contract.ConfigureDirectoryDelegation{}
	var request struct {
		Enabled *bool `json:"enabled"`
	}
	if err := support.DecodeJSON(c.Request(), &request); err != nil || request.Enabled == nil {
		return r.Status400(c, invalidRequest("enabled is required"))
	}
	connector, err := h.deps.Delegation.Configure(c.Request().Context(), c.Param("connector_id"), *request.Enabled)
	if body, ok := connectorMissing(err); ok {
		return r.Status404(c, body)
	}
	if body, ok := delegationUnavailable(err); ok {
		return r.Status409(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(connectorJSON(connector)))
}

func (h handler) testDelegation(c *echo.Context) error {
	if err := h.requireAdministratorChange(c); err != nil {
		return err
	}
	r := contract.TestDirectoryDelegation{}
	var request struct {
		UserID   string `json:"user_id"`
		Password string `json:"password"`
	}
	if err := support.DecodeJSON(c.Request(), &request); err != nil || request.UserID == "" || request.Password == "" || len([]rune(request.Password)) > 4096 {
		return r.Status400(c, invalidRequest("a user and password are required"))
	}
	ctx := c.Request().Context()
	// 所属を検査してから試行を数える。別の Connector の User を試す入口にしない。
	corr, err := h.deps.Delegation.CorrelationForUser(ctx, support.RequestTenantID(c), request.UserID)
	if err != nil {
		return err
	}
	if corr == nil || corr.ConnectorID != c.Param("connector_id") {
		return r.Status404(c, problemConnectorNotFound)
	}
	user, err := h.deps.Users.FindBySub(ctx, request.UserID)
	if err != nil {
		return err
	}
	if user == nil {
		return r.Status404(c, problemConnectorNotFound)
	}
	if h.deps.DiagnosticGate == nil {
		return r.Status409(c, problemDelegationUnavailable)
	}
	retry, err := h.deps.DiagnosticGate.Check(ctx, user.PreferredUsername, c.RealIP())
	if err != nil {
		return err
	}
	if retry > 0 {
		c.Response().Header().Set("Retry-After", strconv.Itoa(retry))
		return r.Status429(c, contract.Problem("rate_limited", "password attempts are temporarily limited"))
	}
	result, err := h.deps.Delegation.Test(ctx, c.Param("connector_id"), request.UserID, request.Password)
	if body, ok := connectorMissing(err); ok {
		return r.Status404(c, body)
	}
	if body, ok := delegationUnavailable(err); ok {
		return r.Status409(c, body)
	}
	if err != nil {
		return err
	}
	if result != directorydomain.PasswordConnectorUnavailable && result != directorydomain.PasswordDirectoryUnavailable {
		if err := h.deps.DiagnosticGate.Record(ctx, user.PreferredUsername, c.RealIP(), result == directorydomain.PasswordAccepted); err != nil {
			return err
		}
	}
	return r.Status200(c, contract.JSON(map[string]string{"result": string(result)}))
}

func (h handler) linkSCIMUser(c *echo.Context) error {
	if err := h.requireAdministratorChange(c); err != nil {
		return err
	}
	r := contract.LinkScimDirectoryUser{}
	var request struct {
		ExternalID string `json:"external_id"`
	}
	if err := support.DecodeJSON(c.Request(), &request); err != nil || request.ExternalID == "" {
		return r.Status400(c, invalidRequest("external_id is required"))
	}
	err := h.deps.Delegation.LinkSCIMUser(c.Request().Context(), c.Param("connector_id"), c.Param("user_id"), request.ExternalID)
	if body, ok := connectorMissing(err); ok {
		return r.Status404(c, body)
	}
	if body, ok := delegationUnavailable(err); ok {
		return r.Status409(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status204(c, contract.NoContent())
}

func (h handler) unlinkSCIMUser(c *echo.Context) error {
	if err := h.requireAdministratorChange(c); err != nil {
		return err
	}
	r := contract.UnlinkScimDirectoryUser{}
	err := h.deps.Delegation.UnlinkSCIMUser(c.Request().Context(), c.Param("connector_id"), c.Param("user_id"))
	if body, ok := connectorMissing(err); ok {
		return r.Status404(c, body)
	}
	if body, ok := delegationUnavailable(err); ok {
		return r.Status409(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status204(c, contract.NoContent())
}
