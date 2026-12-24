package handlers_http_test

// テナント管理 API が、要求元のテナントとロールで到達を分け、パスが指すテナントを操作することを
// Tenancy の経路だけで観測する。

import (
	"encoding/json"
	"net/http"
	"testing"

	tenancydomain "github.com/ambi/idmagic/backend/tenancy/domain"
)

// 別テナントのセッションが要求に紛れ込んだ場合、未認証として弾く。Cookie の path による分離が
// 破られたときの多層防御である。
func TestCrossTenantSessionRejectsSystemAdmin(t *testing.T) {
	t.Parallel()
	server := newRefusalServer(t, settingsActor("acme-admin", "acme", []string{"system_admin"}))
	if refused := server.get(t, "/realms/default/api/admin/v1/tenants"); refused.Code != http.StatusUnauthorized {
		t.Fatalf("cross-tenant session status = %d, body = %s", refused.Code, refused.Body.String())
	}
}

// テナント管理 API は、ほかのモジュールの経路と同じテナントのグループ (/realms/:tenant_id) に
// 登録される。default 以外の realm からの隔離は、経路の構造ではなくハンドラーの拒否が担うので、
// system_admin のロールを持つ acme の利用者が自分の realm から到達できないことを確かめる。
func TestControlPlaneRoutesUnreachableFromOtherRealm(t *testing.T) {
	t.Parallel()
	server := newRefusalServer(t, settingsActor("acme-admin", "acme", []string{"system_admin"}))
	if refused := server.get(t, "/realms/acme/api/admin/v1/tenants"); refused.Code != http.StatusForbidden {
		t.Fatalf("acme realm control-plane status = %d, body = %s", refused.Code, refused.Body.String())
	}
}

// 経路は、外側の要求元の realm (/realms/:tenant_id) と、内側の操作の対象
// (/api/admin/v1/tenants/:target_tenant_id) の 2 つのパスパラメーターを持つ。両方を同じ名前にすると、
// Echo の Context.Param が外側の値を返し、ハンドラーが誤ったテナントを操作する。
func TestControlPlaneGetTenantResolvesPathParamNotRequestRealm(t *testing.T) {
	t.Parallel()
	server := newRefusalServer(t, settingsActor("ops", tenancydomain.DefaultTenantID, []string{"system_admin"}))
	found := server.get(t, "/realms/default/api/admin/v1/tenants/acme")
	if found.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", found.Code, found.Body.String())
	}
	var got struct {
		Realm string `json:"realm"`
	}
	if err := json.Unmarshal(found.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if got.Realm != "acme" {
		t.Fatalf("realm = %q, want acme (the request realm leaked into the target parameter)", got.Realm)
	}
}
