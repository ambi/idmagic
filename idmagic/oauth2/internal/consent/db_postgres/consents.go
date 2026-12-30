package db_postgres

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	consentports "github.com/ambi/idmagic/idmagic/oauth2/consent/ports"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	oauth2pg "github.com/ambi/idmagic/idmagic/oauth2/internal/db_postgres"
	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
)

// ConsentRepository は Consent を PostgreSQL に永続化する。クエリは sqlc 生成;
// Pool は oauth2pg.DBTX を構造的に満たす。
type ConsentRepository struct{ Pool sharedpg.DB }

func (r *ConsentRepository) DeleteForClient(ctx context.Context, tenantID, clientID string) (int, error) {
	count, err := oauth2pg.New(r.Pool).DeleteConsentsForClient(ctx, oauth2pg.DeleteConsentsForClientParams{TenantID: tenantID, ClientID: clientText(clientID)})
	return int(count), err
}

// consentRow は、問い合わせごとに生成される行の型に共通する列である。
type consentRow struct {
	user                  string
	clientID              pgtype.Text
	agentID               pgtype.UUID
	scopes                []byte
	grantedAt, expiresAt  time.Time
	revokedAt, lastUsedAt pgtype.Timestamptz
}

func uuidText(value pgtype.UUID) string {
	if !value.Valid {
		return ""
	}
	return value.String()
}

// clientText は、URL の形もとる client_id を、同意の行の列の値にする。
func clientText(clientID string) pgtype.Text {
	return pgtype.Text{String: clientID, Valid: true}
}

func uuidParam(value string) (pgtype.UUID, error) {
	var id pgtype.UUID
	err := id.Scan(value)
	return id, err
}

func consentFromRow(row consentRow) (*oauthdomain.Consent, error) {
	c := &oauthdomain.Consent{
		UserID:    row.user,
		ClientID:  row.clientID.String,
		AgentID:   uuidText(row.agentID),
		GrantedAt: row.grantedAt,
		ExpiresAt: row.expiresAt,
	}
	if row.revokedAt.Valid {
		revokedAt := row.revokedAt.Time
		c.RevokedAt = &revokedAt
	}
	if row.lastUsedAt.Valid {
		lastUsedAt := row.lastUsedAt.Time
		c.LastUsedAt = &lastUsedAt
	}
	if err := json.Unmarshal(row.scopes, &c.Scopes); err != nil {
		return nil, err
	}
	// 期限切れは保存した状態ではないので、呼び出し側が Consent.StateAt で判定する。
	c.State = oauthdomain.ConsentGranted
	if c.RevokedAt != nil {
		c.State = oauthdomain.ConsentRevoked
	}
	return c, c.Validate()
}

