package db_postgres

import (
	"context"
	"encoding/json"
	"errors"
	"sort"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	oauth2pg "github.com/ambi/idmagic/idmagic/oauth2/internal/db_postgres"
	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
)

// RefreshTokenStore は sqlc 生成クエリを利用する OAuth2 refresh token repository。
type RefreshTokenStore struct{ Pool sharedpg.DB }

func (s *RefreshTokenStore) queries() *oauth2pg.Queries { return oauth2pg.New(s.Pool) }

func (s *RefreshTokenStore) DeleteForClient(ctx context.Context, tenantID, clientID string) error {
	return s.queries().DeleteRefreshTokensForClient(ctx, oauth2pg.DeleteRefreshTokensForClientParams{TenantID: tenantID, ClientID: clientID})
}

func (s *RefreshTokenStore) FindByHash(ctx context.Context, hash string) (*oauthdomain.RefreshTokenRecord, error) {
	row, err := s.queries().GetRefreshTokenByHash(ctx, hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return refreshFromRow(row)
}

func (s *RefreshTokenStore) Create(ctx context.Context, rec *oauthdomain.RefreshTokenRecord) error {
	params, err := refreshInsertParams(rec)
	if err != nil {
		return err
	}
	return s.queries().InsertRefreshToken(ctx, params)
}

func (s *RefreshTokenStore) Rotate(ctx context.Context, parentID string, next *oauthdomain.RefreshTokenRecord) (*oauthdomain.RefreshTokenRecord, error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := oauth2pg.New(tx)
	state, err := queries.GetRefreshTokenRotationState(ctx, parentID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && (state.Rotated || state.Revoked)) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := queries.MarkRefreshTokenRotated(ctx, parentID); err != nil {
		return nil, err
	}
	params, err := refreshInsertParams(next)
	if err != nil {
		return nil, err
	}
	if err := queries.InsertRefreshToken(ctx, params); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return next, nil
}

func (s *RefreshTokenStore) RevokeFamily(ctx context.Context, familyID string) ([]string, error) {
	revokedIDs, err := s.queries().RevokeRefreshTokenFamily(ctx, familyID)
	if err != nil {
		return nil, err
	}
	// RETURNING の行順は未規定なので、呼び出し側が順序に依存しないよう揃える。
	sort.Strings(revokedIDs)
	return revokedIDs, nil
}

func (s *RefreshTokenStore) RevokeForGrant(ctx context.Context, tenantID, userID, clientID string) ([]string, error) {
	var revoked []string
	// 並行な Rotate を待った更新には、その間に確定した子が見えない。新たに失効する行がなくなるまで繰り返す。
	// 親が Revoked になれば Rotate は子を作れないので、繰り返しは止まる。
	for {
		ids, err := s.queries().RevokeRefreshTokensForGrant(ctx, oauth2pg.RevokeRefreshTokensForGrantParams{
			TenantID: tenantID, UserID: userID, ClientID: clientID,
		})
		if err != nil {
			return nil, err
		}
		if len(ids) == 0 {
			sort.Strings(revoked)
			return revoked, nil
		}
		revoked = append(revoked, ids...)
	}
}

func (s *RefreshTokenStore) RevokeBySid(ctx context.Context, tenantID, sid string) error {
	id := pgtype.UUID{}
	if err := id.Scan(sid); err != nil {
		return err
	}
	// 並行な Rotate の子を残さないための繰り返しである。止まる理由は RevokeForGrant と同じである。
	for {
		revoked, err := s.queries().RevokeRefreshTokensBySid(ctx, oauth2pg.RevokeRefreshTokensBySidParams{TenantID: tenantID, Sid: id})
		if err != nil || revoked == 0 {
			return err
		}
	}
}

func (s *RefreshTokenStore) DeleteAllForSub(ctx context.Context, sub string) error {
	return s.queries().DeleteRefreshTokensForSub(ctx, sub)
}

func refreshFromRow(row *oauth2pg.GetRefreshTokenByHashRow) (*oauthdomain.RefreshTokenRecord, error) {
	rec := &oauthdomain.RefreshTokenRecord{
		ID: row.ID, TenantID: row.TenantID, Hash: row.Hash, FamilyID: row.FamilyID,
		ClientID: row.ClientID, UserID: row.UserID, IssuedAt: row.IssuedAt, ExpiresAt: row.ExpiresAt,
		AbsoluteExpiresAt: row.AbsoluteExpiresAt, Revoked: row.Revoked, Rotated: row.Rotated,
	}
	if parentID, ok := row.ParentID.(string); ok && parentID != "" {
		rec.ParentID = &parentID
	}
	if sid, ok := row.Sid.(string); ok && sid != "" {
		rec.Sid = &sid
	}
	if row.Resource.Valid {
		rec.Resource = &row.Resource.String
	}
	if row.AuthTime.Valid {
		rec.AuthTime = &row.AuthTime.Int64
	}
	rec.AMR = row.Amr
	if row.Acr.Valid {
		rec.ACR = &row.Acr.String
	}
	if err := json.Unmarshal(row.Scopes, &rec.Scopes); err != nil {
		return nil, err
	}
	if len(row.SenderConstraint) > 0 {
		if err := json.Unmarshal(row.SenderConstraint, &rec.SenderConstraint); err != nil {
			return nil, err
		}
	}
	return rec, rec.Validate()
}

func refreshInsertParams(rec *oauthdomain.RefreshTokenRecord) (oauth2pg.InsertRefreshTokenParams, error) {
	if err := rec.Validate(); err != nil {
		return oauth2pg.InsertRefreshTokenParams{}, err
	}
	scopes, err := json.Marshal(rec.Scopes)
	if err != nil {
		return oauth2pg.InsertRefreshTokenParams{}, err
	}
	constraint, err := json.Marshal(rec.SenderConstraint)
	if err != nil {
		return oauth2pg.InsertRefreshTokenParams{}, err
	}
	parentID := pgtype.UUID{}
	if rec.ParentID != nil {
		_ = parentID.Scan(*rec.ParentID)
	}
	sid := pgtype.UUID{}
	if rec.Sid != nil {
		_ = sid.Scan(*rec.Sid)
	}
	resource := pgtype.Text{}
	if rec.Resource != nil {
		resource = pgtype.Text{String: *rec.Resource, Valid: true}
	}
	authTime := pgtype.Int8{}
	if rec.AuthTime != nil {
		authTime = pgtype.Int8{Int64: *rec.AuthTime, Valid: true}
	}
	acr := pgtype.Text{}
	if rec.ACR != nil {
		acr = pgtype.Text{String: *rec.ACR, Valid: true}
	}
	return oauth2pg.InsertRefreshTokenParams{
		TenantID: rec.TenantID,
		ID:       rec.ID, Hash: rec.Hash, FamilyID: rec.FamilyID,
		ParentID: parentID, ClientID: rec.ClientID, UserID: rec.UserID, Scopes: scopes, IssuedAt: rec.IssuedAt,
		ExpiresAt: rec.ExpiresAt, AbsoluteExpiresAt: rec.AbsoluteExpiresAt, Revoked: rec.Revoked, Rotated: rec.Rotated,
		Column13: string(constraint), Sid: sid, Resource: resource,
		AuthTime: authTime, Amr: rec.AMR, Acr: acr,
	}, nil
}
