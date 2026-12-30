// Package testing_contract defines the shared agent persistence contract.
package testing_contract

import (
	"context"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	agentdomain "github.com/ambi/idmagic/idmagic/idmanagement/agent/domain"
	agentports "github.com/ambi/idmagic/idmagic/idmanagement/agent/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/shared/testing_invariants"
)

type Fixture struct {
	Repository agentports.AgentRepository
	TenantID   string
	Agent      *agentdomain.Agent
	// SeedClient は、束縛の親になるクライアントを保存する。
	SeedClient func(t *testing.T, clientID string)
}

type NewFixture func(t *testing.T) Fixture

func Run(t *testing.T, newFixture NewFixture) {
	t.Helper()
	f := newFixture(t)
	ctx := context.Background()
	if err := f.Repository.Create(ctx, f.Agent); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := f.Repository.FindByID(ctx, f.TenantID, f.Agent.ID)
	if err != nil || got == nil || got.Name != f.Agent.Name {
		t.Fatalf("FindByID = (%+v, %v)", got, err)
	}
	testing_invariants.RequireRejected(t, *f.Agent,
		func(a *agentdomain.Agent) error {
			_, err := f.Repository.Update(ctx, f.TenantID, f.Agent.ID, func(current *agentdomain.Agent) (bool, error) {
				*current = *a
				return true, nil
			})
			return err
		},
		func() (*agentdomain.Agent, error) { return f.Repository.FindByID(ctx, f.TenantID, f.Agent.ID) })
	testing_invariants.RequireUpdateLocksRow(t, func(during func()) error {
		_, err := f.Repository.Update(ctx, f.TenantID, f.Agent.ID, func(*agentdomain.Agent) (bool, error) { during(); return true, nil })
		return err
	})
	other := *f.Agent
	other.Name = "other-agent"
	testing_invariants.RequireCreateKeepsExisting(t, &other,
		func(a *agentdomain.Agent) error { return f.Repository.Create(ctx, a) },
		func() (*agentdomain.Agent, error) { return f.Repository.FindByID(ctx, f.TenantID, f.Agent.ID) })
	// 確認の要求は本文の Agent の ID をそのまま渡す。urn 形式は PostgreSQL の uuid 型が
	// 受け付けないので、照会の失敗ではなく存在しない Agent として返す。
	for _, prefix := range []string{"urn:uuid:", "URN:UUID:"} {
		if got, err := f.Repository.FindByID(ctx, f.TenantID, prefix+f.Agent.ID); err != nil || got != nil {
			t.Fatalf("FindByID(%s<id>) = (%+v, %v), want a missing agent", prefix, got, err)
		}
	}
	byClient, err := f.Repository.FindByClientID(ctx, f.TenantID, "00000000-0000-0000-0000-0000000000ff")
	if err != nil || byClient != nil {
		t.Fatalf("FindByClientID missing = (%+v, %v)", byClient, err)
	}
	// Client ID Metadata Document のクライアントは、URL を client_id に使う。
	const urlClientID = "https://client.example/metadata.json"
	f.SeedClient(t, urlClientID)
	binding := agentdomain.AgentCredentialBinding{AgentID: f.Agent.ID, ClientID: urlClientID, CreatedAt: f.Agent.CreatedAt}
	if added, err := f.Repository.AddBinding(ctx, &binding); err != nil || !added {
		t.Fatalf("AddBinding(URL client) = (%v, %v)", added, err)
	}
	testing_invariants.RequireRejected(t, binding,
		func(b *agentdomain.AgentCredentialBinding) error {
			_, err := f.Repository.AddBinding(ctx, b)
			return err
		},
		func() (*agentdomain.AgentCredentialBinding, error) {
			got, err := f.Repository.ListBindings(ctx, f.TenantID, f.Agent.ID)
			if err != nil || len(got) != 1 {
				return nil, err
			}
			return got[0], nil
		})
	if bound, err := f.Repository.FindByClientID(ctx, f.TenantID, urlClientID); err != nil || bound == nil || bound.ID != f.Agent.ID {
		t.Fatalf("FindByClientID(URL client) = (%+v, %v), want the bound agent", bound, err)
	}
	all, err := f.Repository.ListAll(ctx, f.TenantID)
	if err != nil || len(all) != 1 || all[0].ID != f.Agent.ID {
		t.Fatalf("ListAll = (%+v, %v)", all, err)
	}
	updated := *f.Agent
	updated.Name = "updated-agent"
	updated.UpdatedAt = updated.UpdatedAt.Add(time.Minute)
	if err := testing_put.Agent(ctx, f.Repository, &updated); err != nil {
		t.Fatalf("Save update: %v", err)
	}

	// 所有者を Group へ移すと、User の所有者は残らない。
	grouped := updated
	grouped.OwnerUserID, grouped.OwnerGroupID = "", "00000000-0000-4000-8000-0000000000aa"
	if err := testing_put.Agent(ctx, f.Repository, &grouped); err != nil {
		t.Fatalf("Save group owner: %v", err)
	}
	if got, err := f.Repository.FindByID(ctx, f.TenantID, f.Agent.ID); err != nil || got == nil || got.OwnerUserID != "" || got.OwnerGroupID != grouped.OwnerGroupID {
		t.Fatalf("group owned agent = (%+v, %v)", got, err)
	}
	if err := testing_put.Agent(ctx, f.Repository, &updated); err != nil {
		t.Fatalf("Save user owner: %v", err)
	}

	// Update は呼び出し側が先に読んだ値ではなく、保存先の最新の値に変更を当てる。
	described := "described by Update"
	afterUpdate, err := f.Repository.Update(ctx, f.TenantID, f.Agent.ID, func(latest *agentdomain.Agent) (bool, error) {
		if latest.Name != "updated-agent" {
			t.Errorf("Update received name %q, want the latest saved name", latest.Name)
		}
		latest.Description = &described
		return true, nil
	})
	if err != nil || afterUpdate == nil {
		t.Fatalf("Update = (%+v, %v)", afterUpdate, err)
	}
	if got, err := f.Repository.FindByID(ctx, f.TenantID, f.Agent.ID); err != nil || got == nil ||
		got.Name != "updated-agent" || got.Description == nil || *got.Description != described {
		t.Fatalf("FindByID after Update = (%+v, %v)", got, err)
	}
	if _, err := f.Repository.Update(ctx, f.TenantID, f.Agent.ID, func(latest *agentdomain.Agent) (bool, error) {
		latest.Name = "discarded"
		return false, nil
	}); err != nil {
		t.Fatalf("Update without change: %v", err)
	}
	if got, err := f.Repository.FindByID(ctx, f.TenantID, f.Agent.ID); err != nil || got == nil || got.Name != "updated-agent" {
		t.Fatalf("Update without change saved: (%+v, %v)", got, err)
	}
	called := false
	if missing, err := f.Repository.Update(ctx, f.TenantID, "00000000-0000-0000-0000-0000000000fe", func(*agentdomain.Agent) (bool, error) {
		called = true
		return true, nil
	}); err != nil || missing != nil || called {
		t.Fatalf("Update of a missing agent = (%+v, %v, called=%v)", missing, err, called)
	}

	if err := f.Repository.Delete(ctx, f.TenantID, f.Agent.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if got, err := f.Repository.FindByID(ctx, f.TenantID, f.Agent.ID); err != nil || got != nil {
		t.Fatalf("FindByID after delete = (%+v, %v)", got, err)
	}
	t.Run("previous page and total are scoped to the tenant", func(t *testing.T) { agentListContract(t, f) })
}

//spec:covers REQ-SYSTEM-025, REQ-SYSTEM-026: Agent 一覧の件数と前ページは指定テナント内の行だけで決まる。
func agentListContract(t *testing.T, f Fixture) {
	t.Helper()
	ctx := t.Context()
	rows := make([]agentdomain.Agent, 0, 3)
	for _, name := range []string{"alpha", "bravo", "charlie"} {
		id, err := spec.NewUUIDv4()
		if err != nil {
			t.Fatal(err)
		}
		row := *f.Agent
		row.ID, row.Name = id, name
		if err := f.Repository.Create(ctx, &row); err != nil {
			t.Fatal(err)
		}
		rows = append(rows, row)
	}
	if count, err := f.Repository.Count(ctx, f.TenantID); err != nil || count != 3 {
		t.Fatalf("Count = (%d, %v), want 3", count, err)
	}
	page, err := f.Repository.ListPageBefore(ctx, f.TenantID, rows[2].Name, rows[2].ID, 1)
	if err != nil || len(page) != 1 || page[0].ID != rows[1].ID {
		t.Fatalf("ListPageBefore = (%+v, %v), want bravo", page, err)
	}
	const otherTenant = "00000000-0000-4000-8000-ffffffffffff"
	if count, err := f.Repository.Count(ctx, otherTenant); err != nil || count != 0 {
		t.Fatalf("other tenant Count = (%d, %v), want 0", count, err)
	}
	if page, err := f.Repository.ListPageBefore(ctx, otherTenant, rows[2].Name, rows[2].ID, 1); err != nil || len(page) != 0 {
		t.Fatalf("other tenant ListPageBefore = (%+v, %v), want empty", page, err)
	}
}
