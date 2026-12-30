package handlers_http_test

// テナントの属性スキーマの規則を、IdManagement が登録する経路から固定する。
// どのテストも、規則が定める応答と、規則が変えないと定める状態の両方を読む。

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	"github.com/labstack/echo/v5"

	groupdomain "github.com/ambi/idmagic/idmagic/idmanagement/group/domain"
	pgstore "github.com/ambi/idmagic/idmagic/idmanagement/internal/testing_pgstore"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

const userSchemaPath = "/realms/acme/api/admin/v1/tenant/user-attribute-schema"

func attribute(key, attributeType string) map[string]any {
	return map[string]any{"key": key, "type": attributeType, "visibility": "admin_readable"}
}

func newSchemaRulesServer(t *testing.T) *attributeSchemaServer {
	t.Helper()
	actor := settingsActor(pgstore.ID("operator"), pgstore.ID("acme"), []string{"admin"})
	return newAttributeSchemaServer(t, actor, []*userdomain.User{actor},
		activeTenant(tenancydomain.DefaultRealm, "Default"), activeTenant("acme", "Acme"))
}

func (s *attributeSchemaServer) seedReferencedSchema(t *testing.T) {
	t.Helper()
	requireSchemaStatus(t, putUserAttributeSchema(t, s.e, userSchemaPath, map[string]any{
		"attributes": []any{attribute("region", "string"), attribute("shift", "string")},
	}), http.StatusOK)
	now := time.Now().UTC()
	if err := s.module.GroupRepo.Create(context.Background(), &groupdomain.Group{
		ID: pgstore.ID("engineering"), TenantID: pgstore.ID("acme"), Name: "engineering",
		MembershipType: groupdomain.GroupMembershipDynamic, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := testing_put.DynamicRule(context.Background(), s.module.GroupRepo, &groupdomain.DynamicGroupRule{
		GroupID: pgstore.ID("engineering"), TenantID: pgstore.ID("acme"), Expression: `user.region == "emea"`, Enabled: true,
		Version: 1, ReferencedAttributes: []string{"region"}, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	*s.events = (*s.events)[:0]
}

func (s *attributeSchemaServer) storedAttributeTypes(t *testing.T) map[string]string {
	t.Helper()
	schema, err := s.module.AttrSchemaRepo.FindByTenant(context.Background(), pgstore.ID("acme"))
	if err != nil || schema == nil {
		t.Fatalf("schema = %+v, err = %v", schema, err)
	}
	types := map[string]string{}
	for _, def := range schema.Attributes {
		types[def.Key] = string(def.Type)
	}
	return types
}

func requireSchemaStatus(t *testing.T, recorder *httptest.ResponseRecorder, want int) {
	t.Helper()
	if recorder.Code != want {
		t.Fatalf("status = %d, body = %s, want %d", recorder.Code, recorder.Body.String(), want)
	}
}

//spec:covers EX-TENANCY-043-01, EX-TENANCY-043-02: 動的グループが参照する属性の削除と型の変更は 409 attribute_referenced_by_dynamic_group になり、スキーマを変えずイベントも発行しない。
func TestUserAttributeSchemaRefusesChangingAReferencedAttribute(t *testing.T) {
	for name, attributes := range map[string][]any{
		"delete":      {attribute("shift", "string")},
		"change type": {attribute("region", "boolean"), attribute("shift", "string")},
	} {
		t.Run(name, func(t *testing.T) {
			s := newSchemaRulesServer(t)
			s.seedReferencedSchema(t)

			response := putUserAttributeSchema(t, s.e, userSchemaPath, map[string]any{"attributes": attributes})
			requireSchemaStatus(t, response, http.StatusConflict)
			if !strings.Contains(response.Body.String(), "attribute_referenced_by_dynamic_group") {
				t.Fatalf("body = %s, want attribute_referenced_by_dynamic_group", response.Body.String())
			}
			if got := s.storedAttributeTypes(t); got["region"] != "string" || got["shift"] != "string" {
				t.Fatalf("schema = %v, want unchanged", got)
			}
			if len(*s.events) != 0 {
				t.Fatalf("events = %d, want 0", len(*s.events))
			}
		})
	}
}

//spec:covers EX-TENANCY-043-03: 参照されていない属性だけを外す更新は成功し、要求になかった属性は削除される。
func TestUserAttributeSchemaReplacesTheWholeDefinition(t *testing.T) {
	s := newSchemaRulesServer(t)
	s.seedReferencedSchema(t)

	requireSchemaStatus(t, putUserAttributeSchema(t, s.e, userSchemaPath, map[string]any{
		"attributes": []any{attribute("region", "string")},
	}), http.StatusOK)
	if got := s.storedAttributeTypes(t); len(got) != 1 || got["region"] != "string" {
		t.Fatalf("schema = %v, want only region", got)
	}
}

// 属性スキーマの状態変更の経路が、周囲資格情報の要求を副作用より前に拒否することを固定する。
// Tenancy の状態変更の経路は Tenancy のテストが同じ棚卸しを持つ。
func TestAttributeSchemaUpdatesVerifyBrowserRequests(t *testing.T) {
	actor := settingsActor(pgstore.ID("ops"), tenancydomain.DefaultTenantID, []string{"system_admin"})
	s := newAttributeSchemaServer(t, actor, []*userdomain.User{actor}, activeTenant(tenancydomain.DefaultRealm, "Default"))

	const prefix = "/realms/" + tenancydomain.DefaultRealm
	for _, path := range []string{
		prefix + "/api/admin/v1/tenant/user-attribute-schema",
		prefix + "/api/admin/v1/tenant/group-attribute-schema",
	} {
		t.Run(path, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPut, path, strings.NewReader("{}"))
			req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
			rec := httptest.NewRecorder()
			s.e.ServeHTTP(rec, req)
			if rec.Code != http.StatusForbidden {
				t.Errorf("status = %d, want %d; body = %s", rec.Code, http.StatusForbidden, rec.Body.String())
			}
		})
	}
	if len(*s.events) != 0 {
		t.Fatalf("events = %d, want 0", len(*s.events))
	}
}
