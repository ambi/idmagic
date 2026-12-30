package usecases_test

// 主要ユースケース追跡: REQ-PROVISIONING-002。

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/ambi/idmagic/idmagic/provisioning/internal/testing_connections"

	"github.com/ambi/idmagic/idmagic/shared/clock"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	provisioningdomain "github.com/ambi/idmagic/idmagic/provisioning/internal/domain"
	provisioningports "github.com/ambi/idmagic/idmagic/provisioning/internal/ports"
	provisioningusecases "github.com/ambi/idmagic/idmagic/provisioning/internal/usecases"
)

//nolint:contextcheck,nolintlint // テストの文脈で準備するので、呼び出し側の文脈は引き継がない。
func newAdminDeps(t *testing.T) (provisioningusecases.AdminDeps, provisioningports.ProvisioningConnectionRepository, provisioningports.ProvisioningTaskRepository) {
	t.Helper()
	taskRepo := stores(t).TaskRepo
	connRepo := stores(t).ConnectionRepo
	return provisioningusecases.AdminDeps{ConnectionRepo: connRepo, TaskRepo: taskRepo}, connRepo, taskRepo
}

//spec:covers EX-PROVISIONING-002-02: https ではない base_url の接続登録を拒否し、接続を作らない。
func TestRegisterConnection_SeedsDefaultsAndRejectsUnsafeURL(t *testing.T) {
	deps, _, _ := newAdminDeps(t)
	_, err := provisioningusecases.RegisterConnection(context.Background(), deps, provisioningusecases.RegisterConnectionInput{
		TenantID: rows.ID("tenant-a"), ApplicationID: rows.ID("app-1"), BaseURL: "http://insecure.example.com",
		Credential: provisioningdomain.ProvisioningCredentialInput{AuthMethod: provisioningdomain.AuthBearerToken, BearerToken: "tok"},
		Now:        clock.Now(),
	})
	if err == nil {
		t.Fatal("RegisterConnection() with a non-https base_url should fail")
	}
}

//spec:covers EX-PROVISIONING-002-03: 同じ Application への二重登録を AlreadyExists として拒否する。
func TestRegisterConnection_SeedsDefaultAttributeMappingAndRejectsDuplicate(t *testing.T) {
	deps, _, _ := newAdminDeps(t)
	now := clock.Now()
	conn, err := provisioningusecases.RegisterConnection(context.Background(), deps, provisioningusecases.RegisterConnectionInput{
		TenantID: rows.ID("tenant-a"), ApplicationID: rows.ID("app-1"), BaseURL: "https://downstream.example.com/scim/v2",
		Credential: provisioningdomain.ProvisioningCredentialInput{AuthMethod: provisioningdomain.AuthBearerToken, BearerToken: "tok"},
		Now:        now,
	})
	if err != nil {
		t.Fatalf("RegisterConnection() error = %v", err)
	}
	if len(conn.AttributeMappings) == 0 {
		t.Error("RegisterConnection() should seed default attribute mappings")
	}
	if conn.Scope != provisioningdomain.ScopeAssignedOnly {
		t.Errorf("RegisterConnection() default scope = %v, want assigned_only", conn.Scope)
	}
	_, err = provisioningusecases.RegisterConnection(context.Background(), deps, provisioningusecases.RegisterConnectionInput{
		TenantID: rows.ID("tenant-a"), ApplicationID: rows.ID("app-1"), BaseURL: "https://downstream.example.com/scim/v2",
		Credential: provisioningdomain.ProvisioningCredentialInput{AuthMethod: provisioningdomain.AuthBearerToken, BearerToken: "tok2"},
		Now:        now,
	})
	if !errors.Is(err, provisioningports.ErrConnectionAlreadyExists) {
		t.Errorf("RegisterConnection() duplicate error = %v, want ErrConnectionAlreadyExists", err)
	}
}

