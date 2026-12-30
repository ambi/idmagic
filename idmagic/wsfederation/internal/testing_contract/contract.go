// Package testing_contract defines the shared WS-Federation persistence contract.
package testing_contract

import (
	"context"
	"errors"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/shared/testing_invariants"
	wsfeddomain "github.com/ambi/idmagic/idmagic/wsfederation/domain"
	wsfedports "github.com/ambi/idmagic/idmagic/wsfederation/ports"
)

type Fixture struct {
	Repository wsfedports.WsFedRelyingPartyRepository
	TenantA    string
	TenantB    string
	Now        time.Time
}

type NewFixture func(t *testing.T) Fixture

func Run(t *testing.T, newFixture NewFixture) {
	t.Helper()
	f := newFixture(t)
	ctx := context.Background()
	if got, err := f.Repository.FindByWtrealm(ctx, f.TenantA, "missing"); err != nil || got != nil {
		t.Fatalf("missing FindByWtrealm = (%+v, %v)", got, err)
	}
	rp := &wsfeddomain.WsFedRelyingParty{
		TenantID: f.TenantA, Wtrealm: "urn:example:rp", DisplayName: "Example RP",
		ReplyURLs: []string{"https://rp.example/callback"}, Audience: "urn:example:audience",
		TokenType: wsfeddomain.TokenTypeSAML11, CreatedAt: f.Now, UpdatedAt: f.Now,
		UsernameTokenIdentifier: &wsfeddomain.UsernameTokenIdentifier{AttributeKey: "ad_upn", ConnectorID: "directory"},
	}
	if err := f.Repository.Create(ctx, rp); err != nil {
		t.Fatalf("Create: %v", err)
	}
	got, err := f.Repository.FindByWtrealm(ctx, f.TenantA, rp.Wtrealm)
	if err != nil || got == nil || got.DisplayName != rp.DisplayName || len(got.ReplyURLs) != 1 {
		t.Fatalf("FindByWtrealm = (%+v, %v), want round trip", got, err)
	}
	if got.UsernameTokenIdentifier == nil || *got.UsernameTokenIdentifier != *rp.UsernameTokenIdentifier {
		t.Fatalf("identifier round trip: %+v", got.UsernameTokenIdentifier)
	}
	create := func(r *wsfeddomain.WsFedRelyingParty) error { return f.Repository.Create(ctx, r) }
	load := func() (*wsfeddomain.WsFedRelyingParty, error) {
		return f.Repository.FindByWtrealm(ctx, f.TenantA, rp.Wtrealm)
	}
	testing_invariants.RequireRejected(t, *rp, create, load)
	recreated := *rp
	recreated.DisplayName = "Recreated"
	testing_invariants.RequireCreateKeepsExisting(t, &recreated, func(r *wsfeddomain.WsFedRelyingParty) error {
		err := create(r)
		if !errors.Is(err, wsfedports.ErrRelyingPartyAlreadyRegistered) {
			t.Errorf("登録済みの wtrealm の Create = %v, want ErrRelyingPartyAlreadyRegistered", err)
		}
		return err
	}, load)
	if leaked, err := f.Repository.FindByWtrealm(ctx, f.TenantB, rp.Wtrealm); err != nil || leaked != nil {
		t.Fatalf("other tenant FindByWtrealm = (%+v, %v)", leaked, err)
	}
	second := *rp
	second.Wtrealm = "urn:example:second"
	if err := f.Repository.Create(ctx, &second); err != nil {
		t.Fatalf("Create second: %v", err)
	}
	list, err := f.Repository.ListAll(ctx, f.TenantA)
	if err != nil || len(list) != 2 || list[0].Wtrealm != rp.Wtrealm || list[1].Wtrealm != second.Wtrealm {
		t.Fatalf("ListAll = (%+v, %v), want stable wtrealm order", list, err)
	}
	if err := f.Repository.Delete(ctx, f.TenantA, rp.Wtrealm); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if got, err := f.Repository.FindByWtrealm(ctx, f.TenantA, rp.Wtrealm); err != nil || got != nil {
		t.Fatalf("Find after Delete = (%+v, %v)", got, err)
	}
	runUpdate(t, f, second)
}

