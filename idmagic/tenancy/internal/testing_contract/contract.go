// Package testing_contract defines the shared tenancy persistence contract.
// 約束ごとに関数を分け、頼るユースケースの判定と支える要件を各関数の注記に書く。
package testing_contract

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/shared/testing_invariants"
	"github.com/ambi/idmagic/idmagic/shared/testing_roundtrip"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

// Fixture の Tenant はまだ保存していないテナントで、ID と realm は呼び出しごとに一意である。
type Fixture struct {
	Repository tenantports.TenantRepository
	Tenant     *tenancydomain.Tenant
}

type NewFixture func(t *testing.T) Fixture

func Run(t *testing.T, newFixture NewFixture) {
	t.Helper()
	for _, p := range []struct {
		name  string
		check func(*testing.T, Fixture)
	}{
		{"往復", roundTrip},
		{"更新", update},
		{"作成の取り消し", discard},
		{"一覧のページ", listPage},
	} {
		t.Run(p.name, func(t *testing.T) { p.check(t, newFixture(t)) })
	}
}

// quotaOwned は、割り当てと使用量を往復から外す。
var quotaOwned = []testing_roundtrip.Exempt{
	testing_roundtrip.Except("Quota", "割り当ては QuotaRepository が所有し、テナントの保存は書かない"),
	testing_roundtrip.Except("Usage", "使用量は QuotaRepository が所有し、テナントの保存は書かない"),
}

func find(t *testing.T, f Fixture, id string) *tenancydomain.Tenant {
	t.Helper()
	got, err := f.Repository.FindByID(context.Background(), id)
	if err != nil {
		t.Fatalf("FindByID: %v", err)
	}
	return got
}

