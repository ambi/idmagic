package handlers_http

import (
	"errors"
	"net/http"
	"time"

	provisioningdomain "github.com/ambi/idmagic/backend/provisioning/internal/domain"
	provisioningports "github.com/ambi/idmagic/backend/provisioning/internal/ports"
	provisioningusecases "github.com/ambi/idmagic/backend/provisioning/internal/usecases"
	support "github.com/ambi/idmagic/backend/shared/http/support_http"

	"github.com/labstack/echo/v5"
)

func isNotFound(err error) bool {
	return errors.Is(err, provisioningusecases.ErrConnectionNotFound) || errors.Is(err, provisioningusecases.ErrTaskNotFound)
}

func isConflict(err error) bool {
	return errors.Is(err, provisioningports.ErrConnectionAlreadyExists) || errors.Is(err, provisioningusecases.ErrTaskNotRetryable) || errors.Is(err, provisioningusecases.ErrSubjectNotInScope) || errors.Is(err, provisioningusecases.ErrConnectionQuarantined)
}

type credentialRequest struct {
	AuthMethod         provisioningdomain.ProvisioningAuthMethod `json:"auth_method"`
	BearerToken        string                                    `json:"bearer_token,omitempty"`
	OAuth2TokenURL     string                                    `json:"oauth2_token_url,omitempty"`
	OAuth2ClientID     string                                    `json:"oauth2_client_id,omitempty"`
	OAuth2ClientSecret string                                    `json:"oauth2_client_secret,omitempty"`
	OAuth2Scope        string                                    `json:"oauth2_scope,omitempty"`
}

func (r credentialRequest) toDomain() provisioningdomain.ProvisioningCredentialInput {
	return provisioningdomain.ProvisioningCredentialInput{
		AuthMethod: r.AuthMethod, BearerToken: r.BearerToken,
		OAuth2TokenURL: r.OAuth2TokenURL, OAuth2ClientID: r.OAuth2ClientID,
		OAuth2ClientSecret: r.OAuth2ClientSecret, OAuth2Scope: r.OAuth2Scope,
	}
}

type registerConnectionRequest struct {
	BaseURL    string            `json:"base_url"`
	Credential credentialRequest `json:"credential"`
}

func (d Deps) handleRegisterConnection(c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	var req registerConnectionRequest
	if err := support.DecodeJSON(c.Request(), &req); err != nil {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "The JSON request body is invalid.")
	}
	conn, err := provisioningusecases.RegisterConnection(c.Request().Context(), d.adminDeps(), provisioningusecases.RegisterConnectionInput{
		TenantID: support.RequestTenantID(c), ApplicationID: c.Param("id"),
		BaseURL: req.BaseURL, Credential: req.Credential.toDomain(), Now: time.Now().UTC(),
	})
	if err != nil {
		return d.writeError(c, err)
	}
	return support.NoStoreJSON(c, http.StatusCreated, toConnectionResponse(conn))
}

func (d Deps) handleGetConnection(c *echo.Context) error {
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	conn, err := provisioningusecases.GetConnection(c.Request().Context(), d.adminDeps(), support.RequestTenantID(c), c.Param("id"))
	if err != nil {
		return d.writeError(c, err)
	}
	if conn == nil {
		return support.WriteProblem(c, http.StatusNotFound, "provisioning_not_found", "The connection was not found.")
	}
	return support.NoStoreJSON(c, http.StatusOK, toConnectionResponse(conn))
}

type updateConnectionRequest struct {
	BaseURL                           *string                                          `json:"base_url"`
	Status                            *provisioningdomain.ProvisioningConnectionStatus `json:"status"`
	Credential                        *credentialRequest                               `json:"credential"`
	FeatureFlags                      *provisioningdomain.ProvisioningFeatureFlags     `json:"feature_flags"`
	Scope                             *provisioningdomain.ProvisioningScope            `json:"scope"`
	GroupPush                         *provisioningdomain.GroupPushConfig              `json:"group_push"`
	AttributeMappings                 *[]provisioningdomain.AttributeMappingRule       `json:"attribute_mappings"`
	Matching                          *provisioningdomain.MatchingRule                 `json:"matching"`
	DeprovisionPolicy                 *provisioningdomain.DeprovisionPolicy            `json:"deprovision_policy"`
	RateLimitPerMinute                *int                                             `json:"rate_limit_per_minute"`
	MaxAttempts                       *int                                             `json:"max_attempts"`
	NotificationEmail                 *string                                          `json:"notification_email"`
	QuarantineAfterConsecutiveFailure *int                                             `json:"quarantine_after_consecutive_failures"`
}

