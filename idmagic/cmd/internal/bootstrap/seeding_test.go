package bootstrap

// 主要ユースケース追跡: REQ-SEEDING-010。

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/oauth2/testing_oauth2"

	auditports "github.com/ambi/idmagic/idmagic/audit/ports"
	totpdomain "github.com/ambi/idmagic/idmagic/authentication/totp/domain"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	seedingdomain "github.com/ambi/idmagic/idmagic/seeding/domain"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

//spec:covers REQ-SEEDING-006: 所有者の作成操作が使用量と監査に反映され、再適用では増加しない。
func TestSeedUsesOwnerCommandsAndAuditsOnlyNewResources(t *testing.T) {
	t.Setenv("DEMO_CLIENT_SECRET", "demo-client-secret")
	t.Setenv("DEMO_USER_PASSWORD", "demo-password-1234")
	deps, err := assembleForTest(t)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	request := seedingdomain.Request{Environment: seedingdomain.EnvironmentDevelopment, Profile: seedingdomain.ProfileDevelopment, Mode: seedingdomain.ModeApply}
	if _, err := Seed(ctx, deps, request, ""); err != nil {
		t.Fatal(err)
	}
	usage, err := deps.Tenancy.QuotaRepo.GetUsage(ctx, tenancydomain.DefaultTenantID)
	if err != nil {
		t.Fatal(err)
	}
	if usage.Users != 2 || usage.Groups != 2 || usage.OAuth2Clients != 4 || usage.Applications != 5 {
		t.Fatalf("seed usage = %+v, want users=2 groups=2 clients=4 applications=5", usage)
	}
	query := auditports.AuditEventQuery{TenantID: tenancydomain.DefaultTenantID, Limit: 100}
	events, err := deps.Audit.AuditEventRepo.List(ctx, query)
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	for _, event := range events {
		counts[event.Type]++
	}
	for eventType, want := range map[string]int{"UserCreated": 2, "GroupCreated": 2, "AdminOAuth2ClientCreated": 4, "ApplicationCreated": 5, "ApplicationAssigned": 5} {
		if counts[eventType] != want {
			t.Errorf("%s count = %d, want %d", eventType, counts[eventType], want)
		}
	}
	if _, err := Seed(ctx, deps, request, ""); err != nil {
		t.Fatal(err)
	}
	afterUsage, err := deps.Tenancy.QuotaRepo.GetUsage(ctx, tenancydomain.DefaultTenantID)
	if err != nil {
		t.Fatal(err)
	}
	afterEvents, err := deps.Audit.AuditEventRepo.List(ctx, query)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(usage, afterUsage) || !reflect.DeepEqual(events, afterEvents) {
		t.Fatal("repeated apply changed quota usage or audit records")
	}
}

//spec:covers REQ-SEEDING-009: dry_run がデモの項目の手動変更を conflict とし、apply が既存値を残す。
func TestSeedPlansDemoDriftWithoutWriting(t *testing.T) {
	t.Setenv("DEMO_CLIENT_SECRET", "demo-client-secret")
	t.Setenv("DEMO_USER_PASSWORD", "demo-password-1234")
	deps, err := assembleForTest(t)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	request := seedingdomain.Request{Environment: seedingdomain.EnvironmentDevelopment, Profile: seedingdomain.ProfileDevelopment, Mode: seedingdomain.ModeApply}
	if _, err := Seed(ctx, deps, request, ""); err != nil {
		t.Fatal(err)
	}
	client, err := deps.OAuth2.ClientRepo.FindByID(ctx, tenancydomain.DefaultTenantID, seedDemoClientID)
	if err != nil {
		t.Fatal(err)
	}
	client.Scope = "manual-drift"
	if err := testing_oauth2.PutClient(ctx, deps.OAuth2.ClientRepo, client); err != nil {
		t.Fatal(err)
	}
	request.Mode = seedingdomain.ModeDryRun
	plan, _ := Seed(ctx, deps, request, "")
	if plan.Count(seedingdomain.OperationConflict) != 1 {
		t.Fatalf("dry_run plan = %+v, want one conflict", plan)
	}
	request.Mode = seedingdomain.ModeApply
	if _, err := Seed(ctx, deps, request, ""); err == nil {
		t.Fatal("apply accepted manual drift")
	}
	kept, err := deps.OAuth2.ClientRepo.FindByID(ctx, tenancydomain.DefaultTenantID, seedDemoClientID)
	if err != nil || !reflect.DeepEqual(client, kept) {
		t.Fatalf("manual client changed: %+v, %v", kept, err)
	}
}

