package wsfederation

import (
	"context"

	"github.com/ambi/idmagic/idmagic/shared/clock"
	postgres "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	wsfeddomain "github.com/ambi/idmagic/idmagic/wsfederation/domain"
	"github.com/ambi/idmagic/idmagic/wsfederation/internal/db_postgres"
	wsfedports "github.com/ambi/idmagic/idmagic/wsfederation/ports"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// CreateEntraInTx は、Application が Microsoft 365 のアプリを作る確定の中で、ドメインのない Entra の連携を
// 作る。同じテナントに同じ Entra のテナント ID の連携があれば wsfeddomain.ErrEntraTenantInUse を返す。
func CreateEntraInTx(ctx context.Context, tx pgx.Tx, tenantID, applicationID, entraTenantID string) error {
	return db_postgres.InsertEntraRelyingParty(ctx, tx, wsfeddomain.NewEntraRelyingParty(tenantID, applicationID, entraTenantID, clock.Now()))
}

// PrepareApplicationDeletionInTx は、Application がアプリを削除する確定の中で、そのアプリの Entra の連携を
// 固定する。ドメインが残れば wsfeddomain.ErrEntraFederationDomainsRemain を返す。連携は、Application の削除が
// 外部キーで連鎖して消す。
func PrepareApplicationDeletionInTx(ctx context.Context, tx pgx.Tx, tenantID, applicationID string) error {
	return db_postgres.LockEntraForDeletion(ctx, tx, tenantID, applicationID)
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

// RelyingPartyAdministrationInTx は、呼び出し側の Tx に参加する RP の管理の操作を返す。
// UsernameToken の識別子を検査しないので、設定の更新には使わない。
func RelyingPartyAdministrationInTx(tx pgx.Tx) wsfedports.RelyingPartyAdministration {
	return NewPostgresModule(postgres.BindTransaction(tx)).RelyingPartyAdministration()
}
