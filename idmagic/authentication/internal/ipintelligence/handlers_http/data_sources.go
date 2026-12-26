// Package handlers_http は、IP の情報のデータの提供元を管理者へ返す。
package handlers_http

import (
	httpdeps "github.com/ambi/idmagic/idmagic/authentication/internal/deps_http"
	contract "github.com/ambi/idmagic/idmagic/shared/http/contract_http"

	"github.com/labstack/echo/v5"
)

type ipDataSourceResponse struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

type ipDataSourceListResponse struct {
	IPDataSources []ipDataSourceResponse `json:"ip_data_sources"`
}

// HandleListIPDataSources は、帰属を表示するデータの提供元を一覧する (REQ-AUTHENTICATION-058)。
func HandleListIPDataSources(d httpdeps.Deps, c *echo.Context) error {
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	body := ipDataSourceListResponse{IPDataSources: []ipDataSourceResponse{}}
	if d.IPIntelligence != nil {
		for _, source := range d.IPIntelligence.Sources() {
			body.IPDataSources = append(body.IPDataSources, ipDataSourceResponse{Name: source.Name, URL: source.URL})
		}
	}
	return contract.ListIPDataSources{}.Status200(c, contract.JSON(body))
}
