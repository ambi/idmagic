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
	// Create は、同じ ID の Group があれば失敗し、その Group を変えない。
	Create(ctx context.Context, group *groupdomain.Group) error
	// CreateDynamic は、新しい動的グループと、その規則を一緒に保存する。どちらかを保存できなければ、両方とも残さない。
	CreateDynamic(ctx context.Context, group *groupdomain.Group, rule *groupdomain.DynamicGroupRule) error
	// Update は最新の集約を排他して変更する。集約がなければ change に nil を渡し、作成はしない。nil の結果は集約の削除を表す。
	Update(ctx context.Context, tenantID, id string, change GroupChange) (*groupdomain.Group, error)
	// SetRoleDelegation だけが既存の承認を変更する。Update は承認を保ち、上流管理の印を解除しない。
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
	// false を返し no-op とする (冪等)。規則による所属は、規則が有効でバージョンが一致するときだけ追加する。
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
	// UpdateDynamicRule は、Group を固定して読み直した規則に change を当てて書く。規則がなければ change に nil を渡す。
	// change が nil を返せば何も書かず、nil を返す。Group がなければ change を呼ばず、nil を返す。
	// 無効な規則を書くときは、Group の User の所属も同じトランザクションですべて外す。
	UpdateDynamicRule(ctx context.Context, tenantID, groupID string, change DynamicRuleChange) (*groupdomain.DynamicGroupRule, error)
}

// DynamicRuleChange は、固定した規則を変えて返す。外部への作用を行わない。
type DynamicRuleChange func(current *groupdomain.DynamicGroupRule) (*groupdomain.DynamicGroupRule, error)

// GroupChange は外部への作用を行わず、排他した集約を検査して変更する。
type GroupChange func(*groupdomain.Group, []*groupdomain.GroupMember, *groupdomain.DynamicGroupRule) (*groupdomain.Group, error)

// DynamicRuleCommitter は、動的グループの規則の変更と、その規則の再評価のジョブを確定する境界である。
// 規則だけが確定すると、所属は古い規則のまま残り、後から直す処理もない。
type DynamicRuleCommitter interface {
	// CommitDynamicRule は GroupRepository.UpdateDynamicRule と同じ規則で change を当て、書いた規則が有効なら
	// 再評価のジョブを同じトランザクションで投入する。投入を拒否されたら規則も変えず、その理由を返す。
	CommitDynamicRule(ctx context.Context, tenantID, groupID string, now time.Time, change DynamicRuleChange) (*groupdomain.DynamicGroupRule, error)
}
