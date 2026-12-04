// Application カタログの管理 API (wi-69)。RequireAdmin で保護し、テナント境界に閉じる。
package handlers_http

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	policydomain "github.com/ambi/idmagic/backend/signinpolicy/domain"
	policyusecases "github.com/ambi/idmagic/backend/signinpolicy/usecases"

	appdomain "github.com/ambi/idmagic/backend/application/domain"
	appusecases "github.com/ambi/idmagic/backend/application/usecases"
	clientports "github.com/ambi/idmagic/backend/oauth2/client/ports"
	support "github.com/ambi/idmagic/backend/shared/http/support_http"
	"github.com/ambi/idmagic/backend/shared/spec"
	tenancydomain "github.com/ambi/idmagic/backend/tenancy/domain"
	wsfeddomain "github.com/ambi/idmagic/backend/wsfederation/domain"

	"github.com/labstack/echo/v5"
)

type applicationProtocolResponse struct {
	Type     appdomain.ApplicationProtocolType `json:"type"`
	ClientID string                            `json:"client_id,omitempty"`
	EntityID string                            `json:"entity_id,omitempty"`
	Wtrealm  string                            `json:"wtrealm,omitempty"`
}

type applicationResponse struct {
	ID                   string                       `json:"id"`
	DeletionProtected    bool                         `json:"deletion_protected"`
	Name                 string                       `json:"name"`
	Kind                 appdomain.ApplicationKind    `json:"kind"`
	Status               appdomain.ApplicationStatus  `json:"status"`
	IconURL              string                       `json:"icon_url,omitempty"`
	IconObjectKey        string                       `json:"icon_object_key,omitempty"`
	LaunchURL            string                       `json:"launch_url,omitempty"`
	Protocol             *applicationProtocolResponse `json:"protocol,omitempty"`
	CategoryIDs          []string                     `json:"category_ids"`
	CategoryNames        []string                     `json:"category_names"`
	ProtocolSummary      string                       `json:"protocol_summary,omitempty"`
	AssignedSubjectCount int                          `json:"assigned_subject_count"`
	SignInPolicySummary  string                       `json:"sign_in_policy_summary"`
	CreatedAt            time.Time                    `json:"created_at"`
	UpdatedAt            time.Time                    `json:"updated_at"`
}

type applicationUpdateRequest struct {
	Name      *string                      `json:"name"`
	Status    *appdomain.ApplicationStatus `json:"status"`
	LaunchURL *string                      `json:"launch_url"`
}

type assignmentRequest struct {
	SubjectType appdomain.AssignmentSubjectType `json:"subject_type"`
	SubjectID   string                          `json:"subject_id"`
	Visibility  appdomain.AssignmentVisibility  `json:"visibility"`
}

type assignmentResponse struct {
	SubjectType appdomain.AssignmentSubjectType `json:"subject_type"`
	SubjectID   string                          `json:"subject_id"`
	Visibility  appdomain.AssignmentVisibility  `json:"visibility"`
	CreatedAt   time.Time                       `json:"created_at"`
	UpdatedAt   time.Time                       `json:"updated_at"`
}

type signInPolicyRequest struct {
	Rules []policydomain.SignInRule `json:"rules"`
}

type defaultSignInPolicyRequest struct {
	Rules []policydomain.SignInRule `json:"rules"`
}

const (
	listAdminApplicationsQuery        = "ListAdminApplications"
	listAdminApplicationsDefaultLimit = support.DefaultPageLimit
	listAdminApplicationsMaxLimit     = support.MaxPageLimit
)

