package testing_contract

import (
	"context"
	"testing"
	"time"

	groupdomain "github.com/ambi/idmagic/idmagic/idmanagement/group/domain"
	groupports "github.com/ambi/idmagic/idmagic/idmanagement/group/ports"
	"github.com/ambi/idmagic/idmagic/shared/testing_invariants"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

// ImportFixture の TenantID は呼び出しごとに新しいテナントで、ActorUserID と MemberUserID はその利用者である。
// Groups、Quotas は committer が書く保存先である。NewID は UUID を返す。
type ImportFixture struct {
	Groups       groupports.GroupRepository
	Quotas       tenantports.QuotaRepository
	Rows         groupports.GroupImportRowCommitter
	Memberships  groupports.GroupMembershipImportRowCommitter
	TenantID     string
	ActorUserID  string
	MemberUserID string
	Now          time.Time
	NewID        func() string
}

// RunImport は、Group と所属の CSV の行を確定する境界の約束を、保存先から読める結果で検査する。監査の記録と再評価の
// 投入は PostgreSQL の検査が確かめる。
func RunImport(t *testing.T, newFixture func(*testing.T) ImportFixture) {
	t.Helper()
	for _, p := range []struct {
		name  string
		check func(*testing.T, ImportFixture)
	}{
		{"Group と規則の作成", importCreatesGroupAndRule},
		{"使用量の上限", importQuota},
		{"Group の削除", importDeletesGroup},
		{"所属の追加と解除", importMemberships},
	} {
		t.Run(p.name, func(t *testing.T) { p.check(t, newFixture(t)) })
	}
}

func importedGroup(f ImportFixture) *groupdomain.Group {
	return &groupdomain.Group{ID: f.NewID(), TenantID: f.TenantID, Name: "imported-" + f.NewID()[:8], Roles: []string{}, CreatedAt: f.Now, UpdatedAt: f.Now}
}

func groupsUsage(t *testing.T, f ImportFixture) int {
	t.Helper()
	usage, err := f.Quotas.GetUsage(context.Background(), f.TenantID)
	if err != nil {
		t.Fatalf("GetUsage: %v", err)
	}
	if usage == nil {
		return 0
	}
	return usage.Groups
}

func findImported(t *testing.T, f ImportFixture, id string) *groupdomain.Group {
	t.Helper()
	got, err := f.Groups.FindByID(context.Background(), f.TenantID, id)
	if err != nil {
		t.Fatalf("FindByID: %v", err)
	}
	return got
}

// importCreatesGroupAndRule は、行の Group と動的規則を一緒に保存し、使用量を一つ加えることを確かめる。
//
//spec:covers REQ-IDMANAGEMENT-024: 取り込んだ行の Group と動的規則を保存し、使用量を消費する行はテナントの Group の使用量を一つ加えること。
func importCreatesGroupAndRule(t *testing.T, f ImportFixture) {
	t.Helper()
	before := groupsUsage(t, f)
	group := importedGroup(f)
	rule := &groupdomain.DynamicGroupRule{
		GroupID: group.ID, TenantID: f.TenantID, Expression: `user.department == "sales"`, Enabled: true, Version: 1,
		ReferencedAttributes: []string{"department"}, CreatedAt: f.Now, UpdatedAt: f.Now,
	}
	if err := f.Rows.CommitGroupImportRow(context.Background(), groupports.GroupImportRowMutation{
		After: group, Rule: rule, Changed: []string{"name"}, ActorUserID: f.ActorUserID, AuditEventType: "group.imported",
		ConsumesGroupQuota: true, Now: f.Now,
	}); err != nil {
		t.Fatalf("CommitGroupImportRow: %v", err)
	}
	if got := findImported(t, f, group.ID); got == nil || got.Name != group.Name {
		t.Fatalf("取り込んだ Group = %+v", got)
	}
	if got, err := f.Groups.FindDynamicRule(context.Background(), f.TenantID, group.ID); err != nil || got == nil || got.Expression != rule.Expression {
		t.Fatalf("取り込んだ規則 = (%+v, %v)", got, err)
	}
	create := func(after *groupdomain.Group) error {
		return f.Rows.CommitGroupImportRow(context.Background(), groupports.GroupImportRowMutation{
			After: after, Changed: []string{"name"}, ActorUserID: f.ActorUserID, AuditEventType: "group.imported", Now: f.Now,
		})
	}
	testing_invariants.RequireRejected(t, *group,
		func(g *groupdomain.Group) error { return create(g) },
		func() (*groupdomain.Group, error) { return findImported(t, f, group.ID), nil })
	testing_invariants.RequireRejected(t, *rule,
		func(r *groupdomain.DynamicGroupRule) error {
			return f.Rows.CommitGroupImportRow(context.Background(), groupports.GroupImportRowMutation{
				Before: group, After: group, Rule: r, Changed: []string{"dynamic_rule"}, ActorUserID: f.ActorUserID, AuditEventType: "group.imported", Now: f.Now,
			})
		},
		func() (*groupdomain.DynamicGroupRule, error) {
			return f.Groups.FindDynamicRule(context.Background(), f.TenantID, group.ID)
		})
	if got := groupsUsage(t, f); got != before+1 {
		t.Fatalf("取り込んだ後の使用量 = %d、%d のはず", got, before+1)
	}
}

// importQuota は、上限に達したテナントで使用量を消費する行を拒み、Group を残さないことを確かめる。
//
//spec:covers REQ-IDMANAGEMENT-024: 使用量の上限に達したテナントで使用量を消費する行は拒み、Group も使用量の加算も残さないこと。
func importQuota(t *testing.T, f ImportFixture) {
	t.Helper()
	limit := groupsUsage(t, f)
	if err := f.Quotas.SetQuota(context.Background(), f.TenantID, &tenancydomain.TenantQuota{Groups: &limit}); err != nil {
		t.Fatalf("SetQuota: %v", err)
	}
	group := importedGroup(f)
	if err := f.Rows.CommitGroupImportRow(context.Background(), groupports.GroupImportRowMutation{
		After: group, Changed: []string{"name"}, ActorUserID: f.ActorUserID, AuditEventType: "group.imported", ConsumesGroupQuota: true, Now: f.Now,
	}); err == nil {
		t.Fatal("上限を超える行を受け入れた")
	}
	if got := findImported(t, f, group.ID); got != nil {
		t.Fatalf("拒んだ行の Group が残る: %+v", got)
	}
	if got := groupsUsage(t, f); got != limit {
		t.Fatalf("拒んだ行の後の使用量 = %d、%d のままのはず", got, limit)
	}
}

// importDeletesGroup は、削除の行が指定した所属を外して Group を消し、使用量を一つ戻すことを確かめる。
//
//spec:covers REQ-IDMANAGEMENT-024: 削除の行は指定した所属を外して Group を消し、使用量を返す行はテナントの Group の使用量を一つ戻すこと。
func importDeletesGroup(t *testing.T, f ImportFixture) {
	t.Helper()
	ctx := context.Background()
	group := importedGroup(f)
	if err := f.Rows.CommitGroupImportRow(ctx, groupports.GroupImportRowMutation{
		After: group, Changed: []string{"name"}, ActorUserID: f.ActorUserID, AuditEventType: "group.imported", ConsumesGroupQuota: true, Now: f.Now,
	}); err != nil {
		t.Fatalf("CommitGroupImportRow: %v", err)
	}
	if _, err := f.Groups.AddMember(ctx, &groupdomain.GroupMember{GroupID: group.ID, UserID: f.MemberUserID, CreatedAt: f.Now}); err != nil {
		t.Fatalf("AddMember: %v", err)
	}
	before := groupsUsage(t, f)
	if err := f.Rows.CommitGroupImportRow(ctx, groupports.GroupImportRowMutation{
		Before: group, Delete: true, RemovedMemberships: []string{f.MemberUserID}, ActorUserID: f.ActorUserID,
		AuditEventType: "group.deleted", ReleasesGroupQuota: true, Now: f.Now,
	}); err != nil {
		t.Fatalf("削除の CommitGroupImportRow: %v", err)
	}
	if got := findImported(t, f, group.ID); got != nil {
		t.Fatalf("削除した Group が残る: %+v", got)
	}
	if groups, err := f.Groups.ListGroupsByUser(ctx, f.TenantID, f.MemberUserID); err != nil || len(groups) != 0 {
		t.Fatalf("削除した Group の所属 = (%+v, %v)", groups, err)
	}
	if got := groupsUsage(t, f); got != before-1 {
		t.Fatalf("削除の後の使用量 = %d、%d のはず", got, before-1)
	}
}

// importMemberships は、所属の行が手動の所属を加え、解除の行が外すことを確かめる。
//
//spec:covers REQ-IDMANAGEMENT-024: 所属の行は出所のない所属を手動の所属として加え、解除の行は所属を外すこと。
func importMemberships(t *testing.T, f ImportFixture) {
	t.Helper()
	ctx := context.Background()
	group := importedGroup(f)
	if err := f.Groups.Create(ctx, group); err != nil {
		t.Fatalf("Save: %v", err)
	}
	base := groupports.GroupMembershipImportRowMutation{
		TenantID: f.TenantID, GroupID: group.ID, UserID: f.MemberUserID, ActorUserID: f.ActorUserID,
		AuditEventType: "group.membership_imported", Now: f.Now,
	}
	add := base
	add.Member = &groupdomain.GroupMember{GroupID: group.ID, UserID: f.MemberUserID, CreatedAt: f.Now}
	if err := f.Memberships.CommitGroupMembershipImportRow(ctx, add); err != nil {
		t.Fatalf("追加の CommitGroupMembershipImportRow: %v", err)
	}
	members, err := f.Groups.ListMembersByGroup(ctx, f.TenantID, group.ID)
	if err != nil || len(members) != 1 || members[0].UserID != f.MemberUserID || members[0].Source != groupdomain.MembershipSourceManual {
		t.Fatalf("追加した所属 = (%+v, %v)、手動の 1 件のはず", members, err)
	}
	release := base
	release.Release = true
	if err := f.Memberships.CommitGroupMembershipImportRow(ctx, release); err != nil {
		t.Fatalf("解除の CommitGroupMembershipImportRow: %v", err)
	}
	if members, err := f.Groups.ListMembersByGroup(ctx, f.TenantID, group.ID); err != nil || len(members) != 0 {
		t.Fatalf("解除した後の所属 = (%+v, %v)", members, err)
	}
}
