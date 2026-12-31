package server_http

// Tenancy の状態と操作が、ほかのモジュールの経路へ届く結線を確かめる。
// Tenancy の経路の振る舞いそのものは Tenancy のテストが、Tenancy の経路だけで確かめる。

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/authentication"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	"github.com/ambi/idmagic/idmagic/signingkeys/testing_keys"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	"github.com/labstack/echo/v5"

	"github.com/ambi/idmagic/idmagic/idmanagement"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/signingkeys"
	signingdomain "github.com/ambi/idmagic/idmagic/signingkeys/domain"
	signingports "github.com/ambi/idmagic/idmagic/signingkeys/ports"
	"github.com/ambi/idmagic/idmagic/tenancy"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

// tenancyWiringServer は、default テナントの管理者で Tenancy とほかのモジュールの経路を呼ぶ組み立てである。
type tenancyWiringServer struct {
	e      *echo.Echo
	quotas tenantports.QuotaRepository
}

func newTenancyWiringServer(t *testing.T, role string, keys signingkeys.Module) *tenancyWiringServer {
	t.Helper()
	tenants := tenancy.NewPostgresModule(rows.Isolated(t)).TenantRepo
	if err := testing_tenant.Put(t.Context(), tenants, &tenancydomain.Tenant{
		CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(), ID: tenancydomain.DefaultTenantID, Realm: tenancydomain.DefaultRealm, DisplayName: "Default",
		Status: tenancydomain.TenantStatusActive,
	}); err != nil {
		t.Fatal(err)
	}
	users := idmanagement.NewPostgresModule(rows.Isolated(t))
	if err := testing_put.User(context.Background(), users.UserRepo, controlPlaneTestUser(rows.ID("ops"), tenancydomain.DefaultTenantID, role)); err != nil {
		t.Fatal(err)
	}
	quotas := tenancy.NewPostgresModule(rows.Isolated(t)).QuotaRepo
	e := echo.New()
	Register(e, Deps{
		Issuer: systemConsoleOrigin, Contract: spec.CurrentRuntimeContract(),
		TenantRepo: tenants, UserRepo: users.UserRepo, GroupRepo: users.GroupRepo,
		Authentication: authentication.Module{AuthnResolver: &fixedAuthnResolver{sub: rows.ID("ops")}},
		SigningKeys:    keys,
		Tenancy:        tenancy.Module{TenantRepo: tenants, QuotaRepo: quotas, NewTenantCreator: tenancy.TenantCreatorOn(rows.Isolated(t))},
	})
	return &tenancyWiringServer{e: e, quotas: quotas}
}

func (s *tenancyWiringServer) get(t *testing.T, path string) *httptest.ResponseRecorder {
	t.Helper()
	recorder := httptest.NewRecorder()
	s.e.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, http.NoBody))
	return recorder
}

func (s *tenancyWiringServer) post(t *testing.T, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	payload, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(payload))
	request.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	withSystemConsoleCSRF("tenancy-wiring")(request)
	recorder := httptest.NewRecorder()
	s.e.ServeHTTP(recorder, request)
	return recorder
}

// groupNames は呼び出し元から見えるグループ一覧の名前を返す。
// 「作成されていない」を、保存層の内部表現ではなく管理 API の読み取りモデルで読む。
func (s *tenancyWiringServer) groupNames(t *testing.T) []string {
	t.Helper()
	listed := s.get(t, "/realms/default/api/admin/v1/groups")
	if listed.Code != http.StatusOK {
		t.Fatalf("group list status=%d body=%s", listed.Code, listed.Body.String())
	}
	var body struct {
		Groups []struct {
			Name string `json:"name"`
		} `json:"groups"`
	}
	if err := json.Unmarshal(listed.Body.Bytes(), &body); err != nil {
		t.Fatalf("group list body=%s: %v", listed.Body.String(), err)
	}
	names := make([]string, 0, len(body.Groups))
	for _, group := range body.Groups {
		names = append(names, group.Name)
	}
	return names
}

// groupUsage は現在の groups 使用量を値で返す。Repository の GetUsage は保存中の構造体を
// そのまま返すので、返り値を持ち越して前後を比べると必ず一致してしまう。
func (s *tenancyWiringServer) groupUsage(t *testing.T) int {
	t.Helper()
	usage, err := s.quotas.GetUsage(context.Background(), tenancydomain.DefaultTenantID)
	if err != nil {
		t.Fatal(err)
	}
	return usage.Groups
}