func (d Deps) handleListApplications(c *echo.Context) error {
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	tenantID := support.RequestTenantID(c)
	ctx := c.Request().Context()
	page, err := support.ParsePageRequest(c, d.PaginationCodec, tenantID, listAdminApplicationsQuery, listAdminApplicationsDefaultLimit, listAdminApplicationsMaxLimit)
	if err != nil {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", err.Error())
	}
	var apps []*appdomain.Application
	var pageErr, countErr error
	var totalItems int64
	var wg sync.WaitGroup
	wg.Go(func() {
		if page.Direction == support.PageBackward {
			apps, pageErr = d.ApplicationRepo.ListPageBefore(ctx, tenantID, page.AfterPrimary, page.AfterID, page.Limit+1)
		} else {
			apps, pageErr = d.ApplicationRepo.ListPage(ctx, tenantID, page.AfterPrimary, page.AfterID, page.Limit+1)
		}
	})
	wg.Go(func() { totalItems, countErr = d.ApplicationRepo.Count(ctx, tenantID) })
	wg.Wait()
	if pageErr != nil {
		return pageErr
	}
	if countErr != nil {
		return countErr
	}
	apps, hasPrevious, hasNext := support.TrimPage(apps, page)
	if page.Anchor == support.PageAnchorEnd {
		apps = support.TrimEndPage(apps, totalItems, page.Limit)
	}
	metadata := support.CalculatePaginationMetadata(totalItems, page)
	support.SetPaginationHeaders(c, metadata)

	// Bulkロード：カテゴリ
	categoryMap := make(map[string]string)
	if d.ApplicationCategoryRepo != nil {
		categories, err := d.ApplicationCategoryRepo.ListAll(ctx, tenantID)
		if err != nil {
			return err
		}
		for _, cat := range categories {
			categoryMap[cat.ID] = cat.Name
		}
	}

	// Bulkロード：割当
	assignmentCountMap := make(map[string]int)
	if d.ApplicationAssignmentRepo != nil {
		assignments, err := d.ApplicationAssignmentRepo.ListAll(ctx, tenantID)
		if err != nil {
			return err
		}
		for _, a := range assignments {
			assignmentCountMap[a.ApplicationID]++
		}
	}

	// Bulkロード：個別ログインポリシー
	policyMap := make(map[string]*policydomain.AppSignInPolicy)
	if d.ApplicationSignInPolicyRepo != nil {
		policies, err := d.ApplicationSignInPolicyRepo.ListAll(ctx, tenantID)
		if err != nil {
			return err
		}
		for _, p := range policies {
			policyMap[p.ApplicationID] = p
		}
	}

	// Bulkロード：デフォルトログインポリシー
	defaultRuleCount := 0
	if d.DefaultSignInPolicyRepo != nil {
		defaultPolicy, err := d.DefaultSignInPolicyRepo.Get(ctx, tenantID)
		if err == nil && defaultPolicy != nil {
			defaultRuleCount = len(defaultPolicy.Rules)
		}
	}

	out := make([]applicationResponse, len(apps))
	for i, app := range apps {
		// カテゴリ名の解決
		categoryNames := make([]string, 0)
		for _, catID := range app.CategoryIDs {
			if name, ok := categoryMap[catID]; ok {
				categoryNames = append(categoryNames, name)
			}
		}

		// 割当数
		assignedCount := assignmentCountMap[app.ID]

		// ポリシー概要
		var policySummary string
		if p, ok := policyMap[app.ID]; ok && len(p.Rules) > 0 {
			policySummary = fmt.Sprintf("Custom policy (%d rules)", len(p.Rules))
		} else {
			policySummary = fmt.Sprintf("Tenant default (%d rules)", defaultRuleCount)
		}

		protocol, protocolSummary := applicationProtocolProjection(app)
		categoryIDs := app.CategoryIDs
		if categoryIDs == nil {
			categoryIDs = []string{}
		}

		out[i] = applicationResponse{
			ID:                   app.ID,
			DeletionProtected:    d.applicationDeletionProtected(ctx, tenantID, app),
			Name:                 app.Name,
			Kind:                 app.Kind,
			Status:               app.Status,
			IconURL:              app.IconURL,
			IconObjectKey:        app.IconObjectKey,
			LaunchURL:            app.LaunchURL,
			Protocol:             protocol,
			CategoryIDs:          categoryIDs,
			CategoryNames:        categoryNames,
			ProtocolSummary:      protocolSummary,
			AssignedSubjectCount: assignedCount,
			SignInPolicySummary:  policySummary,
			CreatedAt:            app.CreatedAt,
			UpdatedAt:            app.UpdatedAt,
		}
	}
	var firstPrimary, firstID, lastPrimary, lastID string
	if len(apps) > 0 {
		first := apps[0]
		last := apps[len(apps)-1]
		firstPrimary, firstID = first.Name, first.ID
		lastPrimary, lastID = last.Name, last.ID
	}
	if err := support.SetPaginationLinks(c, d.PaginationCodec, d.Issuer, tenantID, listAdminApplicationsQuery, page,
		firstPrimary, firstID, lastPrimary, lastID, hasPrevious, hasNext, metadata.TotalPages); err != nil {
		return err
	}
	return support.NoStoreJSON(c, http.StatusOK, map[string]any{"applications": out})
}

