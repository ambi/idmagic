package handlers_http_test

//spec:covers REQ-TENANCY-020: 管理者はテナント固有のグループ属性スキーマを定義できる。
// /api/admin/v1/tenant/group-attribute-schema 経由で検証する。

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	groupdomain "github.com/ambi/idmagic/idmagic/idmanagement/group/domain"
	groupports "github.com/ambi/idmagic/idmagic/idmanagement/group/ports"
	pgstore "github.com/ambi/idmagic/idmagic/idmanagement/internal/testing_pgstore"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"

	"github.com/labstack/echo/v5"
)

type groupAttributeSchemaResponse struct {
	TenantID   string                          `json:"tenant_id"`
	Attributes []groupdomain.GroupAttributeDef `json:"attributes"`
	CreatedAt  time.Time                       `json:"created_at"`
	UpdatedAt  time.Time                       `json:"updated_at"`
}

func newGroupAttributeSchemaServer(
	t *testing.T, actor *userdomain.User, tenants ...*tenancydomain.Tenant,
) (*echo.Echo, groupports.TenantGroupAttributeSchemaRepository, *[]spec.DomainEvent) {
	t.Helper()
	var users []*userdomain.User
	if actor != nil {
		users = append(users, actor)
	}
	s := newAttributeSchemaServer(t, actor, users, tenants...)
	return s.e, s.module.GroupAttrSchemaRepo, s.events
}

//verify:operation GetTenantGroupAttributeSchema: 200 JSON は自身の tenant_id と空の属性一覧を返す。
func TestGroupAttributeSchemaGetReturnsEmptyForUndefinedTenant(t *testing.T) {
	e, _, _ := newGroupAttributeSchemaServer(t, settingsActor(pgstore.ID("admin"), pgstore.ID("acme"), []string{"admin"}), activeTenant("acme", "Acme"))
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/realms/acme/api/admin/v1/tenant/group-attribute-schema", http.NoBody))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var body groupAttributeSchemaResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.TenantID != pgstore.ID("acme") || len(body.Attributes) != 0 {
		t.Fatalf("expected empty attributes, got %+v", body)
	}
}

//verify:operation GetTenantGroupAttributeSchema: 非管理者には 403 access_denied の Problem Details を返す。
func TestGroupAttributeSchemaGetRejectsNonAdmin(t *testing.T) {
	e, _, _ := newGroupAttributeSchemaServer(t, settingsActor(pgstore.ID("alice"), pgstore.ID("acme"), nil), activeTenant("acme", "Acme"))
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/realms/acme/api/admin/v1/tenant/group-attribute-schema", http.NoBody))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	assertSchemaProblem(t, rec, http.StatusForbidden, "access_denied")
}

//spec:covers EX-TENANCY-020-01: cost_center 属性を保存し、更新後のスキーマと TenantGroupAttributeSchemaUpdated を観測する。
//verify:operation UpdateTenantGroupAttributeSchema: PUT は 200 のテナント、カスタム属性、作成と更新時刻を返し、保存とイベントを確認する。
func TestGroupAttributeSchemaPutPersistsAndEmitsEvent(t *testing.T) {
	e, schemaRepo, events := newGroupAttributeSchemaServer(
		t, settingsActor(pgstore.ID("admin"), pgstore.ID("acme"), []string{"admin"}), activeTenant("acme", "Acme"),
	)
	rec := putUserAttributeSchema(t, e, "/realms/acme/api/admin/v1/tenant/group-attribute-schema", map[string]any{
		"attributes": []map[string]any{
			{"key": "cost_center", "type": "string"},
		},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var body groupAttributeSchemaResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.TenantID != pgstore.ID("acme") || len(body.Attributes) != 1 || body.Attributes[0].Key != "cost_center" || body.Attributes[0].Type != "string" || body.CreatedAt.IsZero() || body.UpdatedAt.IsZero() {
		t.Fatalf("updated schema=%+v", body)
	}
	stored, err := schemaRepo.FindByTenant(context.Background(), pgstore.ID("acme"))
	if err != nil {
		t.Fatal(err)
	}
	if stored == nil || len(stored.Attributes) != 1 || stored.Attributes[0].Key != "cost_center" {
		t.Fatalf("schema not persisted: %#v", stored)
	}
	found := false
	for _, ev := range *events {
		if ev.EventType() == "TenantGroupAttributeSchemaUpdated" {
			found = true
		}
	}
	if !found {
		t.Fatalf("TenantGroupAttributeSchemaUpdated not emitted: %+v", *events)
	}
}

//spec:covers EX-TENANCY-020-02: 同じ key を重複して追加すると InvalidGroupAttributeSchemaError で拒否する。
//verify:operation UpdateTenantGroupAttributeSchema: 重複キーは 422 invalid_attribute_schema の Problem Details で拒否する。
func TestGroupAttributeSchemaPutRejectsDuplicateKey(t *testing.T) {
	e, _, _ := newGroupAttributeSchemaServer(
		t, settingsActor(pgstore.ID("admin"), pgstore.ID("acme"), []string{"admin"}), activeTenant("acme", "Acme"),
	)
	rec := putUserAttributeSchema(t, e, "/realms/acme/api/admin/v1/tenant/group-attribute-schema", map[string]any{
		"attributes": []map[string]any{
			{"key": "cost_center", "type": "string"},
			{"key": "cost_center", "type": "number"},
		},
	})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "urn:idmagic:error:invalid_attribute_schema") {
		t.Fatalf("unexpected body=%s", rec.Body.String())
	}
	assertSchemaProblem(t, rec, http.StatusUnprocessableEntity, "invalid_attribute_schema")
}
