package usecases

import (
	"context"
	"testing"
	"time"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	dbpg "github.com/ambi/idmagic/idmagic/tenancy/internal/db_postgres"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

// tenantChangedAfterLoad は、操作がテナントを読んだ直後に、別の操作を一度だけ確定させる。
type tenantChangedAfterLoad struct {
	tenantports.TenantRepository
	commit func()
}

func (r *tenantChangedAfterLoad) fire() {
	if commit := r.commit; commit != nil {
		r.commit = nil
		commit()
	}
}

func (r *tenantChangedAfterLoad) FindByID(ctx context.Context, id string) (*tenancydomain.Tenant, error) {
	tenant, err := r.TenantRepository.FindByID(ctx, id)
	r.fire()
	return tenant, err
}

// Update は行を固定して読むので、割り込む操作は固定の前に確定させる。
func (r *tenantChangedAfterLoad) Update(ctx context.Context, id string, change func(*tenancydomain.Tenant) (*tenancydomain.Tenant, error)) (*tenancydomain.Tenant, error) {
	r.fire()
	return r.TenantRepository.Update(ctx, id, change)
}

//spec:covers REQ-TENANCY-011: テナントの無効化、再有効化、正規ロケーションの変更、設定の更新が、同時に確定した互いの結果を取り消さないこと。
func TestTenantOperationsKeepAConcurrentChange(t *testing.T) {
	now := time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC)
	type operation = func(context.Context, tenantports.TenantRepository, string) error
	setDisabled := func(disabled bool) operation {
		return func(ctx context.Context, repo tenantports.TenantRepository, id string) error {
			_, err := SetDisabled(ctx, repo, id, disabled, now)
			return err
		}
	}
	subdomain := func(ctx context.Context, repo tenantports.TenantRepository, id string) error {
		_, err := SetEndpointStyle(ctx, repo, id, tenancydomain.TenantEndpointStyleSubdomain, "idp.example", now)
		return err
	}
	rename := func(ctx context.Context, repo tenantports.TenantRepository, id string) error {
		name := "Renamed"
		_, err := Update(ctx, repo, id, UpdateInput{DisplayName: &name}, PolicyFloor{}, now)
		return err
	}
	const active, disabled = tenancydomain.TenantStatusActive, tenancydomain.TenantStatusDisabled
	const path, sub = tenancydomain.TenantEndpointStylePath, tenancydomain.TenantEndpointStyleSubdomain
	for name, tc := range map[string]struct {
		disabled              bool
		operation, concurrent operation
		wantName              string
		wantStatus            tenancydomain.TenantStatus
		wantStyle             tenancydomain.TenantEndpointStyle
	}{
		"正規ロケーションの変更と無効化": {false, subdomain, setDisabled(true), "Acme", disabled, sub},
		"無効化と正規ロケーションの変更": {false, setDisabled(true), subdomain, "Acme", disabled, sub},
		"無効化と設定の更新":       {false, setDisabled(true), rename, "Renamed", disabled, path},
		"再有効化と設定の更新":      {true, setDisabled(false), rename, "Renamed", active, path},
		"設定の更新と無効化":       {false, rename, setDisabled(true), "Renamed", disabled, path},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := t.Context()
			repo := &dbpg.TenantRepository{Pool: rows.DB(t)}
			tenant, err := Create(ctx, repo, creatorFor(repo), "acme", "Acme", now)
			if err != nil {
				t.Fatal(err)
			}
			if tc.disabled {
				if _, err := SetDisabled(ctx, repo, tenant.ID, true, now); err != nil {
					t.Fatal(err)
				}
			}
			racing := &tenantChangedAfterLoad{repo, func() {
				if err := tc.concurrent(ctx, repo, tenant.ID); err != nil {
					t.Fatal(err)
				}
			}}
			if err := tc.operation(ctx, racing, tenant.ID); err != nil {
				t.Fatal(err)
			}
			got, err := repo.FindByID(ctx, tenant.ID)
			if err != nil || got == nil {
				t.Fatalf("FindByID = (%+v, %v)", got, err)
			}
			if got.DisplayName != tc.wantName || got.Status != tc.wantStatus || got.EndpointStyle != tc.wantStyle || (got.DisabledAt != nil) != (tc.wantStatus == disabled) {
				t.Fatalf("stored = %+v, want name=%q status=%q style=%q", got, tc.wantName, tc.wantStatus, tc.wantStyle)
			}
		})
	}
}
