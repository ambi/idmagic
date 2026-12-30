package usecases_test

import (
	"context"
	"testing"
	"time"

	groupdomain "github.com/ambi/idmagic/idmagic/idmanagement/group/domain"
	groupports "github.com/ambi/idmagic/idmagic/idmanagement/group/ports"
	groupusecases "github.com/ambi/idmagic/idmagic/idmanagement/internal/group/usecases"
	pgstore "github.com/ambi/idmagic/idmagic/idmanagement/internal/testing_pgstore"
)

// ruleChangedAfterLoad は、操作が動的規則を読んだ直後に、別の操作を一度だけ確定させる。
type ruleChangedAfterLoad struct {
	groupports.GroupRepository
	commit func()
}

func (r *ruleChangedAfterLoad) fire() {
	if commit := r.commit; commit != nil {
		r.commit = nil
		commit()
	}
}

func (r *ruleChangedAfterLoad) FindDynamicRule(ctx context.Context, tenantID, groupID string) (*groupdomain.DynamicGroupRule, error) {
	rule, err := r.GroupRepository.FindDynamicRule(ctx, tenantID, groupID)
	r.fire()
	return rule, err
}

// 式の更新と有効・無効の切り替えは、互いの結果を保ち、別々のバージョンを付ける。バージョンが重なると、
// 先に投入した再評価のジョブが、新しい式の所属の評価を重複として捨てる。
//
//spec:covers REQ-IDMANAGEMENT-068: 動的規則の式の更新と有効・無効の切り替えが、同時に確定した相手の変更を保ち、確定した変更ごとにバージョンを進めること。
func TestDynamicRuleChangesKeepAConcurrentChange(t *testing.T) {
	const engineering, sales = `user.department == "Engineering"`, `user.department == "Sales"`
	type operation = func(context.Context, groupusecases.DynamicGroupDeps) error
	now := time.Now().UTC()
	express := func(expression string) operation {
		return func(ctx context.Context, deps groupusecases.DynamicGroupDeps) error {
			_, err := groupusecases.UpdateDynamicGroupRule(ctx, deps, "admin", dynamicFixtureGroupID, expression, now)
			return err
		}
	}
	enable := func(enabled bool) operation {
		return func(ctx context.Context, deps groupusecases.DynamicGroupDeps) error {
			_, err := groupusecases.SetDynamicGroupRuleEnabled(ctx, deps, "admin", dynamicFixtureGroupID, enabled, now)
			return err
		}
	}
	for name, tc := range map[string]struct {
		initial               bool
		operation, concurrent operation
		wantExpression        string
		wantEnabled           bool
		wantVersions          int64
	}{
		"式の更新と無効化":  {true, express(sales), enable(false), sales, false, 2},
		"無効化と式の更新":  {true, enable(false), express(sales), sales, false, 2},
		"有効化と式の更新":  {false, enable(true), express(sales), sales, true, 2},
		"無効化と別の無効化": {true, enable(false), enable(false), engineering, false, 1},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, deps, groups, _ := dynamicRuleFixture(t)
			if err := express(engineering)(ctx, deps); err != nil {
				t.Fatal(err)
			}
			if err := enable(tc.initial)(ctx, deps); err != nil {
				t.Fatal(err)
			}
			find := func() *groupdomain.DynamicGroupRule {
				rules, err := groups.ListDynamicRules(ctx, pgstore.ID("acme"))
				if err != nil || len(rules) != 1 {
					t.Fatalf("ListDynamicRules = (%+v, %v)", rules, err)
				}
				return rules[0]
			}
			before := find()
			raced := deps
			raced.GroupRepo = &ruleChangedAfterLoad{GroupRepository: deps.GroupRepo, commit: func() {
				if err := tc.concurrent(ctx, deps); err != nil {
					t.Errorf("割り込んだ操作: %v", err)
				}
			}}
			if err := tc.operation(ctx, raced); err != nil {
				t.Fatal(err)
			}
			got := find()
			if got.Expression != tc.wantExpression || got.Enabled != tc.wantEnabled || got.Version != before.Version+tc.wantVersions {
				t.Fatalf("rule = %+v, want expression=%q enabled=%v version=%d", got, tc.wantExpression, tc.wantEnabled, before.Version+tc.wantVersions)
			}
		})
	}
}

func (r *ruleChangedAfterLoad) UpdateDynamicRule(ctx context.Context, tenantID, groupID string, change groupports.DynamicRuleChange) (*groupdomain.DynamicGroupRule, error) {
	r.fire()
	return r.GroupRepository.UpdateDynamicRule(ctx, tenantID, groupID, change)
}
