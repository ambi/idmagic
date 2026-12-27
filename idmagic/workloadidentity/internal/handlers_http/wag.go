package handlers_http

import (
	"errors"

	contract "github.com/ambi/idmagic/idmagic/shared/http/contract_http"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	workloaddomain "github.com/ambi/idmagic/idmagic/workloadidentity/domain"
	workloadusecases "github.com/ambi/idmagic/idmagic/workloadidentity/internal/usecases"
	"github.com/labstack/echo/v5"
)

func registerWAGRoutes(g *echo.Group, d Deps) {
	g.GET("/api/admin/v1/workload-identity/wag-settings", d.handleGetWAGSettings)
	g.PUT("/api/admin/v1/workload-identity/wag-settings", d.handlePutWAGSettings)
	g.GET("/api/admin/v1/workload-identity/wag-providers", d.handleListWAGProviders)
	g.POST("/api/admin/v1/workload-identity/wag-providers", d.handleCreateWAGProvider)
	g.GET("/api/admin/v1/workload-identity/wag-providers/:provider_id", d.handleGetWAGProvider)
	g.PATCH("/api/admin/v1/workload-identity/wag-providers/:provider_id", d.handleUpdateWAGProvider)
	g.GET("/api/admin/v1/workload-identity/wag-agent-links", d.handleListWAGAgentLinks)
	g.POST("/api/admin/v1/workload-identity/wag-agent-links", d.handleCreateWAGAgentLink)
	g.PATCH("/api/admin/v1/workload-identity/wag-agent-links/:link_id", d.handleUpdateWAGAgentLink)
	g.DELETE("/api/admin/v1/workload-identity/wag-agent-links/:link_id", d.handleDeleteWAGAgentLink)
}

type wagSettingsResponse struct {
	Enabled bool `json:"enabled"`
}

type wagSettingsRequest struct {
	Enabled *bool `json:"enabled"`
}

type wagProviderCreateRequest struct {
	Name            string                            `json:"name"`
	Issuer          string                            `json:"issuer"`
	Profile         workloaddomain.WAGProviderProfile `json:"profile"`
	IssuerPartition *workloaddomain.WAGClaimMatch     `json:"issuer_partition"`
	AudienceTenant  string                            `json:"audience_tenant"`
	JWKS            map[string]any                    `json:"jwks"`
	JWKSURI         *string                           `json:"jwks_uri"`
	DiscoverJWKS    *bool                             `json:"discover_jwks"`
	IdentityClaim   string                            `json:"identity_claim"`
}

type wagProviderUpdateRequest struct {
	Name         *string        `json:"name"`
	JWKS         map[string]any `json:"jwks"`
	JWKSURI      *string        `json:"jwks_uri"`
	DiscoverJWKS *bool          `json:"discover_jwks"`
	Enabled      *bool          `json:"enabled"`
}

type wagProviderResponse struct {
	ID              string                            `json:"id"`
	Name            string                            `json:"name"`
	Issuer          string                            `json:"issuer"`
	Profile         workloaddomain.WAGProviderProfile `json:"profile"`
	JWKSURI         string                            `json:"jwks_uri,omitempty"`
	IssuerPartition *workloaddomain.WAGClaimMatch     `json:"issuer_partition,omitempty"`
	AudienceTenant  string                            `json:"audience_tenant,omitempty"`
	IdentityClaim   string                            `json:"identity_claim"`
	Enabled         bool                              `json:"enabled"`
}

type wagProvidersResponse struct {
	Providers []wagProviderResponse `json:"providers"`
}

func toWAGProviderResponse(p workloaddomain.WAGProvider) wagProviderResponse {
	return wagProviderResponse{
		ID: p.ID, Name: p.Name, Issuer: p.Issuer, Profile: p.Profile, JWKSURI: p.JWKSURI,
		IssuerPartition: p.IssuerPartition, AudienceTenant: p.AudienceTenant, IdentityClaim: p.IdentityClaim, Enabled: p.Enabled,
	}
}

func (d Deps) handleGetWAGSettings(c *echo.Context) error {
	r := contract.GetWagSettings{}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	settings, err := d.WAG.Store.Settings(c.Request().Context(), support.RequestTenantID(c))
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(wagSettingsResponse{Enabled: settings.Enabled}))
}

