package testing_contract

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	appdomain "github.com/ambi/idmagic/idmagic/application/domain"
	appports "github.com/ambi/idmagic/idmagic/application/ports"
	"github.com/ambi/idmagic/idmagic/shared/testing_invariants"
	"github.com/ambi/idmagic/idmagic/shared/testing_roundtrip"
)

func newApplication(f Fixture, name string) *appdomain.Application {
	return &appdomain.Application{
		TenantID: f.TenantA, ID: f.NewID(), Name: name, Kind: appdomain.ApplicationWeblink, Status: appdomain.ApplicationActive,
		LaunchURL: "https://app.example/launch", CategoryIDs: []string{}, CreatedAt: f.Now, UpdatedAt: f.Now,
	}
}

func saveApplication(t *testing.T, f Fixture, app *appdomain.Application) {
	t.Helper()
	if err := f.Applications.Create(context.Background(), app); err != nil {
		t.Fatalf("Create: %v", err)
	}
}

func findApplication(t *testing.T, f Fixture, tenantID, id string) *appdomain.Application {
	t.Helper()
	got, err := f.Applications.FindByID(context.Background(), tenantID, id)
	if err != nil {
		t.Fatalf("FindByID: %v", err)
	}
	return got
}

// applicationRoundTrip は、プロトコルとともに作ったアプリケーションのすべての項目を、ID、プロトコル、一覧のどれからも
// 読み戻すことを確かめる。ポータル、割り当てのゲート、プロトコルの入口は、読み出したアプリケーションで判定する。
//
//spec:covers REQ-APPLICATION-007: プロトコルとともに作ったアプリケーションの名前、種類、状態、アイコン、起動 URL、プロトコル、カテゴリを、ID、プロトコル、一覧のどれからも読み戻すこと。
func applicationRoundTrip(t *testing.T, f Fixture) {
	t.Helper()
	ctx := context.Background()
	full := newApplication(f, "Round trip")
	full.Kind, full.Status = appdomain.ApplicationFederated, appdomain.ApplicationDisabled
	full.IconURL, full.IconObjectKey = "https://cdn.example/icon.png", "icons/"+full.ID
	full.Protocol = &appdomain.ApplicationProtocol{Type: appdomain.ApplicationProtocolOIDC, ClientID: f.ClientID}
	full.CategoryIDs = []string{f.CategoryA, f.CategoryB}
	full.UpdatedAt = f.Now.Add(time.Second)
	testing_roundtrip.RequireFullyPopulated(t, *full,
		testing_roundtrip.Except("Protocol.Wtrealm", "プロトコルは種類ごとに一つの鍵だけを持ち、OIDC はクライアント ID で結び付く"),
		testing_roundtrip.Except("Protocol.EntityID", "プロトコルは種類ごとに一つの鍵だけを持ち、OIDC はクライアント ID で結び付く"))
	if err := f.Applications.Create(ctx, full); err != nil {
		t.Fatalf("Create: %v", err)
	}
	got := findApplication(t, f, f.TenantA, full.ID)
	if got == nil {
		t.Fatal("作ったアプリケーションを読めない")
	}
	testing_roundtrip.AssertEqual(t, *full, *got)
	testing_invariants.RequireUpdateLocksRow(t, func(during func()) error {
		_, err := f.Applications.Update(ctx, f.TenantA, full.ID, func(current *appdomain.Application) (*appdomain.Application, error) {
			during()
			return current, nil
		})
		return err
	})
	recreated := newApplication(f, "Recreated")
	recreated.ID = full.ID
	testing_invariants.RequireCreateKeepsExisting(t, recreated,
		func(app *appdomain.Application) error { return f.Applications.Create(ctx, app) },
		func() (*appdomain.Application, error) { return f.Applications.FindByID(ctx, f.TenantA, full.ID) })
	byProtocol, err := f.Applications.FindByProtocol(ctx, f.TenantA, appdomain.ApplicationProtocolOIDC, f.ClientID)
	if err != nil || byProtocol == nil {
		t.Fatalf("FindByProtocol = (%+v, %v)", byProtocol, err)
	}
	testing_roundtrip.AssertEqual(t, *full, *byProtocol)
	for _, miss := range []struct {
		protocol appdomain.ApplicationProtocolType
		key      string
	}{{appdomain.ApplicationProtocolSAML, f.ClientID}, {appdomain.ApplicationProtocolOIDC, f.NewID()}, {appdomain.ApplicationProtocolOIDC, ""}} {
		if got, err := f.Applications.FindByProtocol(ctx, f.TenantA, miss.protocol, miss.key); err != nil || got != nil {
			t.Fatalf("FindByProtocol(%s, %q) = (%+v, %v)、見つからないはず", miss.protocol, miss.key, got, err)
		}
	}
	all, err := f.Applications.ListAll(ctx, f.TenantA)
	if err != nil {
		t.Fatalf("ListAll: %v", err)
	}
	index := slices.IndexFunc(all, func(app *appdomain.Application) bool { return app.ID == full.ID })
	if index < 0 {
		t.Fatalf("ListAll にアプリケーションがない: %+v", all)
	}
	testing_roundtrip.AssertEqual(t, *full, *all[index])
}