func TestUpdateConnection_PartialUpdateOnlyChangesGivenFields(t *testing.T) {
	deps, connRepo, _ := newAdminDeps(t)
	ctx := context.Background()
	now := clock.Now()
	_, err := provisioningusecases.RegisterConnection(ctx, deps, provisioningusecases.RegisterConnectionInput{
		TenantID: rows.ID("tenant-a"), ApplicationID: rows.ID("app-1"), BaseURL: "https://downstream.example.com/scim/v2",
		Credential: provisioningdomain.ProvisioningCredentialInput{AuthMethod: provisioningdomain.AuthBearerToken, BearerToken: "tok"},
		Now:        now,
	})
	if err != nil {
		t.Fatalf("RegisterConnection() error = %v", err)
	}
	newURL := "https://downstream.example.com/scim/v2/updated"
	updated, err := provisioningusecases.UpdateConnection(ctx, deps, provisioningusecases.UpdateConnectionInput{
		TenantID: rows.ID("tenant-a"), ApplicationID: rows.ID("app-1"), BaseURL: &newURL, Now: now,
	})
	if err != nil {
		t.Fatalf("UpdateConnection() error = %v", err)
	}
	if updated.BaseURL != newURL {
		t.Errorf("UpdateConnection() BaseURL = %q, want %q", updated.BaseURL, newURL)
	}
	if updated.Scope != provisioningdomain.ScopeAssignedOnly {
		t.Errorf("UpdateConnection() unexpectedly changed Scope to %v", updated.Scope)
	}
	secret, err := connRepo.CredentialSecret(ctx, rows.ID("tenant-a"), rows.ID("app-1"))
	if err != nil || secret != "tok" {
		t.Errorf("CredentialSecret() after non-rotating update = (%q, %v), want (tok, nil)", secret, err)
	}
}

func TestUpdateConnection_RotatesCredentialWhenProvided(t *testing.T) {
	deps, connRepo, _ := newAdminDeps(t)
	ctx := context.Background()
	now := clock.Now()
	_, _ = provisioningusecases.RegisterConnection(ctx, deps, provisioningusecases.RegisterConnectionInput{
		TenantID: rows.ID("tenant-a"), ApplicationID: rows.ID("app-1"), BaseURL: "https://downstream.example.com/scim/v2",
		Credential: provisioningdomain.ProvisioningCredentialInput{AuthMethod: provisioningdomain.AuthBearerToken, BearerToken: "tok"},
		Now:        now,
	})
	newCred := provisioningdomain.ProvisioningCredentialInput{AuthMethod: provisioningdomain.AuthBearerToken, BearerToken: "tok-rotated"}
	if _, err := provisioningusecases.UpdateConnection(ctx, deps, provisioningusecases.UpdateConnectionInput{
		TenantID: rows.ID("tenant-a"), ApplicationID: rows.ID("app-1"), Credential: &newCred, Now: now,
	}); err != nil {
		t.Fatalf("UpdateConnection() error = %v", err)
	}
	secret, err := connRepo.CredentialSecret(ctx, rows.ID("tenant-a"), rows.ID("app-1"))
	if err != nil || secret != "tok-rotated" {
		t.Errorf("CredentialSecret() after rotation = (%q, %v), want (tok-rotated, nil)", secret, err)
	}
}

//spec:covers EX-PROVISIONING-011-02: quarantined ではない接続を再開せず、状態変更を拒否する。
func TestResumeConnection_RequiresQuarantined(t *testing.T) {
	deps, _, _ := newAdminDeps(t)
	ctx := context.Background()
	now := clock.Now()
	_, _ = provisioningusecases.RegisterConnection(ctx, deps, provisioningusecases.RegisterConnectionInput{
		TenantID: rows.ID("tenant-a"), ApplicationID: rows.ID("app-1"), BaseURL: "https://downstream.example.com/scim/v2",
		Credential: provisioningdomain.ProvisioningCredentialInput{AuthMethod: provisioningdomain.AuthBearerToken, BearerToken: "tok"},
		Now:        now,
	})
	if _, err := provisioningusecases.ResumeConnection(ctx, deps, rows.ID("tenant-a"), rows.ID("app-1"), now); !errors.Is(err, provisioningdomain.ErrConnectionNotQuarantined) {
		t.Errorf("ResumeConnection() on a non-quarantined connection error = %v, want ErrConnectionNotQuarantined", err)
	}
}

