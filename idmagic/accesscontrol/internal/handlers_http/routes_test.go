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

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	accessinternalports "github.com/ambi/idmagic/idmagic/accesscontrol/internal/ports"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	"github.com/ambi/idmagic/idmagic/accesscontrol"
	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	"github.com/ambi/idmagic/idmagic/idmanagement"
	agentdomain "github.com/ambi/idmagic/idmagic/idmanagement/agent/domain"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	"github.com/ambi/idmagic/idmagic/shared/spec"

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
		ID: rows.ID(sub), PreferredUsername: sub, TenantID: rows.ID("acme"), Roles: roles,
		CreatedAt: now, UpdatedAt: now,
	}
}

// activeAgent は acme レルムの有効な Agent。代行チェーンの有効性判定は
// IdManagement の記録が正なので、判定を通すにはこの行が要る。
func activeAgent(id string) *agentdomain.Agent {
	now := time.Now().UTC()
	return &agentdomain.Agent{
		ID: id, TenantID: rows.ID("acme"), Name: id, Kind: idmdomain.AgentKindAutonomous,
		OwnerUserID: rows.ID("admin"), Status: idmdomain.AgentStatusActive, CreatedAt: now, UpdatedAt: now,
	}
}

// newServer は利用者と Agent を置いて組み立てたサーバーを返す。
func newServer(t *testing.T, user *userdomain.User, agents ...*agentdomain.Agent) *echo.Echo {
	t.Helper()
	return newServerOn(t, accesscontrol.NewPostgresModule(rows.Isolated(t)).TupleRepo, user, agents...)
}

// newServerOn は割当の保管庫を共有するサーバーを組み立てる。拒否された書き込みが保管庫に
// 何も残さないことを、別の利用者のサーバーから読み直して確かめるために使う。
func newServerOn(t *testing.T, store accessinternalports.RelationTupleRepository, user *userdomain.User, agents ...*agentdomain.Agent) *echo.Echo {
	t.Helper()
	userRepo := idmanagement.NewPostgresModule(rows.Isolated(t)).UserRepo
	// Agent の所有者は、行為者と別に置く。
	owner := actor("admin", []string{"admin"})
	for _, u := range []*userdomain.User{owner, user} {
		if err := testing_put.User(context.Background(), userRepo, u); err != nil {
			t.Fatal(err)
		}
	}
	agentRepo := idmanagement.NewPostgresModule(rows.Isolated(t)).AgentRepo
	for _, agent := range agents {
		if err := testing_put.Agent(context.Background(), agentRepo, agent); err != nil {
			t.Fatal(err)
		}
	}
	return newAccessControlServer(t, accessControlServer{
		Module:       accesscontrol.Module{TupleRepo: store},
		IdManagement: idmanagement.Module{UserRepo: userRepo, AgentRepo: agentRepo},
		Actor:        user,
	})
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
	csrf, cookie := browserCSRF()
	payload, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://idp.test")
	req.Header.Set("X-Csrf-Token", csrf)
	req.AddCookie(cookie)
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
	e := newServer(t, actor("admin", []string{"admin"}), activeAgent(rows.ID("reader")))
	assignment := map[string]any{
		"resource_type": spec.ResourceTypeMcpOperation, "resource_id": "connection-1",
		"relation": spec.RelationMcpUse, "subject_type": "agent", "subject_id": rows.ID("reader"),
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
	// スコープを選んだ割当は一覧に範囲を載せ、確認はそのスコープだけを許す。
	assignment["scopes"] = []string{"docs.read"}
	expect(post(t, e, assignmentsPath, map[string]any{"writes": []any{assignment}}), http.StatusOK)
	if listed := get(t, e, assignmentsPath+"?resource_id=connection-1"); !strings.Contains(listed.Body.String(), `"scopes":["docs.read"]`) {
		t.Fatalf("list=%s, want the selected scopes", listed.Body.String())
	}
	delete(assignment, "scopes")
	check(false)
	assignment["scope"] = "docs.read"
	check(true)
	assignment["scope"] = "docs.write"
	check(false)
	delete(assignment, "scope")
	assignment["scopes"] = []string{}
	expect(post(t, e, assignmentsPath, map[string]any{"writes": []any{assignment}}), http.StatusUnprocessableEntity)
	delete(assignment, "scopes")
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
	store := accesscontrol.NewPostgresModule(rows.Isolated(t)).TupleRepo
	member := newServerOn(t, store, actor("member", nil), activeAgent(rows.ID("reader")))
	admin := newServerOn(t, store, actor("admin", []string{"admin"}), activeAgent(rows.ID("reader")))
	assignment := map[string]any{
		"resource_type": spec.ResourceTypeMcpOperation, "resource_id": "connection-1",
		"relation": spec.RelationMcpUse, "subject_type": "agent", "subject_id": rows.ID("reader"),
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
	e := newServer(t, actor("admin", []string{"admin"}), activeAgent(agentA1), activeAgent(agentA2), activeAgent(agentA3))
	var writes []any
	for _, id := range []string{agentA1, agentA2, agentA3} {
		writes = append(writes, map[string]any{
			"resource_type": spec.ResourceTypeMcpOperation, "resource_id": "connection-1",
			"relation": spec.RelationMcpUse, "subject_type": "agent", "subject_id": id,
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
	if got := slices.Concat(pages...); !slices.Equal(got, []string{"agent:" + agentA1, "agent:" + agentA2, "agent:" + agentA3}) {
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
