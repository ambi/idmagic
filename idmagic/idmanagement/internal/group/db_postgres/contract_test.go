package db_postgres

import (
	"testing"

	"github.com/ambi/idmagic/idmagic/audit"
	"github.com/ambi/idmagic/idmagic/jobs"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenancypostgres "github.com/ambi/idmagic/idmagic/tenancy"

	groupdomain "github.com/ambi/idmagic/idmagic/idmanagement/group/domain"
	"github.com/ambi/idmagic/idmagic/idmanagement/internal/group/testing_contract"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
)

//spec:covers REQ-IDMANAGEMENT-092, REQ-IDMANAGEMENT-093: PostgreSQL 保存で所属を保って未承認ロールを除き、通常保存で承認の取消しを戻させない。
func TestPersistenceContract(t *testing.T) {
	db := pgtest.Require(t)
	tenant := seedTenant(t, db)
	user := seedUser(t, db, tenant.ID)
	testing_contract.Run(t, func(*testing.T) testing_contract.Fixture {
		agentGroup := &groupdomain.Group{ID: newUUID(t), TenantID: tenant.ID, Name: uniqueID("contract-agents"), MemberType: groupdomain.GroupMemberAgent, Roles: []string{}, CreatedAt: testClock(), UpdatedAt: testClock()}
		return testing_contract.Fixture{Repository: &GroupRepository{Pool: db}, TenantID: tenant.ID, UserID: user.ID, AgentID: seedAgent(t, db, tenant.ID, user.ID).ID, AgentGroup: agentGroup, Group: &groupdomain.Group{ID: newUUID(t), TenantID: tenant.ID, Name: uniqueID("contract-group"), Roles: []string{}, CreatedAt: testClock(), UpdatedAt: testClock()}, Now: testClock()}
	})
}

func TestAttributeSchemaContract(t *testing.T) {
	db := pgtest.Require(t)
	testing_contract.RunAttributeSchema(t, func(t *testing.T) testing_contract.SchemaFixture {
		t.Helper()
		return testing_contract.SchemaFixture{
			Schemas: &TenantGroupAttributeSchemaRepository{Pool: db}, TenantA: seedTenant(t, db).ID, TenantB: seedTenant(t, db).ID, Now: testClock(),
		}
	})
}

func TestImportContract(t *testing.T) {
	db := pgtest.Require(t)
	testing_contract.RunImport(t, func(t *testing.T) testing_contract.ImportFixture {
		t.Helper()
		tenant := seedTenant(t, db)
		return testing_contract.ImportFixture{
			Groups: &GroupRepository{Pool: db}, Quotas: tenancypostgres.NewQuotaRepository(db),
			Rows:        NewGroupImportCommitter(db, tenancypostgres.QuotaRepositoryInTx, jobs.NewEnqueuerInTx, func(spec.DomainEvent) {}, audit.RecordWriterInTxCapturing(nil)),
			Memberships: NewGroupMembershipImportRowCommitter(db, audit.RecordWriterInTxCapturing(nil)),
			TenantID:    tenant.ID, ActorUserID: seedUser(t, db, tenant.ID).ID, MemberUserID: seedUser(t, db, tenant.ID).ID,
			Now: testClock(), NewID: func() string { return newUUID(t) },
		}
	})
}
