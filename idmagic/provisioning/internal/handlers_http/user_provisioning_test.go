package handlers_http_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	apitokendomain "github.com/ambi/idmagic/idmagic/apitoken/domain"
	appdomain "github.com/ambi/idmagic/idmagic/application/domain"
	apps "github.com/ambi/idmagic/idmagic/application/testing_applications"
	"github.com/ambi/idmagic/idmagic/idmanagement"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	"github.com/ambi/idmagic/idmagic/provisioning"
	provisioningdomain "github.com/ambi/idmagic/idmagic/provisioning/internal/domain"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

var (
	stoppedUserID = rows.ID("stopped-user")
	stoppedAt     = time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
)

func userProvisioningPath(userID string) string {
	return "/api/admin/v1/users/" + userID + "/provisioning"
}

type userProvisioningBody struct {
	Connections []struct {
		ApplicationID   string `json:"application_id"`
		ApplicationName string `json:"application_name"`
		DisableEffect   string `json:"disable_effect"`
		Downstream      string `json:"downstream"`
		Deprovisioning  string `json:"deprovisioning"`
		Task            *struct {
			ID        string `json:"id"`
			Operation string `json:"operation"`
		} `json:"task"`
	} `json:"connections"`
}

// userProvisioningFixture は、一人の User と、その User に関わる接続を実際の保存先に置く。
type userProvisioningFixture struct {
	t      *testing.T
	server provisioningServer
}

func newUserProvisioningFixture(t *testing.T, status idmdomain.UserStatus) userProvisioningFixture {
	t.Helper()
	f := userProvisioningFixture{t: t, server: newProvisioningServer(t, provisioning.NewPostgresModule(rows.Isolated(t)))}
	user := &userdomain.User{
		ID: stoppedUserID, TenantID: tenancydomain.DefaultTenantID, PreferredUsername: "stopped", PasswordHash: "unused",
		CreatedAt: stoppedAt.Add(-time.Hour), UpdatedAt: stoppedAt,
	}
	user.Lifecycle.Status = status
	user.Lifecycle.StatusChangedAt = &stoppedAt
	if err := testing_put.User(context.Background(), idmanagement.NewPostgresModule(rows.Isolated(t)).UserRepo, user); err != nil {
		t.Fatal(err)
	}
	return f
}

// connect は全ユーザーを対象とする接続を登録し、アプリケーションの ID を返す。
func (f userProvisioningFixture) connect(name string, change func(*provisioningdomain.ProvisioningConnection)) string {
	f.t.Helper()
	id := rows.ID(name)
	apps.Seed(f.t, rows.Isolated(f.t), tenancydomain.DefaultTenantID, id)
	conn := &provisioningdomain.ProvisioningConnection{
		ApplicationID: id, TenantID: tenancydomain.DefaultTenantID, Status: provisioningdomain.ConnectionActive, BaseURL: isolatedBaseURL,
		Credential: provisioningdomain.ProvisioningConnectionCredentialMetadata{
			CredentialID: rows.ID("credential-" + name), AuthMethod: provisioningdomain.AuthBearerToken, CreatedAt: stoppedAt,
		},
		FeatureFlags: provisioningdomain.ProvisioningFeatureFlags{DeactivateUsers: true},
		Scope:        provisioningdomain.ScopeAllUsers,
		DeprovisionPolicy: provisioningdomain.DeprovisionPolicy{
			OnUnassign: provisioningdomain.DeprovisionDeactivate, OnDelete: provisioningdomain.DeprovisionDeactivate,
		},
		RateLimitPerMinute: 60, MaxAttempts: 8, QuarantineAfterConsecutiveFailure: 10, Health: provisioningdomain.HealthOK,
		CreatedAt: stoppedAt, UpdatedAt: stoppedAt,
	}
	if change != nil {
		change(conn)
	}
	if err := f.server.Module.ConnectionRepo.Register(context.Background(), conn, "secret"); err != nil {
		f.t.Fatal(err)
	}
	return id
}

// record は接続に User のタスクを一件置き、その ID を返す。at は無効化の時刻からの差である。
func (f userProvisioningFixture) record(applicationID string, op provisioningdomain.ProvisioningOperation, status provisioningdomain.ProvisioningTaskStatus, at time.Duration) string {
	f.t.Helper()
	created := stoppedAt.Add(at)
	id := rows.ID("task-" + applicationID + string(op) + at.String())
	if _, err := f.server.Module.TaskRepo.Save(context.Background(), &provisioningdomain.ProvisioningTask{
		ID: id, TenantID: tenancydomain.DefaultTenantID, ConnectionID: applicationID,
		SourceType: provisioningdomain.SourceTypeUser, SourceID: stoppedUserID, SourceVersion: created.UnixNano(),
		Operation: op, Status: status, CreatedAt: created, UpdatedAt: created,
	}); err != nil {
		f.t.Fatal(err)
	}
	return id
}

