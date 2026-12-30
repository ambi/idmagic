// Package ports は、Directory Connector の取り込みが組み立て地点に求める書き込みの契約を定める。
package ports

import (
	"context"
	"errors"
	"time"

	groupdomain "github.com/ambi/idmagic/idmagic/idmanagement/group/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
)

// UserCorrelation は、Connector と外部の不変 ID の組から内部の User への対応である。
// LastSeenRunID は、この対応が最後に現れた取り込みの実行の ID である。
type UserCorrelation struct {
	TenantID      string
	ConnectorID   string
	ExternalID    string
	UserID        string
	LastSeenRunID string
	ADObjectSID   string
}

// CorrelationWriter は、User の作成と同じトランザクションで対応を保存する。
type CorrelationWriter interface {
	SaveUserCorrelation(ctx context.Context, correlation UserCorrelation) error
}

// GroupCorrelation は、Connector と外部の不変 ID の組から内部の Group への対応である。
type GroupCorrelation struct {
	TenantID      string
	ConnectorID   string
	ExternalID    string
	GroupID       string
	LastSeenRunID string
}

// GroupCorrelationWriter は、Group の作成と同じトランザクションで対応を保存する。同じ Connector と
// 外部の不変 ID の対応があれば置き換える。前の Group を削除した後に作り直した Group を指すためで、前の対応は引き継がない。
type GroupCorrelationWriter interface {
	SaveGroupCorrelation(ctx context.Context, correlation GroupCorrelation) error
}

// IdentityWrites は投影済みの属性を所有者の規則で保存する。
// CreateUser と CreateGroup は作った ID を correlation に入れ、対応を一緒に確定する。
type IdentityWrites interface {
	CreateUser(ctx context.Context, correlation UserCorrelation, user *userdomain.User) (*userdomain.User, error)
	UpdateUser(ctx context.Context, user *userdomain.User) (*userdomain.User, error)
	CreateGroup(ctx context.Context, correlation GroupCorrelation, group *groupdomain.Group) (*groupdomain.Group, error)
	RenameGroup(ctx context.Context, tenantID, groupID, name string, now time.Time) error
	SetGroupMembership(ctx context.Context, tenantID, groupID, userID string, present bool, now time.Time) (bool, error)
	DeleteGroup(ctx context.Context, tenantID, groupID string, now time.Time) error
}

// UserLifecycle は、取り込みが User を止める、再開する、削除を予約するときに通す IdManagement の操作である。
type UserLifecycle interface {
	SetUserDisabled(ctx context.Context, tenantID, userID string, disabled bool, now time.Time) (changed bool, err error)
	ScheduleUserDeletion(ctx context.Context, tenantID, userID string, now time.Time) error
}

// IdentityWrites が User の作成と変更を拒否する理由。使用量の超過は IsQuotaExceeded を持つエラーで返す。
var (
	ErrUsernameConflict = errors.New("directory ingestion: username conflict")
	ErrEmailConflict    = errors.New("directory ingestion: email conflict")
	ErrInvalidAttribute = errors.New("directory ingestion: invalid attribute")
	// ErrAttributeConflict は、unique の属性の値をほかの User が持っていることを表す。
	ErrAttributeConflict = errors.New("directory ingestion: unique attribute conflict")
	// ErrGroupNameConflict は、同じ名前の Group が同じテナントにあることを表す。
	ErrGroupNameConflict = errors.New("directory ingestion: group name conflict")
)
