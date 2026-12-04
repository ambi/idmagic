package server_http

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/backend/application"
	appdomain "github.com/ambi/idmagic/backend/application/domain"
	authdomain "github.com/ambi/idmagic/backend/authentication/domain"
	"github.com/ambi/idmagic/backend/idmanagement"
	groupdomain "github.com/ambi/idmagic/backend/idmanagement/group/domain"
	userdomain "github.com/ambi/idmagic/backend/idmanagement/user/domain"
	"github.com/ambi/idmagic/backend/oauth2"
	"github.com/ambi/idmagic/backend/saml"
	"github.com/ambi/idmagic/backend/shared/spec"
	pgtest "github.com/ambi/idmagic/backend/shared/storage/testing_postgres"
	"github.com/ambi/idmagic/backend/signingkeys"
	"github.com/ambi/idmagic/backend/signinpolicy"
	"github.com/ambi/idmagic/backend/tenancy"
	tenancydomain "github.com/ambi/idmagic/backend/tenancy/domain"
	"github.com/ambi/idmagic/backend/wsfederation"
	wsfeddomain "github.com/ambi/idmagic/backend/wsfederation/domain"
	"github.com/labstack/echo/v5"
)

type managedMicrosoft365Realm struct{}

func (managedMicrosoft365Realm) Discover(context.Context, string) (wsfeddomain.EntraDomainRealm, error) {
	return wsfeddomain.EntraDomainRealm{NamespaceType: "Managed"}, nil
}

