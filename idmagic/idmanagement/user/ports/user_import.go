package ports

import (
	"context"
	"errors"
	"time"

	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
)

// EffectiveUserAttributeSchemaReader supplies the attribute definitions that
// may appear as attr:<key> (builtin) or custom:<key> (tenant-defined) columns
// without exposing Tenancy internals to the User import use case.
type EffectiveUserAttributeSchemaReader interface {
	EffectiveUserAttributeDefs(ctx context.Context, tenantID string) ([]userdomain.UserAttributeDef, error)
}

// UserSourceOwnershipGuard resolves source ownership in batches. A missing or
// failed guard is interpreted fail-closed by the import planner.
type UserSourceOwnershipGuard interface {
	SourceManagedUserIDs(ctx context.Context, tenantID string, userIDs []string) (map[string]bool, error)
}

// UserImportRowMutation is the complete atomic write set for one accepted CSV
// row. The adapter commits the aggregate, password history/quota side effects,
// and audit event in one transaction.
type UserImportRowMutation struct {
	Before              *userdomain.User
	After               *userdomain.User
	Changed             []string
	ActorUserID         string
	AuditEventType      string
	PasswordHistoryHash string
	ConsumesUserQuota   bool
	Now                 time.Time
}

type UserImportRowCommitter interface {
	// CommitUserImportRow は一行を確定し、保存した User を返す。Before がある行は、固定して読み直した User に、
	// Before から After へ変わった項目だけを当てる。その User が消えていれば ErrImportTargetChanged を返す。
	CommitUserImportRow(ctx context.Context, mutation UserImportRowMutation) (*userdomain.User, error)
}

// ErrImportTargetChanged は、計画した後に対象が消えたか、計画と両立しない形に変わったことを表す。
var ErrImportTargetChanged = errors.New("the import target changed after planning")
