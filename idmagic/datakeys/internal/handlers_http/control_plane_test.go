package handlers_http_test

// 制御面主体による DEK の健全性の一覧、ローテーション、無効化を、DataKeys の経路だけで観測する。

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	"github.com/labstack/echo/v5"

	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	"github.com/ambi/idmagic/idmagic/datakeys"
	"github.com/ambi/idmagic/idmagic/idmanagement"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	"github.com/ambi/idmagic/idmagic/jobs"
	jobsdomain "github.com/ambi/idmagic/idmagic/jobs/domain"
	jobsports "github.com/ambi/idmagic/idmagic/jobs/ports"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	"github.com/ambi/idmagic/idmagic/shared/security/envelope_cleartext/cleartexttest"
	"github.com/ambi/idmagic/idmagic/shared/security/envelope_crypto"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/tenancy"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

// observedTenantRepository は、全テナントの収集が始まったかを FindAll の回数で観測する。
type observedTenantRepository struct {
	tenantports.TenantRepository
	findAllCalls atomic.Int32
}

func (r *observedTenantRepository) FindAll(ctx context.Context) ([]*tenancydomain.Tenant, error) {
	r.findAllCalls.Add(1)
	return r.TenantRepository.FindAll(ctx)
}

// dataKeyMigrator は再暗号化の投入先を観測するための登録である。投入そのものは本番の Enqueuer を通す。
type dataKeyMigrator struct{}

func (dataKeyMigrator) ReencryptBatch(context.Context, string, int, int, []int32) (int, error) {
	return 0, nil
}

func (dataKeyMigrator) PendingCount(context.Context, string, int) (int, error) { return 0, nil }

type controlPlaneServer struct {
	e        *echo.Echo
	tenants  *observedTenantRepository
	jobs     jobsports.JobRepository
	dataKeys datakeys.Module
	events   *[]spec.DomainEvent
}

