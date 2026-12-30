package handlers_http_test

// Application の API アクセストークンが、スコープごとに何を通し何を拒むかを HTTP 境界で観測する。
//
// 粒度スコープの判定はルーティングと認証ミドルウェアに宿っており、use case からは見えない。
// ここではカタログの経路の登録をそのまま通し、拒否のたびに保存先を読み直して、拒否が防いだ
// 効果まで確かめる。トークンの発行と検証は ApiTokens が持つので、提示したトークンの記録は
// testing_http のダブルが返す。トークンのテナントへの束縛（EX-APPLICATION-003-02、
// EX-APPLICATION-004-03）は ApiTokens の照合に依るので、組み立て地点のテストが確かめる。

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	"github.com/ambi/idmagic/idmagic/shared/clock"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	apitokendomain "github.com/ambi/idmagic/idmagic/apitoken/domain"
	"github.com/ambi/idmagic/idmagic/application"
	appdomain "github.com/ambi/idmagic/idmagic/application/domain"
	"github.com/ambi/idmagic/idmagic/idmanagement"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	groupdomain "github.com/ambi/idmagic/idmagic/idmanagement/group/domain"
	groupports "github.com/ambi/idmagic/idmagic/idmanagement/group/ports"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	"github.com/ambi/idmagic/idmagic/oauth2"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	"github.com/ambi/idmagic/idmagic/shared/http/testing_http"
	"github.com/ambi/idmagic/idmagic/signinpolicy"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

const tokenStackIssuer = "http://idp.test"

var (
	tokenAdminID = rows.ID("admin-1")
	tokenUserID  = rows.ID("user-1")
	// tokenOtherTenantID は、別テナントの主体を置くテナントである。
	tokenOtherTenantID = rows.ID("other-tenant")
)

// assignedApplicationID と unassignedApplicationID は、seedAssignedApplication が置く 2 つの
// Application である。「自分のものだけが返る」は、返らないものが存在しなければ観測できない。
var (
	assignedApplicationID   = rows.ID("mine")
	unassignedApplicationID = rows.ID("not-mine")
)

// tokenStack は、カタログの経路と、API アクセストークンの記録と、観測する保存先を持つ。
type tokenStack struct {
	e            http.Handler
	identities   *testing_http.Identities
	applications application.Module
	policies     signinpolicy.Module
	users        userports.UserRepository
	groups       groupports.GroupRepository
	events       *recordedEvents
}

func newTokenStack(t *testing.T) *tokenStack {
	t.Helper()
	identities := testing_http.NewIdentities()
	identities.AddPrincipal(tokenAdminID, tenancydomain.DefaultTenantID, "admin")
	// アカウント API は、トークンの宛先に要求先レルムの発行者識別子を求める。
	identities.UseAudience(tokenStackIssuer + "/realms/" + tenancydomain.DefaultRealm)
	idm := idmModule(t)
	now := clock.Now()
	// アカウント API はトークンの主体を IdManagement の利用者として引き直すので、トークンの
	// 主体も利用者として置く。
	for _, id := range []string{tokenAdminID, tokenUserID} {
		if err := testing_put.User(context.Background(), idm.UserRepo, &userdomain.User{
			ID: id, TenantID: tenancydomain.DefaultTenantID, PreferredUsername: id,
			Lifecycle: userdomain.UserLifecycle{Status: idmdomain.UserStatusActive}, CreatedAt: now, UpdatedAt: now,
		}); err != nil {
			t.Fatal(err)
		}
	}
	stack := &tokenStack{
		identities:   identities,
		applications: applications(t),
		policies:     signInPolicies(t),
		users:        idm.UserRepo,
		groups:       idm.GroupRepo,
		events:       &recordedEvents{},
	}
	stack.e = newCatalogServer(t, catalogServer{
		Issuer: tokenStackIssuer, Emit: stack.events.record,
		Application:  stack.applications,
		SignInPolicy: stack.policies,
		Saml:         samlModule(t),
		OAuth2:       oauth2.Module{ClientRepo: oauth2Module(t).ClientRepo},
		WsFederation: wsfedModule(t),
		IdManagement: idmanagement.Module{UserRepo: idm.UserRepo, GroupRepo: idm.GroupRepo},
		Identities:   identities,
	})
	return stack
}

