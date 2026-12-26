package handlers_http

import (
	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	support "github.com/ambi/idmagic/backend/shared/http/support_http"
	"github.com/labstack/echo/v5"
)

// scopeDescriptions は、resource の接続先に登録したスコープの説明を返す (REQ-OAUTH2-145)。resource がなければ、
// 同名のスコープを持つ別の接続先の説明を示さないよう、何も返さない。
func (d Deps) scopeDescriptions(c *echo.Context, resource string, scopes []string) (map[string]oauthdomain.ScopeDescription, error) {
	none := map[string]oauthdomain.ScopeDescription{}
	if d.McpResourceServerRepo == nil || resource == "" {
		return none, nil
	}
	server, err := d.McpResourceServerRepo.FindByResource(c.Request().Context(), support.RequestTenantID(c), resource)
	if err != nil || server == nil {
		return none, err
	}
	return server.ScopeDescriptionsFor(scopes), nil
}
