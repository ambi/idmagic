package db_postgres

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
	"testing"
	"time"

	pgtest "github.com/ambi/idmagic/backend/shared/storage/testing_postgres"
	pgfixtures "github.com/ambi/idmagic/backend/shared/testing/fixtures_postgres"
	workloaddomain "github.com/ambi/idmagic/backend/workloadidentity/domain"
)

//spec:covers REQ-OAUTH2-111: 同時の再生記録の確定で一件だけが成功し、無効化前の設定バージョンでは発行を確定できない。
func TestWAGRedemptionIsSingleUseAndBoundToTheCurrentTrust(t *testing.T) {
	db := pgtest.Require(t)
	ten := seedTenant(t, db)
	ctx := t.Context()
	now := testClock()
	repo := &WAGRepository{Pool: db}
	settings, err := repo.SetEnabled(ctx, ten.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	provider := workloaddomain.WAGProvider{
		ID: pgfixtures.NewUUID(t), TenantID: ten.ID, Name: "WAG concurrency fixture", Issuer: "https://provider.example.test",
		Profile: workloaddomain.WAGProfileGeneric, Enabled: true, Revision: 1,
	}
	if err := repo.Create(ctx, provider); err != nil {
		t.Fatal(err)
	}
	grant := workloaddomain.VerifiedWAG{
		TenantID: ten.ID, ProviderID: provider.ID, ProviderRevision: provider.Revision, SettingsRevision: settings.Revision,
		ExternalSubject: "workload/one", JTI: "only-once", ExpiresAt: now.Add(time.Minute),
	}
	type decision struct {
		result workloaddomain.WAGCommitResult
		err    error
	}
	const attempts = 6
	var concurrent sync.WaitGroup
	decisions := make(chan decision, attempts)
	start := make(chan struct{})
	for range attempts {
		concurrent.Go(func() {
			<-start
			result, err := repo.CommitRedemption(ctx, grant, now)
			decisions <- decision{result: result, err: err}
		})
	}
	close(start)
	concurrent.Wait()
	close(decisions)
	var committed, replayed int
	for d := range decisions {
		if d.err != nil {
			t.Fatal(d.err)
		}
		switch d.result {
		case workloaddomain.WAGCommitted:
			committed++
		case workloaddomain.WAGReplayed:
			replayed++
		}
	}
	if committed != 1 || replayed != attempts-1 {
		t.Fatalf("accepted %d and rejected %d as replays, want one acceptance and %d replays", committed, replayed, attempts-1)
	}

	provider.Enabled = false
	if updated, err := repo.Update(ctx, provider); err != nil || !updated {
		t.Fatalf("disable: updated = %v, err = %v", updated, err)
	}
	grant.JTI = "new-after-disable"
	if result, err := repo.CommitRedemption(ctx, grant, now); result != workloaddomain.WAGTrustChanged || err != nil {
		t.Fatalf("disabled registration: result = %q, err = %v", result, err)
	}
	if deleted, err := repo.DeleteExpiredBatch(ctx, now.Add(time.Minute), attempts); deleted != 1 || err != nil {
		t.Fatalf("expired record cleanup: deleted = %d, err = %v", deleted, err)
	}
}

//spec:covers REQ-WORKLOADIDENTITY-020: 発行元のプロファイルと現在の鍵取得元を読み戻す。
func TestWAGProviderPersistsTheRemoteKeySource(t *testing.T) {
	db := pgtest.Require(t)
	tenant := seedTenant(t, db)
	repo := &WAGRepository{Pool: db}
	provider := workloaddomain.WAGProvider{
		ID: pgfixtures.NewUUID(t), TenantID: tenant.ID, Name: "Claude WAG", Issuer: "https://identity.example.test/issuers/iss_sample",
		Profile: workloaddomain.WAGProfileClaudeManagedAgents, JWKSURI: "https://keys.example.test/jwks",
		Enabled: true, Revision: 1,
	}
	if err := repo.Create(t.Context(), provider); err != nil {
		t.Fatal(err)
	}
	read, err := repo.Find(t.Context(), tenant.ID, provider.ID)
	if err != nil || read == nil || read.Profile != provider.Profile || read.JWKSURI != provider.JWKSURI {
		t.Fatalf("created provider = %+v; err = %v", read, err)
	}
	provider.JWKSURI += "/rotation"
	if updated, err := repo.Update(t.Context(), provider); err != nil || !updated {
		t.Fatalf("update = %v; err = %v", updated, err)
	}
	read, err = repo.Find(t.Context(), tenant.ID, provider.ID)
	if err != nil || read == nil || read.Profile != provider.Profile || read.JWKSURI != provider.JWKSURI || read.Revision != 2 {
		t.Fatalf("updated provider = %+v; err = %v", read, err)
	}
}

//spec:covers REQ-WORKLOADIDENTITY-020: 旧バージョンが書いた ID のない発行ポリシーに一度だけ ID を与え、既存の ID と並びと設定バージョンを変えない。
func TestWAGPolicyIDMigrationAssignsMissingIDsOnce(t *testing.T) {
	db := pgtest.Require(t)
	tenant := seedTenant(t, db)
	repo := &WAGRepository{Pool: db}
	provider := workloaddomain.WAGProvider{
		ID: pgfixtures.NewUUID(t), TenantID: tenant.ID, Name: "Legacy WAG", Issuer: "https://legacy.example.test",
		Profile: workloaddomain.WAGProfileGeneric, JWKSURI: "https://legacy.example.test/jwks", Enabled: true, Revision: 1,
		Policies: []workloaddomain.WAGPolicy{
			{ID: "kept", Resource: "https://a.example.test/", Scopes: []string{"read"}},
			{Resource: "https://b.example.test/", Scopes: []string{"read"}},
			{Resource: "https://c.example.test/", Scopes: []string{"read"}},
		},
	}
	if err := repo.Create(t.Context(), provider); err != nil {
		t.Fatal(err)
	}
	_, file, _, _ := runtime.Caller(0)
	migration, err := os.ReadFile(filepath.Join(filepath.Dir(file), "..", "..", "..", "..", "infra", "schema", "data-migrations", "2026-12-13-assign-wag-policy-ids.sql"))
	if err != nil {
		t.Fatal(err)
	}
	var first []workloaddomain.WAGPolicy
	for run := range 2 {
		//sql:raw データ移行 SQL のファイルを実際の既存行へ適用する。
		if _, err := db.Exec(t.Context(), string(migration)); err != nil {
			t.Fatal(err)
		}
		read, err := repo.Find(t.Context(), tenant.ID, provider.ID)
		if err != nil || read == nil || read.Revision != 1 || len(read.Policies) != 3 {
			t.Fatalf("run %d: provider = %+v; err = %v", run, read, err)
		}
		if err := read.Validate(); err != nil || read.Policies[0].ID != "kept" || read.Policies[1].Resource != "https://b.example.test/" {
			t.Fatalf("run %d: policies = %+v; err = %v", run, read.Policies, err)
		}
		if run == 0 {
			first = read.Policies
		} else if !slices.Equal(policyIDs(first), policyIDs(read.Policies)) {
			t.Fatalf("rerun changed ids: %v -> %v", policyIDs(first), policyIDs(read.Policies))
		}
	}
}

func policyIDs(policies []workloaddomain.WAGPolicy) []string {
	ids := make([]string, 0, len(policies))
	for _, policy := range policies {
		ids = append(ids, policy.ID)
	}
	return ids
}