func (d Deps) handleGetApplication(c *echo.Context) error {
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	tenantID := support.RequestTenantID(c)
	app, err := d.ApplicationRepo.FindByID(c.Request().Context(), tenantID, c.Param("id"))
	if err != nil {
		return err
	}
	if app == nil {
		return d.writeApplicationError(c, appusecases.ErrApplicationNotFound)
	}
	view, err := d.applicationDetail(c, app)
	if err != nil {
		return d.writeApplicationError(c, err)
	}
	return support.ETagJSON(c, http.StatusOK, view)
}

type applicationDetailResponse struct {
	Application  applicationResponse `json:"application"`
	OIDC         *oidcConfig         `json:"oidc"`
	WsFed        *wsfedConfig        `json:"wsfed"`
	SAML         *samlConfig         `json:"saml"`
	SignInPolicy map[string]any      `json:"sign_in_policy"`
}

func (d Deps) applicationDetail(c *echo.Context, app *appdomain.Application) (*applicationDetailResponse, error) {
	oidc, wsfed, saml := d.resolveProtocolConfig(c, app)
	policy, err := policyusecases.GetSignInPolicy(c.Request().Context(), d.signInPolicyDeps(), app.ID)
	if err != nil {
		return nil, err
	}
	signInView, err := d.signInPolicyView(c, policy)
	if err != nil {
		return nil, err
	}
	return &applicationDetailResponse{
		Application: d.buildApplicationResponse(c.Request().Context(), app.TenantID, app), OIDC: oidc, WsFed: wsfed, SAML: saml, SignInPolicy: signInView,
	}, nil
}

func (d Deps) applicationCondition(c *echo.Context) (func(*appdomain.Application) error, error) {
	condition, err := support.ReadIfMatch(c)
	if err != nil || !condition.Present() {
		return nil, err
	}
	app, err := d.requireApp(c)
	if err != nil {
		return nil, err
	}
	view, err := d.applicationDetail(c, app)
	if err != nil {
		return nil, err
	}
	metadata := view.Application
	return func(current *appdomain.Application) error {
		view.Application = projectApplicationResponse(current, metadata)
		return condition.Check(view)
	}, nil
}

func (d Deps) handleUpdateApplication(c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	var req applicationUpdateRequest
	if err := support.DecodeJSON(c.Request(), &req); err != nil {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "The JSON request body is invalid.")
	}
	check, err := d.applicationCondition(c)
	if err != nil {
		return err
	}
	app, err := appusecases.UpdateApplication(c.Request().Context(), d.applicationDeps(), appusecases.UpdateApplicationInput{
		CheckCurrent: check,
		ActorUserID:  actor.ID, ApplicationID: c.Param("id"),
		Name: req.Name, Status: req.Status, LaunchURL: req.LaunchURL, Now: time.Now().UTC(),
	})
	if err != nil {
		return d.writeApplicationError(c, err)
	}
	view, err := d.applicationDetail(c, app)
	if err != nil {
		return err
	}
	tag, err := support.EntityTag(view)
	if err != nil {
		return err
	}
	return support.ETagJSON(c, http.StatusOK, view.Application, tag)
}

func (d Deps) handleUploadApplicationIcon(c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	file, err := c.FormFile("file")
	if err != nil {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "Specify an icon image file.")
	}
	src, err := file.Open()
	if err != nil {
		return err
	}
	data, err := io.ReadAll(io.LimitReader(src, appusecases.MaxApplicationIconBytes+1))
	if closeErr := src.Close(); closeErr != nil && err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	objectKey, err := spec.NewUUIDv4()
	if err != nil {
		return err
	}
	iconURL := support.TenantRoute(c, "/application-icons/"+c.Param("id")+"/"+objectKey)
	app, err := appusecases.UploadApplicationIcon(c.Request().Context(), d.applicationDeps(), appusecases.UploadApplicationIconInput{
		ActorUserID: actor.ID, ApplicationID: c.Param("id"), ObjectKey: objectKey,
		Data: data, IconURL: iconURL, Now: time.Now().UTC(),
	})
	if err != nil {
		return d.writeApplicationError(c, err)
	}
	return support.NoStoreJSON(c, http.StatusOK, map[string]any{"application": d.buildApplicationResponse(c.Request().Context(), support.RequestTenantID(c), app)})
}

