package db_postgres

import (
	"context"
	"errors"
	"slices"

	appdomain "github.com/ambi/idmagic/backend/application/domain"
	appports "github.com/ambi/idmagic/backend/application/ports"
	sharedpg "github.com/ambi/idmagic/backend/shared/storage/db_postgres"
	tenancydomain "github.com/ambi/idmagic/backend/tenancy/domain"
	"github.com/jackc/pgx/v5"
)

func (r *ApplicationRepository) RegisterMicrosoft365(ctx context.Context, app *appdomain.Application, domains []string, assignments []*appdomain.ApplicationAssignment) (string, error) {
	if r.ProtocolLinkers.LockEntra == nil || r.ProtocolLinkers.QuotaInTx == nil {
		return "", errors.New("missing participants for Microsoft 365 registration")
	}
	return sharedpg.InTransaction(ctx, r.Pool, func(tx pgx.Tx) (string, error) {
		currentDomains, applicationID, err := r.ProtocolLinkers.LockEntra(ctx, tx, app.TenantID)
		if err != nil {
			return "", err
		}
		if len(currentDomains) == 0 || !slices.Equal(currentDomains, domains) {
			return "", appports.ErrMicrosoft365DomainsChanged
		}
		if applicationID != "" {
			return applicationID, nil
		}
		quota := r.ProtocolLinkers.QuotaInTx(tx)
		if err := quota.CheckAndIncrement(ctx, app.TenantID, tenancydomain.ResourceApplications, 1); err != nil {
			return "", err
		}
		queries := New(tx)
		if err := saveApplication(ctx, queries, app); err != nil {
			return "", err
		}
		if err := r.linkApplicationProtocol(ctx, tx, queries, app); err != nil {
			return "", err
		}
		assignmentRepo := ApplicationAssignmentRepository{Pool: sharedpg.BindTransaction(tx)}
		for _, assignment := range assignments {
			if err := assignmentRepo.Save(ctx, assignment); err != nil {
				return "", err
			}
		}
		return app.ID, nil
	})
}
