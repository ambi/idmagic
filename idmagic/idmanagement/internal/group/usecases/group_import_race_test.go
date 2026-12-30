package usecases

import (
	"context"
	"testing"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	groupdomain "github.com/ambi/idmagic/idmagic/idmanagement/group/domain"
	pgstore "github.com/ambi/idmagic/idmagic/idmanagement/internal/testing_pgstore"
)

// importRacingGroups は、取り込みの計画が全件を読んだ直後に、別の操作を一度だけ確定させる。
type importRacingGroups struct {
	*pgstore.GroupRepository
	afterList func()
}

func (r *importRacingGroups) ListDynamicRules(ctx context.Context, tenantID string) ([]*groupdomain.DynamicGroupRule, error) {
	rules, err := r.GroupRepository.ListDynamicRules(ctx, tenantID)
	if commit := r.afterList; commit != nil {
		r.afterList = nil
		commit()
	}
	return rules, err
}

//spec:covers REQ-IDMANAGEMENT-026: 取り込みが全件を読んだ後に確定した変更を保ち、変わった規則と消えた Group の行を rejected にすること。
func TestApplyGroupImportKeepsAConcurrentChange(t *testing.T) {
	id, tenantID := pgstore.ID("group-1"), pgstore.ID("acme")
	for name, tc := range map[string]struct {
		membership groupdomain.GroupMembershipType
		csv        string
		commit     func(t *testing.T, f *groupImportFixture)
		check      func(t *testing.T, f *groupImportFixture, summary GroupImportPlanSummary)
	}{
		"ロールの変更": {
			membership: groupdomain.GroupMembershipManual,
			csv:        "id,description\n" + id + ",imported\n",
			commit: func(t *testing.T, f *groupImportFixture) {
				t.Helper()
				if _, err := f.groupRepo.Update(f.ctx, tenantID, id, func(current *groupdomain.Group, _ []*groupdomain.GroupMember, _ *groupdomain.DynamicGroupRule) (*groupdomain.Group, error) {
					current.Roles = []string{}
					return current, nil
				}); err != nil {
					t.Error(err)
				}
			},
			check: func(t *testing.T, f *groupImportFixture, summary GroupImportPlanSummary) {
				t.Helper()
				stored, err := f.groupRepo.FindByID(f.ctx, tenantID, id)
				if err != nil || stored == nil || len(stored.Roles) != 0 || stored.Description == nil || *stored.Description != "imported" {
					t.Errorf("stored = (%+v, %v), want the revoked role and the imported description", stored, err)
				}
			},
		},
		"規則の無効化": {
			membership: groupdomain.GroupMembershipDynamic,
			csv:        "id,dynamic_rule_expression\n" + id + ",\"user.department == \"\"Platform\"\"\"\n",
			commit: func(t *testing.T, f *groupImportFixture) {
				t.Helper()
				if _, err := SetDynamicGroupRuleEnabled(f.ctx, DynamicGroupDeps{GroupRepo: f.groupRepo, UserRepo: f.userRepo}, "admin", id, false, f.now); err != nil {
					t.Error(err)
				}
			},
			check: func(t *testing.T, f *groupImportFixture, summary GroupImportPlanSummary) {
				t.Helper()
				rule, err := f.groupRepo.FindDynamicRule(f.ctx, tenantID, id)
				if err != nil || rule == nil || rule.Enabled || rule.Version != 2 {
					t.Errorf("rule = (%+v, %v), want the disabled version 2", rule, err)
				}
				if summary.RejectedRows != 1 {
					t.Errorf("summary = %+v, want the row rejected", summary)
				}
			},
		},
		"削除": {
			membership: groupdomain.GroupMembershipManual,
			csv:        "id,description\n" + id + ",imported\n",
			commit: func(t *testing.T, f *groupImportFixture) {
				t.Helper()
				if err := f.groupRepo.Delete(f.ctx, tenantID, id); err != nil {
					t.Error(err)
				}
			},
			check: func(t *testing.T, f *groupImportFixture, summary GroupImportPlanSummary) {
				t.Helper()
				if stored, err := f.groupRepo.FindByID(f.ctx, tenantID, id); err != nil || stored != nil || summary.RejectedRows != 1 {
					t.Errorf("stored = (%+v, %v), summary = %+v, want the group gone and the row rejected", stored, err, summary)
				}
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newGroupImportFixture(t)
			f.seedGroup(t, "group-1", "Group", tc.membership, "support")
			if tc.membership == groupdomain.GroupMembershipDynamic {
				if err := testing_put.DynamicRule(f.ctx, f.groupRepo, &groupdomain.DynamicGroupRule{
					GroupID: id, TenantID: tenantID, Expression: `user.department == "Ops"`, Enabled: true, Version: 1, CreatedAt: f.now, UpdatedAt: f.now,
				}); err != nil {
					t.Fatal(err)
				}
			}
			f.apply.Plan.GroupRepo = &importRacingGroups{GroupRepository: f.groupRepo, afterList: func() { tc.commit(t, f) }}
			tc.check(t, f, f.applyCSV(t, tc.csv))
		})
	}
}
