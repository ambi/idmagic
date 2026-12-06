package handlers_http

import (
	"errors"
	"net/http"
	"time"

	"github.com/labstack/echo/v5"

	apitokendomain "github.com/ambi/idmagic/backend/apitoken/domain"
	apitokenusecases "github.com/ambi/idmagic/backend/apitoken/internal/usecases"
	contract "github.com/ambi/idmagic/backend/shared/http/contract_http"
	support "github.com/ambi/idmagic/backend/shared/http/support_http"
)

type Deps struct {
	support.Deps
	*support.Authenticator
	Service          *apitokenusecases.Service
	PersonalIdentity PersonalTokenIdentity
}

// PersonalTokenIdentity は、機微な account スコープを発行する前の本人再認証を所有者へ委ねる。
type PersonalTokenIdentity interface {
	RequireStepUpSub(c *echo.Context) (string, error)
	// RefuseStepUpSub は、RequireStepUpSub が返した未認証と再認証の不足を、操作が宣言した拒否で書く。
	// ほかのエラーはそのまま返す。
	RefuseStepUpSub(c *echo.Context, err error, r contract.Refusals) error
}

type issueRequest struct {
	Description string   `json:"description"`
	Scopes      []string `json:"scopes"`
	ExpiryDays  int      `json:"expiry_days"`
	DPoPJKT     string   `json:"dpop_jkt,omitempty"`
}

type metadataResponse struct {
	ID          string     `json:"id"`
	JTI         string     `json:"jti"`
	UserID      string     `json:"user_id"`
	ClientID    string     `json:"client_id"`
	Description string     `json:"description"`
	Scopes      []string   `json:"scopes"`
	Audience    string     `json:"audience"`
	DPoPJKT     string     `json:"dpop_jkt,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	ExpiresAt   *time.Time `json:"expires_at,omitempty"`
	RevokedAt   *time.Time `json:"revoked_at,omitempty"`
}

func metadataJSON(metadata apitokendomain.Metadata) metadataResponse {
	return metadataResponse{
		ID: metadata.ID, JTI: metadata.JTI, UserID: metadata.UserID, ClientID: metadata.ClientID,
		Description: metadata.Description, Scopes: metadata.Scopes.Strings(), Audience: metadata.Audience,
		DPoPJKT: metadata.DPoPJKT, CreatedAt: metadata.CreatedAt, ExpiresAt: metadata.ExpiresAt,
		RevokedAt: metadata.RevokedAt,
	}
}

func RegisterRoutes(group *echo.Group, deps Deps) {
	handler := handler{deps: deps}
	group.GET("/api/admin/v1/api-tokens", handler.list)
	group.POST("/api/admin/v1/api-tokens", handler.issue)
	group.DELETE("/api/admin/v1/api-tokens/:id", handler.revoke)
	group.GET("/api/account/v1/api-tokens", handler.listPersonal)
	group.POST("/api/account/v1/api-tokens", handler.issuePersonal)
	group.DELETE("/api/account/v1/api-tokens/:id", handler.revokePersonal)
}

type handler struct{ deps Deps }

// requireAdministrator は発行、一覧、失効を admin と system_admin の双方に開く。
func (h handler) requireAdministrator(c *echo.Context) error {
	if _, err := h.deps.RequireAdministrator(c); err != nil {
		return h.deps.WriteAdminAccessError(c, err)
	}
	return nil
}

func (h handler) list(c *echo.Context) error {
	if err := h.requireAdministrator(c); err != nil {
		return err
	}
	metadata, err := h.deps.Service.List(c.Request().Context(), support.RequestTenantID(c))
	if err != nil {
		return err
	}
	result := make([]metadataResponse, len(metadata))
	for i, item := range metadata {
		result[i] = metadataJSON(item)
	}
	return support.NoStoreJSON(c, http.StatusOK, map[string]any{"tokens": result})
}

func (h handler) issue(c *echo.Context) error {
	if err := h.deps.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := h.deps.RequireAdministrator(c)
	if err != nil {
		return h.deps.WriteAdminAccessError(c, err)
	}
	return support.WithIdempotency(c, h.deps.Deps, actor.ID, func(c *echo.Context) error {
		var request issueRequest
		if err := support.DecodeJSON(c.Request(), &request); err != nil {
			return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "invalid API token request")
		}
		literal, metadata, err := h.deps.Service.Issue(
			c.Request().Context(), support.RequestTenantID(c), actor.ID, request.Description, request.Scopes, request.ExpiryDays, request.DPoPJKT,
		)
		if errors.Is(err, apitokenusecases.ErrInvalidRequest) {
			return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", err.Error())
		}
		if err != nil {
			return err
		}
		return support.NoStoreJSON(c, http.StatusCreated, map[string]any{
			"token": literal,
			"meta":  metadataJSON(metadata),
		})
	})
}

func (h handler) revoke(c *echo.Context) error {
	if err := h.deps.VerifyBrowserRequest(c); err != nil {
		return err
	}
	if err := h.requireAdministrator(c); err != nil {
		return err
	}
	if err := h.deps.Service.Revoke(c.Request().Context(), support.RequestTenantID(c), c.Param("id")); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}
