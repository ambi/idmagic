package db_postgres_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	webauthnpg "github.com/ambi/idmagic/backend/authentication/internal/webauthn/db_postgres"
	webauthnports "github.com/ambi/idmagic/backend/authentication/webauthn/ports"
	pgtest "github.com/ambi/idmagic/backend/shared/storage/testing_postgres"
	pgfixtures "github.com/ambi/idmagic/backend/shared/testing/fixtures_postgres"
	tenantports "github.com/ambi/idmagic/backend/tenancy/ports"
)

// TestWebAuthnSessionStore は WebAuthn challenge の短命保持 を検証する。
// memory adapter とのパリティ: round-trip、一度きり消費、期限切れは nil、tenant 分離、GC。
func TestWebAuthnSessionStore(t *testing.T) {
	db := pgtest.Require(t)
	tenant := pgfixtures.SeedTenant(t, db)
	other := pgfixtures.SeedTenant(t, db)
	ctx := tenantports.WithTenant(context.Background(), tenant, "", "")
	otherCtx := tenantports.WithTenant(context.Background(), other, "", "")
	store := &webauthnpg.WebAuthnSessionStore{Pool: db}
	now := pgtest.Now()
	data := webauthnports.WebAuthnSession{Payload: json.RawMessage(`{"challenge":"abc","user_id":"dXNlci0x"}`)}

	if err := store.Save(ctx, "key-1", data, now.Add(time.Minute)); err != nil {
		t.Fatalf("save: %v", err)
	}
	got, err := store.Take(ctx, "key-1", now)
	if err != nil || got == nil {
		t.Fatalf("take: %v %+v (want data)", err, got)
	}
	var stored map[string]string
	if err := json.Unmarshal(got.Payload, &stored); err != nil || stored["challenge"] != "abc" || stored["user_id"] != "dXNlci0x" {
		t.Fatalf("round-trip mismatch: %s (%v)", got.Payload, err)
	}
	if got2, err := store.Take(ctx, "key-1", now); err != nil || got2 != nil {
		t.Fatalf("second take=%+v err=%v (want nil, once-only)", got2, err)
	}
	if err := store.Save(ctx, "key-exp", data, now.Add(-time.Second)); err != nil {
		t.Fatalf("save expired: %v", err)
	}
	if got, err := store.Take(ctx, "key-exp", now); err != nil || got != nil {
		t.Fatalf("expired take=%+v err=%v (want nil)", got, err)
	}
	if err := store.Save(ctx, "key-iso", data, now.Add(time.Minute)); err != nil {
		t.Fatalf("save iso: %v", err)
	}
	if got, err := store.Take(otherCtx, "key-iso", now); err != nil || got != nil {
		t.Fatalf("cross-tenant take=%+v err=%v (want nil)", got, err)
	}
	if n, err := store.DeleteExpiredBatch(ctx, now, 100); err != nil || n < 1 {
		t.Fatalf("gc n=%d err=%v (want >=1)", n, err)
	}
}

// TestWebAuthnSessionStoreSurvivesCrashRecovery は、期限内の WebAuthn のチャレンジが
// PostgreSQL のクラッシュ復旧を越えて残り、アサーションの検証を続けられることを確かめる。
//
//spec:covers REQ-AUTHENTICATION-040: 発行したチャレンジは、クラッシュ復旧の後も期限内なら検証に使える。
func TestWebAuthnSessionStoreSurvivesCrashRecovery(t *testing.T) {
	db := pgtest.StartCrashable(t)
	tenant := pgfixtures.SeedTenant(t, db.Pool())
	ctx := tenantports.WithTenant(context.Background(), tenant, "", "")
	now := pgtest.Now()
	data := webauthnports.WebAuthnSession{Payload: json.RawMessage(`{"challenge":"crash","user_id":"dXNlci0x"}`)}

	store := &webauthnpg.WebAuthnSessionStore{Pool: db.Pool()}
	if err := store.Save(ctx, "key-crash", data, now.Add(5*time.Minute)); err != nil {
		t.Fatalf("save: %v", err)
	}

	db.CrashAndRecover(t)

	store = &webauthnpg.WebAuthnSessionStore{Pool: db.Pool()}
	got, err := store.Take(ctx, "key-crash", now.Add(time.Second))
	if err != nil || got == nil {
		t.Fatalf("take after recovery=%+v err=%v (want the saved challenge)", got, err)
	}
	var stored map[string]string
	if err := json.Unmarshal(got.Payload, &stored); err != nil || stored["challenge"] != "crash" {
		t.Fatalf("payload after recovery=%s (%v), want the saved challenge", got.Payload, err)
	}
}
