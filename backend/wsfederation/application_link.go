package wsfederation

import (
	"context"
	"time"

	wsfeddomain "github.com/ambi/idmagic/backend/wsfederation/domain"
	"github.com/ambi/idmagic/backend/wsfederation/internal/db_postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// CreateEntraInTx は、Application が Microsoft 365 のアプリを作る確定の中で、ドメインのない Entra の連携を
// 作る。同じテナントに同じ Entra のテナント ID の連携があれば wsfeddomain.ErrEntraTenantInUse を返す。
func CreateEntraInTx(ctx context.Context, tx pgx.Tx, tenantID, applicationID, entraTenantID string) error {
	return db_postgres.InsertEntraRelyingParty(ctx, tx, wsfeddomain.NewEntraRelyingParty(tenantID, applicationID, entraTenantID, time.Now().UTC()))
}

// LinkApplicationInTx は未結合の RP を、呼び出し側が作る Application へ同じ Tx で結ぶ。
func LinkApplicationInTx(ctx context.Context, tx pgx.Tx, tenantID, applicationID, wtrealm string) error {
	var id pgtype.UUID
	if err := id.Scan(applicationID); err != nil {
		return err
	}
	return db_postgres.New(tx).LinkApplication(ctx, db_postgres.LinkApplicationParams{
		ApplicationID: id, TenantID: tenantID, Wtrealm: wtrealm,
	})
}
