package ports

import (
	"context"

	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
)

// TenantUserAttributeSchemaRepository は IdManagement が所有するカスタム属性定義の保存先である。
type TenantUserAttributeSchemaRepository interface {
	FindByTenant(ctx context.Context, tenantID string) (*userdomain.TenantUserAttributeSchema, error)
	// Update はテナントの保存を直列にして読み直した定義（なければ nil）に change を適用して保存する。change が失敗すれば何も変えない。
	Update(ctx context.Context, tenantID string, change func(*userdomain.TenantUserAttributeSchema) (*userdomain.TenantUserAttributeSchema, error)) (*userdomain.TenantUserAttributeSchema, error)
	Delete(ctx context.Context, tenantID string) error
}
