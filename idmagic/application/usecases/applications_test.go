package usecases_test

// 主要ユースケース追跡: REQ-APPLICATION-012。

import (
	"context"
	"testing"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"

	appdomain "github.com/ambi/idmagic/idmagic/application/domain"
	appports "github.com/ambi/idmagic/idmagic/application/ports"
	appusecases "github.com/ambi/idmagic/idmagic/application/usecases"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

func tenantContext() context.Context {
	return tenantports.WithTenant(context.Background(), &tenancydomain.Tenant{ID: rows.ID("acme")}, "https://idp.example", "")
}

func newDeps(t *testing.T) (appusecases.ApplicationDeps, appusecases.AssignmentDeps) {
	t.Helper()
	t.Helper()
	apps := appRepo(t)
	assignments := assignmentRepo(t)
	appDeps := appusecases.ApplicationDeps{Repo: apps, AssignmentRepo: assignments}
	assignDeps := appusecases.AssignmentDeps{
		Repo: apps, AssignmentRepo: assignments, SubjectDirectory: existingSubjectDirectoryFake{},
	}
	return appDeps, assignDeps
}

func TestCreateAndListMyApplicationsRespectsAssignmentAndVisibility(t *testing.T) {
	ctx := tenantContext()
	appDeps, assignDeps := newDeps(t)

	app, err := appusecases.CreateApplication(ctx, appDeps, appusecases.CreateApplicationInput{
		ActorUserID: rows.ID("admin"), Name: "Payroll", Kind: appdomain.ApplicationFederated, Protocol: &appdomain.ApplicationProtocol{Type: appdomain.ApplicationProtocolOIDC, ClientID: "test-client"},
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	userSubjects := []appports.SubjectRef{{Type: appdomain.AssignmentSubjectUser, ID: rows.ID("alice")}}

	// 未割当はポータルに出ない。
	mine, err := appusecases.ListMyApplications(ctx, assignDeps, userSubjects)
	if err != nil {
		t.Fatalf("list mine (unassigned): %v", err)
	}
	if len(mine) != 0 {
		t.Fatalf("unassigned user should see no apps, got %d", len(mine))
	}

	// 割当後はポータルに出る。
	if _, err := appusecases.AssignApplication(ctx, assignDeps, appusecases.AssignApplicationInput{
		ActorUserID: rows.ID("admin"), ApplicationID: app.ID, SubjectType: appdomain.AssignmentSubjectUser, SubjectID: rows.ID("alice"),
	}); err != nil {
		t.Fatalf("assign: %v", err)
	}
	mine, err = appusecases.ListMyApplications(ctx, assignDeps, userSubjects)
	if err != nil || len(mine) != 1 {
		t.Fatalf("assigned user should see 1 app, got %d err=%v", len(mine), err)
	}

	// hidden 割当はポータルから消える。
	if _, err := appusecases.AssignApplication(ctx, assignDeps, appusecases.AssignApplicationInput{
		ActorUserID: rows.ID("admin"), ApplicationID: app.ID, SubjectType: appdomain.AssignmentSubjectUser, SubjectID: rows.ID("alice"),
		Visibility: appdomain.AssignmentHidden,
	}); err != nil {
		t.Fatalf("assign hidden: %v", err)
	}
	mine, err = appusecases.ListMyApplications(ctx, assignDeps, userSubjects)
	if err != nil || len(mine) != 0 {
		t.Fatalf("hidden assignment should hide app from portal, got %d err=%v", len(mine), err)
	}
}

func TestWeblinkRequiresLaunchURLAndRejectsProtocol(t *testing.T) {
	ctx := tenantContext()
	appDeps, _ := newDeps(t)

	if _, err := appusecases.CreateApplication(ctx, appDeps, appusecases.CreateApplicationInput{
		ActorUserID: rows.ID("admin"), Name: "Wiki", Kind: appdomain.ApplicationWeblink,
	}); err == nil {
		t.Fatal("weblink without launch_url must be rejected")
	}

	if _, err := appusecases.CreateApplication(ctx, appDeps, appusecases.CreateApplicationInput{
		ActorUserID: rows.ID("admin"), Name: "Wiki", Kind: appdomain.ApplicationWeblink,
		LaunchURL: "https://wiki.example",
		Protocol:  &appdomain.ApplicationProtocol{Type: appdomain.ApplicationProtocolOIDC, ClientID: "c1"},
	}); err == nil {
		t.Fatal("weblink must not accept protocol")
	}
}
