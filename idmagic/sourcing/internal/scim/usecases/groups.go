package usecases

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"slices"
	"time"

	groupdomain "github.com/ambi/idmagic/idmagic/idmanagement/group/domain"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	scimdomain "github.com/ambi/idmagic/idmagic/sourcing/internal/scim/domain"
)

func (u *Usecases) CreateGroup(ctx context.Context, tenantID string, body map[string]any) (map[string]any, error) {
	w, err := scimdomain.ParseGroupWrite(body)
	if err != nil {
		return nil, err
	}

	existing, err := u.findGroupByDisplayName(ctx, tenantID, w.DisplayName)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return nil, fmt.Errorf("%w: displayName %q already exists", ErrDuplicate, w.DisplayName)
	}

	memberUserIDs, err := u.resolveMemberUserIDs(ctx, tenantID, w.MemberScimIDs)
	if err != nil {
		return nil, err
	}

	scimIDBytes := make([]byte, 16)
	if _, err := rand.Read(scimIDBytes); err != nil {
		return nil, err
	}
	scimID := hex.EncodeToString(scimIDBytes)

	now := clock.Now()
	group := &groupdomain.Group{
		TenantID:  tenantID,
		Name:      w.DisplayName,
		Roles:     []string{},
		CreatedAt: now,
		UpdatedAt: now,
	}

	group, err = u.Writes.CreateGroup(ctx, scimID, group, memberUserIDs)
	if err != nil {
		return nil, err
	}

	return u.toScimGroup(ctx, group, scimID)
}

func (u *Usecases) GetGroup(ctx context.Context, tenantID, scimID string) (map[string]any, error) {
	ref, err := u.ScimRepo.FindGroupRefByScimID(ctx, tenantID, scimID)
	if err != nil {
		return nil, err
	}
	if ref == nil {
		return nil, ErrNotFound
	}

	group, err := u.GroupRepo.FindByID(ctx, tenantID, ref.GroupID)
	if err != nil {
		return nil, err
	}
	if group == nil {
		return nil, ErrNotFound
	}

	return u.toScimGroup(ctx, group, scimID)
}

func (u *Usecases) ListGroups(ctx context.Context, tenantID string, query ListQuery) (ListResult, error) {
	groups, err := u.GroupRepo.ListAll(ctx, tenantID)
	if err != nil {
		return ListResult{}, err
	}

	var expr scimdomain.FilterExpr
	if query.Filter != "" {
		expr, err = scimdomain.ParseFilter(query.Filter, scimdomain.GroupFilterAttributes)
		if err != nil {
			return ListResult{}, err
		}
	}

	var matched []map[string]any
	for _, g := range groups {
		ref, err := u.ScimRepo.FindGroupRefByGroupID(ctx, tenantID, g.ID)
		if err != nil {
			return ListResult{}, err
		}
		scimID := g.ID
		if ref != nil {
			scimID = ref.ScimID
		}

		if expr != nil {
			attrs := groupFilterAttrs(g, scimID)
			// メンバーの読み出しはメンバーごとに読むので、filter が参照するときだけ載せる。
			if scimdomain.FilterReferences(expr, "members") {
				if attrs["members"], err = u.scimGroupMembers(ctx, g); err != nil {
					return ListResult{}, err
				}
			}
			if !expr.Matches(attrs) {
				continue
			}
		}

		scimGrp, err := u.toScimGroup(ctx, g, scimID)
		if err != nil {
			return ListResult{}, err
		}
		matched = append(matched, scimGrp)
	}

	return paginate(matched, query)
}

// groupFilterAttrs flattens a Group into the lower-cased attribute map
// domain.GroupFilterAttributes expects.
func groupFilterAttrs(group *groupdomain.Group, scimID string) map[string]any {
	return map[string]any{
		"displayname":       group.Name,
		"id":                scimID,
		"meta.created":      group.CreatedAt.Format(time.RFC3339),
		"meta.lastmodified": group.UpdatedAt.Format(time.RFC3339),
	}
}

