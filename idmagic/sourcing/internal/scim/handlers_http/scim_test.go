package handlers_http_test

// 主要ユースケース追跡: REQ-SOURCING-002。

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
	"github.com/ambi/idmagic/idmagic/sourcing"

	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	"github.com/ambi/idmagic/idmagic/idmanagement"
	groupdomain "github.com/ambi/idmagic/idmagic/idmanagement/group/domain"
	groupports "github.com/ambi/idmagic/idmagic/idmanagement/group/ports"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"

	"github.com/ambi/idmagic/idmagic/apitoken"
	apitokendomain "github.com/ambi/idmagic/idmagic/apitoken/domain"

	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"

	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	"github.com/labstack/echo/v5"

	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	scimhttp "github.com/ambi/idmagic/idmagic/sourcing/internal/scim/handlers_http"
	scimusecases "github.com/ambi/idmagic/idmagic/sourcing/internal/scim/usecases"
	scimports "github.com/ambi/idmagic/idmagic/sourcing/scim/ports"
)

type scimTokenCodec struct {
	results  map[string]*oauthports.IntrospectionResult
	sequence int
}

func newScimTokenCodec() *scimTokenCodec {
	return &scimTokenCodec{results: map[string]*oauthports.IntrospectionResult{}}
}

func (c *scimTokenCodec) SignAccessToken(_ context.Context, in oauthports.AccessTokenInput) (string, string, error) {
	c.sequence++
	token, jti := fmt.Sprintf("jwt-%d", c.sequence), fmt.Sprintf("jti-%d", c.sequence)
	c.results[token] = &oauthports.IntrospectionResult{
		Active: true, Managed: in.Managed, JTI: jti, ClientID: in.Client.ClientID,
		Sub: in.Sub, Scope: strings.Join(in.Scopes, " "), Aud: append([]string(nil), in.Audiences...), Iat: in.AuthTime, Exp: in.ExpiresAt, SenderConstraint: in.SenderConstraint,
	}
	return token, jti, nil
}

func (*scimTokenCodec) SignIDToken(context.Context, oauthports.IDTokenInput) (string, error) {
	return "", nil
}

func (*scimTokenCodec) AccessTokenTTLSeconds() int { return 600 }
func (*scimTokenCodec) IDTokenTTLSeconds() int     { return 3600 }

func (c *scimTokenCodec) IntrospectAccessToken(_ context.Context, token string) (*oauthports.IntrospectionResult, error) {
	if result := c.results[token]; result != nil {
		clone := *result
		return &clone, nil
	}
	return &oauthports.IntrospectionResult{Active: false}, nil
}

