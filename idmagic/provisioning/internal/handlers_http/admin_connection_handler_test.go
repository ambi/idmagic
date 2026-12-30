package handlers_http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	apps "github.com/ambi/idmagic/idmagic/application/testing_applications"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	"github.com/ambi/idmagic/idmagic/authentication"

	"github.com/ambi/idmagic/idmagic/idmanagement"

	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	provisioningdomain "github.com/ambi/idmagic/idmagic/provisioning/internal/domain"
	provisioninghttp "github.com/ambi/idmagic/idmagic/provisioning/internal/handlers_http"
	provisioningports "github.com/ambi/idmagic/idmagic/provisioning/internal/ports"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	"github.com/labstack/echo/v5"
)

type discoveryTarget struct{}

func (discoveryTarget) Discover(context.Context) (provisioningdomain.ProvisioningCapabilities, error) {
	return provisioningdomain.ProvisioningCapabilities{SupportsPatch: true, SupportsFilter: true}, nil
}

func (discoveryTarget) CreateUser(context.Context, []provisioningdomain.AttributeMappingRule, map[string]any) (string, *string, error) {
	return "", nil, nil
}

func (discoveryTarget) UpdateUser(context.Context, string, []provisioningdomain.AttributeMappingRule, map[string]any, bool) (*string, error) {
	// 差分なしを表す nil を返す。適用先の表示名が変わらなかったことは失敗ではない。
	return nil, nil //nolint:nilnil // ports 契約: 変化なしは nil で表し、adapter の失敗としない。
}
func (discoveryTarget) DeleteUser(context.Context, string) error { return nil }
func (discoveryTarget) SearchUserByAttribute(context.Context, string, string) (string, bool, error) {
	return "", false, nil
}

func (discoveryTarget) CreateGroup(context.Context, []provisioningdomain.AttributeMappingRule, map[string]any) (string, *string, error) {
	return "", nil, nil
}

func (discoveryTarget) UpdateGroup(context.Context, string, []provisioningdomain.AttributeMappingRule, map[string]any, bool) (*string, error) {
	// UpdateUser と同じ契約。変化なしは nil で表す。
	return nil, nil //nolint:nilnil // ports 契約: 変化なしは nil で表し、adapter の失敗としない。
}
func (discoveryTarget) DeleteGroup(context.Context, string) error { return nil }
func (discoveryTarget) SearchGroupByAttribute(context.Context, string, string) (string, bool, error) {
	return "", false, nil
}

func (discoveryTarget) PatchGroupMembers(context.Context, string, string, []string) error { return nil }

// provisioningRequest は sub の利用者として管理 API へ要求を送る。
type provisioningRequest func(sub, method, path string, body any) *httptest.ResponseRecorder

// newProvisioningAdminServer は、admin のロールを持つ "admin" と持たない "member" がいる
// テナントに、Provisioning の管理 API を組み立てる。
func newProvisioningAdminServer(t *testing.T) provisioningRequest {
	t.Helper()
	request, _, _ := newProvisioningContractServer(t)
	return request
}

