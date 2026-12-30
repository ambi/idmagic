package db_postgres

import (
	"context"
	"errors"

	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	ssdomain "github.com/ambi/idmagic/idmagic/sharedsignals/domain"
	"github.com/jackc/pgx/v5"
)

// SsfTransmitterConfigRepository は SsfTransmitterConfig を PostgreSQL に永続化する。
type SsfTransmitterConfigRepository struct{ Pool sharedpg.DB }

func transmitterConfigFromRow(row *SsfTransmitterConfig) (*ssdomain.SsfTransmitterConfig, error) {
	c := &ssdomain.SsfTransmitterConfig{
		StreamID: row.StreamID, DeliveryEndpoint: row.DeliveryEndpoint, Audience: row.Audience,
		DeliveryAuthorization: textPtrOrNil(row.DeliveryAuthorization),
		MaxDeliveryAttempts:   int(row.MaxDeliveryAttempts),
	}
	return c, c.Validate()
}

func (r *SsfTransmitterConfigRepository) FindByStream(ctx context.Context, tenantID, streamID string) (*ssdomain.SsfTransmitterConfig, error) {
	if !sharedpg.IsUUIDText(streamID) {
		return nil, nil
	}
	row, err := New(r.Pool).FindSsfTransmitterConfigByStream(ctx, FindSsfTransmitterConfigByStreamParams{TenantID: tenantID, StreamID: streamID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return transmitterConfigFromRow(row)
}

func (r *SsfTransmitterConfigRepository) Create(ctx context.Context, tenantID string, c *ssdomain.SsfTransmitterConfig) error {
	if err := c.Validate(); err != nil {
		return err
	}
	return New(r.Pool).CreateSsfTransmitterConfig(ctx, CreateSsfTransmitterConfigParams{
		StreamID: c.StreamID, TenantID: tenantID, DeliveryEndpoint: c.DeliveryEndpoint, Audience: c.Audience,
		DeliveryAuthorization: textOrNilPtr(c.DeliveryAuthorization),
		MaxDeliveryAttempts:   int32(c.MaxDeliveryAttempts), //nolint:gosec // G115: admin-configured small positive count
	})
}

func (r *SsfTransmitterConfigRepository) Update(ctx context.Context, tenantID, streamID string, change func(*ssdomain.SsfTransmitterConfig) error) (*ssdomain.SsfTransmitterConfig, error) {
	if !sharedpg.IsUUIDText(streamID) {
		return nil, nil
	}
	return sharedpg.InTransaction(ctx, r.Pool, func(tx pgx.Tx) (*ssdomain.SsfTransmitterConfig, error) {
		q := New(tx)
		row, err := q.LockSsfTransmitterConfig(ctx, LockSsfTransmitterConfigParams{TenantID: tenantID, StreamID: streamID})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		c, err := transmitterConfigFromRow(row)
		if err != nil {
			return nil, err
		}
		if err := change(c); err != nil {
			return nil, err
		}
		if err := c.Validate(); err != nil {
			return nil, err
		}
		return c, q.UpdateSsfTransmitterConfig(ctx, UpdateSsfTransmitterConfigParams{
			TenantID: tenantID, StreamID: streamID, DeliveryEndpoint: c.DeliveryEndpoint, Audience: c.Audience,
			DeliveryAuthorization: textOrNilPtr(c.DeliveryAuthorization),
			MaxDeliveryAttempts:   int32(c.MaxDeliveryAttempts), //nolint:gosec // G115: admin-configured small positive count
		})
	})
}
