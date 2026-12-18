package usecases

import (
	"context"

	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	"github.com/ambi/idmagic/backend/shared/spec"
)

// BuiltinAuthorizationDetailTypes は製品が定める認可詳細の種類を返す。
type BuiltinAuthorizationDetailTypes struct{}

func (b BuiltinAuthorizationDetailTypes) ListAll(ctx context.Context, tenantID string) ([]*oauthdomain.AuthorizationDetailType, error) {
	operation, _ := b.FindByType(ctx, tenantID, spec.ApprovedOperationDetailType)
	connection, _ := b.FindByType(ctx, tenantID, spec.TokenVaultConnectionDetailType)
	return []*oauthdomain.AuthorizationDetailType{operation, connection}, nil
}

func (BuiltinAuthorizationDetailTypes) FindByType(_ context.Context, tenantID, name string) (*oauthdomain.AuthorizationDetailType, error) {
	definition := oauthdomain.AuthorizationDetailType{
		TenantID: tenantID, Type: name, State: oauthdomain.DetailTypeEnabled,
		DisplayTemplate: "{identifier}: {actions}",
	}
	switch name {
	case spec.ApprovedOperationDetailType:
		return &definition, nil
	case spec.TokenVaultConnectionDetailType:
		definition.Schema.Rules = []oauthdomain.AuthorizationDetailFieldRule{
			{Name: "identifier", Semantics: oauthdomain.DetailFieldExact, Required: true},
			{Name: "actions", Semantics: oauthdomain.DetailFieldSet, Required: true},
			{Name: "locations", Semantics: oauthdomain.DetailFieldSet, Required: true},
		}
		return &definition, nil
	default:
		return nil, nil //nolint:nilnil // 契約: 見つからない場合は (nil, nil)（AuthorizationDetailTypeRepository の FindByType と同一）。
	}
}
