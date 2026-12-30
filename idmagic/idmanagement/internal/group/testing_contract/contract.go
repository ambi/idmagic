// Package testing_contract defines the shared group persistence contract.
package testing_contract

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	groupdomain "github.com/ambi/idmagic/idmagic/idmanagement/group/domain"
	groupports "github.com/ambi/idmagic/idmagic/idmanagement/group/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/shared/testing_invariants"
)

type Fixture struct {
	Repository groupports.GroupRepository
	TenantID   string
	UserID     string
	// AgentID は TenantID に存在する Agent である。AgentGroup はその Agent を成員にするエージェントの Group で、まだ保存していない。
	AgentID    string
	AgentGroup *groupdomain.Group
	Group      *groupdomain.Group
	Now        time.Time
}

type NewFixture func(t *testing.T) Fixture

func Run(t *testing.T, newFixture NewFixture) {
	t.Helper()
	t.Run("role delegation", func(t *testing.T) { roleDelegation(t, newFixture) })
	t.Run("agent members", func(t *testing.T) { agentMembers(t, newFixture(t)) })
	f := newFixture(t)
	ctx := context.Background()
	if err := f.Repository.Create(ctx, f.Group); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := f.Repository.FindByID(ctx, f.TenantID, f.Group.ID)
	if err != nil || got == nil || got.Name != f.Group.Name {
		t.Fatalf("FindByID = (%+v, %v)", got, err)
	}
	testing_invariants.RequireRejected(t, *f.Group,
		func(g *groupdomain.Group) error {
			_, err := f.Repository.Update(ctx, f.TenantID, f.Group.ID, func(*groupdomain.Group, []*groupdomain.GroupMember, *groupdomain.DynamicGroupRule) (*groupdomain.Group, error) {
				return g, nil
			})
			return err
		},
		func() (*groupdomain.Group, error) { return f.Repository.FindByID(ctx, f.TenantID, f.Group.ID) })
	testing_invariants.RequireUpdateLocksRow(t, func(during func()) error {
		_, err := f.Repository.Update(ctx, f.TenantID, f.Group.ID, func(current *groupdomain.Group, _ []*groupdomain.GroupMember, _ *groupdomain.DynamicGroupRule) (*groupdomain.Group, error) {
			during()
			return current, nil
		})
		return err
	})
	other := *f.Group
	other.Name = "other-group"
	testing_invariants.RequireCreateKeepsExisting(t, &other,
		func(g *groupdomain.Group) error { return f.Repository.Create(ctx, g) },
		func() (*groupdomain.Group, error) { return f.Repository.FindByID(ctx, f.TenantID, f.Group.ID) })
	all, err := f.Repository.ListAll(ctx, f.TenantID)
	if err != nil || len(all) == 0 || all[0].ID != f.Group.ID {
		t.Fatalf("ListAll = (%+v, %v)", all, err)
	}
	if count, err := f.Repository.Count(ctx, f.TenantID); err != nil || count < 1 {
		t.Fatalf("Count = (%d, %v)", count, err)
	}
	member := &groupdomain.GroupMember{GroupID: f.Group.ID, UserID: f.UserID, Source: groupdomain.MembershipSourceManual, CreatedAt: f.Now}
	added, err := f.Repository.AddMember(ctx, member)
	if err != nil || !added {
		t.Fatalf("AddMember = (%v, %v)", added, err)
	}
	if added, err := f.Repository.AddMember(ctx, member); err != nil || added {
		t.Fatalf("duplicate AddMember = (%v, %v)", added, err)
	}
	members, err := f.Repository.ListMembersByGroup(ctx, f.TenantID, f.Group.ID)
	if err != nil || len(members) != 1 || members[0].UserID != f.UserID {
		t.Fatalf("ListMembersByGroup = (%+v, %v)", members, err)
	}
	testing_invariants.RequireRejected(t, *member,
		func(m *groupdomain.GroupMember) error { _, err := f.Repository.AddMember(ctx, m); return err },
		func() (*groupdomain.GroupMember, error) {
			got, err := f.Repository.ListMembersByGroup(ctx, f.TenantID, f.Group.ID)
			if err != nil || len(got) != 1 {
				return nil, err
			}
			return got[0], nil
		})
	if removed, err := f.Repository.RemoveMember(ctx, f.TenantID, f.Group.ID, f.UserID); err != nil || !removed {
		t.Fatalf("RemoveMember = (%v, %v)", removed, err)
	}
	if removed, err := f.Repository.RemoveMember(ctx, f.TenantID, f.Group.ID, f.UserID); err != nil || removed {
		t.Fatalf("duplicate RemoveMember = (%v, %v)", removed, err)
	}
	if err := f.Repository.Delete(ctx, f.TenantID, f.Group.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if got, err := f.Repository.FindByID(ctx, f.TenantID, f.Group.ID); err != nil || got != nil {
		t.Fatalf("FindByID after delete = (%+v, %v)", got, err)
	}
	t.Run("previous page stays in the tenant", func(t *testing.T) { groupListContract(t, f) })
	t.Run("query filters by name, email and id", func(t *testing.T) { groupQueryContract(t, f) })
}

//spec:covers REQ-IDMANAGEMENT-111: 絞り込みの一覧、前のページ、件数が、名前、メールアドレス、ID を大文字と小文字を区別せずに部分一致で照合し、LIKE の記号を文字として扱い、別テナントの Group を含めないこと。
func groupQueryContract(t *testing.T, f Fixture) {
	t.Helper()
	ctx := t.Context()
	save := func(name, email string) groupdomain.Group {
		t.Helper()
		id, err := spec.NewUUIDv4()
		if err != nil {
			t.Fatal(err)
		}
		row := *f.Group
		row.ID, row.Name, row.Email = id, name, nil
		if email != "" {
			row.Email = &email
		}
		if err := f.Repository.Create(ctx, &row); err != nil {
			t.Fatalf("Save %s: %v", name, err)
		}
		return row
	}
	sales := save("Query Sales", "")
	save("Query Ops", "oncall@example.test")
	club := save("Query 100% Club", "")
	names := func(groups []*groupdomain.Group) []string {
		out := make([]string, 0, len(groups))
		for _, group := range groups {
			out = append(out, group.Name)
		}
		return out
	}
	cases := []struct {
		query string
		want  []string
	}{
		{query: "SALES", want: []string{"Query Sales"}},
		{query: "ONCALL@EXAMPLE", want: []string{"Query Ops"}},
		{query: sales.ID[:13], want: []string{"Query Sales"}},
		{query: "%", want: []string{"Query 100% Club"}},
		{query: "_", want: []string{}},
		{query: "query", want: []string{"Query 100% Club", "Query Ops", "Query Sales"}},
	}
	for _, tc := range cases {
		page, err := f.Repository.ListPageFiltered(ctx, f.TenantID, tc.query, "", "", 10)
		if err != nil || !slices.Equal(names(page), tc.want) {
			t.Fatalf("ListPageFiltered(%q) = (%v, %v), want %v", tc.query, names(page), err, tc.want)
		}
		if count, err := f.Repository.CountFiltered(ctx, f.TenantID, tc.query); err != nil || count != int64(len(tc.want)) {
			t.Fatalf("CountFiltered(%q) = (%d, %v), want %d", tc.query, count, err, len(tc.want))
		}
	}
	after, err := f.Repository.ListPageFiltered(ctx, f.TenantID, "query", club.Name, club.ID, 1)
	if err != nil || !slices.Equal(names(after), []string{"Query Ops"}) {
		t.Fatalf("ListPageFiltered after = (%v, %v), want Query Ops", names(after), err)
	}
	before, err := f.Repository.ListPageBeforeFiltered(ctx, f.TenantID, "query", sales.Name, sales.ID, 1)
	if err != nil || !slices.Equal(names(before), []string{"Query Ops"}) {
		t.Fatalf("ListPageBeforeFiltered = (%v, %v), want Query Ops", names(before), err)
	}
	const otherTenant = "00000000-0000-4000-8000-ffffffffffff"
	if count, err := f.Repository.CountFiltered(ctx, otherTenant, "query"); err != nil || count != 0 {
		t.Fatalf("other tenant CountFiltered = (%d, %v), want 0", count, err)
	}
}

//spec:covers REQ-SYSTEM-025, REQ-SYSTEM-026: グループ一覧の前ページはカーソルを除き、同じテナントの直前の行を返す。
func groupListContract(t *testing.T, f Fixture) {
	t.Helper()
	ctx := t.Context()
	rows := make([]groupdomain.Group, 0, 3)
	for _, name := range []string{"alpha", "bravo", "charlie"} {
		id, err := spec.NewUUIDv4()
		if err != nil {
			t.Fatal(err)
		}
		row := *f.Group
		row.ID, row.Name = id, name
		if err := f.Repository.Create(ctx, &row); err != nil {
			t.Fatal(err)
		}
		rows = append(rows, row)
	}
	page, err := f.Repository.ListPageBefore(ctx, f.TenantID, rows[2].Name, rows[2].ID, 1)
	if err != nil || len(page) != 1 || page[0].ID != rows[1].ID {
		t.Fatalf("ListPageBefore = (%+v, %v), want bravo", page, err)
	}
	const otherTenant = "00000000-0000-4000-8000-ffffffffffff"
	if page, err := f.Repository.ListPageBefore(ctx, otherTenant, rows[2].Name, rows[2].ID, 1); err != nil || len(page) != 0 {
		t.Fatalf("other tenant ListPageBefore = (%+v, %v), want empty", page, err)
	}
}

func roleDelegation(t *testing.T, newFixture NewFixture) {
	t.Helper()
	for _, dynamic := range []bool{false, true} {
		t.Run(map[bool]string{false: "upstream", true: "dynamic"}[dynamic], func(t *testing.T) {
			f := newFixture(t)
			ctx := context.Background()
			g := f.Group
			g.Roles = []string{"catalog:read"}
			g.UpstreamManaged = !dynamic
			expression := ""
			member := &groupdomain.GroupMember{GroupID: g.ID, UserID: f.UserID, Source: groupdomain.MembershipSourceManual, CreatedAt: f.Now}
			if dynamic {
				g.MembershipType = groupdomain.GroupMembershipDynamic
				expression = `user.department == "Engineering"`
				member.Source, member.RuleVersion = groupdomain.MembershipSourceDynamicRule, new(int64(1))
			}
			if err := f.Repository.Create(ctx, g); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := f.Repository.Delete(ctx, f.TenantID, g.ID); err != nil {
					t.Error(err)
				}
			})
			if dynamic {
				rule := groupdomain.DynamicGroupRule{TenantID: f.TenantID, GroupID: g.ID, Expression: expression, Enabled: true, Version: 1, CreatedAt: f.Now, UpdatedAt: f.Now}
				if err := testing_put.DynamicRule(ctx, f.Repository, &rule); err != nil {
					t.Fatal(err)
				}
				testing_invariants.RequireRejected(t, rule,
					func(r *groupdomain.DynamicGroupRule) error {
						_, err := f.Repository.UpdateDynamicRule(ctx, f.TenantID, g.ID, func(*groupdomain.DynamicGroupRule) (*groupdomain.DynamicGroupRule, error) { return r, nil })
						return err
					},
					func() (*groupdomain.DynamicGroupRule, error) {
						return f.Repository.FindDynamicRule(ctx, f.TenantID, g.ID)
					})
				testing_invariants.RequireUpdateLocksRow(t, func(during func()) error {
					_, err := f.Repository.UpdateDynamicRule(ctx, f.TenantID, g.ID, func(current *groupdomain.DynamicGroupRule) (*groupdomain.DynamicGroupRule, error) {
						during()
						return current, nil
					})
					return err
				})
			}
			if _, err := f.Repository.AddMember(ctx, member); err != nil {
				t.Fatal(err)
			}
			assertRoles := func(want []string) {
				t.Helper()
				groups, err := f.Repository.ListGroupsByUser(ctx, f.TenantID, f.UserID)
				if err != nil || len(groups) != 1 || !slices.Equal(groups[0].Roles, want) {
					t.Fatalf("membership projection=%+v err=%v, want roles=%v", groups, err, want)
				}
			}
			assertRoles(nil)
			approval := &groupdomain.GroupRoleDelegation{Roles: g.Roles, Expression: expression, ApprovedBy: f.UserID, ApprovedAt: f.Now}
			if err := f.Repository.SetRoleDelegation(ctx, f.TenantID, g.ID, approval, f.Now); err != nil {
				t.Fatal(err)
			}
			assertRoles([]string{"catalog:read"})
			// ロールの変更は、所属を残したまま承認を無効にする。
			g.Roles = []string{"catalog:write"}
			if err := testing_put.Group(ctx, f.Repository, g); err != nil {
				t.Fatal(err)
			}
			assertRoles(nil)
			g.Roles = []string{"catalog:read"}
			if err := testing_put.Group(ctx, f.Repository, g); err != nil {
				t.Fatal(err)
			}
			assertRoles(g.Roles)
			if dynamic {
				// 所属のバージョンが一致しても、式が違えば以前の承認は使えない。
				if err := testing_put.DynamicRule(ctx, f.Repository, &groupdomain.DynamicGroupRule{TenantID: f.TenantID, GroupID: g.ID, Expression: `user.department != ""`, Enabled: true, Version: 1, CreatedAt: f.Now, UpdatedAt: f.Now}); err != nil {
					t.Fatal(err)
				}
				assertRoles(nil)
				if err := testing_put.DynamicRule(ctx, f.Repository, &groupdomain.DynamicGroupRule{TenantID: f.TenantID, GroupID: g.ID, Expression: expression, Enabled: true, Version: 1, CreatedAt: f.Now, UpdatedAt: f.Now}); err != nil {
					t.Fatal(err)
				}
				assertRoles(g.Roles)
			}
			// 通常の保存は承認を消すことも、上流管理を解除することもできない。
			g.UpstreamManaged = false
			if err := testing_put.Group(ctx, f.Repository, g); err != nil {
				t.Fatal(err)
			}
			assertRoles([]string{"catalog:read"})
			if err := f.Repository.SetRoleDelegation(ctx, f.TenantID, g.ID, nil, f.Now); err != nil {
				t.Fatal(err)
			}
			g.RoleDelegation = approval
			if err := testing_put.Group(ctx, f.Repository, g); err != nil {
				t.Fatal(err)
			}
			assertRoles(nil)
			if err := f.Repository.SetRoleDelegation(ctx, "00000000-0000-4000-8000-ffffffffffff", g.ID, approval, f.Now); !errors.Is(err, groupdomain.ErrDelegationGroupNotFound) {
				t.Fatalf("foreign approval err=%v, want missing group", err)
			}
			assertRoles(nil)
		})
	}
}

