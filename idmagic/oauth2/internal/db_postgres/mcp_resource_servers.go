package db_postgres

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// McpResourceServerRepository は MCP resource server 登録 を PostgreSQL に
// 永続化する。scopes は JSONB として保持する。すべての参照はテナント境界に閉じる。
// クエリは sqlc 生成。
type McpResourceServerRepository struct{ Pool sharedpg.DB }

func mcpResourceServerFromRow(row *McpResourceServer) (*oauthdomain.McpResourceServer, error) {
	m := &oauthdomain.McpResourceServer{
		TenantID:              row.TenantID,
		ID:                    row.ID,
		Resource:              row.Resource,
		Name:                  row.Name,
		State:                 oauthdomain.McpResourceServerState(row.State),
		CreatedAt:             row.CreatedAt,
		UpdatedAt:             row.UpdatedAt,
		AccessTokenTTLSeconds: row.AccessTokenTtlSeconds,
		DPoPRequired:          &row.DpopBoundAccessTokensRequired,
		ClientID:              row.ClientID.String,
	}
	if len(row.Downstream) > 0 {
		if err := json.Unmarshal(row.Downstream, &m.Downstream); err != nil {
			return nil, err
		}
	}
	if len(row.Scopes) > 0 {
		if err := json.Unmarshal(row.Scopes, &m.Scopes); err != nil {
			return nil, err
		}
	}
	if len(row.ScopeDescriptions) > 0 {
		if err := json.Unmarshal(row.ScopeDescriptions, &m.ScopeDescriptions); err != nil {
			return nil, err
		}
	}
	return m, m.Validate()
}

func (r *McpResourceServerRepository) ListAll(ctx context.Context, tenantID string) ([]*oauthdomain.McpResourceServer, error) {
	rows, err := New(r.Pool).ListMcpResourceServersByTenant(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	return mcpResourceServersFromRows(rows)
}

func mcpResourceServersFromRows(rows []*McpResourceServer) ([]*oauthdomain.McpResourceServer, error) {
	out := make([]*oauthdomain.McpResourceServer, 0, len(rows))
	for _, row := range rows {
		m, err := mcpResourceServerFromRow(row)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, nil
}

func (r *McpResourceServerRepository) ListByClientID(ctx context.Context, tenantID, clientID string) ([]*oauthdomain.McpResourceServer, error) {
	if clientID == "" {
		return nil, nil
	}
	rows, err := New(r.Pool).ListMcpResourceServersByClient(ctx, ListMcpResourceServersByClientParams{TenantID: tenantID, ClientID: clientID})
	if err != nil {
		return nil, err
	}
	return mcpResourceServersFromRows(rows)
}

func marshalDownstream(downstream *oauthdomain.McpDownstream) ([]byte, error) {
	if downstream == nil {
		return nil, nil
	}
	return json.Marshal(downstream)
}

func nullableText(value string) pgtype.Text { return pgtype.Text{String: value, Valid: value != ""} }

func (r *McpResourceServerRepository) FindByID(ctx context.Context, tenantID, resourceServerID string) (*oauthdomain.McpResourceServer, error) {
	if !sharedpg.IsUUIDText(resourceServerID) {
		return nil, nil
	}
	row, err := New(r.Pool).GetMcpResourceServer(ctx, GetMcpResourceServerParams{
		TenantID: tenantID, ID: resourceServerID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return mcpResourceServerFromRow(row)
}

func (r *McpResourceServerRepository) FindByResource(ctx context.Context, tenantID, resource string) (*oauthdomain.McpResourceServer, error) {
	row, err := New(r.Pool).GetMcpResourceServerByResource(ctx, GetMcpResourceServerByResourceParams{
		TenantID: tenantID, Resource: resource,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return mcpResourceServerFromRow(row)
}

func (r *McpResourceServerRepository) Create(ctx context.Context, m *oauthdomain.McpResourceServer) error {
	if err := m.Validate(); err != nil {
		return err
	}
	descriptions, err := json.Marshal(m.ScopeDescriptions)
	if err != nil {
		return err
	}
	downstream, err := marshalDownstream(m.Downstream)
	if err != nil {
		return err
	}
	scopes, err := json.Marshal(m.Scopes)
	if err != nil {
		return err
	}
	return New(r.Pool).CreateMcpResourceServer(ctx, CreateMcpResourceServerParams{
		ScopeDescriptions:             descriptions,
		ClientID:                      nullableText(m.ClientID),
		Downstream:                    downstream,
		TenantID:                      m.TenantID,
		ID:                            m.ID,
		Resource:                      m.Resource,
		Name:                          m.Name,
		Scopes:                        scopes,
		AccessTokenTtlSeconds:         m.TokenLifetimeSeconds(),
		DpopBoundAccessTokensRequired: m.RequiresDPoP(),
		State:                         string(m.State),
		CreatedAt:                     m.CreatedAt,
		UpdatedAt:                     m.UpdatedAt,
	})
}

func (r *McpResourceServerRepository) Delete(ctx context.Context, tenantID, resourceServerID string) error {
	if !sharedpg.IsUUIDText(resourceServerID) {
		return nil
	}
	return New(r.Pool).DeleteMcpResourceServer(ctx, DeleteMcpResourceServerParams{
		TenantID: tenantID, ID: resourceServerID,
	})
}

func (r *McpResourceServerRepository) SaveIfUnchanged(ctx context.Context, m *oauthdomain.McpResourceServer, expectedUpdatedAt time.Time) (bool, error) {
	if err := m.Validate(); err != nil {
		return false, err
	}
	descriptions, err := json.Marshal(m.ScopeDescriptions)
	if err != nil {
		return false, err
	}
	downstream, err := marshalDownstream(m.Downstream)
	if err != nil {
		return false, err
	}
	scopes, err := json.Marshal(m.Scopes)
	if err != nil {
		return false, err
	}
	rows, err := New(r.Pool).UpdateMcpResourceServerIfUnchanged(ctx, UpdateMcpResourceServerIfUnchangedParams{
		AccessTokenTtlSeconds:         m.TokenLifetimeSeconds(),
		ScopeDescriptions:             descriptions,
		ClientID:                      nullableText(m.ClientID),
		Downstream:                    downstream,
		DpopBoundAccessTokensRequired: m.RequiresDPoP(),
		TenantID:                      m.TenantID, ID: m.ID, Name: m.Name, Scopes: scopes, State: string(m.State), UpdatedAt: m.UpdatedAt, ExpectedUpdatedAt: expectedUpdatedAt,
	})
	return rows == 1, err
}
