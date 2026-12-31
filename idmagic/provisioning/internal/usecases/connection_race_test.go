package usecases_test

import (
	"context"
	"testing"
	"time"

	provisioningdomain "github.com/ambi/idmagic/idmagic/provisioning/internal/domain"
	provisioningports "github.com/ambi/idmagic/idmagic/provisioning/internal/ports"
	provisioningusecases "github.com/ambi/idmagic/idmagic/provisioning/internal/usecases"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
)

// interleavedConnections は、最後の読み取りと更新の間に、別の操作を一度だけ確定させる。
type interleavedConnections struct {
	provisioningports.ProvisioningConnectionRepository
	commit func()
}

func (r *interleavedConnections) run() {
	if commit := r.commit; commit != nil {
		r.commit = nil
		commit()
	}
}

func (r *interleavedConnections) Update(ctx context.Context, tenantID, applicationID string, change provisioningports.ConnectionChange) (*provisioningdomain.ProvisioningConnection, error) {
	r.run()
	return r.ProvisioningConnectionRepository.Update(ctx, tenantID, applicationID, change)
}

// interleavedTasks は、フル同期の開始が接続を書き換える直前に、同じ割り込みを確定させる。
type interleavedTasks struct {
	provisioningports.ProvisioningTaskRepository
	connections *interleavedConnections
}

func (r interleavedTasks) StartFullResync(ctx context.Context, resync *provisioningdomain.FullResync, tasks []*provisioningdomain.ProvisioningTask) (int, error) {
	r.connections.run()
	return r.ProvisioningTaskRepository.StartFullResync(ctx, resync, tasks)
}

// interleavedTarget は、下流が応答する前に、別の操作を一度だけ確定させる。
type interleavedTarget struct {
	provisioningports.ProvisioningTargetClient
	commit func()
}

func (c *interleavedTarget) CreateUser(ctx context.Context, rules []provisioningdomain.AttributeMappingRule, attrs map[string]any) (string, *string, error) {
	if commit := c.commit; commit != nil {
		c.commit = nil
		commit()
	}
	return c.ProvisioningTargetClient.CreateUser(ctx, rules, attrs)
}

