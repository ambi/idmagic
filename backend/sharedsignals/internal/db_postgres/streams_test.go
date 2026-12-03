package db_postgres

import (
	"context"
	"testing"

	pgtest "github.com/ambi/idmagic/backend/shared/storage/testing_postgres"
	ssdomain "github.com/ambi/idmagic/backend/sharedsignals/domain"
)

// TestSsfReceiverConfigRepository_CascadesOnStreamDelete は
// ssf_receiver_configs.stream_id の ON DELETE CASCADE を検証する。
func TestSsfReceiverConfigRepository_CascadesOnStreamDelete(t *testing.T) {
	db := pgtest.Require(t)
	streamRepo := &SsfStreamRepository{Pool: db}
	configRepo := &SsfReceiverConfigRepository{Pool: db}
	tenant := seedTenant(t, db)

	s := newStream(t, tenant.ID, ssdomain.SsfStreamDirectionReceive)
	if err := streamRepo.Save(context.Background(), s); err != nil {
		t.Fatalf("Save stream: %v", err)
	}
	uri := "https://issuer.example/.well-known/jwks.json"
	cfg := &ssdomain.SsfReceiverConfig{
		StreamID: s.ID, TrustedIssuer: "https://issuer.example", JWKSURI: &uri,
		AcceptedAudiences: []string{"https://idmagic.example/ssf"},
	}
	if err := configRepo.Save(context.Background(), tenant.ID, cfg); err != nil {
		t.Fatalf("Save config: %v", err)
	}

	if err := streamRepo.Delete(context.Background(), tenant.ID, s.ID); err != nil {
		t.Fatalf("Delete stream: %v", err)
	}
	gone, err := configRepo.FindByStream(context.Background(), tenant.ID, s.ID)
	if err != nil {
		t.Fatalf("FindByStream after cascade: %v", err)
	}
	if gone != nil {
		t.Fatalf("expected receiver config to be cascade-deleted with stream, got %+v", gone)
	}
}