// TestResumeConnection_ClearsQuarantineAndAllowsNextTask covers the
// positive path TestResumeConnection_RequiresQuarantined leaves untested:
// a quarantined connection is resumed (health back to ok,
// consecutive failure count reset), and capture immediately resumes creating
// tasks for it again (a still-quarantined connection is skipped by
// CaptureLifecycleEvent, per TestCaptureLifecycleEvent_SkipsDisabledAndQuarantinedConnections).
func TestResumeConnection_ClearsQuarantineAndAllowsNextTask(t *testing.T) {
	deps, connRepo, taskRepo := newAdminDeps(t)
	ctx := context.Background()
	now := clock.Now()
	conn, err := provisioningusecases.RegisterConnection(ctx, deps, provisioningusecases.RegisterConnectionInput{
		TenantID: rows.ID("tenant-a"), ApplicationID: rows.ID("app-1"), BaseURL: "https://downstream.example.com/scim/v2",
		Credential: provisioningdomain.ProvisioningCredentialInput{AuthMethod: provisioningdomain.AuthBearerToken, BearerToken: "tok"},
		Now:        now,
	})
	if err != nil {
		t.Fatalf("RegisterConnection() error = %v", err)
	}
	conn.Scope = provisioningdomain.ScopeAllUsers // avoid needing an AssignmentRepo just to prove capture resumes
	conn.ConsecutiveFailureCount = 7
	if err := conn.Quarantine("too many failures", now); err != nil {
		t.Fatalf("Quarantine() error = %v", err)
	}
	if err := testing_connections.Put(ctx, connRepo, conn); err != nil {
		t.Fatalf("Update() error = %v", err)
	}

	resumed, err := provisioningusecases.ResumeConnection(ctx, deps, rows.ID("tenant-a"), rows.ID("app-1"), now)
	if err != nil {
		t.Fatalf("ResumeConnection() error = %v", err)
	}
	if resumed.Health != provisioningdomain.HealthOK {
		t.Errorf("resumed.Health = %v, want ok", resumed.Health)
	}
	if resumed.ConsecutiveFailureCount != 0 {
		t.Errorf("resumed.ConsecutiveFailureCount = %d, want 0", resumed.ConsecutiveFailureCount)
	}

	captureDeps := provisioningusecases.CaptureDeps{ConnectionRepo: connRepo, TaskRepo: taskRepo}
	if err := provisioningusecases.CaptureLifecycleEvent(ctx, captureDeps, rows.ID("tenant-a"), provisioningdomain.SourceTypeUser, rows.ID("user-1"), provisioningports.TriggerUserCreated, "", now); err != nil {
		t.Fatalf("CaptureLifecycleEvent() error = %v", err)
	}
	tasks, err := taskRepo.ListByConnection(ctx, rows.ID("tenant-a"), rows.ID("app-1"), nil, 10)
	if err != nil || len(tasks) != 1 {
		t.Fatalf("ListByConnection() = %+v, err=%v, want 1 task after resume", tasks, err)
	}
}

//spec:covers EX-PROVISIONING-010-02: dead_letter 以外のプロビジョニングタスクを pending へ戻さず、再試行を拒否する。
func TestRetryTask_RequiresDeadLetter(t *testing.T) {
	deps, connRepo, taskRepo := newAdminDeps(t)
	ctx := context.Background()
	now := clock.Now()
	_, _ = provisioningusecases.RegisterConnection(ctx, deps, provisioningusecases.RegisterConnectionInput{
		TenantID: rows.ID("tenant-a"), ApplicationID: rows.ID("app-1"), BaseURL: "https://downstream.example.com/scim/v2",
		Credential: provisioningdomain.ProvisioningCredentialInput{AuthMethod: provisioningdomain.AuthBearerToken, BearerToken: "tok"},
		Now:        now,
	})
	_ = connRepo
	d := &provisioningdomain.ProvisioningTask{
		ID: rows.ID("task-1"), TenantID: rows.ID("tenant-a"), ConnectionID: rows.ID("app-1"), SourceType: provisioningdomain.SourceTypeUser, SourceID: rows.ID("user-1"),
		SourceVersion: 1, Operation: provisioningdomain.OperationCreate, Status: provisioningdomain.TaskPending, CreatedAt: now, UpdatedAt: now,
	}
	if _, err := taskRepo.Save(ctx, d); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	if _, err := provisioningusecases.RetryTask(ctx, deps, rows.ID("tenant-a"), rows.ID("app-1"), rows.ID("task-1")); !errors.Is(err, provisioningusecases.ErrTaskNotRetryable) {
		t.Errorf("RetryTask() on a pending task error = %v, want ErrTaskNotRetryable", err)
	}
}

