// Package handlers_http は ApplicationCatalog の管理とポータルの HTTP を提供する。
package handlers_http

import (
	"context"

	appports "github.com/ambi/idmagic/idmagic/application/ports"
	claimports "github.com/ambi/idmagic/idmagic/claimmapping/ports"
	groupports "github.com/ambi/idmagic/idmagic/idmanagement/group/ports"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	clientports "github.com/ambi/idmagic/idmagic/oauth2/client/ports"
	samlports "github.com/ambi/idmagic/idmagic/saml/ports"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	policyports "github.com/ambi/idmagic/idmagic/signinpolicy/ports"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
	wsfedports "github.com/ambi/idmagic/idmagic/wsfederation/ports"

	"github.com/labstack/echo/v5"
)

// Deps は Application HTTP ハンドラが必要とする依存。
type Deps struct {
	support.Deps
	*support.Authenticator

	ApplicationRepo             appports.ApplicationRepository
	RegisterMicrosoft365        appports.RegisterMicrosoft365
	ApplicationIconStore        appports.ApplicationIconStore
	ApplicationAssignmentRepo   appports.AssignmentRepository
	ApplicationOrderingRepo     appports.ApplicationOrderingRepository
	ApplicationCategoryRepo     appports.ApplicationCategoryRepository
	ApplicationSignInPolicyRepo policyports.SignInPolicyRepository
	DefaultSignInPolicyRepo     policyports.DefaultSignInPolicyRepository
	PolicyApplications          policyports.ApplicationLookup
	AssignmentSubjectDirectory  appports.SubjectDirectory
	GroupRepo                   groupports.GroupRepository
	UserRepo                    userports.UserRepository
	// Clients は OIDC の Application が持つクライアントを作成、更新し、シークレットを管理する。
	Clients    clientports.ClientAdministration
	ClientRepo clientports.OAuth2ClientRepository
	// OIDCSettings は、Application とクライアントの更新を一つに確定する。
	OIDCSettings         OIDCSettingsTransaction
	DeleteClientBindings func(context.Context, string, string) error
	// RelyingParties と ServiceProviders は WS-Fed の RP と SAML の SP を管理する。nil はそのプロトコルが使えないことを表す。
	RelyingParties   wsfedports.RelyingPartyAdministration
	ServiceProviders samlports.ServiceProviderAdministration
	// ProvisioningNotifier is the outbound Provisioning boundary port. nil means outbound provisioning is not wired.
	ProvisioningNotifier appports.ProvisioningNotifier
	// QuotaRepo enforces the tenant's Hard Quota on applications. nil skips enforcement.
	QuotaRepo tenantports.QuotaRepository
	// AttrSchemaRepo resolves tenant attribute definitions to enforce the claim
	// release fail-closed floor when saving protocol claim rules.
	AttrSchemaRepo claimports.TenantAttributeSchemaRepo
}

// RegisterRoutes は Application カタログの admin / account エンドポイントを登録する。
func RegisterRoutes(g *echo.Group, d Deps) {
	g.GET("/api/admin/v1/applications", d.handleListApplications)
	g.POST("/api/admin/v1/applications", d.handleCreateApplication)
	g.POST("/api/admin/v1/applications/microsoft-365", d.handleRegisterMicrosoft365)
	g.POST("/api/admin/v1/applications/from-template", d.handleCreateApplicationFromTemplate)
	g.GET("/api/admin/v1/application-templates", d.handleListApplicationTemplates)
	g.GET("/api/admin/v1/applications/:id", d.handleGetApplication)
	g.PATCH("/api/admin/v1/applications/:id", d.handleUpdateApplication)
	g.DELETE("/api/admin/v1/applications/:id", d.handleDeleteApplication)
	g.POST("/api/admin/v1/applications/:id/icon", d.handleUploadApplicationIcon)
	g.DELETE("/api/admin/v1/applications/:id/icon", d.handleDeleteApplicationIcon)
	g.PATCH("/api/admin/v1/applications/:id/oidc", d.handleUpdateOIDCConfig)
	g.PATCH("/api/admin/v1/applications/:id/oidc-settings", d.handleUpdateOIDCSettings)
	g.POST("/api/admin/v1/applications/:id/oidc/rotate-secret", d.handleRotateOIDCClientSecret)
	g.POST("/api/admin/v1/applications/:id/oidc/client-secrets", d.handleIssueOIDCClientSecret)
	g.DELETE("/api/admin/v1/applications/:id/oidc/client-secrets/:credential_id", d.handleRevokeOIDCClientSecret)
	g.PATCH("/api/admin/v1/applications/:id/wsfed", d.handleUpdateWsFedConfig)
	g.PATCH("/api/admin/v1/applications/:id/saml", d.handleUpdateSamlConfig)
	g.GET("/api/admin/v1/applications/:id/assignments", d.handleListAssignments)
	g.POST("/api/admin/v1/applications/:id/assignments", d.handleAssignApplication)
	g.DELETE("/api/admin/v1/applications/:id/assignments/:subject_type/:subject_id", d.handleUnassignApplication)
	g.GET("/api/admin/v1/applications/:id/sign-in-policy", d.handleGetSignInPolicy)
	g.PUT("/api/admin/v1/applications/:id/sign-in-policy", d.handleUpdateSignInPolicy)
	g.GET("/api/admin/v1/default-sign-in-policy", d.handleGetDefaultSignInPolicy)
	g.PUT("/api/admin/v1/default-sign-in-policy", d.handleUpdateDefaultSignInPolicy)
	g.PUT("/api/admin/v1/applications/:id/categories", d.handleSetApplicationCategories)
	g.GET("/api/admin/v1/application-categories", d.handleListCategories)
	g.POST("/api/admin/v1/application-categories", d.handleCreateCategory)
	g.PATCH("/api/admin/v1/application-categories/:id", d.handleUpdateCategory)
	g.DELETE("/api/admin/v1/application-categories/:id", d.handleDeleteCategory)
	g.GET("/api/account/v1/applications", d.handleListMyApplications)
	g.GET("/api/account/v1/applications/order", d.handleGetMyApplicationOrder)
	g.PUT("/api/account/v1/applications/order", d.handleReorderMyApplications)
	g.GET("/application-icons/:application_id/:id", d.handleGetApplicationIcon)
}
