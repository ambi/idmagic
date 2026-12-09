package handlers_http

import (
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	idmdomain "github.com/ambi/idmagic/backend/idmanagement/domain"
	groupdomain "github.com/ambi/idmagic/backend/idmanagement/group/domain"
	httpdeps "github.com/ambi/idmagic/backend/idmanagement/internal/deps_http"
	userusecases "github.com/ambi/idmagic/backend/idmanagement/internal/user/usecases"
	userdomain "github.com/ambi/idmagic/backend/idmanagement/user/domain"
	contract "github.com/ambi/idmagic/backend/shared/http/contract_http"
	support "github.com/ambi/idmagic/backend/shared/http/support_http"

	"github.com/labstack/echo/v5"
)

const (
	listAdminUsersQuery        = "ListAdminUsers"
	listAdminUsersDefaultLimit = support.DefaultPageLimit
	listAdminUsersMaxLimit     = support.MaxPageLimit
)

type adminUserCreateRequest struct {
	PreferredUsername string   `json:"preferred_username"`
	Password          string   `json:"password"`
	Name              *string  `json:"name"`
	Email             *string  `json:"email"`
	EmailVerified     bool     `json:"email_verified"`
	Roles             []string `json:"roles"`
}

type adminUserUpdateRequest struct {
	PreferredUsername *string                               `json:"preferred_username"`
	Name              *string                               `json:"name"`
	GivenName         *string                               `json:"given_name"`
	FamilyName        *string                               `json:"family_name"`
	Email             *string                               `json:"email"`
	EmailVerified     *bool                                 `json:"email_verified"`
	Roles             *[]string                             `json:"roles"`
	Attributes        *map[string]userdomain.AttributeValue `json:"attributes"`
}

type adminUserDeleteRequest struct {
	Reason string `json:"reason"`
	// Force が true のとき soft-delete をスキップして即時完全削除 (purge) する。
	// クエリ ?purge=true と同義。
	Force bool `json:"force"`
}

type adminUserResponse struct {
	ID                string                                     `json:"id"`
	PreferredUsername string                                     `json:"preferred_username"`
	Name              *string                                    `json:"name,omitempty"`
	GivenName         *string                                    `json:"given_name,omitempty"`
	FamilyName        *string                                    `json:"family_name,omitempty"`
	Email             *string                                    `json:"email,omitempty"`
	EmailVerified     bool                                       `json:"email_verified"`
	MfaEnrolled       bool                                       `json:"mfa_enrolled"`
	Roles             []string                                   `json:"roles"`
	EffectiveRoles    *[]string                                  `json:"effective_roles,omitempty"`
	Status            idmdomain.UserStatus                       `json:"status"`
	Attributes        map[string]httpdeps.AttributeValueResponse `json:"attributes,omitempty"`
	RequiredActions   []idmdomain.RequiredAction                 `json:"required_actions,omitempty"`
	LastLoginAt       *time.Time                                 `json:"last_login_at,omitempty"`
	PasswordChangedAt *time.Time                                 `json:"password_changed_at,omitempty"`
	// DisabledAt は status から導出した後方互換フィールド (現行 UI 用)。
	DisabledAt *time.Time `json:"disabled_at,omitempty"`
	// PendingDeletionAt は status == PendingDeletion のとき soft-delete された時刻
	// (status_changed_at)。PurgeAfter は自動 purge される時刻 (soft-delete + 猶予期間)。
	// UI が猶予残日数を表示するために使う。
	PendingDeletionAt *time.Time `json:"pending_deletion_at,omitempty"`
	PurgeAfter        *time.Time `json:"purge_after,omitempty"`
	CreatedAt         time.Time  `json:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at"`
	ScimSource        *string    `json:"scim_source,omitempty"`
}

type adminRequiredActionRequest struct {
	Action string `json:"action"`
}

