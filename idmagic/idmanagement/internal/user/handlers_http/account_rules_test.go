package handlers_http_test

// 本人のプロフィールの更新と開示が約束する細部を、HTTP の入口から固定する。
// どの例も、テナント定義の管理者用の属性と本人が編集できる組み込みの属性を並べて置く。
// 片方しか持たない利用者では、併合と全置換、開示と非開示を区別できない。

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	"github.com/ambi/idmagic/idmagic/idmanagement"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	pgstore "github.com/ambi/idmagic/idmagic/idmanagement/internal/testing_pgstore"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	"github.com/ambi/idmagic/idmagic/oauth2"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/tenancy"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"

	"github.com/labstack/echo/v5"
)

type accountRulesServer struct {
	e      *echo.Echo
	users  *pgstore.UserRepository
	events *[]spec.DomainEvent
}

// newAccountRulesServer は、本人が読めない属性 `internal_grade`（admin_readable）と `internal_note`
// （private）をテナントのスキーマに定義し、それらと組み込みの `nickname`、本人が編集できない組み込みの
// `employee_number` を持つ利用者を置く。
func newAccountRulesServer(t *testing.T) (*accountRulesServer, *userdomain.User) {
	t.Helper()
	ctx := context.Background()
	user := accountUser()
	user.Attributes = map[string]userdomain.AttributeValue{
		"nickname":        {Type: idmdomain.AttributeTypeString, String: new("davey")},
		"employee_number": {Type: idmdomain.AttributeTypeString, String: new("E-100")},
		"internal_grade":  {Type: idmdomain.AttributeTypeString, String: new("G4")},
		"internal_note":   {Type: idmdomain.AttributeTypeString, String: new("internal")},
	}
	users := pgstore.NewUserRepository(t)
	users.Seed(user)
	schemas := pgstore.NewTenantUserAttributeSchemaRepository(t)
	now := time.Now().UTC()
	if err := testing_put.UserAttributeSchema(ctx, schemas, &userdomain.TenantUserAttributeSchema{
		TenantID: tenancydomain.DefaultTenantID,
		Attributes: []userdomain.UserAttributeDef{
			{Key: "internal_grade", Type: idmdomain.AttributeTypeString, Visibility: idmdomain.AttrVisibilityAdminReadable, PII: true},
			{Key: "internal_note", Type: idmdomain.AttributeTypeString, Visibility: idmdomain.AttrVisibilityPrivate},
		},
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	tenants := tenancy.NewPostgresModule(pgstore.DB(t)).TenantRepo
	if err := testing_tenant.Put(ctx, tenants, activeTenant(tenancydomain.DefaultTenantID, "Default")); err != nil {
		t.Fatal(err)
	}
	events := &[]spec.DomainEvent{}
	e := newModuleServer(moduleServer{
		Emit:       func(event spec.DomainEvent) { *events = append(*events, event) },
		TenantRepo: tenants,
		Module:     idmanagement.Module{UserRepo: users, AttrSchemaRepo: schemas},
		Routes:     idmanagement.RouteDeps{LifecycleDeps: idmanagement.LifecycleDeps{ConsentRepo: oauth2.NewPostgresModule(pgstore.DB(t)).ConsentRepo}},
		AuthnResolver: &fakeAuthnResolver{ctx: &authdomain.AuthenticationContext{
			UserID: user.ID, AuthTime: time.Now().Unix(), AMR: []string{"pwd"},
		}},
	})
	return &accountRulesServer{e: e, users: users, events: events}, user
}

func (s *accountRulesServer) stored(t *testing.T, sub string) *userdomain.User {
	t.Helper()
	user, err := s.users.FindBySub(context.Background(), sub)
	if err != nil || user == nil {
		t.Fatalf("FindBySub(%s)=(%v,%v)", sub, user, err)
	}
	return user
}

func (s *accountRulesServer) userUpdated(t *testing.T) []*idmdomain.UserUpdated {
	t.Helper()
	var out []*idmdomain.UserUpdated
	for _, event := range *s.events {
		if updated, ok := event.(*idmdomain.UserUpdated); ok {
			out = append(out, updated)
		}
	}
	return out
}

func attributeString(user *userdomain.User, key string) string {
	value, ok := user.Attributes[key]
	if !ok || value.String == nil {
		return ""
	}
	return *value.String
}

//spec:covers EX-IDMANAGEMENT-051-01: 本人の更新が送ったキーだけを上書きし、送らなかった管理者用の属性を残すこと。
func TestAccountProfileMergesOnlyTheSubmittedAttributeKeys(t *testing.T) {
	server, user := newAccountRulesServer(t)
	response := patchSettings(t, server.e, map[string]any{
		"attributes": map[string]any{"nickname": map[string]any{"type": "string", "string": "dq"}},
	})
	if response.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	stored := server.stored(t, user.ID)
	if got := attributeString(stored, "nickname"); got != "dq" {
		t.Fatalf("nickname=%q, want dq", got)
	}
	if got := attributeString(stored, "employee_number"); got != "E-100" {
		t.Fatalf("送らなかった employee_number=%q, want E-100", got)
	}
}

//spec:covers EX-IDMANAGEMENT-051-02: 本人が編集できない属性を含む更新を attribute_not_editable で拒否し、同じ要求のほかの項目も保存しないこと。
func TestAccountProfileRejectsAnAdminManagedAttributeAndSavesNothing(t *testing.T) {
	server, user := newAccountRulesServer(t)
	response := patchSettings(t, server.e, map[string]any{
		"name": "Dave Renamed",
		"attributes": map[string]any{
			"nickname":        map[string]any{"type": "string", "string": "dq"},
			"employee_number": map[string]any{"type": "string", "string": "E-999"},
		},
	})
	if response.Code != http.StatusForbidden || accountProblemCode(t, response) != "attribute_not_editable" {
		t.Fatalf("status=%d body=%s, want 403 attribute_not_editable", response.Code, response.Body.String())
	}
	stored := server.stored(t, user.ID)
	if *stored.Name != *user.Name || attributeString(stored, "nickname") != "davey" || attributeString(stored, "employee_number") != "E-100" {
		t.Fatalf("拒否した更新が保存された: name=%q attributes=%+v", *stored.Name, stored.Attributes)
	}
	if updates := server.userUpdated(t); len(updates) != 0 {
		t.Fatalf("拒否した更新が UserUpdated を発行した: %+v", updates)
	}
}

//spec:covers REQ-IDMANAGEMENT-051, EX-IDMANAGEMENT-051-03: 同じ値や空の属性の更新では記録を変えず、名前だけが変わったときに名前だけを記録すること。
func TestAccountProfileRecordsOnlyChangedFields(t *testing.T) {
	server, user := newAccountRulesServer(t)
	// 比較の基準はフィクスチャーではなく保存済みの値から取る。リポジトリは TIMESTAMPTZ と
	// 同じマイクロ秒へ切り捨てるため、ナノ秒の粒度を持つ時計ではフィクスチャーの時刻と一致しない。
	before := server.stored(t, user.ID)
	sameAttributes := map[string]any{"nickname": map[string]any{"type": "string", "string": "davey"}}
	for _, attributes := range []map[string]any{sameAttributes, {}} {
		response := patchSettings(t, server.e, map[string]any{"attributes": attributes})
		if response.Code != http.StatusOK {
			t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
		}
		if updates := server.userUpdated(t); len(updates) != 0 {
			t.Fatalf("何も変わらない更新が UserUpdated を発行した: %+v", updates)
		}
		if after := server.stored(t, user.ID); !after.UpdatedAt.Equal(before.UpdatedAt) {
			t.Fatalf("updated_at=%v, want %v", after.UpdatedAt, before.UpdatedAt)
		}
	}

	response := patchSettings(t, server.e, map[string]any{"name": "Dave Renamed", "attributes": sameAttributes})
	if response.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	if updates := server.userUpdated(t); len(updates) != 1 || !slices.Equal(updates[0].ChangedFields, []string{"name"}) {
		t.Fatalf("UserUpdated=%+v, want one event with changed_fields [name]", updates)
	}
}

// 開示の判定はエクスポートと参照で同じ関数を通る。エクスポートの応答で、管理者用の
// 属性が値ごと欠けていることを読む。
//
//spec:covers REQ-IDMANAGEMENT-052, EX-IDMANAGEMENT-052-01: 本人のアカウントデータのエクスポートが admin_readable と private の属性を含まず、本人が読める属性だけを返すこと。
func TestAccountDataExportOmitsAttributesTheUserCannotRead(t *testing.T) {
	server, _ := newAccountRulesServer(t)
	recorder := httptest.NewRecorder()
	server.e.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/realms/default/api/account/v1/data-export", http.NoBody))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	var body struct {
		Profile struct {
			Attributes map[string]any `json:"attributes"`
		} `json:"profile"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"internal_grade", "internal_note"} {
		if _, leaked := body.Profile.Attributes[key]; leaked {
			t.Fatalf("本人が読めない %s がエクスポートに含まれた: %+v", key, body.Profile.Attributes)
		}
	}
	keys := slices.Sorted(maps.Keys(body.Profile.Attributes))
	if !slices.Equal(keys, []string{"employee_number", "nickname"}) {
		t.Fatalf("attributes=%+v, want only employee_number and nickname", body.Profile.Attributes)
	}
}

func accountProblemCode(t *testing.T, recorder *httptest.ResponseRecorder) string {
	t.Helper()
	var problem support.Problem
	if err := json.Unmarshal(recorder.Body.Bytes(), &problem); err != nil {
		return ""
	}
	return strings.TrimPrefix(problem.Type, "urn:idmagic:error:")
}
