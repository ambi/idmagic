package usecases

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	directoryconnectordomain "github.com/ambi/idmagic/idmagic/directoryconnector/internal/domain"
)

const groupFilter = "(objectClass=groupOfNames)"

func groupEntry(dn, uuid, cn string, members ...string) directoryconnectordomain.Entry {
	entry := directoryconnectordomain.Entry{DN: dn}
	if uuid != "" {
		entry.Attributes = append(entry.Attributes, directoryconnectordomain.Attribute{Name: "entryUUID", Values: [][]byte{[]byte(uuid)}})
	}
	if cn != "" {
		entry.Attributes = append(entry.Attributes, directoryconnectordomain.Attribute{Name: "cn", Values: [][]byte{[]byte(cn)}})
	}
	values := make([][]byte, len(members))
	for i, member := range members {
		values[i] = []byte(member)
	}
	entry.Attributes = append(entry.Attributes, directoryconnectordomain.Attribute{Name: "member", Values: values})
	return entry
}

//spec:covers REQ-DIRECTORYCONNECTOR-009, REQ-DIRECTORYCONNECTOR-010: Group の選択した名前の属性を変換し、不変 ID と所属を保つ。変換結果が空白だけなら同期と設定確認を中断し、完了と位置の更新を行わない。
func TestSyncTransformsGroupNameAndRejectsEmptyResult(t *testing.T) {
	h := newHarness(t, people(1))
	h.syncer.Scope.GroupFilter = groupFilter
	entry := groupEntry("cn=sales,ou=groups", "uuid-sales", "sales", "uid=u0,ou=people")
	entry.Attributes = append(entry.Attributes, directoryconnectordomain.Attribute{Name: "description", Values: [][]byte{[]byte("Sales Team")}})
	h.dir.byFilter = map[string][]directoryconnectordomain.Entry{groupFilter: {entry}}
	mapping, err := directoryconnectordomain.EffectiveGroupMapping(map[string]string{"name": "description"})
	if err != nil {
		t.Fatal(err)
	}
	transform, err := directoryconnectordomain.NewAttributeTransform("^", "AD-")
	if err != nil {
		t.Fatal(err)
	}
	h.syncer.GroupMapping = directoryconnectordomain.AttributeMapping{Attributes: mapping, Transforms: directoryconnectordomain.AttributeTransforms{"name": transform}}
	if _, err := h.syncer.SyncOnce(t.Context()); err != nil {
		t.Fatal(err)
	}
	want := []directoryconnectordomain.GroupItem{{ExternalID: "uuid-sales", Name: "AD-Sales Team", Members: []string{"uuid-0"}}}
	if got := h.api.groups["run1-2"]; !reflect.DeepEqual(got, want) {
		t.Fatalf("groups = %+v, want %+v", got, want)
	}

	committed := *h.cursors.cursor
	h.now = h.now.Add(h.syncer.FullInterval)
	h.api.calls = nil
	empty, err := directoryconnectordomain.NewAttributeTransform("^.+$", " ")
	if err != nil {
		t.Fatal(err)
	}
	h.syncer.GroupMapping.Transforms["name"] = empty
	if _, err := h.syncer.SyncOnce(t.Context()); err == nil || !strings.Contains(err.Error(), "group name transform produced an empty name") {
		t.Fatalf("sync: err=%v", err)
	}
	if want := []string{"heartbeat", "start full", "batch run2-1"}; !slices.Equal(h.api.calls, want) {
		t.Fatalf("calls = %v, want %v", h.api.calls, want)
	}
	if !reflect.DeepEqual(*h.cursors.cursor, committed) {
		t.Fatalf("cursor = %+v, want %+v", h.cursors.cursor, committed)
	}
	h.api.calls = nil
	if _, err := Check(t.Context(), h.dir, h.syncer.Dialect, h.syncer.Scope, h.syncer.Mapping, h.syncer.GroupMapping); err == nil ||
		!strings.Contains(err.Error(), "group name transform produced an empty name") || len(h.api.calls) != 0 ||
		!reflect.DeepEqual(*h.cursors.cursor, committed) {
		t.Fatalf("check: err=%v calls=%v cursor=%+v", err, h.api.calls, h.cursors.cursor)
	}
}

