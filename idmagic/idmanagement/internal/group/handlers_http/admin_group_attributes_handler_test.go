package handlers_http_test

//spec:covers REQ-IDMANAGEMENT-024: 管理者はグループの連絡先メールとカスタム属性を、テナント定義の
// スキーマに従って設定できる。

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/authentication"
	pgstore "github.com/ambi/idmagic/idmagic/idmanagement/internal/testing_pgstore"

	"github.com/ambi/idmagic/idmagic/idmanagement"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"

	"github.com/labstack/echo/v5"
)

func newAdminGroupHandlerWithAttrSchema(t *testing.T) (*echo.Echo, *pgstore.TenantGroupAttributeSchemaRepository) {
	t.Helper()
	userRepo := pgstore.NewUserRepository(t)
	groupRepo := pgstore.NewGroupRepository(t)
	schemaRepo := pgstore.NewTenantGroupAttributeSchemaRepository(t)
	now := time.Now().UTC()
	userRepo.Seed(&userdomain.User{
		ID: pgstore.ID("admin"), PreferredUsername: "admin", PasswordHash: "unused",
		Roles: []string{"admin"}, CreatedAt: now, UpdatedAt: now,
	})
	e := newModuleServer(moduleServer{
		PaginationCodec: support.NewCursorCodec([]byte("test-pagination-secret")),
		Module:          idmanagement.Module{UserRepo: userRepo, GroupRepo: groupRepo, GroupAttrSchemaRepo: schemaRepo},
		AuthnResolver:   authentication.DemoHeaderResolver{},
	})
	return e, schemaRepo
}

func TestAdminGroupAPICreateWithEmailAndAttributes(t *testing.T) {
	e, schemaRepo := newAdminGroupHandlerWithAttrSchema(t)
	csrf, cookie := adminCSRF(t, e)
	putAttrs := adminJSONRequest(t, e, http.MethodPut, "/api/admin/v1/tenant/group-attribute-schema", csrf, cookie, map[string]any{
		"attributes": []map[string]any{{"key": "cost_center", "type": "string"}},
	})
	if putAttrs.Code != http.StatusOK {
		t.Fatalf("schema put status=%d body=%s", putAttrs.Code, putAttrs.Body.String())
	}
	if got, err := schemaRepo.FindByTenant(httptest.NewRequest(http.MethodGet, "/", http.NoBody).Context(), tenancydomain.DefaultTenantID); err != nil || got == nil || len(got.Attributes) != 1 {
		t.Fatalf("schema not persisted: %v %+v", err, got)
	}

	create := adminJSONRequest(t, e, http.MethodPost, "/api/admin/v1/groups", csrf, cookie, map[string]any{
		"name": "sales", "email": "sales@example.test",
		"attributes": map[string]any{"cost_center": map[string]any{"type": "string", "string": "CC-100"}},
	})
	if create.Code != http.StatusCreated {
		t.Fatalf("create status=%d body=%s", create.Code, create.Body.String())
	}
	var created struct {
		Email      string                     `json:"email"`
		Attributes map[string]json.RawMessage `json:"attributes"`
	}
	if err := json.Unmarshal(create.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.Email != "sales@example.test" {
		t.Fatalf("email = %q", created.Email)
	}
	if _, ok := created.Attributes["cost_center"]; !ok {
		t.Fatalf("attributes = %+v", created.Attributes)
	}
}

func TestAdminGroupAPICreateRejectsInvalidEmail(t *testing.T) {
	e, _ := newAdminGroupHandlerWithAttrSchema(t)
	csrf, cookie := adminCSRF(t, e)
	create := adminJSONRequest(t, e, http.MethodPost, "/api/admin/v1/groups", csrf, cookie, map[string]any{
		"name": "sales", "email": "not-an-email",
	})
	if create.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status=%d body=%s", create.Code, create.Body.String())
	}
	if count := adminGroupCount(t, e); count != 0 {
		t.Fatalf("invalid email created %d groups, want none", count)
	}
}

func TestAdminGroupAPICreateRejectsUndefinedAttribute(t *testing.T) {
	e, _ := newAdminGroupHandlerWithAttrSchema(t)
	csrf, cookie := adminCSRF(t, e)
	create := adminJSONRequest(t, e, http.MethodPost, "/api/admin/v1/groups", csrf, cookie, map[string]any{
		"name":       "sales",
		"attributes": map[string]any{"unknown": map[string]any{"type": "string", "string": "x"}},
	})
	if create.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status=%d body=%s", create.Code, create.Body.String())
	}
	if count := adminGroupCount(t, e); count != 0 {
		t.Fatalf("undefined attribute created %d groups, want none", count)
	}
}

//spec:covers REQ-IDMANAGEMENT-024: 定義していない所属の種類と成員の種類を 400 で拒否し、Group を作らない。
func TestAdminGroupAPICreateRejectsUnknownTypes(t *testing.T) {
	e, _ := newAdminGroupHandlerWithAttrSchema(t)
	csrf, cookie := adminCSRF(t, e)
	for _, field := range []string{"membership_type", "member_type"} {
		create := adminJSONRequest(t, e, http.MethodPost, "/api/admin/v1/groups", csrf, cookie, map[string]any{
			"name": "sales", field: "unknown",
		})
		if create.Code != http.StatusBadRequest || !strings.Contains(create.Body.String(), "urn:idmagic:error:invalid_request") {
			t.Errorf("%s: status=%d body=%s", field, create.Code, create.Body.String())
		}
	}
	if count := adminGroupCount(t, e); count != 0 {
		t.Fatalf("unknown types created %d groups, want none", count)
	}
}