//spec:covers REQ-PROVISIONING-002: 接続の設定、接続テスト、フル同期、連続失敗の記録、隔離の解除が、読んだ後に確定した無効化と隔離を取り消さず、自分の変更も保存すること。
func TestConnectionChangesKeepAConcurrentChange(t *testing.T) {
	now := clock.Now()
	disabled := provisioningdomain.ConnectionDisabled
	disable := func(ctx context.Context, admin provisioningusecases.AdminDeps) error {
		_, err := provisioningusecases.UpdateConnection(ctx, admin, provisioningusecases.UpdateConnectionInput{
			TenantID: testTenantID, ApplicationID: rows.ID("app-1"), Status: &disabled, Now: now,
		})
		return err
	}
	isDisabled := func(conn *provisioningdomain.ProvisioningConnection) bool { return conn.Status == disabled }
	for _, tc := range []struct {
		name       string
		client     *fakeTargetClient
		prepare    func(*provisioningdomain.ProvisioningConnection)
		act        func(context.Context, *testing.T, provisioningusecases.AdminDeps, provisioningusecases.JobHandlerDeps) error
		concurrent func(context.Context, provisioningusecases.AdminDeps) error
		want       func(*provisioningdomain.ProvisioningConnection) bool
	}{
		{
			name: "設定の変更と無効化",
			act: func(ctx context.Context, _ *testing.T, admin provisioningusecases.AdminDeps, _ provisioningusecases.JobHandlerDeps) error {
				_, err := provisioningusecases.UpdateConnection(ctx, admin, provisioningusecases.UpdateConnectionInput{
					TenantID: testTenantID, ApplicationID: rows.ID("app-1"), RateLimitPerMinute: new(7), Now: now,
				})
				return err
			},
			want: func(conn *provisioningdomain.ProvisioningConnection) bool { return conn.RateLimitPerMinute == 7 },
		},
		{
			name: "接続テストと無効化",
			act: func(ctx context.Context, _ *testing.T, admin provisioningusecases.AdminDeps, _ provisioningusecases.JobHandlerDeps) error {
				_, err := provisioningusecases.TestConnection(ctx, admin, testTenantID, rows.ID("app-1"), now)
				return err
			},
			want: func(conn *provisioningdomain.ProvisioningConnection) bool { return conn.Capabilities != nil },
		},
		{
			name: "フル同期と無効化",
			act: func(ctx context.Context, _ *testing.T, admin provisioningusecases.AdminDeps, _ provisioningusecases.JobHandlerDeps) error {
				_, err := provisioningusecases.StartFullResync(ctx, admin, testTenantID, rows.ID("app-1"), now)
				return err
			},
			want: func(conn *provisioningdomain.ProvisioningConnection) bool { return conn.LastFullSyncAt != nil },
		},
		{
			name:    "成功による連続失敗数の初期化と無効化",
			prepare: func(conn *provisioningdomain.ProvisioningConnection) { conn.ConsecutiveFailureCount = 3 },
			act: func(ctx context.Context, t *testing.T, _ provisioningusecases.AdminDeps, jobs provisioningusecases.JobHandlerDeps) error {
				t.Helper()
				_, err := provisioningusecases.ProvisioningTaskHandler(jobs)(ctx, newTestJob(t, rows.ID("task-1"), 1))
				return err
			},
			want: func(conn *provisioningdomain.ProvisioningConnection) bool { return conn.ConsecutiveFailureCount == 0 },
		},
		{
			name:   "連続失敗の記録と無効化",
			client: &fakeTargetClient{createUserErr: someRetryableErr()},
			act: func(ctx context.Context, t *testing.T, _ provisioningusecases.AdminDeps, jobs provisioningusecases.JobHandlerDeps) error {
				t.Helper()
				if _, err := provisioningusecases.ProvisioningTaskHandler(jobs)(ctx, newTestJob(t, rows.ID("task-1"), testJobMaxAttempts)); err == nil {
					t.Error("下流の失敗を返さない")
				}
				return nil
			},
			want: func(conn *provisioningdomain.ProvisioningConnection) bool { return conn.ConsecutiveFailureCount == 1 },
		},
		{
			name: "隔離の解除と無効化",
			prepare: func(conn *provisioningdomain.ProvisioningConnection) {
				if err := conn.Quarantine("downstream", now); err != nil {
					panic(err)
				}
			},
			act: func(ctx context.Context, _ *testing.T, admin provisioningusecases.AdminDeps, _ provisioningusecases.JobHandlerDeps) error {
				_, err := provisioningusecases.ResumeConnection(ctx, admin, testTenantID, rows.ID("app-1"), now)
				return err
			},
			want: func(conn *provisioningdomain.ProvisioningConnection) bool {
				return conn.Health == provisioningdomain.HealthOK
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			client := tc.client
			if client == nil {
				client = &fakeTargetClient{createUserID: "remote-1"}
			}
			jobs, connections, tasks := newJobHandlerDeps(t, client, &fakeAttributeSource{attrs: map[string]any{"preferred_username": "alice"}, exists: true})
			conn := activeConnection(rows.ID("app-1"), provisioningdomain.ScopeAssignedOnly)
			if tc.prepare != nil {
				tc.prepare(conn)
			}
			if err := connections.Register(ctx, conn, "secret"); err != nil {
				t.Fatal(err)
			}
			if _, err := tasks.Save(ctx, &provisioningdomain.ProvisioningTask{
				ID: rows.ID("task-1"), TenantID: testTenantID, ConnectionID: conn.ApplicationID, SourceType: provisioningdomain.SourceTypeUser, SourceID: rows.ID("user-1"),
				SourceVersion: 1, Operation: provisioningdomain.OperationCreate, Status: provisioningdomain.TaskInFlight, CreatedAt: now, UpdatedAt: now,
			}); err != nil {
				t.Fatal(err)
			}
			raced := &interleavedConnections{ProvisioningConnectionRepository: connections}
			admin := provisioningusecases.AdminDeps{ConnectionRepo: connections, TaskRepo: tasks, NewTargetClient: jobs.ExecuteTaskDeps.NewTargetClient}
			racedAdmin := admin
			racedAdmin.ConnectionRepo, jobs.ConnectionRepo = raced, raced
			racedAdmin.TaskRepo = interleavedTasks{ProvisioningTaskRepository: tasks, connections: raced}
			raced.commit = func() {
				if err := disable(ctx, admin); err != nil {
					t.Errorf("割り込む無効化: %v", err)
				}
			}
			if err := tc.act(ctx, t, racedAdmin, jobs); err != nil {
				t.Fatal(err)
			}
			if raced.commit != nil {
				t.Fatal("割り込みが起きていない")
			}
			got, err := connections.Find(ctx, testTenantID, conn.ApplicationID)
			if err != nil || got == nil {
				t.Fatalf("Find = (%+v, %v)", got, err)
			}
			if !isDisabled(got) {
				t.Errorf("status = %s、割り込んだ無効化が残るはず", got.Status)
			}
			if !tc.want(got) {
				t.Errorf("自分の変更が保存されていない: %+v", got)
			}
		})
	}
}

