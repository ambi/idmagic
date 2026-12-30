package bootstrap

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	appdomain "github.com/ambi/idmagic/idmagic/application/domain"
	seedingdomain "github.com/ambi/idmagic/idmagic/seeding/domain"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	"github.com/goccy/go-yaml"
)

// configurationManifestYAML は運用者が手で書いた構成マニフェストである。書き出しの期待値はこの内容から独立に決まる。
const configurationManifestYAML = `schema_version: "1"
profile: configuration
resources:
  - kind: application
    logical_key: application:00000000-0000-4000-a000-000000000001
    application:
      id: 00000000-0000-4000-a000-000000000001
      name: Partner Portal
      kind: federated
      launch_url: https://portal.partner.example/
      oidc:
        client_id: 00000000-0000-4000-a000-000000000101
        client_name: Partner Portal
        client_type: confidential
        redirect_uris: [https://portal.partner.example/callback, https://portal.partner.example/alt]
        post_logout_redirect_uris: [https://portal.partner.example/signed-out]
        grant_types: [authorization_code, refresh_token]
        response_types: [code]
        token_endpoint_auth_method: client_secret_basic
        scope: openid profile email
        id_token_signed_response_alg: PS256
        require_pushed_authorization_requests: true
        require_pkce: true
        dpop_bound_access_tokens: false
        fapi_profile: none
        backchannel_logout_uri: https://portal.partner.example/backchannel
        backchannel_logout_session_required: true
        frontchannel_logout_session_required: false
    secrets:
      client_secret: {provider: file, locator: clients/00000000-0000-4000-a000-000000000101, version: v1}
  - kind: application
    logical_key: application:00000000-0000-4000-a000-000000000002
    application:
      id: 00000000-0000-4000-a000-000000000002
      name: Expense SAML
      kind: federated
      saml:
        entity_id: urn:partner:expense
        idp_profile_id: default
        display_name: Expense SAML
        acs_urls: [https://expense.partner.example/saml/acs]
        slo_url: https://expense.partner.example/saml/slo
        audience: urn:partner:expense:audience
        claim_policy:
          name_id: {format: "urn:oasis:names:tc:SAML:2.0:nameid-format:persistent", source_attribute: user_id}
          rules:
            - {claim_type: "http://schemas.xmlsoap.org/ws/2005/05/identity/claims/emailaddress", source: user_attribute, source_key: email, required: true}
        sign_assertion: true
        sign_response: true
        want_authn_requests_signed: false
  - kind: application
    logical_key: application:00000000-0000-4000-a000-000000000003
    application:
      id: 00000000-0000-4000-a000-000000000003
      name: Intranet WS-Fed
      kind: federated
      wsfed:
        wtrealm: urn:partner:intranet
        display_name: Intranet WS-Fed
        reply_urls: [https://intranet.partner.example/wsfed]
        token_type: urn:oasis:names:tc:SAML:2.0:assertion
        claim_policy:
          name_id: {format: "urn:oasis:names:tc:SAML:2.0:nameid-format:persistent", source_attribute: user_id}
          rules:
            - {claim_type: "http://schemas.xmlsoap.org/claims/UPN", source: user_attribute, source_key: preferred_username, required: true}
  - kind: application
    logical_key: application:00000000-0000-4000-a000-000000000004
    application:
      id: 00000000-0000-4000-a000-000000000004
      name: Handbook & Policies
      kind: weblink
      launch_url: https://handbook.partner.example/
`

const (
	configurationClientID = "00000000-0000-4000-a000-000000000101"
	configurationRealm    = "acme"
)

// configurationEnvironment は一つの DB を持つ環境である。
type configurationEnvironment struct {
	deps       *Dependencies
	dir        string
	secretRoot string
}

func newConfigurationEnvironment(t *testing.T, clientSecret string, tenants map[string]string) configurationEnvironment {
	t.Helper()
	deps, err := assembleForTest(t)
	if err != nil {
		t.Fatalf("assembleForTest: %v", err)
	}
	for realm, id := range tenants {
		if err := testing_tenant.Put(t.Context(), deps.Tenancy.TenantRepo, &tenancydomain.Tenant{ID: id, Realm: realm, DisplayName: realm, Status: tenancydomain.TenantStatusActive, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}); err != nil {
			t.Fatal(err)
		}
	}
	env := configurationEnvironment{deps: deps, dir: t.TempDir(), secretRoot: t.TempDir()}
	env.writeClientSecret(t, clientSecret)
	return env
}