func newTestApiTokenService(t *testing.T, options ...apitoken.Option) *apitoken.Service {
	t.Helper()
	// トークンが参照する利用者を先に置く。SCIM の一覧に混ざらないように、別のテナントに置く。
	now := time.Now().UTC()
	if err := testing_put.User(t.Context(), idmanagement.NewPostgresModule(rows.Isolated(t)).UserRepo, &userdomain.User{
		ID: rows.ID("admin-test"), TenantID: rows.ID("tenant-b"), PreferredUsername: "admin-test", CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	codec := newScimTokenCodec()
	options = append(options, apitoken.WithTokenIssuer(codec), apitoken.WithTokenIntrospector(codec))
	return apitoken.New(apitoken.NewPostgresModule(rows.Isolated(t)).Repo, options...)
}

func newScopedScimHarness(t *testing.T) (*echo.Echo, *apitoken.Service) {
	t.Helper()
	userRepo := idmanagement.NewPostgresModule(rows.Isolated(t)).UserRepo
	groupRepo := idmanagement.NewPostgresModule(rows.Isolated(t)).GroupRepo
	scimRepo := sourcing.NewPostgresModule(rows.Isolated(t)).ScimRepo
	scimUsecases := scimusecases.NewUsecases(scimRepo, userRepo, groupRepo, scimUserLifecycle(userRepo), func(spec.DomainEvent) {}, scimIdentityWrites(t, scimRepo, userRepo, groupRepo, func(spec.DomainEvent) {}))
	apiTokens := newTestApiTokenService(t)

	e := echo.New()
	deps := support.Deps{Emit: func(spec.DomainEvent) {}}
	scimhttp.RegisterRoutes(e.Group("", testing_tenant.ResolveDefaultAt(deps.Issuer)), scimhttp.Deps{
		Deps: deps, Authenticator: &support.Authenticator{Principals: idmanagement.Module{UserRepo: userRepo, GroupRepo: groupRepo}.Principals()},
		Usecases: scimUsecases, ApiTokenAuthenticator: apiTokens,
	})
	return e, apiTokens
}

// SCL policies ScimDiscovery / ScimReadUsers / ScimWriteUsers /
// ScimReadGroups / ScimWriteGroups の route mapping を固定する。
// 要求すること、および Discovery が scim:* のいずれか 1 つで参照できることを
// ここで固定する。拒否が防いだ効果は
// TestScimBearerAuthorization_RefusesAndLeavesTheResourceUnchanged が観測する。
//
//spec:covers RFC7644-BEARER-AUTHORIZATION, RFC7644-BEARER-DISCOVERY: 15 経路それぞれがその操作に該当するスコープを要求し、Discovery は `scim:*` のいずれかで参照できる。
func TestScimRoutesRequireOperationScope(t *testing.T) {
	e, apiTokens := newScopedScimHarness(t)
	ctx := context.Background()
	type routeCase struct {
		name   string
		method string
		path   string
		scope  apitokendomain.Scope
		wrong  apitokendomain.Scope
	}
	cases := []routeCase{
		{name: "service provider config", method: http.MethodGet, path: "/scim/v2/ServiceProviderConfig", scope: apitokendomain.ScopeScimUsersRead, wrong: apitokendomain.ScopeUsersRead},
		{name: "resource types", method: http.MethodGet, path: "/scim/v2/ResourceTypes", scope: apitokendomain.ScopeScimGroupsWrite, wrong: apitokendomain.ScopeGroupsRead},
		{name: "schemas", method: http.MethodGet, path: "/scim/v2/Schemas", scope: apitokendomain.ScopeScimGroupsRead, wrong: apitokendomain.ScopeSettingsRead},
		{name: "list users", method: http.MethodGet, path: "/scim/v2/Users", scope: apitokendomain.ScopeScimUsersRead, wrong: apitokendomain.ScopeScimGroupsRead},
		{name: "create user", method: http.MethodPost, path: "/scim/v2/Users", scope: apitokendomain.ScopeScimUsersWrite, wrong: apitokendomain.ScopeScimUsersRead},
		{name: "get user", method: http.MethodGet, path: "/scim/v2/Users/missing", scope: apitokendomain.ScopeScimUsersRead, wrong: apitokendomain.ScopeScimUsersWrite},
		{name: "replace user", method: http.MethodPut, path: "/scim/v2/Users/missing", scope: apitokendomain.ScopeScimUsersWrite, wrong: apitokendomain.ScopeScimUsersRead},
		{name: "patch user", method: http.MethodPatch, path: "/scim/v2/Users/missing", scope: apitokendomain.ScopeScimUsersWrite, wrong: apitokendomain.ScopeScimGroupsWrite},
		{name: "delete user", method: http.MethodDelete, path: "/scim/v2/Users/missing", scope: apitokendomain.ScopeScimUsersWrite, wrong: apitokendomain.ScopeScimGroupsWrite},
		{name: "list groups", method: http.MethodGet, path: "/scim/v2/Groups", scope: apitokendomain.ScopeScimGroupsRead, wrong: apitokendomain.ScopeScimUsersRead},
		{name: "create group", method: http.MethodPost, path: "/scim/v2/Groups", scope: apitokendomain.ScopeScimGroupsWrite, wrong: apitokendomain.ScopeScimGroupsRead},
		{name: "get group", method: http.MethodGet, path: "/scim/v2/Groups/missing", scope: apitokendomain.ScopeScimGroupsRead, wrong: apitokendomain.ScopeScimGroupsWrite},
		{name: "replace group", method: http.MethodPut, path: "/scim/v2/Groups/missing", scope: apitokendomain.ScopeScimGroupsWrite, wrong: apitokendomain.ScopeScimGroupsRead},
		{name: "patch group", method: http.MethodPatch, path: "/scim/v2/Groups/missing", scope: apitokendomain.ScopeScimGroupsWrite, wrong: apitokendomain.ScopeScimUsersWrite},
		{name: "delete group", method: http.MethodDelete, path: "/scim/v2/Groups/missing", scope: apitokendomain.ScopeScimGroupsWrite, wrong: apitokendomain.ScopeScimUsersWrite},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			valid, _, err := apiTokens.Issue(ctx, tenancydomain.DefaultTenantID, rows.ID("admin-test"), tc.name, []string{string(tc.scope)}, 1, "")
			if err != nil {
				t.Fatal(err)
			}
			invalid, _, err := apiTokens.Issue(ctx, tenancydomain.DefaultTenantID, rows.ID("admin-test"), tc.name+" wrong", []string{string(tc.wrong)}, 1, "")
			if err != nil {
				t.Fatal(err)
			}
			call := func(token string) *httptest.ResponseRecorder {
				req := httptest.NewRequest(tc.method, tc.path, bytes.NewBufferString(`{}`))
				req.Header.Set("Authorization", "Bearer "+token)
				req.Header.Set("Content-Type", "application/scim+json")
				rec := httptest.NewRecorder()
				e.ServeHTTP(rec, req)
				return rec
			}
			if status := call(valid).Code; status == http.StatusUnauthorized || status == http.StatusForbidden {
				t.Fatalf("valid scope %q rejected", tc.scope)
			}
			invalidResponse := call(invalid)
			if invalidResponse.Code != http.StatusForbidden {
				t.Fatalf("wrong scope %q status = %d, want 403", tc.wrong, invalidResponse.Code)
			}
			if got := invalidResponse.Header().Get("WWW-Authenticate"); !strings.Contains(got, `error="insufficient_scope"`) {
				t.Fatalf("WWW-Authenticate = %q, want insufficient_scope", got)
			}
		})
	}
}

