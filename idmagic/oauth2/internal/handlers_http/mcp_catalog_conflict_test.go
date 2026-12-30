package handlers_http_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/oauth2/testing_oauth2"

	"github.com/ambi/idmagic/idmagic/oauth2"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	pgstore "github.com/ambi/idmagic/idmagic/oauth2/internal/testing_pgstore"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
)

type conflictingMcpRepo struct {
	oauthports.McpResourceServerRepository
	change func()
}

func (r *conflictingMcpRepo) SaveIfUnchanged(ctx context.Context, m *oauthdomain.McpResourceServer, expected time.Time) (bool, error) {
	if r.change != nil {
		change := r.change
		r.change = nil
		change()
	}
	return r.McpResourceServerRepository.SaveIfUnchanged(ctx, m, expected)
}

//spec:covers REQ-OAUTH2-052: 読み取り後の競合で、古いスコープとメタデータを保存しない。
func TestMcpCatalogConcurrentUpdateCannotRestoreRemovedScope(t *testing.T) {
	repo := &conflictingMcpRepo{McpResourceServerRepository: pgstore.NewMcpResourceServerRepository(t)}
	e := newAdminMcpResourceServerHandlerWith(t, oauth2.NewPostgresModule(pgstore.DB(t)).ClientRepo, repo)
	csrf, cookie := adminCSRF(t, e)
	created := adminJSONRequest(t, e, http.MethodPost, "/api/admin/v1/mcp-resource-servers", csrf, cookie, validMcpResourceServerPayload())
	var server oauthdomain.McpResourceServer
	if err := json.Unmarshal(created.Body.Bytes(), &server); err != nil {
		t.Fatal(err)
	}
	repo.change = func() {
		current, err := repo.FindByID(context.Background(), server.TenantID, server.ID)
		if err != nil {
			t.Fatal(err)
		}
		current.Name = "concurrent edit"
		current.Scopes = nil
		current.UpdatedAt = current.UpdatedAt.Add(time.Second)
		if err := testing_oauth2.PutMcpResourceServer(context.Background(), repo.McpResourceServerRepository, current); err != nil {
			t.Fatal(err)
		}
	}
	response := adminJSONRequest(t, e, http.MethodPatch, "/api/admin/v1/mcp-resource-servers/"+server.ID, csrf, cookie, map[string]any{"name": "stale edit"})
	if response.Code != http.StatusConflict {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	current, err := repo.FindByID(context.Background(), server.TenantID, server.ID)
	if err != nil || current.Name != "concurrent edit" || len(current.Scopes) != 0 {
		t.Fatalf("current=%+v err=%v", current, err)
	}
}
