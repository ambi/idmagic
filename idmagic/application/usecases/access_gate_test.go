package usecases_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/signinpolicy"
	policydomain "github.com/ambi/idmagic/idmagic/signinpolicy/domain"

	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"

	appdomain "github.com/ambi/idmagic/idmagic/application/domain"
	appmemory "github.com/ambi/idmagic/idmagic/application/internal/db_memory"
	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"

	appusecases "github.com/ambi/idmagic/idmagic/application/usecases"
)

// 割り当てではなく Application の有効性だけを答え、カタログ外のクライアントは止めない。
func TestBoundApplicationActiveIgnoresAssignments(t *testing.T) {
	ctx := context.Background()
	apps := appmemory.NewApplicationRepository()
	now := time.Now().UTC()
	for clientID, status := range map[string]appdomain.ApplicationStatus{
		"active": appdomain.ApplicationActive, "disabled": appdomain.ApplicationDisabled,
	} {
		if err := apps.Save(ctx, &appdomain.Application{
			TenantID: tenancydomain.DefaultTenantID, ID: "app-" + clientID, Name: clientID,
			Kind: appdomain.ApplicationFederated, Status: status,
			Protocol:  &appdomain.ApplicationProtocol{Type: appdomain.ApplicationProtocolOIDC, ClientID: clientID},
			CreatedAt: now, UpdatedAt: now,
		}); err != nil {
			t.Fatal(err)
		}
	}
	gate := &appusecases.AccessGate{ApplicationRepo: apps}
	for clientID, want := range map[string]bool{"active": true, "disabled": false, "outside-catalog": true} {
		got, err := gate.BoundApplicationActive(ctx, tenancydomain.DefaultTenantID, appdomain.ApplicationProtocolOIDC, clientID)
		if err != nil || got != want {
			t.Errorf("%s: active=%v err=%v, want %v", clientID, got, err, want)
		}
		// 関連付けの有無は、Application を無効にしても変わらない。
		has, err := gate.HasApplication(ctx, tenancydomain.DefaultTenantID, appdomain.ApplicationProtocolOIDC, clientID)
		if err != nil || has != (clientID != "outside-catalog") {
			t.Errorf("%s: has application=%v err=%v", clientID, has, err)
		}
	}
}