// applicationTenant は、別のテナントを指定した参照と削除がアプリケーションに届かないことを確かめる。
//
//spec:covers REQ-APPLICATION-007, EX-APPLICATION-007-03: 別のテナントを指定した ID とプロトコルの検索はアプリケーションを返さず、一覧に含めず、削除はアプリケーションを消さないこと。
func applicationTenant(t *testing.T, f Fixture) {
	t.Helper()
	ctx := context.Background()
	app := newApplication(f, "Owned")
	app.Kind = appdomain.ApplicationFederated
	app.Protocol = &appdomain.ApplicationProtocol{Type: appdomain.ApplicationProtocolOIDC, ClientID: f.ClientID}
	if err := f.Applications.Create(ctx, app); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if got := findApplication(t, f, f.TenantB, app.ID); got != nil {
		t.Fatalf("別のテナントの FindByID = %+v", got)
	}
	if got := findApplication(t, f, f.TenantA, "missing"); got != nil {
		t.Fatalf("UUID でない ID の FindByID = %+v", got)
	}
	if got, err := f.Applications.FindByProtocol(ctx, f.TenantB, appdomain.ApplicationProtocolOIDC, f.ClientID); err != nil || got != nil {
		t.Fatalf("別のテナントの FindByProtocol = (%+v, %v)", got, err)
	}
	if listed, err := f.Applications.ListAll(ctx, f.TenantB); err != nil || slices.ContainsFunc(listed, func(a *appdomain.Application) bool { return a.ID == app.ID }) {
		t.Fatalf("別のテナントの ListAll = (%+v, %v)", listed, err)
	}
	if err := f.Applications.Delete(ctx, f.TenantB, app.ID); err != nil {
		t.Fatalf("別のテナントの Delete: %v", err)
	}
	if got := findApplication(t, f, f.TenantA, app.ID); got == nil {
		t.Fatal("別のテナントの Delete でアプリケーションが消えた")
	}
}

var errNoChange = errors.New("contract: no change")

// applicationUpdate は、更新が現在の値に変更を適用して保存し、変更が失敗すれば何も変えないことを確かめる。
//
//spec:covers REQ-APPLICATION-007: アプリケーションの更新は現在の値に変更を適用して保存し、変更が失敗すれば何も変えないこと。
func applicationUpdate(t *testing.T, f Fixture) {
	t.Helper()
	ctx := context.Background()
	app := newApplication(f, "Before")
	saveApplication(t, f, app)
	updated, err := f.Applications.Update(ctx, f.TenantA, app.ID, func(current *appdomain.Application) (*appdomain.Application, error) {
		if current == nil || current.ID != app.ID {
			t.Fatalf("Update に渡った現在の値 = %+v", current)
		}
		current.Name = "After"
		return current, nil
	})
	if err != nil || updated == nil || updated.Name != "After" {
		t.Fatalf("Update = (%+v, %v)", updated, err)
	}
	if _, err := f.Applications.Update(ctx, f.TenantA, app.ID, func(current *appdomain.Application) (*appdomain.Application, error) {
		current.Name = "Discarded"
		return nil, errNoChange
	}); !errors.Is(err, errNoChange) {
		t.Fatalf("失敗する Update: %v", err)
	}
	if got := findApplication(t, f, f.TenantA, app.ID); got == nil || got.Name != "After" {
		t.Fatalf("更新の後のアプリケーション = %+v", got)
	}
}

