package db_postgres

import (
	"context"

	sessionports "github.com/ambi/idmagic/idmagic/authentication/session/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"

	"github.com/jackc/pgx/v5"
)

// RecordLogoutInTx は、ログアウトの失効と同時に確定する作用である。失敗しても失効を妨げないので、エラーを返さない。
// Authentication は呼び先を知らず、組み立て地点が結ぶ。
type RecordLogoutInTx func(ctx context.Context, tx pgx.Tx, logout sessionports.Logout)

// LogoutRevoker は、失効と Record の書き込みを一つのトランザクションで確定する。
type LogoutRevoker struct {
	Pool   sharedpg.DB
	Record RecordLogoutInTx
}

func (r LogoutRevoker) RevokeForLogout(ctx context.Context, logout sessionports.Logout) (bool, error) {
	return sharedpg.InTransaction(ctx, r.Pool, func(tx pgx.Tx) (bool, error) {
		revoked, err := (&SessionRepository{Pool: sharedpg.BindTransaction(tx)}).Revoke(ctx, logout.SessionID, spec.SessionEndLogout, logout.At)
		if err != nil || !revoked {
			return false, err
		}
		r.Record(ctx, tx, logout)
		return true, nil
	})
}

var _ sessionports.LogoutRevoker = LogoutRevoker{}
