package handlers_http_test

// WorkloadIdentity 管理 API のエラー契約: 解析できたが業務規則に反する入力
// (name の欠落など) は 422 の RFC 9457 Problem Details で返す。

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	"github.com/ambi/idmagic/idmagic/authentication"

	"github.com/ambi/idmagic/idmagic/idmanagement"
	agentdomain "github.com/ambi/idmagic/idmagic/idmanagement/agent/domain"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	"github.com/ambi/idmagic/idmagic/shared/http/testing_http"
	"github.com/ambi/idmagic/idmagic/shared/security/tokens_jose"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/tenancy"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	"github.com/ambi/idmagic/idmagic/workloadidentity"
	workloaddomain "github.com/ambi/idmagic/idmagic/workloadidentity/domain"
	"github.com/ambi/idmagic/idmagic/workloadidentity/internal/db_postgres"

	"github.com/labstack/echo/v5"
)

func newWorkloadIdentityHandler(t *testing.T, sinks ...func(spec.DomainEvent)) *echo.Echo {
	t.Helper()
	return newWorkloadIdentityModuleHandler(t, workloadidentity.Module{
		TrustBundleRepo: &db_postgres.WorkloadTrustBundleRepository{Pool: rows.Isolated(t)},
		BindingRepo:     &db_postgres.AgentWorkloadBindingRepository{Pool: rows.Isolated(t)},
		WAGRepo:         &db_postgres.WAGRepository{Pool: rows.Isolated(t)},
	}, sinks...)
}

