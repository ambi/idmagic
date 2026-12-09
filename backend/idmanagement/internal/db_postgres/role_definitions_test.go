package db_postgres

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	idmdomain "github.com/ambi/idmagic/backend/idmanagement/domain"
	"github.com/ambi/idmagic/backend/idmanagement/internal/testing_contract"
	pgtest "github.com/ambi/idmagic/backend/shared/storage/testing_postgres"
	pgfixtures "github.com/ambi/idmagic/backend/shared/testing/fixtures_postgres"
)

//spec:covers REQ-IDMANAGEMENT-113: 作成は同じテナントの定義を check に渡してから保存する。
func TestRoleDefinitionRepositoryContract(t *testing.T) {
	db := pgtest.Require(t)
	testing_contract.RunRoleDefinitions(t, testing_contract.RoleDefinitionFixture{
		Repo:    &RoleDefinitionRepository{Pool: db},
		TenantA: pgfixtures.SeedTenant(t, db).ID, TenantB: pgfixtures.SeedTenant(t, db).ID,
		NewID: func() string { return pgfixtures.NewUUID(t) },
	})
}

// 上限の直前から並行して作成しても、テナントの行のロックが件数の判定と挿入を直列にする。
//
//spec:covers REQ-IDMANAGEMENT-113: 並行した作成が同じテナントで競合したとき、上限を越える定義を保存しない。
func TestRoleDefinitionCreateSerializesLimit(t *testing.T) {
	db := pgtest.Require(t)
	tenantID := pgfixtures.SeedTenant(t, db).ID
	ctx := context.Background()
	now := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)
	const limit = 5
	for i := range limit - 1 {
		if _, err := db.Exec(ctx, `INSERT INTO role_definitions (id, tenant_id, name) VALUES ($1, $2, $3)`,
			pgfixtures.NewUUID(t), tenantID, fmt.Sprintf("seed-%d", i)); err != nil {
			t.Fatal(err)
		}
	}
	repo := &RoleDefinitionRepository{Pool: db}
	errLimit := errors.New("limit")
	check := func(existing []idmdomain.RoleDefinition) error {
		if len(existing) >= limit {
			return errLimit
		}
		time.Sleep(20 * time.Millisecond) // ロックがなければ、この間に別の作成が同じ件数を読む
		return nil
	}
	var wg sync.WaitGroup
	results := make([]error, 4)
	for i := range results {
		wg.Go(func() {
			results[i] = repo.Create(ctx, idmdomain.RoleDefinition{
				ID: pgfixtures.NewUUID(t), TenantID: tenantID, Name: fmt.Sprintf("racer-%d", i), CreatedAt: now, UpdatedAt: now,
			}, check)
		})
	}
	wg.Wait()
	created := 0
	for _, err := range results {
		switch {
		case err == nil:
			created++
		case !errors.Is(err, errLimit):
			t.Fatalf("Create: %v", err)
		}
	}
	defs, err := repo.List(ctx, tenantID)
	if err != nil || created != 1 || len(defs) != limit {
		t.Fatalf("created=%d stored=%d err=%v; want exactly one creation reaching %d", created, len(defs), err, limit)
	}
}