func consentsFromRows[R any](rows []*R, toRow func(*R) consentRow) ([]*oauthdomain.Consent, error) {
	out := make([]*oauthdomain.Consent, 0, len(rows))
	for _, row := range rows {
		c, err := consentFromRow(toRow(row))
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, nil
}

func (r *ConsentRepository) Find(ctx context.Context, tenantID, sub, clientID string) (*oauthdomain.Consent, error) {
	if !sharedpg.IsUUIDText(sub) {
		return nil, nil
	}
	row, err := oauth2pg.New(r.Pool).GetConsent(ctx, oauth2pg.GetConsentParams{UserID: sub, ClientID: clientText(clientID), TenantID: tenantID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return consentFromRow(consentRow{
		user: row.UserID, clientID: row.ClientID, scopes: row.Scopes,
		grantedAt: row.GrantedAt, expiresAt: row.ExpiresAt, revokedAt: row.RevokedAt,
	})
}

func (r *ConsentRepository) FindAll(ctx context.Context, tenantID string) ([]*oauthdomain.Consent, error) {
	rows, err := oauth2pg.New(r.Pool).ListConsentsByTenant(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	return consentsFromRows(rows, func(row *oauth2pg.ListConsentsByTenantRow) consentRow {
		return consentRow{
			user: row.UserID, clientID: row.ClientID, scopes: row.Scopes,
			grantedAt: row.GrantedAt, expiresAt: row.ExpiresAt, revokedAt: row.RevokedAt,
		}
	})
}

// ListPage implements ports.ConsentRepository.ListPage:
// keyset pagination ordered by (user_id, client_id)
// ascending, strictly after the given keyset ("", "" for the first page).
func (r *ConsentRepository) ListPage(ctx context.Context, tenantID, afterUserID, afterClientID string, limit int) ([]*oauthdomain.Consent, error) {
	q := oauth2pg.New(r.Pool)
	if afterUserID == "" && afterClientID == "" {
		rows, err := q.ListConsentsByTenantPage(ctx, oauth2pg.ListConsentsByTenantPageParams{
			TenantID:  tenantID,
			PageLimit: int32(limit), //nolint:gosec // caller clamps limit to a small positive bound
		})
		if err != nil {
			return nil, err
		}
		return consentsFromRows(rows, func(row *oauth2pg.ListConsentsByTenantPageRow) consentRow {
			return consentRow{
				user: row.UserID, clientID: row.ClientID, scopes: row.Scopes,
				grantedAt: row.GrantedAt, expiresAt: row.ExpiresAt, revokedAt: row.RevokedAt,
			}
		})
	}
	rows, err := q.ListConsentsByTenantPageAfter(ctx, oauth2pg.ListConsentsByTenantPageAfterParams{
		TenantID:      tenantID,
		AfterUserID:   afterUserID,
		AfterClientID: afterClientID,
		PageLimit:     int32(limit), //nolint:gosec // caller clamps limit to a small positive bound
	})
	if err != nil {
		return nil, err
	}
	return consentsFromRows(rows, func(row *oauth2pg.ListConsentsByTenantPageAfterRow) consentRow {
		return consentRow{
			user: row.UserID, clientID: row.ClientID, scopes: row.Scopes,
			grantedAt: row.GrantedAt, expiresAt: row.ExpiresAt, revokedAt: row.RevokedAt,
		}
	})
}

func (r *ConsentRepository) ListPageBefore(ctx context.Context, tenantID, beforeUserID, beforeClientID string, limit int) ([]*oauthdomain.Consent, error) {
	rows, err := oauth2pg.New(r.Pool).ListConsentsByTenantPageBefore(ctx, oauth2pg.ListConsentsByTenantPageBeforeParams{
		TenantID: tenantID, BeforeUserID: beforeUserID, BeforeClientID: beforeClientID,
		PageLimit: int32(limit), //nolint:gosec // caller clamps limit to a small positive bound
	})
	if err != nil {
		return nil, err
	}
	slices.Reverse(rows)
	return consentsFromRows(rows, func(row *oauth2pg.ListConsentsByTenantPageBeforeRow) consentRow {
		return consentRow{
			user: row.UserID, clientID: row.ClientID, scopes: row.Scopes,
			grantedAt: row.GrantedAt, expiresAt: row.ExpiresAt, revokedAt: row.RevokedAt,
		}
	})
}

func (r *ConsentRepository) Grant(ctx context.Context, tenantID string, c *oauthdomain.Consent) error {
	if err := c.Validate(); err != nil {
		return err
	}
	scopes, err := json.Marshal(c.Scopes)
	if err != nil {
		return err
	}
	var revokedAt pgtype.Timestamptz
	if c.RevokedAt != nil {
		revokedAt = pgtype.Timestamptz{Time: *c.RevokedAt, Valid: true}
	}
	rows, err := oauth2pg.New(r.Pool).GrantConsent(ctx, oauth2pg.GrantConsentParams{
		TenantID:  tenantID,
		UserID:    c.UserID,
		ClientID:  clientText(c.ClientID),
		Scopes:    scopes,
		GrantedAt: c.GrantedAt,
		ExpiresAt: c.ExpiresAt,
		RevokedAt: revokedAt,
	})
	return writtenOr(rows, err, consentports.ErrConsentHeld)
}

// writtenOr は、条件に合う行がなく何も書かなかった更新を refused にする。
func writtenOr(rows int64, err, refused error) error {
	if err == nil && rows == 0 {
		return refused
	}
	return err
}

func (r *ConsentRepository) Renew(ctx context.Context, tenantID string, c *oauthdomain.Consent) error {
	if err := c.Validate(); err != nil {
		return err
	}
	scopes, err := json.Marshal(c.Scopes)
	if err != nil {
		return err
	}
	rows, err := oauth2pg.New(r.Pool).RenewConsent(ctx, oauth2pg.RenewConsentParams{
		TenantID: tenantID, UserID: c.UserID, ClientID: clientText(c.ClientID),
		Scopes: scopes, GrantedAt: c.GrantedAt, ExpiresAt: c.ExpiresAt,
	})
	return writtenOr(rows, err, consentports.ErrConsentNotHeld)
}

func (r *ConsentRepository) Revoke(ctx context.Context, tenantID, sub, clientID string, now time.Time) (bool, error) {
	if !sharedpg.IsUUIDText(sub) {
		return false, nil
	}
	rows, err := oauth2pg.New(r.Pool).RevokeConsent(ctx, oauth2pg.RevokeConsentParams{TenantID: tenantID, UserID: sub, ClientID: clientText(clientID), RevokedAt: pgtype.Timestamptz{Time: now, Valid: true}})
	return rows == 1, err
}

func (r *ConsentRepository) DeleteAllForSub(ctx context.Context, sub string) (int, error) {
	unrevoked, err := oauth2pg.New(r.Pool).DeleteConsentsForSub(ctx, sub)
	return int(unrevoked), err
}

// FindAgentDelegation は UUID でない agentID を、付与がないものとして扱う。パスから直接
// 届く値で、存在しない Agent と区別する理由がないからである。
func (r *ConsentRepository) FindAgentDelegation(ctx context.Context, tenantID, sub, agentID string) (*oauthdomain.Consent, error) {
	agent, err := uuidParam(agentID)
	if err != nil {
		return nil, nil //nolint:nilerr // 上のコメントのとおり
	}
	row, err := oauth2pg.New(r.Pool).GetAgentDelegation(ctx, oauth2pg.GetAgentDelegationParams{UserID: sub, AgentID: agent, TenantID: tenantID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return consentFromRow(consentRow{
		user: row.UserID, agentID: row.AgentID, scopes: row.Scopes,
		grantedAt: row.GrantedAt, expiresAt: row.ExpiresAt, revokedAt: row.RevokedAt, lastUsedAt: row.LastUsedAt,
	})
}

func (r *ConsentRepository) ListAgentDelegations(ctx context.Context, tenantID, sub string) ([]*oauthdomain.Consent, error) {
	rows, err := oauth2pg.New(r.Pool).ListAgentDelegationsForUser(ctx, oauth2pg.ListAgentDelegationsForUserParams{UserID: sub, TenantID: tenantID})
	if err != nil {
		return nil, err
	}
	return consentsFromRows(rows, func(row *oauth2pg.ListAgentDelegationsForUserRow) consentRow {
		return consentRow{
			user: row.UserID, agentID: row.AgentID, scopes: row.Scopes,
			grantedAt: row.GrantedAt, expiresAt: row.ExpiresAt, revokedAt: row.RevokedAt, lastUsedAt: row.LastUsedAt,
		}
	})
}

func (r *ConsentRepository) ListDelegationsForAgent(ctx context.Context, tenantID, agentID string) ([]*oauthdomain.Consent, error) {
	agent, err := uuidParam(agentID)
	if err != nil {
		return []*oauthdomain.Consent{}, nil //nolint:nilerr // 存在しない Agent と同じ扱い。
	}
	rows, err := oauth2pg.New(r.Pool).ListDelegationsForAgent(ctx, oauth2pg.ListDelegationsForAgentParams{TenantID: tenantID, AgentID: agent})
	if err != nil {
		return nil, err
	}
	return consentsFromRows(rows, func(row *oauth2pg.ListDelegationsForAgentRow) consentRow {
		return consentRow{
			user: row.UserID, agentID: row.AgentID, scopes: row.Scopes,
			grantedAt: row.GrantedAt, expiresAt: row.ExpiresAt, revokedAt: row.RevokedAt, lastUsedAt: row.LastUsedAt,
		}
	})
}

func (r *ConsentRepository) ListAgentDelegationPage(ctx context.Context, tenantID, afterUserID, afterAgentID string, limit int) ([]*oauthdomain.Consent, error) {
	q := oauth2pg.New(r.Pool)
	if afterUserID == "" && afterAgentID == "" {
		rows, err := q.ListAgentDelegationsByTenantPage(ctx, oauth2pg.ListAgentDelegationsByTenantPageParams{
			TenantID:  tenantID,
			PageLimit: int32(limit), //nolint:gosec // caller clamps limit to a small positive bound
		})
		if err != nil {
			return nil, err
		}
		return consentsFromRows(rows, func(row *oauth2pg.ListAgentDelegationsByTenantPageRow) consentRow {
			return consentRow{
				user: row.UserID, agentID: row.AgentID, scopes: row.Scopes,
				grantedAt: row.GrantedAt, expiresAt: row.ExpiresAt, revokedAt: row.RevokedAt, lastUsedAt: row.LastUsedAt,
			}
		})
	}
	rows, err := q.ListAgentDelegationsByTenantPageAfter(ctx, oauth2pg.ListAgentDelegationsByTenantPageAfterParams{
		TenantID: tenantID, AfterUserID: afterUserID, AfterAgentID: afterAgentID,
		PageLimit: int32(limit), //nolint:gosec // caller clamps limit to a small positive bound
	})
	if err != nil {
		return nil, err
	}
	return consentsFromRows(rows, func(row *oauth2pg.ListAgentDelegationsByTenantPageAfterRow) consentRow {
		return consentRow{
			user: row.UserID, agentID: row.AgentID, scopes: row.Scopes,
			grantedAt: row.GrantedAt, expiresAt: row.ExpiresAt, revokedAt: row.RevokedAt, lastUsedAt: row.LastUsedAt,
		}
	})
}

func (r *ConsentRepository) ListAgentDelegationPageBefore(ctx context.Context, tenantID, beforeUserID, beforeAgentID string, limit int) ([]*oauthdomain.Consent, error) {
	rows, err := oauth2pg.New(r.Pool).ListAgentDelegationsByTenantPageBefore(ctx, oauth2pg.ListAgentDelegationsByTenantPageBeforeParams{
		TenantID: tenantID, BeforeUserID: beforeUserID, BeforeAgentID: beforeAgentID,
		PageLimit: int32(limit), //nolint:gosec // caller clamps limit to a small positive bound
	})
	if err != nil {
		return nil, err
	}
	slices.Reverse(rows)
	return consentsFromRows(rows, func(row *oauth2pg.ListAgentDelegationsByTenantPageBeforeRow) consentRow {
		return consentRow{
			user: row.UserID, agentID: row.AgentID, scopes: row.Scopes,
			grantedAt: row.GrantedAt, expiresAt: row.ExpiresAt, revokedAt: row.RevokedAt, lastUsedAt: row.LastUsedAt,
		}
	})
}

func (r *ConsentRepository) GrantAgentDelegation(ctx context.Context, tenantID string, c *oauthdomain.Consent) error {
	if err := c.Validate(); err != nil {
		return err
	}
	scopes, err := json.Marshal(c.Scopes)
	if err != nil {
		return err
	}
	agent, err := uuidParam(c.AgentID)
	if err != nil {
		return err
	}
	rows, err := oauth2pg.New(r.Pool).GrantAgentDelegation(ctx, oauth2pg.GrantAgentDelegationParams{
		TenantID: tenantID, UserID: c.UserID, AgentID: agent, Scopes: scopes, GrantedAt: c.GrantedAt, ExpiresAt: c.ExpiresAt,
	})
	return writtenOr(rows, err, consentports.ErrConsentHeld)
}

func (r *ConsentRepository) RenewAgentDelegation(ctx context.Context, tenantID string, c *oauthdomain.Consent) error {
	if err := c.Validate(); err != nil {
		return err
	}
	scopes, err := json.Marshal(c.Scopes)
	if err != nil {
		return err
	}
	agent, err := uuidParam(c.AgentID)
	if err != nil {
		return err
	}
	rows, err := oauth2pg.New(r.Pool).RenewAgentDelegation(ctx, oauth2pg.RenewAgentDelegationParams{
		TenantID: tenantID, UserID: c.UserID, AgentID: agent, Scopes: scopes, GrantedAt: c.GrantedAt, ExpiresAt: c.ExpiresAt,
	})
	return writtenOr(rows, err, consentports.ErrConsentNotHeld)
}

func (r *ConsentRepository) RevokeAgentDelegation(ctx context.Context, tenantID, sub, agentID string, now time.Time) (bool, error) {
	agent, err := uuidParam(agentID)
	if err != nil {
		return false, err
	}
	rows, err := oauth2pg.New(r.Pool).RevokeAgentDelegation(ctx, oauth2pg.RevokeAgentDelegationParams{TenantID: tenantID, UserID: sub, AgentID: agent, RevokedAt: pgtype.Timestamptz{Time: now, Valid: true}})
	return rows == 1, err
}

func (r *ConsentRepository) TouchAgentDelegation(ctx context.Context, tenantID, sub, agentID string, at time.Time) error {
	agent, err := uuidParam(agentID)
	if err != nil {
		return err
	}
	return oauth2pg.New(r.Pool).TouchAgentDelegation(ctx, oauth2pg.TouchAgentDelegationParams{
		TenantID: tenantID, UserID: sub, AgentID: agent, LastUsedAt: pgtype.Timestamptz{Time: at, Valid: true},
	})
}