func (f userProvisioningFixture) link(applicationID string, active bool) {
	f.t.Helper()
	link := provisioningdomain.NewRemoteResourceLink(applicationID, tenancydomain.DefaultTenantID, provisioningdomain.SourceTypeUser, stoppedUserID)
	if err := link.ApplySync(1, "remote-1", stoppedUserID, nil, stoppedAt); err != nil {
		f.t.Fatal(err)
	}
	link.Active = active
	if err := f.server.Module.RemoteLinkRepo.Upsert(context.Background(), link); err != nil {
		f.t.Fatal(err)
	}
}

func (f userProvisioningFixture) read() userProvisioningBody {
	f.t.Helper()
	rec := adminSessionGet(f.t, f.server, tenancydomain.DefaultRealm, userProvisioningPath(stoppedUserID), provisioningAdminID)
	if rec.Code != http.StatusOK {
		f.t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var body userProvisioningBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		f.t.Fatal(err)
	}
	return body
}

//spec:covers REQ-PROVISIONING-023: いまの無効化より後の最新の停止タスクだけから、待機、実行中、成功、失敗、記録なしを区別する。
//verify:operation GetUserProvisioning: 200 JSON は接続ごとの停止の状態と、根拠にしたタスクを返す。
func TestUserProvisioningDistinguishesStopResults(t *testing.T) {
	const (
		stop = provisioningdomain.OperationDeactivate
		done = provisioningdomain.TaskSucceeded
	)
	for _, tc := range []struct {
		name   string
		record func(f userProvisioningFixture, app string) (task string)
		want   string
	}{
		{"待機", func(f userProvisioningFixture, app string) string {
			return f.record(app, stop, provisioningdomain.TaskPending, 0)
		}, "pending"},
		{"実行中", func(f userProvisioningFixture, app string) string {
			return f.record(app, stop, provisioningdomain.TaskInFlight, time.Second)
		}, "in_flight"},
		{"成功", func(f userProvisioningFixture, app string) string {
			return f.record(app, stop, done, time.Second)
		}, "succeeded"},
		{"失敗", func(f userProvisioningFixture, app string) string {
			return f.record(app, stop, provisioningdomain.TaskDeadLetter, time.Second)
		}, "failed"},
		{"削除のタスク", func(f userProvisioningFixture, app string) string {
			return f.record(app, provisioningdomain.OperationDelete, done, time.Second)
		}, "succeeded"},
		{"最新の停止が失敗", func(f userProvisioningFixture, app string) string {
			f.record(app, stop, done, time.Second)
			return f.record(app, stop, provisioningdomain.TaskDeadLetter, time.Minute)
		}, "failed"},
		{"停止の後の属性の更新", func(f userProvisioningFixture, app string) string {
			id := f.record(app, stop, provisioningdomain.TaskInFlight, time.Second)
			f.record(app, provisioningdomain.OperationUpdate, done, time.Minute)
			return id
		}, "in_flight"},
		{"記録なし", func(userProvisioningFixture, string) string { return "" }, "no_record"},
		{"以前の無効化の成功だけ", func(f userProvisioningFixture, app string) string {
			f.record(app, stop, done, -time.Minute)
			return ""
		}, "no_record"},
		{"更新の成功だけ", func(f userProvisioningFixture, app string) string {
			f.record(app, provisioningdomain.OperationUpdate, done, time.Second)
			return ""
		}, "no_record"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newUserProvisioningFixture(t, idmdomain.UserStatusDisabled)
			app := f.connect("downstream", nil)
			task := tc.record(f, app)
			body := f.read()
			if len(body.Connections) != 1 {
				t.Fatalf("connections=%+v, want one", body.Connections)
			}
			got := body.Connections[0]
			if got.ApplicationID != app || got.ApplicationName == "" || got.Deprovisioning != tc.want {
				t.Fatalf("connection=%+v, want %s", got, tc.want)
			}
			if (got.Task == nil) != (task == "") || (got.Task != nil && got.Task.ID != task) {
				t.Fatalf("task=%+v, want %q", got.Task, task)
			}
		})
	}
}

