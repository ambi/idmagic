package usecases

import (
	"context"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	"github.com/ambi/idmagic/idmagic/shared/spec"
)

// BuiltinAuthorizationDetailTypes は製品が定める認可詳細の種類を返す。
type BuiltinAuthorizationDetailTypes struct{}

func (b BuiltinAuthorizationDetailTypes) ListAll(ctx context.Context, tenantID string) ([]*oauthdomain.AuthorizationDetailType, error) {
	operation, _ := b.FindByType(ctx, tenantID, spec.ApprovedOperationDetailType)
	return []*oauthdomain.AuthorizationDetailType{operation}, nil
}

func (BuiltinAuthorizationDetailTypes) FindByType(_ context.Context, tenantID, name string) (*oauthdomain.AuthorizationDetailType, error) {
	definition := oauthdomain.AuthorizationDetailType{
		TenantID: tenantID, Type: name, State: oauthdomain.DetailTypeEnabled,
		DisplayTemplate: "{identifier}: {actions}",
	}
	switch name {
	case spec.ApprovedOperationDetailType:
		return &definition, nil
	default:
		return nil, nil //nolint:nilnil // 契約: 見つからない場合は (nil, nil)（AuthorizationDetailTypeRepository の FindByType と同一）。
	}
}