// scimHarness は SCIM の HTTP 入口を リポジトリへ結線した一式である。
// 要求が製品側の状態に及ぼした効果、および拒否が効果を防いだことを応答の外側から
// 読めるよう、リポジトリを公開する。
type scimHarness struct {
	echo          *echo.Echo
	usecases      *scimusecases.Usecases
	apiTokens     *apitoken.Service
	userRepo      userports.UserRepository
	groupRepo     groupports.GroupRepository
	scimRepo      scimports.ScimRepository
	authenticator *support.Authenticator
}

// tokenOptions は API トークンの検証側へ渡す。失効や期限切れを観測するテストが
// 時計を差し替えるために使う。
func newScimHarness(t *testing.T, tokenOptions ...apitoken.Option) scimHarness {
	t.Helper()
	userRepo := idmanagement.NewPostgresModule(rows.Isolated(t)).UserRepo
	groupRepo := idmanagement.NewPostgresModule(rows.Isolated(t)).GroupRepo
	scimRepo := sourcing.NewPostgresModule(rows.Isolated(t)).ScimRepo
	usecasesInst := scimusecases.NewUsecases(scimRepo, userRepo, groupRepo, scimUserLifecycle(userRepo), func(spec.DomainEvent) {}, scimIdentityWrites(t, scimRepo, userRepo, groupRepo, func(spec.DomainEvent) {}))
	apiTokens := newTestApiTokenService(t, tokenOptions...)

	sd := support.Deps{Emit: func(spec.DomainEvent) {}}
	authenticator := &support.Authenticator{Principals: idmanagement.Module{UserRepo: userRepo, GroupRepo: groupRepo}.Principals()}
	scimDeps := scimhttp.Deps{Deps: sd, Authenticator: authenticator, Usecases: usecasesInst, ApiTokenAuthenticator: apiTokens}

	e := echo.New()
	scimhttp.RegisterRoutes(e.Group("", testing_tenant.ResolveDefaultAt(sd.Issuer)), scimDeps)
	return scimHarness{
		echo: e, usecases: usecasesInst, apiTokens: apiTokens,
		userRepo: userRepo, groupRepo: groupRepo, scimRepo: scimRepo, authenticator: authenticator,
	}
}

// newScimTestHarness wires the SCIM HTTP handler against the
// repositories, matching the setup TestScimInboundProvisioning /
// TestScimGroupSync use, for tests that only need list/filter behavior.
func newScimTestHarness(t *testing.T) (*echo.Echo, *scimusecases.Usecases, *apitoken.Service) {
	t.Helper()
	h := newScimHarness(t)
	return h.echo, h.usecases, h.apiTokens
}

func issueAllScimToken(t *testing.T, apiTokens *apitoken.Service) string {
	t.Helper()
	literal, _, err := apiTokens.Issue(context.Background(), tenancydomain.DefaultTenantID, rows.ID("admin-test"), "SCIM integration", []string{
		string(apitokendomain.ScopeScimUsersRead), string(apitokendomain.ScopeScimUsersWrite),
		string(apitokendomain.ScopeScimGroupsRead), string(apitokendomain.ScopeScimGroupsWrite),
	}, 30, "")
	if err != nil {
		t.Fatal(err)
	}
	return literal
}

func doScimGet(t *testing.T, e *echo.Echo, tokenStr, path string) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, http.NoBody)
	req.Header.Set("Authorization", "Bearer "+tokenStr)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	var body map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	return rec, body
}

