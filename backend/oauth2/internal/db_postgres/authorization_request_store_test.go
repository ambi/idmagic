package db_postgres_test

import (
	"context"
	"sync"
	"testing"
	"time"

	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	oauth2postgres "github.com/ambi/idmagic/backend/oauth2/internal/db_postgres"
	"github.com/ambi/idmagic/backend/shared/spec"
	pgtest "github.com/ambi/idmagic/backend/shared/storage/testing_postgres"
	tenantports "github.com/ambi/idmagic/backend/tenancy/ports"
)

// TestAuthorizationRequestStore は /authorize 中間状態の tx 直列化された状態遷移 を
// 検証する。Save/Find、UpdateState の TransitionAuthorizationCodeFlow、AttachAuthentication、
// 不正遷移エラー、tenant 分離、GC を memory adapter とのパリティで確認する。
func TestAuthorizationRequestStore(t *testing.T) {
	db := pgtest.Require(t)
	tenant := seedTenant(t, db)
	other := seedTenant(t, db)
	ctx := tenantports.WithTenant(context.Background(), tenant, "", "")
	otherCtx := tenantports.WithTenant(context.Background(), other, "", "")
	store := &oauth2postgres.AuthorizationRequestStore{Pool: db}
	now := pgtest.Now()

	req := &oauthdomain.AuthorizationRequest{
		ID: "req-1", TenantID: tenant.ID, State: spec.AuthFlowReceived, ClientID: "client-1",
		RedirectURI: "https://c/cb", ResponseType: spec.ResponseTypeCode, Scope: "openid",
		ExpiresAt: now.Add(time.Minute),
	}
	if err := store.Save(ctx, req); err != nil {
		t.Fatalf("save: %v", err)
	}
	got, err := store.Find(ctx, "req-1")
	if err != nil || got == nil || got.State != spec.AuthFlowReceived || got.ClientID != "client-1" {
		t.Fatalf("find: %v %+v", err, got)
	}
	if err := store.UpdateState(ctx, "req-1", spec.AuthFlowAuthenticationPending); err != nil {
		t.Fatalf("update state: %v", err)
	}
	if got, err := store.Find(ctx, "req-1"); err != nil || got == nil || got.State != spec.AuthFlowAuthenticationPending {
		t.Fatalf("find after transition=%+v err=%v (want authentication_pending)", got, err)
	}
	if err := store.AttachAuthentication(ctx, "req-1", "user-1", now.Unix(), []string{"pwd"}, "acr-1", "sid-1"); err != nil {
		t.Fatalf("attach: %v", err)
	}
	got, err = store.Find(ctx, "req-1")
	if err != nil || got == nil || got.UserID == nil || *got.UserID != "user-1" ||
		got.ACR == nil || *got.ACR != "acr-1" || got.Sid == nil || *got.Sid != "sid-1" ||
		len(got.AMR) != 1 || got.AMR[0] != "pwd" {
		t.Fatalf("find after attach=%+v err=%v", got, err)
	}
	// invalid transition: authentication_pending → exchanged is not a legal edge.
	if err := store.UpdateState(ctx, "req-1", spec.AuthFlowExchanged); err == nil {
		t.Fatal("invalid transition: want error")
	}
	// missing id
	if err := store.UpdateState(ctx, "missing", spec.AuthFlowAuthenticationPending); err == nil {
		t.Fatal("update missing: want error")
	}
	// tenant isolation
	if got, err := store.Find(otherCtx, "req-1"); err != nil || got != nil {
		t.Fatalf("cross-tenant find=%+v err=%v (want nil)", got, err)
	}
	// pending response: 保存した応答は一度だけ取り出せ、別のテナントからは取り出せない。
	if err := store.SetPendingResponse(ctx, "missing", map[string]string{"code": "c"}); err == nil {
		t.Fatal("set pending on missing: want error")
	}
	if err := store.SetPendingResponse(ctx, "req-1", map[string]string{"code": "c-1", "state": "s"}); err != nil {
		t.Fatalf("set pending: %v", err)
	}
	if taken, err := store.TakePendingResponse(otherCtx, "req-1"); err != nil || taken != nil {
		t.Fatalf("cross-tenant take=%v err=%v (want nil)", taken, err)
	}
	if got, err := store.Find(ctx, "req-1"); err != nil || got == nil || got.State != spec.AuthFlowAuthenticationPending || got.UserID == nil {
		t.Fatalf("set pending must keep the rest of the record: %+v err=%v", got, err)
	}
	var wg sync.WaitGroup
	results := make([]map[string]string, 4)
	errs := make([]error, len(results))
	for i := range results {
		wg.Go(func() { results[i], errs[i] = store.TakePendingResponse(ctx, "req-1") })
	}
	wg.Wait()
	delivered := 0
	for i, taken := range results {
		if errs[i] != nil {
			t.Fatalf("concurrent take: %v", errs[i])
		}
		if taken != nil {
			delivered++
			if taken["code"] != "c-1" || taken["state"] != "s" {
				t.Fatalf("take=%v, want the saved parameters", taken)
			}
		}
	}
	if delivered != 1 {
		t.Fatalf("concurrent takes delivered the response %d times, want exactly once", delivered)
	}
	if taken, err := store.TakePendingResponse(ctx, "missing"); err != nil || taken != nil {
		t.Fatalf("take on missing=%v err=%v (want nil)", taken, err)
	}
	// GC
	expired := &oauthdomain.AuthorizationRequest{ID: "req-exp", TenantID: tenant.ID, State: spec.AuthFlowReceived, ClientID: "c", ExpiresAt: now.Add(-time.Second)}
	if err := store.Save(ctx, expired); err != nil {
		t.Fatalf("save expired: %v", err)
	}
	if n, err := store.DeleteExpiredBatch(ctx, now, 100); err != nil || n < 1 {
		t.Fatalf("gc n=%d err=%v (want >=1)", n, err)
	}
}
