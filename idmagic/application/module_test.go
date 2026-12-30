package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	"github.com/ambi/idmagic/idmagic/idmanagement"

	appdomain "github.com/ambi/idmagic/idmagic/application/domain"
	groupdomain "github.com/ambi/idmagic/idmagic/idmanagement/group/domain"
	groupports "github.com/ambi/idmagic/idmagic/idmanagement/group/ports"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
)

//spec:covers REQ-APPLICATION-007: User は取得後の tenant_id を照合し、Group は tenant-scoped lookup を使って同一テナントの主体だけを公開する。
func TestIDManagementSubjectDirectoryIsTenantScoped(t *testing.T) {
	users := idmanagement.NewPostgresModule(rows.Isolated(t)).UserRepo
	_ = testing_put.User(context.Background(), users, &userdomain.User{ID: rows.ID("tenant-user"), TenantID: rows.ID("tenant-a"), PreferredUsername: "tenant-user", CreatedAt: time.Now(), UpdatedAt: time.Now()})
	_ = testing_put.User(context.Background(), users, &userdomain.User{ID: rows.ID("foreign-user"), TenantID: rows.ID("tenant-b"), PreferredUsername: "foreign-user", CreatedAt: time.Now(), UpdatedAt: time.Now()})
	groups := idmanagement.NewPostgresModule(rows.Isolated(t)).GroupRepo
	for _, group := range []*groupdomain.Group{
		{ID: rows.ID("tenant-group"), TenantID: rows.ID("tenant-a"), Name: "Tenant Group", CreatedAt: time.Now(), UpdatedAt: time.Now()},
		{ID: rows.ID("foreign-group"), TenantID: rows.ID("tenant-b"), Name: "Foreign Group", CreatedAt: time.Now(), UpdatedAt: time.Now()},
	} {
		if err := testing_put.Group(t.Context(), groups, group); err != nil {
			t.Fatalf("seed group: %v", err)
		}
	}
	directory := idManagementSubjectDirectory{users: users, groups: groups}

	tests := []struct {
		name        string
		subjectType appdomain.AssignmentSubjectType
		subjectID   string
		want        bool
	}{
		{name: "tenant user", subjectType: appdomain.AssignmentSubjectUser, subjectID: rows.ID("tenant-user"), want: true},
		{name: "foreign user", subjectType: appdomain.AssignmentSubjectUser, subjectID: rows.ID("foreign-user")},
		{name: "missing user", subjectType: appdomain.AssignmentSubjectUser, subjectID: rows.ID("missing-user")},
		{name: "tenant group", subjectType: appdomain.AssignmentSubjectGroup, subjectID: rows.ID("tenant-group"), want: true},
		{name: "foreign group", subjectType: appdomain.AssignmentSubjectGroup, subjectID: rows.ID("foreign-group")},
		{name: "missing group", subjectType: appdomain.AssignmentSubjectGroup, subjectID: rows.ID("missing-group")},
		{name: "invalid type", subjectType: appdomain.AssignmentSubjectType("invalid"), subjectID: rows.ID("tenant-user")},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := directory.SubjectExists(t.Context(), rows.ID("tenant-a"), test.subjectType, test.subjectID)
			if err != nil {
				t.Fatalf("SubjectExists() error: %v", err)
			}
			if got != test.want {
				t.Fatalf("SubjectExists()=%t, want %t", got, test.want)
			}
		})
	}
}

type failingUserRepository struct {
	userports.UserRepository
	err error
}

func (r failingUserRepository) FindBySub(context.Context, string) (*userdomain.User, error) {
	return nil, r.err
}

type failingGroupRepository struct {
	groupports.GroupRepository
	err error
}

func (r failingGroupRepository) FindByID(context.Context, string, string) (*groupdomain.Group, error) {
	return nil, r.err
}

func TestIDManagementSubjectDirectoryPropagatesLookupFailures(t *testing.T) {
	lookupFailure := errors.New("lookup failed")
	tests := []struct {
		name        string
		directory   idManagementSubjectDirectory
		subjectType appdomain.AssignmentSubjectType
	}{
		{
			name: "user", subjectType: appdomain.AssignmentSubjectUser,
			directory: idManagementSubjectDirectory{users: failingUserRepository{err: lookupFailure}},
		},
		{
			name: "group", subjectType: appdomain.AssignmentSubjectGroup,
			directory: idManagementSubjectDirectory{groups: failingGroupRepository{err: lookupFailure}},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := test.directory.SubjectExists(t.Context(), rows.ID("tenant-a"), test.subjectType, rows.ID("subject-1"))
			if !errors.Is(err, lookupFailure) {
				t.Fatalf("SubjectExists() error=%v, want %v", err, lookupFailure)
			}
		})
	}
}
