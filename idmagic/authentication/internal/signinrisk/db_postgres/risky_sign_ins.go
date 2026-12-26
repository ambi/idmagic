package db_postgres

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	signinriskports "github.com/ambi/idmagic/idmagic/authentication/internal/signinrisk/ports"
	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
)

func (r *Repository) Record(ctx context.Context, signIn signinriskports.RiskySignIn) error {
	return r.queries().InsertRiskySignIn(ctx, InsertRiskySignInParams{
		ID: signIn.ID, TenantID: signIn.TenantID, UserID: signIn.UserID, SessionID: signIn.SessionID,
		DetectedAt: signIn.DetectedAt, RiskLevel: signIn.RiskLevel, RiskSignals: signIn.RiskSignals,
		Ip: signIn.IP, UserAgent: signIn.UserAgent, DeviceHash: signIn.Hashes.Device, NetworkHash: signIn.Hashes.Network,
		CountryHash: signIn.Hashes.Country, AsnHash: signIn.Hashes.ASN, CountryCode: signIn.CountryCode,
	})
}

func riskySignInFromRow(row *RiskySignIn) signinriskports.RiskySignIn {
	signIn := signinriskports.RiskySignIn{
		ID: row.ID, TenantID: row.TenantID, UserID: row.UserID, SessionID: row.SessionID,
		DetectedAt: row.DetectedAt.UTC(), RiskLevel: row.RiskLevel, RiskSignals: row.RiskSignals,
		IP: row.Ip, CountryCode: row.CountryCode, UserAgent: row.UserAgent,
		Hashes: signinriskports.PropertyHashes{
			Device: row.DeviceHash, Network: row.NetworkHash, Country: row.CountryHash, ASN: row.AsnHash,
		},
		State: signinriskports.ReviewState(row.State),
	}
	if row.ReviewedAt.Valid {
		at := row.ReviewedAt.Time.UTC()
		signIn.ReviewedAt, signIn.ReviewedByUserID = &at, row.ReviewedByUserID.String()
	}
	return signIn
}

func riskySignInsFromRows(rows []*RiskySignIn) []signinriskports.RiskySignIn {
	out := make([]signinriskports.RiskySignIn, len(rows))
	for i, row := range rows {
		out[i] = riskySignInFromRow(row)
	}
	return out
}

func (r *Repository) Find(ctx context.Context, tenantID, id string) (*signinriskports.RiskySignIn, error) {
	if !sharedpg.IsUUIDText(id) {
		return nil, nil
	}
	row, err := r.queries().FindRiskySignIn(ctx, FindRiskySignInParams{TenantID: tenantID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	signIn := riskySignInFromRow(row)
	return &signIn, nil
}

func stateArg(state signinriskports.ReviewState) pgtype.Text {
	return pgtype.Text{String: string(state), Valid: state != ""}
}

// positionArgs は基準点の引数を作る。基準点がなければ NULL にして、一覧の端から読ませる。
func positionArgs(position *signinriskports.RiskySignInPosition) (pgtype.Timestamptz, pgtype.Text) {
	if position == nil {
		return pgtype.Timestamptz{}, pgtype.Text{}
	}
	return pgtype.Timestamptz{Time: position.DetectedAt, Valid: true}, pgtype.Text{String: position.ID, Valid: true}
}

func (r *Repository) ListPage(
	ctx context.Context, filter signinriskports.RiskySignInFilter, after *signinriskports.RiskySignInPosition, limit int,
) ([]signinriskports.RiskySignIn, error) {
	at, id := positionArgs(after)
	rows, err := r.queries().ListRiskySignIns(ctx, ListRiskySignInsParams{
		TenantID: filter.TenantID, State: stateArg(filter.State), AfterDetectedAt: at, AfterID: id,
		PageLimit: int32(limit), //nolint:gosec // 呼び出し側がページサイズの上限で抑える。
	})
	if err != nil {
		return nil, err
	}
	return riskySignInsFromRows(rows), nil
}

func (r *Repository) ListPageBefore(
	ctx context.Context, filter signinriskports.RiskySignInFilter, before *signinriskports.RiskySignInPosition, limit int,
) ([]signinriskports.RiskySignIn, error) {
	at, id := positionArgs(before)
	rows, err := r.queries().ListRiskySignInsBefore(ctx, ListRiskySignInsBeforeParams{
		TenantID: filter.TenantID, State: stateArg(filter.State), BeforeDetectedAt: at, BeforeID: id,
		PageLimit: int32(limit), //nolint:gosec // 呼び出し側がページサイズの上限で抑える。
	})
	if err != nil {
		return nil, err
	}
	slices.Reverse(rows)
	return riskySignInsFromRows(rows), nil
}

func (r *Repository) Count(ctx context.Context, filter signinriskports.RiskySignInFilter) (int64, error) {
	return r.queries().CountRiskySignIns(ctx, CountRiskySignInsParams{TenantID: filter.TenantID, State: stateArg(filter.State)})
}

func (r *Repository) Review(
	ctx context.Context, review signinriskports.Review,
) (*signinriskports.RiskySignIn, bool, error) {
	if !sharedpg.IsUUIDText(review.ID) {
		return nil, false, nil
	}
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := New(tx)
	row, err := q.FindRiskySignInForUpdate(ctx, FindRiskySignInForUpdateParams{TenantID: review.TenantID, ID: review.ID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	signIn := riskySignInFromRow(row)
	if signIn.State == review.State {
		return &signIn, false, nil
	}
	if row, err = q.ReviewRiskySignIn(ctx, ReviewRiskySignInParams{
		State: string(review.State), ReviewerID: review.ReviewerID, ReviewedAt: review.At, TenantID: review.TenantID, ID: review.ID,
	}); err != nil {
		return nil, false, err
	}
	signIn = riskySignInFromRow(row)
	switch review.State {
	case signinriskports.ConfirmedSafe:
		err = remember(ctx, q, signIn.TenantID, signIn.UserID, signIn.Hashes.Properties(), review.At, review.PropertyLimit)
	case signinriskports.ConfirmedCompromised:
		err = forget(ctx, q, signIn)
	case signinriskports.Unreviewed:
	}
	if err != nil {
		return nil, false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, false, err
	}
	return &signIn, true, nil
}

func forget(ctx context.Context, q *Queries, signIn signinriskports.RiskySignIn) error {
	for _, property := range signIn.Hashes.Properties() {
		if err := q.DeleteFamiliarProperty(ctx, DeleteFamiliarPropertyParams{
			TenantID: signIn.TenantID, UserID: signIn.UserID, Kind: string(property.Kind), ValueHash: property.ValueHash,
		}); err != nil {
			return err
		}
	}
	return q.DeleteLastSignInLocation(ctx, signIn.UserID)
}

func (r *Repository) DeleteAllForSub(ctx context.Context, userID string) error {
	if err := r.queries().DeleteRiskySignInsForUser(ctx, userID); err != nil {
		return err
	}
	return r.queries().DeleteLastSignInLocation(ctx, userID)
}

func (r *Repository) DeleteDetectedBefore(ctx context.Context, cutoff time.Time) (int64, error) {
	return r.queries().DeleteRiskySignInsDetectedBefore(ctx, cutoff)
}
