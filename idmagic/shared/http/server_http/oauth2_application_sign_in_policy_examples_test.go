package server_http_test

// Application ごとのサインインポリシー (REQ-APPLICATION-009) と、テナントデフォルトの
// サインインポリシー (REQ-APPLICATION-010) の強制点は OAuth2.Authorize である。
// 保存の側は idmagic/application が持ち、ここは「保存した規則がフェデレーションの可否を
// 実際に変えるか」だけを観測する。

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/signinpolicy/testing_signinpolicy"

	testapps "github.com/ambi/idmagic/idmagic/application/testing_applications"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	"github.com/ambi/idmagic/idmagic/signinpolicy"
	policydomain "github.com/ambi/idmagic/idmagic/signinpolicy/domain"

	"github.com/ambi/idmagic/idmagic/application"
	appdomain "github.com/ambi/idmagic/idmagic/application/domain"
	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	httpadapter "github.com/ambi/idmagic/idmagic/shared/http/server_http"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	policyports "github.com/ambi/idmagic/idmagic/signinpolicy/ports"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"

	"github.com/labstack/echo/v5"
)

const signInPolicyApplicationID = "db778ed9-18d6-47c2-9a08-49436e38e06a"

// signInPolicyStack は、割り当て済みの Application 1 つと、同意済みのグラントを持つ
// 認可経路を建てる。サインインポリシーの保存先は呼び出し側が書き換えられるように返す。
func signInPolicyStack(t *testing.T) (
	*echo.Echo, *[]spec.DomainEvent,
	policyports.SignInPolicyRepository, policyports.DefaultSignInPolicyRepository,
) {
	t.Helper()
	now := time.Now().UTC()
	authn := &authdomain.AuthenticationContext{
		UserID: rows.ID("user_alice"), AuthTime: now.Unix(), AMR: []string{"pwd"},
	}
	applications := appModule(t).Repo
	assignments := appModule(t).AssignmentRepo
	policies := signinpolicy.NewPostgresModule(rows.Isolated(t)).ApplicationRepo
	defaults := signinpolicy.NewPostgresModule(rows.Isolated(t)).DefaultRepo
	testapps.SeedUnlinked(t, rows.Isolated(t), &appdomain.Application{
		TenantID: tenancydomain.DefaultTenantID, ID: signInPolicyApplicationID, Name: "Policy application",
		Kind: appdomain.ApplicationFederated, Status: appdomain.ApplicationActive,
		Protocol:  &appdomain.ApplicationProtocol{Type: appdomain.ApplicationProtocolOIDC, ClientID: authClientID},
		CreatedAt: now, UpdatedAt: now,
	})
	if err := assignments.Replace(context.Background(), &appdomain.ApplicationAssignment{
		TenantID: tenancydomain.DefaultTenantID, ApplicationID: signInPolicyApplicationID,
		SubjectType: appdomain.AssignmentSubjectUser, SubjectID: authn.UserID,
		Visibility: appdomain.AssignmentVisible, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("seed assignment: %v", err)
	}
	granted := &oauthdomain.Consent{
		UserID: authn.UserID, ClientID: authClientID,
		Scopes:    []string{"openid", "profile"},
		State:     oauthdomain.ConsentGranted,
		GrantedAt: now, ExpiresAt: now.Add(time.Hour),
	}
	e, emitted := newAuthorizeTestServer(t, authn, granted, func(deps *httpadapter.Deps) {
		deps.Application = application.Module{
			Repo: applications, AssignmentRepo: assignments,
		}
		deps.SignInPolicy = signinpolicy.Module{ApplicationRepo: policies, DefaultRepo: defaults}
	})
	linkOIDCApplication(t, signInPolicyApplicationID, authClientID)
	return e, emitted, policies, defaults
}

func mfaRequiredRule(condition policydomain.AccessCondition) policydomain.SignInRule {
	return policydomain.SignInRule{
		RuleID: "mfa", Name: "MFA", Enabled: true,
		RequiredAuthn: policydomain.RequiredAuthnLevel{Strength: policydomain.RequiredAuthnMfa},
		Condition:     condition,
	}
}

func emittedTypes(events *[]spec.DomainEvent) []string {
	types := make([]string, 0, len(*events))
	for _, event := range *events {
		types = append(types, event.EventType())
	}
	return types
}

func hasEvent(events *[]spec.DomainEvent, want string) bool {
	return strings.Contains(strings.Join(emittedTypes(events), " "), want)
}

//spec:covers REQ-APPLICATION-009, EX-APPLICATION-009-01: MFA 必須の Application ポリシーがトークン発行の前に評価され、単要素セッションには認可コードが出ず AppStepUpRequired が発行されること。ポリシーの保存と AppSignInPolicyUpdated は TestUpdateAppSignInPolicyEmitsItsEvent が固定する。
func TestAppSignInPolicyIsEvaluatedBeforeTheAuthorizationCodeIsIssued(t *testing.T) {
	e, emitted, policies, _ := signInPolicyStack(t)

	// ポリシーが無い間は同じ要求でコードが出る。強制点が効いていることは、
	// 「出ていたものが出なくなる」でしか観測できない。
	allowed := runAuthorize(t, e, authorizeQuery(url.Values{}))
	if !strings.Contains(allowed.Header().Get("Location"), "code=") {
		t.Fatalf("baseline must issue a code: status=%d location=%q",
			allowed.Code, allowed.Header().Get("Location"))
	}

	now := time.Now().UTC()
	if err := testing_signinpolicy.PutApplication(context.Background(), policies, &policydomain.AppSignInPolicy{
		TenantID: tenancydomain.DefaultTenantID, ApplicationID: signInPolicyApplicationID,
		Rules:     []policydomain.SignInRule{mfaRequiredRule(policydomain.AccessCondition{})},
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("save policy: %v", err)
	}

	refused := runAuthorize(t, e, authorizeQuery(url.Values{}))
	location := refused.Header().Get("Location")
	if strings.Contains(location, "code=") {
		t.Fatalf("single-factor session must not receive a code: location=%q", location)
	}
	if !hasEvent(emitted, "AppStepUpRequired") {
		t.Fatalf("events=%v, want AppStepUpRequired", emittedTypes(emitted))
	}
}

//spec:covers REQ-APPLICATION-009, EX-APPLICATION-009-03: 許可 CIDR に含まれないクライアント IP のフェデレーションを拒否し、認可コードを出さず AppAccessDeniedByPolicy を発行すること。
func TestSignInPolicyRefusesAClientIPOutsideTheAllowedCIDR(t *testing.T) {
	e, emitted, policies, _ := signInPolicyStack(t)

	now := time.Now().UTC()
	if err := testing_signinpolicy.PutApplication(context.Background(), policies, &policydomain.AppSignInPolicy{
		TenantID: tenancydomain.DefaultTenantID, ApplicationID: signInPolicyApplicationID,
		Rules: []policydomain.SignInRule{{
			RuleID: "network", Name: "Office only", Enabled: true,
			RequiredAuthn: policydomain.RequiredAuthnLevel{Strength: policydomain.RequiredAuthnPassword},
			Condition:     policydomain.AccessCondition{NetworkAllowCIDRs: []string{"10.10.0.0/16"}},
		}},
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("save policy: %v", err)
	}

	refused := runAuthorize(t, e, authorizeQuery(url.Values{}))
	location := refused.Header().Get("Location")
	if strings.Contains(location, "code=") {
		t.Fatalf("a client outside the allowed CIDR must not receive a code: location=%q", location)
	}
	if !strings.Contains(location, "error=access_denied") {
		t.Fatalf("location=%q, want access_denied", location)
	}
	if !hasEvent(emitted, "AppAccessDeniedByPolicy") {
		t.Fatalf("events=%v, want AppAccessDeniedByPolicy", emittedTypes(emitted))
	}
}

//spec:covers REQ-APPLICATION-010, EX-APPLICATION-010-01: 個別ポリシーを持たない Application にテナントデフォルトの MFA 必須が適用され、単要素セッションが認可コードを受け取れずステップアップを求められること。保存、警告、3 段の区別表示、未登録人数の表示は同じ id を名指す他のテストが固定する。
func TestTenantDefaultSignInPolicyAppliesToAnApplicationWithoutItsOwn(t *testing.T) {
	e, emitted, _, defaults := signInPolicyStack(t)

	allowed := runAuthorize(t, e, authorizeQuery(url.Values{}))
	if !strings.Contains(allowed.Header().Get("Location"), "code=") {
		t.Fatalf("baseline must issue a code: location=%q", allowed.Header().Get("Location"))
	}

	now := time.Now().UTC()
	if err := testing_signinpolicy.PutDefault(context.Background(), defaults, &policydomain.TenantDefaultSignInPolicy{
		TenantID:  tenancydomain.DefaultTenantID,
		Rules:     []policydomain.SignInRule{mfaRequiredRule(policydomain.AccessCondition{})},
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("save default policy: %v", err)
	}

	refused := runAuthorize(t, e, authorizeQuery(url.Values{}))
	if strings.Contains(refused.Header().Get("Location"), "code=") {
		t.Fatalf("the tenant default must gate an application without its own policy: location=%q",
			refused.Header().Get("Location"))
	}
	if !hasEvent(emitted, "AppStepUpRequired") {
		t.Fatalf("events=%v, want AppStepUpRequired", emittedTypes(emitted))
	}
}

//spec:covers REQ-APPLICATION-010, EX-APPLICATION-010-02: 規則を空にしたテナントデフォルトが、独自ポリシーを持たない Application のフェデレーションに追加要件を課さないこと。TenantDefaultSignInPolicyUpdated の発行は TestEmptyTenantDefaultSignInPolicyEmitsItsEventAndImposesNothing が固定する。
func TestEmptyTenantDefaultSignInPolicyImposesNoExtraRequirement(t *testing.T) {
	e, _, _, defaults := signInPolicyStack(t)

	now := time.Now().UTC()
	if err := testing_signinpolicy.PutDefault(context.Background(), defaults, &policydomain.TenantDefaultSignInPolicy{
		TenantID: tenancydomain.DefaultTenantID, Rules: []policydomain.SignInRule{},
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("save default policy: %v", err)
	}

	allowed := runAuthorize(t, e, authorizeQuery(url.Values{}))
	if !strings.Contains(allowed.Header().Get("Location"), "code=") {
		t.Fatalf("an empty default must impose nothing: status=%d location=%q body=%s",
			allowed.Code, allowed.Header().Get("Location"), allowed.Body.String())
	}
	if allowed.Code != http.StatusFound {
		t.Fatalf("status=%d, want a 302 to the redirect_uri", allowed.Code)
	}
}