// filter、startIndex、count の契約を固定する (interfaces.ListScimUsers、
// scenario "SCIM clientはUsersとGroups collectionを検索できる")。
func TestScimListUsersFilterAndPagination(t *testing.T) {
	ctx := context.Background()
	e, usecasesInst, apiTokens := newScimTestHarness(t)
	tokenStr := issueAllScimToken(t, apiTokens)

	usernames := []string{"alice", "bob", "carol", "dave", "erin"}
	for _, name := range usernames {
		if _, err := usecasesInst.CreateUser(ctx, tenancydomain.DefaultTenantID, map[string]any{
			"userName": name + "@example.com",
			"active":   true,
		}); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("no filter returns all with default pagination", func(t *testing.T) {
		rec, body := doScimGet(t, e, tokenStr, "/scim/v2/Users")
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d body=%s", rec.Code, rec.Body.String())
		}
		if int(body["totalResults"].(float64)) != len(usernames) {
			t.Errorf("totalResults = %v, want %d", body["totalResults"], len(usernames))
		}
		if int(body["startIndex"].(float64)) != 1 {
			t.Errorf("startIndex = %v, want 1", body["startIndex"])
		}
		if got := len(body["Resources"].([]any)); got != len(usernames) {
			t.Errorf("len(Resources) = %d, want %d", got, len(usernames))
		}
	})

	t.Run("filter userName eq matches exactly one, case-insensitively", func(t *testing.T) {
		rec, body := doScimGet(t, e, tokenStr, "/scim/v2/Users?filter="+url.QueryEscape(`userName eq "BOB@example.com"`))
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d body=%s", rec.Code, rec.Body.String())
		}
		if int(body["totalResults"].(float64)) != 1 {
			t.Fatalf("totalResults = %v, want 1", body["totalResults"])
		}
		resources := body["Resources"].([]any)
		if got := resources[0].(map[string]any)["userName"].(string); got != "bob@example.com" {
			t.Errorf("userName = %q, want bob@example.com", got)
		}
	})

	t.Run("filter with no matches returns an empty ListResponse", func(t *testing.T) {
		rec, body := doScimGet(t, e, tokenStr, "/scim/v2/Users?filter="+url.QueryEscape(`userName eq "nobody@example.com"`))
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d body=%s", rec.Code, rec.Body.String())
		}
		if int(body["totalResults"].(float64)) != 0 {
			t.Errorf("totalResults = %v, want 0", body["totalResults"])
		}
		if got := len(body["Resources"].([]any)); got != 0 {
			t.Errorf("len(Resources) = %d, want 0", got)
		}
	})

	t.Run("filter with unsupported attribute is invalidFilter 400", func(t *testing.T) {
		rec, body := doScimGet(t, e, tokenStr, "/scim/v2/Users?filter="+url.QueryEscape(`nickName eq "bob"`))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d body=%s", rec.Code, rec.Body.String())
		}
		if body["scimType"] != "invalidFilter" {
			t.Errorf("scimType = %v, want invalidFilter", body["scimType"])
		}
		if strings.Contains(rec.Body.String(), "alice@example.com") {
			t.Fatalf("invalid filter response leaked the protected user: %s", rec.Body.String())
		}
	})

	t.Run("malformed filter syntax is invalidFilter 400", func(t *testing.T) {
		rec, body := doScimGet(t, e, tokenStr, "/scim/v2/Users?filter="+url.QueryEscape(`userName eq`))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d body=%s", rec.Code, rec.Body.String())
		}
		if body["scimType"] != "invalidFilter" {
			t.Errorf("scimType = %v, want invalidFilter", body["scimType"])
		}
	})

	t.Run("startIndex/count paginate deterministically", func(t *testing.T) {
		rec, body := doScimGet(t, e, tokenStr, "/scim/v2/Users?startIndex=2&count=2")
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d body=%s", rec.Code, rec.Body.String())
		}
		if int(body["startIndex"].(float64)) != 2 {
			t.Errorf("startIndex = %v, want 2", body["startIndex"])
		}
		if int(body["itemsPerPage"].(float64)) != 2 {
			t.Errorf("itemsPerPage = %v, want 2", body["itemsPerPage"])
		}
		if got := len(body["Resources"].([]any)); got != 2 {
			t.Errorf("len(Resources) = %d, want 2", got)
		}
	})

	t.Run("startIndex past the end returns an empty page with the real totalResults", func(t *testing.T) {
		rec, body := doScimGet(t, e, tokenStr, "/scim/v2/Users?startIndex=1000")
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d body=%s", rec.Code, rec.Body.String())
		}
		if int(body["totalResults"].(float64)) != len(usernames) {
			t.Errorf("totalResults = %v, want %d", body["totalResults"], len(usernames))
		}
		if got := len(body["Resources"].([]any)); got != 0 {
			t.Errorf("len(Resources) = %d, want 0", got)
		}
	})

	t.Run("count=0 returns no resources but the real totalResults", func(t *testing.T) {
		rec, body := doScimGet(t, e, tokenStr, "/scim/v2/Users?count=0")
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d body=%s", rec.Code, rec.Body.String())
		}
		if int(body["totalResults"].(float64)) != len(usernames) {
			t.Errorf("totalResults = %v, want %d", body["totalResults"], len(usernames))
		}
		if got := len(body["Resources"].([]any)); got != 0 {
			t.Errorf("len(Resources) = %d, want 0", got)
		}
	})

	t.Run("negative count is invalidValue 400", func(t *testing.T) {
		rec, body := doScimGet(t, e, tokenStr, "/scim/v2/Users?count=-1")
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d body=%s", rec.Code, rec.Body.String())
		}
		if body["scimType"] != "invalidValue" {
			t.Errorf("scimType = %v, want invalidValue", body["scimType"])
		}
	})

	t.Run("non-integer startIndex is invalidValue 400", func(t *testing.T) {
		rec, body := doScimGet(t, e, tokenStr, "/scim/v2/Users?startIndex=abc")
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d body=%s", rec.Code, rec.Body.String())
		}
		if body["scimType"] != "invalidValue" {
			t.Errorf("scimType = %v, want invalidValue", body["scimType"])
		}
	})
}

