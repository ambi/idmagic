package usecases_test

import (
	"errors"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	"github.com/ambi/idmagic/idmagic/idmanagement"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"

	testapps "github.com/ambi/idmagic/idmagic/application/testing_applications"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	appdomain "github.com/ambi/idmagic/idmagic/application/domain"
	appports "github.com/ambi/idmagic/idmagic/application/ports"
	appusecases "github.com/ambi/idmagic/idmagic/application/usecases"
)

func newOrderingDeps(t *testing.T) appusecases.AssignmentDeps {
	t.Helper()
	// 並び順は利用者の行を親にもつ。
	if err := testing_put.User(t.Context(), idmanagement.NewPostgresModule(rows.Isolated(t)).UserRepo, &userdomain.User{
		ID: rows.ID("alice"), TenantID: rows.ID("acme"), PreferredUsername: "alice", CreatedAt: time.Now(), UpdatedAt: time.Now(),
	}); err != nil {
		t.Fatal(err)
	}
	t.Helper()
	apps := appRepo(t)
	assignments := assignmentRepo(t)
	orderings := testapps.Module(rows.Isolated(t)).OrderingRepo
	return appusecases.AssignmentDeps{
		Repo: apps, AssignmentRepo: assignments, SubjectDirectory: existingSubjectDirectoryFake{}, OrderingRepo: orderings,
	}
}

func TestApplyManualOrderOverlaysAndAppendsRemainder(t *testing.T) {
	apps := []*appdomain.Application{
		{ID: rows.ID("a"), Name: "Alpha"},
		{ID: rows.ID("b"), Name: "Beta"},
		{ID: rows.ID("g"), Name: "Gamma"},
	}
	got := appusecases.ApplyManualOrder(apps, []string{rows.ID("g"), rows.ID("a")})
	want := []string{rows.ID("g"), rows.ID("a"), rows.ID("b")}
	if len(got) != len(want) {
		t.Fatalf("len=%d, want %d", len(got), len(want))
	}
	for i, id := range want {
		if got[i].ID != id {
			t.Fatalf("position %d: got %s, want %s", i, got[i].ID, id)
		}
	}
}

func TestApplyManualOrderIgnoresUnknownAndEmpty(t *testing.T) {
	apps := []*appdomain.Application{{ID: rows.ID("a"), Name: "Alpha"}, {ID: rows.ID("b"), Name: "Beta"}}
	// 空の order は元の並びを保つ。
	if got := appusecases.ApplyManualOrder(apps, nil); len(got) != 2 || got[0].ID != rows.ID("a") {
		t.Fatalf("empty order should keep input order")
	}
	// order の未知 id は無視され、現存アプリだけが並ぶ。
	got := appusecases.ApplyManualOrder(apps, []string{rows.ID("zzz"), rows.ID("b")})
	if len(got) != 2 || got[0].ID != rows.ID("b") || got[1].ID != rows.ID("a") {
		t.Fatalf("unknown ids must be ignored: %+v", got)
	}
}

