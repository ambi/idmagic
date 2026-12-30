package usecases

import (
	"testing"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	groupdomain "github.com/ambi/idmagic/idmagic/idmanagement/group/domain"
	pgstore "github.com/ambi/idmagic/idmagic/idmanagement/internal/testing_pgstore"
)

//spec:covers EX-IDMANAGEMENT-072-01: name による照合と行の重複の判定が、前後の空白と大文字と小文字を区別しないこと。
func TestGroupCSVMatchesNamesCaseInsensitively(t *testing.T) {
	f := newGroupImportFixture(t)
	f.seedGroup(t, "group-1", "engineering", groupdomain.GroupMembershipManual)
	rows := planRows(t, f, "name\n ENGINEERING \nEngineering\n")
	first := rowByNumber(t, rows, 2)
	if first.Before == nil || first.Before.ID != pgstore.ID("group-1") {
		t.Fatalf("row 2 = %+v, want the existing engineering", first)
	}
	if second := rowByNumber(t, rows, 3); second.Error == nil || second.Error.Code != "duplicate_name" {
		t.Fatalf("row 3 = %+v, want duplicate_name", second)
	}
}

//spec:covers REQ-IDMANAGEMENT-072, EX-IDMANAGEMENT-072-02: 表示名付きの連絡先からアドレスを取り出して小文字で保存し、不正な形式を拒否すること。
func TestGroupCSVNormalizesAContactWithADisplayName(t *testing.T) {
	f := newGroupImportFixture(t)
	document := "name,email\nsales, Sales <Sales@Example.TEST> \nsupport,Support@Example.TEST\ninvalid,not-an-address\n"
	rows := planRows(t, f, document)
	if row := rowByNumber(t, rows, 2); row.Error != nil || row.Group == nil || row.Group.Email == nil || *row.Group.Email != "sales@example.test" {
		t.Fatalf("row 2 = %+v, want sales@example.test", row)
	}
	if row := rowByNumber(t, rows, 3); row.Group == nil || row.Group.Email == nil || *row.Group.Email != "support@example.test" {
		t.Fatalf("row 3 = %+v, want support@example.test", row)
	}
	if row := rowByNumber(t, rows, 4); row.Error == nil || row.Error.Code != "invalid_email" {
		t.Fatalf("row 4 = %+v, want invalid_email", row)
	}
	f.applyCSV(t, document)
	groups, err := f.groupRepo.ListAll(f.ctx, pgstore.ID("acme"))
	if err != nil || len(groups) != 2 {
		t.Fatalf("groups=%v err=%v, want sales and support", groups, err)
	}
	for _, group := range groups {
		if group.Email == nil || *group.Email != group.Name+"@example.test" {
			t.Fatalf("%s email=%v, want normalized address", group.Name, group.Email)
		}
	}
}

//spec:covers REQ-IDMANAGEMENT-072: 空の dynamic_rule_enabled のセルが現在の有効か無効かを保ち、式のセルの前後の空白を除くこと。
func TestGroupCSVEmptyEnabledCellKeepsTheCurrentState(t *testing.T) {
	f := newGroupImportFixture(t)
	f.seedGroup(t, "group-1", "dyn", groupdomain.GroupMembershipDynamic)
	if err := testing_put.DynamicRule(f.ctx, f.groupRepo, &groupdomain.DynamicGroupRule{
		GroupID: pgstore.ID("group-1"), TenantID: pgstore.ID("acme"), Expression: `user.preferred_username.size() > 0`, Enabled: true, Version: 4,
		ReferencedAttributes: []string{"preferred_username"}, CreatedAt: f.now, UpdatedAt: f.now,
	}); err != nil {
		t.Fatal(err)
	}
	rows := planRows(t, f, "id,dynamic_rule_expression,dynamic_rule_enabled\n"+pgstore.ID("group-1")+",  user.preferred_username.size() > 0  ,\n")
	row := rowByNumber(t, rows, 2)
	if row.Error != nil || row.Action != groupdomain.GroupImportUnchanged {
		t.Fatalf("row = %+v, want unchanged", row)
	}
	if row.Rule == nil || !row.Rule.Enabled || row.Rule.Expression != `user.preferred_username.size() > 0` {
		t.Fatalf("rule = %+v, want the trimmed expression still enabled", row.Rule)
	}
}