func TestApplicationAccessAllowedGatesUnassignedSubjects(t *testing.T) {
	ctx := context.Background()
	apps := appmemory.NewApplicationRepository()
	assignments := appmemory.NewApplicationAssignmentRepository()
	now := time.Now().UTC()
	app := &appdomain.Application{
		TenantID: tenancydomain.DefaultTenantID, ID: "app-1", Name: "Payroll",
		Kind: appdomain.ApplicationFederated, Status: appdomain.ApplicationActive,
		Protocol:  &appdomain.ApplicationProtocol{Type: appdomain.ApplicationProtocolOIDC, ClientID: "c1"},
		CreatedAt: now, UpdatedAt: now,
	}
	if err := apps.Save(ctx, app); err != nil {
		t.Fatal(err)
	}
	d := &appusecases.AccessGate{ApplicationRepo: apps, ApplicationAssignmentRepo: assignments}
	accessAllowed := func(bindingKey string) (bool, error) {
		decision, err := d.EvaluateApplicationAccess(ctx, tenancydomain.DefaultTenantID, appdomain.ApplicationProtocolOIDC, bindingKey, "alice", nil, "")
		return decision.Allowed, err
	}

	// catalog 外の client は gating 対象外。
	if allowed, err := accessAllowed("other"); err != nil || !allowed {
		t.Fatalf("client outside catalog must be allowed: allowed=%v err=%v", allowed, err)
	}

	// catalog 内・未割当は fail-closed で拒否。
	if allowed, err := accessAllowed("c1"); err != nil || allowed {
		t.Fatalf("unassigned subject must be denied: allowed=%v err=%v", allowed, err)
	}

	// 割当後は許可。
	if err := assignments.Save(ctx, &appdomain.ApplicationAssignment{
		TenantID: tenancydomain.DefaultTenantID, ApplicationID: "app-1", SubjectType: appdomain.AssignmentSubjectUser,
		SubjectID: "alice", Visibility: appdomain.AssignmentVisible, CreatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if allowed, err := accessAllowed("c1"); err != nil || !allowed {
		t.Fatalf("assigned subject must be allowed: allowed=%v err=%v", allowed, err)
	}

	// disabled application は割当済みでも拒否。
	app.Status = appdomain.ApplicationDisabled
	if err := apps.Save(ctx, app); err != nil {
		t.Fatal(err)
	}
	if allowed, err := accessAllowed("c1"); err != nil || allowed {
		t.Fatalf("disabled application must be denied: allowed=%v err=%v", allowed, err)
	}
}

func TestApplicationAccessEvaluatesSignInPolicy(t *testing.T) {
	ctx := context.Background()
	apps := appmemory.NewApplicationRepository()
	assignments := appmemory.NewApplicationAssignmentRepository()
	policies := signinpolicy.NewMemoryModule().ApplicationRepo
	now := time.Now().UTC()
	app := &appdomain.Application{
		TenantID: tenancydomain.DefaultTenantID, ID: "app-1", Name: "App", Kind: appdomain.ApplicationFederated, Status: appdomain.ApplicationActive,
		Protocol:  &appdomain.ApplicationProtocol{Type: appdomain.ApplicationProtocolOIDC, ClientID: "c1"},
		CreatedAt: now, UpdatedAt: now,
	}
	if err := apps.Save(ctx, app); err != nil {
		t.Fatal(err)
	}
	if err := assignments.Save(ctx, &appdomain.ApplicationAssignment{
		TenantID: tenancydomain.DefaultTenantID, ApplicationID: "app-1", SubjectType: appdomain.AssignmentSubjectUser, SubjectID: "alice",
		Visibility: appdomain.AssignmentVisible, CreatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := policies.Save(ctx, &policydomain.AppSignInPolicy{
		TenantID: tenancydomain.DefaultTenantID, ApplicationID: "app-1", UpdatedAt: now,
		Rules: []policydomain.SignInRule{{RuleID: "rule-1", Name: "MFA", Enabled: true, RequiredAuthn: policydomain.RequiredAuthnLevel{Strength: policydomain.RequiredAuthnMfa}}},
	}); err != nil {
		t.Fatal(err)
	}
	d := &appusecases.AccessGate{ApplicationRepo: apps, ApplicationAssignmentRepo: assignments, ApplicationSignInPolicyRepo: policies}

	decision, err := d.EvaluateApplicationAccess(ctx, tenancydomain.DefaultTenantID, appdomain.ApplicationProtocolOIDC, "c1", "alice", &authdomain.AuthenticationContext{
		UserID: "alice", ACR: authdomain.ACRPassword, AMR: []string{"pwd"},
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	if !decision.StepUpRequired || decision.Allowed {
		t.Fatalf("decision=%+v, want step-up required", decision)
	}
}

// TestApplicationAccessAppliesTenantDefaultPolicy はアプリ個別ポリシー未設定のとき
// テナントデフォルトが適用され、個別ポリシーがあればそれで上書きされることを確認する。
func TestApplicationAccessAppliesTenantDefaultPolicy(t *testing.T) {
	ctx := context.Background()
	apps := appmemory.NewApplicationRepository()
	assignments := appmemory.NewApplicationAssignmentRepository()
	policies := signinpolicy.NewMemoryModule().ApplicationRepo
	defaults := signinpolicy.NewMemoryModule().DefaultRepo
	now := time.Now().UTC()
	app := &appdomain.Application{
		TenantID: tenancydomain.DefaultTenantID, ID: "app-1", Name: "App", Kind: appdomain.ApplicationFederated, Status: appdomain.ApplicationActive,
		Protocol:  &appdomain.ApplicationProtocol{Type: appdomain.ApplicationProtocolOIDC, ClientID: "c1"},
		CreatedAt: now, UpdatedAt: now,
	}
	if err := apps.Save(ctx, app); err != nil {
		t.Fatal(err)
	}
	if err := assignments.Save(ctx, &appdomain.ApplicationAssignment{
		TenantID: tenancydomain.DefaultTenantID, ApplicationID: "app-1", SubjectType: appdomain.AssignmentSubjectUser, SubjectID: "alice",
		Visibility: appdomain.AssignmentVisible, CreatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	// テナントデフォルトで MFA を要求。アプリ個別ポリシーは未設定。
	if err := defaults.Save(ctx, &policydomain.TenantDefaultSignInPolicy{
		TenantID: tenancydomain.DefaultTenantID, UpdatedAt: now,
		Rules: []policydomain.SignInRule{{RuleID: "def-1", Name: "MFA", Enabled: true, RequiredAuthn: policydomain.RequiredAuthnLevel{Strength: policydomain.RequiredAuthnMfa}}},
	}); err != nil {
		t.Fatal(err)
	}
	d := &appusecases.AccessGate{
		ApplicationRepo: apps, ApplicationAssignmentRepo: assignments,
		ApplicationSignInPolicyRepo: policies, DefaultSignInPolicyRepo: defaults,
	}
	singleFactor := &authdomain.AuthenticationContext{UserID: "alice", ACR: authdomain.ACRPassword, AMR: []string{"pwd"}}

	// 個別ポリシーが無ければデフォルトの MFA が適用される。
	decision, err := d.EvaluateApplicationAccess(ctx, tenancydomain.DefaultTenantID, appdomain.ApplicationProtocolOIDC, "c1", "alice", singleFactor, "")
	if err != nil {
		t.Fatal(err)
	}
	if !decision.StepUpRequired || decision.Allowed {
		t.Fatalf("default decision=%+v, want step-up required", decision)
	}

	// アプリ独自ポリシー (パスワードのみ) はデフォルトを上書きし、より弱くても適用される。
	if err := policies.Save(ctx, &policydomain.AppSignInPolicy{
		TenantID: tenancydomain.DefaultTenantID, ApplicationID: "app-1", UpdatedAt: now,
		Rules: []policydomain.SignInRule{{RuleID: "app-1", Name: "Password", Enabled: true, RequiredAuthn: policydomain.RequiredAuthnLevel{Strength: policydomain.RequiredAuthnPassword}}},
	}); err != nil {
		t.Fatal(err)
	}
	decision, err = d.EvaluateApplicationAccess(ctx, tenancydomain.DefaultTenantID, appdomain.ApplicationProtocolOIDC, "c1", "alice", singleFactor, "")
	if err != nil {
		t.Fatal(err)
	}
	if !decision.Allowed {
		t.Fatalf("override application decision=%+v, want allowed", decision)
	}
}

type groupsOf map[string][]string

func (g groupsOf) GroupIDsOfUser(_ context.Context, _, userID string) ([]string, error) {
	return g[userID], nil
}

type unreadableGroups struct{}

func (unreadableGroups) GroupIDsOfUser(context.Context, string, string) ([]string, error) {
	return nil, errors.New("group memberships unavailable")
}

//spec:covers REQ-APPLICATION-022: 有効なアプリケーションと本人か Group の割り当てだけで許可し、サインインポリシーは評価しない
func TestAllowsContinuedUseReadsStatusAndAssignments(t *testing.T) {
	ctx := context.Background()
	tenantID := tenancydomain.DefaultTenantID
	apps := appmemory.NewApplicationRepository()
	assignments := appmemory.NewApplicationAssignmentRepository()
	policies := signinpolicy.NewMemoryModule().ApplicationRepo
	now := time.Now().UTC()
	app := &appdomain.Application{
		TenantID: tenantID, ID: "app-1", Name: "MCP", Kind: appdomain.ApplicationFederated, Status: appdomain.ApplicationActive,
		Protocol:  &appdomain.ApplicationProtocol{Type: appdomain.ApplicationProtocolOIDC, ClientID: "c1"},
		CreatedAt: now, UpdatedAt: now,
	}
	if err := apps.Save(ctx, app); err != nil {
		t.Fatal(err)
	}
	for _, a := range []*appdomain.ApplicationAssignment{
		{TenantID: tenantID, ApplicationID: "app-1", SubjectType: appdomain.AssignmentSubjectUser, SubjectID: "alice", Visibility: appdomain.AssignmentHidden, CreatedAt: now},
		{TenantID: tenantID, ApplicationID: "app-1", SubjectType: appdomain.AssignmentSubjectGroup, SubjectID: "staff", Visibility: appdomain.AssignmentVisible, CreatedAt: now},
	} {
		if err := assignments.Save(ctx, a); err != nil {
			t.Fatal(err)
		}
	}
	// 使用時の確認は認証の文脈を持たないので、MFA を求めるポリシーがあっても許可を変えない。
	if err := policies.Save(ctx, &policydomain.AppSignInPolicy{
		TenantID: tenantID, ApplicationID: "app-1", UpdatedAt: now,
		Rules: []policydomain.SignInRule{{RuleID: "rule-1", Name: "MFA", Enabled: true, RequiredAuthn: policydomain.RequiredAuthnLevel{Strength: policydomain.RequiredAuthnMfa}}},
	}); err != nil {
		t.Fatal(err)
	}
	gate := &appusecases.AccessGate{
		ApplicationRepo: apps, ApplicationAssignmentRepo: assignments, ApplicationSignInPolicyRepo: policies,
		GroupMemberships: groupsOf{"bob": {"staff"}},
	}
	allows := func(t *testing.T, clientID, sub string, want bool) {
		t.Helper()
		got, err := gate.AllowsContinuedUse(ctx, tenantID, appdomain.ApplicationProtocolOIDC, clientID, sub)
		if err != nil || got != want {
			t.Fatalf("AllowsContinuedUse(%s, %s) = %v, %v; want %v", clientID, sub, got, err, want)
		}
	}

	allows(t, "c1", "alice", true)
	allows(t, "c1", "bob", true)
	allows(t, "c1", "carol", false)
	allows(t, "outside-catalog", "carol", true)

	app.Status = appdomain.ApplicationDisabled
	if err := apps.Save(ctx, app); err != nil {
		t.Fatal(err)
	}
	allows(t, "c1", "alice", false)
	app.Status = appdomain.ApplicationActive
	if err := apps.Save(ctx, app); err != nil {
		t.Fatal(err)
	}
	allows(t, "c1", "alice", true)

	gate.GroupMemberships = unreadableGroups{}
	if got, err := gate.AllowsContinuedUse(ctx, tenantID, appdomain.ApplicationProtocolOIDC, "c1", "alice"); err == nil || got {
		t.Fatalf("unreadable memberships = %v, %v; want an error and no permission", got, err)
	}
}