// IdManagement の Group の作成は、Tenancy のクォータで止まる。Group は作成されず、使用量も増えない。
//
// 使用量だけ増える実装は、応答からは正しい拒否と区別できないのに、以後の正当な作成まで
// 拒否し続ける。上限を上げても使用量が先に進んでいるので、被害は運用で消えない。
// だから拒否の効果は「作られていない」と「使用量が動いていない」の両方で読む。
//
//spec:covers EX-TENANCY-013-01: 上限に達したテナントの Group 作成は `QuotaExceededError` で拒否され、
func TestCreateGroupRefusesOverHardQuotaAndLeavesUsageUnchanged(t *testing.T) {
	t.Parallel()
	server := newTenancyWiringServer(t, "admin", signingkeys.Module{KeyStore: testing_keys.NewPostgresKeyStore(rows.Isolated(t))})
	ctx := context.Background()
	limit := 1
	if err := server.quotas.SetQuota(ctx, tenancydomain.DefaultTenantID, &tenancydomain.TenantQuota{Groups: &limit}); err != nil {
		t.Fatal(err)
	}

	// 上限まで埋める。ここまでは同じ入口が通ることが、この後の拒否の対照にもなる。
	filled := server.post(t, "/realms/default/api/admin/v1/groups", map[string]any{"name": "engineering"})
	if filled.Code != http.StatusCreated {
		t.Fatalf("対照 status=%d body=%s, want 201", filled.Code, filled.Body.String())
	}
	usageAtLimit := server.groupUsage(t)
	if usageAtLimit != 1 {
		t.Fatalf("前提が壊れている: usage.groups = %d, want 1", usageAtLimit)
	}

	refused := server.post(t, "/realms/default/api/admin/v1/groups", map[string]any{"name": "support"})
	if refused.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status=%d body=%s, want 422", refused.Code, refused.Body.String())
	}
	if !strings.Contains(refused.Body.String(), "quota_exceeded") {
		t.Fatalf("body=%s, want the quota refusal", refused.Body.String())
	}
	if names := server.groupNames(t); len(names) != 1 || names[0] != "engineering" {
		t.Fatalf("拒否されたのにグループ一覧が %v", names)
	}
	if usageAfter := server.groupUsage(t); usageAfter != usageAtLimit {
		t.Fatalf("usage.groups = %d, want it to stay %d", usageAfter, usageAtLimit)
	}

	// 対照: 上限を上げれば同じ要求が通る。拒否が Quota に由来し、
	// 作成の経路そのものが塞がっていたのではないことを示す。
	raised := 2
	if err := server.quotas.SetQuota(ctx, tenancydomain.DefaultTenantID, &tenancydomain.TenantQuota{Groups: &raised}); err != nil {
		t.Fatal(err)
	}
	allowed := server.post(t, "/realms/default/api/admin/v1/groups", map[string]any{"name": "support"})
	if allowed.Code != http.StatusCreated {
		t.Fatalf("上限を上げた後の status=%d body=%s, want 201", allowed.Code, allowed.Body.String())
	}
}

// 制御面で作ったテナントの署名鍵を、OAuth2 の JWKS が最初の署名より前に公開する。
// 鍵の集合を作ることは Tenancy のテストが、SigningKeys の鍵ストアで確かめる。
//
//spec:covers REQ-TENANCY-025, REQ-SIGNINGKEYS-016: System 管理者が作ったテナントは作成の直後から JWKS を公開する。
func TestCreatedTenantPublishesItsKeysBeforeAnySignature(t *testing.T) {
	t.Parallel()
	keys := signingkeys.Module{KeyStore: testing_keys.NewPostgresKeyStore(rows.Isolated(t))}
	server := newTenancyWiringServer(t, "system_admin", keys)

	created := server.post(t, "/realms/default/api/admin/v1/tenants",
		map[string]string{"realm": "globex", "display_name": "Globex"})
	if created.Code != http.StatusCreated {
		t.Fatalf("create status=%d body=%s", created.Code, created.Body.String())
	}
	var tenant struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &tenant); err != nil {
		t.Fatal(err)
	}
	ctx := tenantports.WithTenantID(context.Background(), tenant.ID)
	want := map[string]bool{}
	for _, usage := range []signingdomain.KeyUsage{signingdomain.KeyUsageSigning, signingdomain.KeyUsageOIDCSigning, signingdomain.KeyUsageIdJagSigning, signingdomain.KeyUsageSsfSigning} {
		key, err := keys.KeyStore.GetActiveKey(signingports.WithKeyUsage(ctx, usage), time.Now().UTC())
		if err != nil {
			t.Fatalf("%s key after creation: %v", usage, err)
		}
		want[key.Kid] = true
	}

	jwks := server.get(t, "/realms/globex/jwks")
	if jwks.Code != http.StatusOK {
		t.Fatalf("jwks status=%d body=%s", jwks.Code, jwks.Body.String())
	}
	var body struct {
		Keys []struct {
			Kid string `json:"kid"`
		} `json:"keys"`
	}
	if err := json.Unmarshal(jwks.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Keys) != len(want) {
		t.Fatalf("jwks = %s, want the %d keys created with the tenant", jwks.Body.String(), len(want))
	}
	for _, key := range body.Keys {
		if !want[key.Kid] {
			t.Fatalf("jwks kid %q is not a key created with the tenant", key.Kid)
		}
	}
}
