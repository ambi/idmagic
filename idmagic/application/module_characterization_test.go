package application_test

// Application が組み立てる割り当てのゲートと表示名の解決のうち、規範 ID を引くテストが
// 固定していない分岐を、`Module` の公開メソッドを境界にして固定する特性化テストである。
// ゲートと解決器の型をどこへ置いても、`Module.Gate` と `Module.ClientDisplayNames` から
// 呼べる操作は変わらないので、判定の結果は書式化した値で比べる。

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	"github.com/ambi/idmagic/idmagic/signinpolicy"
	policydomain "github.com/ambi/idmagic/idmagic/signinpolicy/domain"
	policyports "github.com/ambi/idmagic/idmagic/signinpolicy/ports"

	"github.com/ambi/idmagic/idmagic/idmanagement"
	groupports "github.com/ambi/idmagic/idmagic/idmanagement/group/ports"

	"github.com/ambi/idmagic/idmagic/application"
	appdomain "github.com/ambi/idmagic/idmagic/application/domain"
	appports "github.com/ambi/idmagic/idmagic/application/ports"
	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	groupdomain "github.com/ambi/idmagic/idmagic/idmanagement/group/domain"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

var errCharacterizedStore = errors.New("characterized store failure")

type faultyApplications struct {
	appports.ApplicationRepository
	findErr error
}

func (r *faultyApplications) FindByProtocol(
	ctx context.Context, tenantID string, protocol appdomain.ApplicationProtocolType, key string,
) (*appdomain.Application, error) {
	if r.findErr != nil {
		return nil, r.findErr
	}
	return r.ApplicationRepository.FindByProtocol(ctx, tenantID, protocol, key)
}

type faultyAssignments struct {
	appports.AssignmentRepository
	listErr error
}

func (r *faultyAssignments) ListBySubjects(
	ctx context.Context, tenantID string, subjects []appports.SubjectRef,
) ([]*appdomain.ApplicationAssignment, error) {
	if r.listErr != nil {
		return nil, r.listErr
	}
	return r.AssignmentRepository.ListBySubjects(ctx, tenantID, subjects)
}

type faultySignInPolicies struct {
	policyports.SignInPolicyRepository
	getErr error
}

func (r *faultySignInPolicies) Get(ctx context.Context, tenantID, applicationID string) (*policydomain.AppSignInPolicy, error) {
	if r.getErr != nil {
		return nil, r.getErr
	}
	return r.SignInPolicyRepository.Get(ctx, tenantID, applicationID)
}

type faultyDefaultSignInPolicies struct {
	policyports.DefaultSignInPolicyRepository
	getErr error
}

func (r *faultyDefaultSignInPolicies) Get(ctx context.Context, tenantID string) (*policydomain.TenantDefaultSignInPolicy, error) {
	if r.getErr != nil {
		return nil, r.getErr
	}
	return r.DefaultSignInPolicyRepository.Get(ctx, tenantID)
}

type faultyGroups struct {
	groupports.GroupRepository
	listErr error
}

func (r *faultyGroups) ListGroupsByUser(ctx context.Context, tenantID, userID string) ([]*groupdomain.Group, error) {
	if r.listErr != nil {
		return nil, r.listErr
	}
	return r.GroupRepository.ListGroupsByUser(ctx, tenantID, userID)
}

type gateFixture struct {
	apps        *faultyApplications
	assignments *faultyAssignments
	policies    *faultySignInPolicies
	defaults    *faultyDefaultSignInPolicies
	groups      *faultyGroups
	module      application.Module
}

