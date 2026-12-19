package handlers_http

import (
	"reflect"
	"time"

	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	support "github.com/ambi/idmagic/backend/shared/http/support_http"
	"github.com/ambi/idmagic/backend/shared/spec"
	"github.com/labstack/echo/v5"
)

func resourceImpact(server *oauthdomain.McpResourceServer) map[string]*oauthdomain.PermissionImpact {
	out := map[string]*oauthdomain.PermissionImpact{}
	if server == nil {
		return out
	}
	for scope, hint := range server.ScopeHints {
		if hint != nil {
			out["scope:"+scope] = hint.Clone()
		}
	}
	for _, rule := range server.AccessRules {
		if rule.Tool != nil && rule.Tool.Impact != nil {
			out["tool:"+rule.Tool.Name] = rule.Tool.Impact.Clone()
		}
	}
	return out
}

func (d Deps) emitPermissionImpact(c *echo.Context, actor, kind, id string, before, after map[string]*oauthdomain.PermissionImpact) {
	if before == nil {
		before = map[string]*oauthdomain.PermissionImpact{}
	}
	if after == nil {
		after = map[string]*oauthdomain.PermissionImpact{}
	}
	if d.Emit == nil || reflect.DeepEqual(before, after) {
		return
	}
	d.Emit(&oauthdomain.PermissionImpactChanged{At: time.Now().UTC(), TenantID: support.RequestTenantID(c), ActorUserID: actor, TargetKind: kind, TargetID: id, Before: before, After: after})
}

// scopeHints はスコープごとの権限の影響を同意や承認の画面へ返す外部形で得る。
func (d Deps) scopeHints(c *echo.Context, resource string) map[string]*permissionImpactResponse {
	if d.McpResourceServerRepo == nil {
		return map[string]*permissionImpactResponse{}
	}
	servers, err := d.McpResourceServerRepo.ListAll(c.Request().Context(), support.RequestTenantID(c))
	if err != nil {
		return map[string]*permissionImpactResponse{}
	}
	return toPermissionImpactResponses(oauthdomain.ScopeHints(servers, resource))
}

// detailImpacts は authorization_details の型ごとの権限の影響を外部形で得る。
func (d Deps) detailImpacts(c *echo.Context, details []spec.AuthorizationDetail) map[string]*permissionImpactResponse {
	out := map[string]*permissionImpactResponse{}
	if impact := d.approvedOperationImpact(c, details); impact != nil {
		out[spec.ApprovedOperationDetailType] = toPermissionImpactResponse(impact)
	}
	if d.AuthzDetailTypeRepo == nil {
		return out
	}
	for _, detail := range details {
		if detail.Type == spec.ApprovedOperationDetailType {
			continue
		}
		registered, err := d.AuthzDetailTypeRepo.FindByType(c.Request().Context(), support.RequestTenantID(c), detail.Type)
		if err == nil && registered != nil && registered.Impact != nil && registered.Impact.Validate() == nil {
			out[detail.Type] = toPermissionImpactResponse(registered.Impact)
		}
	}
	return out
}

// approvedOperationImpact は承認の明細が指す接続先の、同名の公開ツールの影響度をまとめる (REQ-OAUTH2-098)。
// 明細の組み込みの種類は影響度を持たないので、Agent が拒否の明細のまま依頼した承認でも、
// 管理者が公開ツールに申告した影響度を示す。一つでも解決できなければ未登録として nil を返す。
func (d Deps) approvedOperationImpact(c *echo.Context, details []spec.AuthorizationDetail) *oauthdomain.PermissionImpact {
	if d.McpResourceServerRepo == nil {
		return nil
	}
	var merged *oauthdomain.PermissionImpact
	for _, detail := range details {
		if detail.Type != spec.ApprovedOperationDetailType {
			continue
		}
		if detail.Identifier == "" || len(detail.Locations) == 0 {
			return nil
		}
		for _, location := range detail.Locations {
			server, err := d.McpResourceServerRepo.FindByResource(c.Request().Context(), support.RequestTenantID(c), location)
			if err != nil {
				return nil
			}
			impact := oauthdomain.PublishedToolImpact(server, detail.Identifier)
			if impact == nil {
				return nil
			}
			merged = oauthdomain.StrongerImpact(merged, impact)
		}
	}
	return merged
}
