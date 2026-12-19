// Package handlers_http は Directory Connector の管理 API と Connector API を HTTP に写す。
package handlers_http

import (
	"errors"
	"strings"
	"time"

	idmdomain "github.com/ambi/idmagic/backend/idmanagement/domain"
	sharedpg "github.com/ambi/idmagic/backend/shared/storage/db_postgres"
	directoryinternalports "github.com/ambi/idmagic/backend/sourcing/internal/directory/ports"

	userports "github.com/ambi/idmagic/backend/idmanagement/user/ports"
	directoryports "github.com/ambi/idmagic/backend/sourcing/directory/ports"
	"github.com/labstack/echo/v5"

	contract "github.com/ambi/idmagic/backend/shared/http/contract_http"
	support "github.com/ambi/idmagic/backend/shared/http/support_http"
	directorydomain "github.com/ambi/idmagic/backend/sourcing/internal/directory/domain"
	directoryusecases "github.com/ambi/idmagic/backend/sourcing/internal/directory/usecases"
)

type Deps struct {
	support.Deps
	*support.Authenticator
	Service        *directoryusecases.Service
	Ingestion      *directoryusecases.Ingestion
	Delegation     *directoryusecases.Delegation
	DiagnosticGate directoryports.PasswordDiagnosticGate
	Users          userports.UserRepository
	Schemas        userports.TenantUserAttributeSchemaRepository
}

func RegisterRoutes(g *echo.Group, d Deps) {
	h := handler{deps: d}
	g.POST("/api/admin/v1/directory-connectors", h.createConnector)
	g.GET("/api/admin/v1/directory-connectors", h.listConnectors)
	g.GET("/api/admin/v1/directory-connectors/:connector_id", h.getConnector)
	g.POST("/api/admin/v1/directory-connectors/:connector_id/enrollment-tokens", h.reissueEnrollment)
	g.POST("/api/admin/v1/directory-connectors/:connector_id/disable", h.disableConnector)
	g.PUT("/api/admin/v1/directory-connectors/:connector_id/deletion-thresholds", h.updateThresholds)
	g.GET("/api/admin/v1/directory-connectors/:connector_id/ingestion-runs/:run_id/candidates", h.listCandidates)
	g.POST("/api/admin/v1/directory-connectors/:connector_id/ingestion-runs/:run_id/approve", h.approveRun)
	g.POST("/api/admin/v1/directory-connectors/:connector_id/ingestion-runs/:run_id/discard", h.discardRun)
	g.POST("/directory-connector/v1/enrollment", h.enrollConnector)
	g.POST("/directory-connector/v1/heartbeat", h.reportHeartbeat)
	g.PUT("/directory-connector/v1/encryption-capability", h.registerEncryption)
	g.POST("/directory-connector/v1/password-challenges", h.pollPasswordChallenge)
	g.POST("/directory-connector/v1/password-challenges/:challenge_id/result", h.completePasswordChallenge)
	g.PUT("/api/admin/v1/directory-connectors/:connector_id/delegated-authentication", h.configureDelegation)
	g.POST("/api/admin/v1/directory-connectors/:connector_id/delegated-authentication/test", h.testDelegation)
	g.PUT("/api/admin/v1/directory-connectors/:connector_id/delegated-authentication/users/:user_id", h.linkSCIMUser)
	g.DELETE("/api/admin/v1/directory-connectors/:connector_id/delegated-authentication/users/:user_id", h.unlinkSCIMUser)
	g.GET("/api/admin/v1/directory-connectors/:connector_id/ingestion-runs", h.listIngestionRuns)
	g.GET("/api/admin/v1/directory-connectors/:connector_id/ingestion-runs/:run_id", h.getIngestionRun)
	g.POST("/directory-connector/v1/ingestion-runs", h.startIngestionRun)
	g.POST("/directory-connector/v1/ingestion-runs/:run_id/user-batches", h.sendUserBatch)
	g.POST("/directory-connector/v1/ingestion-runs/:run_id/group-batches", h.sendGroupBatch)
	g.POST("/directory-connector/v1/ingestion-runs/:run_id/complete", h.completeIngestionRun)
}

type handler struct{ deps Deps }

