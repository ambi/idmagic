// Package http: identity governance モジュールの HTTP アダプタ。
//
// LifecycleWorkflow (JML 自動化) の管理 API (/api/admin/v1/lifecycle-workflows) を
// 所有する。管理者認証・CSRF・エラー整形は shared/handlers_http/support を再利用し、
// dry-run が参照する User/Group/Application は record context の port を注入で受け取る。
package handlers_http

import (
	appports "github.com/ambi/idmagic/backend/application/ports"
	igports "github.com/ambi/idmagic/backend/idgovernance/internal/ports"
	agentports "github.com/ambi/idmagic/backend/idmanagement/agent/ports"
	groupports "github.com/ambi/idmagic/backend/idmanagement/group/ports"
	userports "github.com/ambi/idmagic/backend/idmanagement/user/ports"
	jobsports "github.com/ambi/idmagic/backend/jobs/ports"
	support "github.com/ambi/idmagic/backend/shared/http/support_http"
	notificationports "github.com/ambi/idmagic/backend/shared/notification/ports"

	"github.com/labstack/echo/v5"
)

// Deps は identity governance HTTP ハンドラが必要とする依存。
type Deps struct {
	AccessReviewPlans igports.AccessReviewPlanRepository
	AccessReviews     igports.AccessReviewRepository
	AgentRepo         agentports.AgentRepository
	support.Deps
	*support.Authenticator

	LifecycleWorkflowRepo    igports.LifecycleWorkflowRepository
	LifecycleWorkflowRunRepo igports.LifecycleWorkflowRunRepository
	// JobEnqueuer は、ライフサイクルの実行のジョブを投入する。
	JobEnqueuer jobsports.Enqueuer
	// UserRepo/GroupRepo and ApplicationRepo/AssignmentRepo/EmailSender are only
	// used by dry-run (DryRunLifecycleWorkflow, wi-222) to evaluate actions'
	// current state without mutating record contexts.
	UserRepo        userports.UserRepository
	GroupRepo       groupports.GroupRepository
	ApplicationRepo appports.ApplicationRepository
	AssignmentRepo  appports.AssignmentRepository
	Notifier        notificationports.Notifier
	// AttrSchemaRepo は保存と有効化で、フィルターのフィールドをテナントの属性スキーマと照合する。
	AttrSchemaRepo userports.TenantUserAttributeSchemaRepository
}

// RegisterRoutes wires the 11 lifecycle workflow admin endpoints.
func RegisterRoutes(g *echo.Group, d Deps) {
	g.GET("/api/admin/v1/access-review-plans", d.handleListAccessReviewPlans)
	g.POST("/api/admin/v1/access-review-plans", d.handleCreateAccessReviewPlan)
	g.PUT("/api/admin/v1/access-review-plans/:plan_id", d.handleUpdateAccessReviewPlan)
	g.DELETE("/api/admin/v1/access-review-plans/:plan_id", d.handleDeleteAccessReviewPlan)
	g.GET("/api/admin/v1/access-review-plans/:plan_id/reviews", d.handleListAccessReviews)
	g.GET("/api/account/v1/access-reviews", d.handleListMyAccessReviews)
	g.POST("/api/account/v1/access-reviews/:review_id/items/:item_id", d.handleDecideAccessReview)
	g.GET("/api/admin/v1/lifecycle-workflows", d.handleListLifecycleWorkflows)
	g.GET("/api/admin/v1/lifecycle-workflows/:workflow_id", d.handleGetLifecycleWorkflow)
	g.POST("/api/admin/v1/lifecycle-workflows", d.handleCreateLifecycleWorkflow)
	g.PUT("/api/admin/v1/lifecycle-workflows/:workflow_id", d.handleUpdateLifecycleWorkflow)
	g.POST("/api/admin/v1/lifecycle-workflows/:workflow_id/enable", d.handleEnableLifecycleWorkflow)
	g.POST("/api/admin/v1/lifecycle-workflows/:workflow_id/disable", d.handleDisableLifecycleWorkflow)
	g.DELETE("/api/admin/v1/lifecycle-workflows/:workflow_id", d.handleDeleteLifecycleWorkflow)
	g.POST("/api/admin/v1/lifecycle-workflows/:workflow_id/dry-run", d.handleDryRunLifecycleWorkflow)
	g.GET("/api/admin/v1/lifecycle-workflows/:workflow_id/runs", d.handleListLifecycleWorkflowRuns)
	g.GET("/api/admin/v1/lifecycle-workflow-runs/:run_id", d.handleGetLifecycleWorkflowRun)
	g.POST("/api/admin/v1/lifecycle-workflow-runs/:run_id/retry", d.handleRetryLifecycleWorkflowRun)
}
