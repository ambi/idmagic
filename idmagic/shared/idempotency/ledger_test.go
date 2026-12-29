package idempotency_test

import (
	"bytes"
	"os"
	"testing"
	"time"

	idempotencypg "github.com/ambi/idmagic/idmagic/shared/idempotency/db_postgres"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	"github.com/ambi/idmagic/idmagic/datakeys"
	"github.com/ambi/idmagic/idmagic/shared/idempotency"
	"github.com/ambi/idmagic/idmagic/shared/security/envelope_cleartext/cleartexttest"
	"github.com/ambi/idmagic/idmagic/shared/security/envelope_crypto"
)

//spec:covers REQ-SYSTEM-036: 応答全体を実際の DEK で暗号化し、別レコードへのコピーを拒否し、鍵の移行後も同じ応答を復元できる。
func TestLedgerEncryptsResponsesAndMigratesDataKeys(t *testing.T) {
	provider, err := cleartexttest.NewMasterKeyProvider()
	if err != nil {
		t.Fatal(err)
	}
	db := rows.Isolated(t)
	keys, err := datakeys.NewPostgresModule(t.Context(), db, envelope_crypto.NewTinkEnvelopeCrypto(provider))
	if err != nil {
		t.Fatal(err)
	}
	store := &idempotencypg.Store{Pool: db}
	ledger := idempotency.New(store, keys.FieldCipher())
	keys.Migrators.Register("http_idempotency_response", ledger)
	now := time.Now().UTC().Truncate(time.Microsecond)
	record, acquired, err := ledger.Claim(t.Context(), rows.ID("tenant-a"), "admin", "opaque-key", "fingerprint", now)
	if err != nil || !acquired {
		t.Fatalf("claim=%v error=%v", acquired, err)
	}
	want := idempotency.Response{Status: 201, Headers: map[string][]string{"Location": {"/secret-resource"}}, Body: []byte(`{"secret":"unique-secret-value"}`)}
	if err := ledger.Complete(t.Context(), record, want); err != nil {
		t.Fatal(err)
	}
	record, _, err = ledger.Claim(t.Context(), rows.ID("tenant-a"), "admin", "opaque-key", "fingerprint", now)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(record.Ciphertext, []byte("unique-secret-value")) || bytes.Contains(record.Ciphertext, []byte("secret-resource")) || record.KeyHash == "opaque-key" {
		t.Fatal("plaintext was stored")
	}
	got, err := ledger.Read(t.Context(), record)
	if err != nil || !bytes.Equal(got.Body, want.Body) || got.Headers["Location"][0] != "/secret-resource" {
		t.Fatalf("response=%+v error=%v", got, err)
	}
	tampered := record
	tampered.ID = rows.ID("another-record")
	if _, err := ledger.Read(t.Context(), tampered); err == nil {
		t.Fatal("ciphertext copied to a different record was decrypted")
	}
	if _, err := keys.RotateTenantDataKey(t.Context(), rows.ID("tenant-a"), now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if count, err := ledger.PendingCount(t.Context(), rows.ID("tenant-a"), 2); err != nil || count != 1 {
		t.Fatalf("pending=%d error=%v", count, err)
	}
	if count, err := ledger.ReencryptBatch(t.Context(), rows.ID("tenant-a"), 2, 10, []int32{1}); err != nil || count != 0 {
		t.Fatalf("excluded migrated=%d error=%v", count, err)
	}
	if count, err := ledger.ReencryptBatch(t.Context(), rows.ID("tenant-a"), 2, 10, nil); err != nil || count != 1 {
		t.Fatalf("migrated=%d error=%v", count, err)
	}
	record, _, err = ledger.Claim(t.Context(), rows.ID("tenant-a"), "admin", "opaque-key", "fingerprint", now)
	if err != nil || record.KeyVersion != 2 {
		t.Fatalf("version=%d error=%v", record.KeyVersion, err)
	}
	got, err = ledger.Read(t.Context(), record)
	if err != nil || !bytes.Equal(got.Body, want.Body) {
		t.Fatalf("migrated response=%+v error=%v", got, err)
	}
	if count, err := ledger.PendingCount(t.Context(), rows.ID("tenant-a"), 2); err != nil || count != 0 {
		t.Fatalf("pending after migration=%d error=%v", count, err)
	}
}

func TestMain(m *testing.M) { os.Exit(pgtest.Main(m)) }
