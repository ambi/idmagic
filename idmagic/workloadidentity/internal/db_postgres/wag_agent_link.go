package db_postgres

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	workloaddomain "github.com/ambi/idmagic/idmagic/workloadidentity/domain"
	workloadports "github.com/ambi/idmagic/idmagic/workloadidentity/internal/ports"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

func (r *WAGRepository) ListLinks(ctx context.Context, tenantID string, filter workloadports.WAGAgentLinkFilter) ([]workloaddomain.WAGAgentLink, error) {
	provider, validProvider := optionalUUID(filter.ProviderID)
	agent, validAgent := optionalUUID(filter.AgentID)
	if !validProvider || !validAgent {
		return []workloaddomain.WAGAgentLink{}, nil
	}
	return wagAgentLinksFromRows(New(r.Pool).ListWAGAgentLinks(ctx, ListWAGAgentLinksParams{TenantID: tenantID, ProviderID: provider, AgentID: agent}))
}

func (r *WAGRepository) LinksForSubject(ctx context.Context, tenantID, providerID, subject string) ([]workloaddomain.WAGAgentLink, error) {
	return wagAgentLinksFromRows(New(r.Pool).ListWAGAgentLinksForSubject(ctx, ListWAGAgentLinksForSubjectParams{
		TenantID: tenantID, ProviderID: providerID, ExternalSubject: subject,
	}))
}

func (r *WAGRepository) CreateLink(ctx context.Context, link workloaddomain.WAGAgentLink) (bool, error) {
	if !sharedpg.IsUUIDText(link.ProviderID) {
		return false, nil
	}
	params := CreateWAGAgentLinkParams{
		ID: link.ID, TenantID: link.TenantID, ProviderID: link.ProviderID, MatchKey: link.MatchKey(),
		Subject: pgtype.Text{String: link.Subject, Valid: link.Subject != ""},
		Enabled: link.Enabled, CreatedAt: link.CreatedAt, UpdatedAt: link.UpdatedAt,
	}
	if err := params.AgentID.Scan(link.AgentID); err != nil {
		return false, err
	}
	if link.Subject == "" {
		claims, err := json.Marshal(link.Claims)
		if err != nil {
			return false, err
		}
		params.Claims = claims
	}
	found := false
	err := pgx.BeginFunc(ctx, r.Pool, func(tx pgx.Tx) error {
		queries := New(tx)
		count, err := queries.AdvanceWAGProviderRevision(ctx, AdvanceWAGProviderRevisionParams{TenantID: link.TenantID, ID: link.ProviderID})
		if err != nil || count == 0 {
			return err
		}
		found = true
		return queries.CreateWAGAgentLink(ctx, params)
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return true, workloaddomain.ErrWAGAgentLinkConflict
	}
	return found, err
}

func (r *WAGRepository) UpdateLink(ctx context.Context, tenantID, id string, update workloadports.WAGAgentLinkUpdate, at time.Time) (*workloaddomain.WAGAgentLink, error) {
	params := UpdateWAGAgentLinkParams{TenantID: tenantID, ID: id, UpdatedAt: at}
	if update.AgentID != nil {
		if err := params.AgentID.Scan(*update.AgentID); err != nil {
			return nil, err
		}
	}
	if update.Enabled != nil {
		params.Enabled = pgtype.Bool{Bool: *update.Enabled, Valid: true}
	}
	return r.changeLink(ctx, tenantID, id, func(q *Queries) (*WorkloadWagAgentLink, error) { return q.UpdateWAGAgentLink(ctx, params) })
}

func (r *WAGRepository) DeleteLink(ctx context.Context, tenantID, id string) (*workloaddomain.WAGAgentLink, error) {
	return r.changeLink(ctx, tenantID, id, func(q *Queries) (*WorkloadWagAgentLink, error) {
		return q.DeleteWAGAgentLink(ctx, DeleteWAGAgentLinkParams{TenantID: tenantID, ID: id})
	})
}

// changeLink は発行元の行を先にロックする。作成と同じ順にロックして、同じ対象の作成とのデッドロックを防ぐ。
func (r *WAGRepository) changeLink(ctx context.Context, tenantID, id string, change func(*Queries) (*WorkloadWagAgentLink, error)) (*workloaddomain.WAGAgentLink, error) {
	if !sharedpg.IsUUIDText(id) {
		return nil, nil
	}
	var changed *workloaddomain.WAGAgentLink
	err := pgx.BeginFunc(ctx, r.Pool, func(tx pgx.Tx) error {
		queries := New(tx)
		count, err := queries.AdvanceWAGProviderRevisionByLink(ctx, AdvanceWAGProviderRevisionByLinkParams{TenantID: tenantID, ID: id})
		if err != nil || count == 0 {
			return err
		}
		row, err := change(queries)
		if err != nil {
			return err
		}
		link, err := wagAgentLinkFromRow(row)
		changed = &link
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return changed, nil
}

func optionalUUID(id string) (pgtype.UUID, bool) {
	var value pgtype.UUID
	if id == "" {
		return value, true
	}
	return value, value.Scan(id) == nil
}

func wagAgentLinksFromRows(rows []*WorkloadWagAgentLink, err error) ([]workloaddomain.WAGAgentLink, error) {
	if err != nil {
		return nil, err
	}
	links := make([]workloaddomain.WAGAgentLink, len(rows))
	for i, row := range rows {
		if links[i], err = wagAgentLinkFromRow(row); err != nil {
			return nil, err
		}
	}
	return links, nil
}

func wagAgentLinkFromRow(row *WorkloadWagAgentLink) (workloaddomain.WAGAgentLink, error) {
	link := workloaddomain.WAGAgentLink{
		ID: row.ID, TenantID: row.TenantID, ProviderID: row.ProviderID, Subject: row.Subject.String,
		Enabled: row.Enabled, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}
	if row.AgentID.Valid {
		link.AgentID = row.AgentID.String()
	}
	if row.Claims != nil {
		if err := json.Unmarshal(row.Claims, &link.Claims); err != nil {
			return workloaddomain.WAGAgentLink{}, err
		}
	}
	return link, nil
}
