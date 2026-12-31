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

// streamSettings は、作成と更新が共に書く項目を保存の形にする。
func streamSettings(s *ssdomain.SsfStream) (UpdateSsfStreamSettingsParams, error) {
	eventTypes, auditEventTypes, eventsRequested := s.EventTypes, s.AuditEventTypes, s.EventsRequested
	if eventTypes == nil {
		eventTypes = []ssdomain.CaepEventType{}
	}
	if auditEventTypes == nil {
		auditEventTypes = []string{}
	}
	if eventsRequested == nil {
		eventsRequested = []string{}
	}
	updatedAt := s.CreatedAt
	if s.UpdatedAt != nil {
		updatedAt = *s.UpdatedAt
	}
	eventTypesJSON, err := json.Marshal(eventTypes)
	return UpdateSsfStreamSettingsParams{
		TenantID: s.TenantID, ID: s.ID, EventTypes: eventTypesJSON, UpdatedAt: updatedAt,
		AuditEventTypes: auditEventTypes, EventsRequested: eventsRequested, Description: s.Description,
	}, err
}

func (r *SsfStreamRepository) Create(ctx context.Context, s *ssdomain.SsfStream) error {
	if err := s.Validate(); err != nil {
		return err
	}
	settings, err := streamSettings(s)
	if err != nil {
		return err
	}
	err = New(r.Pool).CreateSsfStream(ctx, CreateSsfStreamParams{
		ID: s.ID, TenantID: s.TenantID, Direction: string(s.Direction),
		EventTypes: settings.EventTypes, Status: string(s.Status),
		CreatedAt: s.CreatedAt, UpdatedAt: settings.UpdatedAt, AuditEventTypes: settings.AuditEventTypes,
		StatusChangedBy: textOrNull(string(s.StatusChangedBy)), StatusReason: s.StatusReason,
		ClientID: textOrNull(s.ClientID), EventsRequested: settings.EventsRequested, Description: s.Description,
	})
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.ConstraintName == "ssf_streams_client_key" {
		return ssdomain.ErrClientStreamExists
	}
	return err
}

func (r *SsfStreamRepository) CreateTransmitter(ctx context.Context, s *ssdomain.SsfStream, config *ssdomain.SsfTransmitterConfig) error {
	return r.createWith(ctx, s, func(db sharedpg.DB) error {
		return (&SsfTransmitterConfigRepository{Pool: db}).Create(ctx, s.TenantID, config)
	})
}

func (r *SsfStreamRepository) CreateReceiver(ctx context.Context, s *ssdomain.SsfStream, config *ssdomain.SsfReceiverConfig) error {
	return r.createWith(ctx, s, func(db sharedpg.DB) error {
		return (&SsfReceiverConfigRepository{Pool: db}).Create(ctx, s.TenantID, config)
	})
}

func (r *SsfStreamRepository) createWith(ctx context.Context, s *ssdomain.SsfStream, createConfig func(sharedpg.DB) error) error {
	_, err := sharedpg.InTransaction(ctx, r.Pool, func(tx pgx.Tx) (struct{}, error) {
		db := sharedpg.BindTransaction(tx)
		if err := (&SsfStreamRepository{Pool: db}).Create(ctx, s); err != nil {
			return struct{}{}, err
		}
		return struct{}{}, createConfig(db)
	})
	return err
}

func (r *SsfStreamRepository) Update(ctx context.Context, tenantID, id string, change func(*ssdomain.SsfStream) error) (*ssdomain.SsfStream, error) {
	if !sharedpg.IsUUIDText(id) {
		return nil, nil
	}
	return sharedpg.InTransaction(ctx, r.Pool, func(tx pgx.Tx) (*ssdomain.SsfStream, error) {
		q := New(tx)
		if _, err := q.LockSsfStream(ctx, LockSsfStreamParams{TenantID: tenantID, ID: id}); errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		} else if err != nil {
			return nil, err
		}
		stream, err := (&SsfStreamRepository{Pool: sharedpg.BindTransaction(tx)}).FindByID(ctx, tenantID, id)
		if err != nil {
			return nil, err
		}
		if err := change(stream); err != nil {
			return nil, err
		}
		if err := stream.Validate(); err != nil {
			return nil, err
		}
		settings, err := streamSettings(stream)
		if err != nil {
			return nil, err
		}
		return stream, q.UpdateSsfStreamSettings(ctx, settings)
	})
}

func (r *SsfStreamRepository) Delete(ctx context.Context, tenantID, id string) (bool, error) {
	if !sharedpg.IsUUIDText(id) {
		return false, nil
	}
	deleted, err := New(r.Pool).DeleteSsfStream(ctx, DeleteSsfStreamParams{TenantID: tenantID, ID: id})
	return deleted > 0, err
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
