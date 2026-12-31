package handlers_http

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	signingdomain "github.com/ambi/idmagic/idmagic/signingkeys/domain"

	"github.com/ambi/idmagic/idmagic/shared/clock"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	claimdomain "github.com/ambi/idmagic/idmagic/claimmapping/domain"
	"github.com/ambi/idmagic/idmagic/oauth2"
	clientports "github.com/ambi/idmagic/idmagic/oauth2/client/ports"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/tenancy"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

//spec:covers REQ-APPLICATION-001, REQ-APPLICATION-006: 管理用の射影は秘密を含めず、保存した設定とクレームだけを表示する。
func TestOIDCConfigurationPreservesManagedValues(t *testing.T) {
	ctx := context.Background()
	repo := oauth2.NewPostgresModule(rows.Isolated(t)).ClientRepo
	now := time.Date(2026, 10, 18, 12, 0, 0, 0, time.UTC)
	client := &oauthdomain.OAuth2Client{
		TenantID: rows.ID(rows.ID("tenant-a")), ClientID: "client", ClientType: spec.ClientConfidential,
		RedirectURIs: []string{"https://rp.example/callback"}, GrantTypes: []spec.GrantType{spec.GrantAuthorizationCode},
		ResponseTypes: []spec.ResponseType{spec.ResponseTypeCode}, Scope: "openid custom",
		TokenEndpointAuthMethod: oauthdomain.AuthMethodPrivateKeyJwt, JwksURI: new("https://rp.example/jwks"),
		IDTokenSignedResponseAlg: signingdomain.SigAlgPS256, CreatedAt: now, UpdatedAt: now,
		RequirePushedAuthorizationRequests: true, DpopBoundAccessTokens: true, FapiProfile: oauthdomain.FapiSecurityProfileV2,
		ClaimPolicy:               &claimdomain.ClaimMappingPolicy{},
		McpEntitlementResourceIDs: []string{"resource-server"},
	}
	client.ClaimPolicy.NameID.SourceAttribute = "employee_id"
	if err := repo.Create(ctx, client); err != nil {
		t.Fatal(err)
	}
	want := &oidcConfig{
		ClientID: "client", ClientType: spec.ClientConfidential,
		RedirectURIs: []string{"https://rp.example/callback"}, GrantTypes: []spec.GrantType{spec.GrantAuthorizationCode},
		ResponseTypes: []spec.ResponseType{spec.ResponseTypeCode}, Scope: "openid custom",
		TokenEndpointAuthMethod: "private_key_jwt", RequirePAR: true, DpopBoundAccessTokens: true,
		FapiProfile: "fapi_2_security_profile", ClientSecretRotatable: false,
		SecretCredentials: []clientSecretMetadata{}, SubSourceAttribute: "employee_id", Rules: []claimMappingRuleResponse{},
		McpEntitlementResourceIDs: []string{"resource-server"},
	}
	got, err := (Deps{ClientRepo: repo}).oidcConfiguration(ctx, rows.ID("tenant-a"), "client", now)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("configuration=%+v err=%v, want %+v", got, err, want)
	}
}

