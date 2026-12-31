package handlers_http

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	groupdomain "github.com/ambi/idmagic/idmagic/idmanagement/group/domain"
	httpdeps "github.com/ambi/idmagic/idmagic/idmanagement/internal/deps_http"
	groupusecases "github.com/ambi/idmagic/idmagic/idmanagement/internal/group/usecases"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	contract "github.com/ambi/idmagic/idmagic/shared/http/contract_http"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"

	"github.com/labstack/echo/v5"
)

type groupCreateRequest struct {
	Name           string                               `json:"name"`
	Description    *string                              `json:"description"`
	Email          *string                              `json:"email"`
	Attributes     map[string]userdomain.AttributeValue `json:"attributes"`
	Roles          []string                             `json:"roles"`
	MembershipType groupdomain.GroupMembershipType      `json:"membership_type"`
	MemberType     groupdomain.GroupMemberType          `json:"member_type"`
	DynamicRule    *dynamicRuleRequest                  `json:"dynamic_rule"`
}

type dynamicRuleRequest struct {
	Expression string `json:"expression"`
}

type dynamicRulePreviewRequest struct {
	Expression string   `json:"expression"`
	UserIDs    []string `json:"user_ids"`
}

type groupUpdateRequest struct {
	Name        *string                               `json:"name"`
	Description *string                               `json:"description"`
	Email       *string                               `json:"email"`
	Attributes  *map[string]userdomain.AttributeValue `json:"attributes"`
	Roles       *[]string                             `json:"roles"`
}

type roleDelegationRequest struct {
	Roles      *[]string `json:"roles"`
	Expression *string   `json:"expression"`
}

type groupSummaryResponse struct {
	ID              string                                     `json:"id"`
	TenantID        string                                     `json:"tenant_id"`
	Name            string                                     `json:"name"`
	Description     *string                                    `json:"description,omitempty"`
	Email           *string                                    `json:"email,omitempty"`
	Attributes      map[string]httpdeps.AttributeValueResponse `json:"attributes"`
	Roles           []string                                   `json:"roles"`
	MemberCount     int                                        `json:"member_count"`
	CreatedAt       time.Time                                  `json:"created_at"`
	UpdatedAt       time.Time                                  `json:"updated_at"`
	ScimSource      *string                                    `json:"scim_source,omitempty"`
	MembershipType  groupdomain.GroupMembershipType            `json:"membership_type"`
	MemberType      groupdomain.GroupMemberType                `json:"member_type"`
	DynamicRule     *dynamicGroupRuleResponse                  `json:"dynamic_rule,omitempty"`
	UpstreamManaged bool                                       `json:"upstream_managed"`
	RoleDelegation  *groupRoleDelegationResponse               `json:"role_delegation,omitempty"`
}

type groupMemberResponse struct {
	UserID            string                            `json:"user_id"`
	PreferredUsername string                            `json:"preferred_username"`
	Source            groupdomain.GroupMembershipSource `json:"source"`
	RuleVersion       *int64                            `json:"rule_version,omitempty"`
	CreatedAt         time.Time                         `json:"created_at"`
}

type groupAgentMemberResponse struct {
	AgentID   string                `json:"agent_id"`
	Name      string                `json:"name"`
	Status    idmdomain.AgentStatus `json:"status"`
	CreatedAt time.Time             `json:"created_at"`
}

type userGroupsResponse struct {
	Groups         []groupSummaryResponse `json:"groups"`
	DirectRoles    []string               `json:"direct_roles"`
	GroupRoles     []string               `json:"group_roles"`
	EffectiveRoles []string               `json:"effective_roles"`
	RoleSources    []roleAssignmentSource `json:"role_sources"`
}

type roleSourceGroup struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type roleAssignmentSource struct {
	Role                 string            `json:"role"`
	Direct               bool              `json:"direct"`
	Groups               []roleSourceGroup `json:"groups"`
	AdditionalGroupCount int               `json:"additional_group_count"`
}

