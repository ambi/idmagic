package handlers_http_test

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	"github.com/labstack/echo/v5"

	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	"github.com/ambi/idmagic/idmagic/idmanagement"
	pgstore "github.com/ambi/idmagic/idmagic/idmanagement/internal/testing_pgstore"

	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/tenancy"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

// attributeSchemaServer は、テナントの User と Group の属性スキーマの経路を、IdManagement の
// 経路だけで組み立てたサーバーである。Module は組み立て地点と同じく、User、Group、二つの
// スキーマの保存先を一つの IdManagement のモジュールから作る。
type attributeSchemaServer struct {
	e      *echo.Echo
	module idmanagement.Module
	events *[]spec.DomainEvent
}

// newAttributeSchemaServer は、users と tenants を保存し、actor の MFA で成立した
// ログインセッションで要求を認証するサーバーを返す。actor が nil なら要求は未認証になる。
func newAttributeSchemaServer(
	t *testing.T, actor *userdomain.User, users []*userdomain.User, tenants ...*tenancydomain.Tenant,
) *attributeSchemaServer {
	t.Helper()
	module := idmanagement.NewPostgresModule(pgstore.DB(t))
	for _, user := range users {
		if err := module.UserRepo.Create(context.Background(), user); err != nil {
			t.Fatal(err)
		}
	}
	tenantRepo := tenancy.NewPostgresModule(pgstore.DB(t)).TenantRepo
	for _, tenant := range tenants {
		if err := testing_tenant.Put(context.Background(), tenantRepo, tenant); err != nil {
			t.Fatal(err)
		}
	}
	resolver := &fakeAuthnResolver{}
	if actor != nil {
		resolver.ctx = &authdomain.AuthenticationContext{
			UserID: actor.ID, AuthTime: time.Now().Unix(), AMR: []string{"pwd", "otp"},
		}
	}
	events := make([]spec.DomainEvent, 0)
	e := newModuleServer(moduleServer{
		Emit:          func(event spec.DomainEvent) { events = append(events, event) },
		Module:        module,
		TenantRepo:    tenantRepo,
		AuthnResolver: resolver,
	})
	return &attributeSchemaServer{e: e, module: module, events: &events}
}

type fakeAuthnResolver struct {
	ctx *authdomain.AuthenticationContext
}

func (f *fakeAuthnResolver) Resolve(context.Context, authdomain.Headers) (*authdomain.AuthenticationContext, error) {
	return f.ctx, nil
}

func settingsActor(sub, tenantID string, roles []string) *userdomain.User {
	now := time.Now().UTC()
	return &userdomain.User{
		ID: sub, PreferredUsername: sub, TenantID: tenantID, Roles: roles,
		CreatedAt: now, UpdatedAt: now,
	}
}

// activeTenant は、realm から決まる ID の有効なテナントを返す。
func activeTenant(realm, displayName string) *tenancydomain.Tenant {
	id := pgstore.ID(realm)
	if realm == tenancydomain.DefaultRealm {
		id = tenancydomain.DefaultTenantID
	}
	return &tenancydomain.Tenant{
		ID: id, Realm: realm, DisplayName: displayName, Status: tenancydomain.TenantStatusActive,
		CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}
}

func assertSchemaProblem(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	var problem support.Problem
	if rec.Code != status || !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/problem+json") || json.Unmarshal(rec.Body.Bytes(), &problem) != nil || problem.Type != "urn:idmagic:error:"+code || problem.Status != status {
		t.Fatalf("problem status=%d headers=%v body=%s, want %d %s", rec.Code, rec.Header(), rec.Body.String(), status, code)
	}
}