// newGateFixture は "c1" で OIDC に結んだ有効なアプリを置き、alice を直接割り当てる。
func newGateFixture(t *testing.T) *gateFixture {
	t.Helper()
	ctx := context.Background()
	now := time.Now().UTC()
	linked := linkedModule(t, "c1")
	f := &gateFixture{
		apps:        &faultyApplications{ApplicationRepository: linked.Repo},
		assignments: &faultyAssignments{AssignmentRepository: linked.AssignmentRepo},
		policies:    &faultySignInPolicies{SignInPolicyRepository: signinpolicy.NewPostgresModule(rows.Isolated(t)).ApplicationRepo},
		defaults:    &faultyDefaultSignInPolicies{DefaultSignInPolicyRepository: signinpolicy.NewPostgresModule(rows.Isolated(t)).DefaultRepo},
		groups:      &faultyGroups{GroupRepository: idmanagement.NewPostgresModule(rows.Isolated(t)).GroupRepo},
	}
	if err := f.apps.Create(ctx, &appdomain.Application{
		TenantID: tenancydomain.DefaultTenantID, ID: rows.ID("app-1"), Name: "Payroll",
		Kind: appdomain.ApplicationFederated, Status: appdomain.ApplicationActive,
		Protocol:  &appdomain.ApplicationProtocol{Type: appdomain.ApplicationProtocolOIDC, ClientID: "c1"},
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := f.assignments.Replace(ctx, &appdomain.ApplicationAssignment{
		TenantID: tenancydomain.DefaultTenantID, ApplicationID: rows.ID("app-1"), SubjectType: appdomain.AssignmentSubjectUser,
		SubjectID: rows.ID("alice"), Visibility: appdomain.AssignmentVisible, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	f.module = application.Module{
		Repo: f.apps, AssignmentRepo: f.assignments,
	}
	return f
}

func (f *gateFixture) evaluate(t *testing.T) (string, error) {
	t.Helper()
	decision, err := f.module.Gate(f.groups, f.policies, f.defaults, nil).EvaluateApplicationAccess(
		context.Background(), tenancydomain.DefaultTenantID, appdomain.ApplicationProtocolOIDC, "c1", rows.ID("alice"),
		&authdomain.AuthenticationContext{UserID: rows.ID("alice"), AMR: []string{"pwd"}}, "",
	)
	return fmt.Sprintf("%+v", decision), err
}

func TestCharacterizeApplicationGateDecision(t *testing.T) {
	cases := []struct {
		name      string
		configure func(*gateFixture)
		want      string
	}{
		{
			name:      "assigned subject",
			configure: func(*gateFixture) {},
			want:      "{Allowed:true StepUpRequired:false ApplicationID:" + rows.ID("app-1") + " Reason: TrustedDeviceAllowed:false EnrollmentAllowed:false PasswordChangeRequired:false}",
		},
		{
			name: "disabled application",
			configure: func(f *gateFixture) {
				_, _ = f.apps.Update(context.Background(), tenancydomain.DefaultTenantID, rows.ID("app-1"), func(app *appdomain.Application) (*appdomain.Application, error) {
					app.Status = appdomain.ApplicationDisabled
					return app, nil
				})
			},
			want: "{Allowed:false StepUpRequired:false ApplicationID:" + rows.ID("app-1") + " Reason:application is disabled TrustedDeviceAllowed:false EnrollmentAllowed:false PasswordChangeRequired:false}",
		},
		{
			name:      "assignments are not wired",
			configure: func(f *gateFixture) { f.module.AssignmentRepo = nil },
			want:      "{Allowed:false StepUpRequired:false ApplicationID:" + rows.ID("app-1") + " Reason:application assignments are unavailable TrustedDeviceAllowed:false EnrollmentAllowed:false PasswordChangeRequired:false}",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newGateFixture(t)
			tc.configure(f)
			got, err := f.evaluate(t)
			if err != nil || got != tc.want {
				t.Fatalf("decision=%s err=%v, want %s", got, err, tc.want)
			}
		})
	}
}

func TestCharacterizeApplicationGatePropagatesStoreFailures(t *testing.T) {
	cases := map[string]func(*gateFixture){
		"application lookup":    func(f *gateFixture) { f.apps.findErr = errCharacterizedStore },
		"group lookup":          func(f *gateFixture) { f.groups.listErr = errCharacterizedStore },
		"assignment lookup":     func(f *gateFixture) { f.assignments.listErr = errCharacterizedStore },
		"application policy":    func(f *gateFixture) { f.policies.getErr = errCharacterizedStore },
		"tenant default policy": func(f *gateFixture) { f.defaults.getErr = errCharacterizedStore },
	}
	for name, configure := range cases {
		t.Run(name, func(t *testing.T) {
			f := newGateFixture(t)
			configure(f)
			got, err := f.evaluate(t)
			if !errors.Is(err, errCharacterizedStore) || got != "{Allowed:false StepUpRequired:false ApplicationID: Reason: TrustedDeviceAllowed:false EnrollmentAllowed:false PasswordChangeRequired:false}" {
				t.Fatalf("decision=%s err=%v, want the store failure", got, err)
			}
		})
	}
}

type countingClients struct {
	OAuth2ClientRepository appports.ClientNames
	lookups                int
}

func (r *countingClients) FindClientName(ctx context.Context, tenantID, clientID string) (*string, error) {
	r.lookups++
	return r.OAuth2ClientRepository.FindClientName(ctx, tenantID, clientID)
}

func TestCharacterizeClientDisplayNamesResolveEachClientOnce(t *testing.T) {
	clients := &countingClients{OAuth2ClientRepository: fixedClientNames{}}
	module := linkedModule(t)
	names := module.ClientDisplayNames(clients).ResolveAll(
		context.Background(), tenancydomain.DefaultTenantID, []string{"a", "b", "a"},
	)
	if got := fmt.Sprintf("%v lookups=%d", names, clients.lookups); got != "map[a:a b:b] lookups=2" {
		t.Fatalf("got %s", got)
	}
}