const (
	listGroupsQuery        = "ListGroups"
	listGroupsDefaultLimit = support.DefaultPageLimit
	listGroupsMaxLimit     = support.MaxPageLimit
)

func HandleListGroups(d Deps, c *echo.Context) error {
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	tenantID := support.RequestTenantID(c)
	query := strings.TrimSpace(c.QueryParam("query"))
	queryHash := listGroupsQuery + ";query=" + strings.ToLower(query)
	page, err := support.ParsePageRequest(c, d.PaginationCodec, tenantID, queryHash, listGroupsDefaultLimit, listGroupsMaxLimit)
	if err != nil {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", err.Error())
	}
	ctx := c.Request().Context()
	var views []groupusecases.GroupView
	var pageErr, countErr error
	var totalItems int64
	var wg sync.WaitGroup
	wg.Go(func() {
		if page.Direction == support.PageBackward {
			views, pageErr = groupusecases.ListGroupsBefore(ctx, adminGroupDeps(d), query, page.AfterPrimary, page.AfterID, page.Limit+1)
		} else {
			views, pageErr = groupusecases.ListGroups(ctx, adminGroupDeps(d), query, page.AfterPrimary, page.AfterID, page.Limit+1)
		}
	})
	wg.Go(func() { totalItems, countErr = d.GroupRepo.CountFiltered(ctx, tenantID, query) })
	wg.Wait()
	if pageErr != nil {
		return pageErr
	}
	if countErr != nil {
		return countErr
	}
	views, hasPrevious, hasNext := support.TrimPage(views, page)
	if page.Anchor == support.PageAnchorEnd {
		views = support.TrimEndPage(views, totalItems, page.Limit)
	}
	metadata := support.CalculatePaginationMetadata(totalItems, page)
	support.SetPaginationHeaders(c, metadata)
	groups := make([]groupSummaryResponse, len(views))
	for i, view := range views {
		groups[i] = toGroupSummaryResponse(view.Group, view.MemberCount)
	}
	var firstPrimary, firstID, lastPrimary, lastID string
	if len(views) > 0 {
		first := views[0]
		last := views[len(views)-1]
		firstPrimary, firstID = first.Group.Name, first.Group.ID
		lastPrimary, lastID = last.Group.Name, last.Group.ID
	}
	if err := support.SetPaginationLinks(c, d.PaginationCodec, d.Issuer, tenantID, queryHash, page,
		firstPrimary, firstID, lastPrimary, lastID, hasPrevious, hasNext, metadata.TotalPages); err != nil {
		return err
	}
	return support.NoStoreJSON(c, http.StatusOK, map[string]any{"groups": groups})
}

func HandleGetGroup(d Deps, c *echo.Context) error {
	r := contract.GetGroup{}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	group, members, err := groupusecases.GetGroup(c.Request().Context(), adminGroupDeps(d), c.Param("group_id"))
	if body, ok := groupMissing(err); ok {
		return r.Status404(c, body)
	}
	if err != nil {
		return err
	}
	view, err := groupDetail(c, d, group, members)
	if err != nil {
		return err
	}
	return r.Status200(c, contract.ETagJSON(view))
}

type groupDetailResponse struct {
	Group        groupSummaryResponse       `json:"group"`
	Members      []groupMemberResponse      `json:"members"`
	AgentMembers []groupAgentMemberResponse `json:"agent_members"`
}

