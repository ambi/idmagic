// /.well-known/openid-configuration + /jwks
package handlers_http

import (
	"net/http"
	"sync"

	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"

	oauthusecases "github.com/ambi/idmagic/backend/oauth2/internal/usecases"
	support "github.com/ambi/idmagic/backend/shared/http/support_http"

	"github.com/labstack/echo/v5"
)

var discoveryCache sync.Map // tenantID -> map[string]any

func (d Deps) handleDiscovery(c *echo.Context) error {
	if d.Contract == nil {
		return writeOAuthServerError(c, oauthusecases.NewOAuthError("server_error", "runtime contract not loaded"))
	}
	tenantID := support.RequestTenantID(c)
	doc, err := d.Contract.BuildDiscoveryDocument(support.RequestIssuer(c, d.Issuer))
	if err != nil {
		return writeOAuthServerError(c, err)
	}
	// RFC 9396 — テナントで Enabled な authorization_details type を広告する。
	if d.AuthzDetailTypeRepo != nil {
		types, err := d.AuthzDetailTypeRepo.ListAll(c.Request().Context(), tenantID)
		if err != nil {
			// DBエラー時はメモリキャッシュからフォールバック
			if cachedDoc, ok := discoveryCache.Load(tenantID); ok {
				if docMap, ok := cachedDoc.(map[string]any); ok {
					return c.JSON(http.StatusOK, docMap)
				}
			}
			return writeOAuthServerError(c, err)
		}
		supported := make([]string, 0, len(types))
		for _, t := range types {
			if t.State == oauthdomain.DetailTypeEnabled {
				supported = append(supported, t.Type)
			}
		}
		if len(supported) > 0 {
			doc["authorization_details_types_supported"] = supported
		}
	}

	// 成功したのでキャッシュを更新
	discoveryCache.Store(tenantID, doc)
	return c.JSON(http.StatusOK, doc)
}
