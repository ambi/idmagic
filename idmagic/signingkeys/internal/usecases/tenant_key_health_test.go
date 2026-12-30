package usecases

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	signingdomain "github.com/ambi/idmagic/idmagic/signingkeys/domain"

	"github.com/ambi/idmagic/idmagic/tenancy"

	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

type fakeKeyStore struct {
	keys       []*signingdomain.SigningKey
	getKeysErr error
}

func (f *fakeKeyStore) GetActiveKey(ctx context.Context, _ time.Time) (*signingdomain.SigningKey, error) {
	return nil, errors.New("unimplemented")
}

func (f *fakeKeyStore) GetAllKeys(ctx context.Context) ([]*signingdomain.SigningKey, error) {
	return f.keys, f.getKeysErr
}

func (f *fakeKeyStore) ListPublicKeys(context.Context, time.Time) ([]*signingdomain.SigningKey, error) {
	return nil, errors.New("unimplemented")
}

func (f *fakeKeyStore) FindByKID(ctx context.Context, kid string) (*signingdomain.SigningKey, error) {
	return nil, errors.New("unimplemented")
}

func (f *fakeKeyStore) KeyScopes(context.Context) ([]string, error) {
	return nil, errors.New("unimplemented")
}

func (f *fakeKeyStore) Rotate(ctx context.Context, now time.Time, grace time.Duration) (*signingdomain.SigningKey, error) {
	return nil, errors.New("unimplemented")
}

func (f *fakeKeyStore) ArchiveExpired(context.Context, time.Time) ([]*signingdomain.SigningKey, error) {
	return nil, errors.New("unimplemented")
}

func (f *fakeKeyStore) Disable(ctx context.Context, kid string) (*signingdomain.SigningKey, bool, error) {
	return nil, false, errors.New("unimplemented")
}

func (f *fakeKeyStore) Provider() signingdomain.KeyProvider { return signingdomain.KeyProviderDatabase }
func (f *fakeKeyStore) Healthy(ctx context.Context) bool    { return true }

func TestListTenantKeyHealth(t *testing.T) {
	ctx := context.Background()
	tenantRepo := tenancy.NewPostgresModule(rows.EmptyDB(t)).TenantRepo
	keyStore := &fakeKeyStore{}

	deps := TenantKeyHealthDeps{
		TenantRepo: tenantRepo,
		KeyStore:   keyStore,
	}

	// テナントを 2 つ作成
	for _, realm := range []string{"tenant-a", "tenant-b"} {
		if err := testing_tenant.Put(ctx, tenantRepo, &tenancydomain.Tenant{
			ID: rows.ID(realm), Realm: realm, DisplayName: realm, Status: tenancydomain.TenantStatusActive,
			CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
		}); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("Succeeds", func(t *testing.T) {
		keyStore.keys = []*signingdomain.SigningKey{
			{Kid: "key-1", Active: false},
			{Kid: "key-2", Active: true},
		}
		keyStore.getKeysErr = nil

		results, err := ListTenantKeyHealth(ctx, deps)
		if err != nil {
			t.Fatal(err)
		}
		if len(results) != 2 {
			t.Fatalf("expected 2 health records, got %d", len(results))
		}

		// tenant-a と tenant-b それぞれについてアクティブキーIDが "key-2" であること
		for _, r := range results {
			if r.ActiveKid != "key-2" {
				t.Errorf("expected ActiveKid to be 'key-2', got %q", r.ActiveKid)
			}
			if r.JWKSKeyCount != 2 {
				t.Errorf("expected key count 2, got %d", r.JWKSKeyCount)
			}
			if !r.Healthy {
				t.Error("expected healthy status to be true")
			}
		}
	})

	t.Run("KeyStoreError", func(t *testing.T) {
		keyStore.getKeysErr = errors.New("key store error")
		_, err := ListTenantKeyHealth(ctx, deps)
		if err == nil {
			t.Error("expected error from GetAllKeys, got nil")
		}
	})
}

func (f *fakeKeyStore) Provision(context.Context, time.Time) (*signingdomain.SigningKey, error) {
	return nil, errors.New("unimplemented")
}