func (d Deps) handleDeleteApplicationIcon(c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	app, err := appusecases.DeleteApplicationIcon(
		c.Request().Context(), d.applicationDeps(), actor.ID, c.Param("id"), time.Now().UTC(),
	)
	if err != nil {
		return d.writeApplicationError(c, err)
	}
	return support.NoStoreJSON(c, http.StatusOK, map[string]any{"application": d.buildApplicationResponse(c.Request().Context(), support.RequestTenantID(c), app)})
}

func (d Deps) handleGetApplicationIcon(c *echo.Context) error {
	if d.ApplicationIconStore == nil {
		return support.WriteProblem(c, http.StatusNotFound, "not_found", "The icon image does not exist.")
	}
	icon, err := d.ApplicationIconStore.Find(
		c.Request().Context(), support.RequestTenantID(c), c.Param("application_id"), c.Param("id"),
	)
	if err != nil {
		return err
	}
	if icon == nil {
		return support.WriteProblem(c, http.StatusNotFound, "not_found", "The icon image does not exist.")
	}
	c.Response().Header().Set("Content-Type", icon.ContentType)
	c.Response().Header().Set("X-Content-Type-Options", "nosniff")
	c.Response().Header().Set("Cache-Control", "private, max-age=3600")
	return c.Blob(http.StatusOK, icon.ContentType, icon.Data)
}

func (d Deps) handleDeleteApplication(c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	app, err := d.requireApp(c)
	if err != nil {
		return d.writeApplicationError(c, err)
	}
	// Application の削除は PostgreSQL でプロトコル設定へ連鎖するため、
	// 割り当てやポリシーを変更する前に所有クライアントの保護を確かめる。
	if app.Protocol != nil && app.Protocol.Type == appdomain.ApplicationProtocolOIDC {
		client, err := d.ClientRepo.FindByID(c.Request().Context(), support.RequestTenantID(c), app.Protocol.ClientID)
		if err != nil {
			return err
		}
		if client != nil && client.FirstParty {
			return d.writeApplicationError(c, clientports.ErrFirstPartyClientProtected)
		}
	}
	protected, err := d.microsoft365Protected(c.Request().Context(), app)
	if err != nil {
		return err
	}
	if protected {
		return d.writeApplicationError(c, errEntraApplicationProtected)
	}
	check, err := d.applicationCondition(c)
	if err != nil {
		return err
	}
	var checks []func(*appdomain.Application) error
	if check != nil {
		checks = append(checks, check)
	}
	if err := appusecases.DeleteApplication(
		c.Request().Context(), d.applicationDeps(), actor.ID, c.Param("id"), time.Now().UTC(), checks...,
	); err != nil {
		return d.writeApplicationError(c, err)
	}
	c.Response().Header().Set("Cache-Control", "no-store")
	return c.NoContent(http.StatusNoContent)
}

const (
	listApplicationAssignmentsQuery        = "ListApplicationAssignments"
	listApplicationAssignmentsDefaultLimit = support.DefaultPageLimit
	listApplicationAssignmentsMaxLimit     = support.MaxPageLimit
)

func (d Deps) handleListAssignments(c *echo.Context) error {
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	tenantID := support.RequestTenantID(c)
	page, err := support.ParsePageRequest(c, d.PaginationCodec, tenantID, listApplicationAssignmentsQuery, listApplicationAssignmentsDefaultLimit, listApplicationAssignmentsMaxLimit)
	if err != nil {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", err.Error())
	}
	var assignments []*appdomain.ApplicationAssignment
	if page.Direction == support.PageBackward {
		assignments, err = appusecases.ListAssignmentsBefore(c.Request().Context(), d.assignmentDeps(), c.Param("id"), page.AfterPrimary, page.AfterID, page.Limit+1)
	} else {
		assignments, err = appusecases.ListAssignments(c.Request().Context(), d.assignmentDeps(), c.Param("id"), page.AfterPrimary, page.AfterID, page.Limit+1)
	}
	if err != nil {
		return d.writeApplicationError(c, err)
	}
	assignments, hasPrevious, hasNext := support.TrimPage(assignments, page)
	out := make([]assignmentResponse, len(assignments))
	for i, a := range assignments {
		out[i] = toAssignmentResponse(a)
	}
	if len(assignments) > 0 {
		first := assignments[0]
		last := assignments[len(assignments)-1]
		if err := support.SetPageLinks(c, d.PaginationCodec, d.Issuer, tenantID, listApplicationAssignmentsQuery,
			string(first.SubjectType), first.SubjectID, string(last.SubjectType), last.SubjectID, hasPrevious, hasNext); err != nil {
			return err
		}
	}
	return support.NoStoreJSON(c, http.StatusOK, map[string]any{"assignments": out})
}

