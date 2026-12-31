package server_http_test

// OAuth2 の認可要求とデバイス認可を、組み立て地点の全モジュールの結線の上で通すための部品である。
//
// ここに置くのは、Application、サインインポリシー、Authentication の規則が OAuth2 の入口に効くことを
// 確かめるテストが使う部品に限る。OAuth2 に閉じた振る舞いは OAuth2 のテストが確かめる。

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/authentication"

	"github.com/ambi/idmagic/idmagic/oauth2/testing_oauth2"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	"github.com/labstack/echo/v5"

	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	"github.com/ambi/idmagic/idmagic/idmanagement"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	"github.com/ambi/idmagic/idmagic/oauth2"
	clientports "github.com/ambi/idmagic/idmagic/oauth2/client/ports"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	httpadapter "github.com/ambi/idmagic/idmagic/shared/http/server_http"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	signingdomain "github.com/ambi/idmagic/idmagic/signingkeys/domain"
	"github.com/ambi/idmagic/idmagic/signingkeys/testing_keys"
	"github.com/ambi/idmagic/idmagic/tenancy"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

type fakeAuthnResolver struct {
	ctx *authdomain.AuthenticationContext
}

func (f *fakeAuthnResolver) Resolve(_ context.Context, _ authdomain.Headers) (*authdomain.AuthenticationContext, error) {
	return f.ctx, nil
}

const (
	authClientID           = "auth-client"
	authClientSec          = "auth-client-secret"
	authRedirectURI        = "https://app.example.com/cb"
	authFirstPartyClientID = "auth-client-fp"
)

func newAuthorizeTestServer(
	t *testing.T,
	authn *authdomain.AuthenticationContext,
	consent *oauthdomain.Consent,
	options ...func(*httpadapter.Deps),
) (*echo.Echo, *[]spec.DomainEvent) {
	t.Helper()
	clientRepo := oauth2.NewPostgresModule(rows.Isolated(t)).ClientRepo
	userRepo := idmanagement.NewPostgresModule(rows.Isolated(t)).UserRepo
	consentRepo := oauth2.NewPostgresModule(rows.Isolated(t)).ConsentRepo
	secretHash := oauthdomain.HashClientSecret(authClientSec)
	now := time.Now().UTC()
	mustSave(t, testing_oauth2.PutClient(context.Background(), clientRepo, &oauthdomain.OAuth2Client{
		UpdatedAt: time.Now().UTC(), TenantID: tenancydomain.DefaultTenantID,
		ClientID: authClientID, ClientSecretHash: &secretHash,
		ClientType: spec.ClientConfidential, RedirectURIs: []string{authRedirectURI},
		GrantTypes:               []spec.GrantType{spec.GrantAuthorizationCode},
		ResponseTypes:            []spec.ResponseType{spec.ResponseTypeCode},
		TokenEndpointAuthMethod:  oauthdomain.AuthMethodClientSecretBasic,
		Scope:                    "openid profile",
		IDTokenSignedResponseAlg: signingdomain.SigAlgPS256,
		FapiProfile:              oauthdomain.FapiNone,
		CreatedAt:                now,
	}))
	// first-party クライアント : consent をスキップする検証用。
	mustSave(t, testing_oauth2.PutClient(context.Background(), clientRepo, &oauthdomain.OAuth2Client{
		UpdatedAt: time.Now().UTC(), TenantID: tenancydomain.DefaultTenantID,
		ClientID: authFirstPartyClientID, ClientType: spec.ClientPublic,
		RedirectURIs:             []string{authRedirectURI},
		GrantTypes:               []spec.GrantType{spec.GrantAuthorizationCode},
		ResponseTypes:            []spec.ResponseType{spec.ResponseTypeCode},
		TokenEndpointAuthMethod:  oauthdomain.AuthMethodNone,
		Scope:                    "openid profile idmagic.admin",
		IDTokenSignedResponseAlg: signingdomain.SigAlgPS256,
		FapiProfile:              oauthdomain.FapiNone,
		FirstParty:               true,
		CreatedAt:                now,
	}))
	if authn != nil {
		mustSave(t, testing_put.User(context.Background(), userRepo, &userdomain.User{
			ID: authn.UserID, PreferredUsername: "alice",
			TenantID: tenancydomain.DefaultTenantID, CreatedAt: now, UpdatedAt: now,
		}))
	}
	if consent != nil {
		mustSave(t, testing_oauth2.PutConsent(context.Background(), consentRepo, tenancydomain.DefaultTenantID, consent))
	}
	e := echo.New()
	emitted := &[]spec.DomainEvent{}
	deps := httpadapter.Deps{
		Issuer: "http://test",
		Emit:   func(e spec.DomainEvent) { *emitted = append(*emitted, e) },
		OAuth2: oauth2.Module{
			ClientRepo: clientRepo, ConsentRepo: consentRepo,
			RequestStore: oauth2.NewPostgresModule(rows.Isolated(t)).RequestStore, CodeStore: oauth2.NewPostgresModule(rows.Isolated(t)).CodeStore, PARStore: oauth2.NewPostgresModule(rows.Isolated(t)).PARStore,
		},
		UserRepo: userRepo,
	}
	if authn != nil {
		deps.Authentication.AuthnResolver = &fakeAuthnResolver{ctx: authn}
	}
	for _, option := range options {
		option(&deps)
	}
	httpadapter.Register(e, deps)
	return e, emitted
}

