package bootstrap

import (
	"context"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/oauth2/testing_oauth2"

	appdomain "github.com/ambi/idmagic/idmagic/application/domain"
	appusecases "github.com/ambi/idmagic/idmagic/application/usecases"
	sessiondomain "github.com/ambi/idmagic/idmagic/authentication/session/domain"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	"github.com/ambi/idmagic/idmagic/shared/security/envelope_cleartext/cleartexttest"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	pgfixtures "github.com/ambi/idmagic/idmagic/shared/testing/fixtures_postgres"
	signingdomain "github.com/ambi/idmagic/idmagic/signingkeys/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

//spec:covers REQ-APPLICATION-018: 本番の PostgreSQL 組み立てが所有者の削除と同一 Tx の使用量を接続する。
func TestAssembledPostgresApplicationDeletion(t *testing.T) {
	db := pgtest.Require(t)
	settings := map[string]string{"DATABASE_URL": db.Config().ConnString(), "KEY_PROVIDER": "local", "ISSUER": "http://idp.test", "DATA_KEY_PROVIDER": "static", "DATA_MASTER_KEYSET_FILE": cleartexttest.KeysetFile(t)}
	loader := NewConfigLoader(func(key string) string { return settings[key] })
	config := LoadSharedConfig(loader)
	if err := loader.Err(); err != nil {
		t.Fatal(err)
	}
	deps, err := Assemble(context.Background(), config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(deps.Close)
	tenant := pgfixtures.SeedTenant(t, db)
	ctx := tenantports.WithTenantID(t.Context(), tenant.ID)
	client := pgfixtures.SeedClient(t, deps.OAuth2.ClientRepo, tenant.ID)
	user := pgfixtures.SeedUser(t, deps.IdManagement.UserRepo, tenant.ID)
	now := pgfixtures.TestClock()
	app := &appdomain.Application{TenantID: tenant.ID, ID: pgfixtures.NewUUID(t), Name: "Assembled deletion", Kind: appdomain.ApplicationFederated, Status: appdomain.ApplicationActive, Protocol: &appdomain.ApplicationProtocol{Type: appdomain.ApplicationProtocolOIDC, ClientID: client.ClientID}, CreatedAt: now, UpdatedAt: now}
	if err := deps.Application.Repo.Create(ctx, app); err != nil {
		t.Fatal(err)
	}
	token := &oauthdomain.RefreshTokenRecord{TenantID: tenant.ID, ID: pgfixtures.NewUUID(t), FamilyID: pgfixtures.NewUUID(t), Hash: pgfixtures.UniqueID("refresh"), ClientID: client.ClientID, UserID: user.ID, Scopes: []string{"openid"}, IssuedAt: now, ExpiresAt: now.Add(time.Hour), AbsoluteExpiresAt: now.Add(24 * time.Hour)}
	if err := deps.OAuth2.RefreshStore.Create(ctx, token); err != nil {
		t.Fatal(err)
	}
	if err := appusecases.DeleteApplication(ctx, appusecases.ApplicationDeps{Repo: deps.Application.Repo, QuotaRepo: deps.Tenancy.QuotaRepo}, user.ID, app.ID, now); err != nil {
		t.Fatal(err)
	}
	if token, err := deps.OAuth2.RefreshStore.FindByHash(ctx, token.Hash); err != nil || token != nil {
		t.Fatalf("token=%+v error=%v", token, err)
	}
}

//spec:covers REQ-OAUTH2-118, REQ-APPLICATION-018: PostgreSQL は URL のクライアントの同意、トークンとセッションを保存し、アプリケーションの削除で消す。
func TestAssembledPostgresCIMDApplicationDeletion(t *testing.T) {
	db := pgtest.Require(t)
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
	tenant := pgfixtures.SeedTenant(t, db)
	ctx := tenantports.WithTenantID(t.Context(), tenant.ID)
	user := pgfixtures.SeedUser(t, deps.IdManagement.UserRepo, tenant.ID)
	now := pgfixtures.TestClock()
	const clientID = "https://client.example/oauth/client.json"
	client := &oauthdomain.OAuth2Client{
		TenantID: tenant.ID, ClientID: clientID, MetadataDocument: true, Scope: "openid offline_access",
		ClientType: spec.ClientPublic, TokenEndpointAuthMethod: oauthdomain.AuthMethodNone,
		IDTokenSignedResponseAlg: signingdomain.SigAlgRS256, FapiProfile: oauthdomain.FapiNone,
		CreatedAt: now, UpdatedAt: now,
	}
	// 外部文書の取得から独立して、PostgreSQL の保存と削除を観測する。
	if err := testing_oauth2.PutClient(ctx, deps.OAuth2.ClientRepo, client); err != nil {
		t.Fatal(err)
	}
	app := &appdomain.Application{TenantID: tenant.ID, ID: pgfixtures.NewUUID(t), Name: "CIMD", Kind: appdomain.ApplicationFederated, Status: appdomain.ApplicationActive, Protocol: &appdomain.ApplicationProtocol{Type: appdomain.ApplicationProtocolOIDC, ClientID: clientID}, CreatedAt: now, UpdatedAt: now}
	if err := deps.Application.Repo.Create(ctx, app); err != nil {
		t.Fatal(err)
	}
	consent := &oauthdomain.Consent{UserID: user.ID, ClientID: clientID, Scopes: []string{"openid", "offline_access"}, State: oauthdomain.ConsentGranted, GrantedAt: now, ExpiresAt: now.Add(time.Hour)}
	if err := testing_oauth2.PutConsent(ctx, deps.OAuth2.ConsentRepo, tenant.ID, consent); err != nil {
		t.Fatal(err)
	}
	sid := pgfixtures.NewUUID(t)
	if err := deps.Authentication.SessionStore.Create(ctx, &sessiondomain.LoginSession{ID: sid, TenantID: tenant.ID, UserID: user.ID, AuthTime: now.Unix(), AMR: []string{"pwd"}, ACR: "urn:idmagic:acr:pwd", ExpiresAt: now.Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	if err := deps.OAuth2.ClientSessionStore.Upsert(ctx, &oauthdomain.ClientSession{TenantID: tenant.ID, ClientID: clientID, Sid: sid, FirstIssuedAt: now, LastIssuedAt: now}); err != nil {
		t.Fatal(err)
	}
	token := &oauthdomain.RefreshTokenRecord{TenantID: tenant.ID, ID: pgfixtures.NewUUID(t), FamilyID: pgfixtures.NewUUID(t), Hash: pgfixtures.UniqueID("refresh-cimd"), ClientID: clientID, UserID: user.ID, Sid: &sid, Scopes: consent.Scopes, IssuedAt: now, ExpiresAt: now.Add(time.Hour), AbsoluteExpiresAt: now.Add(24 * time.Hour)}
	if err := deps.OAuth2.RefreshStore.Create(ctx, token); err != nil {
		t.Fatal(err)
	}
	if stored, err := deps.OAuth2.RefreshStore.FindByHash(ctx, token.Hash); err != nil || stored == nil || stored.ClientID != clientID || stored.TenantID != tenant.ID {
		t.Fatalf("refresh token=%+v error=%v", stored, err)
	}
	if stored, err := deps.OAuth2.ConsentRepo.Find(ctx, tenant.ID, user.ID, clientID); err != nil || stored == nil || stored.ClientID != clientID {
		t.Fatalf("consent=%+v error=%v", stored, err)
	}
	if sessions, err := deps.OAuth2.ClientSessionStore.ListBySid(ctx, tenant.ID, sid); err != nil || len(sessions) != 1 || sessions[0].ClientID != clientID {
		t.Fatalf("client sessions=%+v error=%v", sessions, err)
	}
	otherTenant := pgfixtures.SeedTenant(t, db)
	otherCtx := tenantports.WithTenantID(t.Context(), otherTenant.ID)
	otherUser := pgfixtures.SeedUser(t, deps.IdManagement.UserRepo, otherTenant.ID)
	otherClient := *client
	otherClient.TenantID = otherTenant.ID
	if err := deps.OAuth2.ClientRepo.InsertClientMetadataDocument(otherCtx, &otherClient); err != nil {
		t.Fatal(err)
	}
	otherConsent := *consent
	otherConsent.UserID = otherUser.ID
	if err := deps.OAuth2.ConsentRepo.Grant(otherCtx, otherTenant.ID, &otherConsent); err != nil {
		t.Fatal(err)
	}
	otherToken := *token
	otherToken.TenantID, otherToken.UserID, otherToken.Sid = otherTenant.ID, otherUser.ID, nil
	otherToken.ID, otherToken.FamilyID, otherToken.Hash = pgfixtures.NewUUID(t), pgfixtures.NewUUID(t), pgfixtures.UniqueID("refresh-cimd")
	if err := deps.OAuth2.RefreshStore.Create(otherCtx, &otherToken); err != nil {
		t.Fatal(err)
	}
	if err := appusecases.DeleteApplication(ctx, appusecases.ApplicationDeps{Repo: deps.Application.Repo, QuotaRepo: deps.Tenancy.QuotaRepo}, user.ID, app.ID, now); err != nil {
		t.Fatal(err)
	}
	if stored, err := deps.OAuth2.RefreshStore.FindByHash(ctx, token.Hash); err != nil || stored != nil {
		t.Fatalf("refresh token after deletion=%+v error=%v", stored, err)
	}
	if stored, err := deps.OAuth2.ConsentRepo.Find(ctx, tenant.ID, user.ID, clientID); err != nil || stored != nil {
		t.Fatalf("consent after deletion=%+v error=%v", stored, err)
	}
	if sessions, err := deps.OAuth2.ClientSessionStore.ListBySid(ctx, tenant.ID, sid); err != nil || len(sessions) != 0 {
		t.Fatalf("client sessions after deletion=%+v error=%v", sessions, err)
	}
	if stored, err := deps.OAuth2.RefreshStore.FindByHash(otherCtx, otherToken.Hash); err != nil || stored == nil || stored.TenantID != otherTenant.ID {
		t.Fatalf("other tenant refresh token=%+v error=%v", stored, err)
	}
	if stored, err := deps.OAuth2.ConsentRepo.Find(otherCtx, otherTenant.ID, otherUser.ID, clientID); err != nil || stored == nil {
		t.Fatalf("other tenant consent=%+v error=%v", stored, err)
	}
}
