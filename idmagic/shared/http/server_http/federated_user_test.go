package server_http

import (
	"slices"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/authentication"
	"github.com/ambi/idmagic/idmagic/idmanagement"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
	pgfixtures "github.com/ambi/idmagic/idmagic/shared/testing/fixtures_postgres"
	"github.com/ambi/idmagic/idmagic/sharedsignals"
	"github.com/ambi/idmagic/idmagic/tenancy"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

//spec:covers REQ-AUTHENTICATION-001: JIT で外部の subject の関連付けを保存できなければ、User も使用量も残さず、イベントも発行せず、同じログインのやり直しで User と関連付けを一組だけ作ること。
func TestFederatedUserIsCreatedTogetherWithItsLink(t *testing.T) {
	db := pgtest.Require(t)
	tenant := pgfixtures.SeedTenant(t, db)
	ctx := tenantports.WithTenant(t.Context(), tenant, "", "")
	now := time.Date(2026, 9, 1, 12, 0, 0, 0, time.UTC)
	//sql:raw 外部の IdP との接続の型は Authentication が公開しないので、外部キーの親の行だけを作る。
	if _, err := db.Exec(ctx, `INSERT INTO identity_provider_connections
		(id, tenant_id, display_name, protocol, status, issuer, claim_mapping, linking_policy, jit_provisioning, created_at, updated_at)
		VALUES ($1::text, $1::uuid, 'Provider', 'oidc', 'active', 'https://idp.example', '{}', 'none', true, $2, $2)`,
		tenant.ID, now); err != nil {
		t.Fatal(err)
	}
	identity, quotas := idmanagement.NewPostgresModule(db), tenancy.NewQuotaRepository(db)
	var events []string
	routes := idmanagement.RouteDeps{
		Emit:          func(event spec.DomainEvent) { events = append(events, event.EventType()) },
		Authenticator: &support.Authenticator{}, QuotaRepo: quotas, AttrSchemaRepo: identity.AttrSchemaRepo,
		UserCredentials: authentication.NewPostgresModule(db, nil, nil).UserCredentials(), ValidateInitialPassword: authentication.ValidateInitialPassword,
		AccountIdentity: authentication.AccountIdentity(&support.Authenticator{}),
		Reactor:         sharedsignals.NewPostgresModule(db).AgentRevocationReactor(identity.AgentRepo, func(spec.DomainEvent) {}),
	}
	provision := authentication.NewPostgresModule(db, nil, nil).ProvisionFederatedUser(federatedUserProvisioner(identity, routes))
	login := func() error {
		_, err := provision(ctx,
			authentication.FederatedClaims{Subject: "external", Username: "jit", Email: "jit@example.com", EmailVerified: true},
			authentication.FederatedLink{TenantID: tenant.ID, ProviderID: tenant.ID, ExternalSubject: "external", LinkedAt: now}, now)
		return err
	}
	records := func() (users, links, usage int) {
		t.Helper()
		//sql:raw 二つのモジュールの表に残った行を、所有者の公開操作を通さずに数える。
		if err := db.QueryRow(ctx, `SELECT (SELECT count(*) FROM users WHERE tenant_id = $1),
			(SELECT count(*) FROM federated_identities f JOIN users u ON u.id = f.local_user_id WHERE f.tenant_id = $1)`, tenant.ID).Scan(&users, &links); err != nil {
			t.Fatal(err)
		}
		used, err := quotas.GetUsage(ctx, tenant.ID)
		if err != nil {
			t.Fatal(err)
		}
		return users, links, used.Users
	}

	restore := rows.RefuseWrites(t, db, "INSERT", "federated_identities")
	if err := login(); err == nil {
		t.Fatal("関連付けを保存できないのに User の作成が成功した")
	}
	if users, links, usage := records(); users != 0 || links != 0 || usage != 0 || len(events) != 0 {
		t.Fatalf("失敗した作成が残した users=%d links=%d usage=%d events=%v、何も残さないはず", users, links, usage, events)
	}

	restore()
	if err := login(); err != nil {
		t.Fatalf("やり直した作成: %v", err)
	}
	if users, links, usage := records(); users != 1 || links != 1 || usage != 1 || !slices.Contains(events, "UserCreated") {
		t.Fatalf("やり直した作成の users=%d links=%d usage=%d events=%v、一組だけのはず", users, links, usage, events)
	}
}
