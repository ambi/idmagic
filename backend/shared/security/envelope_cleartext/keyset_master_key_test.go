package envelope_cleartext

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/tink-crypto/tink-go/v2/aead"
	"github.com/tink-crypto/tink-go/v2/insecurecleartextkeyset"
	"github.com/tink-crypto/tink-go/v2/keyset"

	"github.com/ambi/idmagic/backend/shared/security/envelope_crypto"
)

var dek = []byte("0123456789abcdef0123456789abcdef")

//spec:covers EX-DATAKEYS-012-01: 同じ鍵セットを読んだ二つの提供元（API と worker、再起動の前後に相当）は、一方がラップした DEK を他方がアンラップする。起動ごとに生成する提供元どうしでは開けないことを対照にする。
func TestKeysetProvidersReadingTheSameKeysetUnwrapEachOthersKeys(t *testing.T) {
	ctx := context.Background()
	keysetJSON, err := GenerateKeysetJSON()
	if err != nil {
		t.Fatalf("GenerateKeysetJSON: %v", err)
	}
	api := mustKeysetProvider(t, keysetJSON)
	worker := mustKeysetProvider(t, keysetJSON)

	wrapped, id, err := api.WrapDataKey(ctx, "tenant-a", dek)
	if err != nil {
		t.Fatalf("WrapDataKey: %v", err)
	}
	got, err := worker.UnwrapDataKey(ctx, "tenant-a", wrapped, id)
	if err != nil {
		t.Fatalf("a provider reading the same keyset must unwrap the DEK: %v", err)
	}
	if !bytes.Equal(got, dek) {
		t.Fatal("unwrapped DEK differs from the wrapped one")
	}

	first, _ := NewCleartextMasterKeyProvider()
	second, _ := NewCleartextMasterKeyProvider()
	ephemeral, ephemeralID, err := first.WrapDataKey(ctx, "tenant-a", dek)
	if err != nil {
		t.Fatalf("WrapDataKey: %v", err)
	}
	if _, err := second.UnwrapDataKey(ctx, "tenant-a", ephemeral, ephemeralID); !errors.Is(err, envelope_crypto.ErrDataKeyUnavailable) {
		t.Fatalf("control: providers generated per process must not share keys, err=%v", err)
	}
}

//spec:covers EX-DATAKEYS-012-02: 鍵セットに鍵を足して主鍵にした後も、それ以前にラップした DEK をアンラップでき、新しい DEK は新しい主鍵でラップされる（古い鍵セットでは開けない）。
func TestKeysetProviderUnwrapsKeysWrappedBeforeThePrimaryChanged(t *testing.T) {
	ctx := context.Background()
	oldJSON, err := GenerateKeysetJSON()
	if err != nil {
		t.Fatalf("GenerateKeysetJSON: %v", err)
	}
	rotatedJSON := addPrimaryKey(t, oldJSON)
	before := mustKeysetProvider(t, oldJSON)
	after := mustKeysetProvider(t, rotatedJSON)

	wrapped, id, err := before.WrapDataKey(ctx, "tenant-a", dek)
	if err != nil {
		t.Fatalf("WrapDataKey: %v", err)
	}
	if _, err := after.UnwrapDataKey(ctx, "tenant-a", wrapped, id); err != nil {
		t.Fatalf("a DEK wrapped before the primary changed must stay readable: %v", err)
	}

	fresh, freshID, err := after.WrapDataKey(ctx, "tenant-a", dek)
	if err != nil {
		t.Fatalf("WrapDataKey: %v", err)
	}
	if _, err := before.UnwrapDataKey(ctx, "tenant-a", fresh, freshID); !errors.Is(err, envelope_crypto.ErrDataKeyUnavailable) {
		t.Fatalf("a new DEK must be wrapped with the new primary, unreadable by the old keyset; err=%v", err)
	}
}

func TestKeysetProviderRefusesInputThatIsNotAnAEADKeyset(t *testing.T) {
	for name, input := range map[string][]byte{
		"empty":    nil,
		"not json": []byte("not a keyset"),
		"no keys":  []byte(`{"primaryKeyId":1,"key":[]}`),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := NewKeysetMasterKeyProvider(input); err == nil {
				t.Fatal("an unusable keyset must be refused, not replaced by a generated key")
			}
		})
	}
}

func TestKeysetProviderRefusesAKeyWrappedByAnotherProvider(t *testing.T) {
	ctx := context.Background()
	keysetJSON, _ := GenerateKeysetJSON()
	provider := mustKeysetProvider(t, keysetJSON)
	wrapped, _, err := provider.WrapDataKey(ctx, "tenant-a", dek)
	if err != nil {
		t.Fatalf("WrapDataKey: %v", err)
	}
	if _, err := provider.UnwrapDataKey(ctx, "tenant-a", wrapped, "cleartext-dev"); !errors.Is(err, envelope_crypto.ErrDataKeyUnavailable) {
		t.Fatalf("a DEK recorded under another provider's id must be refused, err=%v", err)
	}
	if _, err := provider.UnwrapDataKey(ctx, "tenant-b", wrapped, "static"); !errors.Is(err, envelope_crypto.ErrDataKeyUnavailable) {
		t.Fatalf("a DEK wrapped for another tenant must be refused, err=%v", err)
	}
}

func mustKeysetProvider(t *testing.T, keysetJSON []byte) *CleartextMasterKeyProvider {
	t.Helper()
	provider, err := NewKeysetMasterKeyProvider(keysetJSON)
	if err != nil {
		t.Fatalf("NewKeysetMasterKeyProvider: %v", err)
	}
	return provider
}

func addPrimaryKey(t *testing.T, keysetJSON []byte) []byte {
	t.Helper()
	handle, err := insecurecleartextkeyset.Read(keyset.NewJSONReader(bytes.NewReader(keysetJSON)))
	if err != nil {
		t.Fatalf("read keyset: %v", err)
	}
	manager := keyset.NewManagerFromHandle(handle)
	id, err := manager.Add(aead.AES256GCMKeyTemplate())
	if err != nil {
		t.Fatalf("add key: %v", err)
	}
	if err := manager.SetPrimary(id); err != nil {
		t.Fatalf("set primary: %v", err)
	}
	rotated, err := manager.Handle()
	if err != nil {
		t.Fatalf("handle: %v", err)
	}
	var out bytes.Buffer
	if err := insecurecleartextkeyset.Write(rotated, keyset.NewJSONWriter(&out)); err != nil {
		t.Fatalf("write keyset: %v", err)
	}
	return out.Bytes()
}
