package server_http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/authentication"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	"github.com/ambi/idmagic/idmagic/signingkeys/testing_keys"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	"github.com/ambi/idmagic/idmagic/application"
	"github.com/ambi/idmagic/idmagic/idmanagement"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	groupdomain "github.com/ambi/idmagic/idmagic/idmanagement/group/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	"github.com/ambi/idmagic/idmagic/oauth2"
	"github.com/ambi/idmagic/idmagic/saml"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	"github.com/ambi/idmagic/idmagic/signingkeys"
	"github.com/ambi/idmagic/idmagic/signinpolicy"
	"github.com/ambi/idmagic/idmagic/tenancy"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	"github.com/ambi/idmagic/idmagic/wsfederation"
	wsfeddomain "github.com/ambi/idmagic/idmagic/wsfederation/domain"
	"github.com/labstack/echo/v5"
)

type managedMicrosoft365Realm struct{}

func (managedMicrosoft365Realm) Discover(context.Context, string) (wsfeddomain.EntraDomainRealm, error) {
	return wsfeddomain.EntraDomainRealm{NamespaceType: "Managed"}, nil
}

// microsoft365Server は、組み立て地点と同じ PostgreSQL のモジュールで Microsoft 365 のアプリと Entra の連携を
// 扱うサーバーである。resolver の sub を変えると、管理者と利用者を切り替えられる。
type microsoft365Server struct {
	t        *testing.T
	e        *echo.Echo
	apps     application.Module
	ws       wsfederation.Module
	identity idmanagement.Module
	policies signinpolicy.Module
	resolver *fixedAuthnResolver
	adminID  string
}

// microsoft365User は、テストが保存する利用者である。immutableID があれば sourceAnchor の値として持つ。
type microsoft365User struct {
	id, username, immutableID string
}

// newMicrosoft365Server は、管理者と users を保存したサーバーを返す。行為者は最初は管理者である。同じ
// パッケージのテストは既定テナントを共有するので、利用者、ドメイン、Entra のテナント ID はテストごとに変える。
func newMicrosoft365Server(t *testing.T, adminID string, users ...microsoft365User) *microsoft365Server {
	t.Helper()
	db := pgtest.Require(t)
	tenants := tenancy.NewPostgresModule(db)
	keys := signingkeys.Module{KeyStore: testing_keys.NewPostgresKeyStore(rows.Isolated(t))}
	ctx := t.Context()
	now := time.Now().UTC()
	if err := tenants.EnsureDefault(ctx, keys, now); err != nil {
		t.Fatal(err)
	}
	identity := idmanagement.NewPostgresModule(db)
	admin := &userdomain.User{
		ID: adminID, TenantID: tenancydomain.DefaultTenantID, PreferredUsername: "m365-admin-" + adminID[len(adminID)-4:],
		PasswordHash: "unused", Roles: []string{"admin"}, CreatedAt: now, UpdatedAt: now,
	}
	if err := testing_put.User(ctx, identity.UserRepo, admin); err != nil {
		t.Fatal(err)
	}
	for _, u := range users {
		user := &userdomain.User{
			ID: u.id, TenantID: tenancydomain.DefaultTenantID, PreferredUsername: u.username, PasswordHash: "unused",
			CreatedAt: now, UpdatedAt: now,
		}
		if u.immutableID != "" {
			value := u.immutableID
			user.Attributes = map[string]userdomain.AttributeValue{
				wsfeddomain.DefaultEntraSourceAnchorAttr: {Type: idmdomain.AttributeTypeString, String: &value},
			}
		}
		if err := testing_put.User(ctx, identity.UserRepo, user); err != nil {
			t.Fatal(err)
		}
	}
	apps := application.NewPostgresModule(db, application.ProtocolLinkers{
		OIDC: oauth2.LinkApplicationInTx, SAML: saml.LinkApplicationInTx, WsFed: wsfederation.LinkApplicationInTx,
		PrepareWsFedDeletion: wsfederation.PrepareApplicationDeletionInTx,
		QuotaInTx:            tenancy.QuotaRepositoryInTx, CreateEntra: wsfederation.CreateEntraInTx,
	})
	ws := wsfederation.NewPostgresModule(db)
	ws.RealmDiscovery = managedMicrosoft365Realm{}
	policies := signinpolicy.NewPostgresModule(db)
	resolver := &fixedAuthnResolver{sub: adminID}
	e := echo.New()
	Register(e, Deps{
		Issuer: "http://idp.test", Contract: spec.CurrentRuntimeContract(),
		Tenancy: tenants, TenantRepo: tenants.TenantRepo, SigningKeys: keys,
		IdManagement: identity, Application: apps, SignInPolicy: policies, WsFederation: ws,
		FederationSigner: keys.FederationSigner(),
		Authentication:   authentication.Module{AuthnResolver: resolver},
		Emit:             func(spec.DomainEvent) {},
	})
	s := &microsoft365Server{
		t: t, e: e, apps: apps, ws: ws, identity: identity, policies: policies, resolver: resolver, adminID: adminID,
	}
	// 割り当てだけで判定する前提を明示する。
	s.admin(http.MethodPut, "/default-sign-in-policy", `{"rules":[]}`, http.StatusOK)
	return s
}

