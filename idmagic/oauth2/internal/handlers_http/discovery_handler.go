// /.well-known/openid-configuration + /jwks
package handlers_http

import (
	"net/http"
	"slices"
	"sync"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"

	oauthusecases "github.com/ambi/idmagic/idmagic/oauth2/internal/usecases"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"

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
	if d.WAGTrust != nil {
		enabled, err := d.WAGTrust.WAGEnabled(c.Request().Context(), tenantID)
		if err != nil {
			return writeOAuthServerError(c, err)
		}
		if enabled {
			profiles, _ := doc["authorization_grant_profiles_supported"].([]string)
			doc["authorization_grant_profiles_supported"] = append(slices.Clone(profiles), "urn:ietf:params:oauth:grant-profile:wag")
		}
	}
	// RFC 9396 — テナントで Enabled な authorization_details type を広告する。
	if d.AuthzDetailTypeRepo != nil {
		types, err := d.AuthzDetailTypeRepo.ListAll(c.Request().Context(), tenantID)
		if err != nil {
			// DBエラー時はメモリキャッシュからフォールバック
			if cachedDoc, ok := discoveryCache.Load(tenantID); ok {
				if docMap, ok := cachedDoc.(map[string]any); ok {
					if supported, exists := docMap["authorization_details_types_supported"]; exists {
						doc["authorization_details_types_supported"] = supported
					}
					return c.JSON(http.StatusOK, doc)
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