func groupDetail(c *echo.Context, d Deps, group *groupdomain.Group, members []*groupdomain.GroupMember) (*groupDetailResponse, error) {
	agentMembers, err := groupusecases.GroupAgentMembers(c.Request().Context(), adminGroupDeps(d), group)
	if err != nil {
		return nil, err
	}
	agents := make([]groupAgentMemberResponse, len(agentMembers))
	for i, member := range agentMembers {
		agents[i] = groupAgentMemberResponse{AgentID: member.AgentID, Name: member.Name, Status: member.Status, CreatedAt: member.CreatedAt}
	}
	res := toGroupSummaryResponse(group, len(members)+len(agents))
	if group.MembershipType.Effective() == groupdomain.GroupMembershipDynamic {
		rule, err := d.GroupRepo.FindDynamicRule(c.Request().Context(), group.TenantID, group.ID)
		if err != nil {
			return nil, err
		}
		res.DynamicRule = toDynamicGroupRuleResponse(rule)
	}
	if d.SCIMGroups != nil {
		managed, _ := d.SCIMGroups.IsSCIMGroup(c.Request().Context(), group.TenantID, group.ID)
		if managed {
			src := "SCIM"
			res.ScimSource = &src
		}
	}
	return &groupDetailResponse{
		Group: res, Members: toGroupMemberResponses(c.Request().Context(), d, members), AgentMembers: agents,
	}, nil
}

func groupCondition(c *echo.Context, d Deps) (func(*groupdomain.Group, []*groupdomain.GroupMember, *groupdomain.DynamicGroupRule) error, error) {
	condition, err := support.ReadIfMatch(c)
	if err != nil || !condition.Present() {
		return nil, err
	}
	group, members, err := groupusecases.GetGroup(c.Request().Context(), adminGroupDeps(d), c.Param("group_id"))
	if err != nil {
		return nil, err
	}
	view, err := groupDetail(c, d, group, members)
	if err != nil {
		return nil, err
	}
	metadata := view.Group
	names := map[string]string{}
	for _, member := range view.Members {
		names[member.UserID] = member.PreferredUsername
	}
	// Agent の成員は集約の排他に含まれないので、読んだときの値で照合する。
	agentMembers := view.AgentMembers
	return func(current *groupdomain.Group, members []*groupdomain.GroupMember, rule *groupdomain.DynamicGroupRule) error {
		summary := toGroupSummaryResponse(current, len(members)+len(agentMembers))
		summary.ScimSource = metadata.ScimSource
		if current.MembershipType.Effective() == groupdomain.GroupMembershipDynamic {
			summary.DynamicRule = toDynamicGroupRuleResponse(rule)
		}
		projected := make([]groupMemberResponse, 0, len(members))
		for _, member := range members {
			projected = append(projected, groupMemberResponse{UserID: member.UserID, PreferredUsername: names[member.UserID], Source: member.Source.Effective(), RuleVersion: member.RuleVersion, CreatedAt: member.CreatedAt})
		}
		return condition.Check(groupDetailResponse{Group: summary, Members: projected, AgentMembers: agentMembers})
	}, nil
}