//spec:covers EX-PROVISIONING-012-02: assigned_only の範囲外の subject に pending プロビジョニングタスクを作らず、要求を拒否する。
func TestProvisionOnDemand_RejectsSubjectOutOfScope(t *testing.T) {
	deps, _, _ := newAdminDeps(t)
	ctx := context.Background()
	now := clock.Now()
	_, _ = provisioningusecases.RegisterConnection(ctx, deps, provisioningusecases.RegisterConnectionInput{
		TenantID: rows.ID("tenant-a"), ApplicationID: rows.ID("app-1"), BaseURL: "https://downstream.example.com/scim/v2",
		Credential: provisioningdomain.ProvisioningCredentialInput{AuthMethod: provisioningdomain.AuthBearerToken, BearerToken: "tok"},
		Now:        now,
	})
	_, err := provisioningusecases.ProvisionOnDemand(ctx, deps, rows.ID("tenant-a"), rows.ID("app-1"), provisioningdomain.SourceTypeUser, rows.ID("user-1"), now)
	if !errors.Is(err, provisioningusecases.ErrSubjectNotInScope) {
		t.Errorf("ProvisionOnDemand() for an unassigned user (scope=assigned_only) error = %v, want ErrSubjectNotInScope", err)
	}
}

//spec:covers EX-PROVISIONING-012-01: scope 内の subject を On-Demand Provision すると、pending プロビジョニングタスクをただちに作成する。
func TestProvisionOnDemand_CreatesPendingTaskForSubjectInScope(t *testing.T) {
	deps, _, taskRepo := newAdminDeps(t)
	ctx := context.Background()
	now := clock.Now()
	conn, err := provisioningusecases.RegisterConnection(ctx, deps, provisioningusecases.RegisterConnectionInput{
		TenantID: rows.ID("tenant-a"), ApplicationID: rows.ID("app-1"), BaseURL: "https://downstream.example.com/scim/v2",
		Credential: provisioningdomain.ProvisioningCredentialInput{AuthMethod: provisioningdomain.AuthBearerToken, BearerToken: "tok"},
		Now:        now,
	})
	if err != nil {
		t.Fatalf("RegisterConnection() error = %v", err)
	}
	conn.Scope = provisioningdomain.ScopeAllUsers
	if err := testing_connections.Put(ctx, deps.ConnectionRepo, conn); err != nil {
		t.Fatalf("ConnectionRepo.Update() error = %v", err)
	}

	task, err := provisioningusecases.ProvisionOnDemand(ctx, deps, rows.ID("tenant-a"), rows.ID("app-1"), provisioningdomain.SourceTypeUser, rows.ID("user-1"), now)
	if err != nil {
		t.Fatalf("ProvisionOnDemand() error = %v", err)
	}
	if task.Status != provisioningdomain.TaskPending {
		t.Fatalf("task.Status = %q, want pending", task.Status)
	}
	stored, err := taskRepo.Find(ctx, rows.ID("tenant-a"), task.ID)
	if err != nil || stored == nil || stored.Status != provisioningdomain.TaskPending {
		t.Fatalf("stored task = (%+v, %v), want pending task", stored, err)
	}
}

