package db_postgres

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	"github.com/jackc/pgx/v5"

	sharedpg "github.com/ambi/idmagic/backend/shared/storage/db_postgres"
	wsfeddomain "github.com/ambi/idmagic/backend/wsfederation/domain"
	wsfedports "github.com/ambi/idmagic/backend/wsfederation/ports"
)

func LockEntraDomains(ctx context.Context, tx pgx.Tx, tenantID string) ([]string, string, error) {
	row, err := New(tx).GetWsFedRelyingPartyForUpdate(ctx, GetWsFedRelyingPartyForUpdateParams{
		TenantID: tenantID, Wtrealm: wsfeddomain.EntraRealm,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, "", nil
	}
	if err != nil {
		return nil, "", err
	}
	rp, err := relyingPartyFromRow(row)
	if err != nil || rp.EntraProfile == nil {
		return nil, "", err
	}
	domains := make([]string, 0, len(rp.EntraProfile.Domains))
	for _, domain := range rp.EntraProfile.Domains {
		domains = append(domains, domain.Domain)
	}
	slices.Sort(domains)
	return domains, rp.ApplicationID, nil
}

var _ wsfedports.WsFedRelyingPartyRepository = (*WsFedRelyingPartyRepository)(nil)

// WsFedRelyingPartyRepository は WS-Federation RP trust の PostgreSQL 実装。
// クエリは sqlc 生成で管理する (wi-174)。
type WsFedRelyingPartyRepository struct {
	Pool                   sharedpg.DB
	DeleteEntraApplication func(context.Context, pgx.Tx, string, string) error
}

func relyingPartyFromRow(row *WsfedRelyingParty) (*wsfeddomain.WsFedRelyingParty, error) {
	rp := &wsfeddomain.WsFedRelyingParty{
		TenantID: row.TenantID, Wtrealm: row.Wtrealm, DisplayName: row.DisplayName,
		ApplicationID: sharedpg.UUIDString(row.ApplicationID),
		Audience:      row.Audience, TokenType: wsfeddomain.WsFedTokenType(row.TokenType),
		CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}
	if err := json.Unmarshal(row.ReplyUrls, &rp.ReplyURLs); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(row.ClaimPolicy, &rp.ClaimPolicy); err != nil {
		return nil, err
	}
	if len(row.EntraProfile) > 0 && string(row.EntraProfile) != "null" {
		profile := &rp.EntraProfile
		if err := json.Unmarshal(row.EntraProfile, profile); err != nil {
			return nil, err
		}
	}
	return rp, nil
}

func (r *WsFedRelyingPartyRepository) FindByWtrealm(ctx context.Context, tenantID, wtrealm string) (*wsfeddomain.WsFedRelyingParty, error) {
	row, err := New(r.Pool).GetWsFedRelyingParty(ctx, GetWsFedRelyingPartyParams{TenantID: tenantID, Wtrealm: wtrealm})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return relyingPartyFromRow(row)
}

func (r *WsFedRelyingPartyRepository) ListAll(ctx context.Context, tenantID string) ([]*wsfeddomain.WsFedRelyingParty, error) {
	rows, err := New(r.Pool).ListWsFedRelyingPartiesByTenant(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	out := make([]*wsfeddomain.WsFedRelyingParty, 0, len(rows))
	for _, row := range rows {
		rp, err := relyingPartyFromRow(row)
		if err != nil {
			return nil, err
		}
		out = append(out, rp)
	}
	return out, nil
}

func (r *WsFedRelyingPartyRepository) Save(ctx context.Context, rp *wsfeddomain.WsFedRelyingParty) error {
	return writeRelyingParty(ctx, r.Pool, rp)
}

// Update はトランザクションの中で行を FOR UPDATE で固定して読み直し、change の結果を当てる。
// 行がなければ固定するものがないので、change に nil を渡し、作成は Save に任せる。
func (r *WsFedRelyingPartyRepository) Update(ctx context.Context, tenantID, wtrealm string, change wsfedports.RelyingPartyChange) error {
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var current *wsfeddomain.WsFedRelyingParty
	row, err := New(tx).GetWsFedRelyingPartyForUpdate(ctx, GetWsFedRelyingPartyForUpdateParams{TenantID: tenantID, Wtrealm: wtrealm})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return err
	default:
		if current, err = relyingPartyFromRow(row); err != nil {
			return err
		}
	}
	outcome, err := change(current)
	if err != nil {
		return err
	}
	switch {
	case outcome == wsfedports.RelyingPartySaved && current != nil:
		err = writeRelyingParty(ctx, tx, current)
	case outcome == wsfedports.RelyingPartyDeleted:
		if current != nil && current.EntraProfile != nil && current.ApplicationID != "" {
			if r.DeleteEntraApplication == nil {
				return errors.New("missing configuration for Entra application deletion")
			}
			if err := r.DeleteEntraApplication(ctx, tx, tenantID, current.ApplicationID); err != nil {
				return err
			}
		}
		err = New(tx).DeleteWsFedRelyingParty(ctx, DeleteWsFedRelyingPartyParams{TenantID: tenantID, Wtrealm: wtrealm})
	default:
		return nil
	}
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func writeRelyingParty(ctx context.Context, db DBTX, rp *wsfeddomain.WsFedRelyingParty) error {
	replyURLs, err := json.Marshal(rp.ReplyURLs)
	if err != nil {
		return err
	}
	claimPolicy, err := json.Marshal(rp.ClaimPolicy)
	if err != nil {
		return err
	}
	var entraProfile []byte
	if rp.EntraProfile != nil {
		entraProfile, err = json.Marshal(rp.EntraProfile)
		if err != nil {
			return err
		}
	}
	return New(db).UpsertWsFedRelyingParty(ctx, UpsertWsFedRelyingPartyParams{
		TenantID: rp.TenantID, Wtrealm: rp.Wtrealm, DisplayName: rp.DisplayName, ReplyUrls: replyURLs,
		Audience: rp.Audience, TokenType: string(rp.TokenType), ClaimPolicy: claimPolicy, EntraProfile: entraProfile,
		CreatedAt: rp.CreatedAt, UpdatedAt: rp.UpdatedAt,
	})
}

func (r *WsFedRelyingPartyRepository) Delete(ctx context.Context, tenantID, wtrealm string) error {
	return New(r.Pool).DeleteWsFedRelyingParty(ctx, DeleteWsFedRelyingPartyParams{TenantID: tenantID, Wtrealm: wtrealm})
}
