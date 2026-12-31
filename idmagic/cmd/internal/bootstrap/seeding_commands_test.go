package bootstrap

import (
	"context"
	"errors"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	samldomain "github.com/ambi/idmagic/idmagic/saml/domain"
	wsfeddomain "github.com/ambi/idmagic/idmagic/wsfederation/domain"
	wsfedports "github.com/ambi/idmagic/idmagic/wsfederation/ports"

	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"

	appdomain "github.com/ambi/idmagic/idmagic/application/domain"
	auditports "github.com/ambi/idmagic/idmagic/audit/ports"
	"github.com/ambi/idmagic/idmagic/seeding"
	seedingdomain "github.com/ambi/idmagic/idmagic/seeding/domain"
	"github.com/ambi/idmagic/idmagic/shared/security/envelope_cleartext/cleartexttest"
	"github.com/ambi/idmagic/idmagic/shared/security/testing_passwords"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

//spec:covers REQ-SEEDING-006: 必須の上限、監査、イベントまたは排他の配線が欠ければ作成前に拒否する。
func TestSeedRejectsMissingRequiredDependencies(t *testing.T) {
	for name, remove := range map[string]func(*Dependencies){
		"quota":  func(d *Dependencies) { d.Tenancy.QuotaRepo = nil },
		"audit":  func(d *Dependencies) { d.Audit.AuditEventRepo = nil },
		"events": func(d *Dependencies) { d.OAuth2.EventSink = nil },
		"lock":   func(d *Dependencies) { d.SeedRequestLock = nil },
	} {
		t.Run(name, func(t *testing.T) {
			deps := newSeedRefusalDeps(t)
			remove(deps)
			_, err := Seed(t.Context(), deps, seedingdomain.Request{Environment: seedingdomain.EnvironmentTest, Profile: seedingdomain.ProfileBootstrap, Mode: seedingdomain.ModeApply}, "")
			if err == nil {
				t.Fatal("seed accepted a missing required dependency")
			}
			if after := readSeedStoreState(t, deps); after != (seedStoreState{}) {
				t.Fatalf("seed wrote before rejecting dependencies: %+v", after)
			}
		})
	}
}

//spec:covers REQ-SEEDING-006: 正式な入口の適用が、書き込みの前に構成済みの排他を取得する。
func TestSeedRunsWritesInsideConfiguredLock(t *testing.T) {
	deps := newSeedRefusalDeps(t)
	called := false
	deps.SeedRequestLock = func(ctx context.Context, request seedingdomain.Request, apply func(context.Context) error) error {
		called = true
		before, err := deps.OAuth2.ClientRepo.FindAll(ctx, tenancydomain.DefaultTenantID)
		if err != nil {
			t.Fatal(err)
		}
		if len(before) != 0 {
			t.Fatal("seed wrote before acquiring the lock")
		}
		if err := apply(ctx); err != nil {
			return err
		}
		after, err := deps.OAuth2.ClientRepo.FindAll(ctx, tenancydomain.DefaultTenantID)
		if err != nil {
			t.Fatal(err)
		}
		if len(after) != 2 {
			t.Fatalf("lock did not enclose seed writes: %d clients", len(after))
		}
		return nil
	}
	if _, err := Seed(t.Context(), deps, seedingdomain.Request{Environment: seedingdomain.EnvironmentTest, Profile: seedingdomain.ProfileBootstrap, Mode: seedingdomain.ModeApply}, ""); err != nil {
		t.Fatal(err)
	}
	if !called {
		t.Fatal("configured seed lock was bypassed")
	}
}

//spec:covers REQ-SEEDING-006: seed のパスワードも対象 Tenant の初期パスワード方針で拒否し、User とその使用量を残さない。
func TestSeedUsesTenantInitialPasswordPolicy(t *testing.T) {
	t.Setenv("DEMO_CLIENT_SECRET", "demo-client-secret")
	t.Setenv("DEMO_USER_PASSWORD", "demo-password-1234")
	deps := newSeedRefusalDeps(t)
	if err := deps.Tenancy.EnsureDefault(t.Context(), deps.SigningKeys, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	tenant, err := deps.Tenancy.TenantRepo.FindByID(t.Context(), tenancydomain.DefaultTenantID)
	if err != nil {
		t.Fatal(err)
	}
	minimum := 30
	tenant.PasswordPolicyOverride = &tenancydomain.PasswordPolicyOverride{MinLength: &minimum}
	if err := testing_tenant.Put(t.Context(), deps.Tenancy.TenantRepo, tenant); err != nil {
		t.Fatal(err)
	}
	request := seedingdomain.Request{Environment: seedingdomain.EnvironmentDevelopment, Profile: seedingdomain.ProfileDevelopment, Mode: seedingdomain.ModeApply}
	if _, err := Seed(t.Context(), deps, request, ""); err == nil {
		t.Fatal("seed bypassed tenant password policy")
	}
	usage, err := deps.Tenancy.QuotaRepo.GetUsage(t.Context(), tenant.ID)
	if err != nil || usage.Users != 0 {
		t.Fatalf("rejected user usage = %+v, %v", usage, err)
	}
	if state := readSeedStoreState(t, deps); state.users != 0 {
		t.Fatalf("rejected password created a user: %+v", state)
	}
}

//spec:covers REQ-SEEDING-009: デモの User、Group、Application、割り当て、認可詳細型と連携先の変更を計画時に検出して保存値を残す。
func TestSeedPlansChangedDemoRecords(t *testing.T) {
	t.Setenv("DEMO_CLIENT_SECRET", "demo-client-secret")
	t.Setenv("DEMO_USER_PASSWORD", "demo-password-1234")
	const appID = "00000000-0000-4000-8000-000000000101"
	cases := map[string]func(*testing.T, *Dependencies){
		"user": func(t *testing.T, d *Dependencies) {
			t.Helper()
			u, err := d.IdManagement.UserRepo.FindBySub(t.Context(), seedUserAliceID)
			if err != nil {
				t.Fatal(err)
			}
			u.Roles = []string{"catalog:read"}
			if err := testing_put.User(t.Context(), d.IdManagement.UserRepo, u); err != nil {
				t.Fatal(err)
			}
		},
		"group": func(t *testing.T, d *Dependencies) {
			t.Helper()
			groups, err := d.IdManagement.GroupRepo.ListAll(t.Context(), tenancydomain.DefaultTenantID)
			if err != nil {
				t.Fatal(err)
			}
			groups[0].Name = "manual group"
			if err := testing_put.Group(t.Context(), d.IdManagement.GroupRepo, groups[0]); err != nil {
				t.Fatal(err)
			}
		},
		"application": func(t *testing.T, d *Dependencies) {
			t.Helper()
			if _, err := d.Application.Repo.Update(t.Context(), tenancydomain.DefaultTenantID, appID, func(app *appdomain.Application) (*appdomain.Application, error) {
				app.Name = "manual application"
				return app, nil
			}); err != nil {
				t.Fatal(err)
			}
		},
		"assignment": func(t *testing.T, d *Dependencies) {
			t.Helper()
			assignments, err := d.Application.AssignmentRepo.ListByApplication(t.Context(), tenancydomain.DefaultTenantID, appID)
			if err != nil {
				t.Fatal(err)
			}
			assignments[0].Visibility = appdomain.AssignmentHidden
			if err := d.Application.AssignmentRepo.Replace(t.Context(), assignments[0]); err != nil {
				t.Fatal(err)
			}
		},
		"relying party": func(t *testing.T, d *Dependencies) {
			t.Helper()
			if err := d.WsFederation.RPRepo.Update(t.Context(), tenancydomain.DefaultTenantID, "urn:idmagic:demo-rp", func(rp *wsfeddomain.WsFedRelyingParty) (wsfedports.RelyingPartyOutcome, error) {
				rp.DisplayName = "manual RP"
				return wsfedports.RelyingPartySaved, nil
			}); err != nil {
				t.Fatal(err)
			}
		},
		"service provider": func(t *testing.T, d *Dependencies) {
			t.Helper()
			if _, err := d.Saml.SPRepo.Update(t.Context(), tenancydomain.DefaultTenantID, "urn:idmagic:demo-sp", func(sp *samldomain.SamlServiceProvider) error {
				sp.DisplayName = "manual SP"
				return nil
			}); err != nil {
				t.Fatal(err)
			}
		},
	}
	for name, edit := range cases {
		t.Run(name, func(t *testing.T) {
			deps := newSeedRefusalDeps(t)
			request := seedingdomain.Request{Environment: seedingdomain.EnvironmentDevelopment, Profile: seedingdomain.ProfileDevelopment, Mode: seedingdomain.ModeApply}
			if _, err := Seed(t.Context(), deps, request, ""); err != nil {
				t.Fatal(err)
			}
			edit(t, deps)
			before := seedDemoSnapshot(t, deps)
			request.Mode = seedingdomain.ModeDryRun
			plan, _ := Seed(t.Context(), deps, request, "")
			if plan.Count(seedingdomain.OperationConflict) != 1 {
				t.Fatalf("manual change plan = %+v", plan)
			}
			request.Mode = seedingdomain.ModeApply
			if _, err := Seed(t.Context(), deps, request, ""); err == nil {
				t.Fatal("apply accepted a manual change")
			}
			if !reflect.DeepEqual(before, seedDemoSnapshot(t, deps)) {
				t.Fatal("planning or rejected apply changed demo records")
			}
		})
	}
}

func seedDemoSnapshot(t *testing.T, d *Dependencies) []any {
	t.Helper()
	ctx := t.Context()
	user, err := d.IdManagement.UserRepo.FindBySub(ctx, seedUserAliceID)
	if err != nil {
		t.Fatal(err)
	}
	groups, err := d.IdManagement.GroupRepo.ListAll(ctx, tenancydomain.DefaultTenantID)
	if err != nil {
		t.Fatal(err)
	}
	const appID = "00000000-0000-4000-8000-000000000101"
	app, err := d.Application.Repo.FindByID(ctx, tenancydomain.DefaultTenantID, appID)
	if err != nil {
		t.Fatal(err)
	}
	assignments, err := d.Application.AssignmentRepo.ListByApplication(ctx, tenancydomain.DefaultTenantID, appID)
	if err != nil {
		t.Fatal(err)
	}
	rp, err := d.WsFederation.RPRepo.FindByWtrealm(ctx, tenancydomain.DefaultTenantID, "urn:idmagic:demo-rp")
	if err != nil {
		t.Fatal(err)
	}
	sp, err := d.Saml.SPRepo.FindByEntityID(ctx, tenancydomain.DefaultTenantID, "urn:idmagic:demo-sp")
	if err != nil {
		t.Fatal(err)
	}
	events, err := d.Audit.AuditEventRepo.List(ctx, auditports.AuditEventQuery{TenantID: tenancydomain.DefaultTenantID, Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	return []any{user, groups, app, assignments, rp, sp, events}
}

//spec:covers REQ-SEEDING-006, REQ-SEEDING-010: 合成 User も上限で拒否され、上限の引き上げ後に未完了分だけ作成する。
func TestPerformanceSeedRespectsQuotaAndResumesWithoutDuplicateEvents(t *testing.T) {
	deps, err := assembleForTest(t)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	limit := 2
	if err := deps.Tenancy.QuotaRepo.SetQuota(ctx, tenancydomain.DefaultTenantID, &tenancydomain.TenantQuota{Users: &limit}); err != nil {
		t.Fatal(err)
	}
	request := seedingdomain.Request{Environment: seedingdomain.EnvironmentTest, Profile: seedingdomain.ProfilePerformance, Mode: seedingdomain.ModeApply, Count: 3, GeneratorSeed: "quota-test"}
	for range 2 {
		_, err := Seed(ctx, deps, request, "")
		if _, ok := errors.AsType[*tenancydomain.QuotaExceededError](err); !ok {
			t.Fatalf("quota rejection = %v", err)
		}
	}
	usage, err := deps.Tenancy.QuotaRepo.GetUsage(ctx, tenancydomain.DefaultTenantID)
	if err != nil || usage.Users != 2 {
		t.Fatalf("usage = %+v, %v", usage, err)
	}
	users, err := deps.IdManagement.UserRepo.Count(ctx, tenancydomain.DefaultTenantID)
	if err != nil || users != 2 {
		t.Fatalf("users = %d, %v", users, err)
	}
	limit = 3
	if err := deps.Tenancy.QuotaRepo.SetQuota(ctx, tenancydomain.DefaultTenantID, &tenancydomain.TenantQuota{Users: &limit}); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err := Seed(ctx, deps, request, ""); err != nil {
			t.Fatal(err)
		}
	}
	usage, err = deps.Tenancy.QuotaRepo.GetUsage(ctx, tenancydomain.DefaultTenantID)
	if err != nil || usage.Users != 3 {
		t.Fatalf("resumed usage = %+v, %v", usage, err)
	}
	events, err := deps.Audit.AuditEventRepo.Count(ctx, auditports.AuditEventQuery{TenantID: tenancydomain.DefaultTenantID, Type: "UserCreated"})
	if err != nil || events != 3 {
		t.Fatalf("UserCreated events = %d, %v", events, err)
	}
}

//spec:covers REQ-SEEDING-006, REQ-SEEDING-009: TOTP も登録イベントを伴い、再適用では変更せず、シークレットの変更を計画時に拒否する。
func TestSeedTOTPUsesEnrollmentEffectsAndDetectsDrift(t *testing.T) {
	t.Setenv("DEMO_CLIENT_SECRET", "demo-client-secret")
	t.Setenv("DEMO_USER_PASSWORD", "demo-password-1234")
	t.Setenv("SEED_TOTP_SECRET", "JBSWY3DPEHPK3PXP")
	manifest := writeDevelopmentManifestWithTOTP(t)
	deps, err := assembleForTest(t)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	request := seedingdomain.Request{Environment: seedingdomain.EnvironmentDevelopment, Profile: seedingdomain.ProfileDevelopment, Mode: seedingdomain.ModeApply, ManifestPath: manifest}
	for range 2 {
		if _, err := Seed(ctx, deps, request, ""); err != nil {
			t.Fatal(err)
		}
	}
	events, err := deps.Audit.AuditEventRepo.Count(ctx, auditports.AuditEventQuery{TenantID: tenancydomain.DefaultTenantID, Type: "MfaFactorEnrolled"})
	if err != nil || events != 1 {
		t.Fatalf("enrollment events = %d, %v", events, err)
	}
	// 保存先は、テナントを文脈から読む。
	tenantCtx := tenantports.WithTenantID(ctx, tenancydomain.DefaultTenantID)
	factor, err := deps.Authentication.MfaFactorRepo.Find(tenantCtx, seedUserAliceID, spec.MfaFactorTOTP)
	if err != nil || factor == nil {
		t.Fatalf("factor = %+v, %v", factor, err)
	}
	manual := "KRUGS4ZANFZSAYJA"
	factor.Secret = &manual
	if err := deps.Authentication.MfaFactorRepo.Delete(tenantCtx, seedUserAliceID, spec.MfaFactorTOTP); err != nil {
		t.Fatal(err)
	}
	if err := deps.Authentication.MfaFactorRepo.Create(tenantCtx, factor); err != nil {
		t.Fatal(err)
	}
	request.Mode = seedingdomain.ModeDryRun
	plan, _ := Seed(ctx, deps, request, "")
	if plan.Count(seedingdomain.OperationConflict) != 1 {
		t.Fatalf("TOTP drift plan = %+v", plan)
	}
}

// writeDevelopmentManifestWithTOTP は、デフォルトの development に、SEED_TOTP_SECRET を読む TOTP の参照を足す。
func writeDevelopmentManifestWithTOTP(t *testing.T) string {
	t.Helper()
	path, err := seeding.LocateDefaultPath(seedingdomain.ProfileDevelopment)
	if err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return writeSeedManifest(t, t.TempDir(), "totp.yaml", string(body)+`      totp_secret:
        provider: env
        locator: SEED_TOTP_SECRET
        version: v1
`)
}

//spec:covers REQ-SEEDING-006: 本番の PostgreSQL 構成でも所有者の保存、使用量、監査と再適用が収束する。
func TestSeedPostgresOwnerCommandsConverge(t *testing.T) {
	db := pgtest.Require(t)
	t.Setenv("DEMO_CLIENT_SECRET", "demo-client-secret")
	t.Setenv("DEMO_USER_PASSWORD", "demo-password-1234")
	settings := map[string]string{"DATABASE_URL": db.Config().ConnString(), "KEY_PROVIDER": "local", "ISSUER": "http://idp.test", "DATA_KEY_PROVIDER": "static", "DATA_MASTER_KEYSET_FILE": cleartexttest.KeysetFile(t)}
	loader := NewConfigLoader(func(key string) string { return settings[key] })
	config := LoadSharedConfig(loader)
	if err := loader.Err(); err != nil {
		t.Fatal(err)
	}
	deps, err := Assemble(t.Context(), config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(deps.Close)
	deps.Authentication.PasswordHasher = testing_passwords.NewHasher()
	if deps.SeedRequestLock == nil {
		t.Fatal("PostgreSQL seed lock is not wired")
	}
	request := seedingdomain.Request{Environment: seedingdomain.EnvironmentDevelopment, Profile: seedingdomain.ProfileDevelopment, Mode: seedingdomain.ModeApply}
	for range 2 {
		plan, err := Seed(t.Context(), deps, request, "")
		if err != nil {
			t.Fatalf("seed plan = %+v: %v", plan, err)
		}
		if plan.Count(seedingdomain.OperationNoop) != len(plan.Operations) {
			t.Fatalf("not converged: %+v", plan)
		}
	}
	usage, err := deps.Tenancy.QuotaRepo.GetUsage(t.Context(), tenancydomain.DefaultTenantID)
	if err != nil || usage.Users != 2 || usage.Applications != 5 {
		t.Fatalf("usage = %+v, %v", usage, err)
	}
	events, err := deps.Audit.AuditEventRepo.Count(t.Context(), auditports.AuditEventQuery{TenantID: tenancydomain.DefaultTenantID, Type: "UserCreated"})
	if err != nil || events != 2 {
		t.Fatalf("UserCreated events = %d, %v", events, err)
	}
}
