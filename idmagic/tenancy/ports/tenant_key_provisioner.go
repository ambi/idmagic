package ports

import (
	"context"
	"errors"
	"time"

	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

// ErrTenantKeysUnavailable は、鍵の提供元がテナントの署名鍵を作れなかったことを表す。
var ErrTenantKeysUnavailable = errors.New("tenant signing keys are unavailable")

// TenantKeyProvisioner は、保存済みのテナントに欠けた署名鍵の集合を始める。組み立て地点が
// SigningKeys の操作を結ぶ。作成済みの集合は変えないので、同じテナントで何度呼んでもよい (REQ-SIGNINGKEYS-016)。
type TenantKeyProvisioner interface {
	ProvisionTenantKeys(ctx context.Context, tenantID string, now time.Time) error
}

// TenantCreator は、新しいテナントとその署名鍵の集合を一緒に確定する。鍵を作れなければ
// ErrTenantKeysUnavailable を返し、どちらも残さない。同じ ID か realm のテナントがあれば失敗する。
type TenantCreator interface {
	CreateTenant(ctx context.Context, tenant *tenancydomain.Tenant) error
}