func (d Deps) handleAssignApplication(c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	var req assignmentRequest
	if err := support.DecodeJSON(c.Request(), &req); err != nil {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "The JSON request body is invalid.")
	}
	assignment, err := appusecases.AssignApplication(c.Request().Context(), d.assignmentDeps(), appusecases.AssignApplicationInput{
		ActorUserID: actor.ID, ApplicationID: c.Param("id"),
		SubjectType: req.SubjectType, SubjectID: req.SubjectID, Visibility: req.Visibility, Now: time.Now().UTC(),
	})
	if err != nil {
		return d.writeApplicationError(c, err)
	}
	return support.NoStoreJSON(c, http.StatusCreated, toAssignmentResponse(assignment))
}

func (d Deps) handleUnassignApplication(c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	if err := appusecases.UnassignApplication(
		c.Request().Context(), d.assignmentDeps(), actor.ID, c.Param("id"),
		appdomain.AssignmentSubjectType(c.Param("subject_type")), c.Param("subject_id"), time.Now().UTC(),
	); err != nil {
		return d.writeApplicationError(c, err)
	}
	c.Response().Header().Set("Cache-Control", "no-store")
	return c.NoContent(http.StatusNoContent)
}

// signInPolicyView は app 個別・テナントデフォルト・上書き後 effective を区別して返す。
// weaker_than_default はアプリ独自ポリシーがデフォルトより弱いときの UI 警告用フラグ。
func (d Deps) signInPolicyView(c *echo.Context, policy *policydomain.AppSignInPolicy) (map[string]any, error) {
	deps := d.signInPolicyDeps()
	defaultPolicy, err := policyusecases.GetDefaultSignInPolicy(c.Request().Context(), deps)
	if err != nil {
		return nil, err
	}
	return signInPolicyResponse(policy, defaultPolicy), nil
}

func signInPolicyResponse(policy *policydomain.AppSignInPolicy, defaultPolicy *policydomain.TenantDefaultSignInPolicy) map[string]any {
	effective := policyusecases.EffectiveSignInRules(defaultPolicy, policy)
	if effective == nil {
		effective = []policydomain.SignInRule{}
	}
	return map[string]any{
		"policy":              policy,
		"tenant_default":      defaultPolicy,
		"effective_rules":     effective,
		"weaker_than_default": policyusecases.AppPolicyWeakerThanDefault(defaultPolicy, policy),
	}
}

func (d Deps) handleGetSignInPolicy(c *echo.Context) error {
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	policy, err := policyusecases.GetSignInPolicy(c.Request().Context(), d.signInPolicyDeps(), c.Param("id"))
	if err != nil {
		return d.writeApplicationError(c, err)
	}
	view, err := d.signInPolicyView(c, policy)
	if err != nil {
		return d.writeApplicationError(c, err)
	}
	return support.ETagJSON(c, http.StatusOK, view)
}

func (d Deps) handleUpdateSignInPolicy(c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	var req signInPolicyRequest
	if err := support.DecodeJSON(c.Request(), &req); err != nil {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "The JSON request body is invalid.")
	}
	condition, err := support.ReadIfMatch(c)
	if err != nil {
		return err
	}
	defaultPolicy, err := policyusecases.GetDefaultSignInPolicy(c.Request().Context(), d.signInPolicyDeps())
	if err != nil {
		return d.writeApplicationError(c, err)
	}
	policy, err := policyusecases.UpdateSignInPolicy(c.Request().Context(), d.signInPolicyDeps(), policyusecases.UpdateSignInPolicyInput{
		CheckCurrent: func(current *policydomain.AppSignInPolicy) error {
			return condition.Check(signInPolicyResponse(current, defaultPolicy))
		},
		ActorUserID: actor.ID, ApplicationID: c.Param("id"), Rules: req.Rules, Now: time.Now().UTC(),
	})
	if err != nil {
		return d.writeApplicationError(c, err)
	}
	view, err := d.signInPolicyView(c, policy)
	if err != nil {
		return d.writeApplicationError(c, err)
	}
	return support.ETagJSON(c, http.StatusOK, view)
}

func (d Deps) handleGetDefaultSignInPolicy(c *echo.Context) error {
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	policy, err := policyusecases.GetDefaultSignInPolicy(c.Request().Context(), d.signInPolicyDeps())
	if err != nil {
		return d.writeApplicationError(c, err)
	}
	count, err := d.unenrolledUserCount(c)
	if err != nil {
		return err
	}
	return support.ETagJSON(c, http.StatusOK, map[string]any{"policy": policy, "unenrolled_user_count": count})
}

