package handlers_http_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	"github.com/ambi/idmagic/idmagic/oauth2/internal/client/testing_client"
	pgstore "github.com/ambi/idmagic/idmagic/oauth2/internal/testing_pgstore"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	"github.com/labstack/echo/v5"
)

// newAdminOAuth2ClientPaginationHandler は既存 newAdminOAuth2ClientHandler と異なり
// PaginationCodec を設定する。既存 helper は Deps.PaginationCodec が nil のままなので
// cursor pagination のテストには使えない。
func newAdminOAuth2ClientPaginationHandler(t *testing.T) (*echo.Echo, oauthports.OAuth2ClientRepository) {
	t.Helper()
	deps := newAdminServerDeps(t)
	deps.PaginationCodec = support.NewCursorCodec([]byte("test-pagination-secret"))
	return newOAuth2Echo(deps), deps.OAuth2.ClientRepo
}

func adminClientListPageRequest(e interface {
	ServeHTTP(http.ResponseWriter, *http.Request)
}, path string,
) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodGet, defaultRealmPath(path), http.NoBody)
	request.Header.Set("X-Demo-Sub", pgstore.ID("admin"))
	response := httptest.NewRecorder()
	e.ServeHTTP(response, request)
	return response
}

func seedOAuth2Client(t *testing.T, repo oauthports.OAuth2ClientRepository, clientID string, now time.Time) {
	t.Helper()
	seedClients(t, repo, testing_client.Public(clientID, func(c *oauthdomain.OAuth2Client) { c.CreatedAt = now }))
}

func decodeClientListBody(t *testing.T, body []byte) []map[string]any {
	t.Helper()
	var parsed struct {
		Clients []map[string]any `json:"clients"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		t.Fatalf("unmarshal clients body: %v (body=%s)", err, body)
	}
	return parsed.Clients
}

func TestAdminOAuth2ClientListSetsLinkHeaderWhenMorePagesExist(t *testing.T) {
	e, repo := newAdminOAuth2ClientPaginationHandler(t)
	now := clock.Now()
	for _, clientID := range []string{"charlie", "delta", "echo"} {
		seedOAuth2Client(t, repo, clientID, now)
	}

	resp := adminClientListPageRequest(e, "/api/admin/v1/clients?limit=2")
	if resp.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", resp.Code, resp.Body.String())
	}
	link := resp.Header().Get("Link")
	if link == "" || !strings.Contains(link, `rel="next"`) {
		t.Fatalf("expected a rel=next Link header, got %q", link)
	}
}

func TestAdminOAuth2ClientListOmitsLinkHeaderOnLastPage(t *testing.T) {
	e, repo := newAdminOAuth2ClientPaginationHandler(t)
	seedOAuth2Client(t, repo, "solo", clock.Now())

	resp := adminClientListPageRequest(e, "/api/admin/v1/clients?limit=200")
	if resp.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", resp.Code, resp.Body.String())
	}
	if link := resp.Header().Get("Link"); link != "" {
		t.Fatalf("expected no Link header on the last page, got %q", link)
	}
}

func TestAdminOAuth2ClientListNextPageContinuesWithoutOverlap(t *testing.T) {
	e, repo := newAdminOAuth2ClientPaginationHandler(t)
	now := clock.Now()
	for _, clientID := range []string{"charlie", "delta", "echo"} {
		seedOAuth2Client(t, repo, clientID, now)
	}

	first := adminClientListPageRequest(e, "/api/admin/v1/clients?limit=2")
	link := first.Header().Get("Link")
	if link == "" {
		t.Fatal("expected a Link header on the first page")
	}
	nextPath := link[strings.Index(link, "<")+1 : strings.Index(link, ">")]
	nextPath = strings.TrimPrefix(nextPath, "http://idp.test")

	second := adminClientListPageRequest(e, nextPath)
	if second.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", second.Code, second.Body.String())
	}
	if !strings.Contains(second.Header().Get("Link"), `rel="prev"`) {
		t.Fatalf("second page missing rel=prev: %q", second.Header().Get("Link"))
	}
	firstBody := decodeClientListBody(t, first.Body.Bytes())
	secondBody := decodeClientListBody(t, second.Body.Bytes())
	seen := map[string]bool{}
	for _, c := range firstBody {
		seen[c["client_id"].(string)] = true
	}
	for _, c := range secondBody {
		id := c["client_id"].(string)
		if seen[id] {
			t.Fatalf("client id %q appeared on both pages", id)
		}
	}
	if len(secondBody) == 0 {
		t.Fatal("expected the second page to return at least one client")
	}
}

func TestAdminOAuth2ClientListRejectsInvalidCursor(t *testing.T) {
	e, _ := newAdminOAuth2ClientPaginationHandler(t)
	resp := adminClientListPageRequest(e, "/api/admin/v1/clients?cursor=not-a-real-cursor")
	if resp.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", resp.Code, resp.Body.String())
	}
}

func TestAdminOAuth2ClientListRejectsCursorFromAnotherTenant(t *testing.T) {
	e, _ := newAdminOAuth2ClientPaginationHandler(t)
	codec := support.NewCursorCodec([]byte("test-pagination-secret"))
	foreignCursor, err := codec.Encode(support.Cursor{
		TenantID: pgstore.ID("some-other-tenant"), QueryHash: "ListAdminOAuth2Clients",
		After: "zzz", ExpiresAt: clock.Now().Add(time.Hour),
	})
	if err != nil {
		t.Fatalf("encode foreign cursor: %v", err)
	}
	resp := adminClientListPageRequest(e, "/api/admin/v1/clients?cursor="+foreignCursor)
	if resp.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", resp.Code, resp.Body.String())
	}
}
