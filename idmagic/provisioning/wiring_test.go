package provisioning_test

import (
	"context"
	"encoding/json"
	"slices"
	"testing"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	apps "github.com/ambi/idmagic/idmagic/application/testing_applications"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	"github.com/ambi/idmagic/idmagic/idmanagement"

	groupdomain "github.com/ambi/idmagic/idmagic/idmanagement/group/domain"
	jobsdomain "github.com/ambi/idmagic/idmagic/jobs/domain"
	"github.com/ambi/idmagic/idmagic/provisioning"
	provisioningdomain "github.com/ambi/idmagic/idmagic/provisioning/internal/domain"
	provisioningports "github.com/ambi/idmagic/idmagic/provisioning/internal/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
)

type groupPushTarget struct {
	provisioningports.ProvisioningTargetClient
	attributes map[string]any
	groupID    string
	operation  string
	members    []string
}

func (c *groupPushTarget) CreateGroup(_ context.Context, _ []provisioningdomain.AttributeMappingRule, attributes map[string]any) (string, *string, error) {
	c.attributes = attributes
	return "remote-group", nil, nil
}

func (c *groupPushTarget) PatchGroupMembers(_ context.Context, groupID, operation string, members []string) error {
	c.groupID, c.operation, c.members = groupID, operation, members
	return nil
}

//spec:covers RFC7643-OUT-GROUP-RESOURCES, RFC7643-OUT-GROUP-MEMBERS-ADD, RFC7643-OUT-GROUP-MEMBERS-PROVISIONED: worker の組み立ては Group の表示名と、対応関係のある直接メンバーの増分 add を供給し、配送後の対応関係と成功状態を保存する。
func TestTaskHandlerWiresGroupAttributesAndMembers(t *testing.T) {
	ctx := t.Context()
	now := clock.Now()
	db := rows.Isolated(t)
	apps.Seed(t, db, rows.ID("tenant-a"), rows.ID("application"))
	users := idmanagement.NewPostgresModule(db).UserRepo
	if err := testing_put.User(ctx, users, &userdomain.User{
		ID: rows.ID("user"), TenantID: rows.ID("tenant-a"), PreferredUsername: "member", CreatedAt: now, UpdatedAt: now,
		Lifecycle: userdomain.UserLifecycle{Status: idmdomain.UserStatusActive},
	}); err != nil {
		t.Fatal(err)
	}
	m := provisioning.NewPostgresModule(db)
	groups := idmanagement.NewPostgresModule(db).GroupRepo
	if err := testing_put.Group(ctx, groups, &groupdomain.Group{ID: rows.ID("group"), TenantID: rows.ID("tenant-a"), Name: "Staff", CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}
	if _, err := groups.AddMember(ctx, &groupdomain.GroupMember{GroupID: rows.ID("group"), UserID: rows.ID("user"), CreatedAt: now}); err != nil {
		t.Fatal(err)
	}
	if err := m.ConnectionRepo.Register(ctx, &provisioningdomain.ProvisioningConnection{
		ApplicationID: rows.ID("application"), TenantID: rows.ID("tenant-a"), Status: provisioningdomain.ConnectionActive,
		BaseURL: "https://downstream.example/scim", Credential: provisioningdomain.ProvisioningConnectionCredentialMetadata{CredentialID: rows.ID("credential"), AuthMethod: provisioningdomain.AuthBearerToken, CreatedAt: now},
		Scope: provisioningdomain.ScopeAssignedOnly, Matching: provisioningdomain.MatchingRule{ConflictMatchAttribute: "userName"},
		DeprovisionPolicy:  provisioningdomain.DeprovisionPolicy{OnUnassign: provisioningdomain.DeprovisionDeactivate, OnDelete: provisioningdomain.DeprovisionDeactivate},
		RateLimitPerMinute: 60, MaxAttempts: 8, QuarantineAfterConsecutiveFailure: 10, Health: provisioningdomain.HealthOK,
		FeatureFlags: provisioningdomain.ProvisioningFeatureFlags{PushGroups: true}, CreatedAt: now, UpdatedAt: now,
	}, "secret"); err != nil {
		t.Fatal(err)
	}
	if err := m.RemoteLinkRepo.Upsert(ctx, &provisioningdomain.RemoteResourceLink{ConnectionID: rows.ID("application"), TenantID: rows.ID("tenant-a"), SourceType: provisioningdomain.SourceTypeUser, SourceID: rows.ID("user"), RemoteID: "remote-user", LastSyncedVersion: 1, UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}
	if _, err := m.TaskRepo.Save(ctx, &provisioningdomain.ProvisioningTask{ID: rows.ID("task"), TenantID: rows.ID("tenant-a"), ConnectionID: rows.ID("application"), SourceType: provisioningdomain.SourceTypeGroup, SourceID: rows.ID("group"), SourceVersion: 1, Operation: provisioningdomain.OperationCreate, Status: provisioningdomain.TaskInFlight, CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}
	client := &groupPushTarget{}
	newClient := func(connection *provisioningdomain.ProvisioningConnection, secret string) (provisioningports.ProvisioningTargetClient, error) {
		if connection.ApplicationID != rows.ID("application") || secret != "secret" {
			t.Fatalf("client inputs = %s, %q", connection.ApplicationID, secret)
		}
		return client, nil
	}
	handler := m.TaskHandler(users, groups, newClient, func(spec.DomainEvent) {}, nil)
	if _, err := handler(ctx, &jobsdomain.Job{ID: rows.ID("job"), TenantID: rows.ID("tenant-a"), Params: json.RawMessage(`{"task_id":"` + rows.ID("task") + `"}`), Attempts: 1, MaxAttempts: 8}); err != nil {
		t.Fatal(err)
	}
	if client.attributes["display_name"] != "Staff" || client.groupID != "remote-group" || client.operation != "add" || !slices.Equal(client.members, []string{"remote-user"}) {
		t.Fatalf("group push = %+v, want Staff and add remote-user to remote-group", client)
	}
	link, err := m.RemoteLinkRepo.Find(ctx, rows.ID("application"), provisioningdomain.SourceTypeGroup, rows.ID("group"))
	if err != nil || link == nil || link.RemoteID != "remote-group" {
		t.Fatalf("stored link = %+v, %v", link, err)
	}
	task, err := m.TaskRepo.Find(ctx, rows.ID("tenant-a"), rows.ID("task"))
	if err != nil || task == nil || task.Status != provisioningdomain.TaskSucceeded {
		t.Fatalf("stored task = %+v, %v", task, err)
	}
}