//spec:covers REQ-APPLICATION-019: 初期割り当てと一緒に既存 RP を関連付け、競合と無効な割り当てで状態を変えず、再試行で同じアプリを返すこと。
//spec:covers REQ-WSFEDERATION-001: 最後のドメインの解除でアプリも削除し、途中の解除で残すこと。
//verify:operation RegisterMicrosoft365Application: 対象を確認したアプリと割り当ての作成を 201、再試行を 200、対象の競合を 409 として確認する。
func TestMicrosoft365ApplicationLifecycle(t *testing.T) {
	db := pgtest.Require(t)
	tenants := tenancy.NewPostgresModule(db)
	keys := signingkeys.NewMemoryModule()
	ctx := t.Context()
	now := time.Now().UTC()
	if err := tenants.EnsureDefault(ctx, keys, now); err != nil {
		t.Fatal(err)
	}
	identity := idmanagement.NewPostgresModule(db)
	const actorID = "00000000-0000-4000-8000-000000003523"
	const assignedID = "00000000-0000-4000-8000-000000003524"
	const groupMemberID = "00000000-0000-4000-8000-000000003526"
	const groupID = "00000000-0000-4000-8000-000000003527"
	tenantID := tenancydomain.DefaultTenantID
	for _, user := range []*userdomain.User{
		{ID: actorID, TenantID: tenantID, PreferredUsername: "m365-admin", PasswordHash: "unused", Roles: []string{"admin"}, CreatedAt: now, UpdatedAt: now},
		{ID: assignedID, TenantID: tenantID, PreferredUsername: "m365-assigned", PasswordHash: "unused", CreatedAt: now, UpdatedAt: now},
		{ID: groupMemberID, TenantID: tenantID, PreferredUsername: "m365-group-member", PasswordHash: "unused", CreatedAt: now, UpdatedAt: now},
	} {
		if err := identity.UserRepo.Save(ctx, user); err != nil {
			t.Fatal(err)
		}
	}
	if err := identity.GroupRepo.Save(ctx, &groupdomain.Group{
		ID: groupID, TenantID: tenantID, Name: "Microsoft 365 group", CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := identity.GroupRepo.AddMember(ctx, &groupdomain.GroupMember{
		GroupID: groupID, UserID: groupMemberID, Source: groupdomain.MembershipSourceManual, CreatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	apps := application.NewPostgresModule(db, application.ProtocolLinkers{
		OIDC: oauth2.LinkApplicationInTx, SAML: saml.LinkApplicationInTx, WsFed: wsfederation.LinkApplicationInTx,
		QuotaInTx: tenancy.QuotaRepositoryInTx, LockEntra: wsfederation.LockEntraDomainsInTx,
	})
	ws := wsfederation.NewPostgresModule(db).
		WithPostgresEntraApplicationDeletion(db, application.DeleteMicrosoft365InTx(tenancy.QuotaRepositoryInTx))
	ws.RealmDiscovery = managedMicrosoft365Realm{}
	policies := signinpolicy.NewPostgresModule(db)
	e := echo.New()
	Register(e, Deps{
		Issuer: "http://idp.test", Contract: spec.CurrentRuntimeContract(),
		Tenancy: tenants, TenantRepo: tenants.TenantRepo, SigningKeys: keys,
		IdManagement: identity, Application: apps, SignInPolicy: policies, WsFederation: ws,
		FederationSigner: keys.FederationSigner(),
		AuthnResolver:    &fixedAuthnResolver{sub: actorID}, Emit: func(spec.DomainEvent) {},
	})
	send := func(method, path, body string, expected int) []byte {
		t.Helper()
		req := httptest.NewRequest(method, "/realms/default/api/admin/v1"+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		withSystemConsoleCSRF("microsoft-365-csrf-token")(req)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != expected {
			t.Fatalf("%s %s: got %d, want %d, body: %s", method, path, rec.Code, expected, rec.Body)
		}
		return rec.Body.Bytes()
	}
	// 同じパッケージのテストは既定テナントを共有するため、割り当てだけで判定する前提を明示する。
	send(http.MethodPut, "/default-sign-in-policy", `{"rules":[]}`, http.StatusOK)
	configure := func(domain string) {
		t.Helper()
		send(http.MethodPost, "/wsfed/entra-federation", `{"domain":"`+domain+`","source_anchor_attribute":"on_premises_immutable_id"}`, http.StatusCreated)
	}
	configure("m365-one.example")
	const path = "/applications/microsoft-365"
	const body = `{"domains":["m365-one.example"],"assignments":[{"subject_type":"user","subject_id":"` + assignedID + `"},{"subject_type":"group","subject_id":"` + groupID + `"}]}`
	send(http.MethodPost, path, strings.Replace(body, "m365-one.example", "m365-stale.example", 1), http.StatusConflict)
	send(http.MethodPost, path, strings.Replace(body, assignedID, "00000000-0000-4000-8000-000000003525", 1), http.StatusBadRequest)
	send(http.MethodPost, path, strings.Replace(body, groupID, "invalid-group-id", 1), http.StatusBadRequest)
	if app, err := apps.Repo.FindByProtocol(ctx, tenantID, appdomain.ApplicationProtocolWsFed, wsfeddomain.EntraRealm); err != nil || app != nil {
		t.Fatalf("refused registration bound application %v (%v)", app, err)
	}
	created := send(http.MethodPost, path, body, http.StatusCreated)
	retried := send(http.MethodPost, path, body, http.StatusOK)
	if !bytes.Equal(created, retried) {
		t.Fatalf("creation returned %s, retry returned %s", created, retried)
	}
	var result struct {
		ApplicationID string `json:"application_id"`
	}
	if err := json.Unmarshal(created, &result); err != nil || result.ApplicationID == "" {
		t.Fatalf("registration result = %s (%v)", created, err)
	}

	gate := apps.Gate(identity.GroupRepo, policies.ApplicationRepo, policies.DefaultRepo)
	for _, check := range []struct {
		subject string
		allowed bool
	}{{assignedID, true}, {groupMemberID, true}, {actorID, false}} {
		decision, err := gate.EvaluateApplicationAccess(ctx, tenantID, appdomain.ApplicationProtocolWsFed,
			wsfeddomain.EntraRealm, check.subject, nil, "192.0.2.1")
		if err != nil || decision.Allowed != check.allowed || decision.ApplicationID != result.ApplicationID {
			t.Fatalf("access %s: decision=%+v err=%v", check.subject, decision, err)
		}
	}
	send(http.MethodPut, "/applications/"+result.ApplicationID+"/sign-in-policy",
		`{"rules":[{"name":"Network","enabled":true,"required_authn":{"strength":"password"},"condition":{"network_allow_cidrs":["192.0.2.0/24"]}}]}`,
		http.StatusOK)
	authn := &authdomain.AuthenticationContext{UserID: assignedID, AMR: []string{"pwd"}}
	for clientIP, allowed := range map[string]bool{"192.0.2.1": true, "198.51.100.2": false} {
		decision, err := gate.EvaluateApplicationAccess(ctx, tenantID, appdomain.ApplicationProtocolWsFed,
			wsfeddomain.EntraRealm, assignedID, authn, clientIP)
		if err != nil || decision.Allowed != allowed {
			t.Fatalf("access from %s: decision=%+v err=%v", clientIP, decision, err)
		}
	}
	send(http.MethodDelete, "/applications/"+result.ApplicationID, "", http.StatusConflict)
	send(http.MethodPatch, "/applications/"+result.ApplicationID+"/wsfed", `{}`, http.StatusConflict)
	configure("m365-two.example")
	send(http.MethodDelete, "/wsfed/entra-federation/domains/m365-one.example", "", http.StatusOK)
	send(http.MethodGet, "/applications/"+result.ApplicationID, "", http.StatusOK)
	send(http.MethodDelete, "/wsfed/entra-federation/domains/m365-two.example", "", http.StatusConflict)
	send(http.MethodGet, "/applications/"+result.ApplicationID, "", http.StatusOK)
	send(http.MethodDelete, "/wsfed/entra-federation/domains/m365-two.example?application_id="+result.ApplicationID, "", http.StatusOK)
	send(http.MethodGet, "/applications/"+result.ApplicationID, "", http.StatusNotFound)
	assignments, err := apps.AssignmentRepo.ListByApplication(ctx, tenantID, result.ApplicationID)
	if err != nil || len(assignments) != 0 {
		t.Fatalf("removed assignments=%v err=%v", assignments, err)
	}
}
