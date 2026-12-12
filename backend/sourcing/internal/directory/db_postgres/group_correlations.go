package db_postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	sharedpg "github.com/ambi/idmagic/backend/shared/storage/db_postgres"
	directoryports "github.com/ambi/idmagic/backend/sourcing/directory/ports"
	directoryinternalports "github.com/ambi/idmagic/backend/sourcing/internal/directory/ports"
)

// GroupCorrelationRepository は Connector ごとの Group の対応を PostgreSQL に保存する。
// 対応の Group を削除すると、外部キーが対応も消す。
type GroupCorrelationRepository struct{ Pool sharedpg.DB }

var (
	_ directoryinternalports.GroupCorrelationRepository = (*GroupCorrelationRepository)(nil)
	_ directoryports.GroupCorrelationWriter             = (*GroupCorrelationRepository)(nil)
)

func (r *GroupCorrelationRepository) SaveGroupCorrelation(ctx context.Context, c directoryports.GroupCorrelation) error {
	return New(r.Pool).SaveDirectoryGroupCorrelation(ctx, SaveDirectoryGroupCorrelationParams{
		TenantID: c.TenantID, ConnectorID: c.ConnectorID, ExternalID: c.ExternalID, GroupID: c.GroupID, LastSeenRunID: c.LastSeenRunID,
	})
}

func (r *GroupCorrelationRepository) Find(ctx context.Context, tenantID, connectorID, externalID string) (*directoryports.GroupCorrelation, error) {
	row, err := New(r.Pool).FindDirectoryGroupCorrelation(ctx, FindDirectoryGroupCorrelationParams{
		TenantID: tenantID, ConnectorID: connectorID, ExternalID: externalID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return new(groupCorrelationToPort(row)), nil
}

func (r *GroupCorrelationRepository) List(ctx context.Context, tenantID, connectorID string) ([]directoryports.GroupCorrelation, error) {
	rows, err := New(r.Pool).ListDirectoryGroupCorrelations(ctx, ListDirectoryGroupCorrelationsParams{TenantID: tenantID, ConnectorID: connectorID})
	if err != nil {
		return nil, err
	}
	result := make([]directoryports.GroupCorrelation, len(rows))
	for n, row := range rows {
		result[n] = groupCorrelationToPort(row)
	}
	return result, nil
}

func (r *GroupCorrelationRepository) MarkSeen(ctx context.Context, tenantID, connectorID, externalID, runID string) error {
	return New(r.Pool).MarkDirectoryGroupCorrelationSeen(ctx, MarkDirectoryGroupCorrelationSeenParams{
		RunID: runID, TenantID: tenantID, ConnectorID: connectorID, ExternalID: externalID,
	})
}

func (r *GroupCorrelationRepository) Delete(ctx context.Context, tenantID, connectorID, externalID string) error {
	return New(r.Pool).DeleteDirectoryGroupCorrelation(ctx, DeleteDirectoryGroupCorrelationParams{
		TenantID: tenantID, ConnectorID: connectorID, ExternalID: externalID,
	})
}

func (r *GroupCorrelationRepository) CorrelatedGroupIDs(ctx context.Context, tenantID string, groupIDs []string) (map[string]bool, error) {
	ids := make([]string, 0, len(groupIDs))
	for _, id := range groupIDs {
		// 列は uuid なので、形式の外の ID は対応を持たないものとして問い合わせない。
		if sharedpg.IsUUIDText(id) {
			ids = append(ids, id)
		}
	}
	result := map[string]bool{}
	if len(ids) == 0 {
		return result, nil
	}
	rows, err := New(r.Pool).ListDirectoryCorrelatedGroupIDs(ctx, ListDirectoryCorrelatedGroupIDsParams{TenantID: tenantID, GroupIds: ids})
	if err != nil {
		return nil, err
	}
	for _, id := range rows {
		result[id] = true
	}
	return result, nil
}

func groupCorrelationToPort(row *DirectoryGroupCorrelation) directoryports.GroupCorrelation {
	return directoryports.GroupCorrelation{
		TenantID: row.TenantID, ConnectorID: row.ConnectorID, ExternalID: row.ExternalID,
		GroupID: row.GroupID, LastSeenRunID: row.LastSeenRunID,
	}
}