func (d Deps) handleUpdateDefaultSignInPolicy(c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	var req defaultSignInPolicyRequest
	if err := support.DecodeJSON(c.Request(), &req); err != nil {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "The JSON request body is invalid.")
	}
	condition, err := support.ReadIfMatch(c)
	if err != nil {
		return err
	}
	count, err := d.unenrolledUserCount(c)
	if err != nil {
		return err
	}
	policy, err := policyusecases.UpdateDefaultSignInPolicy(c.Request().Context(), d.signInPolicyDeps(), policyusecases.UpdateDefaultSignInPolicyInput{
		CheckCurrent: func(current *policydomain.TenantDefaultSignInPolicy) error {
			return condition.Check(map[string]any{"policy": current, "unenrolled_user_count": count})
		},
		ActorUserID: actor.ID, Rules: req.Rules, Now: time.Now().UTC(),
	})
	if err != nil {
		return d.writeApplicationError(c, err)
	}
	count, err = d.unenrolledUserCount(c)
	if err != nil {
		return err
	}
	return support.ETagJSON(c, http.StatusOK, map[string]any{"policy": policy, "unenrolled_user_count": count})
}

func (d Deps) unenrolledUserCount(c *echo.Context) (int, error) {
	users, err := d.UserRepo.FindAll(c.Request().Context(), support.RequestTenantID(c))
	if err != nil {
		return 0, err
	}
	count := 0
	for _, user := range users {
		if user.IsActive() && !user.MfaEnrolled {
			count++
		}
	}
	return count, nil
}

func (d Deps) applicationDeps() appusecases.ApplicationDeps {
	return appusecases.ApplicationDeps{
		Repo: d.ApplicationRepo, IconStore: d.ApplicationIconStore,
		AssignmentRepo: d.ApplicationAssignmentRepo, PolicyRepo: d.ApplicationSignInPolicyRepo, Emit: d.Emit,
		QuotaRepo:      d.QuotaRepo,
		DeleteProtocol: d.deleteApplicationProtocol,
	}
}

func (d Deps) deleteApplicationProtocol(ctx context.Context, app *appdomain.Application) (int, error) {
	if app.Protocol == nil {
		return 0, nil
	}
	switch app.Protocol.Type {
	case appdomain.ApplicationProtocolOIDC:
		count, err := d.Clients.DeleteForApplicationWithState(ctx, app.TenantID, app.Protocol.ClientID)
		if err != nil {
			return 0, err
		}
		if d.DeleteClientBindings != nil {
			err = d.DeleteClientBindings(ctx, app.TenantID, app.Protocol.ClientID)
		}
		return count, err
	case appdomain.ApplicationProtocolSAML:
		return 0, d.ServiceProviders.DeleteForApplication(ctx, app.TenantID, app.Protocol.EntityID)
	case appdomain.ApplicationProtocolWsFed:
		if isMicrosoft365(app) {
			return 0, d.RelyingParties.DeleteEntraForApplication(ctx, app.TenantID, app.ID)
		}
		return 0, d.RelyingParties.DeleteForApplication(ctx, app.TenantID, app.Protocol.Wtrealm)
	}
	return 0, nil
}

func (d Deps) assignmentDeps() appusecases.AssignmentDeps {
	return appusecases.AssignmentDeps{
		Repo: d.ApplicationRepo, AssignmentRepo: d.ApplicationAssignmentRepo,
		SubjectDirectory: d.AssignmentSubjectDirectory,
		OrderingRepo:     d.ApplicationOrderingRepo, Emit: d.Emit,
		ProvisioningNotifier: d.ProvisioningNotifier,
	}
}

func (d Deps) signInPolicyDeps() policyusecases.SignInPolicyDeps {
	return policyusecases.SignInPolicyDeps{
		AppRepo: d.PolicyApplications, PolicyRepo: d.ApplicationSignInPolicyRepo,
		DefaultRepo: d.DefaultSignInPolicyRepo, Emit: d.Emit,
	}
}