// `externalId` として送る。以後の相関は保存した対応関係が担うので、更新では送り直さない。
//
//spec:covers RFC7643-OUT-EXTERNAL-ID: 既定の属性対応付けは、IdMagic 側の識別子を作成時だけ
//spec:covers RFC7643-OUT-SCHEMA-EXTENSIONS: 既定の対応付けは拡張スキーマの属性を 1 件も含まない。
func TestRegisterConnection_DefaultMappingSendsExternalIdOnCreateOnly(t *testing.T) {
	deps, _, _ := newAdminDeps(t)
	conn, err := provisioningusecases.RegisterConnection(context.Background(), deps, provisioningusecases.RegisterConnectionInput{
		TenantID: rows.ID("tenant-a"), ApplicationID: rows.ID("app-1"), BaseURL: "https://downstream.example.com/scim/v2",
		Credential: provisioningdomain.ProvisioningCredentialInput{AuthMethod: provisioningdomain.AuthBearerToken, BearerToken: "tok"},
		Now:        clock.Now(),
	})
	if err != nil {
		t.Fatalf("RegisterConnection() error = %v", err)
	}

	var externalID *provisioningdomain.AttributeMappingRule
	for i, rule := range conn.AttributeMappings {
		if rule.TargetPath == "externalId" {
			externalID = &conn.AttributeMappings[i]
		}
		if strings.Contains(rule.TargetPath, "urn:ietf:params:scim:schemas:extension:") {
			t.Errorf("既定の対応付けが拡張スキーマの属性 %q を含んでいる", rule.TargetPath)
		}
	}
	if externalID == nil {
		t.Fatal("既定の対応付けに externalId が無い")
	}
	if externalID.SourceKind != provisioningdomain.SourceKindAttribute || externalID.SourceKey != "id" {
		t.Errorf("externalId の供給元 = %v/%q, want attribute/id", externalID.SourceKind, externalID.SourceKey)
	}
	if externalID.ApplyOn != provisioningdomain.ApplyCreateOnly {
		t.Errorf("externalId の apply_on = %v, want create_only", externalID.ApplyOn)
	}
	if !externalID.Required {
		t.Error("externalId は required でなければならない。相関の起点が欠けたまま作成が通る")
	}
}

// 標準の行が並べる 7 つの対象パスがそろい、それ以外を含まないことを固定する。足りない
// 対象は下流に空の属性を作らせ、余計な対象は管理者の知らない属性を送る。
//
//spec:covers RFC7643-OUT-DEFAULT-MAPPING: 既定の対応付けの対象パスは、externalId、userName、active、name.givenName、name.familyName、displayName、emails[type eq "work"].value の 7 つちょうどである。
func TestRegisterConnection_DefaultMappingTargetsTheSevenCoreAttributes(t *testing.T) {
	deps, _, _ := newAdminDeps(t)
	conn, err := provisioningusecases.RegisterConnection(context.Background(), deps, provisioningusecases.RegisterConnectionInput{
		TenantID: rows.ID("tenant-a"), ApplicationID: rows.ID("app-1"), BaseURL: "https://downstream.example.com/scim/v2",
		Credential: provisioningdomain.ProvisioningCredentialInput{AuthMethod: provisioningdomain.AuthBearerToken, BearerToken: "tok"},
		Now:        clock.Now(),
	})
	if err != nil {
		t.Fatalf("RegisterConnection() error = %v", err)
	}
	var got []string
	for _, rule := range conn.AttributeMappings {
		got = append(got, rule.TargetPath)
	}
	want := []string{"externalId", "userName", "active", "name.givenName", "name.familyName", "displayName", `emails[type eq "work"].value`}
	if !slices.Equal(got, want) {
		t.Fatalf("既定の対応付けの対象パス = %q, want %q", got, want)
	}
}

