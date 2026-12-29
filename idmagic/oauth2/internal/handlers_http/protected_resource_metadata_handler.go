// /.well-known/oauth-protected-resource (RFC 9728 Protected Resource Metadata)
package handlers_http

import (
	"net/http"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	tokenusecases "github.com/ambi/idmagic/idmagic/oauth2/internal/token/usecases"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"

	"github.com/labstack/echo/v5"
)

func (d Deps) handleProtectedResourceMetadata(c *echo.Context) error {
	resource := c.QueryParam("resource")
	tenantID := support.RequestTenantID(c)
	issuer := support.RequestIssuer(c, d.Issuer)
	var meta *tokenusecases.ProtectedResourceMetadata
	if resource == "" {
		meta = tokenusecases.BuiltinProtectedResourceMetadata(d.BuiltinResource, issuer)
	} else {
		var err error
		meta, err = tokenusecases.BuildProtectedResourceMetadata(
			c.Request().Context(), d.McpResourceServerRepo, tenantID, resource, issuer,
		)
		if err != nil {
			return writeOAuthRequestError(c, err)
		}
	}
	if d.Emit != nil {
		eventResource := resource
		if eventResource == "" {
			eventResource = meta.Resource
		}
		d.Emit(&oauthdomain.ProtectedResourceMetadataServed{At: clock.Now(), TenantID: tenantID, Resource: eventResource})
	}
	return c.JSON(http.StatusOK, meta)
}
