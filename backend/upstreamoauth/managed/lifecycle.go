package managed

import (
	"context"
	"time"

	idmdomain "github.com/ambi/idmagic/backend/idmanagement/domain"
	"github.com/ambi/idmagic/backend/shared/spec"
	"github.com/ambi/idmagic/backend/upstreamoauth"
)

type UserChange struct {
	TenantID, UserID, Status string
	At                       time.Time
}

// IdentityChange は IdMagic の利用者のライフサイクルを接続の状態へ変換する。
func IdentityChange(event spec.DomainEvent) (UserChange, bool) {
	switch e := event.(type) {
	case *idmdomain.UserDisabled:
		return UserChange{e.TenantID, e.TargetUserID, "disabled", e.At}, true
	case *idmdomain.UserSoftDeleted:
		return UserChange{e.TenantID, e.TargetUserID, "disabled", e.At}, true
	case *idmdomain.UserEnabled:
		return UserChange{e.TenantID, e.TargetUserID, "active", e.At}, true
	case *idmdomain.UserRestored:
		return UserChange{e.TenantID, e.TargetUserID, "active", e.At}, true
	case *idmdomain.UserDeleted:
		return UserChange{e.TenantID, e.TargetUserID, "purged", e.At}, true
	default:
		return UserChange{}, false
	}
}

func ApplyUserChange(ctx context.Context, module upstreamoauth.Module, change UserChange) error {
	if module.Lifecycle == nil {
		return nil
	}
	return module.Lifecycle.Apply(ctx, change.TenantID, change.UserID, change.Status, change.At)
}
