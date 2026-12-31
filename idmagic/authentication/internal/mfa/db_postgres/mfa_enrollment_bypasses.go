package db_postgres

import (
	"context"
	"errors"
	"time"

	mfadomain "github.com/ambi/idmagic/idmagic/authentication/mfa/domain"
	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type MfaEnrollmentBypassRepository struct{ Pool sharedpg.DB }

func (r *MfaEnrollmentBypassRepository) queries() *Queries { return New(r.Pool) }

func (r *MfaEnrollmentBypassRepository) Issue(ctx context.Context, bypass *mfadomain.MfaEnrollmentBypass) (*mfadomain.MfaEnrollmentBypass, error) {
	if err := bypass.Validate(); err != nil {
		return nil, err
	}
	return sharedpg.InTransaction(ctx, r.Pool, func(tx pgx.Tx) (*mfadomain.MfaEnrollmentBypass, error) {
		bound := &MfaEnrollmentBypassRepository{Pool: sharedpg.BindTransaction(tx)}
		closed, err := bound.ExpireOpen(ctx, bypass.TenantID, bypass.UserID, bypass.IssuedAt)
		if err != nil {
			return nil, err
		}
		if closed == nil {
			if closed, err = bound.RevokeActive(ctx, bypass.TenantID, bypass.UserID, bypass.IssuedAt); err != nil {
				return nil, err
			}
		}
		return closed, bound.queries().CreateMfaEnrollmentBypass(ctx, CreateMfaEnrollmentBypassParams{
			ID: bypass.ID, TenantID: bypass.TenantID, UserID: bypass.UserID, IssuedBy: bypass.IssuedBy,
			IssuedAt: bypass.IssuedAt, ExpiresAt: bypass.ExpiresAt,
		})
	})
}

func (r *MfaEnrollmentBypassRepository) FindActive(ctx context.Context, tenantID, userID string, now time.Time) (*mfadomain.MfaEnrollmentBypass, error) {
	row, err := r.queries().FindActiveMfaEnrollmentBypass(ctx, FindActiveMfaEnrollmentBypassParams{TenantID: tenantID, UserID: userID, ExpiresAt: now})
	return enrollmentBypassFromRow(row, err)
}

func (r *MfaEnrollmentBypassRepository) ConsumeActive(ctx context.Context, tenantID, userID string, now time.Time) (*mfadomain.MfaEnrollmentBypass, error) {
	row, err := r.queries().ConsumeActiveMfaEnrollmentBypass(ctx, ConsumeActiveMfaEnrollmentBypassParams{TenantID: tenantID, UserID: userID, ConsumedAt: pgtype.Timestamptz{Time: now, Valid: true}})
	return enrollmentBypassFromRow(row, err)
}

func (r *MfaEnrollmentBypassRepository) RevokeActive(ctx context.Context, tenantID, userID string, now time.Time) (*mfadomain.MfaEnrollmentBypass, error) {
	// userID は経路から届くので、UUID でなければ該当する利用者がない。
	if !sharedpg.IsUUIDText(userID) {
		return nil, nil
	}
	row, err := r.queries().RevokeActiveMfaEnrollmentBypass(ctx, RevokeActiveMfaEnrollmentBypassParams{TenantID: tenantID, UserID: userID, RevokedAt: pgtype.Timestamptz{Time: now, Valid: true}})
	return enrollmentBypassFromRow(row, err)
}

func (r *MfaEnrollmentBypassRepository) ExpireOpen(ctx context.Context, tenantID, userID string, now time.Time) (*mfadomain.MfaEnrollmentBypass, error) {
	row, err := r.queries().ExpireOpenMfaEnrollmentBypass(ctx, ExpireOpenMfaEnrollmentBypassParams{TenantID: tenantID, UserID: userID, ExpiredAt: pgtype.Timestamptz{Time: now, Valid: true}})
	return enrollmentBypassFromRow(row, err)
}

func enrollmentBypassFromRow(row *MfaEnrollmentBypass, err error) (*mfadomain.MfaEnrollmentBypass, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	out := &mfadomain.MfaEnrollmentBypass{
		ID: row.ID, TenantID: row.TenantID, UserID: row.UserID, IssuedBy: row.IssuedBy,
		IssuedAt: row.IssuedAt, ExpiresAt: row.ExpiresAt,
		ConsumedAt: timestamptzPtr(row.ConsumedAt), RevokedAt: timestamptzPtr(row.RevokedAt),
		ExpiredAt: timestamptzPtr(row.ExpiredAt),
	}
	return out, out.Validate()
}
