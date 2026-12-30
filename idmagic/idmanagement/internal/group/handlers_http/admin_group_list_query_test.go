package handlers_http_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	groupdomain "github.com/ambi/idmagic/idmagic/idmanagement/group/domain"
	pgstore "github.com/ambi/idmagic/idmagic/idmanagement/internal/testing_pgstore"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

func listedGroupNames(t *testing.T, body []byte) []string {
	t.Helper()
	var decoded struct {
		Groups []struct {
			Name string `json:"name"`
		} `json:"groups"`
	}
	if err := json.Unmarshal(body, &decoded); err != nil {
		t.Fatalf("decode groups: %v body=%s", err, body)
	}
	names := make([]string, 0, len(decoded.Groups))
	for _, group := range decoded.Groups {
		names = append(names, group.Name)
	}
	return names
}

//spec:covers REQ-IDMANAGEMENT-111: 名前の順で先頭のページの外にある Group を、名前、メールアドレス、ID の部分一致で前後の空白と大文字小文字を無視して見つけ、件数を一致件数にし、LIKE の記号を文字として扱い、別テナントの Group を返さないこと。
func TestListGroupsFiltersByQueryAcrossTheTenant(t *testing.T) {
	e, repo := newAdminGroupHandler(t)
	now := time.Now().UTC()
	save := func(tenantID, id, name, email string) {
		t.Helper()
		group := &groupdomain.Group{ID: pgstore.ID(id), TenantID: tenantID, Name: name, Roles: []string{}, CreatedAt: now, UpdatedAt: now}
		if email != "" {
			group.Email = &email
		}
		if err := repo.Create(t.Context(), group); err != nil {
			t.Fatalf("save %s: %v", name, err)
		}
	}
	for _, name := range []string{"Alpha", "Bravo", "Charlie"} {
		save(tenancydomain.DefaultTenantID, "group-"+strings.ToLower(name), name, "")
	}
	save(tenancydomain.DefaultTenantID, "group-zulu", "Zulu Sales", "")
	save(tenancydomain.DefaultTenantID, "group-ops", "Operations", "oncall@example.test")
	save(tenancydomain.DefaultTenantID, "group-percent", "100% Club", "")
	save(pgstore.ID("foreign-tenant"), "group-foreign-zulu", "Zulu Sales Foreign", "")

	cases := []struct {
		query string
		want  []string
	}{
		{query: "  zulu  ", want: []string{"Zulu Sales"}},
		{query: "ONCALL@", want: []string{"Operations"}},
		{query: pgstore.ID("group-charlie"), want: []string{"Charlie"}},
		{query: "%", want: []string{"100% Club"}},
		{query: "_", want: []string{}},
		{query: "   ", want: []string{"100% Club", "Alpha", "Bravo", "Charlie", "Operations", "Zulu Sales"}},
	}
	for _, tc := range cases {
		resp := adminGroupListRequest(e, "/api/admin/v1/groups?limit=2&query="+url.QueryEscape(tc.query))
		if resp.Code != http.StatusOK {
			t.Fatalf("query %q: status=%d body=%s", tc.query, resp.Code, resp.Body.String())
		}
		got := listedGroupNames(t, resp.Body.Bytes())
		want := tc.want
		if len(want) > 2 {
			want = want[:2]
		}
		if !slices.Equal(got, want) {
			t.Fatalf("query %q: groups=%v, want %v", tc.query, got, want)
		}
		if total := resp.Header().Get("Pagination-Total-Items"); total != strconv.Itoa(len(tc.want)) {
			t.Fatalf("query %q: total=%s, want %d", tc.query, total, len(tc.want))
		}
	}
}

//spec:covers REQ-IDMANAGEMENT-111: 発行時と `query` が異なるカーソルを InvalidRequestError で拒否すること。
func TestListGroupsRejectsACursorIssuedForAnotherQuery(t *testing.T) {
	e, repo := newAdminGroupHandler(t)
	now := time.Now().UTC()
	for _, name := range []string{"Sales East", "Sales North", "Sales West"} {
		if err := repo.Create(t.Context(), &groupdomain.Group{
			ID: pgstore.ID("group-" + strings.ReplaceAll(strings.ToLower(name), " ", "-")), TenantID: tenancydomain.DefaultTenantID,
			Name: name, Roles: []string{}, CreatedAt: now, UpdatedAt: now,
		}); err != nil {
			t.Fatalf("save %s: %v", name, err)
		}
	}
	first := adminGroupListRequest(e, "/api/admin/v1/groups?limit=1&query=sales")
	link := first.Header().Get("Link")
	if first.Code != http.StatusOK || !strings.Contains(link, `rel="next"`) {
		t.Fatalf("first page status=%d Link=%q body=%s", first.Code, link, first.Body.String())
	}
	next, err := url.Parse(link[strings.Index(link, "<")+1 : strings.Index(link, ">")])
	if err != nil {
		t.Fatalf("parse next link: %v", err)
	}
	cursor := next.Query().Get("cursor")
	resp := adminGroupListRequest(e, "/api/admin/v1/groups?limit=1&query=north&cursor="+url.QueryEscape(cursor))
	if resp.Code != http.StatusBadRequest || !strings.Contains(resp.Body.String(), "invalid_request") {
		t.Fatalf("refiltered cursor status=%d body=%s, want 400 invalid_request", resp.Code, resp.Body.String())
	}
}