func (d Deps) handlePutWAGSettings(c *echo.Context) error {
	r := contract.PutWagSettings{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	var request wagSettingsRequest
	if err := support.DecodeJSON(c.Request(), &request); err != nil || request.Enabled == nil {
		return r.Status400(c, problemInvalidJSONBody)
	}
	settings, err := d.WAG.Store.SetEnabled(c.Request().Context(), support.RequestTenantID(c), *request.Enabled)
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(wagSettingsResponse{Enabled: settings.Enabled}))
}

func (d Deps) handleListWAGProviders(c *echo.Context) error {
	r := contract.ListWagProviders{}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	providers, err := d.WAG.Store.List(c.Request().Context(), support.RequestTenantID(c))
	if err != nil {
		return err
	}
	out := make([]wagProviderResponse, len(providers))
	for i, p := range providers {
		out[i] = toWAGProviderResponse(p)
	}
	return r.Status200(c, contract.JSON(wagProvidersResponse{Providers: out}))
}

func (d Deps) handleGetWAGProvider(c *echo.Context) error {
	r := contract.GetWagProvider{}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	provider, err := d.WAG.Store.Find(c.Request().Context(), support.RequestTenantID(c), c.Param("provider_id"))
	if err != nil {
		return err
	}
	if provider == nil {
		return r.Status404(c, wagProviderNotFound())
	}
	return r.Status200(c, contract.JSON(toWAGProviderResponse(*provider)))
}

func (d Deps) handleCreateWAGProvider(c *echo.Context) error {
	r := contract.CreateWagProvider{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	var request wagProviderCreateRequest
	if err := support.DecodeJSON(c.Request(), &request); err != nil {
		return r.Status400(c, problemInvalidJSONBody)
	}
	provider, err := d.WAG.CreateProvider(c.Request().Context(), workloaddomain.WAGProvider{
		TenantID: support.RequestTenantID(c), Name: request.Name, Issuer: request.Issuer, Profile: request.Profile,
		IssuerPartition: request.IssuerPartition, AudienceTenant: request.AudienceTenant, IdentityClaim: request.IdentityClaim,
	}, workloadusecases.WAGKeySource{JWKS: request.JWKS, JWKSURI: request.JWKSURI, Discover: request.DiscoverJWKS})
	if errors.Is(err, workloaddomain.ErrInvalidWAGProvider) || errors.Is(err, workloaddomain.ErrWAGProviderOverlap) {
		return r.Status400(c, wagInvalidProvider())
	}
	if err != nil {
		return err
	}
	return r.Status201(c, contract.JSON(toWAGProviderResponse(*provider)))
}

func (d Deps) handleUpdateWAGProvider(c *echo.Context) error {
	r := contract.UpdateWagProvider{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	var request wagProviderUpdateRequest
	if err := support.DecodeJSON(c.Request(), &request); err != nil {
		return r.Status400(c, problemInvalidJSONBody)
	}
	provider, err := d.WAG.UpdateProvider(c.Request().Context(), support.RequestTenantID(c), c.Param("provider_id"), workloadusecases.WAGProviderUpdate{
		Name: request.Name, Enabled: request.Enabled,
		Keys: workloadusecases.WAGKeySource{JWKS: request.JWKS, JWKSURI: request.JWKSURI, Discover: request.DiscoverJWKS},
	})
	if errors.Is(err, workloaddomain.ErrInvalidWAGProvider) || errors.Is(err, workloaddomain.ErrWAGProviderChanged) {
		return r.Status400(c, wagInvalidProvider())
	}
	if err != nil {
		return err
	}
	if provider == nil {
		return r.Status404(c, wagProviderNotFound())
	}
	return r.Status200(c, contract.JSON(toWAGProviderResponse(*provider)))
}

func wagInvalidProvider() contract.Body {
	return contract.Problem("invalid_request", "The WAG provider configuration is invalid or conflicts with the current configuration.")
}

func wagProviderNotFound() contract.Body {
	return contract.Problem("wag_provider_not_found", "The WAG provider is unavailable in this tenant.")
}
