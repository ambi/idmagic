// Package http: identity management モジュールの HTTP アダプタ。
//
// Deps の定義・route 登録の集約点。ユーザー・グループ・エージェントそれぞれの
// ハンドラ実装は user/handlers_http・group/handlers_http・agent/handlers_http に
// feature 垂直スライスとして分割されている。ハンドラは
// Deps のメソッドではなくフリー関数 (func HandleX(d Deps, c *echo.Context) error)
// として実装されており、Deps 型自体の分割（cross-feature port の重複）を避けている。
package handlers_http

import (
	"slices"

	agenthttp "github.com/ambi/idmagic/backend/idmanagement/internal/agent/handlers_http"
	httpdeps "github.com/ambi/idmagic/backend/idmanagement/internal/deps_http"
	grouphttp "github.com/ambi/idmagic/backend/idmanagement/internal/group/handlers_http"
	userhttp "github.com/ambi/idmagic/backend/idmanagement/internal/user/handlers_http"
	support "github.com/ambi/idmagic/backend/shared/http/support_http"

	"github.com/labstack/echo/v5"
)

// Deps は identity management HTTP ハンドラが必要とする依存。実体は httpdeps.Deps
// (型 alias)。外部呼び出し元は従来どおり idmhttp.Deps{...} をフラットな field で
// 構築できる。
type Deps = httpdeps.Deps