func (d Deps) handleUpdateConnection(c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	var req updateConnectionRequest
	if err := support.DecodeJSON(c.Request(), &req); err != nil {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "The JSON request body is invalid.")
	}
	in := provisioningusecases.UpdateConnectionInput{
		TenantID: support.RequestTenantID(c), ApplicationID: c.Param("id"),
		BaseURL: req.BaseURL, Status: req.Status, FeatureFlags: req.FeatureFlags, Scope: req.Scope,
		GroupPush: req.GroupPush, AttributeMappings: req.AttributeMappings, Matching: req.Matching,
		DeprovisionPolicy: req.DeprovisionPolicy, RateLimitPerMinute: req.RateLimitPerMinute,
		MaxAttempts: req.MaxAttempts, NotificationEmail: req.NotificationEmail,
		QuarantineAfterConsecutiveFailure: req.QuarantineAfterConsecutiveFailure, Now: time.Now().UTC(),
	}
	if req.Credential != nil {
		cred := req.Credential.toDomain()
		in.Credential = &cred
	}
	conn, err := provisioningusecases.UpdateConnection(c.Request().Context(), d.adminDeps(), in)
	if err != nil {
		return d.writeError(c, err)
	}
	return support.NoStoreJSON(c, http.StatusOK, toConnectionResponse(conn))
}

func (d Deps) handleDeleteConnection(c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	if err := provisioningusecases.DeleteConnection(c.Request().Context(), d.adminDeps(), support.RequestTenantID(c), c.Param("id"), time.Now().UTC()); err != nil {
		return d.writeError(c, err)
	}
	return c.NoContent(http.StatusNoContent)
}

func (d Deps) handleTestConnection(c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	result, err := provisioningusecases.TestConnection(c.Request().Context(), d.adminDeps(), support.RequestTenantID(c), c.Param("id"), time.Now().UTC())
	if err != nil {
		return d.writeError(c, err)
	}
	return support.NoStoreJSON(c, http.StatusOK, toTestConnectionResponse(result))
}

type onDemandRequest struct {
	SubjectType provisioningdomain.ProvisioningSourceType `json:"subject_type"`
	SubjectID   string                                    `json:"subject_id"`
}

func (d Deps) handleProvisionOnDemand(c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	var req onDemandRequest
	if err := support.DecodeJSON(c.Request(), &req); err != nil {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "The JSON request body is invalid.")
	}
	task, err := provisioningusecases.ProvisionOnDemand(c.Request().Context(), d.adminDeps(), support.RequestTenantID(c), c.Param("id"), req.SubjectType, req.SubjectID, time.Now().UTC())
	if err != nil {
		return d.writeError(c, err)
	}
	return support.NoStoreJSON(c, http.StatusCreated, toTaskResponse(task))
}

func (d Deps) handleStartFullResync(c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	enqueued, err := provisioningusecases.StartFullResync(c.Request().Context(), d.adminDeps(), support.RequestTenantID(c), c.Param("id"), time.Now().UTC())
	if err != nil {
		return d.writeError(c, err)
	}
	return support.NoStoreJSON(c, http.StatusOK, map[string]int{"enqueued_count": enqueued})
}

func (d Deps) handleResumeConnection(c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	conn, err := provisioningusecases.ResumeConnection(c.Request().Context(), d.adminDeps(), support.RequestTenantID(c), c.Param("id"), time.Now().UTC())
	if err != nil {
		return d.writeError(c, err)
	}
	return support.NoStoreJSON(c, http.StatusOK, toConnectionResponse(conn))
}

const (
	listProvisioningTasksQuery        = "ListProvisioningTasks"
	listProvisioningTasksDefaultLimit = support.DefaultPageLimit
	listProvisioningTasksMaxLimit     = support.MaxPageLimit
)

