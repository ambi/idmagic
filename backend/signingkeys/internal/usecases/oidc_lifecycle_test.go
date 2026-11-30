package usecases

import (
	"context"
	"testing"
	"time"

	signingdomain "github.com/ambi/idmagic/backend/signingkeys/domain"
	"github.com/ambi/idmagic/backend/signingkeys/internal/keys_memory"
	signingports "github.com/ambi/idmagic/backend/signingkeys/ports"
	tenantports "github.com/ambi/idmagic/backend/tenancy/ports"
	"github.com/ambi/idmagic/backend/tenancy/testing_tenant"
)

//spec:covers REQ-SIGNINGKEYS-015: バッチは作成済みの OIDC 鍵だけを独立して回し、猶予後に旧鍵をアーカイブし、鍵のないテナントに OIDC 鍵を作らないこと。
func TestOIDCKeyLifecycleRotatesOnlyExistingKeys(t *testing.T) {
	store, err := keys_memory.NewInMemoryKeyStore()
	if err != nil {
		t.Fatal(err)
	}
	ctx := testing_tenant.Default(context.Background())
	oidc := signingports.WithKeyUsage(ctx, signingdomain.KeyUsageOIDCSigning)
	now := time.Now().UTC().Truncate(time.Microsecond)
	old, err := store.GetActiveKey(oidc, now.Add(-100*24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	idJag := signingports.WithKeyUsage(ctx, signingdomain.KeyUsageIdJagSigning)
	jag, err := store.GetActiveKey(idJag, now)
	if err != nil {
		t.Fatal(err)
	}
	deps := SigningKeyLifecycleDeps{KeyStore: store}
	if err := RunSigningKeyLifecycle(ctx, deps, now, 90*24*time.Hour, 7*24*time.Hour); err != nil {
		t.Fatal(err)
	}
	active, err := store.GetActiveKey(oidc, now)
	if err != nil || active.Kid == old.Kid || active.Alg != "RS256" {
		t.Fatalf("OIDC rotation: %+v err=%v", active, err)
	}
	if keys, err := store.ListPublicKeys(oidc, now); err != nil || len(keys) != 2 {
		t.Fatalf("OIDC overlap: %+v err=%v", keys, err)
	}
	if other, err := store.GetActiveKey(idJag, now); err != nil || other.Kid != jag.Kid {
		t.Fatalf("OIDC rotation changed the ID-JAG key: %+v err=%v", other, err)
	}
	if err := RunSigningKeyLifecycle(ctx, deps, now.Add(8*24*time.Hour), 90*24*time.Hour, 7*24*time.Hour); err != nil {
		t.Fatal(err)
	}
	if keys, err := store.ListPublicKeys(oidc, now.Add(8*24*time.Hour)); err != nil || len(keys) != 1 || keys[0].Kid != active.Kid {
		t.Fatalf("OIDC archive: %+v err=%v", keys, err)
	}
	if archived, err := store.FindByKID(oidc, old.Kid); err != nil || archived == nil || archived.ArchivedAt == nil {
		t.Fatalf("OIDC old key was not archived: %+v err=%v", archived, err)
	}
	empty := tenantports.WithTenantID(ctx, "without-oidc")
	if err := RunSigningKeyLifecycle(empty, deps, now, 90*24*time.Hour, 7*24*time.Hour); err != nil {
		t.Fatal(err)
	}
	if scopes, err := store.KeyScopes(signingports.WithKeyUsage(empty, signingdomain.KeyUsageOIDCSigning)); err != nil || len(scopes) != 0 {
		t.Fatalf("batch created OIDC keys without issuance: %v err=%v", scopes, err)
	}
}
