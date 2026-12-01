package ports

import (
	"context"
	"time"
)

// TenantKeyProvisioner は、テナントが使う署名鍵の集合を始める。組み立て地点が SigningKeys の
// 操作を結ぶ。作成済みの集合は変えないので、同じテナントで何度呼んでもよい (REQ-SIGNINGKEYS-016)。
type TenantKeyProvisioner interface {
	ProvisionTenantKeys(ctx context.Context, tenantID string, now time.Time) error
}