func newWorkloadIdentityModuleHandler(t *testing.T, module workloadidentity.Module, sinks ...func(spec.DomainEvent)) *echo.Echo {
	t.Helper()
	userRepo := idmanagement.NewPostgresModule(rows.Isolated(t)).UserRepo
	now := time.Now().UTC()
	_ = testing_put.User(context.Background(), userRepo, &userdomain.User{
		ID: rows.ID("admin"), PreferredUsername: "admin", TenantID: tenancydomain.DefaultTenantID, PasswordHash: "unused",
		Roles: []string{"admin"}, CreatedAt: now, UpdatedAt: now,
	})
	// 管理者でない主体でも同じ経路を通せるようにしておく (REQ-WORKLOADIDENTITY-010)。
	_ = testing_put.User(context.Background(), userRepo, &userdomain.User{
		ID: rows.ID("alice"), PreferredUsername: "alice", TenantID: tenancydomain.DefaultTenantID, PasswordHash: "unused",
		CreatedAt: now, UpdatedAt: now,
	})
	agents := idmanagement.NewPostgresModule(rows.Isolated(t)).AgentRepo
	if err := testing_put.Agent(t.Context(), agents, &agentdomain.Agent{
		ID: rows.ID("agent-1"), TenantID: tenancydomain.DefaultTenantID, Name: "worker",
		OwnerUserID: rows.ID("admin"), Kind: idmdomain.AgentKindAutonomous, Status: idmdomain.AgentStatusActive,
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	emit := func(spec.DomainEvent) {}
	if len(sinks) > 0 {
		emit = sinks[0]
	}
	deps := support.Deps{Issuer: "http://idp.test", Contract: spec.CurrentRuntimeContract(), Emit: emit}
	sessions := authentication.Module{AuthnResolver: authentication.DemoHeaderResolver{}}
	keys := tokens_jose.NewJWKResolver()
	routes := workloadidentity.RouteDeps{
		Deps: deps,
		Authenticator: &support.Authenticator{
			Sessions:   sessions.SessionAuthentications(),
			Privileged: sessions.PrivilegedAuthentications(),
			Principals: idmanagement.Module{UserRepo: userRepo}.Principals(),
		},
		AgentRepo: agents,
		// 組み立て地点が結ぶ鍵の解決と同じ規則をここに置く。
		FetchJWKS: func(ctx context.Context, bundle *workloaddomain.WorkloadTrustBundle) ([]map[string]any, error) {
			if bundle.IsSPIFFE() {
				return keys.ResolveSPIFFEBundle(ctx, bundle.JWKSURI, bundle.JWKS)
			}
			return keys.ResolveJWKSSource(ctx, bundle.JWKSURI, bundle.JWKS)
		},
	}
	tenants := tenancy.NewPostgresModule(rows.Isolated(t))
	if err := testing_tenant.Put(t.Context(), tenants.TenantRepo, &tenancydomain.Tenant{
		ID: tenancydomain.DefaultTenantID, Realm: tenancydomain.DefaultRealm, DisplayName: "Default",
		Status: tenancydomain.TenantStatusActive, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	// 組み立て地点と同じ Echo の設定とテナントの解決の上に、WorkloadIdentity の経路だけを載せる。
	hostTenant, pathTenant := tenants.HTTPMiddleware(deps.Issuer, deps.TenantBaseDomain)
	return testing_http.NewServer(hostTenant, pathTenant, func(g *echo.Group) {
		module.RegisterRoutes(g, routes)
	})
}

// browserCSRF は、Cookie とヘッダーの両方で送る double submit のトークンを返す。
func browserCSRF() (string, *http.Cookie) {
	const token = "workload-csrf-token"
	return token, &http.Cookie{Name: support.CSRFCookie, Value: token}
}

//verify:operation RegisterWorkloadTrustBundle: name がない登録要求は 422 の workload_trust_bundle_name_required 本文を返す。
func TestRegisterTrustBundleRejectsMissingName(t *testing.T) {
	e := newWorkloadIdentityHandler(t)
	csrf, cookie := browserCSRF()

	payload, err := json.Marshal(map[string]any{
		"trust_domain":       "issuer.example",
		"issuer":             "https://issuer.example",
		"accepted_audiences": []string{"https://idmagic.example"},
		"jwks_uri":           "https://issuer.example/jwks",
	})
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost,
		"/realms/default/api/admin/v1/workload-identity/trust-bundles", bytes.NewReader(payload))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", "http://idp.test")
	request.Header.Set("X-Csrf-Token", csrf)
	request.Header.Set("X-Demo-Sub", rows.ID("admin"))
	request.AddCookie(cookie)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, request)

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if contentType := rec.Header().Get("Content-Type"); contentType != support.ProblemContentType {
		t.Fatalf("Content-Type=%q, want %q", contentType, support.ProblemContentType)
	}
	var problem support.Problem
	if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil {
		t.Fatalf("unmarshal body: %v (body=%s)", err, rec.Body.String())
	}
	if problem.Type != "urn:idmagic:error:workload_trust_bundle_name_required" {
		t.Errorf("type=%q, want urn:idmagic:error:workload_trust_bundle_name_required", problem.Type)
	}
}

//spec:covers REQ-WORKLOADIDENTITY-008: 取得元を一方に限り、両方を持つ登録を Problem Details の 422 で拒否する。
//verify:operation RegisterWorkloadTrustBundle: jwks_uri と jwks を両方持つ登録要求は 422 の workload_trust_bundle_jwks_source_conflict 本文を返す。
func TestRegisterTrustBundleRejectsBothJWKSSources(t *testing.T) {
	e := newWorkloadIdentityHandler(t)
	csrf, cookie := browserCSRF()

	payload, err := json.Marshal(map[string]any{
		"name":               "both-sources",
		"trust_domain":       "issuer.example",
		"issuer":             "https://issuer.example",
		"accepted_audiences": []string{"https://idmagic.example"},
		"jwks_uri":           "https://issuer.example/jwks",
		"jwks":               map[string]any{"keys": []any{}},
	})
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost,
		"/realms/default/api/admin/v1/workload-identity/trust-bundles", bytes.NewReader(payload))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", "http://idp.test")
	request.Header.Set("X-Csrf-Token", csrf)
	request.Header.Set("X-Demo-Sub", rows.ID("admin"))
	request.AddCookie(cookie)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, request)

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var problem support.Problem
	if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil {
		t.Fatalf("unmarshal body: %v (body=%s)", err, rec.Body.String())
	}
	if problem.Type != "urn:idmagic:error:workload_trust_bundle_jwks_source_conflict" {
		t.Errorf("type=%q, want urn:idmagic:error:workload_trust_bundle_jwks_source_conflict", problem.Type)
	}
}

