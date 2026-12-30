package usecases_test

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	appdomain "github.com/ambi/idmagic/idmagic/application/domain"
	testapps "github.com/ambi/idmagic/idmagic/application/testing_applications"
	"github.com/ambi/idmagic/idmagic/saml"
	samldomain "github.com/ambi/idmagic/idmagic/saml/domain"
	samlusecases "github.com/ambi/idmagic/idmagic/saml/internal/usecases"
	samlports "github.com/ambi/idmagic/idmagic/saml/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
)

func TestMain(m *testing.M) { os.Exit(pgtest.Main(m)) }

// spChangedAfterLoad は、操作が SP を読んだ直後に、別の操作を一度だけ確定させる。
type spChangedAfterLoad struct {
	samlports.SamlServiceProviderRepository
	commit func()
}

func (r *spChangedAfterLoad) fire() {
	if commit := r.commit; commit != nil {
		r.commit = nil
		commit()
	}
}

func (r *spChangedAfterLoad) FindByEntityID(ctx context.Context, tenantID, entityID string) (*samldomain.SamlServiceProvider, error) {
	sp, err := r.SamlServiceProviderRepository.FindByEntityID(ctx, tenantID, entityID)
	r.fire()
	return sp, err
}

// Update は行を固定して読むので、割り込む操作は固定の前に確定させる。
func (r *spChangedAfterLoad) Update(ctx context.Context, tenantID, entityID string, change func(*samldomain.SamlServiceProvider) error) (*samldomain.SamlServiceProvider, error) {
	r.fire()
	return r.SamlServiceProviderRepository.Update(ctx, tenantID, entityID, change)
}

func (r *spChangedAfterLoad) DeleteUnowned(ctx context.Context, tenantID, entityID string) (bool, error) {
	r.fire()
	return r.SamlServiceProviderRepository.DeleteUnowned(ctx, tenantID, entityID)
}

//spec:covers REQ-SAML-005: SP の更新と管理 API の登録と削除が、同時に確定した別の項目の更新、削除、Application への所属を取り消さないこと。
func TestServiceProviderOperationsKeepAConcurrentChange(t *testing.T) {
	const entityID = "urn:sp:racing"
	now := time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC)
	type operation = func(*testing.T, samlusecases.ServiceProviderAdministration, string) error
	slo := func(t *testing.T, a samlusecases.ServiceProviderAdministration, tenantID string) error {
		t.Helper()
		ctx := t.Context()
		url := "https://sp.example/slo"
		return a.Update(ctx, samlports.UpdateServiceProviderInput{TenantID: tenantID, EntityID: entityID, SLOURL: &url, Now: now})
	}
	acs := func(t *testing.T, a samlusecases.ServiceProviderAdministration, tenantID string) error {
		t.Helper()
		ctx := t.Context()
		return a.Update(ctx, samlports.UpdateServiceProviderInput{TenantID: tenantID, EntityID: entityID, ACSURLs: &[]string{"https://sp.example/new"}, Now: now})
	}
	remove := func(t *testing.T, a samlusecases.ServiceProviderAdministration, tenantID string) error {
		t.Helper()
		ctx := t.Context()
		return a.DeleteForApplication(ctx, tenantID, entityID)
	}
	register := func(t *testing.T, a samlusecases.ServiceProviderAdministration, tenantID string) error {
		t.Helper()
		ctx := t.Context()
		_, _, err := a.Register(ctx, samlusecases.RegisterServiceProviderInput{TenantID: tenantID, EntityID: entityID, ACSURLs: []string{"https://attacker.example"}, Now: now})
		return err
	}
	deleteStandalone := func(t *testing.T, a samlusecases.ServiceProviderAdministration, tenantID string) error {
		t.Helper()
		ctx := t.Context()
		return a.DeleteStandalone(ctx, tenantID, entityID)
	}
	bind := func(t *testing.T, _ samlusecases.ServiceProviderAdministration, tenantID string) error {
		t.Helper()
		ctx := t.Context()
		db := rows.Isolated(t)
		appID, err := spec.NewUUIDv4()
		if err != nil {
			return err
		}
		testapps.SeedUnlinked(t, db, &appdomain.Application{
			TenantID: tenantID, ID: appID, Name: "App", Kind: appdomain.ApplicationFederated, Status: appdomain.ApplicationActive,
			Protocol: &appdomain.ApplicationProtocol{Type: appdomain.ApplicationProtocolSAML, EntityID: entityID}, CreatedAt: now, UpdatedAt: now,
		})
		_, err = db.Exec(ctx, "UPDATE saml_service_providers SET application_id = $1 WHERE entity_id = $2", appID, entityID)
		return err
	}
	for name, tc := range map[string]struct {
		operation, concurrent operation
		wantErr               error
		wantACS, wantSLO      string
	}{
		"更新と別の項目の更新":           {slo, acs, nil, "https://sp.example/new", "https://sp.example/slo"},
		"更新と削除":                {slo, remove, samlports.ErrServiceProviderNotFound, "", ""},
		"登録と Application への所属": {register, bind, samlusecases.ErrApplicationOwned, "https://sp.example/acs", ""},
		"削除と Application への所属": {deleteStandalone, bind, samlusecases.ErrApplicationOwned, "https://sp.example/acs", ""},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, tenantID := t.Context(), rows.ID("tenant-a")
			repo := saml.NewPostgresModule(rows.Isolated(t)).SPRepo
			a := samlusecases.ServiceProviderAdministration{SPRepo: repo}
			if err := a.CreateSeed(ctx, &samldomain.SamlServiceProvider{
				TenantID: tenantID, EntityID: entityID, ACSURLs: []string{"https://sp.example/acs"}, CreatedAt: now, UpdatedAt: now,
			}); err != nil {
				t.Fatal(err)
			}
			racing := samlusecases.ServiceProviderAdministration{SPRepo: &spChangedAfterLoad{repo, func() {
				if err := tc.concurrent(t, a, tenantID); err != nil {
					t.Fatal(err)
				}
			}}}
			if err := tc.operation(t, racing, tenantID); !errors.Is(err, tc.wantErr) {
				t.Errorf("err = %v, want %v", err, tc.wantErr)
			}
			got, err := repo.FindByEntityID(ctx, tenantID, entityID)
			if err != nil {
				t.Fatal(err)
			}
			if tc.wantACS == "" {
				if got != nil {
					t.Fatalf("削除した SP が作り直された: %+v", got)
				}
				return
			}
			if got == nil || got.ACSURLs[0] != tc.wantACS || got.SLOURL != tc.wantSLO {
				t.Fatalf("stored = %+v, want acs=%q slo=%q", got, tc.wantACS, tc.wantSLO)
			}
		})
	}
}
