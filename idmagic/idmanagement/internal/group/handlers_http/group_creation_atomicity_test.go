package handlers_http_test

import (
	"encoding/json"
	"net/http"
	"testing"

	pgstore "github.com/ambi/idmagic/idmagic/idmanagement/internal/testing_pgstore"
	"github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

//spec:covers REQ-IDMANAGEMENT-066: 規則を付けた動的グループの作成で規則を保存できなければ、規則のないグループも残さず、同じ名前で作り直せること。
func TestDynamicGroupIsCreatedTogetherWithItsRule(t *testing.T) {
	e, groups := newAdminGroupHandler(t)
	csrf, cookie := adminCSRF(t, e)
	request := map[string]any{
		"name": "alice-only", "membership_type": "dynamic",
		"dynamic_rule": map[string]any{"expression": `user.preferred_username == "alice"`},
	}

	restore := testing_rows.RefuseWrites(t, pgstore.DB(t), "INSERT", "dynamic_group_rules")
	if failed := adminJSONRequest(t, e, http.MethodPost, "/api/admin/v1/groups", csrf, cookie, request); failed.Code != http.StatusInternalServerError {
		t.Fatalf("status=%d body=%s, want 500", failed.Code, failed.Body.String())
	}
	if count := adminGroupCount(t, e); count != 0 {
		t.Fatalf("groups after the failure = %d, want none", count)
	}

	restore()
	created := adminJSONRequest(t, e, http.MethodPost, "/api/admin/v1/groups", csrf, cookie, request)
	var group struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &group); err != nil || created.Code != http.StatusCreated {
		t.Fatalf("retry status=%d body=%s err=%v, want 201", created.Code, created.Body.String(), err)
	}
	rule, err := groups.FindDynamicRule(t.Context(), tenancydomain.DefaultTenantID, group.ID)
	if err != nil || rule == nil || rule.Enabled || rule.Version != 1 || rule.Expression != `user.preferred_username == "alice"` {
		t.Fatalf("rule=%+v err=%v, want a disabled first version", rule, err)
	}
}
