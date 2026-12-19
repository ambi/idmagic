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

// scopeHints はスコープごとの権限の影響を同意や承認の画面へ返す外部形で得る。段階のスコープは登録を読まず、
// 段階が許す変更度と、個人データの扱いが不明であること（personal_data が null）を返す (REQ-OAUTH2-098)。
func (d Deps) scopeHints(c *echo.Context, resource string) map[string]*permissionImpactResponse {
	out := map[string]*permissionImpactResponse{}
	if d.McpResourceServerRepo != nil {
		if servers, err := d.McpResourceServerRepo.ListAll(c.Request().Context(), support.RequestTenantID(c)); err == nil {
			out = toPermissionImpactResponses(oauthdomain.ScopeHints(servers, resource))
		}
	}
	for _, tier := range spec.McpTierScopes {
		out[tier] = &permissionImpactResponse{Changes: spec.McpTierChanges(tier)}
	}
	return out
}

// detailImpacts は authorization_details の型ごとの権限の影響を外部形で得る。
func (d Deps) detailImpacts(c *echo.Context, details []spec.AuthorizationDetail) map[string]*permissionImpactResponse {
	// 組み込みの承認の明細の種類は影響度を持たない。承認の対象のツールの変更度は Gateway の申告として別に返す
	// (REQ-OAUTH2-098)。
	out := map[string]*permissionImpactResponse{}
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
