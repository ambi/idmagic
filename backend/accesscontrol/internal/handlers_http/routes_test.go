package handlers_http_test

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

	"github.com/ambi/idmagic/backend/accesscontrol"
	authorizationmemory "github.com/ambi/idmagic/backend/accesscontrol/internal/db_memory"
	authdomain "github.com/ambi/idmagic/backend/authentication/domain"
	"github.com/ambi/idmagic/backend/idmanagement"
	agentdomain "github.com/ambi/idmagic/backend/idmanagement/agent/domain"
	idmdomain "github.com/ambi/idmagic/backend/idmanagement/domain"
	userdomain "github.com/ambi/idmagic/backend/idmanagement/user/domain"
	httpadapter "github.com/ambi/idmagic/backend/shared/http/server_http"
	support "github.com/ambi/idmagic/backend/shared/http/support_http"
	authorizationLocal "github.com/ambi/idmagic/backend/shared/policy/authorization_local"
	"github.com/ambi/idmagic/backend/shared/spec"
	"github.com/ambi/idmagic/backend/tenancy"
	tenancydomain "github.com/ambi/idmagic/backend/tenancy/domain"

	"github.com/labstack/echo/v5"
)

const realmPrefix = "/realms/acme"

type fakeAuthnResolver struct {
	ctx *authdomain.AuthenticationContext
}

func (f *fakeAuthnResolver) Resolve(context.Context, authdomain.Headers) (*authdomain.AuthenticationContext, error) {
	return f.ctx, nil
}

// actor は acme レルムに属する利用者。別テナントの見え方は realm を切り替えて
// 確かめるので、ここでテナントを変える必要はない。
func actor(sub string, roles []string) *userdomain.User {
	now := time.Now().UTC()
	return &userdomain.User{
		ID: sub, PreferredUsername: sub, TenantID: "acme", Roles: roles,
		CreatedAt: now, UpdatedAt: now,
	}
}

// activeAgent は acme レルムの有効な Agent。代行チェーンの有効性判定は
// IdManagement の記録が正なので、判定を通すにはこの行が要る。
func activeAgent(id string) *agentdomain.Agent {
	now := time.Now().UTC()
	return &agentdomain.Agent{
		ID: id, TenantID: "acme", Name: id, Kind: idmdomain.AgentKindAutonomous,
		OwnerUserID: "admin", Status: idmdomain.AgentStatusActive, CreatedAt: now, UpdatedAt: now,
	}
}

// newServer は利用者と Agent を置いて組み立てたサーバーを返す。
func newServer(t *testing.T, user *userdomain.User, agents ...*agentdomain.Agent) *echo.Echo {
	t.Helper()
	return newServerOn(t, authorizationmemory.NewStore(), user, agents...)
}

// newServerOn は割当の保管庫を共有するサーバーを組み立てる。拒否された書き込みが保管庫に
// 何も残さないことを、別の利用者のサーバーから読み直して確かめるために使う。
func newServerOn(t *testing.T, store *authorizationmemory.Store, user *userdomain.User, agents ...*agentdomain.Agent) *echo.Echo {
	t.Helper()
	userRepo := idmanagement.NewMemoryModule().UserRepo
	_ = userRepo.Save(context.Background(), user)
	agentRepo := idmanagement.NewMemoryModule().AgentRepo
	for _, agent := range agents {
		if err := agentRepo.Save(context.Background(), agent); err != nil {
			t.Fatal(err)
		}
	}
	tenantRepo := tenancy.NewMemoryModule().TenantRepo
	for _, id := range []string{"acme", "globex"} {
		tenant := &tenancydomain.Tenant{
			ID: id, Realm: id, DisplayName: id, Status: tenancydomain.TenantStatusActive,
			CreatedAt: time.Now().UTC(),
		}
		if err := tenantRepo.Save(context.Background(), tenant); err != nil {
			t.Fatal(err)
		}
	}
	e := echo.New()
	httpadapter.Register(e, httpadapter.Deps{
		Issuer: "http://idp.test", Contract: spec.CurrentRuntimeContract(),
		PaginationCodec: support.NewCursorCodec([]byte("authorization-cursor-secret")),
		TenantRepo:      tenantRepo,
		Emit:            func(spec.DomainEvent) {},
		IdManagement:    idmanagement.Module{UserRepo: userRepo, AgentRepo: agentRepo},
		AccessControl: accesscontrol.Module{
			TupleRepo: authorizationmemory.NewRelationTupleRepository(store),
		},
		Authorizer:    authorizationLocal.Local{},
		AuthnResolver: &fakeAuthnResolver{ctx: &authdomain.AuthenticationContext{UserID: user.ID, AuthTime: time.Now().Unix()}},
	})
	return e
}