type connectorResponse struct {
	disableThresholdsResponse
	ID                      string     `json:"id"`
	DisplayName             string     `json:"display_name"`
	Status                  string     `json:"status"`
	CreatedAt               time.Time  `json:"created_at"`
	EnrollmentExpiresAt     *time.Time `json:"enrollment_expires_at,omitempty"`
	EnrolledAt              *time.Time `json:"enrolled_at,omitempty"`
	KeyID                   string     `json:"key_id,omitempty"`
	LastSeenAt              *time.Time `json:"last_seen_at,omitempty"`
	DisabledAt              *time.Time `json:"disabled_at,omitempty"`
	DelegatedAuthentication bool       `json:"delegated_authentication_enabled"`
	EncryptionKeyID         string     `json:"encryption_key_id,omitempty"`
	ScimSourceTokenID       string     `json:"scim_source_token_id,omitempty"`
	ScimUPNAttribute        string     `json:"scim_upn_attribute,omitempty"`
}

// connectorJSON は登録トークンのハッシュと公開鍵を含めずに Connector を写す。
// 鍵の ID は Active の間だけ、登録トークンの有効期限は登録待ちの間だけ返す。
func connectorJSON(c directorydomain.Connector) connectorResponse {
	response := connectorResponse{
		disableThresholdsResponse: toDisableThresholdsResponse(c.Thresholds),
		ID:                        c.ID, DisplayName: c.DisplayName, Status: string(c.Status), CreatedAt: c.CreatedAt,
		EnrolledAt: c.EnrolledAt, LastSeenAt: c.LastSeenAt, DisabledAt: c.DisabledAt,
		DelegatedAuthentication: c.DelegatedAuthentication,
		ScimSourceTokenID:       c.ScimSourceTokenID, ScimUPNAttribute: c.ScimUPNAttribute,
	}
	switch c.Status {
	case directorydomain.StatusActive:
		response.KeyID = c.KeyID
		response.EncryptionKeyID = c.EncryptionKeyID
	case directorydomain.StatusAwaitingEnrollment:
		expires := c.EnrollmentExpiresAt
		response.EnrollmentExpiresAt = &expires
	}
	return response
}

func grantJSON(grant directoryusecases.Grant) map[string]any {
	return map[string]any{"connector": connectorJSON(grant.Connector), "enrollment_token": grant.Token}
}

// requireAdministrator は操作を admin と system_admin に開く。
func (h handler) requireAdministrator(c *echo.Context) error {
	if _, err := h.deps.RequireAdministrator(c); err != nil {
		return h.deps.WriteAdminAccessError(c, err)
	}
	return nil
}

// requireAdministratorChange は、変更の操作でブラウザーの要求の検査を先に行う。
func (h handler) requireAdministratorChange(c *echo.Context) error {
	if err := h.deps.VerifyBrowserRequest(c); err != nil {
		return err
	}
	return h.requireAdministrator(c)
}

func (h handler) createConnector(c *echo.Context) error {
	if err := h.requireAdministratorChange(c); err != nil {
		return err
	}
	r := contract.CreateDirectoryConnector{}
	var request struct {
		DisplayName       string `json:"display_name"`
		ScimSourceTokenID string `json:"scim_source_token_id"`
		ScimUPNAttribute  string `json:"scim_upn_attribute"`
	}
	if err := support.DecodeJSON(c.Request(), &request); err != nil {
		return r.Status400(c, invalidRequest("invalid directory connector request"))
	}
	ctx, tenantID := c.Request().Context(), support.RequestTenantID(c)
	if request.ScimSourceTokenID != "" && !sharedpg.IsUUIDText(request.ScimSourceTokenID) || request.ScimSourceTokenID == "" && request.ScimUPNAttribute != "" {
		return r.Status400(c, invalidRequest("invalid SCIM source configuration"))
	}
	if request.ScimUPNAttribute != "" {
		valid := false
		if h.deps.Schemas != nil {
			schema, err := h.deps.Schemas.FindByTenant(ctx, tenantID)
			if err != nil {
				return err
			}
			if schema != nil {
				for _, def := range schema.Attributes {
					if def.Key == request.ScimUPNAttribute && def.Type == idmdomain.AttributeTypeString && !def.MultiValued {
						valid = true
					}
				}
			}
		}
		if !valid {
			return r.Status400(c, invalidRequest("SCIM UPN attribute must be a custom string attribute"))
		}
	}
	grant, err := h.deps.Service.CreateWithSCIMSource(ctx, tenantID, request.DisplayName, request.ScimSourceTokenID, request.ScimUPNAttribute)
	if errors.Is(err, directoryinternalports.ErrSourceConfigured) {
		return r.Status400(c, invalidRequest("SCIM source already configured"))
	}
	if errors.Is(err, directorydomain.ErrDisplayNameRequired) {
		return r.Status400(c, invalidRequest(err.Error()))
	}
	if err != nil {
		return err
	}
	return r.Status201(c, contract.JSON(grantJSON(grant)))
}