// findGroupByDisplayName scans the tenant's groups for a displayName
// collision. GroupRepository has no indexed lookup by name, so this is
// O(n) in tenant group count; acceptable at the usecase layer (ListGroups
// already does a full tenant scan for every request).
func (u *Usecases) findGroupByDisplayName(ctx context.Context, tenantID, displayName string) (*groupdomain.Group, error) {
	groups, err := u.GroupRepo.ListAll(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	for _, g := range groups {
		if g.Name == displayName {
			return g, nil
		}
	}
	return nil, nil //nolint:nilnil // 契約: 見つからない場合は (nil, nil) (GroupRepo の Find* と同一)。
}

// resolveMemberUserIDs resolves every SCIM member id to an internal User id
// before any write happens (validate-first). An unresolvable
// member is a *domain.MutationError (invalidValue); the caller has not yet
// touched persistence at that point.
func (u *Usecases) resolveMemberUserIDs(ctx context.Context, tenantID string, scimIDs []string) ([]string, error) {
	userIDs := make([]string, 0, len(scimIDs))
	for _, scimID := range scimIDs {
		userID, err := u.resolveLiveUserID(ctx, tenantID, "member", scimID)
		if err != nil {
			return nil, err
		}
		userIDs = append(userIDs, userID)
	}
	return userIDs, nil
}

// memberUserIDs は、Group のいまのメンバーの User ID を返す。
func (u *Usecases) memberUserIDs(ctx context.Context, tenantID, groupID string) ([]string, error) {
	members, err := u.GroupRepo.ListMembersByGroup(ctx, tenantID, groupID)
	if err != nil {
		return nil, err
	}
	userIDs := make([]string, len(members))
	for i, member := range members {
		userIDs[i] = member.UserID
	}
	return userIDs, nil
}

// changeGroup は、Group の属性と、before から after へのメンバーの差を一緒に確定する。
func (u *Usecases) changeGroup(ctx context.Context, group *groupdomain.Group, before, after []string) (*groupdomain.Group, error) {
	return u.Writes.ChangeGroup(ctx, group, missingFrom(before, after), missingFrom(after, before))
}

// missingFrom は、ids のうち known にないものを、重複を除いて返す。
func missingFrom(known, ids []string) []string {
	seen := make(map[string]struct{}, len(known))
	for _, id := range known {
		seen[id] = struct{}{}
	}
	var missing []string
	for _, id := range ids {
		if _, ok := seen[id]; !ok {
			seen[id] = struct{}{}
			missing = append(missing, id)
		}
	}
	return missing
}

// withoutMembers は、value が指すメンバーを userIDs から除く。User へ解決できない値は、
// 外した後の状態がすでに満たされているので無視する。
func (u *Usecases) withoutMembers(ctx context.Context, tenantID string, userIDs []string, value any) ([]string, error) {
	scimIDs, err := groupMemberScimIDs(value)
	if err != nil {
		return nil, err
	}
	return u.withoutScimIDs(ctx, tenantID, userIDs, scimIDs)
}

// withoutSelected は、userIDs のうち members[...] の選択に一致するものだけを除く
// (RFC7644-VALUE-PATH)。一致するメンバーがなければ何もしない。
func (u *Usecases) withoutSelected(ctx context.Context, tenantID string, userIDs []string, sel *scimdomain.ValueSelection) ([]string, error) {
	members, err := u.scimMembers(ctx, tenantID, userIDs)
	if err != nil {
		return nil, err
	}
	return u.withoutScimIDs(ctx, tenantID, userIDs, scimdomain.SelectMembers(members, sel))
}

func (u *Usecases) withoutScimIDs(ctx context.Context, tenantID string, userIDs, scimIDs []string) ([]string, error) {
	var removed []string
	for _, scimID := range scimIDs {
		userRef, err := u.ScimRepo.FindUserRefByScimID(ctx, tenantID, scimID)
		if err != nil {
			return nil, err
		}
		if userRef != nil {
			removed = append(removed, userRef.UserID)
		}
	}
	return missingFrom(removed, userIDs), nil
}

func groupMemberScimIDs(value any) ([]string, error) {
	return scimdomain.ParseGroupMemberScimIDs(value)
}

// UpdateGroup implements PUT full-replace semantics: displayName
// is required, and members omitted from the body clears the group's
// membership. Uniqueness and member resolvability are validated before any
// write.
func (u *Usecases) UpdateGroup(ctx context.Context, tenantID, scimID string, body map[string]any) (map[string]any, error) {
	ref, err := u.ScimRepo.FindGroupRefByScimID(ctx, tenantID, scimID)
	if err != nil {
		return nil, err
	}
	if ref == nil {
		return nil, ErrNotFound
	}

	group, err := u.GroupRepo.FindByID(ctx, tenantID, ref.GroupID)
	if err != nil {
		return nil, err
	}
	if group == nil {
		return nil, ErrNotFound
	}

	w, err := scimdomain.ParseGroupWrite(body)
	if err != nil {
		return nil, err
	}
	if w.DisplayName != group.Name {
		if existing, err := u.findGroupByDisplayName(ctx, tenantID, w.DisplayName); err != nil {
			return nil, err
		} else if existing != nil && existing.ID != group.ID {
			return nil, fmt.Errorf("%w: displayName %q already exists", ErrDuplicate, w.DisplayName)
		}
	}

	targetUserIDs, err := u.resolveMemberUserIDs(ctx, tenantID, w.MemberScimIDs)
	if err != nil {
		return nil, err
	}

	currentUserIDs, err := u.memberUserIDs(ctx, tenantID, group.ID)
	if err != nil {
		return nil, err
	}
	group.Name = w.DisplayName
	group.UpdatedAt = clock.Now()
	group, err = u.changeGroup(ctx, group, currentUserIDs, targetUserIDs)
	if err != nil {
		return nil, err
	}

	return u.toScimGroup(ctx, group, scimID)
}

// PatchGroup applies RFC 7644 §3.5.2 operations validated by
// domain.ParseGroupPatchOps. Every add/replace member reference is
// resolved before any operation is applied (validate-first), and the result of
// all operations is committed at once.
func (u *Usecases) PatchGroup(ctx context.Context, tenantID, scimID string, body map[string]any) (map[string]any, error) {
	ref, err := u.ScimRepo.FindGroupRefByScimID(ctx, tenantID, scimID)
	if err != nil {
		return nil, err
	}
	if ref == nil {
		return nil, ErrNotFound
	}

	group, err := u.GroupRepo.FindByID(ctx, tenantID, ref.GroupID)
	if err != nil {
		return nil, err
	}
	if group == nil {
		return nil, ErrNotFound
	}

	ops, err := scimdomain.ParseGroupPatchOps(scimID, body)
	if err != nil {
		return nil, err
	}

	resolvedMembers := make([][]string, len(ops))
	for i, op := range ops {
		if op.Attr != scimdomain.GroupAttrMembers || (op.Op != "add" && op.Op != "replace") {
			continue
		}
		scimIDs, err := groupMemberScimIDs(op.Value)
		if err != nil {
			return nil, err
		}
		userIDs, err := u.resolveMemberUserIDs(ctx, tenantID, scimIDs)
		if err != nil {
			return nil, err
		}
		resolvedMembers[i] = userIDs
	}

	currentUserIDs, err := u.memberUserIDs(ctx, tenantID, group.ID)
	if err != nil {
		return nil, err
	}
	targetUserIDs := currentUserIDs
	for i, op := range ops {
		targetUserIDs, err = u.applyGroupPatchOp(ctx, tenantID, group, targetUserIDs, op, resolvedMembers[i])
		if err != nil {
			return nil, err
		}
	}

	group.UpdatedAt = clock.Now()
	group, err = u.changeGroup(ctx, group, currentUserIDs, targetUserIDs)
	if err != nil {
		return nil, err
	}

	return u.toScimGroup(ctx, group, scimID)
}

// applyGroupPatchOp は、一つの操作を group の属性と members へ当て、当てた後のメンバーを返す。保存はしない。
func (u *Usecases) applyGroupPatchOp(ctx context.Context, tenantID string, group *groupdomain.Group, members []string, op scimdomain.GroupPatchOp, resolvedUserIDs []string) ([]string, error) {
	switch op.Attr {
	case scimdomain.GroupAttrDisplayName:
		if op.Op == "remove" {
			return nil, scimdomain.NewMutationError("invalidValue", "displayName cannot be removed")
		}
		displayName, _ := op.Value.(string)
		if displayName == "" {
			return nil, scimdomain.NewMutationError("invalidValue", "displayName value must be a non-empty string")
		}
		if displayName != group.Name {
			existing, err := u.findGroupByDisplayName(ctx, tenantID, displayName)
			if err != nil {
				return nil, err
			}
			if existing != nil && existing.ID != group.ID {
				return nil, fmt.Errorf("%w: displayName %q already exists", ErrDuplicate, displayName)
			}
		}
		group.Name = displayName
	case scimdomain.GroupAttrMembers:
		switch op.Op {
		case "add":
			return slices.Concat(members, resolvedUserIDs), nil
		case "remove":
			if op.Selection != nil {
				return u.withoutSelected(ctx, tenantID, members, op.Selection)
			}
			return u.withoutMembers(ctx, tenantID, members, op.Value)
		case "replace":
			return resolvedUserIDs, nil
		}
	}
	return members, nil
}

func (u *Usecases) DeleteGroup(ctx context.Context, tenantID, scimID string) error {
	ref, err := u.ScimRepo.FindGroupRefByScimID(ctx, tenantID, scimID)
	if err != nil {
		return err
	}
	if ref == nil {
		return ErrNotFound
	}

	if err := u.Writes.DeleteGroup(ctx, tenantID, ref.GroupID, clock.Now()); err != nil {
		return err
	}
	return u.ScimRepo.DeleteGroupRef(ctx, tenantID, scimID)
}

func (u *Usecases) toScimGroup(ctx context.Context, group *groupdomain.Group, scimID string) (map[string]any, error) {
	scimMembers, err := u.scimGroupMembers(ctx, group)
	if err != nil {
		return nil, err
	}

	var updatedStr string
	if !group.UpdatedAt.IsZero() {
		updatedStr = group.UpdatedAt.Format(time.RFC3339)
	}

	return map[string]any{
		"schemas":     []string{"urn:ietf:params:scim:schemas:core:2.0:Group"},
		"id":          scimID,
		"displayName": group.Name,
		"members":     scimMembers,
		"meta": map[string]any{
			"resourceType": "Group",
			"created":      group.CreatedAt.Format(time.RFC3339),
			"lastModified": updatedStr,
			"location":     "/scim/v2/Groups/" + scimID,
		},
	}, nil
}

// scimGroupMembers は Group のメンバーを SCIM の members の要素の列として返す。応答、filter の
// members[...]、PATCH の members[...] の remove は、この同じ列を見る。
func (u *Usecases) scimGroupMembers(ctx context.Context, group *groupdomain.Group) ([]map[string]any, error) {
	userIDs, err := u.memberUserIDs(ctx, group.TenantID, group.ID)
	if err != nil {
		return nil, err
	}
	return u.scimMembers(ctx, group.TenantID, userIDs)
}

func (u *Usecases) scimMembers(ctx context.Context, tenantID string, userIDs []string) ([]map[string]any, error) {
	scimMembers := []map[string]any{}
	for _, userID := range userIDs {
		// 削除済みの member は出さない (RFC7644-DELETE-SEMANTICS)。membership の
		// 行そのものは残るので、判定は射影の側で行う。member 1 件ごとの読み取りが
		// 増えるが、1 回の Group 応答あたりの member 数は SCIM の同期単位に収まる。
		member, err := u.liveUserByID(ctx, userID)
		if err != nil {
			return nil, err
		}
		if member == nil {
			continue
		}

		ref, err := u.ScimRepo.FindUserRefByUserID(ctx, tenantID, userID)
		userScimID := userID
		if err == nil && ref != nil {
			userScimID = ref.ScimID
		}
		scimMembers = append(scimMembers, map[string]any{
			"value":   userScimID,
			"display": userID,
			"type":    "User",
		})
	}
	return scimMembers, nil
}
