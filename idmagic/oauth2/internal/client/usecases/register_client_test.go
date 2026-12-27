package usecases

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	pgstore "github.com/ambi/idmagic/idmagic/oauth2/internal/testing_pgstore"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/tenancy"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"
)

func TestRegisterClientHashesSecret(t *testing.T) {
	repo := pgstore.NewClientRepository(t)
	result, err := RegisterClient(testing_tenant.Default(context.Background()), RegisterClientDeps{ClientRepo: repo}, RegisterClientInput{
		ClientType:              spec.ClientConfidential,
		RedirectURIs:            []string{"https://client.example/cb"},
		TokenEndpointAuthMethod: oauthdomain.AuthMethodClientSecretBasic,
	}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if result.ClientSecret == "" || result.Client.ClientSecretHash == nil {
		t.Fatal("client secret was not issued")
	}
	if *result.Client.ClientSecretHash == result.ClientSecret {
		t.Fatal("client secret was stored in plaintext")
	}
	if !oauthdomain.VerifyClientSecret(result.ClientSecret, *result.Client.ClientSecretHash) {
		t.Fatal("stored client secret hash does not verify")
	}
}

// TestRegisterClient_rejectsWhenHardQuotaExceeded is a test
// for the SCL scenario "Hard Quota を超過したリソース作成は拒否される"
// (docs/modules/tenancy/), applied to the oauth2_clients resource. This
// covers both dynamic client registration and admin client creation since
// CreateAdminOAuth2Client calls RegisterClient internally.
func TestRegisterClient_rejectsWhenHardQuotaExceeded(t *testing.T) {
	ctx := testing_tenant.Default(context.Background())
	repo := pgstore.NewClientRepository(t)
	quotaRepo := tenancy.NewQuotaRepository(pgstore.DB(t))
	limit := 1
	if err := quotaRepo.SetQuota(ctx, tenancydomain.DefaultTenantID, &tenancydomain.TenantQuota{OAuth2Clients: &limit}); err != nil {
		t.Fatalf("SetQuota: %v", err)
	}
	deps := RegisterClientDeps{ClientRepo: repo, QuotaRepo: quotaRepo}
	in := RegisterClientInput{
		ClientType:              spec.ClientConfidential,
		RedirectURIs:            []string{"https://client.example/cb"},
		TokenEndpointAuthMethod: oauthdomain.AuthMethodClientSecretBasic,
	}
	if _, err := RegisterClient(ctx, deps, in, time.Now()); err != nil {
		t.Fatalf("first RegisterClient: %v", err)
	}
	_, err := RegisterClient(ctx, deps, in, time.Now())
	var qErr *tenancydomain.QuotaExceededError
	if !errors.As(err, &qErr) {
		t.Fatalf("expected *domain.QuotaExceededError, got %v", err)
	}
	if qErr.Resource != tenancydomain.ResourceOAuth2Clients {
		t.Fatalf("unexpected resource: %s", qErr.Resource)
	}
}

func TestRegisterPrivateKeyJWTRequiresInlineJWKS(t *testing.T) {
	repo := pgstore.NewClientRepository(t)
	_, err := RegisterClient(testing_tenant.Default(context.Background()), RegisterClientDeps{ClientRepo: repo}, RegisterClientInput{
		ClientType:              spec.ClientConfidential,
		RedirectURIs:            []string{"https://client.example/cb"},
		TokenEndpointAuthMethod: oauthdomain.AuthMethodPrivateKeyJwt,
	}, time.Now())
	if err == nil {
		t.Fatal("expected missing jwks rejection")
	}
}

// 動的登録は外部のクライアントが繰り返し送れるので、不正なメタデータの登録が使用量を占めると、
// 上限の数だけ失敗させるだけで正当な登録まで拒否される。
//
//spec:covers REQ-TENANCY-050: 検証で失敗した登録は oauth2_clients の使用量を残さず、上限いっぱいの正当な登録が成功する。
func TestRegisterClientRejectedMetadataDoesNotConsumeQuota(t *testing.T) {
	ctx := testing_tenant.Default(context.Background())
	quotaRepo := tenancy.NewQuotaRepository(pgstore.DB(t))
	limit := 1
	if err := quotaRepo.SetQuota(ctx, tenancydomain.DefaultTenantID, &tenancydomain.TenantQuota{OAuth2Clients: &limit}); err != nil {
		t.Fatalf("SetQuota: %v", err)
	}
	deps := RegisterClientDeps{ClientRepo: pgstore.NewClientRepository(t), QuotaRepo: quotaRepo}
	rejected := []RegisterClientInput{
		// authorization_code の登録に redirect_uris がない。
		{ClientType: spec.ClientConfidential, TokenEndpointAuthMethod: oauthdomain.AuthMethodClientSecretBasic},
		// private_key_jwt に鍵がない。
		{
			ClientType: spec.ClientConfidential, RedirectURIs: []string{"https://client.example/cb"},
			TokenEndpointAuthMethod: oauthdomain.AuthMethodPrivateKeyJwt,
		},
		// redirect_uri が URL でないので Validate が拒否する。
		{
			ClientType: spec.ClientConfidential, RedirectURIs: []string{"not a url"},
			TokenEndpointAuthMethod: oauthdomain.AuthMethodClientSecretBasic,
		},
	}
	for i, in := range rejected {
		var oauthErr *OAuthError
		if _, err := RegisterClient(ctx, deps, in, time.Now()); !errors.As(err, &oauthErr) {
			t.Fatalf("rejected[%d]: RegisterClient = %v, want an OAuthError", i, err)
		}
	}
	usage, err := quotaRepo.GetUsage(ctx, tenancydomain.DefaultTenantID)
	if err != nil {
		t.Fatal(err)
	}
	if usage.OAuth2Clients != 0 {
		t.Fatalf("oauth2_clients usage after rejected registrations = %d, want 0", usage.OAuth2Clients)
	}
	if _, err := RegisterClient(ctx, deps, RegisterClientInput{
		ClientType: spec.ClientConfidential, RedirectURIs: []string{"https://client.example/cb"},
		TokenEndpointAuthMethod: oauthdomain.AuthMethodClientSecretBasic,
	}, time.Now()); err != nil {
		t.Fatalf("valid registration within the limit: %v", err)
	}
}

//spec:covers REQ-OAUTH2-016: scope を省いた登録の既定は標準の利用者情報のスコープで、offline_access は refresh_token のグラントがあるときだけ足す。
func TestDefaultRegisteredScope(t *testing.T) {
	for _, tt := range []struct {
		grants []spec.GrantType
		want   string
	}{
		{grants: []spec.GrantType{spec.GrantAuthorizationCode}, want: "openid profile email address phone"},
		{grants: []spec.GrantType{spec.GrantAuthorizationCode, spec.GrantRefreshToken}, want: "openid profile email address phone offline_access"},
	} {
		if got := defaultRegisteredScope(tt.grants); got != tt.want {
			t.Errorf("defaultRegisteredScope(%v)=%q, want %q", tt.grants, got, tt.want)
		}
	}
}

//spec:covers REQ-OAUTH2-016: ログアウト用の戻り先は登録した順序のまま保存し、省いた登録は空の一覧にする。
func TestRegisterClientStoresPostLogoutRedirectURIs(t *testing.T) {
	ctx := testing_tenant.Default(context.Background())
	repo := pgstore.NewClientRepository(t)
	deps := RegisterClientDeps{ClientRepo: repo}
	logoutURIs := []string{"https://client.example/logged-out", "https://client.example/bye"}

	registered, err := RegisterClient(ctx, deps, RegisterClientInput{
		ClientType: spec.ClientPublic, RedirectURIs: []string{"https://client.example/cb"},
		PostLogoutRedirectURIs: logoutURIs,
	}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	stored, err := repo.FindByID(ctx, registered.Client.TenantID, registered.Client.ClientID)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(stored.PostLogoutRedirectURIs, logoutURIs) {
		t.Fatalf("stored post_logout_redirect_uris = %v, want %v", stored.PostLogoutRedirectURIs, logoutURIs)
	}

	omitted, err := RegisterClient(ctx, deps, RegisterClientInput{
		ClientType: spec.ClientPublic, RedirectURIs: []string{"https://client.example/cb"},
	}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(omitted.Client.PostLogoutRedirectURIs) != 0 {
		t.Fatalf("omitted post_logout_redirect_uris = %#v, want an empty list", omitted.Client.PostLogoutRedirectURIs)
	}
}

//spec:covers REQ-OAUTH2-016: ホストのある HTTPS でないか、利用者情報かフラグメントを持つログアウトの戻り先を拒否する。
func TestRegisterClientRejectsInvalidPostLogoutRedirectURIs(t *testing.T) {
	ctx := testing_tenant.Default(context.Background())
	for _, uri := range []string{
		"http://client.example/logged-out",
		"https:///logged-out",
		"https://user@client.example/logged-out",
		"https://client.example/logged-out#fragment",
		"com.example.app:/logged-out",
	} {
		t.Run(uri, func(t *testing.T) {
			repo := pgstore.NewClientRepository(t) //nolint:contextcheck // DB はテストの文脈から自分の文脈を作る。
			_, err := RegisterClient(ctx, RegisterClientDeps{ClientRepo: repo}, RegisterClientInput{
				ClientType: spec.ClientPublic, RedirectURIs: []string{"https://client.example/cb"},
				PostLogoutRedirectURIs: []string{"https://client.example/ok", uri},
			}, time.Now())
			var oauthErr *OAuthError
			if !errors.As(err, &oauthErr) || oauthErr.Code != "invalid_client_metadata" {
				t.Fatalf("expected invalid_client_metadata, got %v", err)
			}
			clients, err := repo.FindAll(ctx, tenancydomain.DefaultTenantID)
			if err != nil {
				t.Fatal(err)
			}
			if len(clients) != 0 {
				t.Fatalf("rejected registration stored %d client(s)", len(clients))
			}
		})
	}
}
