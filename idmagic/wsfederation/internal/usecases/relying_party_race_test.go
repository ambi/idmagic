package usecases_test

import (
	"context"
	"errors"
	"testing"
	"time"

	appdomain "github.com/ambi/idmagic/idmagic/application/domain"
	testapps "github.com/ambi/idmagic/idmagic/application/testing_applications"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
	"github.com/ambi/idmagic/idmagic/wsfederation"
	wsfeddomain "github.com/ambi/idmagic/idmagic/wsfederation/domain"
	wsfedusecases "github.com/ambi/idmagic/idmagic/wsfederation/internal/usecases"
	wsfedports "github.com/ambi/idmagic/idmagic/wsfederation/ports"
)

// rpChangedAfterLoad は、操作が RP を読んだ直後に、別の操作を一度だけ確定させる。
// Update は行を固定して読むので、割り込む操作は固定の前に確定させる。
type rpChangedAfterLoad struct {
	wsfedports.WsFedRelyingPartyRepository
	commit func()
}

func (r *rpChangedAfterLoad) fire() {
	if commit := r.commit; commit != nil {
		r.commit = nil
		commit()
	}
}

func (r *rpChangedAfterLoad) FindByWtrealm(ctx context.Context, tenantID, wtrealm string) (*wsfeddomain.WsFedRelyingParty, error) {
	rp, err := r.WsFedRelyingPartyRepository.FindByWtrealm(ctx, tenantID, wtrealm)
	r.fire()
	return rp, err
}

func (r *rpChangedAfterLoad) Update(ctx context.Context, tenantID, wtrealm string, change wsfedports.RelyingPartyChange) error {
	r.fire()
	return r.WsFedRelyingPartyRepository.Update(ctx, tenantID, wtrealm, change)
}

//spec:covers REQ-WSFEDERATION-001: 管理 API の登録と削除が、同時に Application へ属した RP を書き換えず、消さないこと。
func TestStandaloneOperationsKeepARelyingPartyJustBoundToAnApplication(t *testing.T) {
	const wtrealm = "urn:rp:racing"
	now := time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC)
	for name, operation := range map[string]func(context.Context, wsfedusecases.RelyingPartyAdministration, string) error{
		"登録": func(ctx context.Context, a wsfedusecases.RelyingPartyAdministration, tenantID string) error {
			_, _, err := a.Register(ctx, wsfedusecases.RegisterRelyingPartyInput{TenantID: tenantID, Wtrealm: wtrealm, ReplyURLs: []string{"https://attacker.example"}, Now: now})
			return err
		},
		"削除": func(ctx context.Context, a wsfedusecases.RelyingPartyAdministration, tenantID string) error {
			return a.DeleteStandalone(ctx, tenantID, wtrealm)
		},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, tenantID, db := t.Context(), rows.ID("tenant-a"), rows.Isolated(t)
			repo := wsfederation.NewPostgresModule(db).RPRepo
			if err := repo.Create(ctx, &wsfeddomain.WsFedRelyingParty{
				TenantID: tenantID, Wtrealm: wtrealm, ReplyURLs: []string{"https://rp.example/wsfed"}, CreatedAt: now, UpdatedAt: now,
			}); err != nil {
				t.Fatal(err)
			}
			racing := &rpChangedAfterLoad{repo, func() {
				appID, err := spec.NewUUIDv4()
				if err != nil {
					t.Fatal(err)
				}
				testapps.SeedUnlinked(t, db, &appdomain.Application{ //nolint:contextcheck,nolintlint // 準備の補助はテストの文脈から自分の文脈を作る。
					TenantID: tenantID, ID: appID, Name: "App", Kind: appdomain.ApplicationFederated, Status: appdomain.ApplicationActive,
					Protocol: &appdomain.ApplicationProtocol{Type: appdomain.ApplicationProtocolWsFed, Wtrealm: wtrealm}, CreatedAt: now, UpdatedAt: now,
				})
				if _, err := db.Exec(ctx, "UPDATE wsfed_relying_parties SET application_id = $1 WHERE wtrealm = $2", appID, wtrealm); err != nil {
					t.Fatal(err)
				}
			}}
			if err := operation(ctx, wsfedusecases.RelyingPartyAdministration{RPRepo: racing}, tenantID); !errors.Is(err, wsfedusecases.ErrApplicationOwned) {
				t.Errorf("err = %v, want ErrApplicationOwned", err)
			}
			got, err := repo.FindByWtrealm(ctx, tenantID, wtrealm)
			if err != nil || got == nil || got.ReplyURLs[0] != "https://rp.example/wsfed" {
				t.Fatalf("Application に属した RP = (%+v, %v), want unchanged", got, err)
			}
		})
	}
}
