package ports

import (
	"context"

	groupdomain "github.com/ambi/idmagic/idmagic/idmanagement/group/domain"
)

// TenantGroupAttributeSchemaRepository は IdManagement が所有するカスタム属性定義の保存先である。
type TenantGroupAttributeSchemaRepository interface {
	FindByTenant(ctx context.Context, tenantID string) (*groupdomain.TenantGroupAttributeSchema, error)
	// Update はテナントの保存を直列にして読み直した定義（なければ nil）に change を適用して保存する。change が失敗すれば何も変えない。
	Update(ctx context.Context, tenantID string, change func(*groupdomain.TenantGroupAttributeSchema) (*groupdomain.TenantGroupAttributeSchema, error)) (*groupdomain.TenantGroupAttributeSchema, error)
	Delete(ctx context.Context, tenantID string) error
}
