package db_postgres

import (
	"context"
	"testing"
	"time"

	sessiondomain "github.com/ambi/idmagic/idmagic/authentication/session/domain"
	sessionports "github.com/ambi/idmagic/idmagic/authentication/session/ports"
	"github.com/ambi/idmagic/idmagic/idmanagement"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	pgfixtures "github.com/ambi/idmagic/idmagic/shared/testing/fixtures_postgres"

	"github.com/jackc/pgx/v5"
)

//spec:covers REQ-OAUTH2-025: ログアウトの失効と通知の記録は、確定する前に止まるとどちらも残らず、確定するとどちらも残ること。失効済みのセッションでは通知を重ねて残さないこと。
func TestLogoutRevokerCommitsTheRevocationWithItsRecord(t *testing.T) {
	db := pgtest.Require(t)
	tenant := pgfixtures.SeedTenant(t, db)
	user := pgfixtures.SeedUser(t, idmanagement.NewPostgresModule(db).UserRepo, tenant.ID)
	ctx := withTenant(t.Context(), tenant)
	repo := &SessionRepository{Pool: db}
	now := pgtest.Now()
	session := &sessiondomain.LoginSession{
		ID: pgfixtures.NewUUID(t), TenantID: tenant.ID, UserID: user.ID,
		AuthTime: now.Unix(), AMR: []string{"pwd"}, ACR: "urn:idmagic:acr:pwd", ExpiresAt: now.Add(time.Hour),
	}
	if err := repo.Create(ctx, session); err != nil {
		t.Fatal(err)
	}
	logout := sessionports.Logout{TenantID: tenant.ID, SessionID: session.ID, Subject: user.ID, Issuer: "https://idp.example", At: now}
	records := 0
	record := func(context.Context, pgx.Tx, sessionports.Logout) { records++ }

	// 記録の途中で要求が打ち切られると、確定できない。
	canceled, cancel := context.WithCancel(ctx)
	stopped := LogoutRevoker{Sessions: repo, Record: func(context.Context, pgx.Tx, sessionports.Logout) { cancel() }}
	if revoked, err := stopped.RevokeForLogout(canceled, logout); err == nil {
		t.Fatalf("打ち切った RevokeForLogout = (%v, nil), want エラー", revoked)
	}
	if found, err := repo.Find(ctx, session.ID, now); err != nil || found == nil {
		t.Fatalf("確定しなかった失効の後の Find = (%+v, %v), want 有効なセッション", found, err)
	}

	revoker := LogoutRevoker{Sessions: repo, Record: record}
	if revoked, err := revoker.RevokeForLogout(ctx, logout); err != nil || !revoked {
		t.Fatalf("RevokeForLogout = (%v, %v), want true", revoked, err)
	}
	owned, err := repo.FindOwned(ctx, session.ID, user.ID)
	if err != nil || owned == nil || owned.RevokedAt == nil || owned.RevokeReason == nil || *owned.RevokeReason != spec.SessionEndLogout {
		t.Fatalf("FindOwned = (%+v, %v), want ログアウトによる失効", owned, err)
	}
	if revoked, err := revoker.RevokeForLogout(ctx, logout); err != nil || revoked {
		t.Fatalf("二度目の RevokeForLogout = (%v, %v), want false", revoked, err)
	}
	if records != 1 {
		t.Fatalf("記録 = %d 回, want 1", records)
	}
}
