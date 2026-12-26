package support_http

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/labstack/echo/v5"
)

func newPageCtx(t *testing.T, query string) *echo.Context {
	t.Helper()
	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "/api/admin/v1/users?"+query, http.NoBody)
	return e.NewContext(req, httptest.NewRecorder())
}

func TestParsePageRequestFirstPage(t *testing.T) {
	codec := NewCursorCodec([]byte("secret"))
	c := newPageCtx(t, "limit=25")
	page, err := ParsePageRequest(c, codec, "tenant-1", "ListThings", 50, 200)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if page.Limit != 25 || page.AfterPrimary != "" || page.AfterID != "" {
		t.Fatalf("unexpected page request: %+v", page)
	}
}

//spec:covers REQ-SYSTEM-024: 共有のページサイズで、省略した limit は 50 件、200 件を超える limit は 200 件になり、0 以下か整数でない limit は拒否する。
func TestParsePageRequestAppliesSharedPageSize(t *testing.T) {
	codec := NewCursorCodec([]byte("secret"))
	for _, tc := range []struct {
		query string
		want  int
	}{
		{"", 50},
		{"limit=200", 200},
		{"limit=201", 200},
	} {
		page, err := ParsePageRequest(newPageCtx(t, tc.query), codec, "tenant-1", "ListThings", DefaultPageLimit, MaxPageLimit)
		if err != nil {
			t.Fatalf("%q: unexpected error: %v", tc.query, err)
		}
		if page.Limit != tc.want {
			t.Errorf("%q: limit = %d, want %d", tc.query, page.Limit, tc.want)
		}
	}
	for _, query := range []string{"limit=0", "limit=-1", "limit=1.5", "limit=ten"} {
		if _, err := ParsePageRequest(newPageCtx(t, query), codec, "tenant-1", "ListThings", DefaultPageLimit, MaxPageLimit); !errors.Is(err, ErrBadPageRequest) {
			t.Errorf("%q: err = %v, want ErrBadPageRequest", query, err)
		}
	}
}

func TestParsePageRequestRejectsBadLimit(t *testing.T) {
	codec := NewCursorCodec([]byte("secret"))
	c := newPageCtx(t, "limit=not-a-number")
	if _, err := ParsePageRequest(c, codec, "tenant-1", "ListThings", 50, 200); !errors.Is(err, ErrBadPageRequest) {
		t.Fatalf("expected ErrBadPageRequest, got %v", err)
	}
}

//spec:covers REQ-SYSTEM-025: 形式の壊れたカーソルを、ページの要求の誤りとして拒否する。
func TestParsePageRequestRejectsInvalidCursor(t *testing.T) {
	codec := NewCursorCodec([]byte("secret"))
	c := newPageCtx(t, "cursor=not-a-real-cursor")
	if _, err := ParsePageRequest(c, codec, "tenant-1", "ListThings", 50, 200); !errors.Is(err, ErrBadPageRequest) {
		t.Fatalf("expected ErrBadPageRequest, got %v", err)
	}
}

func TestParsePageRequestRoundTripsWithSetPageLinks(t *testing.T) {
	codec := NewCursorCodec([]byte("secret"))
	c := newPageCtx(t, "limit=2")
	if err := SetPageLinks(c, codec, "http://idp.test", "tenant-1", "ListThings", "", "", "bravo", "id-2", false, true); err != nil {
		t.Fatalf("SetPageLinks failed: %v", err)
	}
	link := c.Response().Header().Get("Link")
	if link == "" {
		t.Fatal("expected Link header to be set")
	}
	linkURL := link[strings.Index(link, "<")+1 : strings.Index(link, ">")]
	query := strings.TrimPrefix(linkURL, "http://idp.test/api/admin/v1/users?")

	c2 := newPageCtx(t, query)
	page, err := ParsePageRequest(c2, codec, "tenant-1", "ListThings", 50, 200)
	if err != nil {
		t.Fatalf("ParsePageRequest on next link failed: %v", err)
	}
	if page.AfterPrimary != "bravo" || page.AfterID != "id-2" {
		t.Fatalf("unexpected round-tripped keyset: %+v", page)
	}
}

