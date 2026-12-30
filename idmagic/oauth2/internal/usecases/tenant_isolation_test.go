package usecases_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	"github.com/ambi/idmagic/idmagic/idmanagement"
	pgstore "github.com/ambi/idmagic/idmagic/oauth2/internal/testing_pgstore"

	"github.com/ambi/idmagic/idmagic/shared/security/entropy"

	signingdomain "github.com/ambi/idmagic/idmagic/signingkeys/domain"

	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"

	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	authorizationusecases "github.com/ambi/idmagic/idmagic/oauth2/internal/authorization/usecases"
	deviceusecases "github.com/ambi/idmagic/idmagic/oauth2/internal/device/usecases"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	tokenusecases "github.com/ambi/idmagic/idmagic/oauth2/internal/token/usecases"
	oauthusecases "github.com/ambi/idmagic/idmagic/oauth2/internal/usecases"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

func tenantContext(id string) context.Context {
	return tenantports.WithTenant(context.Background(), &tenancydomain.Tenant{
		ID: id, DisplayName: id, Status: tenancydomain.TenantStatusActive, CreatedAt: time.Now().UTC(),
	}, "https://idp.example/realms/"+id, "/realms/"+id)
}

type fakeTokenIssuer struct{}

func (*fakeTokenIssuer) SignAccessToken(context.Context, oauthports.AccessTokenInput) (string, string, error) {
	return "access-token", "jti-1", nil
}

func (*fakeTokenIssuer) SignIDToken(context.Context, oauthports.IDTokenInput) (string, error) {
	return "id-token", nil
}
func (*fakeTokenIssuer) AccessTokenTTLSeconds() int { return 600 }
func (*fakeTokenIssuer) IDTokenTTLSeconds() int     { return 3600 }

func TestAuthorizeCannotResolveAnotherTenantClient(t *testing.T) {
	clients := pgstore.NewClientRepository(t)
	clients.Seed(&oauthdomain.OAuth2Client{
		TenantID: tenancydomain.DefaultTenantID, ClientID: "web-app", ClientType: spec.ClientPublic,
		RedirectURIs:            []string{"https://app.example/callback"},
		GrantTypes:              []spec.GrantType{spec.GrantAuthorizationCode},
		ResponseTypes:           []spec.ResponseType{spec.ResponseTypeCode},
		TokenEndpointAuthMethod: oauthdomain.AuthMethodNone, Scope: "openid",
		IDTokenSignedResponseAlg: signingdomain.SigAlgPS256, FapiProfile: oauthdomain.FapiNone,
		CreatedAt: time.Now().UTC(),
	})
	_, err := authorizationusecases.Authorize(tenantContext(pgstore.ID("acme")), authorizationusecases.AuthorizeDeps{
		ClientRepo: clients, RequestStore: pgstore.NewAuthorizationRequestStore(t),
	}, authorizationusecases.AuthorizeRequestInput{
		ClientID: "web-app", RedirectURI: "https://app.example/callback",
		ResponseType: string(spec.ResponseTypeCode), Scope: "openid",
		CodeChallenge: "challenge", CodeChallengeMethod: string(spec.CodeChallengeMethodS256),
	})
	assertOAuthErrorCode(t, err, "invalid_client")
}

func TestAuthorizationCodeCannotCrossTenantBoundary(t *testing.T) {
	codes := pgstore.NewAuthorizationCodeStore(t)
	if err := codes.Create(tenantContext(pgstore.ID("acme")), &oauthdomain.AuthorizationCodeRecord{
		Code: "AC1", TenantID: pgstore.ID("acme"), AuthorizationRequestID: "7856cb4e-7405-4d24-9c04-475cbb13f6f1",
		ClientID: "web-app", UserID: pgstore.ID("user"), RedirectURI: "https://app.example/callback",
		CodeChallenge: "challenge", CodeChallengeMethod: spec.CodeChallengeMethodS256,
		State: spec.AuthCodeRecordIssued, IssuedAt: time.Now().UTC(),
		ExpiresAt: time.Now().UTC().Add(time.Minute),
	}); err != nil {
		t.Fatal(err)
	}
	_, err := tokenusecases.ExchangeCodeForToken(tenantContext(tenancydomain.DefaultTenantID), tokenusecases.ExchangeCodeDeps{
		CodeStore: codes,
	}, tokenusecases.ExchangeCodeInput{
		ClientID: "web-app", Code: "AC1", CodeVerifier: "verifier",
		RedirectURI: "https://app.example/callback",
	})
	assertOAuthErrorCode(t, err, "invalid_grant")
}

