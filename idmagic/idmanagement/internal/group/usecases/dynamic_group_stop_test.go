package usecases_test

import (
	"context"
	"testing"
	"time"

	groupdomain "github.com/ambi/idmagic/idmagic/idmanagement/group/domain"
	groupusecases "github.com/ambi/idmagic/idmagic/idmanagement/internal/group/usecases"
	"github.com/ambi/idmagic/idmagic/idmanagement/internal/testing_pgstore"
)

// enabledDynamicGroup は、二人が所属する有効な動的グループを置く。
func enabledDynamicGroup(t *testing.T) (context.Context, groupusecases.DynamicGroupDeps, *testing_pgstore.GroupRepository) {
	t.Helper()
	ctx, deps, groups, _ := dynamicRuleFixture(t)
	if _, err := groupusecases.UpdateDynamicGroupRule(ctx, deps, "admin", dynamicFixtureGroupID, `user.department != ""`, groupRulesNow); err != nil {
		t.Fatal(err)
	}
	if _, err := groupusecases.SetDynamicGroupRuleEnabled(ctx, deps, "admin", dynamicFixtureGroupID, true, groupRulesNow); err != nil {
		t.Fatal(err)
	}
	if got := dynamicMemberIDs(ctx, t, groups); len(got) != 2 {
		t.Fatalf("前提が壊れている: members=%v", got)
	}
	return ctx, deps, groups
}

func disableDynamicGroup(ctx context.Context, deps groupusecases.DynamicGroupDeps) error {
	_, err := groupusecases.SetDynamicGroupRuleEnabled(ctx, deps, "admin", dynamicFixtureGroupID, false, groupRulesNow)
	return err
}

//spec:covers REQ-IDMANAGEMENT-068: 所属を外せなければ規則も無効にせず、やり直しで両方を終えること。
func TestDisablingADynamicRuleNeverLeavesMembershipsBehind(t *testing.T) {
	ctx, deps, groups := enabledDynamicGroup(t)
	db := testing_pgstore.DB(t)
	exec := func(statement string) {
		t.Helper()
		if _, err := db.Exec(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}
	const drop = "DROP TRIGGER IF EXISTS refuse_second_removal ON group_members"
	// 二人目の削除だけを失敗させる。一人目が先に確定する実装なら、所属が片方だけ残る。
	exec(`CREATE OR REPLACE FUNCTION refuse_second_removal() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF (SELECT count(*) FROM group_members WHERE group_id = OLD.group_id) < 2 THEN RAISE EXCEPTION 'injected failure'; END IF;
  RETURN OLD;
END $$`)
	exec("CREATE TRIGGER refuse_second_removal BEFORE DELETE ON group_members FOR EACH ROW EXECUTE FUNCTION refuse_second_removal()")
	t.Cleanup(func() { _, _ = db.Exec(context.Background(), drop) })

	if err := disableDynamicGroup(ctx, deps); err == nil {
		t.Fatal("所属を外せない無効化が成功した")
	}
	rule, err := groups.FindDynamicRule(ctx, testing_pgstore.ID("acme"), dynamicFixtureGroupID)
	if err != nil || !rule.Enabled {
		t.Fatalf("失敗した無効化の後の規則=%+v err=%v, want 有効のまま", rule, err)
	}
	if got := dynamicMemberIDs(ctx, t, groups); len(got) != 2 {
		t.Fatalf("失敗した無効化の後の所属=%v, want 変わらないこと", got)
	}

	exec(drop)
	if err := disableDynamicGroup(ctx, deps); err != nil {
		t.Fatal(err)
	}
	if got := dynamicMemberIDs(ctx, t, groups); len(got) != 0 {
		t.Fatalf("やり直した無効化の後も所属が残る: %v", got)
	}
}

//spec:covers REQ-IDMANAGEMENT-068: 以前の失敗で所属が残った無効な規則も、無効化のやり直しで所属をすべて外すこと。
func TestDisablingAnAlreadyDisabledRuleClearsLeftoverMemberships(t *testing.T) {
	ctx, deps, groups := enabledDynamicGroup(t)
	if _, err := testing_pgstore.DB(t).Exec(ctx, "UPDATE dynamic_group_rules SET enabled = FALSE WHERE group_id = $1", dynamicFixtureGroupID); err != nil {
		t.Fatal(err)
	}
	if err := disableDynamicGroup(ctx, deps); err != nil {
		t.Fatal(err)
	}
	if got := dynamicMemberIDs(ctx, t, groups); len(got) != 0 {
		t.Fatalf("所属が残る: %v", got)
	}
}

//spec:covers REQ-IDMANAGEMENT-068: 無効化の前に規則を読んだ再評価が、無効化の後に所属を足さないこと。
func TestAReevaluationCannotAddMembersAfterTheRuleIsDisabled(t *testing.T) {
	ctx, deps, groups := enabledDynamicGroup(t)
	rule, err := groups.FindDynamicRule(ctx, testing_pgstore.ID("acme"), dynamicFixtureGroupID)
	if err != nil {
		t.Fatal(err)
	}
	if err := disableDynamicGroup(ctx, deps); err != nil {
		t.Fatal(err)
	}
	result, err := groupusecases.ReconcileDynamicGroup(ctx, deps, rule, time.Now().UTC())
	if err != nil || result.Added != 0 {
		t.Fatalf("result=%+v err=%v, want 追加なし", result, err)
	}
	if got := dynamicMemberIDs(ctx, t, groups); len(got) != 0 {
		t.Fatalf("無効な規則に所属が足された: %v", got)
	}
	// 直接の追加も、規則の現在のバージョンでなければ受け付けない。
	stale := &groupdomain.GroupMember{GroupID: dynamicFixtureGroupID, UserID: testing_pgstore.ID("stale"), Source: groupdomain.MembershipSourceDynamicRule, RuleVersion: &rule.Version, CreatedAt: groupRulesNow}
	if added, err := groups.AddMember(ctx, stale); err != nil || added {
		t.Fatalf("added=%v err=%v", added, err)
	}
}