//spec:covers REQ-WORKLOADIDENTITY-008: 名前または発行者が重複する信頼設定の登録は、Problem Details の 409 を返す。
func TestRegisterTrustBundleReportsUniquenessConflict(t *testing.T) {
	e := newWorkloadIdentityHandler(t)
	csrf, cookie := browserCSRF()
	payload, err := json.Marshal(map[string]any{
		"name": "prod-cluster", "trust_domain": "issuer.example", "issuer": "https://issuer.example",
		"accepted_audiences": []string{"https://idmagic.example"}, "jwks_uri": "https://issuer.example/jwks",
	})
	if err != nil {
		t.Fatal(err)
	}
	register := func() *httptest.ResponseRecorder {
		request := httptest.NewRequest(http.MethodPost, "/realms/default/api/admin/v1/workload-identity/trust-bundles", bytes.NewReader(payload))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Origin", "http://idp.test")
		request.Header.Set("X-Csrf-Token", csrf)
		request.Header.Set("X-Demo-Sub", rows.ID("admin"))
		request.AddCookie(cookie)
		response := httptest.NewRecorder()
		e.ServeHTTP(response, request)
		return response
	}
	if response := register(); response.Code != http.StatusCreated {
		t.Fatalf("first registration status=%d body=%s", response.Code, response.Body.String())
	}
	response := register()
	if response.Code != http.StatusConflict {
		t.Fatalf("duplicate registration status=%d body=%s, want 409", response.Code, response.Body.String())
	}
	var problem support.Problem
	if err := json.Unmarshal(response.Body.Bytes(), &problem); err != nil {
		t.Fatalf("unmarshal body: %v (body=%s)", err, response.Body.String())
	}
	if problem.Type != "urn:idmagic:error:workload_trust_bundle_name_conflict" {
		t.Fatalf("type=%q, want workload_trust_bundle_name_conflict", problem.Type)
	}
	listed := httptest.NewRequest(http.MethodGet, "/realms/default/api/admin/v1/workload-identity/trust-bundles", http.NoBody)
	listed.Header.Set("X-Demo-Sub", rows.ID("admin"))
	listing := httptest.NewRecorder()
	e.ServeHTTP(listing, listed)
	var view struct {
		TrustBundles []json.RawMessage `json:"trust_bundles"`
	}
	if listing.Code != http.StatusOK {
		t.Fatalf("list status=%d body=%s", listing.Code, listing.Body.String())
	}
	if err := json.Unmarshal(listing.Body.Bytes(), &view); err != nil {
		t.Fatal(err)
	}
	if len(view.TrustBundles) != 1 {
		t.Fatalf("trust bundles = %d, want the original one only", len(view.TrustBundles))
	}
}

// 拒否され、信頼設定は作成されない。拒否応答と、拒否が防いだ効果（一覧が空のまま）の双方を
// 固定する。
//
// 管理者なら受理される本文をそのまま送っているので、拒否の理由は本文の不備ではなく
// ロールだけに由来する。素通りすれば、テナントの利用者なら誰でも発行者を信頼設定へ足せる。
//
// 本文をそのまま送って拒否させ、信頼設定が 1 件も増えていないことを読み直す。
//
//spec:covers EX-WORKLOADIDENTITY-010-01: 認証済みだが `admin` ロールを持たない "alice" の登録要求は
//spec:covers REQ-WORKLOADIDENTITY-010: 信頼設定の登録は管理者に限られる。管理者なら受理される
func TestRegisterTrustBundleRejectsNonAdmin(t *testing.T) {
	e := newWorkloadIdentityHandler(t)
	csrf, cookie := browserCSRF()

	payload, err := json.Marshal(map[string]any{
		"name":               "prod-cluster",
		"trust_domain":       "issuer.example",
		"issuer":             "https://issuer.example",
		"accepted_audiences": []string{"https://idmagic.example"},
		"jwks_uri":           "https://issuer.example/jwks",
	})
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost,
		"/realms/default/api/admin/v1/workload-identity/trust-bundles", bytes.NewReader(payload))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", "http://idp.test")
	request.Header.Set("X-Csrf-Token", csrf)
	request.Header.Set("X-Demo-Sub", rows.ID("alice"))
	request.AddCookie(cookie)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, request)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status=%d body=%s, want 403", rec.Code, rec.Body.String())
	}

	listed := httptest.NewRequest(http.MethodGet,
		"/realms/default/api/admin/v1/workload-identity/trust-bundles", http.NoBody)
	listed.Header.Set("X-Demo-Sub", rows.ID("admin"))
	listing := httptest.NewRecorder()
	e.ServeHTTP(listing, listed)
	if listing.Code != http.StatusOK {
		t.Fatalf("list status=%d body=%s", listing.Code, listing.Body.String())
	}
	var view struct {
		TrustBundles []struct {
			ID string `json:"id"`
		} `json:"trust_bundles"`
	}
	if err := json.Unmarshal(listing.Body.Bytes(), &view); err != nil {
		t.Fatal(err)
	}
	if len(view.TrustBundles) != 0 {
		t.Fatalf("trust bundles = %#v, want the refused registration to have left none behind", view.TrustBundles)
	}
}

