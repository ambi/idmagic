package support_http_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	"github.com/ambi/idmagic/idmagic/authentication"

	"github.com/ambi/idmagic/idmagic/idmanagement"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"

	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	groupdomain "github.com/ambi/idmagic/idmagic/idmanagement/group/domain"
	groupports "github.com/ambi/idmagic/idmagic/idmanagement/group/ports"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"

	"github.com/labstack/echo/v5"
)

type controlPlaneAuthnResolver struct {
	ctx *authdomain.AuthenticationContext
}

func (r controlPlaneAuthnResolver) Resolve(context.Context, authdomain.Headers) (*authdomain.AuthenticationContext, error) {
	return r.ctx, nil
}

func newControlPlaneTestContext() *echo.Context {
	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "http://idp.test/api/admin/v1/whatever", http.NoBody)
	ctx := tenantports.WithTenant(req.Context(), &tenancydomain.Tenant{ID: tenancydomain.DefaultTenantID, Realm: "default"}, "", "")
	return e.NewContext(req.WithContext(ctx), httptest.NewRecorder())
}

// controlPlaneAuthenticator は、利用者と Group の保存先、固定した認証の文脈で認証する
// Authenticator を、組み立て地点と同じアダプターで組み立てる。
func controlPlaneAuthenticator(
	users userports.UserRepository, groups groupports.GroupRepository, authn *authdomain.AuthenticationContext,
) *support.Authenticator {
	return &support.Authenticator{
		Principals: idmanagement.Module{UserRepo: users, GroupRepo: groups}.Principals(),
		Sessions:   authentication.Module{AuthnResolver: controlPlaneAuthnResolver{ctx: authn}}.SessionAuthentications(),
		Privileged: authentication.Module{}.PrivilegedAuthentications(),
	}
}

