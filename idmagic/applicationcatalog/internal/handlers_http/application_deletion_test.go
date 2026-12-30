package handlers_http_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/oauth2/testing_oauth2"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	"github.com/ambi/idmagic/idmagic/idmanagement"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"

	"github.com/ambi/idmagic/idmagic/authentication"
	sessiondomain "github.com/ambi/idmagic/idmagic/authentication/session/domain"

	"github.com/ambi/idmagic/idmagic/shared/clock"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

//spec:covers REQ-APPLICATION-018: HTTP の削除は専用のトークン、同意、資格情報、セッションと使用量を消し、他のアプリを維持する。
//verify:operation DeleteAdminApplication: トークンを持つアプリの削除は空の 204 となり、関連状態が残らない。
func TestHTTPApplicationDeletionRemovesClientState(t *testing.T) {
	quotas := quotaRepository(t)
	f := newSecretExampleFixtureWithQuota(t, quotas)
	appID, clientID := f.createApplication(t)
	_, otherClientID := f.createApplication(t)
	now := clock.Now()
	for _, id := range []string{clientID, otherClientID} {
		if err := f.oauth.RefreshStore.Create(t.Context(), &oauthdomain.RefreshTokenRecord{ID: id, Hash: id, FamilyID: rows.ID("family-" + id), ClientID: id, TenantID: tenancydomain.DefaultTenantID, UserID: rows.ID("admin"), IssuedAt: now, ExpiresAt: now.Add(time.Hour), AbsoluteExpiresAt: now.Add(24 * time.Hour), Scopes: []string{"openid"}}); err != nil {
			t.Fatal(err)
		}
	}
	if err := testing_oauth2.PutConsent(t.Context(), f.oauth.ConsentRepo, tenancydomain.DefaultTenantID, &oauthdomain.Consent{UserID: rows.ID("admin"), ClientID: clientID, Scopes: []string{"openid"}, State: oauthdomain.ConsentGranted, GrantedAt: now, ExpiresAt: now.Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	if err := quotas.CheckAndIncrement(t.Context(), tenancydomain.DefaultTenantID, tenancydomain.ResourceConsents, 1); err != nil {
		t.Fatal(err)
	}
	if err := authentication.NewPostgresModule(rows.Isolated(t), nil, nil).SessionStore.Create(t.Context(), &sessiondomain.LoginSession{
		ID: rows.ID("session"), TenantID: tenancydomain.DefaultTenantID, UserID: rows.ID("admin"), AuthTime: now.Unix(), AMR: []string{"pwd"}, ACR: "urn:idmagic:acr:pwd", ExpiresAt: now.Add(time.Hour), LastSeenAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := f.oauth.ClientSessionStore.Upsert(t.Context(), &oauthdomain.ClientSession{TenantID: tenancydomain.DefaultTenantID, ClientID: clientID, Sid: rows.ID("session"), FirstIssuedAt: now, LastIssuedAt: now}); err != nil {
		t.Fatal(err)
	}
	// 別テナントには、同じ client_id を持つクライアントと、その利用者とブラウザーのセッションを置く。
	// 登録クライアントの client_id は全テナントで一意なので、重複できるメタデータ文書のクライアントにする。
	otherTenant := rows.ID("other-tenant")
	otherClient, err := f.oauth.ClientRepo.FindByID(t.Context(), tenancydomain.DefaultTenantID, clientID)
	if err != nil || otherClient == nil {
		t.Fatalf("client=%+v error=%v", otherClient, err)
	}
	otherClient.TenantID, otherClient.MetadataDocument = otherTenant, true
	otherClient.ClientID = "https://client.example/oauth/client.json"
	if err := testing_oauth2.PutClient(t.Context(), f.oauth.ClientRepo, otherClient); err != nil {
		t.Fatal(err)
	}
	//sql:raw 作成の API が決める client_id は URL にならないので、二つのテナントで同じ値になる行を直接作る。
	if _, err := rows.Isolated(t).Exec(t.Context(),
		"UPDATE oauth2_clients SET client_id = $1 WHERE tenant_id = $2", clientID, otherTenant); err != nil {
		t.Fatal(err)
	}
	if err := testing_put.User(t.Context(), idmanagement.NewPostgresModule(rows.Isolated(t)).UserRepo, &userdomain.User{ID: rows.ID("other-admin"), TenantID: otherTenant, PreferredUsername: "other-admin", CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}
	if err := authentication.NewPostgresModule(rows.Isolated(t), nil, nil).SessionStore.Create(t.Context(), &sessiondomain.LoginSession{
		ID: rows.ID("other-session"), TenantID: otherTenant, UserID: rows.ID("other-admin"), AuthTime: now.Unix(), AMR: []string{"pwd"}, ACR: "urn:idmagic:acr:pwd", ExpiresAt: now.Add(time.Hour), LastSeenAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := f.oauth.RefreshStore.Create(t.Context(), &oauthdomain.RefreshTokenRecord{ID: rows.ID("other-tenant"), Hash: "other-tenant", FamilyID: rows.ID("other-family"), ClientID: clientID, TenantID: otherTenant, UserID: rows.ID("other-admin"), IssuedAt: now, ExpiresAt: now.Add(time.Hour), AbsoluteExpiresAt: now.Add(24 * time.Hour), Scopes: []string{"openid"}}); err != nil {
		t.Fatal(err)
	}
	if err := testing_oauth2.PutConsent(t.Context(), f.oauth.ConsentRepo, otherTenant, &oauthdomain.Consent{UserID: rows.ID("other-admin"), ClientID: clientID, Scopes: []string{"openid"}, State: oauthdomain.ConsentGranted, GrantedAt: now, ExpiresAt: now.Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	if err := f.oauth.ClientSessionStore.Upsert(t.Context(), &oauthdomain.ClientSession{TenantID: otherTenant, ClientID: clientID, Sid: rows.ID("other-session"), FirstIssuedAt: now, LastIssuedAt: now}); err != nil {
		t.Fatal(err)
	}
	response := adminJSON(t, f.e, http.MethodDelete, "/api/admin/v1/applications/"+appID, f.csrf, f.cookie, nil)
	if response.Code != http.StatusNoContent || response.Body.Len() != 0 {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	if token, err := f.oauth.RefreshStore.FindByHash(t.Context(), clientID); err != nil || token != nil {
		t.Fatalf("token=%+v error=%v", token, err)
	}
	if token, err := f.oauth.RefreshStore.FindByHash(t.Context(), otherClientID); err != nil || token == nil {
		t.Fatalf("other token=%+v error=%v", token, err)
	}
	if consent, err := f.oauth.ConsentRepo.Find(t.Context(), tenancydomain.DefaultTenantID, rows.ID("admin"), clientID); err != nil || consent != nil {
		t.Fatalf("consent=%+v error=%v", consent, err)
	}
	if credentials, err := f.clients.ListClientSecretCredentials(t.Context(), clientID); err != nil || len(credentials) != 0 {
		t.Fatalf("credentials=%+v error=%v", credentials, err)
	}
	if sessions, err := f.oauth.ClientSessionStore.ListBySid(t.Context(), tenancydomain.DefaultTenantID, rows.ID("session")); err != nil || len(sessions) != 0 {
		t.Fatalf("sessions=%+v error=%v", sessions, err)
	}
	usage, err := quotas.GetUsage(t.Context(), tenancydomain.DefaultTenantID)
	if err != nil || usage.Applications != 1 || usage.OAuth2Clients != 1 || usage.Consents != 0 {
		t.Fatalf("usage=%+v error=%v", usage, err)
	}
	if f.countEvents("ApplicationDeleted") != 1 {
		t.Fatalf("events=%v", f.eventTypes())
	}
	if token, err := f.oauth.RefreshStore.FindByHash(t.Context(), "other-tenant"); err != nil || token == nil {
		t.Fatalf("other tenant token=%+v error=%v", token, err)
	}
	if consent, err := f.oauth.ConsentRepo.Find(t.Context(), otherTenant, rows.ID("other-admin"), clientID); err != nil || consent == nil {
		t.Fatalf("other tenant consent=%+v error=%v", consent, err)
	}
	if sessions, err := f.oauth.ClientSessionStore.ListBySid(t.Context(), otherTenant, rows.ID("other-session")); err != nil || len(sessions) != 1 {
		t.Fatalf("other tenant sessions=%+v error=%v", sessions, err)
	}
}