// interfaces.ListScimGroups の filter 契約と空結果を固定する。
func TestScimListGroupsFilter(t *testing.T) {
	ctx := context.Background()
	e, usecasesInst, apiTokens := newScimTestHarness(t)
	tokenStr := issueAllScimToken(t, apiTokens)

	for _, name := range []string{"Engineering", "Sales"} {
		if _, err := usecasesInst.CreateGroup(ctx, tenancydomain.DefaultTenantID, map[string]any{"displayName": name}); err != nil {
			t.Fatal(err)
		}
	}

	rec, body := doScimGet(t, e, tokenStr, "/scim/v2/Groups?filter="+url.QueryEscape(`displayName eq "engineering"`))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", rec.Code, rec.Body.String())
	}
	if int(body["totalResults"].(float64)) != 1 {
		t.Fatalf("totalResults = %v, want 1 (case-insensitive eq)", body["totalResults"])
	}
	resources := body["Resources"].([]any)
	if got := resources[0].(map[string]any)["displayName"].(string); got != "Engineering" {
		t.Errorf("displayName = %q, want Engineering", got)
	}

	recEmpty, bodyEmpty := doScimGet(t, e, tokenStr, "/scim/v2/Groups?filter="+url.QueryEscape(`displayName eq "nonexistent"`))
	if recEmpty.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", recEmpty.Code, recEmpty.Body.String())
	}
	if int(bodyEmpty["totalResults"].(float64)) != 0 {
		t.Errorf("totalResults = %v, want 0", bodyEmpty["totalResults"])
	}
	if got := len(bodyEmpty["Resources"].([]any)); got != 0 {
		t.Errorf("len(Resources) = %d, want 0", got)
	}
}

// schema URN プレフィックス付き属性名の契約を固定する (interfaces.ListScimUsers)。
//
//spec:covers RFC7644-FILTERING: meta.lastModified への gt/eq (dateTime 実時刻比較) と
func TestScimListUsersDateTimeFilterAndURNPrefix(t *testing.T) {
	ctx := context.Background()
	e, usecasesInst, apiTokens := newScimTestHarness(t)
	tokenStr := issueAllScimToken(t, apiTokens)

	created, err := usecasesInst.CreateUser(ctx, tenancydomain.DefaultTenantID, map[string]any{
		"userName": "alice@example.com",
		"active":   true,
	})
	if err != nil {
		t.Fatal(err)
	}
	lastModifiedStr, _ := created["meta"].(map[string]any)["lastModified"].(string)
	lastModified, err := time.Parse(time.RFC3339, lastModifiedStr)
	if err != nil {
		t.Fatalf("failed to parse lastModified %q: %v", lastModifiedStr, err)
	}

	t.Run("meta.lastModified gt a past threshold matches", func(t *testing.T) {
		threshold := lastModified.Add(-time.Hour).Format(time.RFC3339)
		rec, body := doScimGet(t, e, tokenStr, "/scim/v2/Users?filter="+url.QueryEscape(`meta.lastModified gt "`+threshold+`"`))
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d body=%s", rec.Code, rec.Body.String())
		}
		if int(body["totalResults"].(float64)) != 1 {
			t.Errorf("totalResults = %v, want 1", body["totalResults"])
		}
	})

	t.Run("meta.lastModified gt a future threshold excludes", func(t *testing.T) {
		threshold := lastModified.Add(time.Hour).Format(time.RFC3339)
		rec, body := doScimGet(t, e, tokenStr, "/scim/v2/Users?filter="+url.QueryEscape(`meta.lastModified gt "`+threshold+`"`))
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d body=%s", rec.Code, rec.Body.String())
		}
		if int(body["totalResults"].(float64)) != 0 {
			t.Errorf("totalResults = %v, want 0", body["totalResults"])
		}
	})

	t.Run("meta.lastModified eq matches across a differing timezone notation", func(t *testing.T) {
		sameInstant := lastModified.In(time.FixedZone("UTC+9", 9*3600)).Format(time.RFC3339)
		rec, body := doScimGet(t, e, tokenStr, "/scim/v2/Users?filter="+url.QueryEscape(`meta.lastModified eq "`+sameInstant+`"`))
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d body=%s", rec.Code, rec.Body.String())
		}
		if int(body["totalResults"].(float64)) != 1 {
			t.Errorf("totalResults = %v, want 1 (same instant, different offset)", body["totalResults"])
		}
	})

	t.Run("invalid dateTime literal is invalidFilter 400", func(t *testing.T) {
		rec, body := doScimGet(t, e, tokenStr, "/scim/v2/Users?filter="+url.QueryEscape(`meta.lastModified gt "not-a-date"`))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d body=%s", rec.Code, rec.Body.String())
		}
		if body["scimType"] != "invalidFilter" {
			t.Errorf("scimType = %v, want invalidFilter", body["scimType"])
		}
	})

	t.Run("schema URN-prefixed attribute name resolves like the bare attribute", func(t *testing.T) {
		rec, body := doScimGet(t, e, tokenStr, "/scim/v2/Users?filter="+
			url.QueryEscape(`urn:ietf:params:scim:schemas:core:2.0:User:userName eq "alice@example.com"`))
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d body=%s", rec.Code, rec.Body.String())
		}
		if int(body["totalResults"].(float64)) != 1 {
			t.Errorf("totalResults = %v, want 1", body["totalResults"])
		}
	})
}

