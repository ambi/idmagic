package testing_contract

import (
	"errors"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/shared/testing_invariants"
	workloaddomain "github.com/ambi/idmagic/idmagic/workloadidentity/domain"
	workloadports "github.com/ambi/idmagic/idmagic/workloadidentity/internal/ports"
)

type WAGAgentLinkFixture struct {
	Repository                                                   workloadports.WAGRepository
	TenantA, TenantB, ProviderID, AgentID, OtherAgentID, Missing string
	LinkIDs                                                      [4]string
	Now                                                          time.Time
}

// RunWAGAgentLinks は、対応付けの一意性、テナント境界、部分更新と、変更が発行元の設定バージョンを
// 進めて古い判断での発行を止めることを、保存先によらず確かめる。
func RunWAGAgentLinks(t *testing.T, f WAGAgentLinkFixture) {
	t.Helper()
	ctx := t.Context()
	settings, err := f.Repository.SetEnabled(ctx, f.TenantA, true)
	if err != nil {
		t.Fatal(err)
	}
	links := workloaddomain.WAGProvider{
		ID: f.ProviderID, TenantID: f.TenantA, Name: "links", Issuer: "https://links.example.test", Profile: workloaddomain.WAGProfileGeneric,
		IdentityClaim: "sub", Enabled: true, Revision: 1,
	}
	if err := f.Repository.Create(ctx, links); err != nil {
		t.Fatal(err)
	}
	load := func() (*workloaddomain.WAGProvider, error) { return f.Repository.Find(ctx, f.TenantA, f.ProviderID) }
	testing_invariants.RequireRejected(t, links,
		func(p *workloaddomain.WAGProvider) error { return f.Repository.Create(ctx, *p) }, load)
	testing_invariants.RequireRejected(t, links,
		func(p *workloaddomain.WAGProvider) error { _, err := f.Repository.Update(ctx, *p); return err }, load)
	revision := func() int64 {
		t.Helper()
		provider, err := f.Repository.Find(ctx, f.TenantA, f.ProviderID)
		if err != nil || provider == nil || provider.IdentityClaim != "sub" {
			t.Fatalf("provider = (%+v, %v)", provider, err)
		}
		return provider.Revision
	}
	link := func(id string, subject *string, claims *[]workloaddomain.WAGClaimMatch) workloaddomain.WAGAgentLink {
		t.Helper()
		value, err := workloaddomain.NewWAGAgentLink(subject, claims)
		if err != nil {
			t.Fatal(err)
		}
		value.ID, value.TenantID, value.ProviderID, value.AgentID = id, f.TenantA, f.ProviderID, f.AgentID
		value.CreatedAt, value.UpdatedAt = f.Now, f.Now
		return value
	}
	individual := link(f.LinkIDs[0], new("worker-1"), nil)
	condition := link(f.LinkIDs[1], nil, &[]workloaddomain.WAGClaimMatch{{Name: "team", Value: "a"}, {Name: "env", Value: "prod"}})
	for i, value := range []workloaddomain.WAGAgentLink{individual, condition} {
		if found, err := f.Repository.CreateLink(ctx, value); !found || err != nil {
			t.Fatalf("create %d = (%v, %v)", i, found, err)
		}
		if got := revision(); got != int64(i+2) {
			t.Fatalf("revision after create %d = %d", i, got)
		}
	}
	for name, duplicate := range map[string]workloaddomain.WAGAgentLink{
		"subject":   link(f.LinkIDs[2], new("worker-1"), nil),
		"condition": link(f.LinkIDs[2], nil, &[]workloaddomain.WAGClaimMatch{{Name: "env", Value: "prod"}, {Name: "team", Value: "a"}}),
	} {
		if _, err := f.Repository.CreateLink(ctx, duplicate); !errors.Is(err, workloaddomain.ErrWAGAgentLinkConflict) {
			t.Fatalf("duplicate %s: %v", name, err)
		}
	}
	if got := revision(); got != 3 {
		t.Fatalf("a refused link advanced the revision to %d", got)
	}
	foreign := link(f.LinkIDs[3], new("worker-9"), nil)
	foreign.TenantID = f.TenantB
	if found, err := f.Repository.CreateLink(ctx, foreign); found || err != nil {
		t.Fatalf("another tenant's provider = (%v, %v)", found, err)
	}

	matching, err := f.Repository.LinksForSubject(ctx, f.TenantA, f.ProviderID, "worker-2")
	if err != nil || len(matching) != 1 || matching[0].ID != condition.ID || len(matching[0].Claims) != 2 {
		t.Fatalf("links for an unregistered subject = (%+v, %v)", matching, err)
	}
	if matching, err = f.Repository.LinksForSubject(ctx, f.TenantA, f.ProviderID, "worker-1"); err != nil || len(matching) != 2 {
		t.Fatalf("links for the registered subject = (%+v, %v)", matching, err)
	}
	for name, tc := range map[string]struct {
		tenant string
		filter workloadports.WAGAgentLinkFilter
		want   int
	}{
		"all":            {f.TenantA, workloadports.WAGAgentLinkFilter{}, 2},
		"provider":       {f.TenantA, workloadports.WAGAgentLinkFilter{ProviderID: f.ProviderID}, 2},
		"agent":          {f.TenantA, workloadports.WAGAgentLinkFilter{AgentID: f.AgentID}, 2},
		"another agent":  {f.TenantA, workloadports.WAGAgentLinkFilter{AgentID: f.OtherAgentID}, 0},
		"not an id":      {f.TenantA, workloadports.WAGAgentLinkFilter{ProviderID: "unknown"}, 0},
		"another tenant": {f.TenantB, workloadports.WAGAgentLinkFilter{}, 0},
	} {
		if links, err := f.Repository.ListLinks(ctx, tc.tenant, tc.filter); err != nil || len(links) != tc.want {
			t.Fatalf("%s: (%+v, %v)", name, links, err)
		}
	}

	grant := workloaddomain.VerifiedWAG{
		TenantID: f.TenantA, ProviderID: f.ProviderID, ProviderRevision: revision(), SettingsRevision: settings.Revision,
		ExternalSubject: "worker-1", JTI: "before-the-change", ExpiresAt: f.Now.Add(time.Minute),
	}
	later := f.Now.Add(time.Second)
	disabled, err := f.Repository.UpdateLink(ctx, f.TenantA, individual.ID, workloadports.WAGAgentLinkUpdate{Enabled: new(false)}, later)
	if err != nil || disabled == nil || disabled.Enabled || disabled.AgentID != f.AgentID || !disabled.UpdatedAt.Equal(later) || !disabled.CreatedAt.Equal(f.Now) {
		t.Fatalf("disable = (%+v, %v)", disabled, err)
	}
	if result, err := f.Repository.CommitRedemption(ctx, grant, f.Now); err != nil || result != workloaddomain.WAGTrustChanged {
		t.Fatalf("commit with the link from before the change = (%q, %v)", result, err)
	}
	moved, err := f.Repository.UpdateLink(ctx, f.TenantA, individual.ID, workloadports.WAGAgentLinkUpdate{AgentID: &f.OtherAgentID}, later)
	if err != nil || moved == nil || moved.Enabled || moved.AgentID != f.OtherAgentID {
		t.Fatalf("move = (%+v, %v)", moved, err)
	}
	for _, id := range []string{f.Missing, "not-an-id"} {
		if missing, err := f.Repository.UpdateLink(ctx, f.TenantA, id, workloadports.WAGAgentLinkUpdate{Enabled: new(true)}, later); missing != nil || err != nil {
			t.Fatalf("update a missing link = (%+v, %v)", missing, err)
		}
	}
	if leaked, err := f.Repository.DeleteLink(ctx, f.TenantB, individual.ID); leaked != nil || err != nil {
		t.Fatalf("delete from another tenant = (%+v, %v)", leaked, err)
	}
	before := revision()
	if deleted, err := f.Repository.DeleteLink(ctx, f.TenantA, individual.ID); err != nil || deleted == nil || deleted.AgentID != f.OtherAgentID {
		t.Fatalf("delete = (%+v, %v)", deleted, err)
	}
	if got := revision(); got != before+1 {
		t.Fatalf("revision after delete = %d, want %d", got, before+1)
	}
	if deleted, err := f.Repository.DeleteLink(ctx, f.TenantA, individual.ID); deleted != nil || err != nil {
		t.Fatalf("delete twice = (%+v, %v)", deleted, err)
	}
}
