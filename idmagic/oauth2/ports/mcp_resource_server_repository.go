package ports

import (
	"context"
	"time"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
)

// McpResourceServerRepository はテナント登録済みの MCP resource server の
// 永続境界。canonical resource URI・許可 scope・運用状態を保持する。
type McpResourceServerRepository interface {
	ListAll(ctx context.Context, tenantID string) ([]*oauthdomain.McpResourceServer, error)
	FindByID(ctx context.Context, tenantID, resourceServerID string) (*oauthdomain.McpResourceServer, error)
	// FindByResource は resource indicator 検証で使う。tenant 内で resource URI により解決する。
	FindByResource(ctx context.Context, tenantID, resource string) (*oauthdomain.McpResourceServer, error)
	// ListByClientID は、承認とトークン交換のクライアントに clientID を持つ登録を返す (REQ-OAUTH2-143)。空の clientID には何も返さない。
	ListByClientID(ctx context.Context, tenantID, clientID string) ([]*oauthdomain.McpResourceServer, error)
	// Create は新しい登録を保存する。同じ識別子の行があれば失敗し、その行を変えない。
	Create(ctx context.Context, m *oauthdomain.McpResourceServer) error
	// SaveIfUnchanged は、更新時刻が expectedUpdatedAt のままの登録だけを置き換え、書いたかどうかを返す。
	SaveIfUnchanged(ctx context.Context, m *oauthdomain.McpResourceServer, expectedUpdatedAt time.Time) (bool, error)
	Delete(ctx context.Context, tenantID, resourceServerID string) error
}