func HandleListAdminUsers(d Deps, c *echo.Context) error {
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	tenantID := support.RequestTenantID(c)
	query := strings.TrimSpace(c.QueryParam("query"))
	includeRoles := c.QueryParam("include_effective_roles")
	if includeRoles != "" && includeRoles != "true" && includeRoles != "false" {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "include_effective_roles is invalid")
	}
	var status *idmdomain.UserStatus
	if rawStatus := strings.TrimSpace(c.QueryParam("status")); rawStatus != "" {
		parsed := idmdomain.UserStatus(rawStatus)
		if !parsed.Valid() {
			return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "status is invalid")
		}
		status = &parsed
	}
	queryHash := listAdminUsersQuery + ";query=" + strings.ToLower(query) + ";status=" + c.QueryParam("status")
	page, err := support.ParsePageRequest(c, d.PaginationCodec, tenantID, queryHash, listAdminUsersDefaultLimit, listAdminUsersMaxLimit)
	if err != nil {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", err.Error())
	}
	ctx := c.Request().Context()
	var users []*userdomain.User
	var pageErr, filteredCountErr, totalCountErr error
	var totalItems, totalUsers int64
	var wg sync.WaitGroup
	wg.Go(func() {
		if page.Direction == support.PageBackward {
			users, pageErr = d.UserRepo.ListPageBeforeFiltered(ctx, tenantID, query, status, page.AfterPrimary, page.AfterID, page.Limit+1)
		} else {
			users, pageErr = d.UserRepo.ListPageFiltered(ctx, tenantID, query, status, page.AfterPrimary, page.AfterID, page.Limit+1)
		}
	})
	wg.Go(func() {
		totalItems, filteredCountErr = d.UserRepo.CountFiltered(ctx, tenantID, query, status)
	})
	countsMatch := query == "" && status == nil
	if !countsMatch {
		wg.Go(func() {
			totalUsers, totalCountErr = d.UserRepo.Count(ctx, tenantID)
		})
	}
	wg.Wait()
	if pageErr != nil {
		return pageErr
	}
	if filteredCountErr != nil {
		return filteredCountErr
	}
	if totalCountErr != nil {
		return totalCountErr
	}
	if countsMatch {
		totalUsers = totalItems
	}
	users, hasPrevious, hasNext := support.TrimPage(users, page)
	if page.Anchor == support.PageAnchorEnd {
		users = support.TrimEndPage(users, totalItems, page.Limit)
	}
	var groups map[string][]*groupdomain.Group
	if includeRoles == "true" && len(users) > 0 {
		ids := make([]string, len(users))
		for i, user := range users {
			ids[i] = user.ID
		}
		groups, err = d.GroupRepo.ListGroupsByUsers(ctx, tenantID, ids)
		if err != nil {
			return err
		}
	}
	response := make([]adminUserResponse, len(users))
	for i, user := range users {
		response[i] = toAdminUserResponse(user)
		if includeRoles == "true" {
			roles := groupdomain.EffectiveRoles(user.Roles, groups[user.ID])
			response[i].EffectiveRoles = &roles
		}
	}
	metadata := support.CalculatePaginationMetadata(totalItems, page)
	support.SetPaginationHeaders(c, metadata)
	var firstPrimary, firstID, lastPrimary, lastID string
	if len(users) > 0 {
		first := users[0]
		last := users[len(users)-1]
		firstPrimary, firstID = first.PreferredUsername, first.ID
		lastPrimary, lastID = last.PreferredUsername, last.ID
	}
	if err := support.SetPaginationLinks(c, d.PaginationCodec, d.Issuer, tenantID, queryHash, page,
		firstPrimary, firstID, lastPrimary, lastID, hasPrevious, hasNext, metadata.TotalPages); err != nil {
		return err
	}
	return support.NoStoreJSON(c, http.StatusOK, map[string]any{"users": response, "total_users": totalUsers})
}

