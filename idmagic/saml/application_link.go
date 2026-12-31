package saml

import (
	"context"

	"github.com/ambi/idmagic/idmagic/saml/internal/db_postgres"
	samlports "github.com/ambi/idmagic/idmagic/saml/ports"
	postgres "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// LinkApplicationInTx は未結合の SP を、呼び出し側が作る Application へ同じ Tx で結ぶ。
func LinkApplicationInTx(ctx context.Context, tx pgx.Tx, tenantID, applicationID, entityID string) error {
	var id pgtype.UUID
	if err := id.Scan(applicationID); err != nil {
		return err
	}
	return db_postgres.New(tx).LinkApplication(ctx, db_postgres.LinkApplicationParams{
		ApplicationID: id, TenantID: tenantID, EntityID: entityID,
	})
}

// ServiceProviderAdministrationInTx は、呼び出し側の Tx に参加する SP の管理の操作を返す。
func ServiceProviderAdministrationInTx(tx pgx.Tx) samlports.ServiceProviderAdministration {
	return NewPostgresModule(postgres.BindTransaction(tx)).ServiceProviderAdministration()
}