func newProvisioningContractServer(t *testing.T, configure ...func(*provisioninghttp.Deps, *echo.Echo)) (provisioningRequest, provisioningports.ProvisioningConnectionRepository, provisioningports.ProvisioningTaskRepository) {
	t.Helper()
	now := clock.Now()
	stores := provisioningStores(t)
	users := idmanagement.NewPostgresModule(rows.Isolated(t)).UserRepo
	_ = testing_put.User(context.Background(), users, &userdomain.User{
		ID: rows.ID("admin"), TenantID: tenancydomain.DefaultTenantID, PreferredUsername: "admin", PasswordHash: "unused",
		Roles: []string{"admin"}, CreatedAt: now, UpdatedAt: now,
	})
	_ = testing_put.User(context.Background(), users, &userdomain.User{
		ID: rows.ID("member"), TenantID: tenancydomain.DefaultTenantID, PreferredUsername: "member", PasswordHash: "unused",
		CreatedAt: now, UpdatedAt: now,
	})
	tasks, connections := stores.TaskRepo, stores.ConnectionRepo
	e := echo.New()
	e.HTTPErrorHandler = support.ErrorHandler(nil, nil)
	deps := provisioninghttp.Deps{
		Issuer: "http://idp.test",
		Authenticator: &support.Authenticator{
			Principals: idmanagement.Module{UserRepo: users}.Principals(),
			Sessions:   authentication.Module{AuthnResolver: authentication.DemoHeaderResolver{}}.SessionAuthentications(),
		},
		ConnectionRepo: connections,
		TaskRepo:       tasks,
		UserRepo:       users,
		NewTargetClient: func(*provisioningdomain.ProvisioningConnection, string) (provisioningports.ProvisioningTargetClient, error) {
			return discoveryTarget{}, nil
		},
	}
	for _, apply := range configure {
		apply(&deps, e)
	}
	provisioninghttp.RegisterRoutes(e.Group("", testing_tenant.ResolveDefault), deps)

	csrf := "csrf-token"
	request := func(sub, method, path string, body any) *httptest.ResponseRecorder {
		t.Helper()
		var payload []byte
		if body != nil {
			var err error
			payload, err = json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
		}
		req := httptest.NewRequest(method, path, bytes.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Demo-Sub", rows.ID(sub))
		if method != http.MethodGet {
			req.Header.Set("Origin", "http://idp.test")
			req.Header.Set("X-Csrf-Token", csrf)
			req.AddCookie(&http.Cookie{Name: "idmagic_csrf", Value: csrf})
		}
		response := httptest.NewRecorder()
		e.ServeHTTP(response, req)
		return response
	}
	return request, connections, tasks
}

var provisioningConnectionPath = "/api/admin/v1/applications/" + appOne + "/provisioning"

func registerProvisioningConnection(t *testing.T, request provisioningRequest) {
	t.Helper()
	created := request("admin", http.MethodPost, provisioningConnectionPath, map[string]any{
		"base_url":   "https://downstream.example/scim/v2",
		"credential": map[string]any{"auth_method": "bearer_token", "bearer_token": "secret"},
	})
	if created.Code != http.StatusCreated {
		t.Fatalf("create status=%d body=%s", created.Code, created.Body.String())
	}
}

//spec:covers REQ-PROVISIONING-002, EX-PROVISIONING-002-01: 管理 API で登録した下流接続をテストし、検出した能力を同じ接続の管理状態から読み直す。
func TestAdminProvisioningConnectionLifecycle(t *testing.T) {
	request := newProvisioningAdminServer(t)
	registerProvisioningConnection(t, request)
	tested := request("admin", http.MethodPost, provisioningConnectionPath+"/test", nil)
	if tested.Code != http.StatusOK || !bytes.Contains(tested.Body.Bytes(), []byte(`"reachable":true`)) {
		t.Fatalf("test status=%d body=%s", tested.Code, tested.Body.String())
	}
	got := request("admin", http.MethodGet, provisioningConnectionPath, nil)
	if got.Code != http.StatusOK || !bytes.Contains(got.Body.Bytes(), []byte(`"supports_patch":true`)) {
		t.Fatalf("get status=%d body=%s", got.Code, got.Body.String())
	}
}

// 参照も削除も access_denied で拒否し、拒否した削除は接続を消さない。
//
//spec:covers EX-PROVISIONING-001-04: admin のロールを持たない利用者の接続の管理は 403 の access_denied で拒否され、接続は残る
func TestAdminProvisioningConnectionRefusesNonAdmin(t *testing.T) {
	request := newProvisioningAdminServer(t)
	registerProvisioningConnection(t, request)
	for _, method := range []string{http.MethodGet, http.MethodDelete} {
		refused := request("member", method, provisioningConnectionPath, nil)
		if refused.Code != http.StatusForbidden || !bytes.Contains(refused.Body.Bytes(), []byte("urn:idmagic:error:access_denied")) {
			t.Fatalf("%s status=%d body=%s, want 403 access_denied", method, refused.Code, refused.Body.String())
		}
	}
	if kept := request("admin", http.MethodGet, provisioningConnectionPath, nil); kept.Code != http.StatusOK {
		t.Fatalf("拒否した削除で接続が消えた: status=%d body=%s", kept.Code, kept.Body.String())
	}
}

// 別のテナントのアプリケーションは、そのテナントに接続があってもなくても、存在しないものとして拒否する。
// 接続の有無で応答が変わると、別のテナントのアプリケーションの存在が分かる。
func TestRegisterProvisioningConnectionRejectsForeignApplication(t *testing.T) {
	request, connections, _ := newProvisioningContractServer(t)
	owner := rows.ID("tenant-b")
	unconnected, connected := rows.ID("foreign-unconnected"), rows.ID("foreign-connected")
	apps.Seed(t, rows.Isolated(t), owner, unconnected, connected)
	now := clock.Now()
	if err := connections.Register(t.Context(), &provisioningdomain.ProvisioningConnection{
		ApplicationID: connected, TenantID: owner,
		Status: provisioningdomain.ConnectionActive, BaseURL: "https://owner.example/scim/v2",
		Credential: provisioningdomain.ProvisioningConnectionCredentialMetadata{
			CredentialID: rows.ID("owner-credential"), AuthMethod: provisioningdomain.AuthBearerToken, CreatedAt: now,
		},
		Scope: provisioningdomain.ScopeAssignedOnly,
		DeprovisionPolicy: provisioningdomain.DeprovisionPolicy{
			OnUnassign: provisioningdomain.DeprovisionDeactivate, OnDelete: provisioningdomain.DeprovisionDeactivate,
		},
		RateLimitPerMinute: 60, MaxAttempts: 8, QuarantineAfterConsecutiveFailure: 10,
		Health: provisioningdomain.HealthOK, CreatedAt: now, UpdatedAt: now,
	}, "secret"); err != nil {
		t.Fatal(err)
	}
	for _, applicationID := range []string{unconnected, connected} {
		created := request("admin", http.MethodPost, "/api/admin/v1/applications/"+applicationID+"/provisioning", map[string]any{
			"base_url":   "https://downstream.example/scim/v2",
			"credential": map[string]any{"auth_method": "bearer_token", "bearer_token": "secret"},
		})
		if created.Code != http.StatusNotFound || !bytes.Contains(created.Body.Bytes(), []byte("application_not_found")) {
			t.Errorf("application=%q status=%d body=%s", applicationID, created.Code, created.Body.String())
		}
	}
	if all, err := connections.ListAll(t.Context(), tenancydomain.DefaultTenantID); err != nil || len(all) != 0 {
		t.Errorf("connections=%v err=%v", all, err)
	}
	kept, err := connections.Find(t.Context(), owner, connected)
	if err != nil || kept == nil || kept.BaseURL != "https://owner.example/scim/v2" {
		t.Errorf("owner connection=%+v err=%v", kept, err)
	}
}

// 存在しないアプリへの接続の登録は、404 の application_not_found で拒否する。
func TestRegisterProvisioningConnectionRejectsUnknownApplication(t *testing.T) {
	request, connections, _ := newProvisioningContractServer(t)
	for _, applicationID := range []string{rows.ID("no-such-application"), "not-a-uuid"} {
		created := request("admin", http.MethodPost, "/api/admin/v1/applications/"+applicationID+"/provisioning", map[string]any{
			"base_url":   "https://downstream.example/scim/v2",
			"credential": map[string]any{"auth_method": "bearer_token", "bearer_token": "secret"},
		})
		if created.Code != http.StatusNotFound || !bytes.Contains(created.Body.Bytes(), []byte("application_not_found")) {
			t.Fatalf("application=%q status=%d body=%s", applicationID, created.Code, created.Body.String())
		}
		all, err := connections.ListAll(t.Context(), tenancydomain.DefaultTenantID)
		if err != nil || len(all) != 0 {
			t.Fatalf("connections=%v err=%v", all, err)
		}
	}
}