func (h handler) listConnectors(c *echo.Context) error {
	if err := h.requireAdministrator(c); err != nil {
		return err
	}
	connectors, err := h.deps.Service.List(c.Request().Context(), support.RequestTenantID(c))
	if err != nil {
		return err
	}
	result := make([]connectorResponse, len(connectors))
	for i, connector := range connectors {
		result[i] = connectorJSON(connector)
	}
	return contract.ListDirectoryConnectors{}.Status200(c, contract.JSON(map[string]any{"connectors": result}))
}

func (h handler) getConnector(c *echo.Context) error {
	if err := h.requireAdministrator(c); err != nil {
		return err
	}
	r := contract.GetDirectoryConnector{}
	connector, err := h.deps.Service.Get(c.Request().Context(), support.RequestTenantID(c), c.Param("connector_id"))
	if body, ok := connectorMissing(err); ok {
		return r.Status404(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(connectorJSON(connector)))
}

func (h handler) reissueEnrollment(c *echo.Context) error {
	if err := h.requireAdministratorChange(c); err != nil {
		return err
	}
	r := contract.ReissueDirectoryConnectorEnrollment{}
	grant, err := h.deps.Service.ReissueEnrollment(c.Request().Context(), support.RequestTenantID(c), c.Param("connector_id"))
	if body, ok := connectorMissing(err); ok {
		return r.Status404(c, body)
	}
	if body, ok := connectorDisabled(err); ok {
		return r.Status409(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status201(c, contract.JSON(grantJSON(grant)))
}

func (h handler) disableConnector(c *echo.Context) error {
	if err := h.requireAdministratorChange(c); err != nil {
		return err
	}
	r := contract.DisableDirectoryConnector{}
	connector, err := h.deps.Service.Disable(c.Request().Context(), support.RequestTenantID(c), c.Param("connector_id"))
	if body, ok := connectorMissing(err); ok {
		return r.Status404(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(connectorJSON(connector)))
}

func (h handler) enrollConnector(c *echo.Context) error {
	r := contract.EnrollDirectoryConnector{}
	var request struct {
		EnrollmentToken string         `json:"enrollment_token"`
		JWK             map[string]any `json:"jwk"`
	}
	if err := support.DecodeJSON(c.Request(), &request); err != nil {
		return r.Status400(c, invalidRequest("invalid enrollment request"))
	}
	connector, err := h.deps.Service.Enroll(c.Request().Context(), support.RequestTenantID(c), request.EnrollmentToken, request.JWK)
	switch {
	case errors.Is(err, directoryusecases.ErrInvalidToken):
		return refuseConnector(c, r)
	case errors.Is(err, directoryusecases.ErrInvalidKey):
		return r.Status400(c, invalidRequest("jwk must be a public P-256 or RSA (2048 bits or more) signing key"))
	case err != nil:
		return err
	}
	return r.Status200(c, contract.JSON(map[string]any{
		"connector_id": connector.ID,
		"key_id":       connector.KeyID,
		"audience":     h.audience(c),
	}))
}

func (h handler) reportHeartbeat(c *echo.Context) error {
	r := contract.ReportDirectoryConnectorHeartbeat{}
	assertion, ok := bearer(c)
	if !ok {
		return refuseConnector(c, r)
	}
	err := h.deps.Service.Heartbeat(c.Request().Context(), support.RequestTenantID(c), assertion, h.audience(c))
	if errors.Is(err, directoryusecases.ErrInvalidToken) {
		return refuseConnector(c, r)
	}
	if err != nil {
		return err
	}
	return r.Status204(c, contract.NoContent())
}

func bearer(c *echo.Context) (string, bool) {
	assertion, ok := strings.CutPrefix(c.Request().Header.Get("Authorization"), "Bearer ")
	return assertion, ok && assertion != ""
}

// authenticateConnector は Connector の JWT を検証し、拒否の応答を書いたかを返す。
func (h handler) authenticateConnector(c *echo.Context, r contract.Unauthorized) (directorydomain.Connector, bool, error) {
	assertion, ok := bearer(c)
	if !ok {
		return directorydomain.Connector{}, false, refuseConnector(c, r)
	}
	connector, err := h.deps.Service.Authenticate(c.Request().Context(), support.RequestTenantID(c), assertion, h.audience(c))
	if errors.Is(err, directoryusecases.ErrInvalidToken) {
		return directorydomain.Connector{}, false, refuseConnector(c, r)
	}
	return connector, err == nil, err
}

// audience は、要求したテナントの Connector の JWT が aud に持つべき値を返す。
func (h handler) audience(c *echo.Context) string {
	return support.TenantURL(c, directoryusecases.AudiencePath, h.deps.Issuer)
}