func HandleGetAdminUser(d Deps, c *echo.Context) error {
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	user, err := d.UserRepo.FindBySub(c.Request().Context(), c.Param("sub"))
	if err != nil {
		return err
	}
	if user == nil {
		return support.WriteProblem(c, http.StatusNotFound, "user_not_found", "The user does not exist.")
	}
	if user.TenantID != support.RequestTenantID(c) {
		return support.WriteProblem(c, http.StatusNotFound, "user_not_found", "The user does not exist.")
	}
	res := adminUserDetail(c, d, user)
	return support.ETagJSON(c, http.StatusOK, res)
}

func adminUserDetail(c *echo.Context, d Deps, user *userdomain.User) adminUserResponse {
	res := toAdminUserResponse(user)
	if d.SCIMUsers != nil {
		managed, _ := d.SCIMUsers.IsSCIMUser(c.Request().Context(), user.TenantID, user.ID)
		if managed {
			src := "SCIM"
			res.ScimSource = &src
		}
	}
	return res
}

func adminUserCondition(c *echo.Context, d Deps) (func(*userdomain.User) error, error) {
	condition, err := support.ReadIfMatch(c)
	if err != nil || !condition.Present() {
		return nil, err
	}
	var source *string
	if d.SCIMUsers != nil {
		managed, _ := d.SCIMUsers.IsSCIMUser(c.Request().Context(), support.RequestTenantID(c), c.Param("sub"))
		if managed {
			value := "SCIM"
			source = &value
		}
	}
	return func(current *userdomain.User) error {
		view := toAdminUserResponse(current)
		view.ScimSource = source
		return condition.Check(view)
	}, nil
}