func (e configurationEnvironment) writeClientSecret(t *testing.T, secret string) {
	t.Helper()
	path := filepath.Join(e.secretRoot, "clients", configurationClientID)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(secret+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func (e configurationEnvironment) seed(t *testing.T, realm string, manifest []byte, mode seedingdomain.Mode) (seedingdomain.Plan, error) {
	t.Helper()
	path := filepath.Join(e.dir, "configuration.yaml")
	if err := os.WriteFile(path, manifest, 0o600); err != nil {
		t.Fatal(err)
	}
	return Seed(t.Context(), e.deps, seedingdomain.Request{
		Environment: seedingdomain.EnvironmentStaging, Profile: seedingdomain.ProfileConfiguration, Mode: mode,
		ManifestPath: path, TenantRealm: realm,
	}, e.secretRoot)
}

func (e configurationEnvironment) export(t *testing.T) ([]byte, seedingdomain.ExportReport) {
	t.Helper()
	manifest, report, err := ExportConfiguration(t.Context(), e.deps, configurationRealm)
	if err != nil {
		t.Fatalf("ExportConfiguration: %v", err)
	}
	return manifest, report
}

func decodeManifest(t *testing.T, data []byte) seedingdomain.Manifest {
	t.Helper()
	var manifest seedingdomain.Manifest
	if err := yaml.UnmarshalWithOptions(data, &manifest, yaml.Strict()); err != nil {
		t.Fatalf("decode manifest: %v\n%s", err, data)
	}
	return manifest
}

func (e configurationEnvironment) tenantState(t *testing.T, tenantID string) (applications, clients int) {
	t.Helper()
	apps, err := e.deps.Application.Repo.ListAll(t.Context(), tenantID)
	if err != nil {
		t.Fatal(err)
	}
	all, err := e.deps.OAuth2.ClientRepo.FindAll(t.Context(), tenantID)
	if err != nil {
		t.Fatal(err)
	}
	return len(apps), len(all)
}

func (e configurationEnvironment) clientAccepts(t *testing.T, tenantID, secret string) bool {
	t.Helper()
	ctx := context.Background()
	client, err := e.deps.OAuth2.ClientRepo.FindByID(ctx, tenantID, configurationClientID)
	if err != nil || client == nil {
		t.Fatalf("client = %v, %v", client, err)
	}
	credentials, err := e.deps.OAuth2.ClientRepo.ListClientSecretCredentials(ctx, configurationClientID)
	if err != nil {
		t.Fatal(err)
	}
	return client.AcceptsClientSecret(credentials, secret, time.Now().UTC())
}

//spec:covers REQ-SEEDING-011: 書き込み先は realm で指定したテナントであり、環境ごとに異なるテナントの ID へ解決する。
//spec:covers REQ-SEEDING-012: 連携先と、それに関連付けた Application を作り、再適用は noop にする。
//spec:covers REQ-SEEDING-014: 書き出しは適用した構成と同じマニフェストを作り、別の環境で往復しても変わらない。
func TestConfigurationManifestRoundTripsAcrossEnvironments(t *testing.T) {
	const tenantA, tenantB = "10000000-0000-4000-8000-00000000000a", "20000000-0000-4000-8000-00000000000b"
	staging := newConfigurationEnvironment(t, "staging-secret", map[string]string{configurationRealm: tenantA})
	production := newConfigurationEnvironment(t, "production-secret", map[string]string{configurationRealm: tenantB})

	if _, err := staging.seed(t, configurationRealm, []byte(configurationManifestYAML), seedingdomain.ModeApply); err != nil {
		t.Fatalf("apply to staging: %v", err)
	}
	exported, report := staging.export(t)
	if report.Applications != 4 || len(report.Omissions) != 0 {
		t.Fatalf("staging export report = %+v, want 4 applications and no omissions", report)
	}
	want := decodeManifest(t, []byte(configurationManifestYAML))
	want.Source = &seedingdomain.ConfigurationSource{TenantID: tenantA, Realm: configurationRealm}
	if got := decodeManifest(t, exported); !reflect.DeepEqual(got, want) {
		t.Fatalf("staging export differs from the applied manifest:\n%s", exported)
	}
	again, _ := staging.export(t)
	if !bytes.Equal(again, exported) {
		t.Fatalf("two exports of the same configuration differ:\n%s\n---\n%s", exported, again)
	}

	if _, err := production.seed(t, configurationRealm, exported, seedingdomain.ModeApply); err != nil {
		t.Fatalf("apply the staging export to production: %v", err)
	}
	if applications, clients := production.tenantState(t, tenancydomain.DefaultTenantID); applications != 0 || clients != 0 {
		t.Fatalf("default tenant received %d applications and %d clients", applications, clients)
	}
	app, err := production.deps.Application.Repo.FindByProtocol(t.Context(), tenantB, appdomain.ApplicationProtocolOIDC, configurationClientID)
	if err != nil || app == nil || app.ID != "00000000-0000-4000-a000-000000000001" {
		t.Fatalf("production application bound to the client = %+v, %v", app, err)
	}
	if !production.clientAccepts(t, tenantB, "production-secret") || production.clientAccepts(t, tenantB, "staging-secret") {
		t.Fatal("production client does not authenticate with the production secret only")
	}
	plan, err := production.seed(t, configurationRealm, exported, seedingdomain.ModeApply)
	if err != nil || plan.Count(seedingdomain.OperationNoop) != len(plan.Operations) || len(plan.Operations) != 7 {
		t.Fatalf("re-apply plan = %+v, %v; want 7 noop operations", plan, err)
	}

	reexported, _ := production.export(t)
	got, wantAgain := decodeManifest(t, reexported), decodeManifest(t, exported)
	if got.Source.TenantID != tenantB {
		t.Fatalf("production export source = %+v, want tenant %s", got.Source, tenantB)
	}
	got.Source, wantAgain.Source = nil, nil
	if !reflect.DeepEqual(got, wantAgain) {
		t.Fatalf("production export differs from the staging export:\n%s\n---\n%s", exported, reexported)
	}
}

//spec:covers REQ-SEEDING-013: 書き出し元と同じ DB の別のテナントへの適用を、dry_run と apply のどちらでも拒否する。
func TestConfigurationSeedRejectsOtherTenantInSourceDatabase(t *testing.T) {
	const tenantA, tenantOther = "10000000-0000-4000-8000-00000000000a", "30000000-0000-4000-8000-00000000000c"
	env := newConfigurationEnvironment(t, "staging-secret", map[string]string{configurationRealm: tenantA, "other": tenantOther})
	if _, err := env.seed(t, configurationRealm, []byte(configurationManifestYAML), seedingdomain.ModeApply); err != nil {
		t.Fatalf("apply: %v", err)
	}
	exported, _ := env.export(t)
	for _, mode := range []seedingdomain.Mode{seedingdomain.ModeDryRun, seedingdomain.ModeApply} {
		_, err := env.seed(t, "other", exported, mode)
		if err == nil || !strings.Contains(err.Error(), "exported from realm") {
			t.Fatalf("%s to another tenant of the source database: error = %v, want rejection", mode, err)
		}
	}
	if applications, clients := env.tenantState(t, tenantOther); applications != 0 || clients != 0 {
		t.Fatalf("rejected seed left %d applications and %d clients", applications, clients)
	}
	if _, err := env.seed(t, configurationRealm, exported, seedingdomain.ModeApply); err != nil {
		t.Fatalf("re-applying the export to its own tenant: %v", err)
	}
}

//spec:covers REQ-SEEDING-011: 存在しない realm を、シークレットの解決と書き込みの前に拒否する。
func TestConfigurationSeedRejectsUnknownRealmBeforeSecrets(t *testing.T) {
	env := newConfigurationEnvironment(t, "unused", nil)
	if err := os.RemoveAll(env.secretRoot); err != nil {
		t.Fatal(err)
	}
	_, err := env.seed(t, "missing", []byte(configurationManifestYAML), seedingdomain.ModeApply)
	assertRefusedBeforeSecretsAndWrites(t, env.deps, err, `realm "missing" does not exist`)
}

//spec:covers REQ-SEEDING-012: 解決したクライアントシークレットが有効なシークレットのどれとも一致しなければ競合とする。
func TestConfigurationSeedReportsClientSecretDriftAsConflict(t *testing.T) {
	const tenantA = "10000000-0000-4000-8000-00000000000a"
	env := newConfigurationEnvironment(t, "first-secret", map[string]string{configurationRealm: tenantA})
	if _, err := env.seed(t, configurationRealm, []byte(configurationManifestYAML), seedingdomain.ModeApply); err != nil {
		t.Fatal(err)
	}
	env.writeClientSecret(t, "rotated-secret")
	plan, err := env.seed(t, configurationRealm, []byte(configurationManifestYAML), seedingdomain.ModeDryRun)
	if err == nil || plan.Count(seedingdomain.OperationConflict) != 1 || plan.Operations[len(plan.Operations)-1].LogicalKey != "oauth2-client:"+configurationClientID {
		t.Fatalf("plan = %+v, %v; want a conflict on the client", plan, err)
	}
	if !env.clientAccepts(t, tenantA, "first-secret") {
		t.Fatal("the conflicting plan changed the stored client secret")
	}
}