//spec:covers REQ-APPLICATION-002, REQ-APPLICATION-007: カタログの管理操作は同じ所有者の状態と、一度だけ返すシークレットを使う。
func TestOIDCAdministrationPreservesInputsAndOwnerState(t *testing.T) {
	ctx := tenantports.WithTenantID(context.Background(), rows.ID("tenant-a"))
	module := oauth2.NewPostgresModule(rows.Isolated(t))
	var events []spec.DomainEvent
	admin := module.ClientAdministration(func(e spec.DomainEvent) { events = append(events, e) }, nil)
	now := clock.Now()
	created, err := admin.Create(ctx, clientports.CreateAdminOAuth2ClientInput{ActorUserID: "actor", Now: now, Registration: clientports.RegisterClientInput{
		ClientName: "Payroll", ClientType: spec.ClientConfidential, RedirectURIs: []string{"https://rp.example/callback"},
		GrantTypes: []spec.GrantType{spec.GrantAuthorizationCode, spec.GrantRefreshToken}, ResponseTypes: []spec.ResponseType{spec.ResponseTypeCode},
		TokenEndpointAuthMethod: "client_secret_basic", Scope: "openid profile",
	}})
	if err != nil || created == nil || created.Client.ClientID == "" || created.ClientSecret == "" {
		t.Fatalf("create=%+v err=%v", created, err)
	}
	client, err := module.ClientRepo.FindByID(ctx, rows.ID("tenant-a"), created.Client.ClientID)
	if err != nil || client.ClientName == nil || *client.ClientName != "Payroll" || client.CreatedAt != now || len(events) != 1 {
		t.Fatalf("client=%+v events=%v err=%v", client, events, err)
	}
	scope := "openid email"
	requirePAR, dpop := true, true
	redirects := []string{"https://rp.example/new"}
	grants := []spec.GrantType{spec.GrantAuthorizationCode}
	responses := []spec.ResponseType{spec.ResponseTypeCode}
	if _, err := admin.Update(ctx, clientports.UpdateAdminOAuth2ClientInput{ActorUserID: "actor", ClientID: created.Client.ClientID, RedirectURIs: &redirects, GrantTypes: &grants, ResponseTypes: &responses, Scope: &scope, RequirePAR: &requirePAR, DpopBoundTokens: &dpop, Now: now}); err != nil {
		t.Fatal(err)
	}
	config, err := (Deps{ClientRepo: module.ClientRepo}).oidcConfiguration(ctx, rows.ID("tenant-a"), created.Client.ClientID, now)
	if err != nil || config.Scope != scope || !config.RequirePAR || !config.DpopBoundAccessTokens || !reflect.DeepEqual(config.RedirectURIs, redirects) || !reflect.DeepEqual(config.GrantTypes, grants) || !reflect.DeepEqual(config.ResponseTypes, responses) {
		t.Fatalf("config=%+v err=%v", config, err)
	}
	sub := " employee_id "
	rules := []claimdomain.ClaimMappingRule{{ClaimType: "department", Source: claimdomain.ClaimSourceFixed, FixedValue: "eng"}}
	if err := admin.UpdateClaims(ctx, rows.ID("tenant-a"), created.Client.ClientID, clientports.ClientClaimUpdate{SubSourceAttribute: &sub, Rules: &rules, Now: now}); err != nil {
		t.Fatal(err)
	}
	client, err = module.ClientRepo.FindByID(ctx, rows.ID("tenant-a"), created.Client.ClientID)
	if err != nil || client.UpdatedAt != now || client.ClaimPolicy.NameID.SourceAttribute != "employee_id" || !reflect.DeepEqual(client.ClaimPolicy.Rules, rules) {
		t.Fatalf("claim client=%+v err=%v", client, err)
	}
	issued, err := admin.IssueSecret(ctx, clientports.IssueClientSecretInput{ActorUserID: "actor", ClientID: created.Client.ClientID, ExpiresInDays: 30, Now: now})
	if err != nil || issued.ClientSecret == "" || issued.Credential.StatusAt(now) != "active" || len(issued.Credentials) != 2 {
		t.Fatalf("issue=%+v err=%v", issued, err)
	}
	_, err = admin.IssueSecret(ctx, clientports.IssueClientSecretInput{ActorUserID: "actor", ClientID: created.Client.ClientID, ExpiresInDays: 30, Now: now})
	if !errors.Is(err, clientports.ErrClientSecretLimitExceeded) {
		t.Fatalf("limit error=%v", err)
	}
	revoked, err := admin.RevokeSecret(ctx, clientports.RevokeClientSecretInput{ActorUserID: "actor", ClientID: created.Client.ClientID, CredentialID: issued.Credential.ID, Now: now})
	if err != nil || len(revoked.Credentials) != 2 {
		t.Fatalf("revoke=%+v err=%v", revoked, err)
	}
	for _, credential := range revoked.Credentials {
		if credential.ID == issued.Credential.ID && credential.StatusAt(now) != "revoked" {
			t.Fatalf("credential=%+v", credential)
		}
	}
	rotated, err := admin.RotateSecret(ctx, clientports.RotateClientSecretInput{ActorUserID: "actor", ClientID: created.Client.ClientID, GraceDays: 1, Now: now})
	if err != nil || rotated.ClientSecret == "" || rotated.GraceUntil == nil || !rotated.GraceUntil.Equal(now.Add(24*time.Hour)) {
		t.Fatalf("rotate=%+v err=%v", rotated, err)
	}
	if _, err := admin.DeleteForApplication(ctx, rows.ID("tenant-a"), created.Client.ClientID); err != nil {
		t.Fatal(err)
	}
	if client, err := module.ClientRepo.FindByID(ctx, rows.ID("tenant-a"), created.Client.ClientID); err != nil || client != nil {
		t.Fatalf("deleted client=%+v err=%v", client, err)
	}
}

func TestOIDCRegistrationKeepsPublicKeySettings(t *testing.T) {
	ctx := tenantports.WithTenantID(context.Background(), rows.ID("tenant-a"))
	module := oauth2.NewPostgresModule(rows.Isolated(t))
	admin := module.ClientAdministration(func(spec.DomainEvent) {}, nil)
	uri, dn := "https://rp.example/jwks", "CN=client"
	created, err := admin.Create(ctx, clientports.CreateAdminOAuth2ClientInput{ActorUserID: "actor", Now: clock.Now(), Registration: clientports.RegisterClientInput{
		ClientName: "Key client", ClientType: spec.ClientConfidential, GrantTypes: []spec.GrantType{spec.GrantClientCredentials}, TokenEndpointAuthMethod: "private_key_jwt", Scope: "openid", JwksURI: &uri, TlsClientAuthSubjectDN: &dn,
	}})
	if err != nil || created == nil || created.ClientSecret != "" {
		t.Fatalf("create=%+v err=%v", created, err)
	}
	client, err := module.ClientRepo.FindByID(ctx, rows.ID("tenant-a"), created.Client.ClientID)
	if err != nil || client.JwksURI == nil || *client.JwksURI != uri || client.TlsClientAuthSubjectDN == nil || *client.TlsClientAuthSubjectDN != dn {
		t.Fatalf("client=%+v err=%v", client, err)
	}
}