// roundTrip は、テナントのすべての設定を ID、realm、一覧のどれからも読み戻すことを確かめる。テナントの解決は realm と
// エンドポイントの形式で、パスワードの検証、委譲、信頼済みデバイス、通知はそれぞれの上書きで判定する。
//
//spec:covers REQ-TENANCY-006, REQ-TENANCY-026, REQ-TENANCY-019, EX-TENANCY-019-01, REQ-TENANCY-021, EX-TENANCY-021-02, EX-TENANCY-021-05: テナントの realm、表示名、状態、パスワードポリシーの上書き、委譲の深さ、信頼済みデバイスの期間、既定のロケール、エンドポイントの形式、無効化の時刻を、ID、realm、一覧のどれからも読み戻し、上書きを外すと上書きのない設定として読み戻すこと。
func roundTrip(t *testing.T, f Fixture) {
	t.Helper()
	ctx := context.Background()
	minLength, maxLength, history, maxAge, depth, trusted, locale := 12, 64, 5, 90, 2, 86400, "ja"
	updatedAt, disabledAt := f.Tenant.CreatedAt.Add(time.Minute), f.Tenant.CreatedAt.Add(2*time.Minute)
	full := *f.Tenant
	full.Status, full.EndpointStyle = tenancydomain.TenantStatusDisabled, tenancydomain.TenantEndpointStyleSubdomain
	full.PasswordPolicyOverride = &tenancydomain.PasswordPolicyOverride{MinLength: &minLength, MaxLength: &maxLength, HistoryDepth: &history, MaxAgeDays: &maxAge}
	full.PasswordPolicyUpdatedAt, full.MaxDelegationDepth, full.TrustedDeviceMaxAgeSeconds, full.DefaultLocale = &updatedAt, &depth, &trusted, &locale
	full.UpdatedAt, full.DisabledAt = updatedAt, &disabledAt
	testing_roundtrip.RequireFullyPopulated(t, full, quotaOwned...)
	if err := f.Repository.Create(ctx, &full); err != nil {
		t.Fatalf("Create: %v", err)
	}
	got := find(t, f, full.ID)
	if got == nil {
		t.Fatal("保存したテナントを読めない")
	}
	testing_roundtrip.AssertEqual(t, full, *got, quotaOwned...)
	byRealm, err := f.Repository.FindByRealm(ctx, full.Realm)
	if err != nil || byRealm == nil {
		t.Fatalf("FindByRealm = (%+v, %v)", byRealm, err)
	}
	testing_roundtrip.AssertEqual(t, full, *byRealm, quotaOwned...)
	create, load := func(tenant *tenancydomain.Tenant) error { return f.Repository.Create(ctx, tenant) }, func() (*tenancydomain.Tenant, error) { return find(t, f, full.ID), nil }
	testing_invariants.RequireRejected(t, full, create, load)
	testing_invariants.RequireRejected(t, full, func(tenant *tenancydomain.Tenant) error {
		_, err := f.Repository.Update(ctx, full.ID, func(*tenancydomain.Tenant) (*tenancydomain.Tenant, error) { return tenant, nil })
		return err
	}, load)
	testing_invariants.RequireUpdateLocksRow(t, func(during func()) error {
		_, err := f.Repository.Update(ctx, full.ID, func(current *tenancydomain.Tenant) (*tenancydomain.Tenant, error) { during(); return current, nil })
		return err
	})
	recreated := *f.Tenant
	recreated.DisplayName = "Recreated"
	testing_invariants.RequireCreateKeepsExisting(t, &recreated, create, load)
	all, err := f.Repository.FindAll(ctx)
	if err != nil {
		t.Fatalf("FindAll: %v", err)
	}
	if !slices.IsSortedFunc(all, func(a, b *tenancydomain.Tenant) int { return strings.Compare(a.ID, b.ID) }) {
		t.Fatal("FindAll が ID の昇順でない")
	}
	index := slices.IndexFunc(all, func(tenant *tenancydomain.Tenant) bool { return tenant.ID == full.ID })
	if index < 0 {
		t.Fatalf("FindAll にテナント %q がない", full.ID)
	}
	testing_roundtrip.AssertEqual(t, full, *all[index], quotaOwned...)
	if missing, err := f.Repository.FindByRealm(ctx, full.Realm+"-missing"); err != nil || missing != nil {
		t.Fatalf("存在しない realm の FindByRealm = (%+v, %v)", missing, err)
	}
	// 上書きを外して保存すると、上書きのない設定として読み戻す。
	cleared := *f.Tenant
	if updated, err := f.Repository.Update(ctx, full.ID, func(*tenancydomain.Tenant) (*tenancydomain.Tenant, error) { return &cleared, nil }); err != nil || updated == nil {
		t.Fatalf("Update cleared = (%+v, %v)", updated, err)
	}
	if missing, err := f.Repository.Update(ctx, "00000000-0000-4000-8000-0000000000ff", func(*tenancydomain.Tenant) (*tenancydomain.Tenant, error) {
		t.Error("存在しないテナントの Update が change を呼んだ")
		return nil, errNoChange
	}); err != nil || missing != nil {
		t.Fatalf("存在しないテナントの Update = (%+v, %v)", missing, err)
	}
	if got := find(t, f, full.ID); got == nil {
		t.Fatal("上書きを外したテナントを読めない")
	} else {
		testing_roundtrip.AssertEqual(t, cleared, *got, quotaOwned...)
	}
}

var errNoChange = errors.New("contract: no change")

// update は、保存と更新が設定を置き換え、変更が失敗すれば何も変えないことを確かめる。
//
//spec:covers REQ-TENANCY-019: テナントの保存と更新は設定を置き換えて読み戻し、変更が失敗すれば何も変えないこと。
func update(t *testing.T, f Fixture) {
	t.Helper()
	ctx := context.Background()
	if err := f.Repository.Create(ctx, f.Tenant); err != nil {
		t.Fatalf("Create: %v", err)
	}
	updated, err := f.Repository.Update(ctx, f.Tenant.ID, func(current *tenancydomain.Tenant) (*tenancydomain.Tenant, error) {
		if current == nil {
			t.Fatal("Update に現在の値が渡らない")
		}
		current.DisplayName += " updated"
		return current, nil
	})
	if err != nil || updated == nil || updated.DisplayName != f.Tenant.DisplayName+" updated" {
		t.Fatalf("Update = (%+v, %v)", updated, err)
	}
	if _, err := f.Repository.Update(ctx, f.Tenant.ID, func(current *tenancydomain.Tenant) (*tenancydomain.Tenant, error) {
		current.DisplayName = "discarded"
		return nil, errNoChange
	}); !errors.Is(err, errNoChange) {
		t.Fatalf("失敗する Update: %v", err)
	}
	if got := find(t, f, f.Tenant.ID); got == nil || got.DisplayName != f.Tenant.DisplayName+" updated" {
		t.Fatalf("更新の後のテナント = %+v", got)
	}
}

