package usecases_test

import (
	"context"
	"errors"
	"testing"
	"time"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	appdomain "github.com/ambi/idmagic/idmagic/application/domain"
	appports "github.com/ambi/idmagic/idmagic/application/ports"
	appusecases "github.com/ambi/idmagic/idmagic/application/usecases"
	"github.com/ambi/idmagic/idmagic/shared/spec"
)

type subjectDirectoryFake struct {
	existing map[appports.SubjectRef]bool
	err      error
}

type existingSubjectDirectoryFake struct{}

func (existingSubjectDirectoryFake) SubjectExists(
	context.Context,
	string,
	appdomain.AssignmentSubjectType,
	string,
) (bool, error) {
	return true, nil
}

func (f subjectDirectoryFake) SubjectExists(
	_ context.Context,
	_ string,
	subjectType appdomain.AssignmentSubjectType,
	subjectID string,
) (bool, error) {
	if f.err != nil {
		return false, f.err
	}
	return f.existing[appports.SubjectRef{Type: subjectType, ID: subjectID}], nil
}

//spec:covers REQ-APPLICATION-007: 実在する User と Group だけを保存し、主体の不在または照合失敗では割当も ApplicationAssigned も残さない。
func TestAssignApplicationAcceptsOnlyExistingTenantSubjects(t *testing.T) {
	lookupFailure := errors.New("subject lookup failed")
	tests := []struct {
		name        string
		subjectType appdomain.AssignmentSubjectType
		subjectID   string
		directory   *subjectDirectoryFake
		wantErr     error
		wantSaved   bool
	}{
		{
			name: "existing user", subjectType: appdomain.AssignmentSubjectUser, subjectID: rows.ID("user-1"),
			directory: &subjectDirectoryFake{existing: map[appports.SubjectRef]bool{{Type: appdomain.AssignmentSubjectUser, ID: rows.ID("user-1")}: true}},
			wantSaved: true,
		},
		{
			name: "existing group", subjectType: appdomain.AssignmentSubjectGroup, subjectID: rows.ID("group-1"),
			directory: &subjectDirectoryFake{existing: map[appports.SubjectRef]bool{{Type: appdomain.AssignmentSubjectGroup, ID: rows.ID("group-1")}: true}},
			wantSaved: true,
		},
		{name: "missing user", subjectType: appdomain.AssignmentSubjectUser, subjectID: rows.ID("missing-user"), directory: &subjectDirectoryFake{}, wantErr: appusecases.ErrSubjectNotFound},
		{name: "missing group", subjectType: appdomain.AssignmentSubjectGroup, subjectID: rows.ID("missing-group"), directory: &subjectDirectoryFake{}, wantErr: appusecases.ErrSubjectNotFound},
		{name: "directory not configured", subjectType: appdomain.AssignmentSubjectUser, subjectID: rows.ID("user-1"), wantErr: appusecases.ErrSubjectNotFound},
		{name: "lookup failure", subjectType: appdomain.AssignmentSubjectUser, subjectID: rows.ID("user-1"), directory: &subjectDirectoryFake{err: lookupFailure}, wantErr: lookupFailure},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := tenantContext()
			applications := appRepo(t)
			assignments := assignmentRepo(t)
			if err := applications.Create(ctx, &appdomain.Application{
				TenantID: rows.ID("acme"), ID: rows.ID("app-1"), Name: "App 1",
				Kind: appdomain.ApplicationWeblink, Status: appdomain.ApplicationActive,
			}); err != nil {
				t.Fatalf("seed application: %v", err)
			}
			var events []string
			deps := appusecases.AssignmentDeps{
				Repo: applications, AssignmentRepo: assignments,
				Emit: func(event spec.DomainEvent) { events = append(events, event.EventType()) },
			}
			if test.directory != nil {
				deps.SubjectDirectory = test.directory
			}

			_, err := appusecases.AssignApplication(ctx, deps, appusecases.AssignApplicationInput{
				ActorUserID: rows.ID("admin"), ApplicationID: rows.ID("app-1"),
				SubjectType: test.subjectType, SubjectID: test.subjectID,
				Now: time.Date(2026, 9, 20, 0, 0, 0, 0, time.UTC),
			})

			if !errors.Is(err, test.wantErr) {
				t.Fatalf("AssignApplication() error=%v, want %v", err, test.wantErr)
			}
			saved, listErr := assignments.ListByApplication(ctx, rows.ID("acme"), rows.ID("app-1"))
			if listErr != nil {
				t.Fatalf("read assignments: %v", listErr)
			}
			if test.wantSaved {
				if len(saved) != 1 || saved[0].SubjectID != test.subjectID {
					t.Fatalf("assignments=%+v, want saved subject %q", saved, test.subjectID)
				}
				if len(events) != 1 || events[0] != "ApplicationAssigned" {
					t.Fatalf("events=%v, want ApplicationAssigned", events)
				}
				return
			}
			if len(saved) != 0 {
				t.Fatalf("refused assignment was saved: %+v", saved)
			}
			if len(events) != 0 {
				t.Fatalf("refused assignment emitted events: %v", events)
			}
		})
	}
}
