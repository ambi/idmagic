package db_memory

import (
	"context"
	"testing"

	samldomain "github.com/ambi/idmagic/backend/saml/domain"
)

// TestSamlServiceProviderRepositorySeed は、メモリーだけが持つ初期投入が SP を引けるようにすることを確かめる。共通の
// 約束は testing_contract.RunServiceProviders が検査する。
func TestSamlServiceProviderRepositorySeed(t *testing.T) {
	repo := NewSamlServiceProviderRepository()
	repo.Seed(&samldomain.SamlServiceProvider{TenantID: "tenant-1", EntityID: "urn:sp-seeded"})
	found, err := repo.FindByEntityID(context.Background(), "tenant-1", "urn:sp-seeded")
	if err != nil || found == nil {
		t.Fatalf("FindByEntityID = (%+v, %v)", found, err)
	}
}
