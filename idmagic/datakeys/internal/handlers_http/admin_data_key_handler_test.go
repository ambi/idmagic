package handlers_http_test

// SCL scenario "systemAdminがテナント横断でDEK健全性を一覧する"
// (docs/modules/data-keys/) を /api/admin/v1/data-keys/health 経由で検証する。

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	"github.com/ambi/idmagic/idmagic/idmanagement"

	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	"github.com/ambi/idmagic/idmagic/datakeys"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	"github.com/ambi/idmagic/idmagic/shared/security/envelope_cleartext/cleartexttest"
	"github.com/ambi/idmagic/idmagic/shared/security/envelope_crypto"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"

	"github.com/labstack/echo/v5"
)

// newDataKeyAdminServer bootstraps a DataEncryptionKey for the
// newSingleTenantRepo() tenant ("acme") so ListTenantDataKeyHealth's
// TenantRepo.FindAll has something to report.
func newDataKeyAdminServer(t *testing.T, actor *userdomain.User) *echo.Echo {
	t.Helper()
	userRepo := idmanagement.NewPostgresModule(rows.Isolated(t)).UserRepo
	if actor != nil {
		_ = testing_put.User(context.Background(), userRepo, actor)
	}
	resolver := &fakeAuthnResolver{}
	if actor != nil {
		resolver.ctx = &authdomain.AuthenticationContext{UserID: actor.ID, AuthTime: time.Now().Unix(), AMR: []string{"pwd", "otp"}}
	}

	master, err := cleartexttest.NewMasterKeyProvider()
	if err != nil {
		t.Fatal(err)
	}
	crypto := envelope_crypto.NewTinkEnvelopeCrypto(master)
	module, err := datakeys.NewPostgresModule(t.Context(), rows.Isolated(t), crypto)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := module.BootstrapTenantDataKey(context.Background(), acmeID, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}

	return newDataKeyServer(dataKeyServer{
		Module: module, TenantRepo: newSingleTenantRepo(), UserRepo: userRepo, AuthnResolver: resolver,
	})
}

func TestAdminDataKeysHealthListsBootstrappedTenants(t *testing.T) {
	sysAdmin := keyAdminUser("user_sys", tenancydomain.DefaultTenantID, []string{"system_admin"})
	e := newDataKeyAdminServer(t, sysAdmin)
	rec := getAdminKeys(e, "/realms/default/api/admin/v1/data-keys/health")
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var body struct {
		Tenants []struct {
			TenantID          string `json:"tenant_id"`
			ActiveVersion     int    `json:"active_version"`
			Provider          string `json:"provider"`
			ProviderReachable bool   `json:"provider_reachable"`
		} `json:"tenants"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Tenants) != 1 {
		t.Fatalf("expected 1 tenant reported, got %+v", body.Tenants)
	}
	got := body.Tenants[0]
	if got.TenantID != acmeID || got.ActiveVersion != 1 || got.Provider != "static" || !got.ProviderReachable {
		t.Fatalf("unexpected health entry: %+v", got)
	}
}

func TestAdminDataKeysHealthRejectsPlainAdmin(t *testing.T) {
	admin := keyAdminUser("user_admin", tenancydomain.DefaultTenantID, []string{"admin"})
	e := newDataKeyAdminServer(t, admin)
	rec := getAdminKeys(e, "/realms/default/api/admin/v1/data-keys/health")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}