func RegisterRoutes(g *echo.Group, d Deps) {
	g.GET("/api/admin/v1/tenant/user-attribute-schema", func(c *echo.Context) error { return handleGetUserAttributeSchema(d, c) })
	g.PUT("/api/admin/v1/tenant/user-attribute-schema", func(c *echo.Context) error { return handleUpdateUserAttributeSchema(d, c) })
	g.GET("/api/admin/v1/tenant/group-attribute-schema", func(c *echo.Context) error { return handleGetGroupAttributeSchema(d, c) })
	g.PUT("/api/admin/v1/tenant/group-attribute-schema", func(c *echo.Context) error { return handleUpdateGroupAttributeSchema(d, c) })
	g.GET("/api/account/v1/summary", func(c *echo.Context) error { return userhttp.HandleGetAccountSummary(d, c) })
	g.GET("/api/account/v1/profile", func(c *echo.Context) error { return userhttp.HandleGetAccountProfile(d, c) })
	g.PATCH("/api/account/v1/profile", func(c *echo.Context) error { return userhttp.HandleUpdateAccountProfile(d, c) })
	g.POST("/api/account/v1/email/change-request", func(c *echo.Context) error { return userhttp.HandleRequestEmailChange(d, c) })
	g.GET("/api/account/v1/email/verify-context", func(c *echo.Context) error { return userhttp.HandleEmailVerifyContext(d, c) })
	g.POST("/api/account/v1/email/verify", func(c *echo.Context) error { return userhttp.HandleConfirmEmailChange(d, c) })
	g.GET("/api/account/v1/data-export", func(c *echo.Context) error { return userhttp.HandleExportAccountData(d, c) })
	g.GET("/api/admin/v1/users", func(c *echo.Context) error { return userhttp.HandleListAdminUsers(d, c) })
	g.GET("/api/admin/v1/users/:sub", func(c *echo.Context) error { return userhttp.HandleGetAdminUser(d, c) })
	g.POST("/api/admin/v1/users", func(c *echo.Context) error { return userhttp.HandleCreateAdminUser(d, c) })
	g.POST("/api/admin/v1/users/imports", func(c *echo.Context) error { return userhttp.HandleImportAdminUsers(d, c) })
	g.POST("/api/admin/v1/users/imports/:preview_job_id/apply", func(c *echo.Context) error { return userhttp.HandleApplyAdminUserImport(d, c) })
	g.GET("/api/admin/v1/users/imports/:job_id", func(c *echo.Context) error { return userhttp.HandleGetAdminUserImport(d, c) })
	g.POST("/api/admin/v1/users/exports", func(c *echo.Context) error { return HandleStartUserExport(d, c) })
	g.GET("/api/admin/v1/users/exports", func(c *echo.Context) error { return HandleListUserExports(d, c) })
	g.GET("/api/admin/v1/users/exports/:export_id", func(c *echo.Context) error { return HandleGetUserExport(d, c) })
	g.GET("/api/admin/v1/users/exports/:export_id/file", func(c *echo.Context) error { return HandleDownloadUserExportFile(d, c) })
	g.POST("/api/admin/v1/users/exports/:export_id/cancel", func(c *echo.Context) error { return HandleCancelUserExport(d, c) })
	g.POST("/api/admin/v1/groups/imports", func(c *echo.Context) error { return grouphttp.HandleImportAdminGroups(d, c) })
	g.POST("/api/admin/v1/groups/imports/:preview_job_id/apply", func(c *echo.Context) error { return grouphttp.HandleApplyAdminGroupImport(d, c) })
	g.GET("/api/admin/v1/groups/imports/:job_id", func(c *echo.Context) error { return grouphttp.HandleGetAdminGroupImport(d, c) })
	g.POST("/api/admin/v1/groups/exports", func(c *echo.Context) error { return HandleStartGroupExport(d, c) })
	g.GET("/api/admin/v1/groups/exports", func(c *echo.Context) error { return HandleListGroupExports(d, c) })
	g.GET("/api/admin/v1/groups/exports/:export_id", func(c *echo.Context) error { return HandleGetGroupExport(d, c) })
	g.GET("/api/admin/v1/groups/exports/:export_id/file", func(c *echo.Context) error { return HandleDownloadGroupExportFile(d, c) })
	g.POST("/api/admin/v1/groups/exports/:export_id/cancel", func(c *echo.Context) error { return HandleCancelGroupExport(d, c) })
	g.POST("/api/admin/v1/groups/:group_id/members/imports", func(c *echo.Context) error { return grouphttp.HandleImportAdminGroupMembers(d, c) })
	g.POST("/api/admin/v1/groups/:group_id/members/imports/:preview_job_id/apply", func(c *echo.Context) error {
		return grouphttp.HandleApplyAdminGroupMemberImport(d, c)
	})
	g.GET("/api/admin/v1/groups/:group_id/members/imports/:job_id", func(c *echo.Context) error { return grouphttp.HandleGetAdminGroupMemberImport(d, c) })
	g.POST("/api/admin/v1/groups/:group_id/members/exports", func(c *echo.Context) error { return HandleStartGroupMemberExport(d, c) })
	g.GET("/api/admin/v1/groups/:group_id/members/exports", func(c *echo.Context) error { return HandleListGroupMemberExports(d, c) })
	g.GET("/api/admin/v1/groups/:group_id/members/exports/:export_id", func(c *echo.Context) error { return HandleGetGroupMemberExport(d, c) })
	g.GET("/api/admin/v1/groups/:group_id/members/exports/:export_id/file", func(c *echo.Context) error { return HandleDownloadGroupMemberExportFile(d, c) })
	g.POST("/api/admin/v1/groups/:group_id/members/exports/:export_id/cancel", func(c *echo.Context) error { return HandleCancelGroupMemberExport(d, c) })
	g.PATCH("/api/admin/v1/users/:sub", func(c *echo.Context) error { return userhttp.HandleUpdateAdminUser(d, c) })
	g.POST("/api/admin/v1/users/:sub/disable", func(c *echo.Context) error { return userhttp.HandleDisableAdminUser(d, c) })
	g.POST("/api/admin/v1/users/:sub/enable", func(c *echo.Context) error { return userhttp.HandleEnableAdminUser(d, c) })
	g.DELETE("/api/admin/v1/users/:sub", func(c *echo.Context) error { return userhttp.HandleDeleteAdminUser(d, c) })
	g.POST("/api/admin/v1/users/:sub/restore", func(c *echo.Context) error { return userhttp.HandleRestoreAdminUser(d, c) })
	g.POST("/api/admin/v1/users/:sub/required-actions", func(c *echo.Context) error { return userhttp.HandleSetUserRequiredAction(d, c) })
	g.DELETE("/api/admin/v1/users/:sub/required-actions/:action", func(c *echo.Context) error { return userhttp.HandleClearUserRequiredAction(d, c) })
	g.GET("/api/admin/v1/users/:sub/groups", func(c *echo.Context) error { return grouphttp.HandleListUserGroups(d, c) })
	g.GET("/api/admin/v1/roles", func(c *echo.Context) error { return handleListRoleDefinitions(d, c) })
	g.POST("/api/admin/v1/roles", func(c *echo.Context) error { return handleCreateRoleDefinition(d, c) })
	g.PATCH("/api/admin/v1/roles/:role_id", func(c *echo.Context) error { return handleUpdateRoleDefinition(d, c) })
	g.DELETE("/api/admin/v1/roles/:role_id", func(c *echo.Context) error { return handleDeleteRoleDefinition(d, c) })
	g.GET("/api/admin/v1/groups", func(c *echo.Context) error { return grouphttp.HandleListGroups(d, c) })
	g.GET("/api/admin/v1/groups/:group_id", func(c *echo.Context) error { return grouphttp.HandleGetGroup(d, c) })
	g.POST("/api/admin/v1/groups", func(c *echo.Context) error { return grouphttp.HandleCreateGroup(d, c) })
	g.PATCH("/api/admin/v1/groups/:group_id", func(c *echo.Context) error { return grouphttp.HandleUpdateGroup(d, c) })
	g.PUT("/api/admin/v1/groups/:group_id/role-delegation", func(c *echo.Context) error { return grouphttp.HandleSetGroupRoleDelegation(d, c) })
	g.DELETE("/api/admin/v1/groups/:group_id", func(c *echo.Context) error { return grouphttp.HandleDeleteGroup(d, c) })
	g.PUT("/api/admin/v1/groups/:group_id/dynamic-rule", func(c *echo.Context) error { return grouphttp.HandleUpdateDynamicGroupRule(d, c) })
	g.POST("/api/admin/v1/groups/:group_id/dynamic-rule/preview", func(c *echo.Context) error { return grouphttp.HandlePreviewDynamicGroupRule(d, c) })
	g.POST("/api/admin/v1/groups/:group_id/dynamic-rule/enable", func(c *echo.Context) error { return grouphttp.HandleEnableDynamicGroupRule(d, c) })
	g.POST("/api/admin/v1/groups/:group_id/dynamic-rule/disable", func(c *echo.Context) error { return grouphttp.HandleDisableDynamicGroupRule(d, c) })
	g.POST("/api/admin/v1/groups/:group_id/members/:user_sub", func(c *echo.Context) error { return grouphttp.HandleAddGroupMember(d, c) })
	g.DELETE("/api/admin/v1/groups/:group_id/members/:user_sub", func(c *echo.Context) error { return grouphttp.HandleRemoveGroupMember(d, c) })
	g.POST("/api/admin/v1/groups/:group_id/agent-members/:agent_id", func(c *echo.Context) error { return grouphttp.HandleAddGroupAgentMember(d, c) })
	g.DELETE("/api/admin/v1/groups/:group_id/agent-members/:agent_id", func(c *echo.Context) error { return grouphttp.HandleRemoveGroupAgentMember(d, c) })
	g.GET("/api/admin/v1/agents", func(c *echo.Context) error { return agenthttp.HandleListAgents(d, c) })
	g.GET("/api/admin/v1/agent-inventory", func(c *echo.Context) error { return agenthttp.HandleListAgentInventory(d, c) })
	g.POST("/api/admin/v1/agent-observations/import", func(c *echo.Context) error { return agenthttp.HandleImportAgentObservations(d, c) })
	g.GET("/api/admin/v1/agent-observations", func(c *echo.Context) error { return agenthttp.HandleListAgentObservations(d, c) })
	g.POST("/api/admin/v1/agent-observations/:observation_id/confirm", func(c *echo.Context) error { return agenthttp.HandleConfirmAgentObservation(d, c) })
	g.POST("/api/admin/v1/agent-observations/:observation_id/exclude", func(c *echo.Context) error { return agenthttp.HandleExcludeAgentObservation(d, c) })
	g.POST("/api/admin/v1/agent-observations/:observation_id/reopen", func(c *echo.Context) error { return agenthttp.HandleReopenAgentObservation(d, c) })
	g.GET("/api/admin/v1/agents/:agent_id", func(c *echo.Context) error { return agenthttp.HandleGetAgent(d, c) })
	g.POST("/api/admin/v1/agents", func(c *echo.Context) error { return agenthttp.HandleRegisterAgent(d, c) })
	g.PATCH("/api/admin/v1/agents/:agent_id", func(c *echo.Context) error { return agenthttp.HandleUpdateAgent(d, c) })
	g.POST("/api/admin/v1/agents/:agent_id/disable", func(c *echo.Context) error { return agenthttp.HandleDisableAgent(d, c) })
	g.POST("/api/admin/v1/agents/:agent_id/enable", func(c *echo.Context) error { return agenthttp.HandleEnableAgent(d, c) })
	g.POST("/api/admin/v1/agents/:agent_id/kill", func(c *echo.Context) error { return agenthttp.HandleKillAgent(d, c) })
	g.DELETE("/api/admin/v1/agents/:agent_id", func(c *echo.Context) error { return agenthttp.HandleDeleteAgent(d, c) })
	g.POST("/api/admin/v1/agents/:agent_id/credentials", func(c *echo.Context) error { return agenthttp.HandleBindAgentCredential(d, c) })
	g.DELETE("/api/admin/v1/agents/:agent_id/credentials/:client_id", func(c *echo.Context) error { return agenthttp.HandleUnbindAgentCredential(d, c) })
}

// 属性スキーマは admin と system_admin の双方を受け、解決済みテナントとの一致を要求する。
func requireAttributeSchemaAdmin(d Deps, c *echo.Context) (*support.Principal, error) {
	actor, err := d.ResolveAdminActor(c)
	if err != nil {
		return nil, err
	}
	if actor.TenantID != support.RequestTenantID(c) ||
		(!slices.Contains(actor.Roles, "admin") && !slices.Contains(actor.Roles, "system_admin")) {
		return nil, support.ErrAdminAccessDenied
	}
	return actor, nil
}