func (d Deps) writeApplicationError(c *echo.Context, err error) error {
	if errors.Is(err, errEntraApplicationProtected) {
		return support.WriteProblem(c, http.StatusConflict, "entra_relying_party", "Manage this application's trust and removal from Microsoft Entra ID integration.")
	}
	if errors.Is(err, clientports.ErrFirstPartyClientProtected) {
		return support.WriteProblem(c, http.StatusConflict, "first_party_client_protected", "IdMagic's built-in applications cannot be deleted.")
	}
	if errors.Is(err, appusecases.ErrApplicationNotFound) || errors.Is(err, policyusecases.ErrApplicationNotFound) {
		return support.WriteProblem(c, http.StatusNotFound, "application_not_found", "The application does not exist.")
	}
	if errors.Is(err, appusecases.ErrApplicationIconRequired) ||
		errors.Is(err, appusecases.ErrApplicationIconTooLarge) ||
		errors.Is(err, appusecases.ErrApplicationIconFormat) {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_icon", err.Error())
	}
	if errors.Is(err, policyusecases.ErrInvalidSignInPolicy) {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_sign_in_policy", err.Error())
	}
	if errors.Is(err, clientports.ErrClientSecretLimitExceeded) {
		return support.WriteProblem(c, http.StatusUnprocessableEntity, "client_secret_limit_exceeded", "The client already has two active secrets.")
	}
	// QuotaExceededError (wi-160) falls through to support_http.ErrorHandler
	// instead of being flattened into invalid_request/400 below, so it gets the same
	// stable quota_exceeded/422 response, logging, and metrics as every other create path.
	if _, ok := errors.AsType[*tenancydomain.QuotaExceededError](err); ok {
		return err
	}
	for _, invalid := range []error{
		appdomain.ErrNameRequired, appdomain.ErrInvalidKind, appdomain.ErrInvalidStatus,
		appdomain.ErrWeblinkLaunchURL, appdomain.ErrWeblinkHasProtocol, appdomain.ErrProtocolRequired,
		appdomain.ErrServiceRequiresOIDC, appdomain.ErrInvalidProtocolType, appdomain.ErrOIDCClientID,
		appdomain.ErrWsFedWtrealm, appdomain.ErrSAMLEntityID,
		appusecases.ErrInvalidSubjectType, appusecases.ErrSubjectRequired,
		appusecases.ErrSubjectNotFound, appusecases.ErrInvalidVisibility,
	} {
		if errors.Is(err, invalid) {
			return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", invalid.Error())
		}
	}
	// OAuth2 の所有する型を import せず、入力検証として分類済みのエラーだけを公開する。
	if metadata, ok := errors.AsType[interface {
		error
		IsInvalidClientMetadata() bool
	}](err); ok && metadata.IsInvalidClientMetadata() {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", metadata.Error())
	}
	return err
}

func (d Deps) applicationDeletionProtected(ctx context.Context, tenantID string, app *appdomain.Application) bool {
	if protected, err := d.microsoft365Protected(ctx, app); protected || err != nil {
		return true
	}
	if app.Protocol == nil || app.Protocol.Type != appdomain.ApplicationProtocolOIDC {
		return false
	}
	if d.ClientRepo == nil {
		return true
	}
	client, err := d.ClientRepo.FindByID(ctx, tenantID, app.Protocol.ClientID)
	// 保護の状態を解決できない間は、画面から削除を選べないようにする。
	return err != nil || client != nil && client.FirstParty
}

var errEntraApplicationProtected = errors.New("application is managed by Microsoft Entra ID integration")

// microsoft365Protected は、連携したドメインが残る Microsoft 365 のアプリの削除を拒否する（REQ-APPLICATION-019）。
// 判定は確定の外で読むので、並行するドメインの追加と競合し得る。確定の中の判定は wi-96392 が扱う。
func (d Deps) microsoft365Protected(ctx context.Context, app *appdomain.Application) (bool, error) {
	if !isMicrosoft365(app) || d.RelyingParties == nil {
		return false, nil
	}
	rp, err := d.RelyingParties.FindEntra(ctx, app.TenantID, app.ID)
	return rp != nil && rp.EntraProfile != nil && len(rp.EntraProfile.Domains) > 0, err
}

// isMicrosoft365 は、アプリが Microsoft 365 の登録で作られた、Entra の realm に結び付くアプリかを返す。
func isMicrosoft365(app *appdomain.Application) bool {
	return bindingKeyOf(app, appdomain.ApplicationProtocolWsFed) == wsfeddomain.EntraRealm
}

