package ports

import (
	"context"
	"errors"
	"time"

	idmdomain "github.com/ambi/idmagic/backend/idmanagement/domain"
)

// ErrRoleDefinitionNotFound は、テナントに指定した ID の定義がないときに返る。
var ErrRoleDefinitionNotFound = errors.New("role definition not found")

// RoleDefinitionRepository はテナントが作ったロールの定義を保存する。組み込みの定義は保存しない。
type RoleDefinitionRepository interface {
	// List はテナントが作った定義を名前の昇順で返す。
	List(ctx context.Context, tenantID string) ([]idmdomain.RoleDefinition, error)
	// Create は同じテナントの作成を直列にし、その時点でテナントが作った定義を check に渡す。
	// check が nil を返したときだけ def を保存する。件数の上限と名前の衝突の判定を、
	// 並行した作成の間で破らないための形である。
	Create(ctx context.Context, def idmdomain.RoleDefinition, check func(existing []idmdomain.RoleDefinition) error) error
	// UpdateDescription はテナントの定義の説明と更新の時刻を変え、更新後の定義を返す。
	// ない場合は ErrRoleDefinitionNotFound を返す。
	UpdateDescription(ctx context.Context, tenantID, id, description string, now time.Time) (*idmdomain.RoleDefinition, error)
	// Delete はテナントの定義を消す。ない場合は ErrRoleDefinitionNotFound を返す。
	Delete(ctx context.Context, tenantID, id string) error
}