type faultyClients struct {
	clientports.OAuth2ClientRepository
	findErr, listErr error
}

func (r faultyClients) FindByID(ctx context.Context, tenantID, clientID string) (*oauthdomain.OAuth2Client, error) {
	if r.findErr != nil {
		return nil, r.findErr
	}
	return r.OAuth2ClientRepository.FindByID(ctx, tenantID, clientID)
}

func (r faultyClients) ListClientSecretCredentials(ctx context.Context, clientID string) ([]oauthdomain.ClientSecretCredential, error) {
	if r.listErr != nil {
		return nil, r.listErr
	}
	return r.OAuth2ClientRepository.ListClientSecretCredentials(ctx, clientID)
}

func TestOIDCQueriesPreserveMissingValuesAndErrors(t *testing.T) {
	ctx := context.Background()
	repo := oauth2.NewPostgresModule(rows.Isolated(t)).ClientRepo
	now := clock.Now()
	for _, repository := range []clientports.OAuth2ClientRepository{nil, repo} {
		if got, err := (Deps{ClientRepo: repository}).oidcConfiguration(ctx, rows.ID("tenant-a"), "missing", now); got != nil || err != nil {
			t.Fatalf("missing config=%+v err=%v", got, err)
		}
	}
	failure := errors.New("read failed")
	faulty := faultyClients{OAuth2ClientRepository: repo, findErr: failure}
	if _, err := (Deps{ClientRepo: faulty}).oidcConfiguration(ctx, rows.ID("tenant-a"), "client", now); !errors.Is(err, failure) {
		t.Fatalf("config error=%v", err)
	}
	name := "Payroll"
	if err := repo.Create(ctx, &oauthdomain.OAuth2Client{
		TenantID: rows.ID("tenant-a"), ClientID: "client", ClientType: spec.ClientConfidential, ClientName: &name, CreatedAt: now, UpdatedAt: now,
		GrantTypes: []spec.GrantType{spec.GrantClientCredentials}, TokenEndpointAuthMethod: oauthdomain.AuthMethodClientSecretBasic,
		IDTokenSignedResponseAlg: signingdomain.SigAlgPS256, FapiProfile: oauthdomain.FapiNone,
	}); err != nil {
		t.Fatal(err)
	}
	faulty = faultyClients{OAuth2ClientRepository: repo, listErr: failure}
	config, err := (Deps{ClientRepo: faulty}).oidcConfiguration(ctx, rows.ID("tenant-a"), "client", now)
	if err != nil || config == nil || config.SubSourceAttribute != "user_id" || config.SecretCredentials == nil || len(config.Rules) != 0 {
		t.Fatalf("config=%+v err=%v", config, err)
	}
}

func TestOIDCAdministrationPropagatesRefusals(t *testing.T) {
	ctx := tenantports.WithTenantID(context.Background(), rows.ID("tenant-a"))
	module := oauth2.NewPostgresModule(rows.Isolated(t))
	admin := module.ClientAdministration(func(spec.DomainEvent) {}, tenancy.NewQuotaRepository(rows.Isolated(t)))
	if _, err := admin.Create(ctx, clientports.CreateAdminOAuth2ClientInput{Registration: clientports.RegisterClientInput{TokenEndpointAuthMethod: "unknown"}}); err == nil {
		t.Fatal("invalid registration accepted")
	}
	if _, err := admin.Update(ctx, clientports.UpdateAdminOAuth2ClientInput{ClientID: "missing"}); err == nil {
		t.Fatal("missing client updated")
	}
	if err := admin.UpdateClaims(ctx, rows.ID("tenant-a"), "missing", clientports.ClientClaimUpdate{}); !errors.Is(err, clientports.ErrCatalogClientNotFound) {
		t.Fatalf("claim error=%v", err)
	}
	if _, err := admin.IssueSecret(ctx, clientports.IssueClientSecretInput{ClientID: "missing"}); err == nil {
		t.Fatal("missing client received a secret")
	}
	if _, err := admin.RotateSecret(ctx, clientports.RotateClientSecretInput{ClientID: "missing"}); err == nil {
		t.Fatal("missing client rotated")
	}
	if _, err := admin.RevokeSecret(ctx, clientports.RevokeClientSecretInput{ClientID: "missing"}); err == nil {
		t.Fatal("missing client revoked")
	}
}