func (d Deps) buildApplicationResponse(ctx context.Context, tenantID string, app *appdomain.Application) applicationResponse {
	var categoryNames []string
	if d.ApplicationCategoryRepo != nil && len(app.CategoryIDs) > 0 {
		for _, catID := range app.CategoryIDs {
			cat, err := d.ApplicationCategoryRepo.FindByID(ctx, tenantID, catID)
			if err == nil && cat != nil {
				categoryNames = append(categoryNames, cat.Name)
			}
		}
	}
	if categoryNames == nil {
		categoryNames = []string{}
	}

	assignedCount := 0
	if d.ApplicationAssignmentRepo != nil {
		assignments, err := d.ApplicationAssignmentRepo.ListByApplication(ctx, tenantID, app.ID)
		if err == nil {
			assignedCount = len(assignments)
		}
	}

	defaultRuleCount := 0
	if d.DefaultSignInPolicyRepo != nil {
		defaultPolicy, err := d.DefaultSignInPolicyRepo.Get(ctx, tenantID)
		if err == nil && defaultPolicy != nil {
			defaultRuleCount = len(defaultPolicy.Rules)
		}
	}

	var policySummary string
	var p *policydomain.AppSignInPolicy
	var err error
	if d.ApplicationSignInPolicyRepo != nil {
		p, err = d.ApplicationSignInPolicyRepo.Get(ctx, tenantID, app.ID)
	}
	if err == nil && p != nil && len(p.Rules) > 0 {
		policySummary = fmt.Sprintf("Custom policy (%d rules)", len(p.Rules))
	} else {
		policySummary = fmt.Sprintf("Tenant default (%d rules)", defaultRuleCount)
	}

	return projectApplicationResponse(app, applicationResponse{
		DeletionProtected: d.applicationDeletionProtected(ctx, tenantID, app),
		CategoryNames:     categoryNames, AssignedSubjectCount: assignedCount, SignInPolicySummary: policySummary,
	})
}

func projectApplicationResponse(app *appdomain.Application, metadata applicationResponse) applicationResponse {
	protocol, protocolSummary := applicationProtocolProjection(app)
	categoryIDs := app.CategoryIDs
	if categoryIDs == nil {
		categoryIDs = []string{}
	}
	return applicationResponse{
		ID:                   app.ID,
		DeletionProtected:    metadata.DeletionProtected,
		Name:                 app.Name,
		Kind:                 app.Kind,
		Status:               app.Status,
		IconURL:              app.IconURL,
		IconObjectKey:        app.IconObjectKey,
		LaunchURL:            app.LaunchURL,
		Protocol:             protocol,
		CategoryIDs:          categoryIDs,
		CategoryNames:        metadata.CategoryNames,
		ProtocolSummary:      protocolSummary,
		AssignedSubjectCount: metadata.AssignedSubjectCount,
		SignInPolicySummary:  metadata.SignInPolicySummary,
		CreatedAt:            app.CreatedAt,
		UpdatedAt:            app.UpdatedAt,
	}
}

func applicationProtocolProjection(app *appdomain.Application) (*applicationProtocolResponse, string) {
	if app.Protocol == nil {
		if app.Kind == appdomain.ApplicationWeblink {
			return nil, "Web Link"
		}
		return nil, ""
	}
	protocol := &applicationProtocolResponse{
		Type: app.Protocol.Type, ClientID: app.Protocol.ClientID,
		EntityID: app.Protocol.EntityID, Wtrealm: app.Protocol.Wtrealm,
	}
	switch app.Protocol.Type {
	case appdomain.ApplicationProtocolOIDC:
		if app.Protocol.ClientID != "" {
			return protocol, "OIDC (Client ID: " + app.Protocol.ClientID + ")"
		}
		return protocol, "OIDC"
	case appdomain.ApplicationProtocolSAML:
		if app.Protocol.EntityID != "" {
			return protocol, "SAML (Entity ID: " + app.Protocol.EntityID + ")"
		}
		return protocol, "SAML"
	case appdomain.ApplicationProtocolWsFed:
		if app.Protocol.Wtrealm != "" {
			return protocol, "WS-Fed (Realm: " + app.Protocol.Wtrealm + ")"
		}
		return protocol, "WS-Fed"
	default:
		return protocol, ""
	}
}

func toAssignmentResponse(a *appdomain.ApplicationAssignment) assignmentResponse {
	return assignmentResponse{
		SubjectType: a.SubjectType, SubjectID: a.SubjectID, Visibility: a.Visibility, CreatedAt: a.CreatedAt, UpdatedAt: a.UpdatedAt,
	}
}