// admin は、管理者として管理 API を呼び、状態コードを確かめて本文を返す。
func (s *microsoft365Server) admin(method, path, body string, expected int) []byte {
	s.t.Helper()
	s.resolver.sub = s.adminID
	req := httptest.NewRequest(method, "/realms/default/api/admin/v1"+path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	withSystemConsoleCSRF("microsoft-365-csrf-token")(req)
	rec := httptest.NewRecorder()
	s.e.ServeHTTP(rec, req)
	if rec.Code != expected {
		s.t.Fatalf("%s %s: got %d, want %d, body: %s", method, path, rec.Code, expected, rec.Body)
	}
	return rec.Body.Bytes()
}

// register は、Entra のテナント ID と割り当てで Microsoft 365 のアプリを作り、ID を返す。
func (s *microsoft365Server) register(entraTenantID string, assignments ...string) string {
	s.t.Helper()
	var result struct {
		ApplicationID string `json:"application_id"`
	}
	body := s.admin(http.MethodPost, "/applications/microsoft-365", microsoft365Registration(entraTenantID, assignments...), http.StatusCreated)
	if err := json.Unmarshal(body, &result); err != nil || result.ApplicationID == "" {
		s.t.Fatalf("registration result = %s (%v)", body, err)
	}
	return result.ApplicationID
}

// configure は、アプリの連携にドメインを足す。
func (s *microsoft365Server) configure(applicationID, domain string, expected int) {
	s.t.Helper()
	s.admin(http.MethodPost, "/wsfed/entra-federations/"+applicationID+"/domains",
		`{"domain":"`+domain+`","source_anchor_attribute":"`+wsfeddomain.DefaultEntraSourceAnchorAttr+`"}`, expected)
}

// signIn は、userID の利用者としてパッシブのエンドポイント path へ Entra の要求を送る。
func (s *microsoft365Server) signIn(path, userID string) *httptest.ResponseRecorder {
	s.t.Helper()
	s.resolver.sub = userID
	query := url.Values{"wa": {"wsignin1.0"}, "wtrealm": {wsfeddomain.EntraRealm}}
	req := httptest.NewRequest(http.MethodGet, "/realms/default"+path+"?"+query.Encode(), http.NoBody)
	rec := httptest.NewRecorder()
	s.e.ServeHTTP(rec, req)
	return rec
}

// microsoft365Registration は、登録の本文を作る。assignments は "user:<ID>" か "group:<ID>" である。
func microsoft365Registration(entraTenantID string, assignments ...string) string {
	subjects := make([]string, 0, len(assignments))
	for _, a := range assignments {
		kind, id, _ := strings.Cut(a, ":")
		subjects = append(subjects, `{"subject_type":"`+kind+`","subject_id":"`+id+`"}`)
	}
	return `{"entra_tenant_id":"` + entraTenantID + `","assignments":[` + strings.Join(subjects, ",") + `]}`
}

// アプリを作る、ドメインを足す、ドメインが残る間は削除できない、最後のドメインを外してもアプリは残る、
// その後の削除でアプリ、割り当て、連携が消える、の順に一つのアプリを辿る。
//
//spec:covers REQ-APPLICATION-019: Entra のテナント ID と初期割り当てで Microsoft 365 のアプリと連携を作り、GUID でないテナント ID と無効な割り当てで何も作らず、連携したドメインが残る間の削除を 409 の entra_relying_party で拒否して割り当てとドメインを残し、プロトコル設定の変更を 409 で拒否し、ドメインがないときの削除でアプリ、割り当て、連携を消すこと。
//spec:covers REQ-WSFEDERATION-001: 最後のドメインの解除がドメインのない連携とアプリを残すこと。
//spec:covers REQ-APPLICATION-017: Microsoft 365 のアプリは連携したドメインが残る間も deletion_protected を偽で返すこと。
//verify:operation RegisterMicrosoft365Application: Entra のテナント ID と割り当てでアプリを作って 201 と ID を返し、無効なテナント ID と割り当てを 400 で拒否すること。
func TestMicrosoft365ApplicationLifecycle(t *testing.T) {
	const (
		adminID       = "00000000-0000-4000-8000-000000003523"
		assignedID    = "00000000-0000-4000-8000-000000003524"
		groupMemberID = "00000000-0000-4000-8000-000000003526"
		groupID       = "00000000-0000-4000-8000-000000003527"
		entraTenantID = "5c1e0f6a-3d2b-4c8e-9f7a-0b1c2d3e4f50"
	)
	s := newMicrosoft365Server(t, adminID,
		microsoft365User{id: assignedID, username: "m365-assigned"}, microsoft365User{id: groupMemberID, username: "m365-group-member"})
	ctx := t.Context()
	tenantID := tenancydomain.DefaultTenantID
	now := time.Now().UTC()
	if err := testing_put.Group(ctx, s.identity.GroupRepo, &groupdomain.Group{
		ID: groupID, TenantID: tenantID, Name: "Microsoft 365 group", CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.identity.GroupRepo.AddMember(ctx, &groupdomain.GroupMember{
		GroupID: groupID, UserID: groupMemberID, Source: groupdomain.MembershipSourceManual, CreatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}

	// 拒否した登録が何も作っていなければ、同じテナント ID の登録は 409 にならない。
	const path = "/applications/microsoft-365"
	s.admin(http.MethodPost, path, microsoft365Registration("contoso", "user:"+assignedID), http.StatusBadRequest)
	s.admin(http.MethodPost, path, microsoft365Registration(entraTenantID, "user:00000000-0000-4000-8000-000000003525"), http.StatusBadRequest)
	s.admin(http.MethodPost, path, microsoft365Registration(entraTenantID, "group:invalid-group-id"), http.StatusBadRequest)
	applicationID := s.register(strings.ToUpper(entraTenantID), "user:"+assignedID, "group:"+groupID)
	rp, err := s.ws.RPRepo.FindEntra(ctx, tenantID, applicationID)
	if err != nil || rp == nil || rp.EntraProfile == nil || rp.EntraProfile.EntraTenantID != entraTenantID || len(rp.EntraProfile.Domains) != 0 {
		t.Fatalf("registered federation = %+v (%v), want the normalized tenant ID without domains", rp, err)
	}

	gate := s.apps.Gate(s.identity.GroupRepo, s.policies.ApplicationRepo, s.policies.DefaultRepo, nil)
	for _, check := range []struct {
		subject string
		allowed bool
	}{{assignedID, true}, {groupMemberID, true}, {adminID, false}} {
		decision, err := gate.EvaluateAccessToApplication(ctx, tenantID, applicationID, check.subject, nil, "192.0.2.1")
		if err != nil || decision.Allowed != check.allowed || decision.ApplicationID != applicationID {
			t.Fatalf("access %s: decision=%+v err=%v", check.subject, decision, err)
		}
	}

	s.configure(applicationID, "m365-lifecycle.example", http.StatusCreated)
	// 削除の手段を隠さないよう、ドメインが残る間も組み込みのアプリと同じ削除の保護にはしない。
	var detail struct {
		Application struct {
			DeletionProtected bool `json:"deletion_protected"`
		} `json:"application"`
	}
	if body := s.admin(http.MethodGet, "/applications/"+applicationID, "", http.StatusOK); json.Unmarshal(body, &detail) != nil || detail.Application.DeletionProtected {
		t.Fatalf("application detail = %s, want deletion_protected false", body)
	}
	refusal := s.admin(http.MethodDelete, "/applications/"+applicationID, "", http.StatusConflict)
	if !strings.Contains(string(refusal), `"urn:idmagic:error:entra_relying_party"`) {
		t.Fatalf("deletion refusal = %s, want entra_relying_party", refusal)
	}
	if assignments, err := s.apps.AssignmentRepo.ListByApplication(ctx, tenantID, applicationID); err != nil || len(assignments) != 2 {
		t.Fatalf("assignments after the refused deletion = %v (%v), want both kept", assignments, err)
	}
	if rp, err := s.ws.RPRepo.FindEntra(ctx, tenantID, applicationID); err != nil || rp == nil || len(rp.EntraProfile.Domains) != 1 {
		t.Fatalf("federation after the refused deletion = %+v (%v), want the domain kept", rp, err)
	}
	s.admin(http.MethodPatch, "/applications/"+applicationID+"/wsfed", `{}`, http.StatusConflict)

	s.admin(http.MethodDelete, "/wsfed/entra-federations/"+applicationID+"/domains/m365-lifecycle.example", "", http.StatusOK)
	s.admin(http.MethodGet, "/applications/"+applicationID, "", http.StatusOK)
	if rp, err := s.ws.RPRepo.FindEntra(ctx, tenantID, applicationID); err != nil || rp == nil || len(rp.EntraProfile.Domains) != 0 {
		t.Fatalf("federation after the last removal = %+v (%v), want kept without domains", rp, err)
	}

	s.admin(http.MethodDelete, "/applications/"+applicationID, "", http.StatusNoContent)
	s.admin(http.MethodGet, "/applications/"+applicationID, "", http.StatusNotFound)
	if assignments, err := s.apps.AssignmentRepo.ListByApplication(ctx, tenantID, applicationID); err != nil || len(assignments) != 0 {
		t.Fatalf("assignments after the deletion = %v (%v)", assignments, err)
	}
	if rp, err := s.ws.RPRepo.FindEntra(ctx, tenantID, applicationID); err != nil || rp != nil {
		t.Fatalf("federation after the deletion = %+v (%v), want deleted", rp, err)
	}
	// 削除したアプリの Entra のテナントには、新しいアプリを作れる。
	s.register(entraTenantID, "user:"+assignedID)
}

// 登録の時点ではドメインがなく誰のサインインも変わらないので、割り当ての省略と空の配列のどちらでも
// アプリと連携を作り、割り当ては作らない。割り当てのないアプリはどの利用者も通さない。
//
//spec:covers REQ-APPLICATION-019: 割り当てを省略した登録と空の配列の登録が、それぞれ割り当てのないアプリとドメインのない連携を 201 で作り、割り当てのないアプリの関門がどの利用者も拒否すること。
func TestMicrosoft365ApplicationRegistersWithoutAssignments(t *testing.T) {
	const (
		adminID = "00000000-0000-4000-8000-000000080171"
		userID  = "00000000-0000-4000-8000-000000080172"
		omitted = "8017a000-0000-4000-8000-000000080171"
		empty   = "8017b000-0000-4000-8000-000000080172"
	)
	s := newMicrosoft365Server(t, adminID, microsoft365User{id: userID, username: "m365-unassigned"})
	ctx := t.Context()
	tenantID := tenancydomain.DefaultTenantID
	gate := s.apps.Gate(s.identity.GroupRepo, s.policies.ApplicationRepo, s.policies.DefaultRepo, nil)
	for _, tc := range []struct{ entraTenantID, body string }{
		{omitted, `{"entra_tenant_id":"` + omitted + `"}`},
		{empty, microsoft365Registration(empty)},
	} {
		var result struct {
			ApplicationID string `json:"application_id"`
		}
		body := s.admin(http.MethodPost, "/applications/microsoft-365", tc.body, http.StatusCreated)
		if err := json.Unmarshal(body, &result); err != nil || result.ApplicationID == "" {
			t.Fatalf("registration of %s = %s (%v)", tc.entraTenantID, body, err)
		}
		if rp, err := s.ws.RPRepo.FindEntra(ctx, tenantID, result.ApplicationID); err != nil || rp == nil || rp.EntraProfile == nil || rp.EntraProfile.EntraTenantID != tc.entraTenantID {
			t.Fatalf("federation of %s = %+v (%v), want created", tc.entraTenantID, rp, err)
		}
		if assignments, err := s.apps.AssignmentRepo.ListByApplication(ctx, tenantID, result.ApplicationID); err != nil || len(assignments) != 0 {
			t.Fatalf("assignments of %s = %v (%v), want none", tc.entraTenantID, assignments, err)
		}
		decision, err := gate.EvaluateAccessToApplication(ctx, tenantID, result.ApplicationID, userID, nil, "192.0.2.1")
		if err != nil || decision.Allowed {
			t.Fatalf("access to the unassigned application %s: decision=%+v err=%v, want denied", tc.entraTenantID, decision, err)
		}
	}
}

// 二つの Entra のテナントにアプリを一つずつ作ると、どちらも同じ realm で要求されるが、それぞれのアプリの
// エンドポイントからのサインインには、そのアプリの割り当てだけが適用される。
//
//spec:covers REQ-APPLICATION-019: Entra のテナントごとに Microsoft 365 のアプリを作り、同じテナントの二つ目のアプリを 409 の entra_tenant_in_use で拒否すること。
//spec:covers REQ-WSFEDERATION-001: ほかのアプリの連携と同じドメインの構成を 400 で拒否すること。
//spec:covers REQ-WSFEDERATION-002: アプリのエンドポイントへのパッシブサインインを、そのアプリの割り当てで判定し、そのアプリのドメインの IssuerUri で発行すること。
func TestMicrosoft365ApplicationsPerEntraTenant(t *testing.T) {
	const (
		adminID = "00000000-0000-4000-8000-000000007591"
		aliceID = "00000000-0000-4000-8000-000000007592"
		bobID   = "00000000-0000-4000-8000-000000007593"
		tenantA = "1a2b3c4d-0000-4000-8000-0000000075a1"
		tenantB = "1a2b3c4d-0000-4000-8000-0000000075b2"
		domainA = "m365-tenant-a.example"
		domainB = "m365-tenant-b.example"
	)
	s := newMicrosoft365Server(t, adminID,
		microsoft365User{id: aliceID, username: "alice@" + domainA, immutableID: "YWxpY2UtNzU5Mg=="},
		microsoft365User{id: bobID, username: "bob@" + domainB, immutableID: "Ym9iLTc1OTM="})
	appA := s.register(tenantA, "user:"+aliceID)
	appB := s.register(tenantB, "user:"+bobID)
	second := s.admin(http.MethodPost, "/applications/microsoft-365", microsoft365Registration(tenantA, "user:"+bobID), http.StatusConflict)
	if !strings.Contains(string(second), "urn:idmagic:error:entra_tenant_in_use") {
		t.Fatalf("second application for tenant A = %s, want entra_tenant_in_use", second)
	}
	s.configure(appA, domainA, http.StatusCreated)
	s.configure(appB, domainB, http.StatusCreated)
	s.configure(appB, domainA, http.StatusBadRequest)

	for _, tc := range []struct {
		user, app, domain string
		status            int
	}{
		{aliceID, appA, domainA, http.StatusOK},
		{aliceID, appB, "", http.StatusForbidden},
		{bobID, appB, domainB, http.StatusOK},
		{bobID, appA, "", http.StatusForbidden},
	} {
		rec := s.signIn("/wsfed/entra/"+tc.app, tc.user)
		if rec.Code != tc.status {
			t.Fatalf("sign-in of %s at %s: status=%d body=%s, want %d", tc.user, tc.app, rec.Code, rec.Body.String(), tc.status)
		}
		// 応答はフォームに埋めた XML なので、IssuerUri をエスケープの形によらず探す。
		if tc.domain != "" && !strings.Contains(rec.Body.String(), "urn:idmagic:entra:"+tc.domain) {
			t.Fatalf("sign-in of %s at %s did not issue with the IssuerUri of %s: %s", tc.user, tc.app, tc.domain, rec.Body.String())
		}
	}
	// テナント共通のエンドポイントは Entra の realm を受けない。
	if rec := s.signIn("/wsfed", aliceID); rec.Code != http.StatusBadRequest {
		t.Fatalf("Entra realm at the shared endpoint: status=%d body=%s, want 400", rec.Code, rec.Body.String())
	}
}