//spec:covers REQ-SYSTEM-025: 異なる絞り込みで発行したカーソルを、ページの要求の誤りとして拒否する。
func TestParsePageRequestRejectsCursorFromDifferentQuery(t *testing.T) {
	codec := NewCursorCodec([]byte("secret"))
	cursor, err := codec.Encode(Cursor{
		TenantID: "tenant-1", QueryHash: "ListOtherThings", After: joinKeyset("x", "y"),
		ExpiresAt: time.Now().Add(time.Hour),
	})
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	c := newPageCtx(t, "cursor="+cursor)
	if _, err := ParsePageRequest(c, codec, "tenant-1", "ListThings", 50, 200); !errors.Is(err, ErrBadPageRequest) {
		t.Fatalf("expected ErrBadPageRequest, got %v", err)
	}
}

func TestSetPageLinksNoopWithoutMore(t *testing.T) {
	codec := NewCursorCodec([]byte("secret"))
	c := newPageCtx(t, "limit=2")
	if err := SetPageLinks(c, codec, "http://idp.test", "tenant-1", "ListThings", "", "", "bravo", "id-2", false, false); err != nil {
		t.Fatalf("SetPageLinks failed: %v", err)
	}
	if link := c.Response().Header().Get("Link"); link != "" {
		t.Fatalf("expected no Link header, got %q", link)
	}
}

func TestSetPageLinksIssuesVersionThreeForwardCursorWithoutExpiry(t *testing.T) {
	codec := NewCursorCodec([]byte("secret"))
	c := newPageCtx(t, "limit=2")
	if err := SetPageLinks(c, codec, "http://idp.test", "tenant-1", "ListThings", "", "", "bravo", "id-2", false, true); err != nil {
		t.Fatalf("SetPageLinks failed: %v", err)
	}

	link := c.Response().Header().Get("Link")
	linkURL := link[strings.Index(link, "<")+1 : strings.Index(link, ">")]
	parsed, err := url.Parse(linkURL)
	if err != nil {
		t.Fatalf("parse Link URL: %v", err)
	}
	token := parsed.Query().Get("cursor")
	if !strings.HasPrefix(token, "v3.") {
		t.Fatalf("cursor = %q, want v3 prefix", token)
	}
	decoded, err := codec.DecodeCursorForQuery(token, "tenant-1", "ListThings")
	if err != nil {
		t.Fatalf("decode v3 cursor: %v", err)
	}
	if decoded.Version != cursorVersion || decoded.Direction != PageForward || !decoded.ExpiresAt.IsZero() {
		t.Fatalf("decoded cursor = %+v, want v3 forward without expiry", decoded)
	}
}

func TestParsePageRequestPreservesBackwardDirection(t *testing.T) {
	codec := NewCursorCodec([]byte("secret"))
	cursor, err := codec.Encode(Cursor{
		Version: cursorVersion, TenantID: "tenant-1", QueryHash: "ListThings",
		After: joinKeyset("bravo", "id-2"), Direction: PageBackward, Page: 2,
	})
	if err != nil {
		t.Fatalf("encode backward cursor: %v", err)
	}
	c := newPageCtx(t, "cursor="+url.QueryEscape(cursor))
	page, err := ParsePageRequest(c, codec, "tenant-1", "ListThings", 50, 200)
	if err != nil {
		t.Fatalf("ParsePageRequest failed: %v", err)
	}
	direction := reflect.ValueOf(page).FieldByName("Direction")
	if !direction.IsValid() {
		t.Fatal("PageRequest does not preserve the signed cursor direction")
	}
	if got := direction.String(); got != string(PageBackward) {
		t.Fatalf("direction = %q, want %q", got, PageBackward)
	}
}

