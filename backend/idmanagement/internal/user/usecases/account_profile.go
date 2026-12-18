package usecases

// エンドユーザ自身によるプロフィール参照・編集 (self-service)。
// SCL の IdManagement モジュールが所有する self インターフェース:
// GetUserProfile / UpdateUserProfile。actor.sub == target.sub を前提とし、
// 編集できるのは editable_by_user=true の属性と表示名のみ (status / roles /
// organization は admin 専用、affected_guarantees)。

import (
	"context"
	"errors"
	"maps"
	"reflect"
	"time"

	idmdomain "github.com/ambi/idmagic/backend/idmanagement/domain"
	idmusecases "github.com/ambi/idmagic/backend/idmanagement/internal/usecases"
	userdomain "github.com/ambi/idmagic/backend/idmanagement/user/domain"
	userports "github.com/ambi/idmagic/backend/idmanagement/user/ports"
	"github.com/ambi/idmagic/backend/shared/spec"
	tenantports "github.com/ambi/idmagic/backend/tenancy/ports"
)

// ErrAttributeNotEditable は self-service で editable_by_user=false の属性を
// 変更しようとした場合に返る。
var ErrAttributeNotEditable = errors.New("attribute is not user-editable")

type AccountProfileDeps struct {
	UserRepo       userports.UserRepository
	AttrSchemaRepo userports.TenantUserAttributeSchemaRepository
	Emit           func(spec.DomainEvent) error
}

// GetUserProfile は呼び出しユーザ自身のプロフィールと実効属性定義を返す。
// 返した定義は handler 側で self 可視属性の絞り込み・編集可能属性の提示に使う。
func GetUserProfile(
	ctx context.Context, deps AccountProfileDeps, sub string,
) (*userdomain.User, []userdomain.UserAttributeDef, error) {
	user, err := loadSelf(ctx, deps.UserRepo, sub)
	if err != nil {
		return nil, nil, err
	}
	defs, err := effectiveUserAttributeDefs(ctx, deps.AttrSchemaRepo, user.TenantID)
	if err != nil {
		return nil, nil, err
	}
	return user, defs, nil
}

type UpdateUserProfileInput struct {
	Sub        string
	Name       *string
	GivenName  *string
	FamilyName *string
	// Attributes は editable_by_user=true の属性の部分更新 (指定 key のみ upsert)。
	// 未指定 key は現状維持。admin 管理属性は保持される。
	Attributes *map[string]userdomain.AttributeValue
	Now        time.Time
}

// UpdateUserProfile は呼び出しユーザ自身の表示名と編集可能属性を更新する。
// 属性は全置換ではなく key 単位の merge とし、editable_by_user=false の key は拒否する。
func UpdateUserProfile(
	ctx context.Context, deps AccountProfileDeps, in UpdateUserProfileInput,
) (*userdomain.User, []userdomain.UserAttributeDef, error) {
	user, err := loadSelf(ctx, deps.UserRepo, in.Sub)
	if err != nil {
		return nil, nil, err
	}
	defs, err := effectiveUserAttributeDefs(ctx, deps.AttrSchemaRepo, user.TenantID)
	if err != nil {
		return nil, nil, err
	}

	changed := []string{}
	now := idmusecases.NormalizedNow(in.Now)
	updated, err := deps.UserRepo.Update(ctx, user.ID, func(current *userdomain.User) (bool, error) {
		if current.TenantID != user.TenantID {
			return false, idmusecases.ErrUserNotFound
		}
		if in.Name != nil && !idmusecases.EqualOptionalString(current.Name, in.Name) {
			current.Name = in.Name
			changed = append(changed, "name")
		}
		if in.GivenName != nil && !idmusecases.EqualOptionalString(current.GivenName, in.GivenName) {
			current.GivenName = in.GivenName
			changed = append(changed, "given_name")
		}
		if in.FamilyName != nil && !idmusecases.EqualOptionalString(current.FamilyName, in.FamilyName) {
			current.FamilyName = in.FamilyName
			changed = append(changed, "family_name")
		}
		if in.Attributes != nil {
			merged, err := mergeEditableAttributes(current.Attributes, *in.Attributes, defs)
			if err != nil {
				return false, err
			}
			if !maps.EqualFunc(current.Attributes, merged, func(before, after userdomain.AttributeValue) bool {
				return reflect.DeepEqual(before, after)
			}) {
				current.Attributes = merged
				changed = append(changed, "attributes")
			}
		}
		if len(changed) == 0 {
			return false, nil
		}
		current.UpdatedAt = now
		return true, current.Validate()
	})
	if err != nil {
		return nil, nil, err
	}
	if updated == nil {
		return nil, nil, idmusecases.ErrUserNotFound
	}
	if len(changed) == 0 {
		return updated, defs, nil
	}
	// self 編集は actorUserID == targetUserID。changedFields の粒度で記録する。
	if err := idmusecases.AdminEmit(deps.Emit, &idmdomain.UserUpdated{
		At: now, TenantID: user.TenantID, ActorUserID: user.ID, TargetUserID: user.ID, ChangedFields: changed,
	}); err != nil {
		return nil, nil, err
	}
	return updated, defs, nil
}