func newControlPlaneServer(t *testing.T, actor *userdomain.User) *controlPlaneServer {
	t.Helper()
	now := time.Date(2026, 9, 3, 0, 0, 0, 0, time.UTC)
	tenancyModule := tenancy.NewPostgresModule(rows.Isolated(t))
	tenants := &observedTenantRepository{TenantRepository: tenancyModule.TenantRepo}
	for _, tenant := range []*tenancydomain.Tenant{
		{ID: tenancydomain.DefaultTenantID, Realm: tenancydomain.DefaultRealm, DisplayName: "Default", Status: tenancydomain.TenantStatusActive, CreatedAt: now, UpdatedAt: now},
		{ID: acmeID, Realm: "acme", DisplayName: "Acme", Status: tenancydomain.TenantStatusActive, CreatedAt: now, UpdatedAt: now},
	} {
		if err := testing_tenant.Put(t.Context(), tenants, tenant); err != nil {
			t.Fatal(err)
		}
	}
	users := idmanagement.NewPostgresModule(rows.Isolated(t)).UserRepo
	if err := testing_put.User(t.Context(), users, actor); err != nil {
		t.Fatal(err)
	}

	masterKey, err := cleartexttest.NewMasterKeyProvider()
	if err != nil {
		t.Fatal(err)
	}
	// DEK は 2 テナントに置き、acme だけ回転させる。健全性一覧がテナントごとのバージョンを
	// 取り違えずに返すかを、バージョンの違いで判定できるようにするためである。
	module, err := datakeys.NewPostgresModule(t.Context(), rows.Isolated(t), envelope_crypto.NewTinkEnvelopeCrypto(masterKey))
	if err != nil {
		t.Fatal(err)
	}
	for _, tenantID := range []string{tenancydomain.DefaultTenantID, acmeID} {
		if _, err := module.BootstrapTenantDataKey(t.Context(), tenantID, now); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := module.RotateTenantDataKey(t.Context(), acmeID, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	module.Migrators.Register("fixture", dataKeyMigrator{})

	events := &[]spec.DomainEvent{}
	emit := func(event spec.DomainEvent) { *events = append(*events, event) }
	jobStore := jobs.NewPostgresModule(rows.Isolated(t)).Repo
	return &controlPlaneServer{
		e: newDataKeyServer(dataKeyServer{
			Module: module, TenantRepo: tenants, UserRepo: users, Emit: emit,
			Jobs: jobs.NewEnqueuer(jobStore, tenancyModule.QuotaRepo, emit),
			AuthnResolver: &fakeAuthnResolver{ctx: &authdomain.AuthenticationContext{
				UserID: actor.ID, AuthTime: time.Now().Unix(), AMR: []string{"pwd", "otp"},
			}},
		}),
		tenants: tenants, jobs: jobStore, dataKeys: module, events: events,
	}
}

func newControlPlaneOperatorServer(t *testing.T) *controlPlaneServer {
	t.Helper()
	return newControlPlaneServer(t, keyAdminUser("control-operator", tenancydomain.DefaultTenantID, []string{"system_admin"}))
}

// post はブラウザー経路の変更操作を、double-submit の CSRF トークンと Origin を揃えて送る。
func (s *controlPlaneServer) post(path string) *httptest.ResponseRecorder {
	const token = "data-keys-csrf-token"
	request := httptest.NewRequest(http.MethodPost, path, http.NoBody)
	request.Header.Set("Origin", "http://idp.test")
	request.Header.Set(support.CSRFHeader, token)
	request.AddCookie(&http.Cookie{Name: support.CSRFCookie, Value: token})
	recorder := httptest.NewRecorder()
	s.e.ServeHTTP(recorder, request)
	return recorder
}

func (s *controlPlaneServer) activeVersion(t *testing.T, tenantID string) int {
	t.Helper()
	key, err := s.dataKeys.Repository.FindActive(t.Context(), tenantID)
	if err != nil {
		t.Fatal(err)
	}
	return key.Version
}

// lastEvent は、最後に発行された eventType のイベントのペイロードを返す。なければ nil を返す。
func (s *controlPlaneServer) lastEvent(t *testing.T, eventType string) map[string]any {
	t.Helper()
	var payload map[string]any
	for _, event := range *s.events {
		if event.EventType() != eventType {
			continue
		}
		raw, err := json.Marshal(event)
		if err != nil {
			t.Fatal(err)
		}
		payload = nil
		if err := json.Unmarshal(raw, &payload); err != nil {
			t.Fatal(err)
		}
	}
	return payload
}

func (s *controlPlaneServer) assertHealthRefused(t *testing.T, path string) {
	t.Helper()
	rec := getAdminKeys(s.e, path)
	if rec.Code != http.StatusForbidden {
		t.Errorf("status = %d, want %d; body = %s", rec.Code, http.StatusForbidden, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "access_denied") {
		t.Errorf("refusal body is not access_denied: %s", rec.Body.String())
	}
	for _, leaked := range []string{"tenant_id", "provider_reachable", "active_version", "acme", "default"} {
		if strings.Contains(rec.Body.String(), leaked) {
			t.Errorf("refusal body contains cross-tenant health data %q: %s", leaked, rec.Body.String())
		}
	}
	if calls := s.tenants.findAllCalls.Load(); calls != 0 {
		t.Errorf("TenantRepository.FindAll calls = %d, want 0", calls)
	}
}

//spec:covers REQ-DATAKEYS-006, EX-DATAKEYS-006-03: 制御面テナント外の system_admin は 403 access_denied で拒否され、本文に他テナントの識別子も DEK の状態も無く、横断収集の FindAll も呼ばれない。
func TestControlPlaneDataKeyHealthRejectsSystemAdminOutsideControlPlaneTenant(t *testing.T) {
	t.Parallel()
	srv := newControlPlaneServer(t, keyAdminUser("acme-operator", acmeID, []string{"system_admin"}))
	srv.assertHealthRefused(t, "/realms/acme/api/admin/v1/data-keys/health")
}

//spec:covers EX-DATAKEYS-006-02: 制御面テナントに所属していても system_admin を持たない主体は 403 access_denied で拒否され、本文に DEK の状態が無く、横断収集の FindAll も呼ばれない。
func TestControlPlaneDataKeyHealthRejectsControlPlaneMemberWithoutSystemAdmin(t *testing.T) {
	t.Parallel()
	srv := newControlPlaneServer(t, keyAdminUser("control-admin", tenancydomain.DefaultTenantID, []string{"admin"}))
	srv.assertHealthRefused(t, "/realms/default/api/admin/v1/data-keys/health")
}

//spec:covers EX-DATAKEYS-006-01: 制御面テナントの system_admin には、DEK を持つ各テナントの active_version、status、プロバイダーへの到達性が返り、wrapped_dek と master_key_id は応答のどこにも現れない。
func TestControlPlaneDataKeyHealthListsEveryTenantWithoutKeyMaterial(t *testing.T) {
	t.Parallel()
	srv := newControlPlaneOperatorServer(t)
	rec := getAdminKeys(srv.e, "/realms/default/api/admin/v1/data-keys/health")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Tenants []map[string]any `json:"tenants"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}

	wantActiveVersion := map[string]float64{tenancydomain.DefaultTenantID: 1, acmeID: 2}
	disclosed := map[string]bool{"tenant_id": true, "active_version": true, "status": true, "provider": true, "provider_reachable": true, "rotated_at": true}
	seen := map[string]bool{}
	for _, entry := range body.Tenants {
		tenantID, _ := entry["tenant_id"].(string)
		seen[tenantID] = true
		if entry["active_version"] != wantActiveVersion[tenantID] || entry["status"] != "active" || entry["provider_reachable"] != true {
			t.Errorf("tenant %q health = %v, want active_version %v, status active, provider reachable", tenantID, entry, wantActiveVersion[tenantID])
		}
		for field := range entry {
			if !disclosed[field] {
				t.Errorf("tenant %q health discloses %q: %v", tenantID, field, entry)
			}
		}
	}
	for tenantID := range wantActiveVersion {
		if !seen[tenantID] {
			t.Errorf("health omits tenant %q: %s", tenantID, rec.Body.String())
		}
	}

	// 項目名に出なくても、鍵素材の値が他の項目へ紛れ込めば漏洩である。保存値そのものを本文から探す。
	for tenantID := range wantActiveVersion {
		keys, err := srv.dataKeys.Repository.ListAll(t.Context(), tenantID)
		if err != nil {
			t.Fatal(err)
		}
		for _, key := range keys {
			for _, material := range []string{base64.StdEncoding.EncodeToString(key.WrappedDEK), key.MasterKeyID} {
				if strings.Contains(rec.Body.String(), material) {
					t.Errorf("health body carries key material of tenant %q version %d", tenantID, key.Version)
				}
			}
		}
	}
}

//spec:covers REQ-DATAKEYS-008, REQ-DATAKEYS-002: 制御面主体の要求で、パスが指すテナントだけがローテーションされ、応答に鍵素材がなく、操作者付きのイベントと再暗号化のジョブが残る。
//verify:operation RotateTenantDataKey: 200 の本文の tenant_id、active_version、previous_version と、保存後の active のバージョンを照合する。
func TestControlPlaneRotatesTenantDataKeyWithAuditAndReencryption(t *testing.T) {
	t.Parallel()
	srv := newControlPlaneOperatorServer(t)

	rec := srv.post("/realms/default/api/admin/v1/tenants/" + acmeID + "/data-key/rotate")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"tenant_id": acmeID, "active_version": float64(3), "previous_version": float64(2)}
	if !maps.Equal(body, want) {
		t.Fatalf("body = %v, want %v", body, want)
	}
	if got := srv.activeVersion(t, acmeID); got != 3 {
		t.Fatalf("acme active version = %d, want 3", got)
	}
	if got := srv.activeVersion(t, tenancydomain.DefaultTenantID); got != 1 {
		t.Fatalf("requesting tenant was rotated: active version = %d, want 1", got)
	}
	queued, err := srv.jobs.ListByTenantAndKinds(t.Context(), acmeID, []jobsdomain.JobKind{jobsdomain.KindDataKeyReencryption}, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(queued) != 1 {
		t.Fatalf("acme reencryption jobs = %d, want 1", len(queued))
	}
	rotated := srv.lastEvent(t, "DataEncryptionKeyRotated")
	if rotated["actorUserId"] != rows.ID("control-operator") || rotated["tenantId"] != acmeID || rotated["newVersion"] != float64(3) {
		t.Fatalf("DataEncryptionKeyRotated payload = %v", rotated)
	}
}

//spec:covers REQ-DATAKEYS-008, REQ-DATAKEYS-009: テナントの system_admin は、自テナントを指しても 403 access_denied で拒否され、バージョンは変わらない。
func TestControlPlaneDataKeyActionsRefuseActorOutsideControlPlane(t *testing.T) {
	t.Parallel()
	srv := newControlPlaneServer(t, keyAdminUser("acme-operator", acmeID, []string{"system_admin", "admin"}))

	for _, path := range []string{
		"/realms/acme/api/admin/v1/tenants/" + acmeID + "/data-key/rotate",
		"/realms/acme/api/admin/v1/tenants/" + acmeID + "/data-key/versions/1/disable",
	} {
		rec := srv.post(path)
		if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "access_denied") {
			t.Errorf("%s: status = %d, body = %s", path, rec.Code, rec.Body.String())
		}
	}
	if got := srv.activeVersion(t, acmeID); got != 2 {
		t.Fatalf("active version = %d, want 2", got)
	}
	retired, err := srv.dataKeys.Repository.FindByVersion(t.Context(), acmeID, 1)
	if err != nil {
		t.Fatal(err)
	}
	if retired.Status != "retiring" {
		t.Fatalf("version 1 status = %q, want retiring", retired.Status)
	}
}

//spec:covers REQ-DATAKEYS-008, REQ-DATAKEYS-009: ブラウザーからの要求であることを証明できない操作は、DEK を変えずに拒否される。
func TestControlPlaneDataKeyActionsRefuseWithoutBrowserProof(t *testing.T) {
	t.Parallel()
	srv := newControlPlaneOperatorServer(t)

	for _, path := range []string{
		"/realms/default/api/admin/v1/tenants/" + acmeID + "/data-key/rotate",
		"/realms/default/api/admin/v1/tenants/" + acmeID + "/data-key/versions/1/disable",
	} {
		rec := httptest.NewRecorder()
		srv.e.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, http.NoBody))
		if rec.Code != http.StatusForbidden {
			t.Errorf("%s: status = %d, want 403; body = %s", path, rec.Code, rec.Body.String())
		}
	}
	if got := srv.activeVersion(t, acmeID); got != 2 {
		t.Fatalf("active version = %d, want 2", got)
	}
}

//spec:covers REQ-DATAKEYS-009, REQ-DATAKEYS-003, REQ-DATAKEYS-004: retiring のバージョンは 204 で disabled になり、保持した DEK も捨てられて復号が拒否される。active のバージョンの無効化は 400 で状態を変えない。
//verify:operation DisableTenantDataKey: 204 と保存後の復号の拒否、active の指定への 400 invalid_request を照合する。
func TestControlPlaneDisablesRetiringDataKeyAndRefusesActive(t *testing.T) {
	t.Parallel()
	srv := newControlPlaneOperatorServer(t)
	cipher := srv.dataKeys.FieldCipher()
	ctx := t.Context()
	version, ciphertext, err := cipher.Encrypt(ctx, acmeID, "ctx", "table", "record", "field", "secret")
	if err != nil {
		t.Fatal(err)
	}
	if rec := srv.post("/realms/default/api/admin/v1/tenants/" + acmeID + "/data-key/rotate"); rec.Code != http.StatusOK {
		t.Fatalf("rotate status = %d, body = %s", rec.Code, rec.Body.String())
	}
	// 復号して DEK を保持させる。保持を捨てなければ、無効化の後も復号できてしまう。
	if _, err := cipher.Decrypt(ctx, acmeID, "ctx", "table", "record", "field", version, ciphertext); err != nil {
		t.Fatalf("decrypt under retiring version: %v", err)
	}

	active := srv.activeVersion(t, acmeID)
	refused := srv.post(fmt.Sprintf("/realms/default/api/admin/v1/tenants/"+acmeID+"/data-key/versions/%d/disable", active))
	if refused.Code != http.StatusBadRequest || !strings.Contains(refused.Body.String(), "invalid_request") {
		t.Fatalf("disable active: status = %d, body = %s", refused.Code, refused.Body.String())
	}
	if got := srv.activeVersion(t, acmeID); got != active {
		t.Fatalf("refused disable changed active version to %d", got)
	}

	rec := srv.post(fmt.Sprintf("/realms/default/api/admin/v1/tenants/"+acmeID+"/data-key/versions/%d/disable", version))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("disable status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if _, err := cipher.Decrypt(ctx, acmeID, "ctx", "table", "record", "field", version, ciphertext); !errors.Is(err, envelope_crypto.ErrDataKeyUnavailable) {
		t.Fatalf("decrypt after disable error = %v, want ErrDataKeyUnavailable", err)
	}
	if disabled := srv.lastEvent(t, "DataEncryptionKeyDisabled"); disabled["actorUserId"] != rows.ID("control-operator") {
		t.Fatalf("DataEncryptionKeyDisabled payload = %v", disabled)
	}
}

//spec:covers REQ-DATAKEYS-008, REQ-DATAKEYS-009: 存在しないテナントとバージョンは 404、DEK を持たないテナントは 400 で、DEK を作らない。
//verify:operation RotateTenantDataKey: 存在しないテナントへの 404 tenant_not_found と、DEK のないテナントへの 400 invalid_request の本文を照合する。
//verify:operation DisableTenantDataKey: 存在しないテナントとバージョンへの 404 と、不正なバージョンへの 400 の本文を照合する。
func TestControlPlaneDataKeyActionsMapMissingTargets(t *testing.T) {
	t.Parallel()
	srv := newControlPlaneOperatorServer(t)
	if err := testing_tenant.Put(t.Context(), srv.tenants, &tenancydomain.Tenant{
		ID: rows.ID("empty"), Realm: "empty", UpdatedAt: time.Now().UTC(), DisplayName: "Empty", Status: tenancydomain.TenantStatusActive, CreatedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		path   string
		status int
		code   string
	}{
		{"/realms/default/api/admin/v1/tenants/missing/data-key/rotate", http.StatusNotFound, "tenant_not_found"},
		{"/realms/default/api/admin/v1/tenants/missing/data-key/versions/1/disable", http.StatusNotFound, "tenant_not_found"},
		{"/realms/default/api/admin/v1/tenants/" + acmeID + "/data-key/versions/99/disable", http.StatusNotFound, "data_key_version_not_found"},
		{"/realms/default/api/admin/v1/tenants/" + acmeID + "/data-key/versions/nope/disable", http.StatusBadRequest, "invalid_request"},
		{"/realms/default/api/admin/v1/tenants/" + rows.ID("empty") + "/data-key/rotate", http.StatusBadRequest, "invalid_request"},
	} {
		rec := srv.post(tc.path)
		if rec.Code != tc.status || !strings.Contains(rec.Body.String(), tc.code) {
			t.Errorf("%s: status = %d, body = %s; want %d %s", tc.path, rec.Code, rec.Body.String(), tc.status, tc.code)
		}
	}
	if _, err := srv.dataKeys.Repository.FindActive(t.Context(), rows.ID("empty")); err == nil {
		t.Fatal("rotate created a DEK for a tenant without one")
	}
}
