package usecases_test

import (
	"context"
	"os"
	"testing"
	"time"

	pgstore "github.com/ambi/idmagic/idmagic/authentication/internal/testing_pgstore"

	authnpg "github.com/ambi/idmagic/idmagic/authentication/internal/db_postgres"
	authnports "github.com/ambi/idmagic/idmagic/authentication/internal/ports"
	authusecases "github.com/ambi/idmagic/idmagic/authentication/internal/usecases"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
)

func TestMain(m *testing.M) { os.Exit(pgtest.Main(m)) }

func TestListAuthEventBucketsProjectsAndScopesByTenant(t *testing.T) {
	ctx := context.Background()
	store := &authnpg.AuthEventBucketStore{Pool: pgstore.DB(t)}
	base := time.Date(2026, 6, 21, 9, 0, 0, 0, time.UTC)

	for _, rec := range []struct {
		tenant, key string
	}{
		{pgstore.ID("acme"), "k1"}, {pgstore.ID("acme"), "k1"}, {pgstore.ID("other-tenant"), "k1"},
	} {
		if _, err := store.Record(ctx, authnports.AuthEventBucketFailedLogin, rec.tenant, rec.key, base); err != nil {
			t.Fatal(err)
		}
	}

	views, err := authusecases.ListAuthEventBuckets(ctx, store, pgstore.ID("acme"), time.Time{}, "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(views) != 1 {
		t.Fatalf("expected 1 acme bucket, got %d", len(views))
	}
	v := views[0]
	if v.Kind != string(authnports.AuthEventBucketFailedLogin) {
		t.Fatalf("unexpected kind %q", v.Kind)
	}
	if v.Count != 2 {
		t.Fatalf("expected count 2, got %d", v.Count)
	}
	if v.KeyHash != "k1" {
		t.Fatalf("unexpected keyHash %q", v.KeyHash)
	}
}

func TestListAuthEventBucketsNilStoreReturnsEmpty(t *testing.T) {
	views, err := authusecases.ListAuthEventBuckets(context.Background(), nil, "acme", time.Time{}, "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(views) != 0 {
		t.Fatalf("expected empty, got %d", len(views))
	}
}
