package oauth2

import (
	"context"

	clientports "github.com/ambi/idmagic/idmagic/oauth2/client/ports"
	"github.com/ambi/idmagic/idmagic/oauth2/internal/db_postgres"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	postgres "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// LinkApplicationInTx は未結合のクライアントを、呼び出し側が作る Application へ同じ Tx で結ぶ。
func LinkApplicationInTx(ctx context.Context, tx pgx.Tx, tenantID, applicationID, clientID string) error {
	var id pgtype.UUID
	if err := id.Scan(applicationID); err != nil {
		return err
	}
	return db_postgres.New(tx).LinkApplication(ctx, db_postgres.LinkApplicationParams{
		ApplicationID: id, TenantID: tenantID, ClientID: clientID,
	})
}

// ClientAdministrationInTx は、呼び出し側の Tx に参加するクライアントの更新操作と、同じ Tx の保存先を返す。
// 使用量を変える作成と削除には使わない。emit は、呼び出し側が確定した後にだけ外へ発行する。
func ClientAdministrationInTx(tx pgx.Tx, emit func(spec.DomainEvent)) (clientports.ClientAdministration, clientports.OAuth2ClientRepository) {
	bound := NewPostgresModule(postgres.BindTransaction(tx))
	return bound.ClientAdministration(emit, nil), bound.ClientRepo
}