//spec:covers REQ-WORKLOADIDENTITY-008: 管理 API で保存した信頼設定の状態変更を、同じ公開読取経路で観測する。
func TestAdminWorkloadTrustBundleLifecycle(t *testing.T) {
	e := newWorkloadIdentityHandler(t)
	csrf, cookie := browserCSRF()
	adminRequest := func(method, path string, body []byte) *httptest.ResponseRecorder {
		t.Helper()
		request := httptest.NewRequest(method, path, bytes.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Origin", "http://idp.test")
		request.Header.Set("X-Csrf-Token", csrf)
		request.Header.Set("X-Demo-Sub", rows.ID("admin"))
		request.AddCookie(cookie)
		response := httptest.NewRecorder()
		e.ServeHTTP(response, request)
		return response
	}

	payload, err := json.Marshal(map[string]any{
		"name": "prod-cluster", "trust_domain": "issuer.example", "issuer": "https://issuer.example",
		"accepted_audiences": []string{"https://idmagic.example"}, "jwks_uri": "https://issuer.example/jwks",
	})
	if err != nil {
		t.Fatal(err)
	}
	created := adminRequest(http.MethodPost, "/realms/default/api/admin/v1/workload-identity/trust-bundles", payload)
	if created.Code != http.StatusCreated {
		t.Fatalf("create status=%d body=%s", created.Code, created.Body.String())
	}
	var bundle struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &bundle); err != nil {
		t.Fatal(err)
	}
	if bundle.ID == "" || bundle.Status != "enabled" {
		t.Fatalf("created bundle=%+v", bundle)
	}

	disabled := adminRequest(http.MethodPost, "/realms/default/api/admin/v1/workload-identity/trust-bundles/"+bundle.ID+"/disable", nil)
	if disabled.Code != http.StatusNoContent {
		t.Fatalf("disable status=%d body=%s", disabled.Code, disabled.Body.String())
	}
	get := httptest.NewRequest(http.MethodGet, "/realms/default/api/admin/v1/workload-identity/trust-bundles/"+bundle.ID, http.NoBody)
	get.Header.Set("X-Demo-Sub", rows.ID("admin"))
	got := httptest.NewRecorder()
	e.ServeHTTP(got, get)
	if got.Code != http.StatusOK {
		t.Fatalf("get status=%d body=%s", got.Code, got.Body.String())
	}
	if err := json.Unmarshal(got.Body.Bytes(), &bundle); err != nil {
		t.Fatal(err)
	}
	if bundle.Status != "disabled" {
		t.Fatalf("status=%q, want disabled", bundle.Status)
	}
}

