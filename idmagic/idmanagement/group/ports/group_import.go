package ports

import (
	"context"
	"errors"
	"time"

	groupdomain "github.com/ambi/idmagic/idmagic/idmanagement/group/domain"
)

// EffectiveGroupAttributeSchemaReader は `custom:<key>` 列になりうる属性定義を
// 供給する。Tenancy の内部を CSV のユースケースへ露出させないための狭い port で、
// User 側の EffectiveUserAttributeSchemaReader と同じ形である。
type EffectiveGroupAttributeSchemaReader interface {
	EffectiveGroupAttributeDefs(ctx context.Context, tenantID string) ([]groupdomain.GroupAttributeDef, error)
}

// GroupSourceOwnershipGuard は所有権をまとめて解決する。ガードが無い、または
// 失敗した場合を、計画器は fail-closed に解釈する。IdManagement が port を所有し、
// Sourcing の adapter が内向きに実装する。
type GroupSourceOwnershipGuard interface {
	SourceManagedGroupIDs(ctx context.Context, tenantID string, groupIDs []string) (map[string]bool, error)
}

// GroupImportRowMutation は受理した 1 行の完全な書き込み集合。adapter は Aggregate、
// dynamic rule、membership の cascade、クォータの増減、監査イベントを 1 つの
// トランザクションで確定する。Delete が真なら After は nil であり、Before が
// 消える対象である。
type GroupImportRowMutation struct {
	Before *groupdomain.Group
	After  *groupdomain.Group
	// Rule は、この行が作るか変える規則である。変えない行では nil にする。
	Rule               *groupdomain.DynamicGroupRule
	Delete             bool
	RemovedMemberships []string
	Changed            []string
	ActorUserID        string
	AuditEventType     string
	ConsumesGroupQuota bool
	ReleasesGroupQuota bool
	// ReconcileGroupID は動的規則が変わった行で、再評価を同じトランザクション内に
	// 投入するための対象。空なら投入しない。
	ReconcileGroupID string
	ReconcileVersion int64
	Now              time.Time
}

type GroupImportRowCommitter interface {
	// CommitGroupImportRow は一行を確定する。Before がある行は、固定して読み直した Group に、Before から After へ
	// 変わった項目だけを当てる。Group が消えたか、Rule の一つ前のバージョンが保存済みの規則と違えば、
	// 何も書かず ErrImportTargetChanged を返す。
	CommitGroupImportRow(ctx context.Context, mutation GroupImportRowMutation) error
}

// ErrImportTargetChanged は、計画した後に対象が消えたか、規則が計画と両立しない形に変わったことを表す。
var ErrImportTargetChanged = errors.New("the import target changed after planning")
