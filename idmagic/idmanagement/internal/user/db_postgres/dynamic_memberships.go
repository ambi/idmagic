package db_postgres

import (
	"context"
	"errors"
	"time"

	groupdomain "github.com/ambi/idmagic/idmagic/idmanagement/group/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"

	"github.com/jackc/pgx/v5"
)

// AwaitMembershipWrites は、共有のロックを持つトランザクションがすべて終わるまで待ち、すぐにロックを放す。
func (r *UserRepository) AwaitMembershipWrites(ctx context.Context, tenantID string) error {
	_, err := sharedpg.InTransaction(ctx, r.Pool, func(tx pgx.Tx) (struct{}, error) {
		return struct{}{}, New(tx).LockDynamicMemberships(ctx, tenantID)
	})
	return err
}

// ReevaluateMemberships は、User の行を固定して読み直し、確定した最新の属性で評価する。
func (r *UserRepository) ReevaluateMemberships(
	ctx context.Context, tenantID, userID string, rule *userports.RuleVersion, now time.Time,
) (userports.MembershipChange, error) {
	return sharedpg.InTransaction(ctx, r.Pool, func(tx pgx.Tx) (userports.MembershipChange, error) {
		q := New(tx)
		var user *userdomain.User
		row, err := q.FindUserBySubForUpdate(ctx, userID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return userports.MembershipChange{}, err
		}
		if err == nil {
			if user, err = userFromRow(row); err != nil {
				return userports.MembershipChange{}, err
			}
		}
		if user != nil && user.TenantID != tenantID {
			user = nil
		}
		return syncMemberships(ctx, q, membershipSubject{tenantID: tenantID, userID: userID, user: user}, rule, now)
	})
}

// membershipSubject は、所属を規則に合わせる User である。
type membershipSubject struct {
	tenantID, userID string
	// user が nil なら、User は削除されていて、どの規則にも一致しない。
	user *userdomain.User
}

func subjectOf(user *userdomain.User) membershipSubject {
	return membershipSubject{tenantID: user.TenantID, userID: user.ID, user: user}
}

// syncMemberships は、呼び出し側のトランザクションで subject を規則で評価し、所属を結果に合わせる。
// only があれば、その規則だけを評価する。User の行は呼び出し側が固定しているか、まだ確定していない。
func syncMemberships(ctx context.Context, q *Queries, subject membershipSubject, only *userports.RuleVersion, now time.Time) (userports.MembershipChange, error) {
	change := userports.MembershipChange{RuleChanged: only != nil}
	// 規則を読む前に固定する。後に固定すると、古い規則を読んだまま全件の再評価に追い越される。
	if err := q.LockDynamicMembershipsShared(ctx, subject.tenantID); err != nil {
		return change, err
	}
	rules, err := q.ListDynamicMemberships(ctx, ListDynamicMembershipsParams{TenantID: subject.tenantID, UserID: subject.userID})
	if err != nil || len(rules) == 0 {
		return change, err
	}
	defs, err := effectiveUserAttributeDefs(ctx, q, subject.tenantID)
	if err != nil {
		return change, err
	}
	var removed, touched []string
	var added []*ListDynamicMembershipsRow
	for _, rule := range rules {
		if only != nil {
			if rule.GroupID != only.GroupID || !rule.Enabled || rule.Version != only.Version {
				continue
			}
			change.RuleChanged = false
		}
		matched := rule.Enabled && matchesRule(rule.Expression, defs, subject.user)
		if matched == rule.IsMember && (!matched || rule.IsCurrent) {
			continue
		}
		touched = append(touched, rule.GroupID)
		if rule.IsMember {
			removed = append(removed, rule.GroupID)
		}
		if matched {
			added = append(added, rule)
		}
	}
	if len(touched) == 0 {
		return change, nil
	}
	if _, err := q.LockGroupsForMembership(ctx, touched); err != nil {
		return change, err
	}
	if err := q.RemoveUserFromGroups(ctx, RemoveUserFromGroupsParams{UserID: subject.userID, GroupIds: removed}); err != nil {
		return change, err
	}
	change.Removed = len(removed)
	for _, rule := range added {
		n, err := q.AddDynamicMembership(ctx, AddDynamicMembershipParams{
			UserID: subject.userID, CreatedAt: now, GroupID: rule.GroupID, RuleVersion: rule.Version,
		})
		if err != nil {
			return change, err
		}
		change.Added += int(n)
	}
	return change, nil
}

// matchesRule は、評価できない規則を、一致しないものとして扱う (REQ-IDMANAGEMENT-067)。
func matchesRule(expression string, defs []userdomain.UserAttributeDef, user *userdomain.User) bool {
	if user == nil || !user.IsActive() {
		return false
	}
	compiled, err := groupdomain.CompileDynamicGroupRule(expression, defs)
	if err != nil {
		return false
	}
	matched, err := compiled.Evaluate(*user)
	return err == nil && matched
}

func effectiveUserAttributeDefs(ctx context.Context, q *Queries, tenantID string) ([]userdomain.UserAttributeDef, error) {
	schema, err := findUserAttributeSchema(ctx, q, tenantID)
	if err != nil {
		return nil, err
	}
	if schema == nil {
		return userdomain.BuiltinUserAttributeDefs(), nil
	}
	return schema.EffectiveDefs(), nil
}