// JWKS の再取得、関連付けの作成、無効化、再有効化、削除 — も "alice" には 1 つも通らない。
// 具体例が 9 つの操作を並べているので、観測も 9 つ要る。
//
// EX-WORKLOADIDENTITY-010-01 が登録だけを見ているので、登録の経路にだけ認可を付けた実装は
// そこでは緑になる。管理 API に操作を足すたびに認可の付け忘れが起きうるのはこちら側なので、
// 経路を列挙して全数を見る。
//
// 関連付けの操作には実在しない id を使う。認可が資源の解決より先に効くなら 403 が返り、
// あとに効くなら 404 が返るので、403 を要求すること自体が順序を固定している。
// 拒否が防いだ効果は、admin で読み直した信頼設定が登録直後のままであることで観測する。
//
//spec:covers EX-WORKLOADIDENTITY-010-02: 登録以外の管理操作 — 信頼設定の更新、無効化、再有効化、削除、
//verify:operation UpdateWorkloadTrustBundle: 非管理者の更新要求は 403 access_denied の本文を返し、元の設定を維持する。
//verify:operation DisableWorkloadTrustBundle: 非管理者の無効化要求は 403 access_denied の本文を返す。
//verify:operation EnableWorkloadTrustBundle: 非管理者の再有効化要求は 403 access_denied の本文を返す。
//verify:operation DeleteWorkloadTrustBundle: 非管理者の削除要求は 403 access_denied の本文を返す。
//verify:operation RefreshWorkloadTrustBundleJWKS: 非管理者の JWKS 再取得要求は 403 access_denied の本文を返す。
//verify:operation CreateAgentWorkloadBinding: 非管理者の関連付け作成要求は 403 access_denied の本文を返す。
//verify:operation DisableAgentWorkloadBinding: 非管理者の関連付け無効化要求は 403 access_denied の本文を返す。
//verify:operation EnableAgentWorkloadBinding: 非管理者の関連付け再有効化要求は 403 access_denied の本文を返す。
//verify:operation DeleteAgentWorkloadBinding: 非管理者の関連付け削除要求は 403 access_denied の本文を返す。
func TestWorkloadIdentityAdminOperationsRejectNonAdmin(t *testing.T) {
	e := newWorkloadIdentityHandler(t)
	csrf, cookie := browserCSRF()

	send := func(sub, method, path string, body []byte) *httptest.ResponseRecorder {
		t.Helper()
		var reader io.Reader = http.NoBody
		if body != nil {
			reader = bytes.NewReader(body)
		}
		request := httptest.NewRequest(method, path, reader)
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Origin", "http://idp.test")
		request.Header.Set("X-Csrf-Token", csrf)
		request.Header.Set("X-Demo-Sub", rows.ID(sub))
		request.AddCookie(cookie)
		response := httptest.NewRecorder()
		e.ServeHTTP(response, request)
		return response
	}

	registration, err := json.Marshal(map[string]any{
		"name": "prod-cluster", "trust_domain": "issuer.example", "issuer": "https://issuer.example",
		"accepted_audiences": []string{"https://idmagic.example"}, "jwks_uri": "https://issuer.example/jwks",
	})
	if err != nil {
		t.Fatal(err)
	}
	created := send("admin", http.MethodPost, "/realms/default/api/admin/v1/workload-identity/trust-bundles", registration)
	if created.Code != http.StatusCreated {
		t.Fatalf("create status=%d body=%s", created.Code, created.Body.String())
	}
	var beforeBundle struct {
		ID     string `json:"id"`
		Name   string `json:"name"`
		Status string `json:"status"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &beforeBundle); err != nil {
		t.Fatal(err)
	}

	bundles := "/realms/default/api/admin/v1/workload-identity/trust-bundles/" + beforeBundle.ID
	bindings := "/realms/default/api/admin/v1/workload-identity/bindings/binding-that-does-not-exist"
	rename, err := json.Marshal(map[string]any{"name": "renamed-by-alice"})
	if err != nil {
		t.Fatal(err)
	}
	create, err := json.Marshal(map[string]any{
		"subject_pattern": "spiffe://example.org/ns/prod/sa/*", "agent_id": rows.ID("agent-1"),
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, op := range []struct {
		name, method, path string
		body               []byte
	}{
		{"信頼設定の更新", http.MethodPatch, bundles, rename},
		{"信頼設定の無効化", http.MethodPost, bundles + "/disable", nil},
		{"信頼設定の再有効化", http.MethodPost, bundles + "/enable", nil},
		{"信頼設定の削除", http.MethodDelete, bundles, nil},
		{"JWKS の再取得", http.MethodPost, bundles + "/refresh", nil},
		{"関連付けの作成", http.MethodPost, bundles + "/bindings", create},
		{"関連付けの無効化", http.MethodPost, bindings + "/disable", nil},
		{"関連付けの再有効化", http.MethodPost, bindings + "/enable", nil},
		{"関連付けの削除", http.MethodDelete, bindings, nil},
	} {
		t.Run(op.name, func(t *testing.T) {
			refused := send("alice", op.method, op.path, op.body)
			if refused.Code != http.StatusForbidden {
				t.Fatalf("status=%d body=%s, want 403", refused.Code, refused.Body.String())
			}
			var problem support.Problem
			if err := json.Unmarshal(refused.Body.Bytes(), &problem); err != nil {
				t.Fatal(err)
			}
			if problem.Type != "urn:idmagic:error:access_denied" || problem.Status != http.StatusForbidden {
				t.Fatalf("problem=%+v, want 403 access_denied", problem)
			}
		})
	}

	// 拒否が防いだ効果: 9 つの要求のあとも、信頼設定は登録直後のままである。
	after := send("admin", http.MethodGet, bundles, nil)
	if after.Code != http.StatusOK {
		t.Fatalf("get status=%d body=%s", after.Code, after.Body.String())
	}
	var afterBundle struct {
		Name   string `json:"name"`
		Status string `json:"status"`
	}
	if err := json.Unmarshal(after.Body.Bytes(), &afterBundle); err != nil {
		t.Fatal(err)
	}
	if afterBundle.Name != beforeBundle.Name || afterBundle.Status != beforeBundle.Status {
		t.Fatalf("信頼設定が変わった: %+v -> %+v", beforeBundle, afterBundle)
	}
}

// https でない発行者は、入力の拒否として 422 で返し、信頼バンドルを保存しない。
func TestRegisterTrustBundleRejectsNonHTTPSIssuer(t *testing.T) {
	repo := &db_postgres.WorkloadTrustBundleRepository{Pool: rows.Isolated(t)}
	e := newWorkloadIdentityModuleHandler(t, workloadidentity.Module{TrustBundleRepo: repo})
	csrf, cookie := browserCSRF()
	for _, issuer := range []string{"a", "http://issuer.example"} {
		payload, err := json.Marshal(map[string]any{
			"name": "bad-issuer", "trust_domain": "issuer.example", "issuer": issuer,
			"accepted_audiences": []string{"https://idmagic.example"}, "jwks_uri": "https://issuer.example/jwks",
		})
		if err != nil {
			t.Fatal(err)
		}
		request := httptest.NewRequest(http.MethodPost,
			"/realms/default/api/admin/v1/workload-identity/trust-bundles", bytes.NewReader(payload))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Origin", "http://idp.test")
		request.Header.Set("X-Csrf-Token", csrf)
		request.Header.Set("X-Demo-Sub", rows.ID("admin"))
		request.AddCookie(cookie)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, request)

		var problem support.Problem
		if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil {
			t.Fatalf("unmarshal body: %v (body=%s)", err, rec.Body.String())
		}
		if rec.Code != http.StatusUnprocessableEntity || problem.Type != "urn:idmagic:error:workload_trust_bundle_invalid_issuer" {
			t.Fatalf("issuer=%q status=%d type=%q", issuer, rec.Code, problem.Type)
		}
		if bundles, err := repo.ListAll(t.Context(), tenancydomain.DefaultTenantID); err != nil || len(bundles) != 0 {
			t.Fatalf("bundles=%v err=%v", bundles, err)
		}
	}
}

//spec:covers REQ-WORKLOADIDENTITY-009: 不正な glob のパターンを 400 で拒否し、関連付けを作らない。
func TestWorkloadIdentityRefusesMalformedInput(t *testing.T) {
	e := newWorkloadIdentityHandler(t)
	csrf, cookie := browserCSRF()
	const bundles = "/realms/default/api/admin/v1/workload-identity/trust-bundles"
	send := func(method, path string, body map[string]any) (int, map[string]any) {
		t.Helper()
		payload, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		request := httptest.NewRequest(method, path, bytes.NewReader(payload))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Origin", "http://idp.test")
		request.Header.Set("X-Csrf-Token", csrf)
		request.Header.Set("X-Demo-Sub", rows.ID("admin"))
		request.AddCookie(cookie)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, request)
		var decoded map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &decoded)
		return rec.Code, decoded
	}
	bundle := map[string]any{
		"name": "prod", "trust_domain": " ", "issuer": "https://issuer.example",
		"accepted_audiences": []string{"https://idmagic.example"}, "jwks_uri": "https://issuer.example/jwks",
	}
	if code, body := send(http.MethodPost, bundles, bundle); code != http.StatusUnprocessableEntity ||
		body["type"] != "urn:idmagic:error:workload_trust_bundle_invalid_trust_domain" {
		t.Errorf("trust domain: status=%d body=%v", code, body)
	}
	bundle["trust_domain"] = "issuer.example"
	code, created := send(http.MethodPost, bundles, bundle)
	if code != http.StatusCreated {
		t.Fatalf("create status=%d body=%v", code, created)
	}
	bindings := bundles + "/" + created["id"].(string) + "/bindings"
	if code, body := send(http.MethodPost, bindings, map[string]any{"subject_pattern": "[", "agent_id": rows.ID("agent-1")}); code != http.StatusBadRequest ||
		body["type"] != "urn:idmagic:error:invalid_request" {
		t.Errorf("binding: status=%d body=%v", code, body)
	}
	if code, body := send(http.MethodGet, bindings, nil); code != http.StatusOK || len(body["bindings"].([]any)) != 0 {
		t.Errorf("bindings status=%d body=%v, want none", code, body)
	}
}