func TestSetPageLinksSignsPreviousAndNextBoundaries(t *testing.T) {
	codec := NewCursorCodec([]byte("secret"))
	c := newPageCtx(t, "limit=2&status=active")
	if err := SetPageLinks(
		c, codec, "http://idp.test", "tenant-1", "ListThings;status=active",
		"alpha", "id-1", "bravo", "id-2", true, true,
	); err != nil {
		t.Fatalf("SetPageLinks failed: %v", err)
	}

	link := c.Response().Header().Get("Link")
	parts := strings.Split(link, ", ")
	if len(parts) != 2 {
		t.Fatalf("Link parts = %d, want 2: %q", len(parts), link)
	}
	assertCursor := func(part string, wantDirection PageDirection, wantKeyset string) {
		t.Helper()
		linkURL := part[strings.Index(part, "<")+1 : strings.Index(part, ">")]
		parsed, err := url.Parse(linkURL)
		if err != nil {
			t.Fatalf("parse Link URL: %v", err)
		}
		cursor, err := codec.DecodeCursorForQuery(parsed.Query().Get("cursor"), "tenant-1", "ListThings;status=active")
		if err != nil {
			t.Fatalf("decode cursor: %v", err)
		}
		if cursor.Direction != wantDirection || cursor.After != wantKeyset || !cursor.ExpiresAt.IsZero() {
			t.Fatalf("cursor = %+v, want direction=%s keyset=%q no expiry", cursor, wantDirection, wantKeyset)
		}
	}
	assertCursor(parts[0], PageBackward, joinKeyset("alpha", "id-1"))
	assertCursor(parts[1], PageForward, joinKeyset("bravo", "id-2"))
}

func TestTrimPageForwardDropsLookaheadAndExposesPrevious(t *testing.T) {
	page := PageRequest{AfterPrimary: "boundary", Direction: PageForward, Limit: 2}
	items, hasPrevious, hasNext := TrimPage([]string{"bravo", "charlie", "delta"}, page)
	if strings.Join(items, ",") != "bravo,charlie" || !hasPrevious || !hasNext {
		t.Fatalf("items=%v previous=%v next=%v", items, hasPrevious, hasNext)
	}
}

func TestTrimPageBackwardDropsFarthestLookaheadAndKeepsCanonicalOrder(t *testing.T) {
	page := PageRequest{AfterPrimary: "boundary", Direction: PageBackward, Limit: 2}
	items, hasPrevious, hasNext := TrimPage([]string{"alpha", "bravo", "charlie"}, page)
	if strings.Join(items, ",") != "bravo,charlie" || !hasPrevious || !hasNext {
		t.Fatalf("items=%v previous=%v next=%v", items, hasPrevious, hasNext)
	}
}

func TestParsePageRequestPreservesV3PageAndEndAnchor(t *testing.T) {
	codec := NewCursorCodec([]byte("secret"))
	cursor, err := codec.Encode(Cursor{
		Version: cursorVersion, TenantID: "tenant-1", QueryHash: "ListThings",
		Direction: PageBackward, Anchor: PageAnchorEnd, Page: 3,
	})
	if err != nil {
		t.Fatalf("encode end cursor: %v", err)
	}
	c := newPageCtx(t, "cursor="+url.QueryEscape(cursor)+"&limit=50")
	page, err := ParsePageRequest(c, codec, "tenant-1", "ListThings", 50, 200)
	if err != nil {
		t.Fatalf("ParsePageRequest: %v", err)
	}
	if page.Anchor != PageAnchorEnd || page.CurrentPage != 3 || page.AfterPrimary != "" || page.AfterID != "" {
		t.Fatalf("page = %+v, want end anchor page 3", page)
	}
}

