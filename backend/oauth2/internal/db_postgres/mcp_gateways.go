package db_postgres

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	oauthports "github.com/ambi/idmagic/backend/oauth2/ports"
	sharedpg "github.com/ambi/idmagic/backend/shared/storage/db_postgres"
)

// McpGatewayRepository は Gateway の登録を PostgreSQL に保存する。上流と集約は JSONB に置き、公開パスと
// 接続先の束縛は mcp_gateway_routes に写して一意性と参照の制約に任せる (REQ-OAUTH2-127、REQ-OAUTH2-128)。
type McpGatewayRepository struct{ Pool sharedpg.DB }

func mcpGatewayFromRow(row *McpGateway) (*oauthdomain.McpGateway, error) {
	g := &oauthdomain.McpGateway{
		TenantID: row.TenantID, ID: row.ID, Name: row.Name, Hosting: oauthdomain.McpGatewayHosting(row.Hosting),
		ClientID: row.ClientID, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}
	if err := json.Unmarshal(row.Upstreams, &g.Upstreams); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(row.Aggregations, &g.Aggregations); err != nil {
		return nil, err
	}
	return g, g.Validate()
}

func oneMcpGateway(row *McpGateway, err error) (*oauthdomain.McpGateway, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return mcpGatewayFromRow(row)
}

func (r *McpGatewayRepository) ListAll(ctx context.Context, tenantID string) ([]*oauthdomain.McpGateway, error) {
	rows, err := New(r.Pool).ListMcpGatewaysByTenant(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	out := make([]*oauthdomain.McpGateway, 0, len(rows))
	for _, row := range rows {
		g, err := mcpGatewayFromRow(row)
		if err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, nil
}

func (r *McpGatewayRepository) FindByID(ctx context.Context, tenantID, gatewayID string) (*oauthdomain.McpGateway, error) {
	return oneMcpGateway(New(r.Pool).GetMcpGateway(ctx, GetMcpGatewayParams{TenantID: tenantID, ID: gatewayID}))
}

func (r *McpGatewayRepository) FindByClientID(ctx context.Context, tenantID, clientID string) (*oauthdomain.McpGateway, error) {
	if clientID == "" {
		return nil, nil
	}
	return oneMcpGateway(New(r.Pool).GetMcpGatewayByClientID(ctx, GetMcpGatewayByClientIDParams{TenantID: tenantID, ClientID: clientID}))
}

func (r *McpGatewayRepository) FindManagedByPath(ctx context.Context, tenantID, path string) (*oauthdomain.McpGateway, error) {
	return oneMcpGateway(New(r.Pool).GetManagedMcpGatewayByPath(ctx, GetManagedMcpGatewayByPathParams{TenantID: tenantID, Path: path}))
}

func (r *McpGatewayRepository) FindByResourceServer(ctx context.Context, tenantID, resourceServerID string) (*oauthdomain.McpGateway, error) {
	return oneMcpGateway(New(r.Pool).GetMcpGatewayByResourceServer(ctx, GetMcpGatewayByResourceServerParams{TenantID: tenantID, ResourceServerID: resourceServerID}))
}

func marshalMcpGateway(g *oauthdomain.McpGateway) (upstreams, aggregations []byte, err error) {
	ups := g.Upstreams
	if ups == nil {
		ups = []oauthdomain.McpGatewayUpstream{}
	}
	aggs := g.Aggregations
	if aggs == nil {
		aggs = []oauthdomain.McpGatewayAggregation{}
	}
	if upstreams, err = json.Marshal(ups); err != nil {
		return nil, nil, err
	}
	aggregations, err = json.Marshal(aggs)
	return upstreams, aggregations, err
}

// writeRoutes は Gateway の公開パスと接続先の束縛を置き換える。束縛の衝突は ErrMcpGatewayBindingTaken になる。
func writeRoutes(ctx context.Context, q *Queries, g *oauthdomain.McpGateway) error {
	if err := q.DeleteMcpGatewayRoutes(ctx, DeleteMcpGatewayRoutesParams{TenantID: g.TenantID, GatewayID: g.ID}); err != nil {
		return err
	}
	insert := func(path, resourceServerID string) error {
		return q.InsertMcpGatewayRoute(ctx, InsertMcpGatewayRouteParams{
			TenantID: g.TenantID, GatewayID: g.ID, Path: path, Managed: g.IsManaged(), ResourceServerID: resourceServerID,
		})
	}
	for _, upstream := range g.Upstreams {
		if err := insert(upstream.Path, upstream.ResourceServerID); err != nil {
			return err
		}
	}
	for _, aggregation := range g.Aggregations {
		if err := insert(aggregation.Path, aggregation.ResourceServerID); err != nil {
			return err
		}
	}
	return nil
}

// bindingError は一意性の違反を束縛の衝突へ、接続先の参照の違反を存在しない接続先へ写す。
func bindingError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && (pgErr.Code == "23505" || pgErr.Code == "23503") {
		return oauthports.ErrMcpGatewayBindingTaken
	}
	return err
}

func (r *McpGatewayRepository) Create(ctx context.Context, g *oauthdomain.McpGateway) error {
	upstreams, aggregations, err := marshalMcpGateway(g)
	if err != nil {
		return err
	}
	_, err = sharedpg.InTransaction(ctx, r.Pool, func(tx pgx.Tx) (struct{}, error) {
		q := New(r.Pool).WithTx(tx)
		if err := q.InsertMcpGateway(ctx, InsertMcpGatewayParams{
			TenantID: g.TenantID, ID: g.ID, Name: g.Name, Hosting: string(g.Hosting), ClientID: g.ClientID,
			Upstreams: upstreams, Aggregations: aggregations, CreatedAt: g.CreatedAt, UpdatedAt: g.UpdatedAt,
		}); err != nil {
			return struct{}{}, err
		}
		return struct{}{}, writeRoutes(ctx, q, g)
	})
	return bindingError(err)
}

func (r *McpGatewayRepository) UpdateIfUnchanged(ctx context.Context, g *oauthdomain.McpGateway, expectedUpdatedAt time.Time) (bool, error) {
	upstreams, aggregations, err := marshalMcpGateway(g)
	if err != nil {
		return false, err
	}
	updated, err := sharedpg.InTransaction(ctx, r.Pool, func(tx pgx.Tx) (bool, error) {
		q := New(r.Pool).WithTx(tx)
		rows, err := q.UpdateMcpGatewayIfUnchanged(ctx, UpdateMcpGatewayIfUnchangedParams{
			TenantID: g.TenantID, ID: g.ID, Name: g.Name, ClientID: g.ClientID, Upstreams: upstreams,
			Aggregations: aggregations, UpdatedAt: g.UpdatedAt, ExpectedUpdatedAt: expectedUpdatedAt,
		})
		if err != nil || rows == 0 {
			return false, err
		}
		return true, writeRoutes(ctx, q, g)
	})
	return updated, bindingError(err)
}

func (r *McpGatewayRepository) Delete(ctx context.Context, tenantID, gatewayID string) error {
	return New(r.Pool).DeleteMcpGateway(ctx, DeleteMcpGatewayParams{TenantID: tenantID, ID: gatewayID})
}
