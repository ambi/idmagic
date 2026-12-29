package oauth2

import (
	"context"
	"errors"

	clientports "github.com/ambi/idmagic/idmagic/oauth2/client/ports"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	clientpg "github.com/ambi/idmagic/idmagic/oauth2/internal/client/db_postgres"
	"github.com/ambi/idmagic/idmagic/oauth2/internal/db_postgres"
	postgres "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
	"github.com/jackc/pgx/v5"
)

// PostgresClientDeletionParticipants は、単独のクライアントの削除の Tx に参加する、ほかのモジュールの操作である。
// 組み立て地点が渡し、OAuth2 はほかのモジュールのテーブルへ直接書かない。
type PostgresClientDeletionParticipants struct {
	// DeleteBindingsInTx は、クライアントへの Agent の資格情報の束縛を消し、Agent 本体を残す。
	DeleteBindingsInTx func(ctx context.Context, tx pgx.Tx, tenantID, clientID string) error
	// QuotaInTx は、削除と同じ Tx で使用量を減らす保存先を返す。
	QuotaInTx func(pgx.Tx) tenantports.QuotaRepository
}

// clientDeletionWiring は、組み立て地点が選んだ単独の削除の参加者である。
type clientDeletionWiring struct {
	postgres *postgresClientDeletion
}

// WithPostgresClientDeletion は、単独のクライアントの削除を一つの PostgreSQL の Tx で確定する Module を返す。
func (m Module) WithPostgresClientDeletion(db postgres.DB, participants PostgresClientDeletionParticipants) Module {
	m.clientDeletion = clientDeletionWiring{postgres: &postgresClientDeletion{db: db, participants: participants}}
	return m
}

// StandaloneClientDeletion は、管理 API が使う単独のクライアントの削除を返す。
// 組み立て地点が参加者を設定していなければ nil を返し、管理 API の削除は失敗する。
func (m Module) StandaloneClientDeletion() clientports.ClientDeletion {
	if m.clientDeletion.postgres != nil {
		return *m.clientDeletion.postgres
	}
	return nil
}

type postgresClientDeletion struct {
	db           postgres.DB
	participants PostgresClientDeletionParticipants
}

func (d postgresClientDeletion) DeleteStandalone(ctx context.Context, tenantID, clientID string, checks ...func(*oauthdomain.OAuth2Client) error) error {
	if d.participants.DeleteBindingsInTx == nil || d.participants.QuotaInTx == nil {
		return errors.New("client deletion is not wired to its participants")
	}
	tx, err := d.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := db_postgres.New(tx)
	locked, err := q.LockClientForStandaloneDeletion(ctx, db_postgres.LockClientForStandaloneDeletionParams{TenantID: tenantID, ClientID: clientID})
	if errors.Is(err, pgx.ErrNoRows) {
		return clientports.ErrCatalogClientNotFound
	}
	if err != nil {
		return err
	}
	if err := clientports.StandaloneDeletionRefusal(locked.FirstParty, locked.ApplicationOwned); err != nil {
		return err
	}
	client, err := (&clientpg.OAuth2ClientRepository{Pool: postgres.BindTransaction(tx)}).FindByID(ctx, tenantID, clientID)
	if err != nil {
		return err
	}
	for _, check := range checks {
		if err := check(client); err != nil {
			return err
		}
	}
	consents, err := deleteClientStateInTx(ctx, q, tenantID, clientID)
	if err != nil {
		return err
	}
	if err := d.participants.DeleteBindingsInTx(ctx, tx, tenantID, clientID); err != nil {
		return err
	}
	if err := q.DeleteClient(ctx, db_postgres.DeleteClientParams{TenantID: tenantID, ClientID: clientID}); err != nil {
		return err
	}
	if err := releaseStandaloneClientQuota(ctx, d.participants.QuotaInTx(tx), tenantID, consents); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func releaseStandaloneClientQuota(ctx context.Context, quota tenantports.QuotaRepository, tenantID string, consents int) error {
	if err := quota.Decrement(ctx, tenantID, tenancydomain.ResourceOAuth2Clients, 1); err != nil {
		return err
	}
	if consents == 0 {
		return nil
	}
	return quota.Decrement(ctx, tenantID, tenancydomain.ResourceConsents, consents)
}