//spec:covers REQ-SYSTEM-026: 総件数を返すコレクションの 4 つの Pagination-* ヘッダーの値。
func TestPaginationMetadataAndHeadersCoverEmptyAndRemainderPage(t *testing.T) {
	if got := CalculatePaginationMetadata(0, PageRequest{Limit: 50, CurrentPage: 1}); got.TotalItems != 0 || got.TotalPages != 0 || got.CurrentPage != 0 || got.PageSize != 50 {
		t.Fatalf("empty metadata = %+v", got)
	}
	got := CalculatePaginationMetadata(105, PageRequest{Limit: 50, CurrentPage: 3, Anchor: PageAnchorEnd})
	if got.TotalItems != 105 || got.TotalPages != 3 || got.CurrentPage != 3 || got.PageSize != 50 {
		t.Fatalf("remainder metadata = %+v", got)
	}
	c := newPageCtx(t, "limit=50")
	SetPaginationHeaders(c, got)
	if c.Response().Header().Get("Pagination-Total-Items") != "105" ||
		c.Response().Header().Get("Pagination-Total-Pages") != "3" ||
		c.Response().Header().Get("Pagination-Current-Page") != "3" ||
		c.Response().Header().Get("Pagination-Page-Size") != "50" {
		t.Fatalf("pagination headers = %#v", c.Response().Header())
	}
}

//spec:covers REQ-SYSTEM-026: 中間のページで first、prev、next、last を返し、first の URL から cursor を除く。
func TestSetPaginationLinksEmitsFirstPreviousNextLast(t *testing.T) {
	codec := NewCursorCodec([]byte("secret"))
	c := newPageCtx(t, "cursor=current&limit=50&status=active")
	page := PageRequest{Direction: PageForward, Anchor: PageAnchorKeyset, Limit: 50, CurrentPage: 2}
	if err := SetPaginationLinks(c, codec, "http://idp.test", "tenant-1", "ListThings;status=active", page,
		"alpha", "id-1", "bravo", "id-2", true, true, 3); err != nil {
		t.Fatalf("SetPaginationLinks: %v", err)
	}
	link := c.Response().Header().Get("Link")
	for _, rel := range []string{"first", "prev", "next", "last"} {
		if !strings.Contains(link, `rel="`+rel+`"`) {
			t.Fatalf("Link missing rel=%s: %q", rel, link)
		}
	}
	firstPart, _, _ := strings.Cut(link, ", ")
	if strings.Contains(firstPart, "cursor=") {
		t.Fatalf("first link contains cursor: %q", firstPart)
	}
}

//spec:covers REQ-SYSTEM-026: 先頭のページでは first を、末尾のページでは last を返さない。
func TestSetPaginationLinksOmitsFirstOnFirstPageAndLastOnLastPage(t *testing.T) {
	codec := NewCursorCodec([]byte("secret"))
	relations := func(page PageRequest, hasPrevious, hasNext bool) string {
		t.Helper()
		c := newPageCtx(t, "limit=50")
		if err := SetPaginationLinks(c, codec, "http://idp.test", "tenant-1", "ListThings", page,
			"alpha", "id-1", "bravo", "id-2", hasPrevious, hasNext, 3); err != nil {
			t.Fatalf("SetPaginationLinks: %v", err)
		}
		return c.Response().Header().Get("Link")
	}

	first := relations(PageRequest{Direction: PageForward, Anchor: PageAnchorKeyset, Limit: 50, CurrentPage: 1}, false, true)
	if strings.Contains(first, `rel="first"`) || !strings.Contains(first, `rel="last"`) {
		t.Fatalf("first page Link = %q, want last without first", first)
	}
	last := relations(PageRequest{Direction: PageBackward, Anchor: PageAnchorEnd, Limit: 50, CurrentPage: 3}, true, false)
	if !strings.Contains(last, `rel="first"`) || strings.Contains(last, `rel="last"`) {
		t.Fatalf("last page Link = %q, want first without last", last)
	}
}