// 作成操作を含む機密値を持たない plan を返すが、永続状態を変更しない。
// マニフェストを選ぶ。
// パスワード履歴を変更しない。
//
//spec:covers EX-SEEDING-001-01: development を明示した dry_run は development の既定マニフェストを選び、
//spec:covers EX-SEEDING-002-02: ManifestPath を指定しない Seed は、プロファイルの Repository にある既定
//spec:covers EX-SEEDING-006-01: 同じ development seed を再適用すると、すべての操作が noop となり、利用者と
func TestSeedDryRunDoesNotMutateAndRepeatedApplyConverges(t *testing.T) {
	t.Setenv("DEMO_CLIENT_SECRET", "demo-client-secret")
	t.Setenv("DEMO_USER_PASSWORD", "demo-password-1234")
	deps, err := assembleForTest(t)
	if err != nil {
		t.Fatalf("assembleForTest(t) error = %v", err)
	}
	ctx := context.Background()
	dryRun := seedingdomain.Request{Environment: seedingdomain.EnvironmentDevelopment, Profile: seedingdomain.ProfileDevelopment, Mode: seedingdomain.ModeDryRun}
	plan, err := Seed(ctx, deps, dryRun, "")
	if err != nil {
		t.Fatalf("Seed(dry-run) error = %v", err)
	}
	if plan.Count(seedingdomain.OperationCreate) == 0 {
		t.Fatal("dry-run plan has no create operation")
	}
	if rendered := fmt.Sprintf("%+v", plan); strings.Contains(rendered, "demo-client-secret") || strings.Contains(rendered, "demo-password-1234") {
		t.Fatalf("dry-run plan leaks a configured secret: %s", rendered)
	}
	user, err := deps.IdManagement.UserRepo.FindBySub(ctx, seedUserAliceID)
	if err != nil || user != nil {
		t.Fatalf("dry-run user = %#v, err = %v; want nil, nil", user, err)
	}

	apply := dryRun
	apply.Mode = seedingdomain.ModeApply
	first, err := Seed(ctx, deps, apply, "")
	if err != nil {
		t.Fatalf("Seed(first apply) error = %v", err)
	}
	if first.Count(seedingdomain.OperationNoop) == 0 {
		t.Fatalf("first apply plan = %+v, want converged no-op plan", first)
	}
	demoClient, err := deps.OAuth2.ClientRepo.FindByID(ctx, tenancydomain.DefaultTenantID, seedDemoClientID)
	if err != nil || demoClient == nil || !slices.Contains(demoClient.GrantTypes, spec.GrantCiba) {
		t.Fatalf("demo client CIBA grant = %#v, %v; want enabled", demoClient, err)
	}
	if demoClient.ClientName == nil || *demoClient.ClientName != "Demo Client" {
		t.Fatalf("demo client name = %#v, want Demo Client", demoClient.ClientName)
	}
	const gatewayClientID = "00000000-0000-4000-8000-000000000024"
	gateway, err := deps.OAuth2.ClientRepo.FindByID(ctx, tenancydomain.DefaultTenantID, gatewayClientID)
	if err != nil || gateway == nil || gateway.ClientName == nil || *gateway.ClientName != "MCP Gateway" {
		t.Fatalf("gateway client = %#v, %v; want its own MCP Gateway client", gateway, err)
	}
	for _, redirectURI := range gateway.RedirectURIs {
		if slices.Contains(demoClient.RedirectURIs, redirectURI) {
			t.Fatalf("demo client accepts the gateway callback %q", redirectURI)
		}
	}
	aliceBefore, err := deps.IdManagement.UserRepo.FindBySub(ctx, seedUserAliceID)
	if err != nil {
		t.Fatalf("FindBySub(alice) error = %v", err)
	}
	historyBefore, err := deps.Authentication.PasswordHistoryRepo.Recent(ctx, seedUserAliceID, 24)
	if err != nil {
		t.Fatalf("Recent(password history) error = %v", err)
	}
	second, err := Seed(ctx, deps, apply, "")
	if err != nil {
		t.Fatalf("Seed(second apply) error = %v", err)
	}
	if len(second.Operations) == 0 || second.Count(seedingdomain.OperationNoop) != len(second.Operations) {
		t.Fatalf("second apply plan = %+v, want only no-op operations", second)
	}
	aliceAfter, err := deps.IdManagement.UserRepo.FindBySub(ctx, seedUserAliceID)
	if err != nil {
		t.Fatalf("FindBySub(alice after) error = %v", err)
	}
	historyAfter, err := deps.Authentication.PasswordHistoryRepo.Recent(ctx, seedUserAliceID, 24)
	if err != nil {
		t.Fatalf("Recent(password history after) error = %v", err)
	}
	if !reflect.DeepEqual(aliceBefore, aliceAfter) || !reflect.DeepEqual(historyBefore, historyAfter) {
		t.Fatal("second apply changed user or password history")
	}
}

