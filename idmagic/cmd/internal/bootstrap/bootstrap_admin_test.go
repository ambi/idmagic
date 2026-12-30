package bootstrap

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	seedingdomain "github.com/ambi/idmagic/idmagic/seeding/domain"
	"github.com/ambi/idmagic/idmagic/shared/security/envelope_cleartext/cleartexttest"
	"github.com/ambi/idmagic/idmagic/shared/security/passwords_argon2id"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

const bootstrapAdminManifest = `schema_version: "1"
profile: bootstrap
resources:
  - kind: bootstrap_admin
    logical_key: initial-admin
    admin:
      id: 344d10cb-5faa-4254-9fc8-6fc3f969cc99
      username: initial-admin
    secrets:
      password: {provider: file, locator: initial-admin-password, version: v1}
`

//spec:covers EX-SEEDING-016-01: 本番の初回管理者
func TestProductionBootstrapCreatesAdminWithoutOverwriting(t *testing.T) {
	ctx := t.Context()
	db := pgtest.StartCrashable(t).Pool()
	settings := map[string]string{
		"DATABASE_URL": db.Config().ConnString(), "KEY_PROVIDER": "local",
		"ISSUER": "http://idp.test", "DATA_KEY_PROVIDER": "static", "DATA_MASTER_KEYSET_FILE": cleartexttest.KeysetFile(t),
	}
	loader := NewConfigLoader(func(key string) string { return settings[key] })
	config := LoadSharedConfig(loader)
	if err := loader.Err(); err != nil {
		t.Fatal(err)
	}
	deps, err := Assemble(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(deps.Close)
	if err := deps.Tenancy.EnsureDefault(ctx, deps.SigningKeys, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := writeSeedManifest(t, dir, "bootstrap.yaml", bootstrapAdminManifest)
	passwordPath := filepath.Join(dir, "initial-admin-password")
	password := "fixture-Long-93-access!"
	if err := os.WriteFile(passwordPath, []byte(password+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	req := seedingdomain.Request{
		Environment: seedingdomain.EnvironmentProduction, Profile: seedingdomain.ProfileBootstrap,
		Mode: seedingdomain.ModeDryRun, ManifestPath: path,
		FirstPartyRedirectURIs: []string{seedProductionRedirectURI},
	}
	plan, err := Seed(ctx, deps, req, dir)
	if err != nil {
		t.Fatal(err)
	}
	output, err := json.Marshal(plan)
	if err != nil || strings.Contains(string(output), password) || readSeedStoreState(t, deps).users != 0 {
		t.Fatal("プレビューで秘密の露出または利用者の作成が起きた")
	}
	req.Mode = seedingdomain.ModeApply
	tenant, err := deps.Tenancy.TenantRepo.FindByID(ctx, tenancydomain.DefaultTenantID)
	if err != nil || tenant == nil {
		t.Fatalf("デフォルトテナントを取得できなかった: %v", err)
	}
	minLength := len(password) + 1
	tenant.PasswordPolicyOverride = &tenancydomain.PasswordPolicyOverride{MinLength: &minLength}
	if err := testing_tenant.Put(ctx, deps.Tenancy.TenantRepo, tenant); err != nil {
		t.Fatal(err)
	}
	if _, err := Seed(ctx, deps, req, dir); err == nil || readSeedStoreState(t, deps).users != 0 {
		t.Fatal("テナントのパスワード方針が適用されなかった")
	}
	tenant.PasswordPolicyOverride = nil
	if err := testing_tenant.Put(ctx, deps.Tenancy.TenantRepo, tenant); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err := Seed(ctx, deps, req, dir); err != nil {
			t.Fatal(err)
		}
	}
	user, err := deps.IdManagement.UserRepo.FindByUsername(ctx, tenancydomain.DefaultTenantID, "initial-admin")
	if err != nil || user == nil || !slices.Equal(user.Roles, []string{"admin"}) || readSeedStoreState(t, deps).users != 1 {
		t.Fatalf("期待した管理者を取得できなかった: %v", err)
	}
	valid, err := passwords_argon2id.NewArgon2idPasswordHasher().Verify(password, user.PasswordHash)
	if err != nil || !valid {
		t.Fatal("ファイル由来のパスワードで検証できなかった")
	}
	if !strings.HasPrefix(user.PasswordHash, "$argon2id$v=19$m=19456,t=2,") {
		t.Fatal("初回管理者のパスワードを本番のコストで保存していない")
	}
	secondManifest := strings.NewReplacer(
		"344d10cb-5faa-4254-9fc8-6fc3f969cc99", "f74f346e-a713-4f22-bf69-f6ae4d6d53a5",
		"username: initial-admin", "username: second-admin",
	).Replace(bootstrapAdminManifest)
	secondRequest := req
	secondRequest.ManifestPath = writeSeedManifest(t, dir, "second.yaml", secondManifest)
	if _, err := Seed(ctx, deps, secondRequest, dir); err == nil || readSeedStoreState(t, deps).users != 1 {
		t.Fatal("初回管理者の経路で二人目が作られた")
	}
	if err := os.WriteFile(passwordPath, []byte("other-fixture-Long-96!"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Seed(ctx, deps, req, dir); err == nil {
		t.Fatal("既存のパスワードとの競合が拒否されなかった")
	}
	after, err := deps.IdManagement.UserRepo.FindByUsername(ctx, tenancydomain.DefaultTenantID, "initial-admin")
	if err != nil || after == nil || after.PasswordHash != user.PasswordHash {
		t.Fatal("競合後にパスワードが変わった")
	}
}

//spec:covers REQ-SEEDING-016: 初回管理者のパスワードをファイル以外から読まない。
func TestBootstrapAdminRejectsEnvironmentPassword(t *testing.T) {
	deps := newSeedRefusalDeps(t)
	t.Cleanup(deps.Close)
	dir := t.TempDir()
	path := writeSeedManifest(t, dir, "bootstrap.yaml", strings.Replace(bootstrapAdminManifest, "provider: file", "provider: env", 1))
	req := seedingdomain.Request{
		Environment: seedingdomain.EnvironmentProduction, Profile: seedingdomain.ProfileBootstrap,
		Mode: seedingdomain.ModeApply, ManifestPath: path, FirstPartyRedirectURIs: []string{seedProductionRedirectURI},
	}
	_, err := Seed(t.Context(), deps, req, dir)
	assertRefusedBeforeSecretsAndWrites(t, deps, err, "bootstrap_admin requires a file password reference")
}