// discard は、作成の途中で失敗したテナントの取り消しが、テナントを残さないことを確かめる。
//
//spec:covers REQ-TENANCY-025: 作成を拒否したテナントの取り消しは、テナントを ID と realm のどちらからも見つからなくすること。
func discard(t *testing.T, f Fixture) {
	t.Helper()
	ctx := context.Background()
	if err := f.Repository.Create(ctx, f.Tenant); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if err := f.Repository.Discard(ctx, f.Tenant.ID); err != nil {
		t.Fatalf("Discard: %v", err)
	}
	if got := find(t, f, f.Tenant.ID); got != nil {
		t.Fatalf("取り消したテナントが残る: %+v", got)
	}
	if got, err := f.Repository.FindByRealm(ctx, f.Tenant.Realm); err != nil || got != nil {
		t.Fatalf("取り消したテナントの FindByRealm = (%+v, %v)", got, err)
	}
}

// listPage は、一覧のページが ID の昇順で返り、前後のページが基準点を含まずに隣り合うことを確かめる。
// 保存先にはほかのテナントもあり得るので、全件の並びの中の位置で比べる。
//
//spec:covers REQ-TENANCY-026: テナントの一覧を ID の昇順のページに分け、件数の上限までを返し、基準点の次のページと前のページを読めること。
func listPage(t *testing.T, f Fixture) {
	t.Helper()
	ctx := context.Background()
	for range 5 {
		id, err := spec.NewUUIDv4()
		if err != nil {
			t.Fatal(err)
		}
		tenant := *f.Tenant
		tenant.ID, tenant.Realm = id, "page-"+id[:8]
		if err := f.Repository.Create(ctx, &tenant); err != nil {
			t.Fatalf("Create: %v", err)
		}
	}
	tenants, err := f.Repository.FindAll(ctx)
	if err != nil {
		t.Fatalf("FindAll: %v", err)
	}
	ids := tenantIDs(tenants)
	last := len(ids) - 1
	for _, tc := range []struct {
		name string
		page tenantports.TenantPage
		want []string
	}{
		{"最初のページ", tenantports.TenantPage{Limit: 2}, ids[:2]},
		{"次のページ", tenantports.TenantPage{AfterID: ids[1], Limit: 2}, ids[2:4]},
		{"最後のページ", tenantports.TenantPage{AfterID: ids[last-1], Limit: 2}, ids[last:]},
		{"末尾の先", tenantports.TenantPage{AfterID: ids[last], Limit: 2}, nil},
		{"前のページ", tenantports.TenantPage{AfterID: ids[3], Backward: true, Limit: 2}, ids[1:3]},
		{"先頭に届く前のページ", tenantports.TenantPage{AfterID: ids[1], Backward: true, Limit: 2}, ids[:1]},
		{"先頭の前", tenantports.TenantPage{AfterID: ids[0], Backward: true, Limit: 2}, nil},
	} {
		got, err := f.Repository.ListPage(ctx, tc.page)
		if err != nil {
			t.Errorf("%s: ListPage: %v", tc.name, err)
			continue
		}
		if !slices.Equal(tenantIDs(got), tc.want) {
			t.Errorf("%s: ListPage = %v, want %v", tc.name, tenantIDs(got), tc.want)
		}
	}
}

func tenantIDs(tenants []*tenancydomain.Tenant) []string {
	var ids []string
	for _, tenant := range tenants {
		ids = append(ids, tenant.ID)
	}
	return ids
}
