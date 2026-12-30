package db_postgres

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	"github.com/ambi/idmagic/idmagic/idmanagement"

	agentdomain "github.com/ambi/idmagic/idmagic/idmanagement/agent/domain"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"

	"github.com/ambi/idmagic/idmagic/shared/spec"
	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	"github.com/ambi/idmagic/idmagic/tenancy"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	workloaddomain "github.com/ambi/idmagic/idmagic/workloadidentity/domain"
)

func testClock() time.Time { return time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC) }

var idSeq atomic.Uint64

func uniqueID(prefix string) string {
	return fmt.Sprintf("%s-%d", prefix, idSeq.Add(1))
}

func newUUID(t *testing.T) string {
	t.Helper()
	id, err := spec.NewUUIDv4()
	if err != nil {
		t.Fatalf("new uuid: %v", err)
	}
	return id
}

func seedTenant(t *testing.T, db sharedpg.DB) *tenancydomain.Tenant {
	t.Helper()
	now := testClock()
	tenant := &tenancydomain.Tenant{
		ID: newUUID(t), Realm: uniqueID("tenant"), DisplayName: "Test Tenant",
		Status: tenancydomain.TenantStatusActive, CreatedAt: now, UpdatedAt: now,
	}
	if err := testing_tenant.Put(context.Background(), tenancy.NewPostgresModule(db).TenantRepo, tenant); err != nil {
		t.Fatalf("seed tenant: %v", err)
	}
	return tenant
}

func seedAgent(t *testing.T, db sharedpg.DB, tenantID string) *agentdomain.Agent {
	t.Helper()
	now := testClock()
	user := &userdomain.User{
		ID: newUUID(t), TenantID: tenantID, PreferredUsername: uniqueID("username"),
		PasswordHash: "hash", Roles: []string{}, CreatedAt: now, UpdatedAt: now,
	}
	if err := testing_put.User(context.Background(), idmanagement.NewPostgresModule(db).UserRepo, user); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	agent := &agentdomain.Agent{
		ID: newUUID(t), TenantID: tenantID, Name: uniqueID("agent"), Kind: idmdomain.AgentKindAutonomous,
		OwnerUserID: user.ID, Status: idmdomain.AgentStatusActive, CreatedAt: now, UpdatedAt: now,
	}
	if err := testing_put.Agent(context.Background(), idmanagement.NewPostgresModule(db).AgentRepo, agent); err != nil {
		t.Fatalf("seed agent: %v", err)
	}
	return agent
}

func newTrustBundle(t *testing.T, tenantID string) *workloaddomain.WorkloadTrustBundle {
	t.Helper()
	now := testClock()
	uri := "https://issuer." + uniqueID("example") + ".test/jwks.json"
	return &workloaddomain.WorkloadTrustBundle{
		ID: newUUID(t), TenantID: tenantID, Name: uniqueID("bundle"), Profile: workloaddomain.WorkloadTrustBundleProfileOIDC, TrustDomain: "example.org",
		Issuer: "https://issuer." + uniqueID("example") + ".test", JWKSURI: &uri,
		AcceptedAudiences: []string{"https://idmagic.example/token"}, MaxSubjectTokenTTLSeconds: 3600,
		Status: workloaddomain.WorkloadTrustBundleStatusEnabled, CreatedAt: now,
	}
}
