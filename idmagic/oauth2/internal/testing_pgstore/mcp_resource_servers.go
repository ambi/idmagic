package testing_pgstore

import (
	"context"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/oauth2/testing_oauth2"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	oauthpg "github.com/ambi/idmagic/idmagic/oauth2/internal/db_postgres"
)

// McpResourceServerRepository は、前提の接続先を保存する Seed を、本番の実装に足す。
type McpResourceServerRepository struct {
	*oauthpg.McpResourceServerRepository
	tb testing.TB
}

// Seed は、テストが指定しない必須の項目を補って接続先を保存し、失敗したらテストを止める。
func (r *McpResourceServerRepository) Seed(server *oauthdomain.McpResourceServer) {
	r.tb.Helper()
	setDefault(&server.TenantID, DefaultTenant)
	setDefault(&server.Name, server.Resource)
	setDefault(&server.State, oauthdomain.McpResourceServerActive)
	setDefault(&server.AccessTokenTTLSeconds, oauthdomain.DefaultMcpAccessTokenTTLSeconds)
	setDefault(&server.CreatedAt, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	setDefault(&server.UpdatedAt, server.CreatedAt)
	if err := testing_oauth2.PutMcpResourceServer(context.Background(), r.McpResourceServerRepository, server); err != nil {
		r.tb.Fatalf("seed MCP resource server %s: %v", server.Resource, err)
	}
}