// applicationPages は、管理者の一覧が (名前, ID) の昇順のキーセットで前後のページと件数を返すことを確かめる。
//
//spec:covers REQ-APPLICATION-007: アプリケーションの一覧は (名前, ID) の昇順に、キーセットの後と前のページを上限まで返し、件数を数えること。
func applicationPages(t *testing.T, f Fixture) {
	t.Helper()
	ctx := context.Background()
	for _, name := range []string{"Delta", "Alpha", "Charlie", "Bravo"} {
		saveApplication(t, f, newApplication(f, name))
	}
	names := func(rows []*appdomain.Application) []string {
		out := make([]string, 0, len(rows))
		for _, row := range rows {
			out = append(out, row.Name)
		}
		return out
	}
	all, err := f.Applications.ListPage(ctx, f.TenantA, "", "", 100)
	if err != nil || !slices.Equal(names(all), []string{"Alpha", "Bravo", "Charlie", "Delta"}) {
		t.Fatalf("ListPage = (%v, %v)", names(all), err)
	}
	if after, err := f.Applications.ListPage(ctx, f.TenantA, all[0].Name, all[0].ID, 2); err != nil || !slices.Equal(names(after), []string{"Bravo", "Charlie"}) {
		t.Fatalf("先頭の後の ListPage = (%v, %v)", names(after), err)
	}
	before, err := f.Applications.ListPageBefore(ctx, f.TenantA, all[3].Name, all[3].ID, 2)
	if err != nil {
		t.Fatalf("ListPageBefore: %v", err)
	}
	got := names(before)
	slices.Sort(got)
	if !slices.Equal(got, []string{"Bravo", "Charlie"}) {
		t.Fatalf("末尾の前の ListPageBefore = %v", names(before))
	}
	if count, err := f.Applications.Count(ctx, f.TenantA); err != nil || count != 4 {
		t.Fatalf("Count = (%d, %v)、4 のはず", count, err)
	}
	if count, err := f.Applications.Count(ctx, f.TenantB); err != nil || count != 0 {
		t.Fatalf("別のテナントの Count = (%d, %v)、0 のはず", count, err)
	}
}

// applicationRemoveCategory は、カテゴリの削除がテナントのアプリケーションからそのカテゴリだけを外すことを確かめる。
//
//spec:covers REQ-APPLICATION-015: カテゴリを削除するとテナントのアプリケーションからそのカテゴリだけを外し、ほかのカテゴリを残すこと。
func applicationRemoveCategory(t *testing.T, f Fixture) {
	t.Helper()
	app := newApplication(f, "Categorized")
	app.CategoryIDs = []string{f.CategoryA, f.CategoryB}
	saveApplication(t, f, app)
	if err := f.Categories.Delete(context.Background(), f.TenantB, f.CategoryA); err != nil {
		t.Fatalf("別のテナントの Delete: %v", err)
	}
	if got := findApplication(t, f, f.TenantA, app.ID); got == nil || !slices.Equal(got.CategoryIDs, app.CategoryIDs) {
		t.Fatalf("別のテナントの削除の後のアプリケーション = %+v", got)
	}
	if err := f.Categories.Delete(context.Background(), f.TenantA, f.CategoryA); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if got := findApplication(t, f, f.TenantA, app.ID); got == nil || !slices.Equal(got.CategoryIDs, []string{f.CategoryB}) {
		t.Fatalf("カテゴリを外したアプリケーション = %+v", got)
	}
}