func groupRepoWithRole(t *testing.T, sub, tenantID, role string) groupports.GroupRepository {
	t.Helper()
	repo := idmanagement.NewPostgresModule(rows.Isolated(t)).GroupRepo
	now := time.Date(2026, 9, 3, 0, 0, 0, 0, time.UTC)
	group := &groupdomain.Group{
		ID: rows.ID("group-" + role), TenantID: tenantID, Name: "Role group", Roles: []string{role}, CreatedAt: now, UpdatedAt: now,
	}
	if err := repo.Create(t.Context(), group); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.AddMember(t.Context(), &groupdomain.GroupMember{
		GroupID: group.ID, UserID: sub, Source: groupdomain.MembershipSourceManual, CreatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	return repo
}

// REQ-SIGNINGKEYS-009、REQ-DATAKEYS-006、REQ-JOBS-012: 制御面主体の純粋な条件を表で固定する。
func TestIsControlPlaneActor(t *testing.T) {
	active := controlPlaneTestPrincipal(tenancydomain.DefaultTenantID, "system_admin")
	disabled := controlPlaneTestPrincipal(tenancydomain.DefaultTenantID, "system_admin")
	disabled.Active = false
	tests := []struct {
		name            string
		actor           *support.Principal
		requestTenantID string
		want            bool
	}{
		{name: "active system admin on the control plane", actor: active, requestTenantID: tenancydomain.DefaultTenantID, want: true},
		{name: "missing actor", actor: nil, requestTenantID: tenancydomain.DefaultTenantID},
		{name: "disabled actor", actor: disabled, requestTenantID: tenancydomain.DefaultTenantID},
		{name: "tenant administrator", actor: controlPlaneTestPrincipal(tenancydomain.DefaultTenantID, "admin"), requestTenantID: tenancydomain.DefaultTenantID},
		{name: "system admin outside the control-plane tenant", actor: controlPlaneTestPrincipal("acme", "system_admin"), requestTenantID: "acme"},
		{name: "tenant system admin through the control-plane route", actor: controlPlaneTestPrincipal("acme", "system_admin"), requestTenantID: tenancydomain.DefaultTenantID},
		{name: "control-plane member through another tenant route", actor: active, requestTenantID: "acme"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := support.IsControlPlaneActor(tt.actor, tt.requestTenantID); got != tt.want {
				t.Fatalf("IsControlPlaneActor() = %t, want %t", got, tt.want)
			}
		})
	}
}

func controlPlaneTestPrincipal(tenantID string, roles ...string) *support.Principal {
	return &support.Principal{ID: rows.ID("operator"), TenantID: tenantID, Roles: roles, Active: true}
}

func controlPlaneTestActor(roles ...string) *userdomain.User {
	now := time.Date(2026, 9, 3, 0, 0, 0, 0, time.UTC)
	return &userdomain.User{
		ID: rows.ID("operator"), TenantID: tenancydomain.DefaultTenantID, PreferredUsername: "operator", PasswordHash: "unused", Roles: roles,
		CreatedAt: now, UpdatedAt: now,
	}
}

//spec:covers REQ-SIGNINGKEYS-009: 認証状態と Group 由来を含む有効ロールを共通境界で検証する。
func TestRequireControlPlaneUser(t *testing.T) {
	t.Run("requires completed authentication", func(t *testing.T) {
		users := idmanagement.NewPostgresModule(rows.Isolated(t)).UserRepo
		actor := controlPlaneTestActor("system_admin")
		if err := testing_put.User(context.Background(), users, actor); err != nil {
			t.Fatal(err)
		}
		a := controlPlaneAuthenticator(users, nil, &authdomain.AuthenticationContext{
			UserID: actor.ID, AuthenticationPending: true,
		})
		if _, err := a.RequireControlPlaneUser(newControlPlaneTestContext()); !errors.Is(err, support.ErrAdminAuthenticationRequired) {
			t.Fatalf("err = %v, want ErrAdminAuthenticationRequired", err)
		}
	})

	t.Run("accepts a direct effective role", func(t *testing.T) {
		users := idmanagement.NewPostgresModule(rows.Isolated(t)).UserRepo
		actor := controlPlaneTestActor("system_admin")
		if err := testing_put.User(context.Background(), users, actor); err != nil {
			t.Fatal(err)
		}
		a := controlPlaneAuthenticator(users, nil, &authdomain.AuthenticationContext{UserID: actor.ID, AMR: []string{"pwd", "otp"}})
		got, err := a.RequireControlPlaneUser(newControlPlaneTestContext())
		if err != nil || got == nil || !slices.Contains(got.Roles, "system_admin") {
			t.Fatalf("actor = %+v, err = %v", got, err)
		}
	})

	t.Run("accepts a group-derived effective role", func(t *testing.T) {
		users := idmanagement.NewPostgresModule(rows.Isolated(t)).UserRepo
		actor := controlPlaneTestActor()
		if err := testing_put.User(context.Background(), users, actor); err != nil {
			t.Fatal(err)
		}
		a := controlPlaneAuthenticator(users, groupRepoWithRole(t, actor.ID, actor.TenantID, "system_admin"),
			&authdomain.AuthenticationContext{UserID: actor.ID, AMR: []string{"pwd", "otp"}})
		got, err := a.RequireControlPlaneUser(newControlPlaneTestContext())
		if err != nil || got == nil || !slices.Contains(got.Roles, "system_admin") {
			t.Fatalf("actor = %+v, err = %v", got, err)
		}
	})

	t.Run("rejects another role", func(t *testing.T) {
		users := idmanagement.NewPostgresModule(rows.Isolated(t)).UserRepo
		actor := controlPlaneTestActor("admin")
		if err := testing_put.User(context.Background(), users, actor); err != nil {
			t.Fatal(err)
		}
		a := controlPlaneAuthenticator(users, nil, &authdomain.AuthenticationContext{UserID: actor.ID, AMR: []string{"pwd", "otp"}})
		if _, err := a.RequireControlPlaneUser(newControlPlaneTestContext()); !errors.Is(err, support.ErrAdminAccessDenied) {
			t.Fatalf("err = %v, want ErrAdminAccessDenied", err)
		}
	})
}

//spec:covers REQ-DATAKEYS-006: 要求先テナントの条件を所属先と独立に検証する。
func TestRequireControlPlaneUserRejectsRequestOutsideControlPlaneTenant(t *testing.T) {
	actor := controlPlaneTestPrincipal(tenancydomain.DefaultTenantID, "system_admin")
	if support.IsControlPlaneActor(actor, "acme") {
		t.Fatal("制御面テナント外の要求を制御面主体として扱った")
	}
}