func TestSaveAndGetMyApplicationOrder(t *testing.T) {
	ctx := tenantContext()
	deps := newOrderingDeps(t)
	subjects := []appports.SubjectRef{{Type: appdomain.AssignmentSubjectUser, ID: rows.ID("alice")}}

	ids := map[string]string{}
	for _, name := range []string{"Alpha", "Beta", "Gamma"} {
		app, err := appusecases.CreateApplication(ctx,
			appusecases.ApplicationDeps{Repo: deps.Repo, AssignmentRepo: deps.AssignmentRepo},
			appusecases.CreateApplicationInput{ActorUserID: rows.ID("admin"), Name: name, Kind: appdomain.ApplicationFederated, Protocol: &appdomain.ApplicationProtocol{Type: appdomain.ApplicationProtocolOIDC, ClientID: "client-" + name}})
		if err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
		ids[name] = app.ID
		if _, err := appusecases.AssignApplication(ctx, deps, appusecases.AssignApplicationInput{
			ActorUserID: rows.ID("admin"), ApplicationID: app.ID,
			SubjectType: appdomain.AssignmentSubjectUser, SubjectID: rows.ID("alice"),
		}); err != nil {
			t.Fatalf("assign %s: %v", name, err)
		}
	}

	// 割当済みの部分集合を任意順で保存できる。
	saved, err := appusecases.SaveMyApplicationOrder(ctx, deps, rows.ID("alice"), subjects,
		[]string{ids["Gamma"], ids["Alpha"], ids["Gamma"]}, time.Time{})
	if err != nil {
		t.Fatalf("save order: %v", err)
	}
	if len(saved) != 2 || saved[0] != ids["Gamma"] || saved[1] != ids["Alpha"] {
		t.Fatalf("save should dedup and preserve order: %v", saved)
	}

	order, err := appusecases.GetMyApplicationOrder(ctx, deps.OrderingRepo, rows.ID("alice"))
	if err != nil {
		t.Fatalf("get order: %v", err)
	}
	if len(order) != 2 || order[0] != ids["Gamma"] {
		t.Fatalf("get order mismatch: %v", order)
	}

	// ポータル一覧に適用すると Gamma, Alpha が前、Beta が name 昇順で末尾。
	apps, err := appusecases.ListMyApplications(ctx, deps, subjects)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	ordered := appusecases.ApplyManualOrder(apps, order)
	if ordered[0].Name != "Gamma" || ordered[1].Name != "Alpha" || ordered[2].Name != "Beta" {
		t.Fatalf("unexpected portal order: %s,%s,%s", ordered[0].Name, ordered[1].Name, ordered[2].Name)
	}
}

func TestSaveMyApplicationOrderRejectsUnassigned(t *testing.T) {
	ctx := tenantContext()
	deps := newOrderingDeps(t)
	subjects := []appports.SubjectRef{{Type: appdomain.AssignmentSubjectUser, ID: rows.ID("alice")}}

	_, err := appusecases.SaveMyApplicationOrder(ctx, deps, rows.ID("alice"), subjects, []string{"not-assigned"}, time.Time{})
	if !errors.Is(err, appusecases.ErrUnassignedInOrder) {
		t.Fatalf("expected ErrUnassignedInOrder, got %v", err)
	}
}

func TestSaveMyApplicationOrderUpdatesExisting(t *testing.T) {
	ctx := tenantContext()
	deps := newOrderingDeps(t)
	subjects := []appports.SubjectRef{{Type: appdomain.AssignmentSubjectUser, ID: rows.ID("alice")}}

	app, _ := appusecases.CreateApplication(ctx,
		appusecases.ApplicationDeps{Repo: deps.Repo, AssignmentRepo: deps.AssignmentRepo},
		appusecases.CreateApplicationInput{ActorUserID: rows.ID("admin"), Name: "App", Kind: appdomain.ApplicationFederated, Protocol: &appdomain.ApplicationProtocol{Type: appdomain.ApplicationProtocolOIDC, ClientID: "test-client"}})
	_, _ = appusecases.AssignApplication(ctx, deps, appusecases.AssignApplicationInput{
		ActorUserID: rows.ID("admin"), ApplicationID: app.ID,
		SubjectType: appdomain.AssignmentSubjectUser, SubjectID: rows.ID("alice"),
	})

	// 1回目
	_, err := appusecases.SaveMyApplicationOrder(ctx, deps, rows.ID("alice"), subjects, []string{app.ID}, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	// 2回目 (existing に値が入る)
	_, err = appusecases.SaveMyApplicationOrder(ctx, deps, rows.ID("alice"), subjects, []string{app.ID}, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
}

func TestGetMyApplicationOrderNilRepo(t *testing.T) {
	ctx := tenantContext()
	order, err := appusecases.GetMyApplicationOrder(ctx, nil, rows.ID("alice"))
	if err != nil {
		t.Fatal(err)
	}
	if len(order) != 0 {
		t.Fatalf("expected empty order for nil repo, got %v", order)
	}
}