func authorizeQuery(extra url.Values) url.Values {
	q := url.Values{
		"client_id":             {authClientID},
		"redirect_uri":          {authRedirectURI},
		"response_type":         {"code"},
		"scope":                 {"openid profile"},
		"code_challenge":        {"abcdef0123456789abcdef0123456789abcdef0123ab"},
		"code_challenge_method": {"S256"},
	}
	maps.Copy(q, extra)
	return q
}

func runAuthorize(t *testing.T, e *echo.Echo, q url.Values) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/realms/default/authorize?"+q.Encode(), http.NoBody)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec
}

type deviceFixture struct {
	e           *echo.Echo
	clientRepo  clientports.OAuth2ClientRepository
	deviceStore oauthports.DeviceCodeStore
	authn       *fakeAuthnResolver
}

func tenantContext(id string) context.Context {
	return tenantports.WithTenant(context.Background(), &tenancydomain.Tenant{UpdatedAt: time.Now().UTC(), ID: id, DisplayName: id, Status: tenancydomain.TenantStatusActive, CreatedAt: time.Now().UTC()}, "https://idp.example/realms/"+id, "/realms/"+id)
}

func newDeviceServer(t *testing.T, options ...func(*httpadapter.Deps)) deviceFixture {
	t.Helper()
	clientRepo := oauth2.NewPostgresModule(rows.Isolated(t)).ClientRepo
	// テスト用クライアントをシード
	mustSave(t, testing_oauth2.PutClient(context.Background(), clientRepo, &oauthdomain.OAuth2Client{
		IDTokenSignedResponseAlg: signingdomain.SigAlgPS256, UpdatedAt: time.Now().UTC(), TenantID: tenancydomain.DefaultTenantID,
		ClientID:                "device-client",
		ClientType:              spec.ClientPublic,
		RedirectURIs:            []string{"https://device.example/cb"},
		GrantTypes:              []spec.GrantType{spec.GrantDeviceCode},
		ResponseTypes:           []spec.ResponseType{spec.ResponseTypeCode},
		TokenEndpointAuthMethod: oauthdomain.AuthMethodNone,
		Scope:                   "openid profile",
		FapiProfile:             oauthdomain.FapiNone,
		CreatedAt:               time.Now().UTC(),
	}))

	deviceStore := oauth2.NewPostgresModule(rows.Isolated(t)).DeviceCodeStore
	userRepo := idmanagement.NewPostgresModule(rows.Isolated(t)).UserRepo
	mustSave(t, testing_put.User(context.Background(), userRepo, &userdomain.User{
		ID: rows.ID("user-1"), TenantID: tenancydomain.DefaultTenantID, PreferredUsername: "alice",
		Lifecycle: userdomain.UserLifecycle{Status: idmdomain.UserStatusActive}, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}))
	authn := &fakeAuthnResolver{
		ctx: &authdomain.AuthenticationContext{UserID: rows.ID("user-1")},
	}

	e := echo.New()
	keyStore, err := testing_keys.NewDefaultTenantKeyStore(t, rows.Isolated(t))
	if err != nil {
		t.Fatal(err)
	}
	tokenIssuer := oauth2.NewJWTSigner("http://test", keyStore)
	deps := httpadapter.Deps{
		Issuer:     "http://test",
		TenantRepo: tenancy.NewPostgresModule(rows.Isolated(t)).TenantRepo,
		OAuth2: oauth2.Module{
			ClientRepo: clientRepo, DeviceCodeStore: deviceStore, RefreshStore: oauth2.NewPostgresModule(rows.Isolated(t)).RefreshStore,
		},
		Authentication: authentication.Module{AuthnResolver: authn},
		KeyStore:       keyStore,
		TokenIssuer:    tokenIssuer,
		UserRepo:       userRepo,
	}
	// default tenant をシード
	mustSave(t, testing_tenant.Put(context.Background(), deps.TenantRepo, &tenancydomain.Tenant{
		DisplayName: "Tenant", CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(), ID: tenancydomain.DefaultTenantID,
		Realm:  tenancydomain.DefaultRealm,
		Status: tenancydomain.TenantStatusActive,
	}))

	for _, option := range options {
		option(&deps)
	}
	httpadapter.Register(e, deps)

	return deviceFixture{
		e:           e,
		clientRepo:  clientRepo,
		deviceStore: deviceStore,
		authn:       authn,
	}
}

