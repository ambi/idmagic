package ports

import (
	"context"
	"time"

	groupdomain "github.com/ambi/idmagic/idmagic/idmanagement/group/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
)

// IdentityWrites は投影済みの属性を所有者の規則で保存する。
// 作成は SCIM の対応表も一緒に確定し、呼び出し側で作り直しや取り消しをしない。
type IdentityWrites interface {
	CreateUser(ctx context.Context, ref ScimUserRef, user *userdomain.User) (*userdomain.User, error)
	UpdateUser(ctx context.Context, user *userdomain.User) (*userdomain.User, error)
	UpdateUserSourceAnchor(ctx context.Context, ref ScimUserRef, user *userdomain.User) (*userdomain.User, error)
	CreateGroup(ctx context.Context, scimID string, group *groupdomain.Group, members []string) (*groupdomain.Group, error)
	// ChangeGroup は、Group の属性の変更と、remove の User の除外、add の User の追加を一緒に確定する。
	// どれかを保存できなければ、すべて元のまま残す。
	ChangeGroup(ctx context.Context, group *groupdomain.Group, add, remove []string) (*groupdomain.Group, error)
	DeleteGroup(ctx context.Context, tenantID, groupID string, now time.Time) error
}
