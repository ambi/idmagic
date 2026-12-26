package keys_memory_test

import (
	"crypto/rsa"
	"testing"
	"time"

	signingdomain "github.com/ambi/idmagic/idmagic/signingkeys/domain"
	"github.com/ambi/idmagic/idmagic/signingkeys/internal/keys_jose"
	signingcrypto "github.com/ambi/idmagic/idmagic/signingkeys/internal/keys_memory"
	signingports "github.com/ambi/idmagic/idmagic/signingkeys/ports"
)

// 鍵の供給元を渡した鍵置き場は、鍵を自分で生成せず、供給元が渡した順に署名鍵の素材へ使う。
// テストの組み立てが、生成済みの鍵を使い回して RSA の鍵生成を省くための継ぎ目である。
func TestInMemoryKeyStoreBuildsKeysFromTheGivenSource(t *testing.T) {
	supplied := make([]*rsa.PrivateKey, 3)
	for index := range supplied {
		key, err := keys_jose.GenerateRSAKey()
		if err != nil {
			t.Fatal(err)
		}
		supplied[index] = key
	}
	next := 0
	ks := signingcrypto.NewInMemoryKeyStoreWithKeySource(func() (*rsa.PrivateKey, error) {
		key := supplied[next]
		next++
		return key, nil
	})
	ctx := tenantCtx("tenant-a")
	now := time.Now().UTC()

	first, err := ks.Provision(ctx, now)
	if err != nil {
		t.Fatal(err)
	}
	xml, err := ks.Provision(signingports.WithKeyUsage(ctx, signingdomain.KeyUsageXMLFederationSigning), now)
	if err != nil {
		t.Fatal(err)
	}
	rotated, err := ks.Rotate(ctx, now.Add(time.Minute), time.Hour)
	if err != nil {
		t.Fatal(err)
	}

	for index, key := range []*signingdomain.SigningKey{first, xml, rotated} {
		if !supplied[index].PublicKey.Equal(key.PublicKey) {
			t.Fatalf("key %d does not use the %d-th supplied private key", index, index)
		}
	}
	if first.Kid == rotated.Kid {
		t.Fatal("a rotation must produce a key with a different kid")
	}
}
