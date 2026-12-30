package db_postgres

import (
	"context"
	"crypto/x509"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	"github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	"github.com/ambi/idmagic/idmagic/shared/security/testing_rsa"
	sharedpostgres "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"

	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	signingdomain "github.com/ambi/idmagic/idmagic/signingkeys/domain"
	signingports "github.com/ambi/idmagic/idmagic/signingkeys/ports"
	tenancypostgres "github.com/ambi/idmagic/idmagic/tenancy"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

func TestMain(m *testing.M) { os.Exit(pgtest.Main(m)) }

//spec:covers REQ-SIGNINGKEYS-005: XML フェデレーションの鍵は、JWT の署名用の鍵とも、ほかのテナントの鍵とも別で、証明書を持つ。
func TestXMLFederationKeysAreSeparateByUsageAndTenant(t *testing.T) {
	db := testing_rows.DB(t)
	store, err := newTestKeyStore(t.Context(), db)
	if err != nil {
		t.Fatal(err)
	}
	kids := map[string]bool{}
	for range 2 {
		ctx := newContractTenant(t, db)
		jwtKey, err := store.Provision(ctx, pgtest.Now())
		if err != nil || len(jwtKey.CertificateDER) != 0 {
			t.Fatalf("JWT key=%+v err=%v, want no certificate", jwtKey, err)
		}
		xmlCtx := signingports.WithKeyUsage(ctx, signingdomain.KeyUsageXMLFederationSigning)
		xmlKey, err := store.Provision(xmlCtx, pgtest.Now())
		if err != nil {
			t.Fatal(err)
		}
		if _, err := x509.ParseCertificate(xmlKey.CertificateDER); err != nil {
			t.Fatalf("XML federation certificate: %v", err)
		}
		xmlKeys, err := store.ListPublicKeys(xmlCtx, pgtest.Now())
		if err != nil || len(xmlKeys) != 1 || xmlKeys[0].Kid != xmlKey.Kid || xmlKeys[0].Usage != signingdomain.KeyUsageXMLFederationSigning {
			t.Fatalf("XML keys=%+v err=%v, want only %s", xmlKeys, err, xmlKey.Kid)
		}
		kids[jwtKey.Kid], kids[xmlKey.Kid] = true, true
	}
	if len(kids) != 4 {
		t.Fatalf("kids=%v, want a distinct key per tenant and usage", kids)
	}
}

func TestKeyStoreRotateAndLookup(t *testing.T) {
	db := testing_rows.DB(t)
	// signing_keys.tenant_id は tenants(id) を参照するため対象 tenant を用意する。
	now := pgtest.Now()
	defaultTenant := &tenancydomain.Tenant{ID: tenancydomain.DefaultTenantID, Realm: tenancydomain.DefaultRealm, DisplayName: "Default", Status: tenancydomain.TenantStatusActive, CreatedAt: now, UpdatedAt: now}
	if err := testing_tenant.Put(context.Background(), tenancypostgres.NewPostgresModule(db).TenantRepo, defaultTenant); err != nil {
		t.Fatalf("seed default tenant: %v", err)
	}
	ctx := tenantports.WithTenant(context.Background(), defaultTenant, "", "")

	store, err := newTestKeyStore(ctx, db)
	if err != nil {
		t.Fatalf("new key store: %v", err)
	}

	active, err := store.Provision(ctx, time.Now().UTC())
	if err != nil || active == nil || !active.Active {
		t.Fatalf("get active key: %v %+v", err, active)
	}
	xmlCtx := signingports.WithKeyUsage(ctx, signingdomain.KeyUsageXMLFederationSigning)
	xmlActive, err := store.Provision(xmlCtx, time.Now().UTC())
	if err != nil || xmlActive == nil || len(xmlActive.CertificateDER) == 0 {
		t.Fatalf("get XML federation active key: %v %+v", err, xmlActive)
	}
	if xmlActive.Kid == active.Kid {
		t.Fatal("JWT and XML federation keys must be distinct")
	}

	found, err := store.FindByKID(ctx, active.Kid)
	if err != nil || found == nil || found.Kid != active.Kid {
		t.Fatalf("find by kid: %v %+v", err, found)
	}

	rotated, err := store.Rotate(ctx, pgtest.Now(), 7*24*time.Hour)
	if err != nil || rotated == nil || rotated.Kid == active.Kid {
		t.Fatalf("rotate: %v %+v (prev %s)", err, rotated, active.Kid)
	}

	newActive, err := store.GetActiveKey(ctx, time.Now().UTC())
	if err != nil || newActive == nil || newActive.Kid != rotated.Kid {
		t.Fatalf("active after rotate: %v %+v", err, newActive)
	}

	all, err := store.GetAllKeys(ctx)
	if err != nil || len(all) < 2 {
		t.Fatalf("get all keys: %v len=%d", err, len(all))
	}

	// PostgreSQL advisory lock 内の cadence 再判定により、同時 batch でも
	// due rotation は tenant ごとに一度だけ実行される。
	old := pgtest.Now().Add(-100 * 24 * time.Hour)
	if _, err := db.Exec(ctx, "UPDATE signing_keys SET created_at=$2 WHERE tenant_id=$1 AND active", defaultTenant.ID, old); err != nil {
		t.Fatalf("age active key: %v", err)
	}
	now = pgtest.Now()
	results := make(chan *signingdomain.SigningKey, 2)
	errs := make(chan error, 2)
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			key, err := store.RotateIfDue(ctx, now, 90*24*time.Hour, 7*24*time.Hour)
			results <- key
			errs <- err
		})
	}
	wg.Wait()
	close(results)
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent RotateIfDue: %v", err)
		}
	}
	rotations := 0
	for key := range results {
		if key != nil {
			rotations++
		}
	}
	if rotations != 1 {
		t.Fatalf("concurrent due rotations = %d, want 1", rotations)
	}
}

var testKeys testing_rsa.Pool

// newTestKeyStore は、生成済みの鍵を使い回す鍵置き場を返す。一つの鍵置き場の中では鍵が重ならない。
func newTestKeyStore(ctx context.Context, db sharedpostgres.DB) (*KeyStore, error) {
	store, err := NewKeyStore(ctx, db)
	if err != nil {
		return nil, err
	}
	store.newKey = testKeys.Source()
	return store, nil
}