func TestSeedRejectsManualDriftWithoutOverwritingIt(t *testing.T) {
	t.Setenv("DEMO_CLIENT_SECRET", "demo-client-secret")
	t.Setenv("DEMO_USER_PASSWORD", "demo-password-1234")
	deps, err := assembleForTest(t)
	if err != nil {
		t.Fatalf("assembleForTest(t) error = %v", err)
	}
	ctx := context.Background()
	request := seedingdomain.Request{Environment: seedingdomain.EnvironmentDevelopment, Profile: seedingdomain.ProfileDevelopment, Mode: seedingdomain.ModeApply}
	if _, err := Seed(ctx, deps, request, ""); err != nil {
		t.Fatalf("Seed(initial) error = %v", err)
	}
	client, err := deps.OAuth2.ClientRepo.FindByID(ctx, tenancydomain.DefaultTenantID, seedDemoClientID)
	if err != nil || client == nil {
		t.Fatalf("FindByID(demo client) = %#v, %v", client, err)
	}
	if !slices.Contains(client.RedirectURIs, "http://localhost:5173/realms/default/callback") {
		t.Fatalf("demo client redirect URIs = %v, want canonical local callback", client.RedirectURIs)
	}
	client.Scope = "manual-drift"
	if err := testing_oauth2.PutClient(ctx, deps.OAuth2.ClientRepo, client); err != nil {
		t.Fatalf("Save(manual drift) error = %v", err)
	}
	if _, err := Seed(ctx, deps, request, ""); err == nil {
		t.Fatal("Seed(drift) error = nil, want conflict")
	}
	kept, err := deps.OAuth2.ClientRepo.FindByID(ctx, tenancydomain.DefaultTenantID, seedDemoClientID)
	if err != nil || kept.Scope != "manual-drift" {
		t.Fatalf("manual drift was overwritten: %#v, %v", kept, err)
	}
}

