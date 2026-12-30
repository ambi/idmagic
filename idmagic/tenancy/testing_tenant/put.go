package testing_tenant

import (
	"context"

	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

// Put は、テストが前提とするテナントを置く。同じ ID のテナントがあれば、その全体を置き換える。
// テスト用のデータベースには default などのテナントが最初からあり、製品の Create は既存のテナントで失敗する。
func Put(ctx context.Context, repo tenantports.TenantRepository, tenant *tenancydomain.Tenant) error {
	replaced, err := repo.Update(ctx, tenant.ID, func(*tenancydomain.Tenant) (*tenancydomain.Tenant, error) { return tenant, nil })
	if err != nil || replaced != nil {
		return err
	}
	return repo.Create(ctx, tenant)
}

// PutBranding は、テストが前提とする外装を置く。あればその全体を置き換える。
func PutBranding(ctx context.Context, repo tenantports.TenantBrandingRepository, branding *tenancydomain.TenantBranding) error {
	_, err := repo.Update(ctx, branding.TenantID, func(*tenancydomain.TenantBranding) (*tenancydomain.TenantBranding, error) { return branding, nil })
	return err
}