// 作成・無効化・削除の各段で、応答ではなく内部 User の lifecycle を読み直す。
//
//spec:covers EX-SOURCING-002-01: CreateScimUser で内部 User が Active で作られ、PatchScimUser の active=false で Disabled、DeleteScimUser で PendingDeletion へ遷移する。
func TestScimInboundProvisioning(t *testing.T) {
	ctx := context.Background()
	userRepo := idmanagement.NewPostgresModule(rows.Isolated(t)).UserRepo
	groupRepo := idmanagement.NewPostgresModule(rows.Isolated(t)).GroupRepo
	scimRepo := sourcing.NewPostgresModule(rows.Isolated(t)).ScimRepo

	usecasesInst := scimusecases.NewUsecases(scimRepo, userRepo, groupRepo, scimUserLifecycle(userRepo), func(spec.DomainEvent) {}, scimIdentityWrites(t, scimRepo, userRepo, groupRepo, func(spec.DomainEvent) {}))
	apiTokens := newTestApiTokenService(t)

	sd := support.Deps{Issuer: "https://idp.example", Contract: spec.CurrentRuntimeContract(), Emit: func(spec.DomainEvent) {}}
	authenticator := &support.Authenticator{
		Principals: idmanagement.Module{UserRepo: userRepo, GroupRepo: groupRepo}.Principals(),
	}
	scimDeps := scimhttp.Deps{
		Deps:                  sd,
		Authenticator:         authenticator,
		Usecases:              usecasesInst,
		ApiTokenAuthenticator: apiTokens,
	}

	e := echo.New()
	scimhttp.RegisterRoutes(e.Group("", testing_tenant.ResolveDefaultAt(sd.Issuer)), scimDeps)

	// 1. 未登録のアクセストークンでは 401 になること
	{
		req := httptest.NewRequest(http.MethodGet, "/scim/v2/ServiceProviderConfig", http.NoBody)
		req.Header.Set("Authorization", "Bearer unregistered-token")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d", rec.Code)
		}
		want := `Bearer error="invalid_token", resource_metadata="https://idp.example/realms/default/.well-known/oauth-protected-resource"`
		if got := rec.Header().Get("WWW-Authenticate"); got != want {
			t.Fatalf("WWW-Authenticate = %q, want %q", got, want)
		}
	}

	// 2. アクセストークン生成
	tokenStr := issueAllScimToken(t, apiTokens)

	// 3. 有効なトークンでの ServiceProviderConfig アクセス。応答の中身は
	// TestScimServiceProviderConfig_AdvertisesTheBearerAuthenticationScheme が
	// 観測するので、ここではトークンが受け付けられることだけを見る。
	{
		req := httptest.NewRequest(http.MethodGet, "/scim/v2/ServiceProviderConfig", http.NoBody)
		req.Header.Set("Authorization", "Bearer "+tokenStr)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
	}

	// 4. ユーザーのプロビジョニング (Create User)
	var scimUserID string
	{
		body := map[string]any{
			"schemas":  []string{"urn:ietf:params:scim:schemas:core:2.0:User"},
			"userName": "bjensen@example.com",
			"name": map[string]any{
				"familyName": "Jensen",
				"givenName":  "Barbara",
				"formatted":  "Barbara Jensen",
			},
			"emails": []map[string]any{
				{
					"value":   "bjensen@example.com",
					"type":    "work",
					"primary": true,
				},
			},
			"active": true,
		}
		bodyBytes, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, "/scim/v2/Users", bytes.NewReader(bodyBytes))
		req.Header.Set("Authorization", "Bearer "+tokenStr)
		req.Header.Set("Content-Type", "application/scim+json")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d body=%s", rec.Code, rec.Body.String())
		}

		var createdUser map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &createdUser)
		scimUserID = createdUser["id"].(string)

		// 内部ユーザーが作成されているか検証
		ref, err := scimRepo.FindUserRefByScimID(ctx, tenancydomain.DefaultTenantID, scimUserID)
		if err != nil {
			t.Fatal(err)
		}
		if ref == nil {
			t.Fatal("expected user reference to be created")
		}

		u, err := userRepo.FindBySub(ctx, ref.UserID)
		if err != nil {
			t.Fatal(err)
		}
		if u == nil {
			t.Fatal("expected IdP user to be created")
		}
		if *u.Email != "bjensen@example.com" {
			t.Fatalf("expected email bjensen@example.com, got %s", *u.Email)
		}
		if u.Lifecycle.Status != idmdomain.UserStatusActive {
			t.Fatalf("expected status active, got %s", u.Lifecycle.Status)
		}
	}

	// 5. ユーザーの無効化 (Patch User Active -> False)
	{
		body := map[string]any{
			"schemas": []string{"urn:ietf:params:scim:api:messages:2.0:PatchOp"},
			"Operations": []map[string]any{
				{
					"op":    "replace",
					"path":  "active",
					"value": false,
				},
			},
		}
		bodyBytes, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPatch, "/scim/v2/Users/"+scimUserID, bytes.NewReader(bodyBytes))
		req.Header.Set("Authorization", "Bearer "+tokenStr)
		req.Header.Set("Content-Type", "application/scim+json")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d body=%s", rec.Code, rec.Body.String())
		}

		ref, _ := scimRepo.FindUserRefByScimID(ctx, tenancydomain.DefaultTenantID, scimUserID)
		u, _ := userRepo.FindBySub(ctx, ref.UserID)
		if u.Lifecycle.Status != idmdomain.UserStatusDisabled {
			t.Fatalf("expected status disabled, got %s", u.Lifecycle.Status)
		}
	}

	// 6. ユーザーの削除 (Soft Delete)
	{
		req := httptest.NewRequest(http.MethodDelete, "/scim/v2/Users/"+scimUserID, http.NoBody)
		req.Header.Set("Authorization", "Bearer "+tokenStr)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != http.StatusNoContent {
			t.Fatalf("expected 204, got %d", rec.Code)
		}

		ref, _ := scimRepo.FindUserRefByScimID(ctx, tenancydomain.DefaultTenantID, scimUserID)
		u, _ := userRepo.FindBySub(ctx, ref.UserID)
		if u == nil {
			t.Fatal("user should still be accessible by sub for admin purposes")
		}
		if u.Lifecycle.Status != idmdomain.UserStatusPendingDeletion {
			t.Fatalf("expected status PendingDeletion, got %s", u.Lifecycle.Status)
		}

		// IncludingDeleted でも取得できるはず
		uFull, _ := userRepo.FindBySubIncludingDeleted(ctx, ref.UserID)
		if uFull == nil {
			t.Fatal("user should still exist in database")
		}
	}
}

