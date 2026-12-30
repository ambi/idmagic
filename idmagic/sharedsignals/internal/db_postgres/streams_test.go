package db_postgres

import (
	"context"
	"errors"
	"testing"

	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	ssdomain "github.com/ambi/idmagic/idmagic/sharedsignals/domain"
)

// TestSsfReceiverConfigRepository_CascadesOnStreamDelete は
// ssf_receiver_configs.stream_id の ON DELETE CASCADE を検証する。
func TestSsfReceiverConfigRepository_CascadesOnStreamDelete(t *testing.T) {
	db := pgtest.Require(t)
	streamRepo := &SsfStreamRepository{Pool: db}
	configRepo := &SsfReceiverConfigRepository{Pool: db}
	tenant := seedTenant(t, db)

	s := newStream(t, tenant.ID, ssdomain.SsfStreamDirectionReceive)
	if err := streamRepo.Create(context.Background(), s); err != nil {
		t.Fatalf("Save stream: %v", err)
	}
	uri := "https://issuer.example/.well-known/jwks.json"
	cfg := &ssdomain.SsfReceiverConfig{
		StreamID: s.ID, TrustedIssuer: "https://issuer.example", JWKSURI: &uri,
		AcceptedAudiences: []string{"https://idmagic.example/ssf"},
	}
	if err := configRepo.Create(context.Background(), tenant.ID, cfg); err != nil {
		t.Fatalf("Save config: %v", err)
	}

	if _, err := streamRepo.Delete(context.Background(), tenant.ID, s.ID); err != nil {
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

// 列の制約は、JSON の列に入るイベントの種類を見ない。未知の種類の行を、配送や受信の判定に使えるストリームとして返さない。
func TestSsfStreamRepositoryRejectsAStoredStreamThatBreaksItsInvariant(t *testing.T) {
	db := pgtest.Require(t)
	ctx := context.Background()
	repo := &SsfStreamRepository{Pool: db}
	s := newStream(t, seedTenant(t, db).ID, ssdomain.SsfStreamDirectionReceive)
	if err := repo.Create(ctx, s); err != nil {
		t.Fatal(err)
	}
	if got, err := repo.FindByID(ctx, s.TenantID, s.ID); err != nil || got == nil {
		t.Fatalf("壊す前の FindByID = (%+v, %v)", got, err)
	}
	if tag, err := db.Exec(ctx, `UPDATE ssf_streams SET event_types = '["unknown"]' WHERE id = $1`, s.ID); err != nil || tag.RowsAffected() != 1 {
		t.Fatalf("行を壊せない: %v, %v", tag, err)
	}
	broken := *s
	broken.EventTypes = []ssdomain.CaepEventType{"unknown"}
	want := broken.Validate()
	if _, err := repo.FindByID(ctx, s.TenantID, s.ID); want == nil || !errors.Is(err, want) {
		t.Fatalf("FindByID = %v、%v のはず", err, want)
	}
}