//spec:covers REQ-PROVISIONING-010: 下流の応答を待つ間に別のジョブが確定したタスクを、遅れて終わったジョブが書き換えず、成功のイベントを発行しないこと。
func TestLateJobKeepsASettledTask(t *testing.T) {
	ctx := context.Background()
	target := &interleavedTarget{ProvisioningTargetClient: &fakeTargetClient{createUserID: "remote-1"}}
	deps, connections, tasks, _ := newExecuteTaskDeps(t, target, &fakeAttributeSource{attrs: map[string]any{"preferred_username": "alice"}, exists: true})
	task := setupConnectionAndTask(t, connections, tasks, provisioningdomain.OperationCreate)
	reason := "settled elsewhere"
	target.commit = func() {
		if _, err := tasks.UpdateStatus(ctx, testTenantID, task.ID, provisioningdomain.TaskDeadLetter, &reason); err != nil {
			t.Errorf("割り込む確定: %v", err)
		}
	}
	var event spec.DomainEvent
	event, err := provisioningusecases.ExecuteTask(ctx, deps, testTenantID, task.ID, clock.Now())
	if err != nil {
		t.Fatal(err)
	}
	if event != nil {
		t.Errorf("確定しなかったのに %s を返した", event.EventType())
	}
	got, err := tasks.Find(ctx, testTenantID, task.ID)
	if err != nil || got == nil || got.Status != provisioningdomain.TaskDeadLetter || got.LastError == nil || *got.LastError != reason {
		t.Fatalf("task = (%+v, %v)、先に確定した dead_letter のはず", got, err)
	}
}

//spec:covers REQ-PROVISIONING-007: 下流の応答を待つ間に新しいバージョンのタスクが反映したリンクを、古いタスクのリンクで置き換えないこと。
func TestLateTaskKeepsANewerLink(t *testing.T) {
	ctx := context.Background()
	target := &interleavedTarget{ProvisioningTargetClient: &fakeTargetClient{createUserID: "remote-old"}}
	deps, connections, tasks, links := newExecuteTaskDeps(t, target, &fakeAttributeSource{attrs: map[string]any{"preferred_username": "alice"}, exists: true})
	task := setupConnectionAndTask(t, connections, tasks, provisioningdomain.OperationCreate)
	target.commit = func() {
		newer := provisioningdomain.NewRemoteResourceLink(task.ConnectionID, task.TenantID, task.SourceType, task.SourceID)
		if err := newer.ApplySync(task.SourceVersion+1, "remote-new", task.SourceID, nil, clock.Now().Add(time.Second)); err != nil {
			t.Error(err)
		}
		if err := links.Upsert(ctx, newer); err != nil {
			t.Errorf("割り込むリンク: %v", err)
		}
	}
	if _, err := provisioningusecases.ExecuteTask(ctx, deps, testTenantID, task.ID, clock.Now()); err != nil {
		t.Fatal(err)
	}
	got, err := links.Find(ctx, task.ConnectionID, task.SourceType, task.SourceID)
	if err != nil || got == nil || got.RemoteID != "remote-new" || got.LastSyncedVersion != task.SourceVersion+1 {
		t.Fatalf("link = (%+v, %v)、新しいバージョンのリンクのはず", got, err)
	}
}