func HandleCreateAdminUser(d Deps, c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	r := contract.CreateAdminUser{}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	var input adminUserCreateRequest
	if err := support.DecodeJSON(c.Request(), &input); err != nil {
		return r.Status400(c, problemInvalidJSONBody)
	}
	ctx, cancel := d.OperationContext(c.Request().Context())
	defer cancel()
	user, err := userusecases.CreateUser(
		ctx,
		adminUserDeps(d),
		userusecases.CreateUserInput{
			ActorUserID: actor.ID, PreferredUsername: input.PreferredUsername,
			Password: input.Password, Name: input.Name, Email: input.Email,
			EmailVerified: input.EmailVerified, Roles: input.Roles, Now: time.Now().UTC(),
		},
	)
	if body, ok := userConflict(err); ok {
		return r.Status409(c, body)
	}
	if body, ok := invalidUser(err); ok {
		return r.Status422(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status201(c, contract.JSON(toAdminUserResponse(user)))
}

func HandleUpdateAdminUser(d Deps, c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	r := contract.UpdateAdminUser{}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	var input adminUserUpdateRequest
	if err := support.DecodeJSON(c.Request(), &input); err != nil {
		return r.Status400(c, problemInvalidJSONBody)
	}
	ctx, cancel := d.OperationContext(c.Request().Context())
	defer cancel()
	check, err := adminUserCondition(c, d)
	if err != nil {
		return err
	}
	user, err := userusecases.UpdateUser(
		ctx,
		adminUserDeps(d),
		userusecases.UpdateUserInput{
			CheckCurrent: check,
			ActorUserID:  actor.ID, Sub: c.Param("sub"),
			PreferredUsername: input.PreferredUsername, Name: input.Name,
			GivenName: input.GivenName, FamilyName: input.FamilyName, Email: input.Email,
			EmailVerified: input.EmailVerified, Roles: input.Roles,
			Attributes: input.Attributes, Now: time.Now().UTC(),
		},
	)
	if body, ok := userMissing(err); ok {
		return r.Status404(c, body)
	}
	if body, ok := userConflict(err); ok {
		return r.Status409(c, body)
	}
	if body, ok := invalidUser(err); ok {
		return r.Status422(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status200(c, contract.ETagJSON(adminUserDetail(c, d, user)))
}

func HandleDisableAdminUser(d Deps, c *echo.Context) error {
	r := contract.DisableAdminUser{}
	return handleSetAdminUserDisabled(d, c, true, r, func(err error) error {
		if body, ok := invalidUser(err); ok {
			return r.Status422(c, body)
		}
		return err
	})
}

func HandleEnableAdminUser(d Deps, c *echo.Context) error {
	return handleSetAdminUserDisabled(d, c, false, contract.EnableAdminUser{}, func(err error) error { return err })
}

// userStatusResponses は、ユーザーを無効にする操作と有効に戻す操作の型が満たす。
type userStatusResponses interface {
	Status204(c *echo.Context, body contract.Body) error
	Status404(c *echo.Context, body contract.Body) error
	Status409(c *echo.Context, body contract.Body) error
}

func HandleDeleteAdminUser(d Deps, c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	r := contract.DeleteAdminUser{}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	var input adminUserDeleteRequest
	if c.Request().ContentLength > 0 {
		if err := support.DecodeJSON(c.Request(), &input); err != nil {
			return r.Status400(c, problemInvalidJSONBody)
		}
	}
	// 既定は soft-delete (削除予約)。?purge=true または body force=true で完全削除
	// (anonymize cascade) に分岐する。
	ctx, cancel := d.OperationContext(c.Request().Context())
	defer cancel()
	check, err := adminUserCondition(c, d)
	if err != nil {
		return err
	}
	if c.QueryParam("purge") == "true" || input.Force {
		err = userusecases.DeleteUser(ctx, adminUserDeps(d), userusecases.DeleteUserInput{
			CheckCurrent: check,
			ActorUserID:  actor.ID, Sub: c.Param("sub"), Reason: input.Reason, Now: time.Now().UTC(),
		})
	} else {
		err = userusecases.SoftDeleteUser(ctx, adminUserDeps(d), userusecases.SoftDeleteUserInput{
			CheckCurrent: check,
			ActorUserID:  actor.ID, Sub: c.Param("sub"), Reason: input.Reason, Now: time.Now().UTC(),
		})
	}
	if body, ok := userMissing(err); ok {
		return r.Status404(c, body)
	}
	if body, ok := invalidUser(err); ok {
		return r.Status422(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status204(c, contract.NoContent())
}

func HandleRestoreAdminUser(d Deps, c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	r := contract.RestoreAdminUser{}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	ctx, cancel := d.OperationContext(c.Request().Context())
	defer cancel()
	user, err := userusecases.RestoreUser(
		ctx, adminUserDeps(d), actor.ID, c.Param("sub"), time.Now().UTC(),
	)
	if body, ok := userMissing(err); ok {
		return r.Status404(c, body)
	}
	if body, ok := userConflict(err); ok {
		return r.Status409(c, body)
	}
	if body, ok := invalidUser(err); ok {
		return r.Status422(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(toAdminUserResponse(user)))
}

// handleSetAdminUserDisabled は、無効にする操作だけが宣言する拒否（自分自身の無効化の 422）を refuse に任せる。
func handleSetAdminUserDisabled(d Deps, c *echo.Context, disabled bool, r userStatusResponses, refuse func(error) error) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	ctx, cancel := d.OperationContext(c.Request().Context())
	defer cancel()
	_, err = userusecases.SetUserDisabled(
		ctx, adminUserDeps(d), actor.ID, c.Param("sub"), disabled, time.Now().UTC(),
	)
	if body, ok := userMissing(err); ok {
		return r.Status404(c, body)
	}
	if body, ok := userConflict(err); ok {
		return r.Status409(c, body)
	}
	if err != nil {
		return refuse(err)
	}
	return r.Status204(c, contract.NoContent())
}

func adminUserDeps(d Deps) userusecases.AdminUserDeps {
	deps := userusecases.AdminUserDeps{
		UserRepo: d.UserRepo, GroupRepo: d.GroupRepo, AttrSchemaRepo: d.AttrSchemaRepo,
		RoleDefinitions:       d.RoleDefinitions,
		UserMutationCommitter: d.UserMutationCommitter,
		ProvisioningNotifier:  d.ProvisioningNotifier,
		AgentRepo:             d.AgentRepo,
		ConsentRepo:           d.ConsentRepo, RefreshStore: d.RefreshStore,
		DeviceCodeStore: d.DeviceCodeStore, ApprovalRequestStore: d.ApprovalRequestStore, UserCredentials: d.UserCredentials,
		TrustedDevices:          d.TrustedDevices,
		ValidateInitialPassword: d.ValidateInitialPassword,
		PasswordHasher:          d.PasswordHasher, PasswordHistoryRepo: d.PasswordHistoryRepo,
		Emit: d.LegacyEmit(), Revocation: d.Reactor, QuotaRepo: d.QuotaRepo,
		SessionStore: d.SessionStore,
	}
	return deps
}

// passwordPolicyProblem は、Authentication が決めた違反のコードを載せた Problem Details である。
type passwordPolicyProblem struct {
	support.Problem
	Violations []string `json:"violations"`
}

func toAdminUserResponse(user *userdomain.User) adminUserResponse {
	var disabledAt *time.Time
	if user.Lifecycle.Status == idmdomain.UserStatusDisabled {
		disabledAt = user.Lifecycle.StatusChangedAt
	}
	var pendingDeletionAt, purgeAfter *time.Time
	if user.Lifecycle.EffectiveStatus() == idmdomain.UserStatusPendingDeletion {
		pendingDeletionAt = user.Lifecycle.StatusChangedAt
		if pendingDeletionAt != nil {
			deadline := pendingDeletionAt.Add(userusecases.UserSoftDeleteGracePeriodSeconds * time.Second)
			purgeAfter = &deadline
		}
	}
	return adminUserResponse{
		ID: user.ID, PreferredUsername: user.PreferredUsername, Name: user.Name,
		GivenName: user.GivenName, FamilyName: user.FamilyName,
		Email: user.Email, EmailVerified: user.EmailVerified, MfaEnrolled: user.MfaEnrolled,
		Roles: slices.Clone(user.Roles), Status: user.Lifecycle.EffectiveStatus(),
		Attributes:        httpdeps.ToAttributeValuesResponse(user.Attributes),
		RequiredActions:   user.Lifecycle.RequiredActions,
		LastLoginAt:       user.Lifecycle.LastLoginAt,
		PasswordChangedAt: user.Lifecycle.PasswordChangedAt,
		DisabledAt:        disabledAt,
		PendingDeletionAt: pendingDeletionAt,
		PurgeAfter:        purgeAfter,
		CreatedAt:         user.CreatedAt, UpdatedAt: user.UpdatedAt,
	}
}

func HandleSetUserRequiredAction(d Deps, c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	r := contract.SetUserRequiredAction{}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	var input adminRequiredActionRequest
	if err := support.DecodeJSON(c.Request(), &input); err != nil {
		return r.Status400(c, problemInvalidJSONBody)
	}
	ctx, cancel := d.OperationContext(c.Request().Context())
	defer cancel()
	user, err := userusecases.SetUserRequiredAction(
		ctx, adminUserDeps(d), actor.ID, c.Param("sub"),
		idmdomain.RequiredAction(input.Action), time.Now().UTC(),
	)
	if body, ok := userMissing(err); ok {
		return r.Status404(c, body)
	}
	if body, ok := invalidUser(err); ok {
		return r.Status422(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(toAdminUserResponse(user)))
}

func HandleClearUserRequiredAction(d Deps, c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	r := contract.ClearUserRequiredAction{}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	ctx, cancel := d.OperationContext(c.Request().Context())
	defer cancel()
	user, err := userusecases.ClearUserRequiredAction(
		ctx, adminUserDeps(d), actor.ID, c.Param("sub"),
		idmdomain.RequiredAction(c.Param("action")), time.Now().UTC(),
	)
	if body, ok := userMissing(err); ok {
		return r.Status404(c, body)
	}
	if body, ok := invalidUser(err); ok {
		return r.Status422(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(toAdminUserResponse(user)))
}
