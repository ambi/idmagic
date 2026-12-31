package usecases_test

import (
	"slices"
	"testing"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
)

//spec:covers REQ-SOURCING-005: Group の変更の一部を保存できなければ、名前も所属も元のまま残し、イベントも下流への通知も出さず、同じ要求のやり直しで要求どおりになること。
func TestSCIMGroupChangeIsAppliedWholeOrNotAtAll(t *testing.T) {
	for name, tc := range map[string]struct {
		change func(alice, bob string) map[string]any
		put    bool
		refuse struct{ operation, table string }
	}{
		"PUT で所属を追加できない": {
			put: true,
			change: func(_, bob string) map[string]any {
				return map[string]any{"displayName": "platform", "members": memberOp(bob)}
			},
			refuse: struct{ operation, table string }{"INSERT", "group_members"},
		},
		"PATCH で所属を追加できない": {
			change: func(_, bob string) map[string]any {
				return patchBody(patchOp("replace", "displayName", "platform"), patchOp("replace", "members", memberOp(bob)))
			},
			refuse: struct{ operation, table string }{"INSERT", "group_members"},
		},
		"PATCH で名前を変えられない": {
			change: func(alice, bob string) map[string]any {
				return patchBody(patchOp("add", "members", memberOp(bob)), patchOp("remove", "members", memberOp(alice)), patchOp("replace", "displayName", "platform"))
			},
			refuse: struct{ operation, table string }{"UPDATE", "groups"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			u, events, notifications, _ := scimOwnerWrites(t)
			ctx := t.Context()
			ids := map[string]string{}
			for _, user := range []string{"alice", "bob"} {
				created, err := u.CreateUser(ctx, scimTenant, map[string]any{"userName": user})
				if err != nil {
					t.Fatal(err)
				}
				ids[user] = created["id"].(string)
			}
			group, err := u.CreateGroup(ctx, scimTenant, map[string]any{"displayName": "team", "members": memberOp(ids["alice"])})
			if err != nil {
				t.Fatal(err)
			}
			scimID := group["id"].(string)
			*events, notifications.calls = nil, nil
			change := func() error {
				var err error
				if body := tc.change(ids["alice"], ids["bob"]); tc.put {
					_, err = u.UpdateGroup(ctx, scimTenant, scimID, body)
				} else {
					_, err = u.PatchGroup(ctx, scimTenant, scimID, body)
				}
				return err
			}
			assertGroup := func(displayName, member string) {
				t.Helper()
				got, err := u.GetGroup(ctx, scimTenant, scimID)
				if err != nil {
					t.Fatal(err)
				}
				members := groupMembers(t, got)
				if got["displayName"] != displayName || len(members) != 1 || members[0] != member {
					t.Fatalf("group=%v members=%v, want %s with %s", got["displayName"], members, displayName, member)
				}
			}

			restore := rows.RefuseWrites(t, rows.Isolated(t), tc.refuse.operation, tc.refuse.table)
			if err := change(); err == nil {
				t.Fatal("保存を拒んだのに変更が成功した")
			}
			assertGroup("team", ids["alice"])
			if len(*events) != 0 || len(notifications.calls) != 0 {
				t.Fatalf("events=%v notifications=%v, want none", *events, notifications.calls)
			}

			restore()
			if err := change(); err != nil {
				t.Fatalf("やり直した変更: %v", err)
			}
			assertGroup("platform", ids["bob"])
			got := slices.Sorted(slices.Values(*events))
			if !slices.Equal(got, []string{"GroupMemberAdded", "GroupMemberRemoved", "GroupUpdated"}) {
				t.Fatalf("events=%v", *events)
			}
		})
	}
}