// runUpdate は、Update が最新の RP を読み直して結果を当て、失敗では変えず、同時の更新を失わないことを確かめる。
func runUpdate(t *testing.T, f Fixture, stored wsfeddomain.WsFedRelyingParty) {
	t.Helper()
	ctx := context.Background()
	if err := f.Repository.Update(ctx, f.TenantA, "missing", func(rp *wsfeddomain.WsFedRelyingParty) (wsfedports.RelyingPartyOutcome, error) {
		if rp != nil {
			t.Fatalf("Update of a missing RP passed %+v", rp)
		}
		return wsfedports.RelyingPartyUnchanged, nil
	}); err != nil {
		t.Fatalf("Update missing: %v", err)
	}
	if err := f.Repository.Update(ctx, f.TenantB, stored.Wtrealm, func(rp *wsfeddomain.WsFedRelyingParty) (wsfedports.RelyingPartyOutcome, error) {
		if rp != nil {
			t.Fatalf("Update in another tenant read %+v", rp)
		}
		return wsfedports.RelyingPartyUnchanged, nil
	}); err != nil {
		t.Fatalf("Update other tenant: %v", err)
	}

	refused := errors.New("refused")
	if err := f.Repository.Update(ctx, f.TenantA, stored.Wtrealm, func(rp *wsfeddomain.WsFedRelyingParty) (wsfedports.RelyingPartyOutcome, error) {
		rp.DisplayName = "must not be saved"
		return wsfedports.RelyingPartySaved, refused
	}); !errors.Is(err, refused) {
		t.Fatalf("Update with an error = %v, want the change's error", err)
	}
	if got, err := f.Repository.FindByWtrealm(ctx, f.TenantA, stored.Wtrealm); err != nil || got == nil || got.DisplayName != stored.DisplayName {
		t.Fatalf("Find after a refused Update = (%+v, %v), want unchanged", got, err)
	}

	// 同時の更新は、それぞれが直前の更新の結果を読み直すので、一つも失われない。
	const writers = 8
	var wg sync.WaitGroup
	errs := make(chan error, writers)
	for range writers {
		wg.Go(func() {
			errs <- f.Repository.Update(ctx, f.TenantA, stored.Wtrealm, func(rp *wsfeddomain.WsFedRelyingParty) (wsfedports.RelyingPartyOutcome, error) {
				rp.ReplyURLs = append(rp.ReplyURLs, "https://rp.example/callback/"+strconv.Itoa(len(rp.ReplyURLs)))
				return wsfedports.RelyingPartySaved, nil
			})
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent Update: %v", err)
		}
	}
	got, err := f.Repository.FindByWtrealm(ctx, f.TenantA, stored.Wtrealm)
	if err != nil || got == nil || len(got.ReplyURLs) != len(stored.ReplyURLs)+writers {
		t.Fatalf("Find after concurrent Updates = (%+v, %v), want %d reply URLs", got, err, len(stored.ReplyURLs)+writers)
	}
	if got.UsernameTokenIdentifier == nil || *got.UsernameTokenIdentifier != *stored.UsernameTokenIdentifier {
		t.Fatalf("concurrent update changed identifier: %+v", got.UsernameTokenIdentifier)
	}

	if err := f.Repository.Update(ctx, f.TenantA, stored.Wtrealm, func(*wsfeddomain.WsFedRelyingParty) (wsfedports.RelyingPartyOutcome, error) {
		return wsfedports.RelyingPartyDeleted, nil
	}); err != nil {
		t.Fatalf("Update delete: %v", err)
	}
	if got, err := f.Repository.FindByWtrealm(ctx, f.TenantA, stored.Wtrealm); err != nil || got != nil {
		t.Fatalf("Find after an Update delete = (%+v, %v)", got, err)
	}
}

// EntraFixture は、Entra の連携の保存の契約の準備である。NewApplication は、テナントに Microsoft 365 の
// Application を作って ID を返す。Insert は、Application の登録が作るドメインのない連携を保存する。
type EntraFixture struct {
	Repository     wsfedports.WsFedRelyingPartyRepository
	TenantA        string
	TenantB        string
	Now            time.Time
	NewApplication func(t *testing.T, tenantID string) string
	Insert         func(t *testing.T, rp *wsfeddomain.WsFedRelyingParty) error
}

// RunEntra は、Entra の連携がアプリごとに保存され、同じ realm の通常の RP と混ざらず、ほかのテナントから
// 読めず、UpdateEntra がほかのアプリの連携を渡して対象だけを保存し、Entra のテナントごとに一つに限られる
// ことを確かめる。
func RunEntra(t *testing.T, newFixture func(t *testing.T) EntraFixture) {
	t.Helper()
	f := newFixture(t)
	ctx := context.Background()
	const tenantX, tenantY = "0f1e2d3c-4b5a-6978-8796-a5b4c3d2e1f0", "1a2b3c4d-5e6f-4a7b-8c9d-0e1f2a3b4c5d"
	appA, appB := f.NewApplication(t, f.TenantA), f.NewApplication(t, f.TenantA)
	if got, err := f.Repository.FindEntra(ctx, f.TenantA, appA); err != nil || got != nil {
		t.Fatalf("missing FindEntra = (%+v, %v)", got, err)
	}
	for app, entraTenant := range map[string]string{appA: tenantX, appB: tenantY} {
		if err := f.Insert(t, wsfeddomain.NewEntraRelyingParty(f.TenantA, app, entraTenant, f.Now)); err != nil {
			t.Fatalf("Insert %s: %v", app, err)
		}
	}
	other := f.NewApplication(t, f.TenantA)
	if err := f.Insert(t, wsfeddomain.NewEntraRelyingParty(f.TenantA, other, tenantX, f.Now)); !errors.Is(err, wsfeddomain.ErrEntraTenantInUse) {
		t.Fatalf("Insert for an Entra tenant in use = %v, want ErrEntraTenantInUse", err)
	}
	got, err := f.Repository.FindEntra(ctx, f.TenantA, appA)
	if err != nil || got == nil || got.ApplicationID != appA || got.Wtrealm != wsfeddomain.EntraRealm || got.EntraProfile == nil ||
		got.EntraProfile.EntraTenantID != tenantX {
		t.Fatalf("FindEntra = (%+v, %v), want the federation of application A", got, err)
	}
	if plain, err := f.Repository.FindByWtrealm(ctx, f.TenantA, wsfeddomain.EntraRealm); err != nil || plain != nil {
		t.Fatalf("FindByWtrealm of the Entra realm = (%+v, %v), want no plain relying party", plain, err)
	}
	if leaked, err := f.Repository.FindEntra(ctx, f.TenantB, appA); err != nil || leaked != nil {
		t.Fatalf("other tenant FindEntra = (%+v, %v)", leaked, err)
	}
	if list, err := f.Repository.ListAll(ctx, f.TenantA); err != nil || len(list) != 2 {
		t.Fatalf("ListAll = (%+v, %v), want both federations", list, err)
	}

	refused := errors.New("refused")
	if err := f.Repository.UpdateEntra(ctx, f.TenantA, appA, func(rp *wsfeddomain.WsFedRelyingParty, others []*wsfeddomain.WsFedRelyingParty) (wsfedports.RelyingPartyOutcome, error) {
		if rp == nil || rp.ApplicationID != appA || len(others) != 1 || others[0].ApplicationID != appB {
			t.Fatalf("UpdateEntra passed rp=%+v others=%+v, want A and the other application B", rp, others)
		}
		addContoso(t, rp)
		return wsfedports.RelyingPartySaved, refused
	}); !errors.Is(err, refused) {
		t.Fatalf("UpdateEntra with an error = %v, want the change's error", err)
	}
	if got, err := f.Repository.FindEntra(ctx, f.TenantA, appA); err != nil || got == nil || len(got.EntraProfile.Domains) != 0 {
		t.Fatalf("FindEntra after a refused UpdateEntra = (%+v, %v), want unchanged", got, err)
	}
	if err := f.Repository.UpdateEntra(ctx, f.TenantA, appA, func(rp *wsfeddomain.WsFedRelyingParty, _ []*wsfeddomain.WsFedRelyingParty) (wsfedports.RelyingPartyOutcome, error) {
		addContoso(t, rp)
		rp.UsernameTokenIdentifier = &wsfeddomain.UsernameTokenIdentifier{AttributeKey: "ad_upn", ConnectorID: "directory"}
		return wsfedports.RelyingPartySaved, nil
	}); err != nil {
		t.Fatalf("UpdateEntra: %v", err)
	}
	if got, err := f.Repository.FindEntra(ctx, f.TenantA, appA); err != nil || got == nil || len(got.EntraProfile.Domains) != 1 ||
		got.EntraProfile.Domains[0].EntraTenantID != tenantX || got.UsernameTokenIdentifier == nil || got.UsernameTokenIdentifier.AttributeKey != "ad_upn" || got.UsernameTokenIdentifier.ConnectorID != "directory" {
		t.Fatalf("FindEntra after UpdateEntra = (%+v, %v), want contoso.com with the tenant of A", got, err)
	}
	saved, err := f.Repository.FindEntra(ctx, f.TenantA, appA)
	if err != nil || saved == nil {
		t.Fatalf("FindEntra = (%+v, %v)", saved, err)
	}
	testing_invariants.RequireRejected(t, *saved,
		func(broken *wsfeddomain.WsFedRelyingParty) error {
			return f.Repository.UpdateEntra(ctx, f.TenantA, appA, func(rp *wsfeddomain.WsFedRelyingParty, _ []*wsfeddomain.WsFedRelyingParty) (wsfedports.RelyingPartyOutcome, error) {
				*rp = *broken
				return wsfedports.RelyingPartySaved, nil
			})
		},
		func() (*wsfeddomain.WsFedRelyingParty, error) { return f.Repository.FindEntra(ctx, f.TenantA, appA) })
	testing_invariants.RequireUpdateLocksRow(t, func(during func()) error {
		return f.Repository.UpdateEntra(ctx, f.TenantA, appA, func(*wsfeddomain.WsFedRelyingParty, []*wsfeddomain.WsFedRelyingParty) (wsfedports.RelyingPartyOutcome, error) {
			during()
			return wsfedports.RelyingPartySaved, nil
		})
	})
	if got, err := f.Repository.FindEntra(ctx, f.TenantA, appB); err != nil || got == nil || len(got.EntraProfile.Domains) != 0 || got.UsernameTokenIdentifier != nil {
		t.Fatalf("application B after updating A = (%+v, %v), want unchanged", got, err)
	}
	if err := f.Repository.UpdateEntra(ctx, f.TenantA, other, func(rp *wsfeddomain.WsFedRelyingParty, others []*wsfeddomain.WsFedRelyingParty) (wsfedports.RelyingPartyOutcome, error) {
		if rp != nil || len(others) != 2 {
			t.Fatalf("UpdateEntra of an application without a federation passed rp=%+v others=%d", rp, len(others))
		}
		return wsfedports.RelyingPartyUnchanged, nil
	}); err != nil {
		t.Fatalf("UpdateEntra without a federation: %v", err)
	}

	// ドメインが残る連携は消さない。
	if err := f.Repository.DeleteEntra(ctx, f.TenantA, appA); !errors.Is(err, wsfeddomain.ErrEntraFederationDomainsRemain) {
		t.Fatalf("DeleteEntra with a domain = %v, want ErrEntraFederationDomainsRemain", err)
	}
	if got, err := f.Repository.FindEntra(ctx, f.TenantA, appA); err != nil || got == nil || len(got.EntraProfile.Domains) != 1 {
		t.Fatalf("FindEntra after a refused DeleteEntra = (%+v, %v), want kept with its domain", got, err)
	}
	if err := f.Repository.UpdateEntra(ctx, f.TenantA, appA, func(rp *wsfeddomain.WsFedRelyingParty, _ []*wsfeddomain.WsFedRelyingParty) (wsfedports.RelyingPartyOutcome, error) {
		rp.EntraProfile.Domains = nil
		return wsfedports.RelyingPartySaved, nil
	}); err != nil {
		t.Fatalf("UpdateEntra removing the domain: %v", err)
	}
	if err := f.Repository.DeleteEntra(ctx, f.TenantA, appA); err != nil {
		t.Fatalf("DeleteEntra: %v", err)
	}
	if err := f.Repository.DeleteEntra(ctx, f.TenantA, appA); err != nil {
		t.Fatalf("repeated DeleteEntra: %v", err)
	}
	if got, err := f.Repository.FindEntra(ctx, f.TenantA, appA); err != nil || got != nil {
		t.Fatalf("FindEntra after DeleteEntra = (%+v, %v)", got, err)
	}
	if got, err := f.Repository.FindEntra(ctx, f.TenantA, appB); err != nil || got == nil {
		t.Fatalf("application B after deleting A = (%+v, %v), want kept", got, err)
	}
	// 消した連携の Entra のテナントは、ほかのアプリが使える。
	if err := f.Insert(t, wsfeddomain.NewEntraRelyingParty(f.TenantA, other, tenantX, f.Now)); err != nil {
		t.Fatalf("Insert for a released Entra tenant: %v", err)
	}
}

// addContoso は、連携に contoso.com の組を足す。
func addContoso(t *testing.T, rp *wsfeddomain.WsFedRelyingParty) {
	t.Helper()
	profile, _, err := rp.EntraProfile.WithDomain(wsfeddomain.EntraDomainFederation{Domain: "contoso.com", IssuerURI: "urn:contoso"}, wsfeddomain.DefaultEntraSourceAnchorAttr)
	if err != nil {
		t.Fatal(err)
	}
	rp.EntraProfile = &profile
}