// provisioningTasksQueryHash fingerprints every filter/sort query param
// (everything except cursor/limit, which are pagination controls, not filter
// identity) so a cursor issued for one filter combination (e.g. status) is
// rejected if the caller changes it before following it (wi-159).
func provisioningTasksQueryHash(c *echo.Context) string {
	q := c.Request().URL.Query()
	q.Del("cursor")
	q.Del("limit")
	return q.Encode()
}

func (d Deps) handleListProvisioningTasks(c *echo.Context) error {
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	var status *provisioningdomain.ProvisioningTaskStatus
	if raw := c.QueryParam("status"); raw != "" {
		s := provisioningdomain.ProvisioningTaskStatus(raw)
		if !s.Valid() {
			return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "status is invalid")
		}
		status = &s
	}
	var sourceType *provisioningdomain.ProvisioningSourceType
	if raw := c.QueryParam("source_type"); raw != "" {
		s := provisioningdomain.ProvisioningSourceType(raw)
		if !s.Valid() {
			return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "source_type is invalid")
		}
		sourceType = &s
	}
	tenantID := support.RequestTenantID(c)
	page, err := support.ParsePageRequest(c, d.PaginationCodec, tenantID, provisioningTasksQueryHash(c), listProvisioningTasksDefaultLimit, listProvisioningTasksMaxLimit)
	if err != nil {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", err.Error())
	}
	afterCreatedAt := time.Time{}
	if page.AfterPrimary != "" {
		afterCreatedAt, err = time.Parse(time.RFC3339Nano, page.AfterPrimary)
		if err != nil {
			return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "cursor is invalid, expired, or does not match this tenant/query.")
		}
	}
	var tasks []*provisioningdomain.ProvisioningTask
	if page.Direction == support.PageBackward {
		tasks, err = provisioningusecases.ListTasksBefore(c.Request().Context(), d.adminDeps(), tenantID, c.Param("id"), status, sourceType, afterCreatedAt, page.AfterID, page.Limit+1)
	} else {
		tasks, err = provisioningusecases.ListTasks(c.Request().Context(), d.adminDeps(), tenantID, c.Param("id"), status, sourceType, afterCreatedAt, page.AfterID, page.Limit+1)
	}
	if err != nil {
		return d.writeError(c, err)
	}
	tasks, hasPrevious, hasNext := support.TrimPage(tasks, page)
	if len(tasks) > 0 {
		first := tasks[0]
		last := tasks[len(tasks)-1]
		if err := support.SetPageLinks(c, d.PaginationCodec, d.Issuer, tenantID, provisioningTasksQueryHash(c),
			first.CreatedAt.UTC().Format(time.RFC3339Nano), first.ID,
			last.CreatedAt.UTC().Format(time.RFC3339Nano), last.ID, hasPrevious, hasNext); err != nil {
			return err
		}
	}
	return support.NoStoreJSON(c, http.StatusOK, map[string]any{"tasks": toTaskResponses(tasks)})
}

func (d Deps) handleGetTask(c *echo.Context) error {
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	task, err := provisioningusecases.GetTask(c.Request().Context(), d.adminDeps(), support.RequestTenantID(c), c.Param("id"), c.Param("task_id"))
	if err != nil {
		return d.writeError(c, err)
	}
	return support.NoStoreJSON(c, http.StatusOK, toTaskResponse(task))
}

func (d Deps) handleRetryTask(c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	task, err := provisioningusecases.RetryTask(c.Request().Context(), d.adminDeps(), support.RequestTenantID(c), c.Param("id"), c.Param("task_id"))
	if err != nil {
		return d.writeError(c, err)
	}
	return support.NoStoreJSON(c, http.StatusOK, toTaskResponse(task))
}

func (d Deps) handleListTenantConnections(c *echo.Context) error {
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	connections, err := provisioningusecases.ListTenantConnections(c.Request().Context(), d.adminDeps(), support.RequestTenantID(c))
	if err != nil {
		return d.writeError(c, err)
	}
	return support.NoStoreJSON(c, http.StatusOK, map[string]any{"connections": toConnectionResponses(connections)})
}
