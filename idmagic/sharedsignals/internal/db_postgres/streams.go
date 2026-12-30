package db_postgres

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	ssdomain "github.com/ambi/idmagic/idmagic/sharedsignals/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// SsfStreamRepository は SsfStream を PostgreSQL に永続化する。
type SsfStreamRepository struct{ Pool sharedpg.DB }

func streamFromRow(row *SsfStream) (*ssdomain.SsfStream, error) {
	s := &ssdomain.SsfStream{
		ID: row.ID, TenantID: row.TenantID,
		Direction: ssdomain.SsfStreamDirection(row.Direction),
		Status:    ssdomain.SsfStreamStatus(row.Status),
		CreatedAt: row.CreatedAt, UpdatedAt: &row.UpdatedAt,
		AuditEventTypes: row.AuditEventTypes, ConsecutiveFailures: int(row.ConsecutiveFailures),
		FirstFailureAt:  timestamptzPtrOrNil(row.FirstFailureAt),
		StatusChangedBy: ssdomain.SsfStreamStatusActor(row.StatusChangedBy.String), StatusReason: row.StatusReason,
		ClientID: row.ClientID.String, EventsRequested: row.EventsRequested, Description: row.Description,
		LastVerificationAt: timestamptzPtrOrNil(row.LastVerificationAt),
	}
	if err := json.Unmarshal(row.EventTypes, &s.EventTypes); err != nil {
		return nil, err
	}
	return s, s.Validate()
}

func (r *SsfStreamRepository) ListAll(ctx context.Context, tenantID string) ([]*ssdomain.SsfStream, error) {
	rows, err := New(r.Pool).ListSsfStreamsByTenant(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	out := make([]*ssdomain.SsfStream, 0, len(rows))
	for _, row := range rows {
		s, err := streamFromRow(row)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, nil
}

func (r *SsfStreamRepository) FindByID(ctx context.Context, tenantID, id string) (*ssdomain.SsfStream, error) {
	if !sharedpg.IsUUIDText(id) {
		return nil, nil
	}
	row, err := New(r.Pool).FindSsfStreamByID(ctx, FindSsfStreamByIDParams{TenantID: tenantID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return streamFromRow(row)
}

func (r *SsfStreamRepository) Save(ctx context.Context, s *ssdomain.SsfStream) error {
	if err := s.Validate(); err != nil {
		return err
	}
	eventTypes := s.EventTypes
	if eventTypes == nil {
		eventTypes = []ssdomain.CaepEventType{}
	}
	eventTypesJSON, err := json.Marshal(eventTypes)
	if err != nil {
		return err
	}
	updatedAt := s.CreatedAt
	if s.UpdatedAt != nil {
		updatedAt = *s.UpdatedAt
	}
	auditEventTypes := s.AuditEventTypes
	if auditEventTypes == nil {
		auditEventTypes = []string{}
	}
	eventsRequested := s.EventsRequested
	if eventsRequested == nil {
		eventsRequested = []string{}
	}
	err = New(r.Pool).SaveSsfStream(ctx, SaveSsfStreamParams{
		ID: s.ID, TenantID: s.TenantID, Direction: string(s.Direction),
		EventTypes: eventTypesJSON, Status: string(s.Status),
		CreatedAt: s.CreatedAt, UpdatedAt: updatedAt, AuditEventTypes: auditEventTypes,
		StatusChangedBy: textOrNull(string(s.StatusChangedBy)), StatusReason: s.StatusReason,
		ClientID: textOrNull(s.ClientID), EventsRequested: eventsRequested, Description: s.Description,
	})
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.ConstraintName == "ssf_streams_client_key" {
		return ssdomain.ErrClientStreamExists
	}
	return err
}

func (r *SsfStreamRepository) Delete(ctx context.Context, tenantID, id string) error {
	if !sharedpg.IsUUIDText(id) {
		return nil
	}
	return New(r.Pool).DeleteSsfStream(ctx, DeleteSsfStreamParams{TenantID: tenantID, ID: id})
}

func (r *SsfStreamRepository) DeleteUnlessHeld(ctx context.Context, tenantID, id string) (bool, error) {
	if !sharedpg.IsUUIDText(id) {
		return false, nil
	}
	deleted, err := New(r.Pool).DeleteSsfStreamUnlessHeld(ctx, DeleteSsfStreamUnlessHeldParams{TenantID: tenantID, ID: id})
	return deleted > 0, err
}

func (r *SsfStreamRepository) ChangeStatus(ctx context.Context, tenantID, id string, change ssdomain.StatusChange) (*ssdomain.StatusChangeResult, error) {
	if !sharedpg.IsUUIDText(id) {
		return nil, nil
	}
	row, err := New(r.Pool).ChangeSsfStreamStatus(ctx, ChangeSsfStreamStatusParams{
		TenantID: tenantID, ID: id, Status: string(change.Status), Actor: string(change.Actor), Reason: change.Reason, Now: change.At,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &ssdomain.StatusChangeResult{Previous: ssdomain.SsfStreamStatus(row.PreviousStatus), Applied: row.Applied}, nil
}

func (r *SsfStreamRepository) ReserveVerification(ctx context.Context, tenantID, id string, now time.Time, interval time.Duration) (bool, error) {
	if !sharedpg.IsUUIDText(id) {
		return false, nil
	}
	reserved, err := New(r.Pool).ReserveSsfStreamVerification(ctx, ReserveSsfStreamVerificationParams{
		TenantID: tenantID, ID: id, Now: now, NotAfter: now.Add(-interval),
	})
	return reserved > 0, err
}
