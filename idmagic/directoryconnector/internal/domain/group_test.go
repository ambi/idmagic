package domain

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
)

//spec:covers REQ-DIRECTORYCONNECTOR-009: AD のグループは objectGUID を標準の base64 にした外部の不変 ID と cn の名前で写し、メンバーは識別名を大文字と小文字、区切りの後の空白を区別せずに表で引いて、一度だけ並べる。
func TestMapGroupEntry(t *testing.T) {
	guid := []byte("0123456789abcdef")
	members := map[string]string{NormalizeDN("CN=Alice,OU=People,DC=example"): "alice-id", NormalizeDN("cn=bob,ou=people,dc=example"): "bob-id"}
	entry := Entry{DN: "CN=Sales,OU=Groups,DC=example", Attributes: []Attribute{
		{Name: "objectGUID", Values: [][]byte{guid}},
		{Name: "cn", Values: [][]byte{[]byte("Sales")}},
		{Name: "Member", Values: [][]byte{[]byte("cn=alice, ou=people, dc=example"), []byte("CN=Carol,OU=Elsewhere"), []byte("CN=Bob,OU=People,DC=example"), []byte("CN=Alice,OU=People,DC=example")}},
	}}
	item, err := MapGroupEntry(ActiveDirectory, AttributeMapping{}, entry, members)
	if err != nil {
		t.Fatal(err)
	}
	if item.ExternalID != "MDEyMzQ1Njc4OWFiY2RlZg==" || item.Name != "Sales" || strings.Join(item.Members, ",") != "alice-id,bob-id" {
		t.Fatalf("item = %+v", item)
	}

	for name, broken := range map[string]struct {
		dialect   Dialect
		entry     Entry
		attribute string
	}{
		"short guid": {ActiveDirectory, Entry{DN: "cn=g", Attributes: []Attribute{{Name: "objectGUID", Values: [][]byte{[]byte("short")}}, {Name: "cn", Values: [][]byte{[]byte("G")}}}}, "objectGUID"},
		"no uuid":    {OpenLDAP, Entry{DN: "cn=g", Attributes: []Attribute{{Name: "cn", Values: [][]byte{[]byte("G")}}}}, "entryUUID"},
		"blank cn":   {OpenLDAP, Entry{DN: "cn=g", Attributes: []Attribute{{Name: "entryUUID", Values: [][]byte{[]byte("u")}}, {Name: "cn", Values: [][]byte{[]byte("  ")}}}}, "cn"},
	} {
		_, err := MapGroupEntry(broken.dialect, AttributeMapping{}, broken.entry, members)
		if incomplete, ok := errors.AsType[*IncompleteEntryError](err); !ok || incomplete.Attribute != broken.attribute {
			t.Errorf("%s: err = %v, want missing %s", name, err, broken.attribute)
		}
	}
}

func groupsOf(n, members, idLength int) []GroupItem {
	items := make([]GroupItem, n)
	for i := range items {
		items[i] = GroupItem{ExternalID: fmt.Sprintf("g%d", i), Name: fmt.Sprintf("Group %d", i), Members: []string{}}
		for j := range members {
			id := fmt.Sprintf("%d-%d-", i, j)
			items[i].Members = append(items[i].Members, id+strings.Repeat("x", max(idLength-len(id), 0)))
		}
	}
	return items
}

func pack(items []GroupItem) [][]GroupItem {
	var batcher GroupBatcher
	var batches [][]GroupItem
	for _, item := range items {
		batches = append(batches, batcher.Add(item)...)
	}
	if last := batcher.Flush(); last != nil {
		batches = append(batches, last)
	}
	return batches
}

//spec:covers REQ-DIRECTORYCONNECTOR-009: Group のバッチは 100 件以下、メンバーの参照の和が 1,000 件以下、本文が 64 KiB 以下であり、収まらない Group は同じ外部の不変 ID と名前の項目に分けて別のバッチへ入れ、読んだ順とメンバーをすべて保つ。
func TestGroupBatcherRespectsTheBatchLimits(t *testing.T) {
	for name, tc := range map[string]struct {
		items []GroupItem
		sizes []int
	}{
		"items":           {groupsOf(250, 0, 0), []int{100, 100, 50}},
		"member sum":      {groupsOf(5, 300, 10), []int{3, 2}},
		"large group":     {groupsOf(1, 2500, 10), []int{1, 1, 1}},
		"long member ids": {groupsOf(1, 1000, 256), []int{1, 1, 1, 1, 1}},
	} {
		t.Run(name, func(t *testing.T) {
			batches := pack(tc.items)
			sizes := make([]int, len(batches))
			sent := map[string][]string{}
			var order []string
			for i, batch := range batches {
				sizes[i] = len(batch)
				members := 0
				seen := map[string]bool{}
				for _, item := range batch {
					if seen[item.ExternalID] {
						t.Fatalf("batch %d carries %s twice", i, item.ExternalID)
					}
					seen[item.ExternalID] = true
					members += len(item.Members)
					if len(order) == 0 || order[len(order)-1] != item.ExternalID {
						order = append(order, item.ExternalID)
					}
					sent[item.ExternalID] = append(sent[item.ExternalID], item.Members...)
				}
				body, err := json.Marshal(map[string]any{"batch_id": strings.Repeat("b", 200), "items": batch})
				if err != nil {
					t.Fatal(err)
				}
				if members > MaxBatchMembers || len(body) > 64<<10 {
					t.Fatalf("batch %d has %d members and %d bytes", i, members, len(body))
				}
			}
			if fmt.Sprint(sizes) != fmt.Sprint(tc.sizes) {
				t.Fatalf("batch sizes = %v, want %v", sizes, tc.sizes)
			}
			for i, item := range tc.items {
				if order[i] != item.ExternalID || strings.Join(sent[item.ExternalID], ",") != strings.Join(item.Members, ",") {
					t.Fatalf("group %s was not sent whole and in order", item.ExternalID)
				}
			}
		})
	}
}
