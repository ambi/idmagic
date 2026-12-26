package db_memory

import (
	"testing"
	"time"

	groupdomain "github.com/ambi/idmagic/idmagic/idmanagement/group/domain"
	"github.com/ambi/idmagic/idmagic/idmanagement/internal/group/testing_contract"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/tenancy"
)

//spec:covers REQ-IDMANAGEMENT-092, REQ-IDMANAGEMENT-093: メモリ保存でも所属を保って未承認ロールを除き、通常保存で承認の取消しを戻させない。
func TestPersistenceContract(t *testing.T) {
	testing_contract.Run(t, func(*testing.T) testing_contract.Fixture {
		now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
		return testing_contract.Fixture{Repository: NewGroupRepository(), TenantID: "tenant-contract", UserID: "user-contract", AgentID: "agent-contract", AgentGroup: &groupdomain.Group{ID: "agent-group-contract", TenantID: "tenant-contract", Name: "Contract Agents", MemberType: groupdomain.GroupMemberAgent, Roles: []string{}, CreatedAt: now, UpdatedAt: now}, Group: &groupdomain.Group{ID: "group-contract", TenantID: "tenant-contract", Name: "Contract Group", Roles: []string{}, CreatedAt: now, UpdatedAt: now}, Now: now}
	})
}

func TestAttributeSchemaContract(t *testing.T) {
	testing_contract.RunAttributeSchema(t, func(*testing.T) testing_contract.SchemaFixture {
		return testing_contract.SchemaFixture{
			Schemas: NewTenantGroupAttributeSchemaRepository(), TenantA: "tenant-a", TenantB: "tenant-b",
			Now: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
		}
	})
}

func TestImportContract(t *testing.T) {
	testing_contract.RunImport(t, func(t *testing.T) testing_contract.ImportFixture {
		t.Helper()
		groups := NewGroupRepository()
		quotas := tenancy.NewMemoryModule().QuotaRepo
		return testing_contract.ImportFixture{
			Groups: groups, Quotas: quotas, Rows: NewGroupImportRowCommitter(groups, quotas), Memberships: NewGroupMembershipImportRowCommitter(groups),
			TenantID: "tenant-import", ActorUserID: "actor", MemberUserID: "member", Now: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
			NewID: func() string {
				id, err := spec.NewUUIDv4()
				if err != nil {
					t.Fatal(err)
				}
				return id
			},
		}
	})
}
