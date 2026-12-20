package db_postgres

import (
	"context"
	"errors"
	"time"

	sharedpg "github.com/ambi/idmagic/backend/shared/storage/db_postgres"
	"github.com/jackc/pgx/v5"
)

type SubjectLifecycle struct{ Pool sharedpg.DB }

func (s SubjectLifecycle) Active(ctx context.Context, tenantID, userID string) (bool, error) {
	if !validIDs(userID) {
		return false, nil
	}
	status, err := New(s.Pool).FindSubjectStatus(ctx, FindSubjectStatusParams{TenantID: tenantID, UserID: userID})
	if errors.Is(err, pgx.ErrNoRows) {
		return true, nil
	}
	return status == "active", err
}

func (s SubjectLifecycle) Apply(ctx context.Context, tenantID, userID, status string, at time.Time) error {
	_, err := sharedpg.InTransaction(ctx, s.Pool, func(tx pgx.Tx) (bool, error) {
		queries := New(tx)
		count, err := queries.ApplySubjectStatus(ctx, ApplySubjectStatusParams{TenantID: tenantID, UserID: userID, Status: status, EventAt: at})
		if err != nil || count == 0 {
			return false, err
		}
		if status != "active" {
			if err := queries.DeleteUserAttempts(ctx, DeleteUserAttemptsParams{TenantID: tenantID, UserID: userID}); err != nil {
				return false, err
			}
		}
		if status == "purged" {
			if err := queries.DeleteUserConnections(ctx, DeleteUserConnectionsParams{TenantID: tenantID, UserID: userID}); err != nil {
				return false, err
			}
		}
		return true, nil
	})
	return err
}