// realmContext は、default レルムの要求として保存先を読み書きする文脈である。
func (s *tokenStack) realmContext() context.Context {
	prefix := "/realms/" + tenancydomain.DefaultRealm
	tenant := &tenancydomain.Tenant{
		ID: tenancydomain.DefaultTenantID, Realm: tenancydomain.DefaultRealm,
		Status: tenancydomain.TenantStatusActive,
	}
	return tenantports.WithTenant(context.Background(), tenant, tokenStackIssuer+prefix, prefix)
}

// issue は default レルムの管理者の API アクセストークンを置く。
func (s *tokenStack) issue(scope apitokendomain.Scope) string {
	return s.identities.IssueApiToken(tokenAdminID, string(scope))
}

func (s *tokenStack) request(t *testing.T, method, path, token string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var payload bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&payload).Encode(body); err != nil {
			t.Fatalf("encode request body: %v", err)
		}
	}
	request := httptest.NewRequest(method, tokenStackIssuer+path, &payload)
	request.Header.Set("Authorization", "Bearer "+token)
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	recorder := httptest.NewRecorder()
	s.e.ServeHTTP(recorder, request)
	return recorder
}

// seedAssignedApplication は、トークンが固定する利用者へ割り当て済みの Application を 1 つと、
// 同じテナントに割り当てのない Application を 1 つ置く。
func (s *tokenStack) seedAssignedApplication(t *testing.T) {
	t.Helper()
	ctx := s.realmContext()
	now := clock.Now()
	for _, id := range []string{assignedApplicationID, unassignedApplicationID} {
		if err := s.applications.Repo.Create(ctx, &appdomain.Application{
			TenantID: tenancydomain.DefaultTenantID, ID: id, Name: id,
			Kind: appdomain.ApplicationWeblink, Status: appdomain.ApplicationActive,
			LaunchURL: "https://" + id + ".example", CreatedAt: now, UpdatedAt: now,
		}); err != nil {
			t.Fatalf("seed application %s: %v", id, err)
		}
	}
	if err := s.applications.AssignmentRepo.Replace(ctx, &appdomain.ApplicationAssignment{
		TenantID: tenancydomain.DefaultTenantID, ApplicationID: assignedApplicationID,
		SubjectType: appdomain.AssignmentSubjectUser, SubjectID: tokenAdminID,
		Visibility: appdomain.AssignmentVisible, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("seed assignment: %v", err)
	}
}

func (s *tokenStack) seedOrdering(t *testing.T, applicationIDs ...string) {
	t.Helper()
	if err := s.applications.OrderingRepo.Replace(s.realmContext(), &appdomain.ApplicationOrdering{
		UserID: tokenAdminID, ApplicationIDs: applicationIDs,
		CreatedAt: clock.Now(), UpdatedAt: clock.Now(),
	}); err != nil {
		t.Fatalf("seed ordering: %v", err)
	}
}

func (s *tokenStack) storedOrdering(t *testing.T) *appdomain.ApplicationOrdering {
	t.Helper()
	stored, err := s.applications.OrderingRepo.Get(context.Background(), tenancydomain.DefaultTenantID, tokenAdminID)
	if err != nil {
		t.Fatalf("read ordering: %v", err)
	}
	return stored
}

func applicationProblemType(t *testing.T, body []byte) string {
	t.Helper()
	var problem support.Problem
	if err := json.Unmarshal(body, &problem); err != nil {
		t.Fatalf("decode problem: %v; body=%s", err, body)
	}
	return problem.Type
}

// アプリケーションと保存済みの順序だけを返し、account:write は自分の順序を保存する。
//
//spec:covers REQ-APPLICATION-003, EX-APPLICATION-003-01: account:read は自分に割り当てられた
func TestAccountScopesReadAndWriteOnlyTheCallersOwnApplications(t *testing.T) {
	t.Parallel()
	s := newTokenStack(t)
	s.seedAssignedApplication(t)
	s.seedOrdering(t, assignedApplicationID)

	readOnly := s.issue(apitokendomain.ScopeAccountRead)

	listed := s.request(t, http.MethodGet, "/realms/default/api/account/v1/applications", readOnly, nil)
	if listed.Code != http.StatusOK {
		t.Fatalf("list status=%d body=%s, want 200", listed.Code, listed.Body.String())
	}
	var listBody struct {
		Applications []struct {
			ID string `json:"id"`
		} `json:"applications"`
	}
	if err := json.Unmarshal(listed.Body.Bytes(), &listBody); err != nil {
		t.Fatalf("decode list: %v; body=%s", err, listed.Body.String())
	}
	if len(listBody.Applications) != 1 || listBody.Applications[0].ID != assignedApplicationID {
		t.Fatalf("list returned %+v, want only the assigned application", listBody.Applications)
	}

	order := s.request(t, http.MethodGet, "/realms/default/api/account/v1/applications/order", readOnly, nil)
	if order.Code != http.StatusOK {
		t.Fatalf("order status=%d body=%s, want 200", order.Code, order.Body.String())
	}
	var orderBody struct {
		ApplicationIDs []string `json:"application_ids"`
	}
	if err := json.Unmarshal(order.Body.Bytes(), &orderBody); err != nil {
		t.Fatalf("decode order: %v; body=%s", err, order.Body.String())
	}
	if len(orderBody.ApplicationIDs) != 1 || orderBody.ApplicationIDs[0] != assignedApplicationID {
		t.Fatalf("order returned %v, want the saved order", orderBody.ApplicationIDs)
	}

	writable := s.issue(apitokendomain.ScopeAccountWrite)
	saved := s.request(t, http.MethodPut, "/realms/default/api/account/v1/applications/order", writable,
		map[string]any{"application_ids": []string{assignedApplicationID}})
	if saved.Code != http.StatusOK && saved.Code != http.StatusNoContent {
		t.Fatalf("save order status=%d body=%s", saved.Code, saved.Body.String())
	}
	// 応答は use case の戻り値から組み立てられる。保存されたかどうかは読み直して見る。
	stored := s.storedOrdering(t)
	if stored == nil || len(stored.ApplicationIDs) != 1 || stored.ApplicationIDs[0] != assignedApplicationID {
		t.Fatalf("stored ordering %+v, want the caller's own order", stored)
	}
}

// 順序の保存は 403 で拒否され、保存済みの順序は書き換わらない。
//
//spec:covers REQ-APPLICATION-003, EX-APPLICATION-003-03: account:read だけのトークンによる
func TestAccountReadScopeAloneCannotSaveTheApplicationOrder(t *testing.T) {
	t.Parallel()
	s := newTokenStack(t)
	s.seedAssignedApplication(t)
	s.seedOrdering(t, assignedApplicationID)

	readOnly := s.issue(apitokendomain.ScopeAccountRead)
	refused := s.request(t, http.MethodPut, "/realms/default/api/account/v1/applications/order", readOnly,
		map[string]any{"application_ids": []string{unassignedApplicationID}})

	if refused.Code != http.StatusForbidden {
		t.Fatalf("status=%d body=%s, want 403", refused.Code, refused.Body.String())
	}
	if got := applicationProblemType(t, refused.Body.Bytes()); got != "urn:idmagic:error:insufficient_scope" {
		t.Fatalf("problem type=%q, want the insufficient_scope refusal", got)
	}
	stored := s.storedOrdering(t)
	if stored == nil || len(stored.ApplicationIDs) != 1 || stored.ApplicationIDs[0] != assignedApplicationID {
		t.Fatalf("ordering changed after refusal: %+v", stored)
	}
}

// applications:write は作成と削除を、settings:read と settings:write はテナントの
// デフォルトサインインポリシーの対応種別だけを通す。
//
//spec:covers REQ-APPLICATION-004, EX-APPLICATION-004-01: applications:read は参照だけを、
func TestApplicationAdminScopesAllowTheOperationsTheyName(t *testing.T) {
	t.Parallel()
	s := newTokenStack(t)
	s.seedAssignedApplication(t)

	read := s.issue(apitokendomain.ScopeApplicationsRead)
	for _, path := range []string{
		"/realms/default/api/admin/v1/applications",
		"/realms/default/api/admin/v1/application-categories",
		"/realms/default/api/admin/v1/applications/" + assignedApplicationID + "/assignments",
	} {
		response := s.request(t, http.MethodGet, path, read, nil)
		if response.Code != http.StatusOK {
			t.Fatalf("GET %s status=%d body=%s, want 200", path, response.Code, response.Body.String())
		}
	}

	write := s.issue(apitokendomain.ScopeApplicationsWrite)
	created := s.request(t, http.MethodPost, "/realms/default/api/admin/v1/applications", write,
		map[string]any{"name": "Created", "type": "weblink", "launch_url": "https://created.example"})
	if created.Code != http.StatusCreated {
		t.Fatalf("create status=%d body=%s, want 201", created.Code, created.Body.String())
	}
	var createdBody struct {
		Application struct {
			ID string `json:"id"`
		} `json:"application"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &createdBody); err != nil {
		t.Fatalf("decode create: %v; body=%s", err, created.Body.String())
	}
	// 応答が 201 でも保存されたとは限らない。作成した id を保存先から読み直す。
	saved, err := s.applications.Repo.FindByID(context.Background(), tenancydomain.DefaultTenantID, createdBody.Application.ID)
	if err != nil || saved == nil {
		t.Fatalf("created application not stored: %v", err)
	}

	deleted := s.request(t, http.MethodDelete,
		"/realms/default/api/admin/v1/applications/"+createdBody.Application.ID, write, nil)
	if deleted.Code != http.StatusNoContent && deleted.Code != http.StatusOK {
		t.Fatalf("delete status=%d body=%s", deleted.Code, deleted.Body.String())
	}
	gone, err := s.applications.Repo.FindByID(context.Background(), tenancydomain.DefaultTenantID, createdBody.Application.ID)
	if err != nil {
		t.Fatalf("read after delete: %v", err)
	}
	if gone != nil {
		t.Fatalf("application still stored after delete: %+v", gone)
	}

	settingsRead := s.issue(apitokendomain.ScopeSettingsRead)
	policy := s.request(t, http.MethodGet, "/realms/default/api/admin/v1/default-sign-in-policy", settingsRead, nil)
	if policy.Code != http.StatusOK {
		t.Fatalf("read default policy status=%d body=%s, want 200", policy.Code, policy.Body.String())
	}

	settingsWrite := s.issue(apitokendomain.ScopeSettingsWrite)
	updated := s.request(t, http.MethodPut, "/realms/default/api/admin/v1/default-sign-in-policy", settingsWrite,
		map[string]any{"rules": []map[string]any{
			{"name": "MFA", "enabled": true, "required_authn": map[string]any{"strength": "mfa"}},
		}})
	if updated.Code != http.StatusOK && updated.Code != http.StatusNoContent {
		t.Fatalf("update default policy status=%d body=%s", updated.Code, updated.Body.String())
	}
	storedPolicy, err := s.policies.DefaultRepo.Get(context.Background(), tenancydomain.DefaultTenantID)
	if err != nil || storedPolicy == nil || len(storedPolicy.Rules) != 1 {
		t.Fatalf("default policy not stored: policy=%+v err=%v", storedPolicy, err)
	}
}

// Application の作成は 403 で拒否され、Application は 1 つも増えない。
//
//spec:covers REQ-APPLICATION-004, EX-APPLICATION-004-02: applications:read だけのトークンによる
func TestApplicationsReadScopeAloneCannotChangeAnApplication(t *testing.T) {
	t.Parallel()
	s := newTokenStack(t)
	s.seedAssignedApplication(t)

	read := s.issue(apitokendomain.ScopeApplicationsRead)
	refused := s.request(t, http.MethodPost, "/realms/default/api/admin/v1/applications", read,
		map[string]any{"name": "Refused", "type": "weblink", "launch_url": "https://refused.example"})

	if refused.Code != http.StatusForbidden {
		t.Fatalf("status=%d body=%s, want 403", refused.Code, refused.Body.String())
	}
	if got := applicationProblemType(t, refused.Body.Bytes()); got != "urn:idmagic:error:insufficient_scope" {
		t.Fatalf("problem type=%q, want the insufficient_scope refusal", got)
	}
	applications, err := s.applications.Repo.ListAll(context.Background(), tenancydomain.DefaultTenantID)
	if err != nil {
		t.Fatalf("list applications: %v", err)
	}
	if len(applications) != 2 {
		t.Fatalf("application count=%d after refusal, want the 2 seeded ones", len(applications))
	}
}

//spec:covers REQ-APPLICATION-007, EX-APPLICATION-007-02: 同じテナントに実在する User と Group だけを割り当て、存在しない主体と別テナントの主体は割当もイベントも残さず拒否する。
func TestApplicationAssignmentAcceptsOnlyExistingTenantSubjects(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		subjectType appdomain.AssignmentSubjectType
		subjectID   string
		seed        func(*testing.T, *tokenStack)
		wantStatus  int
	}{
		{name: "existing user", subjectType: appdomain.AssignmentSubjectUser, subjectID: tokenUserID, wantStatus: http.StatusCreated},
		{
			name: "existing group", subjectType: appdomain.AssignmentSubjectGroup, subjectID: rows.ID("group-1"),
			seed: func(t *testing.T, s *tokenStack) {
				t.Helper()
				if err := testing_put.Group(t.Context(), s.groups, &groupdomain.Group{ID: rows.ID("group-1"), TenantID: tenancydomain.DefaultTenantID, Name: "Group 1", CreatedAt: clock.Now(), UpdatedAt: clock.Now()}); err != nil {
					t.Fatalf("seed group: %v", err)
				}
			},
			wantStatus: http.StatusCreated,
		},
		{name: "missing user", subjectType: appdomain.AssignmentSubjectUser, subjectID: rows.ID("missing-user"), wantStatus: http.StatusBadRequest},
		{name: "missing group", subjectType: appdomain.AssignmentSubjectGroup, subjectID: rows.ID("missing-group"), wantStatus: http.StatusBadRequest},
		{
			name: "foreign user", subjectType: appdomain.AssignmentSubjectUser, subjectID: rows.ID("foreign-user"),
			seed: func(t *testing.T, s *tokenStack) {
				t.Helper()
				if err := testing_put.User(context.Background(), s.users, &userdomain.User{
					ID: rows.ID("foreign-user"), TenantID: tokenOtherTenantID, PreferredUsername: "foreign-user",
					Lifecycle: userdomain.UserLifecycle{Status: idmdomain.UserStatusActive}, CreatedAt: clock.Now(), UpdatedAt: clock.Now(),
				}); err != nil {
					t.Fatalf("seed foreign user: %v", err)
				}
			},
			wantStatus: http.StatusBadRequest,
		},
		{
			name: "foreign group", subjectType: appdomain.AssignmentSubjectGroup, subjectID: rows.ID("foreign-group"),
			seed: func(t *testing.T, s *tokenStack) {
				t.Helper()
				if err := testing_put.Group(t.Context(), s.groups, &groupdomain.Group{ID: rows.ID("foreign-group"), TenantID: tokenOtherTenantID, Name: "Foreign Group", CreatedAt: clock.Now(), UpdatedAt: clock.Now()}); err != nil {
					t.Fatalf("seed foreign group: %v", err)
				}
			},
			wantStatus: http.StatusBadRequest,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			s := newTokenStack(t)
			applicationID := rows.ID("assignment-app")
			now := clock.Now()
			if err := s.applications.Repo.Create(context.Background(), &appdomain.Application{
				TenantID: tenancydomain.DefaultTenantID, ID: applicationID, Name: "Assignment App",
				Kind: appdomain.ApplicationWeblink, Status: appdomain.ApplicationActive,
				LaunchURL: "https://assignment.example", CreatedAt: now, UpdatedAt: now,
			}); err != nil {
				t.Fatalf("seed application: %v", err)
			}
			if test.seed != nil {
				test.seed(t, s)
			}
			token := s.issue(apitokendomain.ScopeApplicationsWrite)

			response := s.request(t, http.MethodPost,
				"/realms/default/api/admin/v1/applications/"+applicationID+"/assignments", token,
				map[string]any{"subject_type": test.subjectType, "subject_id": test.subjectID})

			if response.Code != test.wantStatus {
				t.Fatalf("status=%d body=%s, want %d", response.Code, response.Body.String(), test.wantStatus)
			}
			assignments, err := s.applications.AssignmentRepo.ListByApplication(context.Background(), tenancydomain.DefaultTenantID, applicationID)
			if err != nil {
				t.Fatalf("read assignments: %v", err)
			}
			if test.wantStatus == http.StatusCreated {
				if len(assignments) != 1 || assignments[0].SubjectID != test.subjectID {
					t.Fatalf("assignments=%+v, want saved subject %q", assignments, test.subjectID)
				}
				if !s.events.contains("ApplicationAssigned") {
					t.Fatalf("ApplicationAssigned が発行されていない: %v", s.events.types())
				}
				return
			}
			if got := applicationProblemType(t, response.Body.Bytes()); got != "urn:idmagic:error:invalid_request" {
				t.Fatalf("problem type=%q, want invalid_request", got)
			}
			if len(assignments) != 0 {
				t.Fatalf("refused assignment was saved: %+v", assignments)
			}
			if s.events.contains("ApplicationAssigned") {
				t.Fatalf("拒否した割り当てが ApplicationAssigned を発行した: %v", s.events.types())
			}
		})
	}
}