func oauthContractJSON(t *testing.T, rec *httptest.ResponseRecorder, status int) map[string]any {
	t.Helper()
	if rec.Code != status || !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("status=%d headers=%v body=%s", rec.Code, rec.Header(), rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body == nil {
		t.Fatalf("JSON=%v err=%v", body, err)
	}
	return body
}

func oauthContractProblem(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if rec.Code != status || rec.Header().Get("Content-Type") != "application/problem+json" {
		t.Fatalf("status=%d headers=%v body=%s", rec.Code, rec.Header(), rec.Body.String())
	}
	body := problemWithoutInstance(t, rec.Body.Bytes())
	if body["type"] != "urn:idmagic:error:"+code || body["status"] != float64(status) {
		t.Fatalf("Problem=%v", body)
	}
}

func oauthContractError(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	body := oauthContractJSON(t, rec, status)
	if body["error"] != code {
		t.Fatalf("OAuth error=%v", body)
	}
	if description, ok := body["error_description"].(string); !ok || description == "" {
		t.Fatalf("error_description=%v", body)
	}
}

func newSingleTenantRepo() *singleTenantRepo {
	now := time.Now().UTC()
	return &singleTenantRepo{tenant: &tenancydomain.Tenant{DisplayName: "Tenant", UpdatedAt: time.Now().UTC(), ID: rows.ID("acme"), Realm: "acme", Status: tenancydomain.TenantStatusActive, CreatedAt: now}}
}

func keyAdminUser(sub string, roles []string) *userdomain.User {
	now := time.Now().UTC()
	return &userdomain.User{
		ID: sub, PreferredUsername: sub, TenantID: rows.ID("acme"), Roles: roles,
		CreatedAt: now, UpdatedAt: now,
	}
}

func problemWithoutInstance(t *testing.T, body []byte) map[string]any {
	t.Helper()
	var problem map[string]any
	if err := json.Unmarshal(body, &problem); err != nil {
		t.Fatalf("problem 本文を JSON として読めない body=%s: %v", body, err)
	}
	delete(problem, "instance")
	return problem
}

type singleTenantRepo struct {
	tenant *tenancydomain.Tenant
}

func (r *singleTenantRepo) FindByID(_ context.Context, id string) (*tenancydomain.Tenant, error) {
	if r.tenant.ID == id {
		return r.tenant, nil
	}
	if id == tenancydomain.DefaultTenantID {
		return &tenancydomain.Tenant{DisplayName: "Tenant", CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(), ID: tenancydomain.DefaultTenantID, Realm: tenancydomain.DefaultRealm, Status: tenancydomain.TenantStatusActive}, nil
	}
	return nil, nil //nolint:nilnil // 見つからないテナントを表す。
}

func (r *singleTenantRepo) FindByRealm(_ context.Context, realm string) (*tenancydomain.Tenant, error) {
	if r.tenant.Realm == realm {
		return r.tenant, nil
	}
	if realm == tenancydomain.DefaultRealm {
		return &tenancydomain.Tenant{DisplayName: "Tenant", CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(), ID: tenancydomain.DefaultTenantID, Realm: tenancydomain.DefaultRealm, Status: tenancydomain.TenantStatusActive}, nil
	}
	return nil, nil //nolint:nilnil // 見つからないテナントを表す。
}

func (r *singleTenantRepo) FindAll(_ context.Context) ([]*tenancydomain.Tenant, error) {
	return []*tenancydomain.Tenant{r.tenant}, nil
}

func (r *singleTenantRepo) ListPage(ctx context.Context, page tenantports.TenantPage) ([]*tenancydomain.Tenant, error) {
	all, err := r.FindAll(ctx)
	return tenantports.PageTenants(all, page), err
}

func (r *singleTenantRepo) Create(_ context.Context, _ *tenancydomain.Tenant) error { return nil }

func (r *singleTenantRepo) Update(context.Context, string, func(*tenancydomain.Tenant) (*tenancydomain.Tenant, error)) (*tenancydomain.Tenant, error) {
	panic("unexpected mutation in read-only tenant fixture")
}

func (r *singleTenantRepo) Delete(_ context.Context, _ string) error { return nil }

func (r *singleTenantRepo) Discard(context.Context, string) error { return nil }
