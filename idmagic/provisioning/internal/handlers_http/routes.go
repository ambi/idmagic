// Package http is the Provisioning module's admin HTTP adapter
// (docs/modules/provisioning/ interfaces). It lives in the
// protocol-agnostic core (decision 2), not a protocol feature slice.
// The account-facing/UI consumer is deferred to a follow-up;
// this pass focuses on making the admin API match the SCL bindings exactly
// (routes_contract_test.go's assembled-router-vs-OpenAPI invariant).
package handlers_http

import (
	appports "github.com/ambi/idmagic/idmagic/application/ports"
	groupports "github.com/ambi/idmagic/idmagic/idmanagement/group/ports"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	provisioningdomain "github.com/ambi/idmagic/idmagic/provisioning/internal/domain"
	provisioningports "github.com/ambi/idmagic/idmagic/provisioning/internal/ports"
	provisioningusecases "github.com/ambi/idmagic/idmagic/provisioning/internal/usecases"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"

	"github.com/labstack/echo/v5"
)

// Deps are the Provisioning admin HTTP handlers' dependencies.
type Deps struct {
	support.Deps
	*support.Authenticator

	ConnectionRepo  provisioningports.ProvisioningConnectionRepository
	TaskRepo        provisioningports.ProvisioningTaskRepository
	LinkRepo        provisioningports.RemoteResourceLinkRepository
	ApplicationRepo appports.ApplicationRepository
	AssignmentRepo  appports.AssignmentRepository
	UserRepo        userports.UserRepository
	GroupRepo       groupports.GroupRepository
	NewTargetClient func(conn *provisioningdomain.ProvisioningConnection, secret string) (provisioningports.ProvisioningTargetClient, error)
}

func (d Deps) adminDeps() provisioningusecases.AdminDeps {
	return provisioningusecases.AdminDeps{
		ConnectionRepo: d.ConnectionRepo, TaskRepo: d.TaskRepo,
		AssignmentRepo: d.AssignmentRepo, UserRepo: d.UserRepo, GroupRepo: d.GroupRepo,
		NewTargetClient: d.NewTargetClient, Emit: d.Emit,
	}
}

func (d Deps) userProvisioningDeps() provisioningusecases.UserProvisioningDeps {
	return provisioningusecases.UserProvisioningDeps{
		ConnectionRepo: d.ConnectionRepo, TaskRepo: d.TaskRepo, LinkRepo: d.LinkRepo,
		ApplicationRepo: d.ApplicationRepo, AssignmentRepo: d.AssignmentRepo, UserRepo: d.UserRepo,
	}
}

// RegisterRoutes registers the Application-detail "provisioning" subroute and
// the tenant-wide read-only aggregate view
// (docs/modules/provisioning/ §設定の置き場所).
func RegisterRoutes(g *echo.Group, d Deps) {
	g.POST("/api/admin/v1/applications/:id/provisioning", d.handleRegisterConnection)
	g.GET("/api/admin/v1/applications/:id/provisioning", d.handleGetConnection)
	g.PATCH("/api/admin/v1/applications/:id/provisioning", d.handleUpdateConnection)
	g.DELETE("/api/admin/v1/applications/:id/provisioning", d.handleDeleteConnection)
	g.POST("/api/admin/v1/applications/:id/provisioning/test", d.handleTestConnection)
	g.POST("/api/admin/v1/applications/:id/provisioning/on-demand", d.handleProvisionOnDemand)
	g.POST("/api/admin/v1/applications/:id/provisioning/full-resync", d.handleStartFullResync)
	g.POST("/api/admin/v1/applications/:id/provisioning/resume", d.handleResumeConnection)
	g.GET("/api/admin/v1/applications/:id/provisioning/tasks", d.handleListProvisioningTasks)
	g.GET("/api/admin/v1/applications/:id/provisioning/tasks/:task_id", d.handleGetTask)
	g.POST("/api/admin/v1/applications/:id/provisioning/tasks/:task_id/retry", d.handleRetryTask)
	g.GET("/api/admin/v1/provisioning/connections", d.handleListTenantConnections)
	g.GET("/api/admin/v1/users/:sub/provisioning", d.handleGetUserProvisioning)
}
