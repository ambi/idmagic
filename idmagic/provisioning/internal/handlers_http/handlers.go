package handlers_http

import (
	"time"

	provisioningdomain "github.com/ambi/idmagic/idmagic/provisioning/internal/domain"
	provisioningusecases "github.com/ambi/idmagic/idmagic/provisioning/internal/usecases"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	contract "github.com/ambi/idmagic/idmagic/shared/http/contract_http"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"

	"github.com/labstack/echo/v5"
)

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
	r := contract.RegisterProvisioningConnection{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	var req registerConnectionRequest
	if err := support.DecodeJSON(c.Request(), &req); err != nil {
		return r.Status400(c, problemInvalidJSONBody)
	}
	conn, err := provisioningusecases.RegisterConnection(c.Request().Context(), d.adminDeps(), provisioningusecases.RegisterConnectionInput{
		TenantID: support.RequestTenantID(c), ApplicationID: c.Param("id"),
		BaseURL: req.BaseURL, Credential: req.Credential.toDomain(), Now: clock.Now(),
	})
	if body, ok := applicationMissing(err); ok {
		return r.Status404(c, body)
	}
	if body, ok := invalidProvisioningRequest(err); ok {
		return r.Status400(c, body)
	}
	if body, ok := provisioningConflict(err); ok {
		return r.Status409(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status201(c, contract.JSON(toConnectionResponse(conn)))
}

func (d Deps) handleGetConnection(c *echo.Context) error {
	r := contract.GetProvisioningConnection{}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	conn, err := provisioningusecases.GetConnection(c.Request().Context(), d.adminDeps(), support.RequestTenantID(c), c.Param("id"))
	if body, ok := provisioningMissing(err); ok {
		return r.Status404(c, body)
	}
	if err != nil {
		return err
	}
	if conn == nil {
		return r.Status404(c, contract.Problem("provisioning_not_found", "The connection was not found."))
	}
	return r.Status200(c, contract.JSON(toConnectionResponse(conn)))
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
	r := contract.UpdateProvisioningConnection{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	var req updateConnectionRequest
	if err := support.DecodeJSON(c.Request(), &req); err != nil {
		return r.Status400(c, problemInvalidJSONBody)
	}
	in := provisioningusecases.UpdateConnectionInput{
		TenantID: support.RequestTenantID(c), ApplicationID: c.Param("id"),
		BaseURL: req.BaseURL, Status: req.Status, FeatureFlags: req.FeatureFlags, Scope: req.Scope,
		GroupPush: req.GroupPush, AttributeMappings: req.AttributeMappings, Matching: req.Matching,
		DeprovisionPolicy: req.DeprovisionPolicy, RateLimitPerMinute: req.RateLimitPerMinute,
		MaxAttempts: req.MaxAttempts, NotificationEmail: req.NotificationEmail,
		QuarantineAfterConsecutiveFailure: req.QuarantineAfterConsecutiveFailure, Now: clock.Now(),
	}
	if req.Credential != nil {
		cred := req.Credential.toDomain()
		in.Credential = &cred
	}
	conn, err := provisioningusecases.UpdateConnection(c.Request().Context(), d.adminDeps(), in)
	if body, ok := invalidProvisioningRequest(err); ok {
		return r.Status400(c, body)
	}
	if body, ok := provisioningMissing(err); ok {
		return r.Status404(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(toConnectionResponse(conn)))
}

func (d Deps) handleDeleteConnection(c *echo.Context) error {
	r := contract.DeleteProvisioningConnection{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	err := provisioningusecases.DeleteConnection(c.Request().Context(), d.adminDeps(), support.RequestTenantID(c), c.Param("id"), clock.Now())
	if body, ok := provisioningMissing(err); ok {
		return r.Status404(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status204(c, contract.NoContent())
}

func (d Deps) handleTestConnection(c *echo.Context) error {
	r := contract.TestProvisioningConnection{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	result, err := provisioningusecases.TestConnection(c.Request().Context(), d.adminDeps(), support.RequestTenantID(c), c.Param("id"), clock.Now())
	if body, ok := provisioningMissing(err); ok {
		return r.Status404(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(toTestConnectionResponse(result)))
}

type onDemandRequest struct {
	SubjectType provisioningdomain.ProvisioningSourceType `json:"subject_type"`
	SubjectID   string                                    `json:"subject_id"`
}

func (d Deps) handleProvisionOnDemand(c *echo.Context) error {
	r := contract.ProvisionOnDemand{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	var req onDemandRequest
	if err := support.DecodeJSON(c.Request(), &req); err != nil {
		return r.Status400(c, problemInvalidJSONBody)
	}
	task, err := provisioningusecases.ProvisionOnDemand(c.Request().Context(), d.adminDeps(), support.RequestTenantID(c), c.Param("id"), req.SubjectType, req.SubjectID, clock.Now())
	if body, ok := invalidProvisioningRequest(err); ok {
		return r.Status400(c, body)
	}
	if body, ok := provisioningMissing(err); ok {
		return r.Status404(c, body)
	}
	if body, ok := provisioningConflict(err); ok {
		return r.Status409(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status201(c, contract.JSON(toTaskResponse(task)))
}

func (d Deps) handleStartFullResync(c *echo.Context) error {
	r := contract.StartFullResync{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	enqueued, err := provisioningusecases.StartFullResync(c.Request().Context(), d.adminDeps(), support.RequestTenantID(c), c.Param("id"), clock.Now())
	if body, ok := provisioningMissing(err); ok {
		return r.Status404(c, body)
	}
	if body, ok := provisioningConflict(err); ok {
		return r.Status409(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(map[string]int{"enqueued_count": enqueued}))
}

func (d Deps) handleResumeConnection(c *echo.Context) error {
	r := contract.ResumeProvisioningConnection{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	conn, err := provisioningusecases.ResumeConnection(c.Request().Context(), d.adminDeps(), support.RequestTenantID(c), c.Param("id"), clock.Now())
	if body, ok := invalidProvisioningRequest(err); ok {
		return r.Status400(c, body)
	}
	if body, ok := provisioningMissing(err); ok {
		return r.Status404(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(toConnectionResponse(conn)))
}

const (
	listProvisioningTasksQuery        = "ListProvisioningTasks"
	listProvisioningTasksDefaultLimit = support.DefaultPageLimit
	listProvisioningTasksMaxLimit     = support.MaxPageLimit
)

// provisioningTasksQueryHash fingerprints every filter/sort query param
// (everything except cursor/limit, which are pagination controls, not filter
// identity) so a cursor issued for one filter combination (e.g. status) is
// rejected if the caller changes it before following it.
func provisioningTasksQueryHash(c *echo.Context) string {
	q := c.Request().URL.Query()
	q.Del("cursor")
	q.Del("limit")
	return q.Encode()
}

func (d Deps) handleListProvisioningTasks(c *echo.Context) error {
	r := contract.ListProvisioningTasks{}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	var status *provisioningdomain.ProvisioningTaskStatus
	if raw := c.QueryParam("status"); raw != "" {
		s := provisioningdomain.ProvisioningTaskStatus(raw)
		if !s.Valid() {
			return r.Status400(c, contract.Problem("invalid_request", "status is invalid"))
		}
		status = &s
	}
	var sourceType *provisioningdomain.ProvisioningSourceType
	if raw := c.QueryParam("source_type"); raw != "" {
		s := provisioningdomain.ProvisioningSourceType(raw)
		if !s.Valid() {
			return r.Status400(c, contract.Problem("invalid_request", "source_type is invalid"))
		}
		sourceType = &s
	}
	tenantID := support.RequestTenantID(c)
	page, err := support.ParsePageRequest(c, d.PaginationCodec, tenantID, provisioningTasksQueryHash(c), listProvisioningTasksDefaultLimit, listProvisioningTasksMaxLimit)
	if err != nil {
		return r.Status400(c, contract.Problem("invalid_request", err.Error()))
	}
	afterCreatedAt := time.Time{}
	if page.AfterPrimary != "" {
		afterCreatedAt, err = time.Parse(time.RFC3339Nano, page.AfterPrimary)
		if err != nil {
			return r.Status400(c, contract.Problem("invalid_request", "cursor is invalid, expired, or does not match this tenant/query."))
		}
	}
	var tasks []*provisioningdomain.ProvisioningTask
	if page.Direction == support.PageBackward {
		tasks, err = provisioningusecases.ListTasksBefore(c.Request().Context(), d.adminDeps(), tenantID, c.Param("id"), status, sourceType, afterCreatedAt, page.AfterID, page.Limit+1)
	} else {
		tasks, err = provisioningusecases.ListTasks(c.Request().Context(), d.adminDeps(), tenantID, c.Param("id"), status, sourceType, afterCreatedAt, page.AfterID, page.Limit+1)
	}
	if err != nil {
		return err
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
	return r.Status200(c, contract.JSON(map[string]any{"tasks": toTaskResponses(tasks)}))
}

func (d Deps) handleGetTask(c *echo.Context) error {
	r := contract.GetProvisioningTask{}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	task, err := provisioningusecases.GetTask(c.Request().Context(), d.adminDeps(), support.RequestTenantID(c), c.Param("id"), c.Param("task_id"))
	if body, ok := provisioningMissing(err); ok {
		return r.Status404(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(toTaskResponse(task)))
}

func (d Deps) handleRetryTask(c *echo.Context) error {
	r := contract.RetryProvisioningTask{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	task, err := provisioningusecases.RetryTask(c.Request().Context(), d.adminDeps(), support.RequestTenantID(c), c.Param("id"), c.Param("task_id"))
	if body, ok := provisioningMissing(err); ok {
		return r.Status404(c, body)
	}
	if body, ok := provisioningConflict(err); ok {
		return r.Status409(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(toTaskResponse(task)))
}

func (d Deps) handleListTenantConnections(c *echo.Context) error {
	r := contract.ListTenantProvisioningConnections{}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	connections, err := provisioningusecases.ListTenantConnections(c.Request().Context(), d.adminDeps(), support.RequestTenantID(c))
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(map[string]any{"connections": toConnectionResponses(connections)}))
}
