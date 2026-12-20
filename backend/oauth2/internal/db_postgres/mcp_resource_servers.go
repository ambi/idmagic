package db_postgres

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	sharedpg "github.com/ambi/idmagic/backend/shared/storage/db_postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	oauthports "github.com/ambi/idmagic/backend/oauth2/ports"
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
	}
	if len(row.Scopes) > 0 {
		if err := json.Unmarshal(row.Scopes, &m.Scopes); err != nil {
			return nil, err
		}
	}
	if len(row.ScopeHints) > 0 {
		if err := json.Unmarshal(row.ScopeHints, &m.ScopeHints); err != nil {
			return nil, err
		}
	}
	if len(row.AccessRules) > 0 {
		if err := json.Unmarshal(row.AccessRules, &m.AccessRules); err != nil {
			return nil, err
		}
	}
	if len(row.AiApplicationIds) > 0 {
		if err := json.Unmarshal(row.AiApplicationIds, &m.AIApplicationIDs); err != nil {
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

func (r *McpResourceServerRepository) FindByID(ctx context.Context, tenantID, resourceServerID string) (*oauthdomain.McpResourceServer, error) {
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

func (r *McpResourceServerRepository) Save(ctx context.Context, m *oauthdomain.McpResourceServer) error {
	hints, err := json.Marshal(m.ScopeHints)
	if err != nil {
		return err
	}
	scopes, err := json.Marshal(m.Scopes)
	if err != nil {
		return err
	}
	rules := m.AccessRules
	if rules == nil {
		rules = []oauthdomain.ResourceAccessRule{}
	}
	accessRules, err := json.Marshal(rules)
	if err != nil {
		return err
	}
	aiApplications, err := marshalAIApplicationIDs(m.AIApplicationIDs)
	if err != nil {
		return err
	}
	return New(r.Pool).UpsertMcpResourceServer(ctx, UpsertMcpResourceServerParams{
		ScopeHints:  hints,
		TenantID:    m.TenantID,
		ID:          m.ID,
		Resource:    m.Resource,
		Name:        m.Name,
		Scopes:      scopes,
		AccessRules: accessRules,
		// AiApplicationIds は AI アプリとして許可したアプリケーションの ID である (REQ-OAUTH2-121)。
		AiApplicationIds:              aiApplications,
		AccessTokenTtlSeconds:         m.TokenLifetimeSeconds(),
		DpopBoundAccessTokensRequired: m.RequiresDPoP(),
		State:                         string(m.State),
		CreatedAt:                     m.CreatedAt,
		UpdatedAt:                     m.UpdatedAt,
	})
}

func (r *McpResourceServerRepository) Delete(ctx context.Context, tenantID, resourceServerID string) error {
	err := New(r.Pool).DeleteMcpResourceServer(ctx, DeleteMcpResourceServerParams{
		TenantID: tenantID, ID: resourceServerID,
	})
	// ON DELETE RESTRICT は 23001 (restrict_violation)、NO ACTION は 23503 で報告される。
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && (pgErr.Code == "23001" || pgErr.Code == "23503") && pgErr.ConstraintName == "mcp_gateway_routes_resource_server_id_fkey" {
		return oauthports.ErrMcpResourceServerInUse
	}
	return err
}

func (r *McpResourceServerRepository) SaveIfUnchanged(ctx context.Context, m *oauthdomain.McpResourceServer, expectedUpdatedAt time.Time) (bool, error) {
	hints, err := json.Marshal(m.ScopeHints)
	if err != nil {
		return false, err
	}
	scopes, err := json.Marshal(m.Scopes)
	if err != nil {
		return false, err
	}
	rules := m.AccessRules
	if rules == nil {
		rules = []oauthdomain.ResourceAccessRule{}
	}
	accessRules, err := json.Marshal(rules)
	if err != nil {
		return false, err
	}
	aiApplications, err := marshalAIApplicationIDs(m.AIApplicationIDs)
	if err != nil {
		return false, err
	}
	rows, err := New(r.Pool).UpdateMcpResourceServerIfUnchanged(ctx, UpdateMcpResourceServerIfUnchangedParams{
		AccessTokenTtlSeconds:         m.TokenLifetimeSeconds(),
		ScopeHints:                    hints,
		DpopBoundAccessTokensRequired: m.RequiresDPoP(),
		TenantID:                      m.TenantID, ID: m.ID, Name: m.Name, Scopes: scopes, AccessRules: accessRules, AiApplicationIds: aiApplications, State: string(m.State), UpdatedAt: m.UpdatedAt, ExpectedUpdatedAt: expectedUpdatedAt,
	})
	return rows == 1, err
}

// marshalAIApplicationIDs は、許可した AI アプリがない登録も null でなく空の配列で保存する。
func marshalAIApplicationIDs(ids []string) ([]byte, error) {
	if ids == nil {
		ids = []string{}
	}
	return json.Marshal(ids)
}
