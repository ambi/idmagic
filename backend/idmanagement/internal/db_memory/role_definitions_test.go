package db_memory

import (
	"testing"

	"github.com/ambi/idmagic/backend/idmanagement/internal/testing_contract"
	"github.com/ambi/idmagic/backend/shared/spec"
)

//spec:covers REQ-IDMANAGEMENT-113: 作成は同じテナントの定義を check に渡してから保存する。
func TestRoleDefinitionRepositoryContract(t *testing.T) {
	testing_contract.RunRoleDefinitions(t, testing_contract.RoleDefinitionFixture{
		Repo: NewRoleDefinitionRepository(), TenantA: "tenant-a", TenantB: "tenant-b",
		NewID: func() string { id, _ := spec.NewUUIDv4(); return id },
	})
}