//spec:covers REQ-DIRECTORYCONNECTOR-009: User を送り終えてから Group を続く番号のバッチで送り、member の DN を検索の範囲の User の外部の不変 ID へ写して範囲外の DN を落とし、cn のないグループをログへ出して飛ばし、User と Group の項目の和で完了する。
func TestSyncSendsSelectedGroupsAfterTheUsers(t *testing.T) {
	h := newHarness(t, people(3))
	h.syncer.Scope.GroupFilter = groupFilter
	h.dir.byFilter = map[string][]directoryconnectordomain.Entry{groupFilter: {
		groupEntry("cn=sales,ou=groups", "uuid-sales", "Sales", "UID=u0, OU=People", "uid=outside,ou=other", "uid=u2,ou=people", "uid=u0,ou=people"),
		groupEntry("cn=noname,ou=groups", "uuid-noname", ""),
		groupEntry("cn=empty,ou=groups", "uuid-empty", "Empty"),
	}}

	result, err := h.syncer.SyncOnce(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	wantCalls := []string{"heartbeat", "start full", "batch run1-1", "groups run1-2", "complete run1 5"}
	if !slices.Equal(h.api.calls, wantCalls) {
		t.Fatalf("calls = %v, want %v", h.api.calls, wantCalls)
	}
	want := []directoryconnectordomain.GroupItem{
		{ExternalID: "uuid-sales", Name: "Sales", Members: []string{"uuid-0", "uuid-2"}},
		{ExternalID: "uuid-empty", Name: "Empty", Members: []string{}},
	}
	if got := h.api.groups["run1-2"]; !slices.EqualFunc(got, want, func(a, b directoryconnectordomain.GroupItem) bool {
		return a.ExternalID == b.ExternalID && a.Name == b.Name && slices.Equal(a.Members, b.Members)
	}) {
		t.Fatalf("group batch = %+v, want %+v", got, want)
	}
	if result.Items != 5 || result.Skipped != 1 {
		t.Fatalf("result = %+v", result)
	}
	if log := h.log.String(); !strings.Contains(log, "cn=noname,ou=groups") || !strings.Contains(log, `"missing_attribute":"cn"`) {
		t.Fatalf("log does not name the skipped group: %s", log)
	}

	// 差分の実行では、グループの検索にも位置の条件を付け、メンバーの表は範囲の全件から作る。
	h.now = h.now.Add(time.Hour)
	h.api.calls = nil
	if _, err := h.syncer.SyncOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	since := "(modifyTimestamp>=20261024115500Z)"
	wantFilters := []string{"(&(objectClass=inetOrgPerson)" + since + ")", "(objectClass=inetOrgPerson)", "(&" + groupFilter + since + ")"}
	if got := h.dir.filters[3:]; !slices.Equal(got, wantFilters) {
		t.Fatalf("incremental filters = %v, want %v", got, wantFilters)
	}
}

//spec:covers REQ-DIRECTORYCONNECTOR-009: ldap.group_filter を設定しないとき、グループを検索せず、Group のバッチを送らない。
func TestSyncWithoutAGroupFilterReadsNoGroups(t *testing.T) {
	h := newHarness(t, people(3))
	if _, err := h.syncer.SyncOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(h.dir.filters, []string{"(objectClass=inetOrgPerson)"}) || len(h.api.groups) != 0 {
		t.Fatalf("filters = %v, group batches = %v", h.dir.filters, h.api.groups)
	}
}

//spec:covers REQ-DIRECTORYCONNECTOR-009: メンバーが 1 バッチに収まらない Group を、同じ外部の不変 ID と名前の項目に分けて続くバッチで送り、分けた項目の数で完了する。
func TestSyncSplitsALargeGroupAcrossBatches(t *testing.T) {
	h := newHarness(t, people(2500))
	h.syncer.Scope.GroupFilter = groupFilter
	members := make([]string, 2500)
	for i := range members {
		members[i] = fmt.Sprintf("uid=u%d,ou=people", i)
	}
	h.dir.byFilter = map[string][]directoryconnectordomain.Entry{groupFilter: {
		groupEntry("cn=all,ou=groups", "uuid-all", "All", members...),
		groupEntry("cn=small,ou=groups", "uuid-small", "Small", members[0]),
	}}
	if _, err := h.syncer.SyncOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if last := h.api.calls[len(h.api.calls)-1]; last != "complete run1 2504" {
		t.Fatalf("completion = %s, want 2500 users and 4 group items", last)
	}
	seen := map[string]bool{}
	for batch := 26; batch <= 28; batch++ {
		items := h.api.groups[fmt.Sprintf("run1-%d", batch)]
		if len(items) == 0 || items[0].ExternalID != "uuid-all" || items[0].Name != "All" {
			t.Fatalf("batch %d = %+v", batch, items)
		}
		for _, member := range items[0].Members {
			seen[member] = true
		}
	}
	if len(seen) != 2500 {
		t.Fatalf("members sent = %d, want 2500", len(seen))
	}
	if small := h.api.groups["run1-28"]; len(small) != 2 || small[1].ExternalID != "uuid-small" {
		t.Fatalf("last batch = %+v, want the small group after the last part", small)
	}
}
