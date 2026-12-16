package db_postgres

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	sharedpg "github.com/ambi/idmagic/backend/shared/storage/db_postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// McpResourceServerRepository は MCP resource server 登録 を PostgreSQL に
// 永続化する。scopes は JSONB として保持する。すべての参照はテナント境界に閉じる。
// クエリは sqlc 生成。
type McpResourceServerRepository struct{ Pool sharedpg.DB }

func mcpResourceServerFromRow(row *McpResourceServer) (*oauthdomain.McpResourceServer, error) {
	m := &oauthdomain.McpResourceServer{
		TenantID:  row.TenantID,
		ID:        row.ID,
		Resource:  row.Resource,
		Name:      row.Name,
		ClientID:  row.ClientID.String,
		State:     oauthdomain.McpResourceServerState(row.State),
		CreatedAt: row.CreatedAt,
		UpdatedAt: row.UpdatedAt,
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
	if len(row.Hosting) > 0 {
		if err := json.Unmarshal(row.Hosting, &m.Hosting); err != nil {
			return nil, err
		}
	}
	if len(row.Downstream) > 0 {
		if err := json.Unmarshal(row.Downstream, &m.Downstream); err != nil {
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

func (r *McpResourceServerRepository) FindByClientID(ctx context.Context, tenantID, clientID string) (*oauthdomain.McpResourceServer, error) {
	row, err := New(r.Pool).GetMcpResourceServerByClientID(ctx, GetMcpResourceServerByClientIDParams{
		TenantID: tenantID, ClientID: pgtype.Text{String: clientID, Valid: clientID != ""},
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
	var downstream []byte
	hints, err := json.Marshal(m.ScopeHints)
	if err != nil {
		return err
	}
	hosting, err := json.Marshal(m.Hosting)
	if err == nil {
		downstream, err = json.Marshal(m.Downstream)
	}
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
		ClientID:    pgtype.Text{String: m.ClientID, Valid: m.ClientID != ""},
		AccessRules: accessRules,
		Hosting:     hosting,
		Downstream:  downstream,
		// AiApplicationIds は AI アプリとして許可したアプリケーションの ID である (REQ-OAUTH2-121)。
		AiApplicationIds: aiApplications,
		State:            string(m.State),
		CreatedAt:        m.CreatedAt,
		UpdatedAt:        m.UpdatedAt,
	})
}

func (r *McpResourceServerRepository) Delete(ctx context.Context, tenantID, resourceServerID string) error {
	return New(r.Pool).DeleteMcpResourceServer(ctx, DeleteMcpResourceServerParams{
		TenantID: tenantID, ID: resourceServerID,
	})
}

func (r *McpResourceServerRepository) SaveIfUnchanged(ctx context.Context, m *oauthdomain.McpResourceServer, expectedUpdatedAt time.Time) (bool, error) {
	var downstream []byte
	hints, err := json.Marshal(m.ScopeHints)
	if err != nil {
		return false, err
	}
	hosting, err := json.Marshal(m.Hosting)
	if err == nil {
		downstream, err = json.Marshal(m.Downstream)
	}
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
		ScopeHints: hints,
		TenantID:   m.TenantID, ID: m.ID, Name: m.Name, Scopes: scopes, ClientID: pgtype.Text{String: m.ClientID, Valid: m.ClientID != ""}, AccessRules: accessRules, Hosting: hosting, Downstream: downstream, AiApplicationIds: aiApplications, State: string(m.State), UpdatedAt: m.UpdatedAt, ExpectedUpdatedAt: expectedUpdatedAt,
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