func TestRefreshTokenCannotCrossTenantBoundary(t *testing.T) {
	clients := pgstore.NewClientRepository(t)
	// 同じ client_id を二つのテナントに置けるのは、URL の client_id だけである。
	// client_id の違いで拒否されると、テナントの境界を確かめたことにならない。
	const clientID = "https://app.example/client.json"
	for _, tenantID := range []string{tenancydomain.DefaultTenantID, pgstore.ID("acme")} {
		clients.Seed(&oauthdomain.OAuth2Client{
			TenantID: tenantID, ClientID: clientID, ClientType: spec.ClientPublic, MetadataDocument: true,
			ApplicationID: pgstore.ID("app of " + tenantID),
			RedirectURIs:  []string{"https://app.example/cb"},
			GrantTypes:    []spec.GrantType{spec.GrantAuthorizationCode, spec.GrantRefreshToken},
			ResponseTypes: []spec.ResponseType{spec.ResponseTypeCode}, Scope: "openid",
		})
	}
	users := idmanagement.NewPostgresModule(pgstore.DB(t)).UserRepo
	if err := testing_put.User(context.Background(), users, &userdomain.User{
		ID: pgstore.ID("user"), TenantID: tenancydomain.DefaultTenantID, PreferredUsername: "alice",
		PasswordHash: "hash", CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}

	pgstore.SeedUsers(t, pgstore.ID("acme"), pgstore.ID("acme-user"))
	store := pgstore.NewRefreshTokenStore(t)
	gen, err := oauthdomain.GenerateInitialRefreshToken(clientID, pgstore.ID("acme-user"), []string{"openid"}, nil, nil, nil, time.Now().UTC(), entropy.Crypto())
	if err != nil {
		t.Fatal(err)
	}
	gen.Record.TenantID = pgstore.ID("acme") // テナント "acme" 発行
	if err := store.Create(tenantContext(pgstore.ID("acme")), gen.Record); err != nil {
		t.Fatal(err)
	}

	_, err = tokenusecases.RefreshTokens(tenantContext(tenancydomain.DefaultTenantID), tokenusecases.RefreshDeps{
		ClientRepo: clients, UserRepo: users, RefreshStore: store,
	}, tokenusecases.RefreshInput{ClientID: clientID, RefreshToken: gen.Token}, time.Now().UTC())
	assertOAuthErrorCode(t, err, "invalid_grant")
}

func TestDeviceCodeCannotCrossTenantBoundary(t *testing.T) {
	clients := pgstore.NewClientRepository(t)
	clients.Seed(&oauthdomain.OAuth2Client{
		TenantID: tenancydomain.DefaultTenantID, ClientID: "tv-app", ClientType: spec.ClientPublic,
		RedirectURIs:            []string{"https://tv.example/cb"},
		GrantTypes:              []spec.GrantType{spec.GrantDeviceCode, spec.GrantRefreshToken},
		ResponseTypes:           []spec.ResponseType{},
		TokenEndpointAuthMethod: oauthdomain.AuthMethodNone, Scope: "openid",
		IDTokenSignedResponseAlg: signingdomain.SigAlgPS256, FapiProfile: oauthdomain.FapiNone,
		CreatedAt: time.Now().UTC(),
	})
	users := idmanagement.NewPostgresModule(pgstore.DB(t)).UserRepo
	now := time.Now().UTC()
	if err := testing_put.User(context.Background(), users, &userdomain.User{
		ID: pgstore.ID("user"), TenantID: tenancydomain.DefaultTenantID, PreferredUsername: "alice",
		PasswordHash: "hash", CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}

	deviceStore := pgstore.NewDeviceCodeStore(t)
	deviceCode := "DEVCODE-acme-1234567890"
	sub := pgstore.ID("user")
	authTime := now.Unix()
	rec := &oauthdomain.DeviceAuthorization{
		DeviceCodeHash:  oauthdomain.HashDeviceCode(deviceCode),
		TenantID:        pgstore.ID("acme"), // テナント "acme" 発行
		UserCode:        "ABCD-EFGH",
		ClientID:        "tv-app",
		Scopes:          []string{"openid"},
		State:           spec.DeviceFlowApproved,
		UserID:          &sub,
		AuthTime:        &authTime,
		IntervalSeconds: 5,
		IssuedAt:        now,
		ExpiresAt:       now.Add(10 * time.Minute),
	}
	if err := deviceStore.Create(tenantContext(pgstore.ID("acme")), rec); err != nil {
		t.Fatal(err)
	}

	_, err := deviceusecases.ExchangeDeviceCode(tenantContext(tenancydomain.DefaultTenantID), deviceusecases.ExchangeDeviceCodeDeps{
		ClientRepo: clients, UserRepo: users, DeviceCodeStore: deviceStore,
		RefreshStore: pgstore.NewRefreshTokenStore(t), TokenIssuer: &fakeTokenIssuer{},
	}, deviceusecases.ExchangeDeviceCodeInput{ClientID: "tv-app", DeviceCode: deviceCode}, now.Add(20*time.Second))
	assertOAuthErrorCode(t, err, "invalid_grant")
}

func assertOAuthErrorCode(t *testing.T, err error, code string) {
	t.Helper()
	oauthErr := &oauthusecases.OAuthError{}
	ok := errors.As(err, &oauthErr)
	if !ok || oauthErr.Code != code {
		t.Fatalf("error = %#v, want OAuth code %s", err, code)
	}
}
