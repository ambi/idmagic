package db_postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	userriskports "github.com/ambi/idmagic/idmagic/authentication/internal/userrisk/ports"
	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	policydomain "github.com/ambi/idmagic/idmagic/signinpolicy/domain"
)

// Repository は、利用者のリスクの PostgreSQL 実装。
type Repository struct{ Pool sharedpg.DB }

func (r *Repository) queries() *Queries { return New(r.Pool) }

// userRiskFrom は一行の結果を利用者のリスクへ写す。行がなければ nil を返す。
func userRiskFrom(row *UserRisk, err error) (*userriskports.UserRisk, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	reasons := make([]userriskports.Reason, len(row.Reasons))
	for i, reason := range row.Reasons {
		reasons[i] = userriskports.Reason(reason)
	}
	return &userriskports.UserRisk{
		TenantID: row.TenantID, UserID: row.UserID, Level: policydomain.SignInRiskLevel(row.Level),
		Reasons: reasons, UpdatedAt: row.UpdatedAt.UTC(),
	}, nil
}

func (r *Repository) Find(ctx context.Context, tenantID, userID string) (*userriskports.UserRisk, error) {
	if !sharedpg.IsUUIDText(userID) {
		return nil, nil
	}
	return userRiskFrom(r.queries().FindUserRisk(ctx, FindUserRiskParams{TenantID: tenantID, UserID: userID}))
}

func (r *Repository) Raise(ctx context.Context, risk userriskports.UserRisk) (*userriskports.UserRisk, error) {
	reasons := make([]string, len(risk.Reasons))
	for i, reason := range risk.Reasons {
		reasons[i] = string(reason)
	}
	return userRiskFrom(r.queries().RaiseUserRisk(ctx, RaiseUserRiskParams{
		UserID: risk.UserID, TenantID: risk.TenantID, Level: string(risk.Level), Reasons: reasons, UpdatedAt: risk.UpdatedAt,
	}))
}

func (r *Repository) Clear(ctx context.Context, tenantID, userID string) (*userriskports.UserRisk, error) {
	if !sharedpg.IsUUIDText(userID) {
		return nil, nil
	}
	return userRiskFrom(r.queries().ClearUserRisk(ctx, ClearUserRiskParams{TenantID: tenantID, UserID: userID}))
}

func (r *Repository) DeleteAllForSub(ctx context.Context, userID string) error {
	return r.queries().DeleteUserRisk(ctx, userID)
}