// iconStore は、アイコンの内容を読み戻し、別のテナントから引けず、アプリケーションごとに消せることを確かめる。
//
//spec:covers REQ-APPLICATION-008, EX-APPLICATION-008-03: アイコンの種類、大きさ、内容を読み戻し、別のテナントからも、UUID でない ID でも見つからず、アプリケーションの削除で消えること。
func iconStore(t *testing.T, f Fixture) {
	t.Helper()
	ctx := context.Background()
	app := newApplication(f, "Icon")
	saveApplication(t, f, app)
	icon := &appdomain.ApplicationIcon{
		TenantID: f.TenantA, ApplicationID: app.ID, ID: f.NewID(), ContentType: "image/png", SizeBytes: 4,
		Data: []byte{1, 2, 3, 4}, CreatedAt: f.Now, UpdatedAt: f.Now.Add(time.Second),
	}
	testing_roundtrip.RequireFullyPopulated(t, *icon)
	if err := f.Icons.Create(ctx, icon); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := f.Icons.Find(ctx, f.TenantA, app.ID, icon.ID)
	if err != nil || got == nil {
		t.Fatalf("Find = (%+v, %v)", got, err)
	}
	testing_roundtrip.AssertEqual(t, *icon, *got)
	recreated := *icon
	recreated.Data = []byte{4, 3, 2, 1}
	testing_invariants.RequireCreateKeepsExisting(t, &recreated,
		func(i *appdomain.ApplicationIcon) error { return f.Icons.Create(ctx, i) },
		func() (*appdomain.ApplicationIcon, error) { return f.Icons.Find(ctx, f.TenantA, app.ID, icon.ID) })
	if leaked, err := f.Icons.Find(ctx, f.TenantB, app.ID, icon.ID); err != nil || leaked != nil {
		t.Fatalf("別のテナントの Find = (%+v, %v)", leaked, err)
	}
	// ID は URL から届くので、UUID でない値も存在しない ID として扱う。
	for _, id := range [][2]string{{app.ID, "missing"}, {"missing", icon.ID}} {
		if missing, err := f.Icons.Find(ctx, f.TenantA, id[0], id[1]); err != nil || missing != nil {
			t.Fatalf("存在しない ID %v の Find = (%+v, %v)", id, missing, err)
		}
	}
	if err := f.Icons.DeleteByApplication(ctx, f.TenantB, app.ID); err != nil {
		t.Fatalf("別のテナントの DeleteByApplication: %v", err)
	}
	if kept, err := f.Icons.Find(ctx, f.TenantA, app.ID, icon.ID); err != nil || kept == nil {
		t.Fatalf("別のテナントの削除の後の Find = (%+v, %v)", kept, err)
	}
	if err := f.Icons.DeleteByApplication(ctx, f.TenantA, app.ID); err != nil {
		t.Fatalf("DeleteByApplication: %v", err)
	}
	if gone, err := f.Icons.Find(ctx, f.TenantA, app.ID, icon.ID); err != nil || gone != nil {
		t.Fatalf("削除の後の Find = (%+v, %v)", gone, err)
	}
}