func get(t *testing.T, e *echo.Echo, path string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, http.NoBody))
	return rec
}

// post は CSRF cookie と Origin を揃えた管理 API の POST。
func post(t *testing.T, e *echo.Echo, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	csrfRec := httptest.NewRecorder()
	e.ServeHTTP(csrfRec, httptest.NewRequest(http.MethodGet, realmPrefix+"/api/auth/password-reset-context", http.NoBody))
	var csrfBody struct {
		CSRFToken string `json:"csrf_token"`
	}
	if err := json.Unmarshal(csrfRec.Body.Bytes(), &csrfBody); err != nil {
		t.Fatalf("csrf context: %v (body %s)", err, csrfRec.Body.String())
	}
	cookies := csrfRec.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("csrf cookie missing")
	}
	payload, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://idp.test")
	req.Header.Set("X-Csrf-Token", csrfBody.CSRFToken)
	req.AddCookie(cookies[0])
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec
}

const assignmentsPath = realmPrefix + "/api/admin/v1/mcp-assignments"

//spec:covers REQ-OAUTH2-119, REQ-OAUTH2-120, REQ-AUTHORIZATION-016: 接続先の利用割当を追加、一覧、確認、取消し、別のリソース型を拒否する。
//verify:operation WriteMcpAssignments: 追加と取消の 200 と不正な型の 422 を確認する。
//verify:operation ListMcpAssignments: 保存した割当を一覧できることを確認する。
//verify:operation CheckMcpAssignment: 許可と取消後の拒否の応答を確認する。
func TestMcpAssignmentAdminRoutes(t *testing.T) {
	e := newServer(t, actor("admin", []string{"admin"}), activeAgent("reader"))
	assignment := map[string]any{
		"resource_type": spec.ResourceTypeMcpOperation, "resource_id": "connection-1",
		"relation": spec.RelationMcpUseRead, "subject_type": "agent", "subject_id": "reader",
	}
	expect := func(rec *httptest.ResponseRecorder, status int) {
		t.Helper()
		if rec.Code != status {
			t.Fatalf("status=%d want=%d body=%s", rec.Code, status, rec.Body.String())
		}
	}
	expect(post(t, e, assignmentsPath, map[string]any{"writes": []any{assignment}}), http.StatusOK)
	listed := get(t, e, assignmentsPath+"?resource_id=connection-1")
	expect(listed, http.StatusOK)
	var page struct {
		Tuples []json.RawMessage `json:"tuples"`
	}
	if err := json.Unmarshal(listed.Body.Bytes(), &page); err != nil || len(page.Tuples) != 1 {
		t.Fatalf("list=%s err=%v", listed.Body.String(), err)
	}
	check := func(want bool) {
		t.Helper()
		rec := post(t, e, assignmentsPath+"/check", assignment)
		expect(rec, http.StatusOK)
		var body struct {
			Result struct {
				Permitted bool `json:"permitted"`
			} `json:"result"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Result.Permitted != want {
			t.Fatalf("decision=%s want=%t err=%v", rec.Body.String(), want, err)
		}
	}
	check(true)
	expect(post(t, e, assignmentsPath, map[string]any{"deletes": []any{assignment}}), http.StatusOK)
	check(false)

	assignment["resource_type"] = "document"
	expect(post(t, e, assignmentsPath, map[string]any{"writes": []any{assignment}}), http.StatusUnprocessableEntity)
	expect(post(t, e, assignmentsPath+"/check", assignment), http.StatusBadRequest)
	expect(get(t, e, assignmentsPath+"?resource_type=document"), http.StatusBadRequest)
}

//spec:covers REQ-AUTHORIZATION-020: 管理者でない利用者は割当の一覧、書き込み、確認のどれも 403 で拒否される。
//spec:covers EX-AUTHORIZATION-020-01: 拒否された書き込みは、同じ保管庫を読む管理者の一覧に 1 件も現れない。
//spec:covers EX-AUTHORIZATION-020-02: 一覧と確認の拒否は、割当も判定も応答に載せない。
func TestMcpAssignmentRoutesRequireAnAdministrator(t *testing.T) {
	store := authorizationmemory.NewStore()
	member := newServerOn(t, store, actor("member", nil), activeAgent("reader"))
	admin := newServerOn(t, store, actor("admin", []string{"admin"}), activeAgent("reader"))
	assignment := map[string]any{
		"resource_type": spec.ResourceTypeMcpOperation, "resource_id": "connection-1",
		"relation": spec.RelationMcpUseRead, "subject_type": "agent", "subject_id": "reader",
	}
	for _, rec := range []*httptest.ResponseRecorder{
		get(t, member, assignmentsPath),
		post(t, member, assignmentsPath, map[string]any{"writes": []any{assignment}}),
		post(t, member, assignmentsPath+"/check", assignment),
	} {
		body := rec.Body.String()
		if rec.Code != http.StatusForbidden || !strings.Contains(body, "access_denied") || strings.Contains(body, `"tuples"`) || strings.Contains(body, `"permitted"`) {
			t.Fatalf("status=%d body=%s, want a bare 403 access_denied", rec.Code, body)
		}
	}
	if keys := assignmentKeys(t, get(t, admin, assignmentsPath)); len(keys) != 0 {
		t.Fatalf("a refused write left assignments: %v", keys)
	}
}

// assignmentKeys は一覧応答の本文から各割当の主体を取る。
func assignmentKeys(t *testing.T, rec *httptest.ResponseRecorder) []string {
	t.Helper()
	var body struct {
		Tuples []map[string]any `json:"tuples"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	keys := make([]string, 0, len(body.Tuples))
	for _, tuple := range body.Tuples {
		keys = append(keys, fmt.Sprintf("%s:%s", tuple["subject_type"], tuple["subject_id"]))
	}
	return keys
}

// linkCursor は Link ヘッダーから rel のカーソル値を取る。rel がなければ空を返す。
func linkCursor(t *testing.T, rec *httptest.ResponseRecorder, rel string) string {
	t.Helper()
	for link := range strings.SplitSeq(rec.Header().Get("Link"), ",") {
		if !strings.Contains(link, `rel="`+rel+`"`) {
			continue
		}
		_, cursor, found := strings.Cut(link, "cursor=")
		if !found {
			t.Fatalf("%s link has no cursor: %s", rel, link)
		}
		if end := strings.IndexAny(cursor, "&>"); end >= 0 {
			cursor = cursor[:end]
		}
		return cursor
	}
	return ""
}

//spec:covers REQ-AUTHORIZATION-012: 割当の一覧は辞書順のキーセットでページングし、前後は Link の署名付きカーソルで辿り、絞り込みを変えたカーソルは拒否する。
func TestMcpAssignmentListPaginatesThroughLinkCursors(t *testing.T) {
	e := newServer(t, actor("admin", []string{"admin"}), activeAgent("a1"), activeAgent("a2"), activeAgent("a3"))
	var writes []any
	for _, id := range []string{"a1", "a2", "a3"} {
		writes = append(writes, map[string]any{
			"resource_type": spec.ResourceTypeMcpOperation, "resource_id": "connection-1",
			"relation": spec.RelationMcpUseRead, "subject_type": "agent", "subject_id": id,
		})
	}
	if rec := post(t, e, assignmentsPath, map[string]any{"writes": writes}); rec.Code != http.StatusOK {
		t.Fatalf("write status=%d body=%s", rec.Code, rec.Body.String())
	}
	var pages [][]string
	var cursors []string
	listURL := assignmentsPath + "?limit=1"
	for range 3 {
		rec := get(t, e, listURL)
		if rec.Code != http.StatusOK {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
		pages = append(pages, assignmentKeys(t, rec))
		cursors = append(cursors, linkCursor(t, rec, "next"))
		listURL = assignmentsPath + "?limit=1&cursor=" + url.QueryEscape(cursors[len(cursors)-1])
	}
	if got := slices.Concat(pages...); !slices.Equal(got, []string{"agent:a1", "agent:a2", "agent:a3"}) {
		t.Fatalf("pages=%v, want three single pages in dictionary order", pages)
	}
	if cursors[0] == "" || cursors[1] == "" || cursors[2] != "" {
		t.Fatalf("next cursors=%v, want next on all but the last page", cursors)
	}
	middle := get(t, e, assignmentsPath+"?limit=1&cursor="+url.QueryEscape(cursors[0]))
	prev := linkCursor(t, middle, "prev")
	if prev == "" {
		t.Fatal("a middle page must offer prev")
	}
	if back := assignmentKeys(t, get(t, e, assignmentsPath+"?limit=1&cursor="+url.QueryEscape(prev))); !slices.Equal(back, pages[0]) {
		t.Fatalf("prev page=%v, want %v", back, pages[0])
	}
	if bad := get(t, e, assignmentsPath+"?limit=1&resource_id=other&cursor="+url.QueryEscape(cursors[0])); bad.Code != http.StatusBadRequest {
		t.Fatalf("cursor under a changed filter: status=%d body=%s", bad.Code, bad.Body.String())
	}
}
