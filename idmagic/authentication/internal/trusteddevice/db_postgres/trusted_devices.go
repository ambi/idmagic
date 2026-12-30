package db_postgres

import (
	"context"
	"errors"
	"time"

	trusteddevicedomain "github.com/ambi/idmagic/idmagic/authentication/trusteddevice/domain"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// TrustedDeviceRepository は信頼済みデバイスの PostgreSQL 実装。
type TrustedDeviceRepository struct{ Pool sharedpg.DB }

func (r *TrustedDeviceRepository) queries() *Queries { return New(r.Pool) }

func (r *TrustedDeviceRepository) FindBySelector(
	ctx context.Context,
	tenantID, selector string,
) (*trusteddevicedomain.TrustedDevice, error) {
	row, err := r.queries().FindTrustedDeviceBySelector(ctx, FindTrustedDeviceBySelectorParams{
		TenantID: tenantID, Selector: selector,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil // An unknown selector is an absent device, not an error.
	}
	if err != nil {
		return nil, err
	}
	return toDomain(row)
}

func (r *TrustedDeviceRepository) FindByID(
	ctx context.Context,
	tenantID, userID, deviceID string,
) (*trusteddevicedomain.TrustedDevice, error) {
	if !sharedpg.IsUUIDText(userID) || !sharedpg.IsUUIDText(deviceID) {
		return nil, nil
	}
	row, err := r.queries().FindTrustedDeviceByID(ctx, FindTrustedDeviceByIDParams{
		TenantID: tenantID, UserID: userID, ID: deviceID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil // Another user's device is intentionally treated as absent.
	}
	if err != nil {
		return nil, err
	}
	return toDomain(row)
}

func (r *TrustedDeviceRepository) ListActiveByUser(
	ctx context.Context,
	tenantID, userID string,
	now time.Time,
) ([]*trusteddevicedomain.TrustedDevice, error) {
	if !sharedpg.IsUUIDText(userID) {
		return []*trusteddevicedomain.TrustedDevice{}, nil
	}
	rows, err := r.queries().ListActiveTrustedDevicesByUser(ctx, ListActiveTrustedDevicesByUserParams{
		TenantID: tenantID, UserID: userID, ExpiresAt: now,
	})
	if err != nil {
		return nil, err
	}
	out := make([]*trusteddevicedomain.TrustedDevice, 0, len(rows))
	for _, row := range rows {
		device, err := toDomain(row)
		if err != nil {
			return nil, err
		}
		out = append(out, device)
	}
	return out, nil
}

func (r *TrustedDeviceRepository) Create(ctx context.Context, device *trusteddevicedomain.TrustedDevice) error {
	if err := device.Validate(); err != nil {
		return err
	}
	return r.queries().CreateTrustedDevice(ctx, CreateTrustedDeviceParams{
		ID: device.ID, TenantID: device.TenantID, UserID: device.UserID,
		Selector: device.Selector, VerifierHash: device.VerifierHash,
		Label:     textOrNil(device.Label),
		CreatedAt: device.CreatedAt, LastUsedAt: device.LastUsedAt, ExpiresAt: device.ExpiresAt,
		RevokedAt: timestamptzOrNil(device.RevokedAt), RevokeReason: revokeReasonOrNil(device.RevokeReason),
	})
}

func (r *TrustedDeviceRepository) SaveRotation(ctx context.Context, device *trusteddevicedomain.TrustedDevice) (bool, error) {
	if err := device.Validate(); err != nil {
		return false, err
	}
	saved, err := r.queries().SaveTrustedDeviceRotation(ctx, SaveTrustedDeviceRotationParams{
		TenantID: device.TenantID, UserID: device.UserID, ID: device.ID,
		VerifierHash: device.VerifierHash, LastUsedAt: device.LastUsedAt,
	})
	return saved == 1, err
}

func (r *TrustedDeviceRepository) SaveRevocation(ctx context.Context, device *trusteddevicedomain.TrustedDevice) (bool, error) {
	if err := device.Validate(); err != nil {
		return false, err
	}
	saved, err := r.queries().SaveTrustedDeviceRevocation(ctx, SaveTrustedDeviceRevocationParams{
		TenantID: device.TenantID, UserID: device.UserID, ID: device.ID,
		RevokedAt: timestamptzOrNil(device.RevokedAt), RevokeReason: revokeReasonOrNil(device.RevokeReason),
	})
	return saved == 1, err
}

// RevokeAllForUser は未失効の行を 1 度の UPDATE でまとめて失効させる。RETURNING で
// 実際に失効した行だけが返るので、既に失効済みの行に対する再送は自然に no-op になる。
func (r *TrustedDeviceRepository) RevokeAllForUser(
	ctx context.Context,
	tenantID, userID string,
	reason spec.TrustedDeviceRevokeReason,
	now time.Time,
) ([]*trusteddevicedomain.TrustedDevice, error) {
	if !sharedpg.IsUUIDText(userID) {
		return []*trusteddevicedomain.TrustedDevice{}, nil
	}
	rows, err := r.queries().RevokeTrustedDevicesForUser(ctx, RevokeTrustedDevicesForUserParams{
		TenantID: tenantID, UserID: userID,
		RevokedAt:    pgtype.Timestamptz{Time: now, Valid: true},
		RevokeReason: pgtype.Text{String: string(reason), Valid: true},
	})
	if err != nil {
		return nil, err
	}
	out := make([]*trusteddevicedomain.TrustedDevice, 0, len(rows))
	for _, row := range rows {
		device, err := toDomain(row)
		if err != nil {
			return nil, err
		}
		out = append(out, device)
	}
	return out, nil
}

func (r *TrustedDeviceRepository) DeleteAllForSub(ctx context.Context, userID string) error {
	if !sharedpg.IsUUIDText(userID) {
		return nil
	}
	return r.queries().DeleteTrustedDevicesForSub(ctx, userID)
}

func toDomain(row *TrustedDevice) (*trusteddevicedomain.TrustedDevice, error) {
	if row == nil {
		return nil, nil
	}
	device := &trusteddevicedomain.TrustedDevice{
		ID: row.ID, TenantID: row.TenantID, UserID: row.UserID,
		Selector: row.Selector, VerifierHash: row.VerifierHash, Label: row.Label.String,
		CreatedAt: row.CreatedAt, LastUsedAt: row.LastUsedAt, ExpiresAt: row.ExpiresAt,
		RevokedAt: timestamptzPtr(row.RevokedAt),
	}
	if row.RevokeReason.Valid {
		reason := spec.TrustedDeviceRevokeReason(row.RevokeReason.String)
		device.RevokeReason = &reason
	}
	return device, device.Validate()
}

func textOrNil(value string) pgtype.Text {
	if value == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: value, Valid: true}
}

func revokeReasonOrNil(reason *spec.TrustedDeviceRevokeReason) pgtype.Text {
	if reason == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: string(*reason), Valid: true}
}

func timestamptzOrNil(t *time.Time) pgtype.Timestamptz {
	if t == nil {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: *t, Valid: true}
}

func timestamptzPtr(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	value := t.Time
	return &value
}
