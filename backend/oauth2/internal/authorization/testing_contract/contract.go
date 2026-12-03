// Package testing_contract は、認可のフローが使うストア（認可コード、認可リクエスト、PAR）の共有契約を定める。
// 約束ごとに関数を分け、頼るユースケースの判定と支える要件を各関数の注記に書く。
package testing_contract

import (
	"context"
	"testing"
	"time"

	"github.com/ambi/idmagic/backend/shared/spec"
	tenancydomain "github.com/ambi/idmagic/backend/tenancy/domain"
	tenantports "github.com/ambi/idmagic/backend/tenancy/ports"
)

// Tenants は契約が使う二つのテナントである。Other はテナントの分離を確かめるのに使う。
type Tenants struct {
	Owner *tenancydomain.Tenant
	Other *tenancydomain.Tenant
}

// In は、テナントを立てた文脈を返す。ストアは文脈のテナントで絞るか、記録にテナントを残す。
func (t Tenants) In(tenant *tenancydomain.Tenant) context.Context {
	return tenantports.WithTenant(context.Background(), tenant, "", "")
}

type promise[F any] struct {
	name  string
	check func(*testing.T, F)
}

func run[F any](t *testing.T, newFixture func(*testing.T) F, promises ...promise[F]) {
	t.Helper()
	for _, p := range promises {
		t.Run(p.name, func(t *testing.T) { p.check(t, newFixture(t)) })
	}
}

func newUUID(t *testing.T) string {
	t.Helper()
	id, err := spec.NewUUIDv4()
	if err != nil {
		t.Fatalf("NewUUIDv4: %v", err)
	}
	return id
}

// Now は、保存先の分解能（マイクロ秒）に揃えた現在時刻である。
func Now() time.Time { return time.Now().UTC().Truncate(time.Microsecond) }
