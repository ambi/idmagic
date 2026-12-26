package ports

import (
	"context"
	"time"

	groupdomain "github.com/ambi/idmagic/idmagic/idmanagement/group/domain"
)

// GroupRepository は tenant-scoped な Group 集約とそのメンバーシップを永続化する。
// すべての操作はテナント境界に閉じ、cross-tenant 参照は use case 側で
// reject する。
type GroupRepository interface {
	ListAll(ctx context.Context, tenantID string) ([]*groupdomain.Group, error)
	ListRoleNames(ctx context.Context, tenantID string) ([]string, error)
	// ListPage returns up to limit groups for tenantID ordered by (name, id)
	// ascending, strictly after the keyset (afterName, afterID). Pass "", ""
	// for the first page. Backs ListGroups keyset pagination.
	ListPage(ctx context.Context, tenantID, afterName, afterID string, limit int) ([]*groupdomain.Group, error)
	ListPageBefore(ctx context.Context, tenantID, beforeName, beforeID string, limit int) ([]*groupdomain.Group, error)
	Count(ctx context.Context, tenantID string) (int64, error)
	// ListPageFiltered、ListPageBeforeFiltered、CountFiltered は、query を名前、メールアドレス、ID と
	// 大文字と小文字を区別せず部分一致で照合した Group だけを扱う。空の query は絞り込まない (REQ-IDMANAGEMENT-111)。
	ListPageFiltered(ctx context.Context, tenantID, query, afterName, afterID string, limit int) ([]*groupdomain.Group, error)
	ListPageBeforeFiltered(ctx context.Context, tenantID, query, beforeName, beforeID string, limit int) ([]*groupdomain.Group, error)
	CountFiltered(ctx context.Context, tenantID, query string) (int64, error)
	FindByID(ctx context.Context, tenantID, id string) (*groupdomain.Group, error)
	Save(ctx context.Context, group *groupdomain.Group) error
	// Update は最新の集約を排他して変更する。nil の結果は集約の削除を表す。
	Update(ctx context.Context, tenantID, id string, change GroupChange) (*groupdomain.Group, error)
	// SetRoleDelegation だけが既存の承認を変更する。Save は承認を保ち、上流管理の印を解除しない。
	SetRoleDelegation(ctx context.Context, tenantID, groupID string, delegation *groupdomain.GroupRoleDelegation, now time.Time) error
	Delete(ctx context.Context, tenantID, id string) error

	ListMembersByGroup(ctx context.Context, tenantID, groupID string) ([]*groupdomain.GroupMember, error)
	// ListGroupsByUser は指定 User が所属するグループを返す。認可経路 (effective
	// roles の解決) と admin UI の両方から呼ばれる。Roles は現在の式と承認を照合した
	// 付与可能なロールであり、管理用の設定値は FindByID で読む。
	ListGroupsByUser(ctx context.Context, tenantID, userID string) ([]*groupdomain.Group, error)
	// ListGroupsByUsers は同じ所属とロールの判定を、指定された User の集合に適用する。
	ListGroupsByUsers(ctx context.Context, tenantID string, userIDs []string) (map[string][]*groupdomain.Group, error)
	CountMembers(ctx context.Context, tenantID, groupID string) (int, error)
	// AddMember は membership を追加し、新規追加なら true を返す。既に所属済みなら
	// false を返し no-op とする (冪等)。
	AddMember(ctx context.Context, member *groupdomain.GroupMember) (bool, error)
	// RemoveMember は membership を削除し、削除されたなら true を返す。非所属なら
	// false を返し no-op とする (冪等)。
	RemoveMember(ctx context.Context, tenantID, groupID, userID string) (bool, error)

	// エージェントの Group の所属。呼び出し側が Group の成員の種類と Agent の存在を確かめる (REQ-IDMANAGEMENT-117)。
	ListAgentMembersByGroup(ctx context.Context, tenantID, groupID string) ([]*groupdomain.GroupAgentMember, error)
	// ListGroupIDsByAgent は Agent が所属するエージェントの Group の ID を返す。認可の所属の解決が使う。
	ListGroupIDsByAgent(ctx context.Context, tenantID, agentID string) ([]string, error)
	// AddAgentMember は新規の追加なら true を、所属済みなら false を返す (冪等)。
	AddAgentMember(ctx context.Context, tenantID string, member *groupdomain.GroupAgentMember) (bool, error)
	// RemoveAgentMember は削除したなら true を、非所属なら false を返す (冪等)。
	RemoveAgentMember(ctx context.Context, tenantID, groupID, agentID string) (bool, error)
	// RemoveAgentMemberships は削除する Agent の所属をすべて消す。
	RemoveAgentMemberships(ctx context.Context, tenantID, agentID string) error

	FindDynamicRule(ctx context.Context, tenantID, groupID string) (*groupdomain.DynamicGroupRule, error)
	ListDynamicRules(ctx context.Context, tenantID string) ([]*groupdomain.DynamicGroupRule, error)
	SaveDynamicRule(ctx context.Context, rule *groupdomain.DynamicGroupRule) error
}

// GroupChange は外部への作用を行わず、排他した集約を検査して変更する。
type GroupChange func(*groupdomain.Group, []*groupdomain.GroupMember, *groupdomain.DynamicGroupRule) (*groupdomain.Group, error)
