package envelope_cleartext

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/ambi/idmagic/idmagic/shared/security/envelope_crypto"
)

// TestWrapUnwrapRoundTrip covers the keyset path of scenario
// "テナント初回利用時にDEKがbootstrapされる" (docs/modules/data-keys/):
// no OpenBao required, wrap/unwrap must still round-trip.
func TestWrapUnwrapRoundTrip(t *testing.T) {
	ctx := context.Background()
	provider := newGeneratedProvider(t)
	plaintextDEK := []byte("0123456789abcdef0123456789abcdef")

	wrapped, masterKeyID, err := provider.WrapDataKey(ctx, "tenant-a", plaintextDEK)
	if err != nil {
		t.Fatalf("WrapDataKey failed: %v", err)
	}
	if bytes.Equal(wrapped, plaintextDEK) {
		t.Fatal("wrapped DEK must not equal plaintext")
	}

	unwrapped, err := provider.UnwrapDataKey(ctx, "tenant-a", wrapped, masterKeyID)
	if err != nil {
		t.Fatalf("UnwrapDataKey failed: %v", err)
	}
	if !bytes.Equal(unwrapped, plaintextDEK) {
		t.Fatal("UnwrapDataKey did not return the original plaintext DEK")
	}
}

// TestUnwrapRejectsWrongTenant ensures a wrapped DEK cannot be unwrapped
// under a different tenant's AAD binding (fail-closed).
func TestUnwrapRejectsWrongTenant(t *testing.T) {
	ctx := context.Background()
	provider := newGeneratedProvider(t)
	wrapped, masterKeyID, err := provider.WrapDataKey(ctx, "tenant-a", []byte("0123456789abcdef0123456789abcdef"))
	if err != nil {
		t.Fatalf("WrapDataKey failed: %v", err)
	}

	if _, err := provider.UnwrapDataKey(ctx, "tenant-b", wrapped, masterKeyID); err == nil {
		t.Fatal("expected UnwrapDataKey to fail-closed for the wrong tenant")
	} else if !errors.Is(err, envelope_crypto.ErrDataKeyUnavailable) {
		t.Fatalf("expected ErrDataKeyUnavailable, got %v", err)
	}
}

// TestHealthyIsAlwaysTrue: the keyset provider has no external dependency once
// the keyset is read, so it is always healthy.
func TestHealthyIsAlwaysTrue(t *testing.T) {
	provider := newGeneratedProvider(t)
	if !provider.Healthy(context.Background()) {
		t.Fatal("expected cleartext provider to always report healthy")
	}
}

// TestImplementsMasterKeyProviderPort is a compile-time-ish check that the
// concrete type satisfies the shared port.
func TestImplementsMasterKeyProviderPort(t *testing.T) {
	var _ envelope_crypto.MasterKeyProvider = (*CleartextMasterKeyProvider)(nil)
}

// newGeneratedProvider は新しく生成した鍵セットを読む提供元を返す。
func newGeneratedProvider(t *testing.T) *CleartextMasterKeyProvider {
	t.Helper()
	keysetJSON, err := GenerateKeysetJSON()
	if err != nil {
		t.Fatalf("GenerateKeysetJSON: %v", err)
	}
	return mustKeysetProvider(t, keysetJSON)
}