// メンバーシップは保存先から、有効ロールは認可が使う Authenticator から読む。
//
//spec:covers REQ-IDMANAGEMENT-092, EX-SOURCING-005-01: CreateScimGroup は上流管理となり、未承認のロールを付与しない。明示委任後の PatchScimGroup の所属が業務ロールへ届き、応答のメンバーが type=User を持つ。
func TestScimGroupSync(t *testing.T) {
	ctx := context.Background()
	userRepo := idmanagement.NewPostgresModule(rows.Isolated(t)).UserRepo
	groupRepo := idmanagement.NewPostgresModule(rows.Isolated(t)).GroupRepo
	scimRepo := sourcing.NewPostgresModule(rows.Isolated(t)).ScimRepo

	usecasesInst := scimusecases.NewUsecases(scimRepo, userRepo, groupRepo, scimUserLifecycle(userRepo), func(spec.DomainEvent) {}, scimIdentityWrites(t, scimRepo, userRepo, groupRepo, func(spec.DomainEvent) {}))
	apiTokens := newTestApiTokenService(t)

	sd := support.Deps{Emit: func(spec.DomainEvent) {}}
	authenticator := &support.Authenticator{
		Principals: idmanagement.Module{UserRepo: userRepo, GroupRepo: groupRepo}.Principals(),
	}
	scimDeps := scimhttp.Deps{
		Deps:                  sd,
		Authenticator:         authenticator,
		Usecases:              usecasesInst,
		ApiTokenAuthenticator: apiTokens,
	}

	e := echo.New()
	scimhttp.RegisterRoutes(e.Group("", testing_tenant.ResolveDefaultAt(sd.Issuer)), scimDeps)

	tokenStr := issueAllScimToken(t, apiTokens)

	// 1. テストユーザー作成
	user1Sub := rows.ID("user_1")
	user2Sub := rows.ID("user_2")
	_ = testing_put.User(ctx, userRepo, &userdomain.User{ID: user1Sub, TenantID: tenancydomain.DefaultTenantID, PreferredUsername: "user1", CreatedAt: time.Now(), UpdatedAt: time.Now()})
	_ = testing_put.User(ctx, userRepo, &userdomain.User{ID: user2Sub, TenantID: tenancydomain.DefaultTenantID, PreferredUsername: "user2", CreatedAt: time.Now(), UpdatedAt: time.Now()})
	_ = scimRepo.CreateUserRef(ctx, &scimports.ScimUserRef{TenantID: tenancydomain.DefaultTenantID, ScimID: rows.ID("scim_u1"), UserID: user1Sub})
	_ = scimRepo.CreateUserRef(ctx, &scimports.ScimUserRef{TenantID: tenancydomain.DefaultTenantID, ScimID: rows.ID("scim_u2"), UserID: user2Sub})

	// 2. グループ同期 (Create Group)
	var scimGroupID string
	{
		body := map[string]any{
			"schemas":     []string{"urn:ietf:params:scim:schemas:core:2.0:Group"},
			"displayName": "Engineering",
			"members": []map[string]any{
				{"value": rows.ID("scim_u1")},
			},
		}
		bodyBytes, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, "/scim/v2/Groups", bytes.NewReader(bodyBytes))
		req.Header.Set("Authorization", "Bearer "+tokenStr)
		req.Header.Set("Content-Type", "application/scim+json")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d body=%s", rec.Code, rec.Body.String())
		}

		var createdGroup map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &createdGroup)
		scimGroupID = createdGroup["id"].(string)

		ref, _ := scimRepo.FindGroupRefByScimID(ctx, tenancydomain.DefaultTenantID, scimGroupID)
		members, _ := groupRepo.ListMembersByGroup(ctx, tenancydomain.DefaultTenantID, ref.GroupID)
		if len(members) != 1 || members[0].UserID != user1Sub {
			t.Fatalf("expected member user1, got %v", members)
		}

		// SCIM はロールと承認を運ばない。管理者が業務ロールを委任した後の
		// メンバー変更だけが、有効ロールへ届くかを次の段で読む。
		group, err := groupRepo.FindByID(ctx, tenancydomain.DefaultTenantID, ref.GroupID)
		if err != nil || group == nil {
			t.Fatalf("setup: find group: %v (%v)", group, err)
		}
		group.Roles = []string{"engineer"}
		if err := testing_put.Group(ctx, groupRepo, group); err != nil {
			t.Fatal(err)
		}
		if !group.UpstreamManaged {
			t.Fatal("SCIM group is not marked upstream managed")
		}
		if roles := authenticator.EffectiveRoles(ctx, support.Principal{ID: user1Sub, TenantID: group.TenantID}); slices.Contains(roles, "engineer") {
			t.Fatalf("unapproved SCIM role escaped: %v", roles)
		}
		if err := groupRepo.SetRoleDelegation(ctx, group.TenantID, group.ID, &groupdomain.GroupRoleDelegation{Roles: group.Roles, Expression: "", ApprovedBy: "admin", ApprovedAt: time.Now().UTC()}, time.Now().UTC()); err != nil {
			t.Fatal(err)
		}
	}

	// 3. グループメンバーシップ PATCH (Add user2, Remove user1)
	{
		body := map[string]any{
			"schemas": []string{"urn:ietf:params:scim:api:messages:2.0:PatchOp"},
			"Operations": []map[string]any{
				{
					"op":   "add",
					"path": "members",
					"value": []map[string]any{
						{"value": rows.ID("scim_u2")},
					},
				},
				{
					"op":   "remove",
					"path": "members",
					"value": []map[string]any{
						{"value": rows.ID("scim_u1")},
					},
				},
			},
		}
		bodyBytes, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPatch, "/scim/v2/Groups/"+scimGroupID, bytes.NewReader(bodyBytes))
		req.Header.Set("Authorization", "Bearer "+tokenStr)
		req.Header.Set("Content-Type", "application/scim+json")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d body=%s", rec.Code, rec.Body.String())
		}

		ref, _ := scimRepo.FindGroupRefByScimID(ctx, tenancydomain.DefaultTenantID, scimGroupID)
		members, _ := groupRepo.ListMembersByGroup(ctx, tenancydomain.DefaultTenantID, ref.GroupID)
		if len(members) != 1 || members[0].UserID != user2Sub {
			t.Fatalf("expected member user2, got %v", members)
		}

		var patched map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &patched)
		responseMembers, _ := patched["members"].([]any)
		if len(responseMembers) != 1 {
			t.Fatalf("response members = %v, want one member", patched["members"])
		}
		if member, _ := responseMembers[0].(map[string]any); member["type"] != "User" {
			t.Errorf("response member type = %v, want User", member["type"])
		}

		for _, tc := range []struct {
			sub      string
			wantRole bool
		}{{sub: user2Sub, wantRole: true}, {sub: user1Sub, wantRole: false}} {
			user, err := userRepo.FindBySub(ctx, tc.sub)
			if err != nil || user == nil {
				t.Fatalf("find %s: %v (%v)", tc.sub, user, err)
			}
			roles := authenticator.EffectiveRoles(ctx, support.Principal{ID: user.ID, TenantID: user.TenantID, Roles: user.Roles})
			if got := slices.Contains(roles, "engineer"); got != tc.wantRole {
				t.Errorf("%s effective roles = %v, want engineer present=%v", tc.sub, roles, tc.wantRole)
			}
		}
	}
}
