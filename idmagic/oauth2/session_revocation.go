package oauth2

import (
	"context"

	tokenpostgres "github.com/ambi/idmagic/idmagic/oauth2/internal/token/db_postgres"
	postgres "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"

	"github.com/jackc/pgx/v5"
)

// RevokeSessionTokensInTx は、ログインセッション sid で発行したリフレッシュトークンを、呼び出し側のトランザクションで
// すべて失効させる。セッションの失効と一緒に確定させるため、組み立て地点が Authentication へ渡す。
func RevokeSessionTokensInTx(ctx context.Context, tx pgx.Tx, tenantID, sid string) error {
	return (&tokenpostgres.RefreshTokenStore{Pool: postgres.BindTransaction(tx)}).RevokeBySid(ctx, tenantID, sid)
}
