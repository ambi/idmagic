package bootstrap

import (
	"context"

	sessionports "github.com/ambi/idmagic/idmagic/authentication/session/ports"
	"github.com/ambi/idmagic/idmagic/oauth2"
	"github.com/jackc/pgx/v5"
)

// recordLogoutInTx はログアウトの失効と同じ Tx で、連携先へのログアウトの通知を残す。Authentication と
// OAuth2 のこの関係は、失効の所有者が通知を知らずに済むよう、ここで結ぶ。
func recordLogoutInTx(ctx context.Context, tx pgx.Tx, logout sessionports.Logout) {
	oauth2.RecordLogoutInTx(ctx, tx, oauth2.EndedSession{
		TenantID: logout.TenantID, Sid: logout.SessionID, Subject: logout.Subject, Issuer: logout.Issuer, At: logout.At,
	})
}
