// Package testing_contract defines the shared authentication persistence contract.
package testing_contract

import (
	"context"
	"testing"
	"time"

	authnports "github.com/ambi/idmagic/backend/authentication/internal/ports"
)

type Fixture struct {
	Store   authnports.AuthEventBucketStore
	TenantA string
	TenantB string
	Now     time.Time
}

type NewFixture func(t *testing.T) Fixture

func Run(t *testing.T, newFixture NewFixture) {
	t.Helper()
	t.Run("aggregate and isolate tenants", func(t *testing.T) {
		f := newFixture(t)
		ctx := context.Background()
		first, err := f.Store.Record(ctx, authnports.AuthEventBucketFailedLogin, f.TenantA, "key-a", f.Now)
		if err != nil || !first.FirstInWindow || first.Bucket.Count != 1 {
			t.Fatalf("first Record = (%+v, %v)", first, err)
		}
		second, err := f.Store.Record(ctx, authnports.AuthEventBucketFailedLogin, f.TenantA, "key-a", f.Now.Add(time.Second))
		if err != nil || second.FirstInWindow || second.Bucket.Count != 2 {
			t.Fatalf("second Record = (%+v, %v)", second, err)
		}
		if _, err := f.Store.Record(ctx, authnports.AuthEventBucketFailedLogin, f.TenantB, "key-a", f.Now); err != nil {
			t.Fatalf("other tenant Record: %v", err)
		}
		for tenantID, want := range map[string]int{f.TenantA: 2, f.TenantB: 1} {
			got, err := f.Store.List(ctx, tenantID, time.Time{}, "", 10)
			if err != nil || len(got) != 1 || got[0].Count != want {
				t.Fatalf("List(%q) = (%+v, %v), want count %d", tenantID, got, err, want)
			}
		}
	})

	t.Run("window ordering and keyset continuation", func(t *testing.T) {
		f := newFixture(t)
		ctx := context.Background()
		for i := range 3 {
			at := f.Now.Add(time.Duration(i) * authnports.AuthEventBucketWindow)
			if _, err := f.Store.Record(ctx, authnports.AuthEventBucketFailedLogin, f.TenantA, "key", at); err != nil {
				t.Fatalf("Record #%d: %v", i, err)
			}
		}
		first, err := f.Store.List(ctx, f.TenantA, time.Time{}, "", 2)
		if err != nil || len(first) != 2 || !first[0].WindowStart.After(first[1].WindowStart) {
			t.Fatalf("first page = (%+v, %v)", first, err)
		}
		cursor := first[len(first)-1]
		next, err := f.Store.List(ctx, f.TenantA, cursor.WindowStart, string(cursor.Kind)+"|"+cursor.KeyHash, 2)
		if err != nil || len(next) != 1 || !next[0].WindowStart.Before(cursor.WindowStart) {
			t.Fatalf("next page = (%+v, %v)", next, err)
		}
	})
	t.Run("previous bucket page uses the full cursor", func(t *testing.T) {
		checkPreviousBucketPage(t, newFixture(t))
	})
}

//spec:covers REQ-SYSTEM-025, REQ-SYSTEM-026: 認証イベント集計の前ページはテナント内で同一窓のキーも比べ、カーソルを除いた直前の行を選ぶ。
func checkPreviousBucketPage(t *testing.T, f Fixture) {
	t.Helper()
	ctx := t.Context()
	const kind = authnports.AuthEventBucketFailedLogin
	cursor, err := f.Store.Record(ctx, kind, f.TenantA, "key-a", f.Now)
	if err != nil {
		t.Fatal(err)
	}
	for _, record := range []struct {
		tenant, key string
		at          time.Time
	}{
		{f.TenantA, "key-c", f.Now},
		{f.TenantB, "key-b", f.Now},
		{f.TenantA, "newer", f.Now.Add(authnports.AuthEventBucketWindow)},
	} {
		if _, err := f.Store.Record(ctx, kind, record.tenant, record.key, record.at); err != nil {
			t.Fatal(err)
		}
	}
	page, err := f.Store.ListBefore(ctx, f.TenantA, cursor.Bucket.WindowStart, string(kind)+"|key-a", 1)
	if err != nil || len(page) != 1 || page[0].TenantID != f.TenantA || page[0].KeyHash != "key-c" {
		t.Fatalf("ListBefore = (%+v, %v), want key-c from the cursor's window", page, err)
	}
}