// 利用者の操作が書いた状態を手動の変更と取り違えると、デモ利用者で一度ログインしただけで、
// 起動時に seed を適用する api が次の起動から立ち上がらなくなる。
//
//spec:covers EX-SEEDING-006-02: デモ利用者のサインイン、TOTP の登録、使用、解除の後の再適用が、すべての操作を noop とし、最終ログイン時刻と MFA の登録を変えない。
func TestSeedIgnoresStateWrittenBySignInAndMFA(t *testing.T) {
	const totpSecret = "JBSWY3DPEHPK3PXP"
	now := pgtest.Now()
	signIn := func(ctx context.Context, t *testing.T, deps *Dependencies) {
		t.Helper()
		updateSeedAlice(ctx, t, deps, func(user *userdomain.User) {
			user.Lifecycle.LastLoginAt = &now
			user.Lifecycle.RequiredActions = []idmdomain.RequiredAction{idmdomain.RequiredActionUpdatePassword}
		})
	}
	enroll := func(ctx context.Context, t *testing.T, deps *Dependencies) {
		t.Helper()
		secret, label := totpSecret, "alice の端末"
		factor := &totpdomain.MfaFactor{UserID: seedUserAliceID, Type: spec.MfaFactorTOTP, Secret: &secret, Label: &label, CreatedAt: now}
		if err := deps.Authentication.CreateSeedTOTP(ctx, deps.IdManagement.UserRepo, factor, func(spec.DomainEvent) {}); err != nil {
			t.Fatal(err)
		}
	}
	useTOTP := func(ctx context.Context, t *testing.T, deps *Dependencies) {
		t.Helper()
		accepted, err := deps.Authentication.MfaFactorRepo.ConsumeTOTPStep(ctx, seedUserAliceID, now.Unix()/30, now)
		if err != nil || !accepted {
			t.Fatalf("ConsumeTOTPStep = %t, %v; want the first use accepted", accepted, err)
		}
	}
	unenroll := func(ctx context.Context, t *testing.T, deps *Dependencies) {
		t.Helper()
		if err := deps.Authentication.MfaFactorRepo.Delete(ctx, seedUserAliceID, spec.MfaFactorTOTP); err != nil {
			t.Fatal(err)
		}
		updateSeedAlice(ctx, t, deps, func(user *userdomain.User) { user.MfaEnrolled = false })
	}
	type step = func(context.Context, *testing.T, *Dependencies)
	for _, tc := range []struct {
		name       string
		seededTOTP bool
		steps      []step
	}{
		{name: "sign-in", steps: []step{signIn}},
		{name: "TOTP enrollment", steps: []step{signIn, enroll, useTOTP}},
		{name: "TOTP removal", steps: []step{signIn, enroll, unenroll}},
		{name: "use of the seeded TOTP", seededTOTP: true, steps: []step{signIn, useTOTP}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, deps, request := applyDevelopmentSeed(t, tc.seededTOTP, totpSecret)
			for _, run := range tc.steps {
				run(ctx, t, deps)
			}
			userBefore, factorBefore := readSeedAlice(ctx, t, deps)
			if userBefore.Lifecycle.LastLoginAt == nil {
				t.Fatal("the sign-in left no last login time; the test would prove nothing")
			}

			plan, err := Seed(ctx, deps, request, "")
			if err != nil {
				t.Fatalf("Seed after user activity: %v", err)
			}
			if len(plan.Operations) == 0 || plan.Count(seedingdomain.OperationNoop) != len(plan.Operations) {
				t.Fatalf("plan = %+v, want only no-op operations", plan)
			}
			userAfter, factorAfter := readSeedAlice(ctx, t, deps)
			if !reflect.DeepEqual(userBefore, userAfter) || !reflect.DeepEqual(factorBefore, factorAfter) {
				t.Fatalf("the seed changed the user's state: %+v, %+v", userAfter, factorAfter)
			}
		})
	}
}

//spec:covers REQ-SEEDING-009: デモ利用者の seed が決める項目は、どれを変えても再適用が競合になり、変えた値が残る。
func TestSeedReportsEachChangedUserFieldAsConflict(t *testing.T) {
	ctx, deps, request := applyDevelopmentSeed(t, false, "")
	original, _ := readSeedAlice(ctx, t, deps)
	text := "手動の変更"
	email := "changed@example.com"
	otherHash, err := deps.Authentication.PasswordHasher.Hash("another-password-1234")
	if err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*userdomain.User){
		"username":       func(user *userdomain.User) { user.PreferredUsername = "alice-renamed" },
		"password":       func(user *userdomain.User) { user.PasswordHash = otherHash },
		"email":          func(user *userdomain.User) { user.Email = &email },
		"email verified": func(user *userdomain.User) { user.EmailVerified = false },
		"name":           func(user *userdomain.User) { user.Name = &text },
		"given name":     func(user *userdomain.User) { user.GivenName = &text },
		"family name":    func(user *userdomain.User) { user.FamilyName = &text },
		"roles":          func(user *userdomain.User) { user.Roles = []string{} },
		"status":         func(user *userdomain.User) { user.Lifecycle.Status = idmdomain.UserStatusDisabled },
		"attributes": func(user *userdomain.User) {
			user.Attributes = map[string]userdomain.AttributeValue{"locale": {Type: idmdomain.AttributeTypeString, String: &text}}
		},
	} {
		t.Run(name, func(t *testing.T) {
			updateSeedAlice(ctx, t, deps, change)
			changed, _ := readSeedAlice(ctx, t, deps)

			plan, err := Seed(ctx, deps, request, "")
			if err == nil || !strings.Contains(err.Error(), "seed drift at user:"+seedUserAliceID) {
				t.Fatalf("Seed error = %v, want drift at the changed user", err)
			}
			if plan.Count(seedingdomain.OperationConflict) != 1 {
				t.Fatalf("plan = %+v, want one conflict", plan)
			}
			if kept, _ := readSeedAlice(ctx, t, deps); !reflect.DeepEqual(changed, kept) {
				t.Fatalf("the seed overwrote the manual change: %+v", kept)
			}

			// 元へ戻すと収束することで、競合の原因がこの項目だけだと分かる。
			updateSeedAlice(ctx, t, deps, func(user *userdomain.User) { *user = *original })
			if _, err := Seed(ctx, deps, request, ""); err != nil {
				t.Fatalf("Seed after restoring the field: %v", err)
			}
		})
	}
}