//spec:covers REQ-PROVISIONING-023: 有効なユーザーには過去の停止を示さず、無効化したときに接続ごとに行うことと下流の最後の状態を示す。
func TestUserProvisioningShowsDisableEffectBeforeDisabling(t *testing.T) {
	f := newUserProvisioningFixture(t, idmdomain.UserStatusActive)
	assignedOnly := func(c *provisioningdomain.ProvisioningConnection) { c.Scope = provisioningdomain.ScopeAssignedOnly }
	stops := f.connect("stops", nil)
	f.record(stops, provisioningdomain.OperationDeactivate, provisioningdomain.TaskSucceeded, time.Second)
	f.link(stops, true)
	disabled := f.connect("disabled", func(c *provisioningdomain.ProvisioningConnection) {
		c.Status = provisioningdomain.ConnectionDisabled
	})
	quarantined := f.connect("quarantined", func(c *provisioningdomain.ProvisioningConnection) {
		if err := c.Quarantine("too many failures", stoppedAt); err != nil {
			t.Fatal(err)
		}
	})
	noFeature := f.connect("no-feature", func(c *provisioningdomain.ProvisioningConnection) {
		c.FeatureFlags.DeactivateUsers = false
	})
	assigned := f.connect("assigned", assignedOnly)
	if err := apps.Module(rows.Isolated(t)).AssignmentRepo.Replace(context.Background(), &appdomain.ApplicationAssignment{
		TenantID: tenancydomain.DefaultTenantID, ApplicationID: assigned, SubjectType: appdomain.AssignmentSubjectUser, SubjectID: stoppedUserID,
		Visibility: appdomain.AssignmentVisible, CreatedAt: stoppedAt, UpdatedAt: stoppedAt,
	}); err != nil {
		t.Fatal(err)
	}
	linkedOutOfScope := f.connect("linked", assignedOnly)
	f.link(linkedOutOfScope, false)
	unrelated := f.connect("unrelated", assignedOnly)

	want := map[string][2]string{
		stops: {"deactivate", "active"}, disabled: {"paused", "absent"}, quarantined: {"paused", "absent"},
		noFeature: {"none", "absent"}, assigned: {"deactivate", "absent"}, linkedOutOfScope: {"none", "inactive"},
	}
	got := map[string][2]string{}
	for _, c := range f.read().Connections {
		got[c.ApplicationID] = [2]string{c.DisableEffect, c.Downstream}
		if c.Deprovisioning != "not_stopped" || c.Task != nil {
			t.Fatalf("active user shows a stop: %+v", c)
		}
	}
	if _, shown := got[unrelated]; shown || len(got) != len(want) {
		t.Fatalf("connections=%v, want %v", got, want)
	}
	for id, expected := range want {
		if got[id] != expected {
			t.Fatalf("%s=%v, want %v", id, got[id], expected)
		}
	}
}

//spec:covers REQ-PROVISIONING-023, REQ-PROVISIONING-001, REQ-PROVISIONING-015: 別テナント、権限のない利用者、スコープの足りないトークンは、接続もタスクも取得できない。
//verify:operation GetUserProvisioning: 不在と別テナントは 404 user_not_found、非管理者は 403 access_denied、スコープ不足は 403 insufficient_scope になる。
func TestUserProvisioningRefusals(t *testing.T) {
	f := newUserProvisioningFixture(t, idmdomain.UserStatusDisabled)
	app := f.connect("downstream", nil)
	task := f.record(app, provisioningdomain.OperationDeactivate, provisioningdomain.TaskSucceeded, time.Second)
	f.server.Identities.AddPrincipal("viewer", tenancydomain.DefaultTenantID)
	path := userProvisioningPath(stoppedUserID)
	if owned := f.read(); len(owned.Connections) != 1 {
		t.Fatalf("前提が壊れている: %+v", owned)
	}
	allowed := provisioningTokenRequest(t, f.server, http.MethodGet, path, apitokendomain.ScopeProvisioningRead, "")
	if allowed.Code != http.StatusOK {
		t.Fatalf("read scope status=%d body=%s", allowed.Code, allowed.Body.String())
	}
	for _, tc := range []struct {
		name   string
		got    *httptest.ResponseRecorder
		status int
		code   string
	}{
		{"別テナントの管理者", adminSessionGet(t, f.server, foreignRealm, path, foreignAdminID), http.StatusNotFound, "user_not_found"},
		{"存在しないユーザー", adminSessionGet(t, f.server, tenancydomain.DefaultRealm, userProvisioningPath(rows.ID("missing")), provisioningAdminID), http.StatusNotFound, "user_not_found"},
		{"UUID でない ID", adminSessionGet(t, f.server, tenancydomain.DefaultRealm, userProvisioningPath("missing"), provisioningAdminID), http.StatusNotFound, "user_not_found"},
		{"管理者でない利用者", adminSessionGet(t, f.server, tenancydomain.DefaultRealm, path, "viewer"), http.StatusForbidden, "access_denied"},
		{"スコープの足りないトークン", provisioningTokenRequest(t, f.server, http.MethodGet, path, apitokendomain.ScopeUsersRead, ""), http.StatusForbidden, "insufficient_scope"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assertProvisioningProblem(t, tc.got, tc.status, tc.code)
			if body := tc.got.Body.String(); strings.Contains(body, app) || strings.Contains(body, task) {
				t.Fatalf("refusal leaks provisioning data: %s", body)
			}
		})
	}
}
