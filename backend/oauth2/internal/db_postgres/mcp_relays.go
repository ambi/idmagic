package db_postgres

import (
	"context"

	oauthports "github.com/ambi/idmagic/backend/oauth2/ports"
	sharedpg "github.com/ambi/idmagic/backend/shared/storage/db_postgres"
	"github.com/jackc/pgx/v5"
)

// McpRelayRepository は接続先と Gateway の上流を一つのトランザクションで保存する (REQ-OAUTH2-140)。
type McpRelayRepository struct{ Pool sharedpg.DB }

func (r *McpRelayRepository) Save(ctx context.Context, registration oauthports.McpRelayRegistration) (bool, error) {
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	saved, err := saveMcpRelay(ctx, tx, registration)
	if err != nil || !saved {
		return false, err
	}
	return true, tx.Commit(ctx)
}

func saveMcpRelay(ctx context.Context, tx pgx.Tx, registration oauthports.McpRelayRegistration) (bool, error) {
	db := txDB{Tx: tx}
	servers, gateways := &McpResourceServerRepository{Pool: db}, &McpGatewayRepository{Pool: db}
	for _, server := range registration.ResourceServers {
		if err := servers.Save(ctx, server); err != nil {
			return false, bindingError(err)
		}
	}
	if registration.ExpectedUpdatedAt == nil {
		return true, gateways.Create(ctx, registration.Gateway)
	}
	return gateways.UpdateIfUnchanged(ctx, registration.Gateway, *registration.ExpectedUpdatedAt)
}

// txDB は、外側のトランザクションの中で既存の保存処理を使うために、トランザクションを DB として見せる。
// 入れ子の Begin はセーブポイントになる。
type txDB struct{ pgx.Tx }

func (txDB) Ping(context.Context) error { return nil }
