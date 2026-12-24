package ports

import (
	"context"
	"errors"
	"time"

	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
)

// ErrMcpGatewayBindingTaken は、保存しようとした Gateway のクライアント、マネージド型の公開パス、
// 接続先のどれかを、同じテナントのほかの Gateway が使っていることを表す (REQ-OAUTH2-127)。
var ErrMcpGatewayBindingTaken = errors.New("mcp gateway binding is taken by another gateway")

// ErrMcpResourceServerInUse は、Gateway の上流か集約が参照する接続先を削除しようとしたことを表す (REQ-OAUTH2-128)。
var ErrMcpResourceServerInUse = errors.New("mcp resource server is used by a gateway")

// McpGatewayRepository は Gateway の登録の永続境界である。すべての参照はテナントに閉じる。
// Gateway のクライアント、マネージド型の公開パス、接続先の束縛の一意性は保存が保証し、破れば
// ErrMcpGatewayBindingTaken を返す。
type McpGatewayRepository interface {
	ListAll(ctx context.Context, tenantID string) ([]*oauthdomain.McpGateway, error)
	FindByID(ctx context.Context, tenantID, gatewayID string) (*oauthdomain.McpGateway, error)
	// FindByClientID は評価を求めたクライアントに束縛した Gateway を返す (REQ-OAUTH2-062)。
	FindByClientID(ctx context.Context, tenantID, clientID string) (*oauthdomain.McpGateway, error)
	// FindManagedByPath は公開パスの上流か集約を持つマネージド型の Gateway を返す (REQ-OAUTH2-092)。
	FindManagedByPath(ctx context.Context, tenantID, path string) (*oauthdomain.McpGateway, error)
	// FindByResourceServer は接続先を上流か集約に持つ Gateway を返す (REQ-OAUTH2-128)。
	FindByResourceServer(ctx context.Context, tenantID, resourceServerID string) (*oauthdomain.McpGateway, error)
	Create(ctx context.Context, g *oauthdomain.McpGateway) error
	// UpdateIfUnchanged は保存済みの更新時刻が expectedUpdatedAt のときだけ置き換え、置き換えたかを返す。
	UpdateIfUnchanged(ctx context.Context, g *oauthdomain.McpGateway, expectedUpdatedAt time.Time) (bool, error)
	Delete(ctx context.Context, tenantID, gatewayID string) error
}
