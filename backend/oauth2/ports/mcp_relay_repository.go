package ports

import (
	"context"
	"time"

	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
)

// McpRelayRegistration は、中継を選んだ接続先の登録で一体に保存する対象である (REQ-OAUTH2-140)。
type McpRelayRegistration struct {
	// ResourceServers は新しく作る接続先で、中継の接続先と、必要なら上流の接続先を持つ。
	ResourceServers []*oauthdomain.McpResourceServer
	Gateway         *oauthdomain.McpGateway
	// ExpectedUpdatedAt は既存の Gateway を読んだ時点の更新時刻である。nil なら Gateway も新しく作る。
	ExpectedUpdatedAt *time.Time
}

// McpRelayRepository は、接続先と Gateway の上流のどちらか一方だけが残ることを防ぐ永続境界である。
type McpRelayRepository interface {
	// Save は全体を保存し、保存したかを返す。Gateway が ExpectedUpdatedAt から変わっていれば、何も保存せず
	// false を返す。束縛か resource がほかの登録と衝突すれば、何も保存せず ErrMcpGatewayBindingTaken を返す。
	Save(ctx context.Context, registration McpRelayRegistration) (bool, error)
}
