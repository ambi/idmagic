package ports

import (
	"context"
	"time"

	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
)

// UserRepository は IdManagement が所有する User aggregate の永続化境界。
type UserRepository interface {
	// FindBySub は tombstone (`deleted_at != null`) を除外する。
	// 既に削除された user を含めて引きたい場合は FindBySubIncludingDeleted を使う。
	FindBySub(ctx context.Context, sub string) (*userdomain.User, error)
	// FindBySubIncludingDeleted は tombstone を含めて user を引く。
	// DeleteUser use case の冪等判定や監査経路から呼ばれる。
	FindBySubIncludingDeleted(ctx context.Context, sub string) (*userdomain.User, error)
	FindByUsername(ctx context.Context, tenantID, username string) (*userdomain.User, error)
	// FindByLoginIdentifier は、代替サインイン名に使える属性から同じテナントの一件の User を解決する。
	FindByLoginIdentifier(ctx context.Context, tenantID, attributeKey, identifier string) (*userdomain.User, error)
	FindByEmail(ctx context.Context, tenantID, email string) (*userdomain.User, error)
	FindAll(ctx context.Context, tenantID string) ([]*userdomain.User, error)
	ListRoleNames(ctx context.Context, tenantID string) ([]string, error)
	// ListPage returns up to limit non-deleted users for tenantID ordered by
	// (preferred_username, id) ascending, strictly after the keyset
	// (afterUsername, afterID). Pass "", "" for the first page. Backs
	// ListAdminUsers keyset pagination.
	ListPage(ctx context.Context, tenantID, afterUsername, afterID string, limit int) ([]*userdomain.User, error)
	ListPageBefore(ctx context.Context, tenantID, beforeUsername, beforeID string, limit int) ([]*userdomain.User, error)
	ListPageFiltered(ctx context.Context, tenantID, query string, status *idmdomain.UserStatus, afterUsername, afterID string, limit int) ([]*userdomain.User, error)
	ListPageBeforeFiltered(ctx context.Context, tenantID, query string, status *idmdomain.UserStatus, beforeUsername, beforeID string, limit int) ([]*userdomain.User, error)
	// ListPurgeCandidates は、テナントの PendingDeletion の User と、完全削除を終えていない
	// (PendingPurge を持つ) Tombstone を返す。猶予期間の判定は呼び出し側が行う。
	ListPurgeCandidates(ctx context.Context, tenantID string) ([]*userdomain.User, error)
	Count(ctx context.Context, tenantID string) (int64, error)
	// CountHoldingQuota は、テナントの User の使用量を占める User (User.HoldsQuota) を数える。
	CountHoldingQuota(ctx context.Context, tenantID string) (int64, error)
	CountFiltered(ctx context.Context, tenantID, query string, status *idmdomain.UserStatus) (int64, error)
	// Create は、同じ ID の User があれば失敗し、その User を変えない。
	Create(ctx context.Context, user *userdomain.User) error
	// Update は sub の User の行を固定して読み直し、change をその最新の値に当てて保存し、
	// 保存した User を返す。User を変える操作はこれを使い、
	// 先に読んだ User の値で上書きしない。Tombstone は対象にせず、nil を返す。
	Update(ctx context.Context, sub string, change UserChange) (*userdomain.User, error)
	// CreateWithPasswordHistory は、User と、初期パスワードのハッシュ encoded の履歴を一緒に確定する。
	CreateWithPasswordHistory(ctx context.Context, user *userdomain.User, encoded string) error
	// AwaitMembershipWrites は、動的グループの規則を読んで進行中の User の変更が、すべて終わるまで待つ。
	// 全件の再評価は User を読む前に呼ぶ。古い規則で評価された User の変更を、読み落とさないためである。
	AwaitMembershipWrites(ctx context.Context, tenantID string) error
	// ReevaluateMemberships は、最新の User を動的グループの規則で評価し、所属を結果に合わせる。
	// rule があれば、その規則がまだ有効で同じバージョンのときだけ、その規則だけを評価する。nil ならすべての規則を評価する。
	// User の保存は自分で所属を改めるので、呼ぶのは、規則が変わったときと、ずれた所属を直すときだけである。
	ReevaluateMemberships(ctx context.Context, tenantID, userID string, rule *RuleVersion, now time.Time) (MembershipChange, error)
	// AdvancePurge は、Tombstone の PendingPurge の手順が from のときだけ to へ進め、この呼び出しが進めたかを返す。
	// to が空なら PendingPurge を消して完全削除を終える。
	AdvancePurge(ctx context.Context, sub string, from, to userdomain.PurgeStep) (bool, error)
}

// RuleVersion は、評価の対象にする動的グループの規則と、そのバージョンである。
type RuleVersion struct {
	GroupID string
	Version int64
}

// MembershipChange は、一人の User の評価が変えた動的グループの所属の数である。
type MembershipChange struct {
	Added, Removed int
	// RuleChanged は、指定した規則が無効になったかバージョンを進めたので、評価しなかったことを表す。
	RuleChanged bool
}

// UserChange は、Update が最新の User に当てる変更である。false を返すと保存しない。
// 行を固定している間に呼ばれるので、外部の作用を起こさない。
type UserChange func(user *userdomain.User) (bool, error)

// UserWriter は、呼び出し側のトランザクションに参加して User を保存する。
// ほかのモジュールが自分の書き込みと User の変更を一緒に確定するときに使い、
// 確定と巻き戻しは呼び出し側のトランザクションが決める。
type UserWriter interface {
	// Create は、同じ ID の User があれば失敗し、その User を変えない。
	Create(ctx context.Context, user *userdomain.User) error
	// Update は呼び出し側のトランザクションの中で、UserRepository.Update と同じことを行う。
	Update(ctx context.Context, sub string, change UserChange) (*userdomain.User, error)
}
