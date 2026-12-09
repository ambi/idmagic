package testing_contract

import (
	"context"
	"errors"
	"slices"
	"time"

	idmdomain "github.com/ambi/idmagic/backend/idmanagement/domain"
	idmports "github.com/ambi/idmagic/backend/idmanagement/internal/ports"
)

// CommonTestRoles は、ロールの定義を主題にしないテストが User と Group に割り当てる名前である。
var CommonTestRoles = []string{
	"Admin", "audit", "billing-admin", "catalog:read", "catalog:write", "crm:read", "dev", "discarded", "helpdesk", "invoice:read",
	"member", "operator", "reader", "role-1", "role-2", "support", "support:read", "user",
}

// CommonDefinedRoles は CommonTestRoles の定義を持つ読み取り専用の保存先を返す。
func CommonDefinedRoles() DefinedRoles { return DefinedRoles(CommonTestRoles) }

// DefinedRoles は、どのテナントにも names の定義があるとして読むだけの保存先である。
// ロールの定義を主題にしないテストの準備で使い、書き込みは受け付けない。
type DefinedRoles []string

var _ idmports.RoleDefinitionRepository = DefinedRoles(nil)

func (d DefinedRoles) List(_ context.Context, tenantID string) ([]idmdomain.RoleDefinition, error) {
	names := slices.Sorted(slices.Values(d))
	out := make([]idmdomain.RoleDefinition, len(names))
	for i, name := range names {
		out[i] = idmdomain.RoleDefinition{ID: "test:" + name, TenantID: tenantID, Name: name}
	}
	return out, nil
}

var errReadOnlyDefinedRoles = errors.New("testing_contract.DefinedRoles is read-only")

func (DefinedRoles) Create(context.Context, idmdomain.RoleDefinition, func([]idmdomain.RoleDefinition) error) error {
	return errReadOnlyDefinedRoles
}

func (DefinedRoles) UpdateDescription(context.Context, string, string, string, time.Time) (*idmdomain.RoleDefinition, error) {
	return nil, errReadOnlyDefinedRoles
}

func (DefinedRoles) Delete(context.Context, string, string) error { return errReadOnlyDefinedRoles }
