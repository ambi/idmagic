package server_http

import support "github.com/ambi/idmagic/backend/shared/http/support_http"

var declaredRouteClassRules = []routeClassRule{
	{path: "/health", exact: true, class: support.PriorityClass("infrastructure")},
	{path: "/livez", exact: true, class: support.PriorityClass("infrastructure")},
	{path: "/readyz", exact: true, class: support.PriorityClass("infrastructure")},
	{path: "/startupz", exact: true, class: support.PriorityClass("infrastructure")},
	{path: "/metrics", exact: true, class: support.PriorityClass("infrastructure")},
	{path: "/api/admin/v1/audit-events", exact: true, class: support.PriorityClass("management_bulk")},
	{path: "/api/admin/v1/audit-events/export", exact: false, class: support.PriorityClass("management_bulk")},
	{path: "/api/admin/v1/audit-events/exports", exact: false, class: support.PriorityClass("management_bulk")},
	{path: "/api/admin/v1/audit-events/search-options", exact: false, class: support.PriorityClass("management_bulk")},
	{path: "/api/admin/v1/system/audit-events", exact: true, class: support.PriorityClass("management_bulk")},
	{path: "/api/admin/v1/system/audit-events/export", exact: false, class: support.PriorityClass("management_bulk")},
	{path: "/api/admin/v1/system/audit-events/exports", exact: false, class: support.PriorityClass("management_bulk")},
	{path: "/api/admin/v1/authentication-event-buckets", exact: false, class: support.PriorityClass("management_bulk")},
	{path: "/api/admin/v1/users/exports", exact: false, class: support.PriorityClass("management_bulk")},
	{path: "/api/admin/v1/users/imports", exact: false, class: support.PriorityClass("management_bulk")},
	{path: "/api/admin/v1/groups/exports", exact: false, class: support.PriorityClass("management_bulk")},
	{path: "/api/admin/v1/groups/imports", exact: false, class: support.PriorityClass("management_bulk")},
	{path: "/api/admin/v1/groups/{}/members/exports", exact: false, class: support.PriorityClass("management_bulk")},
	{path: "/api/admin/v1/groups/{}/members/imports", exact: false, class: support.PriorityClass("management_bulk")},
	{path: "/api/admin/v1/groups/{}/dynamic-rule/preview", exact: false, class: support.PriorityClass("management_bulk")},
	{path: "/api/admin/v1/lifecycle-workflows/{}/dry-run", exact: false, class: support.PriorityClass("management_bulk")},
	{path: "/api/admin/v1/applications/{}/provisioning/full-resync", exact: false, class: support.PriorityClass("management_bulk")},
	{path: "/api/account/v1/data-export", exact: false, class: support.PriorityClass("management_bulk")},
	{path: "/authorize", exact: false, class: support.PriorityClass("interactive_auth")},
	{path: "/token", exact: false, class: support.PriorityClass("interactive_auth")},
	{path: "/introspect", exact: false, class: support.PriorityClass("interactive_auth")},
	{path: "/resource-access/evaluate", exact: false, class: support.PriorityClass("interactive_auth")},
	{path: "/resource-access/tools", exact: false, class: support.PriorityClass("interactive_auth")},
	{path: "/revoke", exact: false, class: support.PriorityClass("interactive_auth")},
	{path: "/userinfo", exact: false, class: support.PriorityClass("interactive_auth")},
	{path: "/par", exact: false, class: support.PriorityClass("interactive_auth")},
	{path: "/bc-authorize", exact: false, class: support.PriorityClass("interactive_auth")},
	{path: "/device_authorization", exact: false, class: support.PriorityClass("interactive_auth")},
	{path: "/end_session", exact: false, class: support.PriorityClass("interactive_auth")},
	{path: "/session/check", exact: false, class: support.PriorityClass("interactive_auth")},
	{path: "/.well-known", exact: false, class: support.PriorityClass("interactive_auth")},
	{path: "/jwks", exact: false, class: support.PriorityClass("interactive_auth")},
	{path: "/api/auth", exact: false, class: support.PriorityClass("interactive_auth")},
	{path: "/saml", exact: false, class: support.PriorityClass("interactive_auth")},
	{path: "/wsfed", exact: false, class: support.PriorityClass("interactive_auth")},
	{path: "/trust", exact: false, class: support.PriorityClass("interactive_auth")},
	{path: "/federationmetadata", exact: false, class: support.PriorityClass("interactive_auth")},
	{path: "/api/branding", exact: false, class: support.PriorityClass("interactive_auth")},
	{path: "/tenant-branding-assets", exact: false, class: support.PriorityClass("interactive_auth")},
	{path: "/api/account/v1/step-up", exact: false, class: support.PriorityClass("interactive_auth")},
	{path: "/register", exact: false, class: support.PriorityClass("management")},
	{path: "/api/admin/v1", exact: false, class: support.PriorityClass("management")},
	{path: "/api/token-vault", exact: false, class: support.PriorityClass("management")},
	{path: "/mcp", exact: false, class: support.PriorityClass("management")},
	{path: "/api/account/v1", exact: false, class: support.PriorityClass("management")},
	{path: "/scim/v2", exact: false, class: support.PriorityClass("management")},
	{path: "/ssf", exact: false, class: support.PriorityClass("management")},
	{path: "/directory-connector/v1", exact: false, class: support.PriorityClass("management")},
	{path: "/application-icons", exact: false, class: support.PriorityClass("management")},
}

var declaredReferenceClasses = []struct {
	class    support.PriorityClass
	stage    string
	limitKey string
	behavior string
}{
	{class: support.PriorityClass("management_bulk"), stage: "3", limitKey: "`ADMISSION_MANAGEMENT_BULK_MAX_CONCURRENT_REQUESTS`", behavior: "最初に拒否する。集計、エクスポート、インポート、完全な再同期。"},
	{class: support.PriorityClass("management"), stage: "4", limitKey: "`ADMISSION_MANAGEMENT_MAX_CONCURRENT_REQUESTS`", behavior: "一括処理の上限で飽和が解消しなくなったら拒否する。既存のセッションの認証とトークン処理が必要としないすべての経路。"},
	{class: support.PriorityClass("interactive_auth"), stage: "5", limitKey: "`ADMISSION_MAX_CONCURRENT_REQUESTS`", behavior: "最後に、プロセス全体の上限に達したときだけ拒否する。"},
	{class: support.PriorityClass("infrastructure"), stage: "—", limitKey: "—", behavior: "拒否しない。readiness プローブを拒否すると、飽和したすべてのレプリカが一斉に負荷分散から外れる。"},
}