// applyDevelopmentSeed は development を適用し、同じ要求を再適用できる状態で返す。
func applyDevelopmentSeed(t *testing.T, seedTOTP bool, totpSecret string) (context.Context, *Dependencies, seedingdomain.Request) {
	t.Helper()
	t.Setenv("DEMO_CLIENT_SECRET", "demo-client-secret")
	t.Setenv("DEMO_USER_PASSWORD", "demo-password-1234")
	request := seedingdomain.Request{Environment: seedingdomain.EnvironmentDevelopment, Profile: seedingdomain.ProfileDevelopment, Mode: seedingdomain.ModeApply}
	if seedTOTP {
		t.Setenv("SEED_TOTP_SECRET", totpSecret)
		request.ManifestPath = writeDevelopmentManifestWithTOTP(t)
	}
	deps, err := assembleForTest(t)
	if err != nil {
		t.Fatal(err)
	}
	// 保存先は、テナントを文脈から読む。
	ctx := tenantports.WithTenantID(t.Context(), tenancydomain.DefaultTenantID)
	if _, err := Seed(ctx, deps, request, ""); err != nil {
		t.Fatal(err)
	}
	return ctx, deps, request
}

func updateSeedAlice(ctx context.Context, t *testing.T, deps *Dependencies, change func(*userdomain.User)) {
	t.Helper()
	updated, err := deps.IdManagement.UserRepo.Update(ctx, seedUserAliceID, func(latest *userdomain.User) (bool, error) {
		change(latest)
		return true, nil
	})
	if err != nil || updated == nil {
		t.Fatalf("Update(alice) = %+v, %v", updated, err)
	}
}

func readSeedAlice(ctx context.Context, t *testing.T, deps *Dependencies) (*userdomain.User, *totpdomain.MfaFactor) {
	t.Helper()
	user, err := deps.IdManagement.UserRepo.FindBySub(ctx, seedUserAliceID)
	if err != nil || user == nil {
		t.Fatalf("FindBySub(alice) = %+v, %v", user, err)
	}
	factor, err := deps.Authentication.MfaFactorRepo.Find(ctx, seedUserAliceID, spec.MfaFactorTOTP)
	if err != nil {
		t.Fatal(err)
	}
	return user, factor
}

func TestSameClientIgnoresApplicationCatalogOwnership(t *testing.T) {
	desired := seedingdomain.FirstPartyClients([]seedingdomain.FirstPartyClientSeed{{
		ID:    "00000000-0000-4000-8000-000000000022",
		Name:  "Admin Console",
		Scope: "openid",
	}}, []string{"http://localhost:5173/callback"}, time.Now().UTC())[0]
	actual := *desired
	actual.ApplicationID = "00000000-0000-4000-8000-000000000032"

	if !seedingdomain.SameFirstPartyClient(&actual, desired) {
		t.Fatal("application catalog ownership must not be treated as OAuth2 client seed drift")
	}
}

func TestPerformanceSeedIsDeterministicAndIdempotent(t *testing.T) {
	deps, err := assembleForTest(t)
	if err != nil {
		t.Fatalf("assembleForTest(t) error = %v", err)
	}
	request := seedingdomain.Request{Environment: seedingdomain.EnvironmentDevelopment, Profile: seedingdomain.ProfilePerformance, Mode: seedingdomain.ModeApply, Count: 3}
	if _, err := Seed(context.Background(), deps, request, ""); err != nil {
		t.Fatalf("Seed(first apply) error = %v", err)
	}
	second, err := Seed(context.Background(), deps, request, "")
	if err != nil {
		t.Fatalf("Seed(second apply) error = %v", err)
	}
	if second.Count(seedingdomain.OperationCreate) != 0 || second.Count(seedingdomain.OperationNoop) == 0 {
		t.Fatalf("second apply plan = %+v, want no-op", second)
	}
}
