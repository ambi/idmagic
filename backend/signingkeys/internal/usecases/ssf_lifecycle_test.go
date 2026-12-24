package usecases

import (
	"context"
	"testing"
	"time"

	signingdomain "github.com/ambi/idmagic/backend/signingkeys/domain"
	"github.com/ambi/idmagic/backend/signingkeys/internal/keys_memory"
	signingports "github.com/ambi/idmagic/backend/signingkeys/ports"
	"github.com/ambi/idmagic/backend/tenancy/testing_tenant"
)

//spec:covers REQ-SIGNINGKEYS-017: バッチは SET の鍵を PS256 の鍵と独立にローテーションし、猶予の間は旧鍵を公開すること。
func TestSsfKeyLifecycleRotatesIndependently(t *testing.T) {
	store, err := keys_memory.NewInMemoryKeyStore()
	if err != nil {
		t.Fatal(err)
	}
	ctx := testing_tenant.Default(context.Background())
	ssf := signingports.WithKeyUsage(ctx, signingdomain.KeyUsageSsfSigning)
	now := time.Now().UTC().Truncate(time.Microsecond)
	old, err := store.Provision(ssf, now.Add(-100*24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	signing, err := store.Provision(ctx, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := RunSigningKeyLifecycle(ctx, SigningKeyLifecycleDeps{KeyStore: store}, now, 90*24*time.Hour, 7*24*time.Hour); err != nil {
		t.Fatal(err)
	}
	active, err := store.GetActiveKey(ssf, now)
	if err != nil || active.Kid == old.Kid || active.Alg != signingdomain.SigAlgRS256 {
		t.Fatalf("SSF rotation: %+v err=%v", active, err)
	}
	if keys, err := store.ListPublicKeys(ssf, now); err != nil || len(keys) != 2 {
		t.Fatalf("SSF overlap: %+v err=%v", keys, err)
	}
	if other, err := store.GetActiveKey(ctx, now); err != nil || other.Kid != signing.Kid {
		t.Fatalf("SSF rotation changed the PS256 key: %+v err=%v", other, err)
	}
}
