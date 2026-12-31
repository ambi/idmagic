package usecases_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	groupdomain "github.com/ambi/idmagic/idmagic/idmanagement/group/domain"
	groupports "github.com/ambi/idmagic/idmagic/idmanagement/group/ports"
	groupusecases "github.com/ambi/idmagic/idmagic/idmanagement/internal/group/usecases"
	pgstore "github.com/ambi/idmagic/idmagic/idmanagement/internal/testing_pgstore"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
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

func setDepartment(ctx context.Context, users userports.UserWriter, id, name string) error {
	_, err := users.Update(ctx, id, func(user *userdomain.User) (bool, error) {
		user.Attributes = map[string]userdomain.AttributeValue{"department": {Type: idmdomain.AttributeTypeString, String: &name}}
		return true, nil
	})
	return err
}

// usersChangedAfterLoad は、全件の再評価が User を読んだ直後に、別の操作を確定させる。
type usersChangedAfterLoad struct {
	*pgstore.UserRepository
	commit func()
}

func (r *usersChangedAfterLoad) FindAll(ctx context.Context, tenantID string) ([]*userdomain.User, error) {
	users, err := r.UserRepository.FindAll(ctx, tenantID)
	r.commit()
	return users, err
}

//spec:covers REQ-IDMANAGEMENT-122: 全件の再評価が User を読んだ後に確定した属性の変更で、所属が古い属性へ戻らないこと。
func TestReconcileKeepsAUserChangeCommittedAfterItLoadedUsers(t *testing.T) {
	ctx, deps, groups, users := dynamicRuleFixture(t)
	now := time.Now().UTC()
	deferred := deps
	deferred.Rules = testRuleCommitter(t)
	if _, err := groupusecases.UpdateDynamicGroupRule(ctx, deferred, "admin", dynamicFixtureGroupID, `user.department == "Engineering"`, now); err != nil {
		t.Fatal(err)
	}
	rule, err := groupusecases.SetDynamicGroupRuleEnabled(ctx, deferred, "admin", dynamicFixtureGroupID, true, now)
	if err != nil {
		t.Fatal(err)
	}
	raced := deps
	raced.UserRepo = &usersChangedAfterLoad{UserRepository: users, commit: func() {
		if err := setDepartment(ctx, users, pgstore.ID("u_eng"), "Sales"); err != nil {
			t.Error(err)
		}
		if err := setDepartment(ctx, users, pgstore.ID("u_sales"), "Engineering"); err != nil {
			t.Error(err)
		}
	}}
	if _, err := groupusecases.ReconcileDynamicGroup(ctx, raced, rule, now); err != nil {
		t.Fatal(err)
	}
	if got := dynamicMemberIDs(ctx, t, groups); !slices.Equal(got, []string{pgstore.ID("u_sales")}) {
		t.Fatalf("members=%v, want u_sales だけ", got)
	}
}

//spec:covers REQ-IDMANAGEMENT-122: 古い規則で評価した User の変更が確定する前に始まった全件の再評価が、確定を待ち、新しい属性で評価すること。
func TestReconcileWaitsForAUserChangeThatReadTheOldRule(t *testing.T) {
	ctx, deps, groups, _ := dynamicRuleFixture(t)
	now := time.Now().UTC()
	if _, err := groupusecases.UpdateDynamicGroupRule(ctx, deps, "admin", dynamicFixtureGroupID, `user.department == "Engineering"`, now); err != nil {
		t.Fatal(err)
	}
	if _, err := groupusecases.SetDynamicGroupRuleEnabled(ctx, deps, "admin", dynamicFixtureGroupID, true, now); err != nil {
		t.Fatal(err)
	}
	db := pgstore.DB(t)
	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := setDepartment(ctx, idmanagement.UserWriterInTx(tx), pgstore.ID("u_sales"), "Support"); err != nil {
		t.Fatal(err)
	}
	deferred := deps
	deferred.Rules = testRuleCommitter(t)
	rule, err := groupusecases.UpdateDynamicGroupRule(ctx, deferred, "admin", dynamicFixtureGroupID, `user.department == "Support"`, now)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := groupusecases.ReconcileDynamicGroup(ctx, deps, rule, now)
		done <- err
	}()
	waitForAdvisoryLockWaiter(t, db, done)
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("User の変更を確定しても、再評価が終わらない")
	}
	if got := dynamicMemberIDs(ctx, t, groups); !slices.Equal(got, []string{pgstore.ID("u_sales")}) {
		t.Fatalf("members=%v, want u_sales だけ", got)
	}
}

// waitForAdvisoryLockWaiter は、助言ロックを待つ接続が現れるまで待つ。その前に done が返れば、待たずに終えたとして失敗させる。
func waitForAdvisoryLockWaiter(t *testing.T, db sharedpg.DB, done <-chan error) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		var waiting bool
		//sql:raw テストだけが、ロックを待つ接続の有無を PostgreSQL の統計から読む。
		if err := db.QueryRow(context.Background(), `SELECT EXISTS (SELECT 1 FROM pg_locks WHERE locktype = 'advisory' AND NOT granted
			AND database = (SELECT oid FROM pg_database WHERE datname = current_database()))`).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting {
			return
		}
		select {
		case err := <-done:
			t.Fatalf("再評価が、進行中の User の変更を待たずに終わった: err=%v", err)
		case <-time.After(5 * time.Millisecond):
		}
	}
	t.Fatal("再評価が、進行中の User の変更を待たない")
}