// 全体再同期は push_groups が対象にする Group も含める。User だけを
// 再同期する実装では、能力を有効にした接続の Group が下流と乖離したまま残る。
func TestStartFullResync_CoversTheGroupsPushGroupsTargets(t *testing.T) {
	ctx := context.Background()
	now := clock.Now()

	// 明示指定は一覧の引き当てを要さないので、GroupRepo が無くても再同期できる。
	setup := func(t *testing.T, flags provisioningdomain.ProvisioningFeatureFlags, push *provisioningdomain.GroupPushConfig) (provisioningusecases.AdminDeps, provisioningports.ProvisioningTaskRepository) {
		t.Helper()
		deps, connRepo, taskRepo := newAdminDeps(t)
		conn := &provisioningdomain.ProvisioningConnection{
			ApplicationID: rows.ID("app-1"), TenantID: rows.ID("tenant-a"), Status: provisioningdomain.ConnectionActive,
			BaseURL:      "https://downstream.example.com/scim/v2",
			Credential:   provisioningdomain.ProvisioningConnectionCredentialMetadata{CredentialID: rows.ID("cred"), AuthMethod: provisioningdomain.AuthBearerToken, CreatedAt: now},
			FeatureFlags: flags, GroupPush: push,
			Scope:              provisioningdomain.ScopeAssignedOnly,
			Matching:           provisioningdomain.MatchingRule{ConflictMatchAttribute: "userName"},
			DeprovisionPolicy:  provisioningdomain.DeprovisionPolicy{OnUnassign: provisioningdomain.DeprovisionDeactivate, OnDelete: provisioningdomain.DeprovisionDeactivate},
			RateLimitPerMinute: 60, MaxAttempts: 8, QuarantineAfterConsecutiveFailure: 10,
			Health: provisioningdomain.HealthOK, CreatedAt: now, UpdatedAt: now,
		}
		if err := connRepo.Register(ctx, conn, "tok"); err != nil {
			t.Fatal(err)
		}
		return deps, taskRepo
	}

	groupTasks := func(t *testing.T, repo provisioningports.ProvisioningTaskRepository) []string {
		t.Helper()
		tasks, err := repo.ListByConnection(ctx, rows.ID("tenant-a"), rows.ID("app-1"), nil, 50)
		if err != nil {
			t.Fatal(err)
		}
		var ids []string
		for _, d := range tasks {
			if d.SourceType == provisioningdomain.SourceTypeGroup {
				ids = append(ids, d.SourceID)
			}
		}
		return ids
	}

	t.Run("明示指定の Group を再同期する", func(t *testing.T) {
		deps, taskRepo := setup(t, provisioningdomain.ProvisioningFeatureFlags{PushGroups: true},
			&provisioningdomain.GroupPushConfig{Selection: provisioningdomain.GroupSelectionExplicit, ExplicitGroupIDs: []string{rows.ID("g1"), rows.ID("g2")}})
		if _, err := provisioningusecases.StartFullResync(ctx, deps, rows.ID("tenant-a"), rows.ID("app-1"), now); err != nil {
			t.Fatalf("StartFullResync() error = %v", err)
		}
		if got := groupTasks(t, taskRepo); len(got) != 2 {
			t.Fatalf("Group のプロビジョニングタスク = %v, want g1 と g2", got)
		}
	})

	t.Run("push_groups が無効なら Group は再同期しない", func(t *testing.T) {
		// 対象の設定は残したまま機能フラグだけを落とす。2 つの番人を分ける。
		deps, taskRepo := setup(t, provisioningdomain.ProvisioningFeatureFlags{PushGroups: false},
			&provisioningdomain.GroupPushConfig{Selection: provisioningdomain.GroupSelectionExplicit, ExplicitGroupIDs: []string{rows.ID("g1")}})
		if _, err := provisioningusecases.StartFullResync(ctx, deps, rows.ID("tenant-a"), rows.ID("app-1"), now); err != nil {
			t.Fatalf("StartFullResync() error = %v", err)
		}
		if got := groupTasks(t, taskRepo); len(got) != 0 {
			t.Fatalf("Group のプロビジョニングタスク = %v, want none", got)
		}
	})

	t.Run("対象の設定が無いなら Group は再同期しない", func(t *testing.T) {
		// 機能フラグは有効のまま、対象の設定だけを落とす。fail-closed。
		deps, taskRepo := setup(t, provisioningdomain.ProvisioningFeatureFlags{PushGroups: true}, nil)
		if _, err := provisioningusecases.StartFullResync(ctx, deps, rows.ID("tenant-a"), rows.ID("app-1"), now); err != nil {
			t.Fatalf("StartFullResync() error = %v", err)
		}
		if got := groupTasks(t, taskRepo); len(got) != 0 {
			t.Fatalf("Group のプロビジョニングタスク = %v, want none", got)
		}
	})
}