// assignments は、割り当ての保存、主体による絞り込み、ページ、削除を確かめる。割り当てのゲートは主体で絞った割り当ての
// 有無で、ポータルは表示の設定で判定する。
//
//spec:covers REQ-APPLICATION-011, REQ-APPLICATION-012: 割り当ての主体と表示の設定を読み戻し、主体による絞り込みは指定した主体の割り当てだけを返し、別のテナントには現れず、削除した割り当ては残らないこと。
func assignments(t *testing.T, f Fixture) {
	t.Helper()
	ctx := context.Background()
	app := newApplication(f, "Assigned")
	saveApplication(t, f, app)
	user := &appdomain.ApplicationAssignment{
		TenantID: f.TenantA, ApplicationID: app.ID, SubjectType: appdomain.AssignmentSubjectUser, SubjectID: f.UserID,
		Visibility: appdomain.AssignmentVisible, CreatedAt: f.Now, UpdatedAt: f.Now.Add(time.Second),
	}
	group := &appdomain.ApplicationAssignment{
		TenantID: f.TenantA, ApplicationID: app.ID, SubjectType: appdomain.AssignmentSubjectGroup, SubjectID: f.GroupID,
		Visibility: appdomain.AssignmentHidden, CreatedAt: f.Now, UpdatedAt: f.Now,
	}
	testing_roundtrip.RequireFullyPopulated(t, *user)
	for _, a := range []*appdomain.ApplicationAssignment{user, group} {
		if err := f.Assignments.Replace(ctx, a); err != nil {
			t.Fatalf("Save: %v", err)
		}
	}
	listed, err := f.Assignments.ListByApplication(ctx, f.TenantA, app.ID)
	if err != nil || len(listed) != 2 {
		t.Fatalf("ListByApplication = (%+v, %v)", listed, err)
	}
	for _, want := range []*appdomain.ApplicationAssignment{user, group} {
		index := slices.IndexFunc(listed, func(a *appdomain.ApplicationAssignment) bool { return a.SubjectType == want.SubjectType })
		if index < 0 {
			t.Fatalf("ListByApplication に %s の割り当てがない", want.SubjectType)
		}
		testing_roundtrip.AssertEqual(t, *want, *listed[index])
	}
	bySubject, err := f.Assignments.ListBySubjects(ctx, f.TenantA, []appports.SubjectRef{{Type: appdomain.AssignmentSubjectUser, ID: f.UserID}})
	if err != nil || len(bySubject) != 1 || bySubject[0].SubjectID != f.UserID {
		t.Fatalf("ListBySubjects = (%+v, %v)", bySubject, err)
	}
	for name, listForeignAssignments := range map[string]func() ([]*appdomain.ApplicationAssignment, error){
		"ListByApplication": func() ([]*appdomain.ApplicationAssignment, error) {
			return f.Assignments.ListByApplication(ctx, f.TenantB, app.ID)
		},
		"ListBySubjects": func() ([]*appdomain.ApplicationAssignment, error) {
			return f.Assignments.ListBySubjects(ctx, f.TenantB, []appports.SubjectRef{{Type: appdomain.AssignmentSubjectUser, ID: f.UserID}})
		},
		"ListAll": func() ([]*appdomain.ApplicationAssignment, error) { return f.Assignments.ListAll(ctx, f.TenantB) },
	} {
		if leaked, err := listForeignAssignments(); err != nil || len(leaked) != 0 {
			t.Fatalf("別のテナントの %s = (%+v, %v)", name, leaked, err)
		}
	}
	first, err := f.Assignments.ListPageByApplication(ctx, f.TenantA, app.ID, "", "", 1)
	if err != nil || len(first) != 1 {
		t.Fatalf("ListPageByApplication = (%+v, %v)", first, err)
	}
	next, err := f.Assignments.ListPageByApplication(ctx, f.TenantA, app.ID, string(first[0].SubjectType), first[0].SubjectID, 1)
	if err != nil || len(next) != 1 || next[0].SubjectType == first[0].SubjectType {
		t.Fatalf("次の ListPageByApplication = (%+v, %v)", next, err)
	}
	if back, err := f.Assignments.ListPageBeforeByApplication(ctx, f.TenantA, app.ID, string(next[0].SubjectType), next[0].SubjectID, 1); err != nil || len(back) != 1 || back[0].SubjectType != first[0].SubjectType {
		t.Fatalf("前の ListPageBeforeByApplication = (%+v, %v)", back, err)
	}
	if err := f.Assignments.Delete(ctx, f.TenantA, app.ID, appdomain.AssignmentSubjectUser, f.UserID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if listed, err := f.Assignments.ListByApplication(ctx, f.TenantA, app.ID); err != nil || len(listed) != 1 || listed[0].SubjectType != appdomain.AssignmentSubjectGroup {
		t.Fatalf("削除の後の ListByApplication = (%+v, %v)", listed, err)
	}
	if err := f.Assignments.DeleteByApplication(ctx, f.TenantA, app.ID); err != nil {
		t.Fatalf("DeleteByApplication: %v", err)
	}
	if listed, err := f.Assignments.ListByApplication(ctx, f.TenantA, app.ID); err != nil || len(listed) != 0 {
		t.Fatalf("すべての削除の後の ListByApplication = (%+v, %v)", listed, err)
	}
}

// orderings は、利用者のポータルの並び順を置き換えで読み戻すことを確かめる。利用者の ID はテナントをまたいで一意なので、
// 並び順は利用者だけで引き、テナントの指定に頼らない。
//
//spec:covers REQ-APPLICATION-003: 利用者のポータルの並び順を置き換えて読み戻すこと。
func orderings(t *testing.T, f Fixture) {
	t.Helper()
	ctx := context.Background()
	if got, err := f.Orderings.Get(ctx, f.TenantA, f.UserID); err != nil || got != nil {
		t.Fatalf("保存の前の Get = (%+v, %v)", got, err)
	}
	ordering := &appdomain.ApplicationOrdering{UserID: f.UserID, ApplicationIDs: []string{"app-b", "app-a", "app-c"}, CreatedAt: f.Now, UpdatedAt: f.Now.Add(time.Second)}
	testing_roundtrip.RequireFullyPopulated(t, *ordering)
	if err := f.Orderings.Replace(ctx, ordering); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := f.Orderings.Get(ctx, f.TenantA, f.UserID)
	if err != nil || got == nil {
		t.Fatalf("Get = (%+v, %v)", got, err)
	}
	testing_roundtrip.AssertEqual(t, *ordering, *got)
	ordering.ApplicationIDs = []string{"app-a"}
	if err := f.Orderings.Replace(ctx, ordering); err != nil {
		t.Fatalf("Save again: %v", err)
	}
	if got, err := f.Orderings.Get(ctx, f.TenantA, f.UserID); err != nil || got == nil || !slices.Equal(got.ApplicationIDs, []string{"app-a"}) {
		t.Fatalf("置き換えた並び順 = (%+v, %v)", got, err)
	}
}
