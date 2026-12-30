package application

import (
	"context"
	"errors"
	"testing"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
	"github.com/jackc/pgx/v5"

	appdomain "github.com/ambi/idmagic/idmagic/application/domain"
	appports "github.com/ambi/idmagic/idmagic/application/ports"
)

type failedPolicyApplicationLookup struct {
	appports.ApplicationRepository
	err error
}

func (r failedPolicyApplicationLookup) FindByID(context.Context, string, string) (*appdomain.Application, error) {
	return nil, r.err
}

//spec:covers REQ-APPLICATION-009: ポリシー管理へ同じテナントのアプリの実在だけを供給する。
func TestPolicyApplicationLookupKeepsTheTenantAndStoreFailure(t *testing.T) {
	unused := func(context.Context, pgx.Tx, string, string, string) error { return nil }
	module := NewPostgresModule(rows.Isolated(t), ProtocolLinkers{
		OIDC: unused, SAML: unused, WsFed: unused,
		PrepareWsFedDeletion: func(context.Context, pgx.Tx, string, string) error { return nil },
	})
	if err := module.Repo.Create(t.Context(), &appdomain.Application{
		TenantID: rows.ID("tenant-a"), ID: rows.ID("app-1"), Name: "Payroll",
		Kind: appdomain.ApplicationWeblink, Status: appdomain.ApplicationActive,
	}); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		tenant string
		id     string
		want   bool
	}{
		{tenant: rows.ID("tenant-a"), id: rows.ID("app-1"), want: true},
		{tenant: rows.ID("tenant-b"), id: rows.ID("app-1")},
		{tenant: rows.ID("tenant-a"), id: rows.ID("missing")},
	} {
		got, err := module.ApplicationExists(t.Context(), test.tenant, test.id)
		if err != nil || got != test.want {
			t.Fatalf("ApplicationExists(%q, %q) = %v, %v、期待値 %v, nil", test.tenant, test.id, got, err, test.want)
		}
	}
	if exists, err := (Module{}).ApplicationExists(t.Context(), rows.ID("tenant-a"), rows.ID("app-1")); exists || err != nil {
		t.Fatalf("保存先のない実在確認 = %v, %v、期待値 false, nil", exists, err)
	}
	lookupFailure := errors.New("lookup failed")
	failed := Module{Repo: failedPolicyApplicationLookup{err: lookupFailure}}
	if exists, err := failed.ApplicationExists(t.Context(), rows.ID("tenant-a"), rows.ID("app-1")); exists || !errors.Is(err, lookupFailure) {
		t.Fatalf("保存先の障害を伴う実在確認 = %v, %v、期待値 false, %v", exists, err, lookupFailure)
	}
}