func loadSelf(ctx context.Context, repo userports.UserRepository, sub string) (*userdomain.User, error) {
	user, err := repo.FindBySub(ctx, sub)
	if err != nil {
		return nil, err
	}
	if user == nil || user.TenantID != tenantports.TenantID(ctx) {
		return nil, idmusecases.ErrUserNotFound
	}
	return user, nil
}

// mergeEditableAttributes は既存属性を保ったまま、editable_by_user=true の key だけを
// 上書きする。未定義 key は ErrInvalidAttribute、編集不可 key は ErrAttributeNotEditable。
func mergeEditableAttributes(
	current map[string]userdomain.AttributeValue,
	patch map[string]userdomain.AttributeValue,
	defs []userdomain.UserAttributeDef,
) (map[string]userdomain.AttributeValue, error) {
	byKey := make(map[string]userdomain.UserAttributeDef, len(defs))
	for _, def := range defs {
		byKey[def.Key] = def
	}
	merged := make(map[string]userdomain.AttributeValue, len(current)+len(patch))
	maps.Copy(merged, current)
	for key, value := range patch {
		def, ok := byKey[key]
		if !ok {
			return nil, errors.Join(ErrInvalidAttribute, errors.New("attribute "+key+" is not defined"))
		}
		if !def.EditableByUser {
			return nil, errors.Join(ErrAttributeNotEditable, errors.New("attribute "+key+" is admin-managed"))
		}
		if err := userdomain.ValidateAttributeValue(value, def); err != nil {
			return nil, errors.Join(ErrInvalidAttribute, err)
		}
		merged[key] = value
	}
	return merged, nil
}

// SelfReadableAttributes は self が読める属性 (self_readable / claim_exposed) の値だけを
// 抽出する。private / admin_readable は除外する。
func SelfReadableAttributes(
	attributes map[string]userdomain.AttributeValue, defs []userdomain.UserAttributeDef,
) map[string]userdomain.AttributeValue {
	visibility := make(map[string]idmdomain.AttrVisibility, len(defs))
	for _, def := range defs {
		visibility[def.Key] = def.Visibility
	}
	out := map[string]userdomain.AttributeValue{}
	for key, value := range attributes {
		switch visibility[key] {
		case idmdomain.AttrVisibilitySelfReadable, idmdomain.AttrVisibilityClaimExposed:
			out[key] = value
		}
	}
	return out
}

// SelfReadableAttributeDefs は self が読める属性定義を返す。
func SelfReadableAttributeDefs(defs []userdomain.UserAttributeDef) []userdomain.UserAttributeDef {
	out := []userdomain.UserAttributeDef{}
	for _, def := range defs {
		switch def.Visibility {
		case idmdomain.AttrVisibilitySelfReadable, idmdomain.AttrVisibilityClaimExposed:
			out = append(out, def)
		}
	}
	return out
}

// EditableAttributeDefs は self が編集できる属性定義 (editable_by_user=true) を返す。
func EditableAttributeDefs(defs []userdomain.UserAttributeDef) []userdomain.UserAttributeDef {
	out := []userdomain.UserAttributeDef{}
	for _, def := range defs {
		if def.EditableByUser {
			out = append(out, def)
		}
	}
	return out
}
