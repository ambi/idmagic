package ports

import (
	"context"

	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
)

// AuthorizationDetailTypeRepository は認可詳細のスキーマと表示情報を読む境界である。
type AuthorizationDetailTypeRepository interface {
	ListAll(ctx context.Context, tenantID string) ([]*oauthdomain.AuthorizationDetailType, error)
	FindByType(ctx context.Context, tenantID, detailType string) (*oauthdomain.AuthorizationDetailType, error)
}