// agentMembers は、エージェントの Group の種類と所属を保ち、冪等に追加と削除を行い、Agent の所属を一括で消せることを確かめる。
func agentMembers(t *testing.T, f Fixture) {
	t.Helper()
	ctx := context.Background()
	group := f.AgentGroup
	if err := f.Repository.Create(ctx, group); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if got, err := f.Repository.FindByID(ctx, f.TenantID, group.ID); err != nil || got == nil || got.MemberType.Effective() != groupdomain.GroupMemberAgent {
		t.Fatalf("FindByID = (%+v, %v), want an agent group", got, err)
	}
	member := &groupdomain.GroupAgentMember{GroupID: group.ID, AgentID: f.AgentID, CreatedAt: f.Now}
	if added, err := f.Repository.AddAgentMember(ctx, f.TenantID, member); err != nil || !added {
		t.Fatalf("AddAgentMember = (%v, %v)", added, err)
	}
	if added, err := f.Repository.AddAgentMember(ctx, f.TenantID, member); err != nil || added {
		t.Fatalf("duplicate AddAgentMember = (%v, %v)", added, err)
	}
	members, err := f.Repository.ListAgentMembersByGroup(ctx, f.TenantID, group.ID)
	if err != nil || len(members) != 1 || members[0].AgentID != f.AgentID {
		t.Fatalf("ListAgentMembersByGroup = (%+v, %v)", members, err)
	}
	if count, err := f.Repository.CountMembers(ctx, f.TenantID, group.ID); err != nil || count != 1 {
		t.Fatalf("CountMembers = (%d, %v)", count, err)
	}
	if ids, err := f.Repository.ListGroupIDsByAgent(ctx, f.TenantID, f.AgentID); err != nil || !slices.Equal(ids, []string{group.ID}) {
		t.Fatalf("ListGroupIDsByAgent = (%v, %v)", ids, err)
	}
	if removed, err := f.Repository.RemoveAgentMember(ctx, f.TenantID, group.ID, f.AgentID); err != nil || !removed {
		t.Fatalf("RemoveAgentMember = (%v, %v)", removed, err)
	}
	if removed, err := f.Repository.RemoveAgentMember(ctx, f.TenantID, group.ID, f.AgentID); err != nil || removed {
		t.Fatalf("repeated RemoveAgentMember = (%v, %v)", removed, err)
	}
	if _, err := f.Repository.AddAgentMember(ctx, f.TenantID, member); err != nil {
		t.Fatal(err)
	}
	if err := f.Repository.RemoveAgentMemberships(ctx, f.TenantID, f.AgentID); err != nil {
		t.Fatal(err)
	}
	if ids, err := f.Repository.ListGroupIDsByAgent(ctx, f.TenantID, f.AgentID); err != nil || len(ids) != 0 {
		t.Fatalf("memberships remain after removing the agent: (%v, %v)", ids, err)
	}
	if _, err := f.Repository.AddAgentMember(ctx, f.TenantID, member); err != nil {
		t.Fatal(err)
	}
	if err := f.Repository.Delete(ctx, f.TenantID, group.ID); err != nil {
		t.Fatal(err)
	}
	if ids, err := f.Repository.ListGroupIDsByAgent(ctx, f.TenantID, f.AgentID); err != nil || len(ids) != 0 {
		t.Fatalf("memberships remain after deleting the group: (%v, %v)", ids, err)
	}
}