func HandleCreateGroup(d Deps, c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	r := contract.CreateGroup{}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	var input groupCreateRequest
	if err := support.DecodeJSON(c.Request(), &input); err != nil || !input.MemberType.Valid() || !input.MembershipType.Valid() {
		return r.Status400(c, problemInvalidJSONBody)
	}
	if input.MemberType.Effective() == groupdomain.GroupMemberAgent && input.DynamicRule != nil {
		return r.Status422(c, problemMemberTypeMismatch)
	}
	if input.MembershipType.Effective() == groupdomain.GroupMembershipDynamic && input.DynamicRule != nil {
		defs := userdomain.BuiltinUserAttributeDefs()
		if d.AttrSchemaRepo != nil {
			schema, schemaErr := d.AttrSchemaRepo.FindByTenant(c.Request().Context(), actor.TenantID)
			if schemaErr != nil {
				return schemaErr
			}
			if schema != nil {
				defs = schema.EffectiveDefs()
			}
		}
		if _, compileErr := groupdomain.CompileDynamicGroupRule(input.DynamicRule.Expression, defs); compileErr != nil {
			return r.Status422(c, contract.Problem("invalid_dynamic_group_rule", errors.Join(groupusecases.ErrInvalidDynamicGroupRule, compileErr).Error()))
		}
	}
	group, err := groupusecases.CreateGroup(c.Request().Context(), adminGroupDeps(d), groupusecases.CreateGroupInput{
		ActorUserID: actor.ID, Name: input.Name, Description: input.Description,
		Email: input.Email, Attributes: input.Attributes,
		Roles: input.Roles, MembershipType: input.MembershipType, MemberType: input.MemberType, Now: clock.Now(),
	})
	if input.DynamicRule != nil && err == nil && group.MembershipType.Effective() == groupdomain.GroupMembershipDynamic {
		_, err = groupusecases.UpdateDynamicGroupRule(c.Request().Context(), dynamicGroupDeps(d), actor.ID, group.ID, input.DynamicRule.Expression, clock.Now())
	}
	if body, ok := groupConflict(err); ok {
		return r.Status409(c, body)
	}
	if body, ok := invalidGroup(err); ok {
		return r.Status422(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status201(c, contract.JSON(toGroupSummaryResponse(group, 0)))
}

func HandleUpdateDynamicGroupRule(d Deps, c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	r := contract.UpdateDynamicGroupRule{}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	var input dynamicRuleRequest
	if err := support.DecodeJSON(c.Request(), &input); err != nil {
		return r.Status400(c, problemInvalidJSONBody)
	}
	rule, err := groupusecases.UpdateDynamicGroupRule(c.Request().Context(), dynamicGroupDeps(d), actor.ID, c.Param("group_id"), input.Expression, clock.Now())
	if body, ok := groupMissing(err); ok {
		return r.Status404(c, body)
	}
	if body, ok := groupConflict(err); ok {
		return r.Status409(c, body)
	}
	if body, ok := invalidGroup(err); ok {
		return r.Status422(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(toDynamicGroupRuleResponse(rule)))
}

func HandlePreviewDynamicGroupRule(d Deps, c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	r := contract.PreviewDynamicGroupRule{}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	var input dynamicRulePreviewRequest
	if err := support.DecodeJSON(c.Request(), &input); err != nil {
		return r.Status400(c, problemInvalidJSONBody)
	}
	preview, err := groupusecases.PreviewDynamicGroupRule(c.Request().Context(), dynamicGroupDeps(d), c.Param("group_id"), input.Expression, input.UserIDs)
	if body, ok := groupMissing(err); ok {
		return r.Status404(c, body)
	}
	if body, ok := invalidGroup(err); ok {
		return r.Status422(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(map[string]any{"results": toDynamicGroupPreviewResponses(preview)}))
}

// dynamicRuleStatusResponses は、動的な所属の規則を有効にする操作と無効にする操作の型が満たす。
type dynamicRuleStatusResponses interface {
	Status200(c *echo.Context, body contract.Body) error
	Status422(c *echo.Context, body contract.Body) error
}

func handleSetDynamicGroupRuleEnabled(d Deps, c *echo.Context, enabled bool, r dynamicRuleStatusResponses) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	rule, err := groupusecases.SetDynamicGroupRuleEnabled(c.Request().Context(), dynamicGroupDeps(d), actor.ID, c.Param("group_id"), enabled, clock.Now())
	if body, ok := invalidGroup(err); ok {
		return r.Status422(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(toDynamicGroupRuleResponse(rule)))
}

func HandleEnableDynamicGroupRule(d Deps, c *echo.Context) error {
	return handleSetDynamicGroupRuleEnabled(d, c, true, contract.EnableDynamicGroupRule{})
}

func HandleDisableDynamicGroupRule(d Deps, c *echo.Context) error {
	return handleSetDynamicGroupRuleEnabled(d, c, false, contract.DisableDynamicGroupRule{})
}

func HandleUpdateGroup(d Deps, c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	r := contract.UpdateGroup{}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	var input groupUpdateRequest
	if err := support.DecodeJSON(c.Request(), &input); err != nil {
		return r.Status400(c, problemInvalidJSONBody)
	}
	check, err := groupCondition(c, d)
	if err != nil {
		return err
	}
	group, err := groupusecases.UpdateGroup(c.Request().Context(), adminGroupDeps(d), groupusecases.UpdateGroupInput{
		CheckCurrent: check,
		ActorUserID:  actor.ID, ID: c.Param("group_id"),
		Name: input.Name, Description: input.Description,
		Email: input.Email, Attributes: input.Attributes,
		Roles: input.Roles, Now: clock.Now(),
	})
	if body, ok := groupMissing(err); ok {
		return r.Status404(c, body)
	}
	if body, ok := groupConflict(err); ok {
		return r.Status409(c, body)
	}
	if body, ok := invalidGroup(err); ok {
		return r.Status422(c, body)
	}
	if err != nil {
		return err
	}
	members, err := d.GroupRepo.ListMembersByGroup(c.Request().Context(), group.TenantID, group.ID)
	if err != nil {
		return err
	}
	view, err := groupDetail(c, d, group, members)
	if err != nil {
		return err
	}
	tag, err := support.EntityTag(view)
	if err != nil {
		return err
	}
	return r.Status200(c, contract.ETagJSON(view.Group, tag))
}

func HandleSetGroupRoleDelegation(d Deps, c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	r := contract.SetGroupRoleDelegation{}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	var input roleDelegationRequest
	if err := support.DecodeJSON(c.Request(), &input); err != nil || input.Roles == nil || input.Expression == nil {
		return r.Status400(c, contract.Problem("invalid_request", "Roles and expression are required."))
	}
	group, err := groupusecases.SetGroupRoleDelegation(c.Request().Context(), adminGroupDeps(d), groupusecases.SetGroupRoleDelegationInput{ActorUserID: actor.ID, GroupID: c.Param("group_id"), Roles: *input.Roles, Expression: *input.Expression, Now: clock.Now()})
	if body, ok := groupMissing(err); ok {
		return r.Status404(c, body)
	}
	if body, ok := invalidGroup(err); ok {
		return r.Status422(c, body)
	}
	if err != nil {
		return err
	}
	count, err := d.GroupRepo.CountMembers(c.Request().Context(), group.TenantID, group.ID)
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(toGroupSummaryResponse(group, count)))
}

func HandleDeleteGroup(d Deps, c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	r := contract.DeleteGroup{}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	check, err := groupCondition(c, d)
	if err != nil {
		return err
	}
	var checks []func(*groupdomain.Group, []*groupdomain.GroupMember, *groupdomain.DynamicGroupRule) error
	if check != nil {
		checks = append(checks, check)
	}
	err = groupusecases.DeleteGroup(c.Request().Context(), adminGroupDeps(d), actor.ID, c.Param("group_id"), clock.Now(), checks...)
	if body, ok := groupMissing(err); ok {
		return r.Status404(c, body)
	}
	if err != nil {
		return err
	}
	c.Response().Header().Set("Cache-Control", "no-store")
	return r.Status204(c, contract.NoContent())
}

func HandleAddGroupMember(d Deps, c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	r := contract.AddGroupMember{}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	err = groupusecases.AddMember(c.Request().Context(), adminGroupDeps(d), actor.ID, c.Param("group_id"), c.Param("user_sub"), clock.Now())
	if body, ok := groupMissing(err); ok {
		return r.Status404(c, body)
	}
	if body, ok := groupConflict(err); ok {
		return r.Status409(c, body)
	}
	if errors.Is(err, groupusecases.ErrGroupMemberTypeMismatch) {
		return r.Status422(c, problemMemberTypeMismatch)
	}
	if err != nil {
		return err
	}
	c.Response().Header().Set("Cache-Control", "no-store")
	return r.Status204(c, contract.NoContent())
}

func HandleRemoveGroupMember(d Deps, c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	r := contract.RemoveGroupMember{}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	err = groupusecases.RemoveMember(c.Request().Context(), adminGroupDeps(d), actor.ID, c.Param("group_id"), c.Param("user_sub"), clock.Now())
	if body, ok := groupMissing(err); ok {
		return r.Status404(c, body)
	}
	if body, ok := groupConflict(err); ok {
		return r.Status409(c, body)
	}
	if err != nil {
		return err
	}
	c.Response().Header().Set("Cache-Control", "no-store")
	return r.Status204(c, contract.NoContent())
}

// HandleAddGroupAgentMember は同じテナントの Agent をエージェントの Group へ加える (REQ-IDMANAGEMENT-117)。
func HandleAddGroupAgentMember(d Deps, c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	r := contract.AddGroupAgentMember{}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	err = groupusecases.AddAgentMember(c.Request().Context(), adminGroupDeps(d), actor.ID, c.Param("group_id"), c.Param("agent_id"), clock.Now())
	if body, ok := groupMissing(err); ok {
		return r.Status404(c, body)
	}
	if errors.Is(err, groupusecases.ErrGroupMemberTypeMismatch) {
		return r.Status422(c, problemMemberTypeMismatch)
	}
	if err != nil {
		return err
	}
	c.Response().Header().Set("Cache-Control", "no-store")
	return r.Status204(c, contract.NoContent())
}

// HandleRemoveGroupAgentMember は Agent をエージェントの Group から外す (REQ-IDMANAGEMENT-117)。
func HandleRemoveGroupAgentMember(d Deps, c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	r := contract.RemoveGroupAgentMember{}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	err = groupusecases.RemoveAgentMember(c.Request().Context(), adminGroupDeps(d), actor.ID, c.Param("group_id"), c.Param("agent_id"), clock.Now())
	if body, ok := groupMissing(err); ok {
		return r.Status404(c, body)
	}
	if errors.Is(err, groupusecases.ErrGroupMemberTypeMismatch) {
		return r.Status422(c, problemMemberTypeMismatch)
	}
	if err != nil {
		return err
	}
	c.Response().Header().Set("Cache-Control", "no-store")
	return r.Status204(c, contract.NoContent())
}

func HandleListUserGroups(d Deps, c *echo.Context) error {
	r := contract.ListUserGroups{}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	tenantID := support.RequestTenantID(c)
	sub := c.Param("sub")
	// カーソルはテナントと対象 User に縛る。パスパラメータは URL クエリに出ないので
	// query hash の側へ含める。
	queryHash := "ListUserGroups;sub=" + sub
	page, err := support.ParsePageRequest(c, d.PaginationCodec, tenantID, queryHash,
		listGroupsDefaultLimit, listGroupsMaxLimit)
	if err != nil {
		return r.Status400(c, contract.Problem("invalid_request",
			"The cursor or limit is invalid, expired, or does not match this tenant and user. Start again from the first page."))
	}
	view, err := groupusecases.UserGroups(c.Request().Context(), adminGroupDeps(d), sub,
		groupusecases.UserGroupPage{
			AfterName: page.AfterPrimary,
			AfterID:   page.AfterID,
			Backward:  page.Direction == support.PageBackward,
			Limit:     page.Limit + 1,
		})
	if body, ok := groupMissing(err); ok {
		return r.Status404(c, body)
	}
	if err != nil {
		return err
	}
	pageGroups, hasPrevious, hasNext := support.TrimPage(view.Groups, page)
	var firstName, firstID, lastName, lastID string
	if len(pageGroups) > 0 {
		firstName, firstID = pageGroups[0].Name, pageGroups[0].ID
		lastName, lastID = pageGroups[len(pageGroups)-1].Name, pageGroups[len(pageGroups)-1].ID
	}
	if err := support.SetPageLinks(c, d.PaginationCodec, d.Issuer, tenantID, queryHash,
		firstName, firstID, lastName, lastID, hasPrevious, hasNext, page.CurrentPage); err != nil {
		return err
	}
	groups := make([]groupSummaryResponse, len(pageGroups))
	for i, group := range pageGroups {
		count, err := d.GroupRepo.CountMembers(c.Request().Context(), group.TenantID, group.ID)
		if err != nil {
			return err
		}
		groups[i] = toGroupSummaryResponse(group, count)
	}
	sources := make([]roleAssignmentSource, len(view.RoleSources))
	for i, source := range view.RoleSources {
		groups := make([]roleSourceGroup, len(source.Groups))
		for j, group := range source.Groups {
			groups[j] = roleSourceGroup{ID: group.ID, Name: group.Name}
		}
		sources[i] = roleAssignmentSource{Role: source.Role, Direct: source.Direct, Groups: groups, AdditionalGroupCount: source.Additional}
	}
	return r.Status200(c, contract.JSON(userGroupsResponse{
		Groups:         groups,
		DirectRoles:    view.DirectRoles,
		GroupRoles:     view.GroupRoles,
		EffectiveRoles: view.EffectiveRoles,
		RoleSources:    sources,
	}))
}

func adminGroupDeps(d Deps) groupusecases.AdminGroupDeps {
	return groupusecases.AdminGroupDeps{
		GroupRepo: d.GroupRepo, UserRepo: d.UserRepo, Emit: d.LegacyEmit(), QuotaRepo: d.QuotaRepo,
		GroupAttrSchemaRepo:  d.GroupAttrSchemaRepo,
		RoleDefinitions:      d.RoleDefinitions,
		ProvisioningNotifier: d.GroupProvisioningNotifier,
		AgentRepo:            d.AgentRepo,
	}
}

func dynamicGroupDeps(d Deps) groupusecases.DynamicGroupDeps {
	return groupusecases.DynamicGroupDeps{
		GroupRepo: d.GroupRepo, UserRepo: d.UserRepo, SchemaRepo: d.AttrSchemaRepo, Rules: d.DynamicRules, Emit: d.LegacyEmit(),
	}
}

func toGroupMemberResponses(ctx context.Context, d Deps, members []*groupdomain.GroupMember) []groupMemberResponse {
	out := make([]groupMemberResponse, len(members))
	for i, member := range members {
		username := member.UserID
		if user, err := d.UserRepo.FindBySub(ctx, member.UserID); err == nil && user != nil {
			username = user.PreferredUsername
		}
		out[i] = groupMemberResponse{UserID: member.UserID, PreferredUsername: username, Source: member.Source.Effective(), RuleVersion: member.RuleVersion, CreatedAt: member.CreatedAt}
	}
	return out
}

func toGroupSummaryResponse(group *groupdomain.Group, memberCount int) groupSummaryResponse {
	attributes := group.Attributes
	if attributes == nil {
		attributes = map[string]userdomain.AttributeValue{}
	}
	return groupSummaryResponse{
		ID: group.ID, TenantID: group.TenantID, Name: group.Name, Description: group.Description,
		Email: group.Email, Attributes: httpdeps.ToAttributeValuesResponse(attributes),
		Roles: slices.Clone(group.Roles), MemberCount: memberCount,
		UpstreamManaged: group.UpstreamManaged, RoleDelegation: toGroupRoleDelegationResponse(group.RoleDelegation),
		MembershipType: group.MembershipType.Effective(), MemberType: group.MemberType.Effective(), CreatedAt: group.CreatedAt, UpdatedAt: group.UpdatedAt,
	}
}

// effectiveRoles は actor の有効ロール (user.roles ∪ 所属 group.roles) を返す。
// GroupRepo 未配線時は user.roles をそのまま返し、後方互換を保つ。

// withEffectiveRoles は user のコピーに有効ロールを載せて返す。
// admin actor を解決する各経路 (settings / role policy / key / audit) が
// グループ由来ロールを一貫して評価できるようにする。
