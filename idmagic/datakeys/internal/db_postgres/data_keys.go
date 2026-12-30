// Package db_postgres: Layer 5 - Adapters (PostgreSQL)
package db_postgres

import (
	"context"
	"errors"
	"math"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	datakeysdomain "github.com/ambi/idmagic/idmagic/datakeys/internal/domain"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	sharedpostgres "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
)

// DataKeyRepository persists TenantDataEncryptionKey per ports.DataKeyRepository.
type DataKeyRepository struct {
	Pool sharedpostgres.DB
}

func NewDataKeyRepository(_ context.Context, pool sharedpostgres.DB) (*DataKeyRepository, error) {
	return &DataKeyRepository{Pool: pool}, nil
}

func timePtr(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	v := t.Time
	return &v
}

func timeToPg(t *time.Time) pgtype.Timestamptz {
	if t == nil {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: *t, Valid: true}
}

func (r *DataKeyRepository) Bootstrap(ctx context.Context, tenantID string, wrappedDEK []byte, masterKeyID string, now time.Time) (*datakeysdomain.TenantDataEncryptionKey, error) {
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := New(tx)

	if err := q.LockDataKeyRotation(ctx, pgtype.Text{String: tenantID, Valid: true}); err != nil {
		return nil, err
	}
	count, err := q.CountNonDestroyedDataKeys(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	if count > 0 {
		return nil, datakeysdomain.ErrDataKeyAlreadyBootstrapped
	}
	maxVersion, err := q.MaxDataKeyVersion(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	version := maxVersion + 1

	id, err := spec.NewUUIDv4()
	if err != nil {
		return nil, err
	}
	if err := q.InsertDataKey(ctx, InsertDataKeyParams{
		ID:          id,
		TenantID:    tenantID,
		Version:     version,
		WrappedDek:  wrappedDEK,
		MasterKeyID: masterKeyID,
		CreatedAt:   now,
	}); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return newKeyRow(id, tenantID, version, datakeysdomain.DataKeyStatusActive, wrappedDEK, masterKeyID, now, &now, nil, nil), nil
}

func (r *DataKeyRepository) Rotate(ctx context.Context, tenantID string, wrappedDEK []byte, masterKeyID string, now time.Time) (*datakeysdomain.TenantDataEncryptionKey, *datakeysdomain.TenantDataEncryptionKey, error) {
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := New(tx)

	if err := q.LockDataKeyRotation(ctx, pgtype.Text{String: tenantID, Valid: true}); err != nil {
		return nil, nil, err
	}
	activeRow, err := q.GetActiveDataKey(ctx, tenantID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, datakeysdomain.ErrNoActiveDataKey
	}
	if err != nil {
		return nil, nil, err
	}

	if err := q.RetireActiveDataKey(ctx, RetireActiveDataKeyParams{TenantID: tenantID, UpdatedAt: now}); err != nil {
		return nil, nil, err
	}

	nextVersion := activeRow.Version + 1
	id, err := spec.NewUUIDv4()
	if err != nil {
		return nil, nil, err
	}
	if err := q.InsertDataKey(ctx, InsertDataKeyParams{
		ID:          id,
		TenantID:    tenantID,
		Version:     nextVersion,
		WrappedDek:  wrappedDEK,
		MasterKeyID: masterKeyID,
		CreatedAt:   now,
	}); err != nil {
		return nil, nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, nil, err
	}

	next := newKeyRow(id, tenantID, nextVersion, datakeysdomain.DataKeyStatusActive, wrappedDEK, masterKeyID, now, &now, nil, nil)
	previous := activeDataKeyRowToDomain(activeRow)
	previous.Status = datakeysdomain.DataKeyStatusRetiring
	return next, previous, nil
}

func (r *DataKeyRepository) Disable(ctx context.Context, tenantID string, version int, now time.Time) (*datakeysdomain.TenantDataEncryptionKey, error) {
	storedVersion, err := postgresVersion(version)
	if err != nil {
		return nil, err
	}
	key, err := r.FindByVersion(ctx, tenantID, version)
	if err != nil {
		return nil, err
	}
	if key.Status == datakeysdomain.DataKeyStatusActive {
		return nil, datakeysdomain.ErrDataKeyIsActive
	}
	if key.Status != datakeysdomain.DataKeyStatusRetiring {
		return nil, datakeysdomain.ErrDataKeyNotDisableable
	}
	changed, err := New(r.Pool).DisableDataKey(ctx, DisableDataKeyParams{
		TenantID:   tenantID,
		Version:    storedVersion,
		DisabledAt: timeToPg(&now),
	})
	if err != nil {
		return nil, err
	}
	// 読んでから書くまでに別の操作が鍵を終わらせていれば、その結果を変えない。
	if changed == 0 {
		return nil, datakeysdomain.ErrDataKeyNotDisableable
	}
	key.Status = datakeysdomain.DataKeyStatusDisabled
	key.DisabledAt = &now
	return key, nil
}

func (r *DataKeyRepository) Destroy(ctx context.Context, tenantID string, version int, now time.Time) (*datakeysdomain.TenantDataEncryptionKey, error) {
	storedVersion, err := postgresVersion(version)
	if err != nil {
		return nil, err
	}
	key, err := r.FindByVersion(ctx, tenantID, version)
	if err != nil {
		return nil, err
	}
	if key.Status == datakeysdomain.DataKeyStatusActive {
		return nil, datakeysdomain.ErrDataKeyIsActive
	}
	if key.Status != datakeysdomain.DataKeyStatusRetiring && key.Status != datakeysdomain.DataKeyStatusDisabled {
		return nil, datakeysdomain.ErrDataKeyNotDestroyable
	}
	changed, err := New(r.Pool).DestroyDataKey(ctx, DestroyDataKeyParams{
		TenantID:    tenantID,
		Version:     storedVersion,
		DestroyedAt: timeToPg(&now),
	})
	if err != nil {
		return nil, err
	}
	// 読んでから書くまでに別の操作が鍵を終わらせていれば、その結果を変えない。
	if changed == 0 {
		return nil, datakeysdomain.ErrDataKeyNotDestroyable
	}
	key.Status = datakeysdomain.DataKeyStatusDestroyed
	key.WrappedDEK = nil
	key.DestroyedAt = &now
	return key, nil
}

func (r *DataKeyRepository) FindActive(ctx context.Context, tenantID string) (*datakeysdomain.TenantDataEncryptionKey, error) {
	row, err := New(r.Pool).GetActiveDataKey(ctx, tenantID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, datakeysdomain.ErrNoActiveDataKey
	}
	if err != nil {
		return nil, err
	}
	return activeDataKeyRowToDomain(row), nil
}

func (r *DataKeyRepository) FindByVersion(ctx context.Context, tenantID string, version int) (*datakeysdomain.TenantDataEncryptionKey, error) {
	storedVersion, err := postgresVersion(version)
	if err != nil {
		return nil, err
	}
	row, err := New(r.Pool).GetDataKeyByVersion(ctx, GetDataKeyByVersionParams{TenantID: tenantID, Version: storedVersion})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, datakeysdomain.ErrDataKeyNotFound
	}
	if err != nil {
		return nil, err
	}
	return byVersionRowToDomain(row), nil
}

// postgresVersion は保存できないバージョンを存在しないものとして扱い、別のバージョンへの折り返しを防ぐ。
func postgresVersion(version int) (int32, error) {
	if version < 1 || version > math.MaxInt32 {
		return 0, datakeysdomain.ErrDataKeyNotFound
	}
	return int32(version), nil
}

func (r *DataKeyRepository) ListAll(ctx context.Context, tenantID string) ([]*datakeysdomain.TenantDataEncryptionKey, error) {
	rows, err := New(r.Pool).ListDataKeysByTenant(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	out := make([]*datakeysdomain.TenantDataEncryptionKey, len(rows))
	for i, row := range rows {
		out[i] = &datakeysdomain.TenantDataEncryptionKey{
			ID:          row.ID,
			TenantID:    row.TenantID,
			Version:     int(row.Version),
			Status:      datakeysdomain.DataKeyStatus(row.Status),
			WrappedDEK:  row.WrappedDek,
			MasterKeyID: row.MasterKeyID,
			CreatedAt:   row.CreatedAt,
			ActivatedAt: timePtr(row.ActivatedAt),
			DisabledAt:  timePtr(row.DisabledAt),
			DestroyedAt: timePtr(row.DestroyedAt),
		}
	}
	return out, nil
}

func newKeyRow(id, tenantID string, version int32, status datakeysdomain.DataKeyStatus, wrappedDEK []byte, masterKeyID string, createdAt time.Time, activatedAt, disabledAt, destroyedAt *time.Time) *datakeysdomain.TenantDataEncryptionKey {
	return &datakeysdomain.TenantDataEncryptionKey{
		ID:          id,
		TenantID:    tenantID,
		Version:     int(version),
		Status:      status,
		WrappedDEK:  wrappedDEK,
		MasterKeyID: masterKeyID,
		CreatedAt:   createdAt,
		ActivatedAt: activatedAt,
		DisabledAt:  disabledAt,
		DestroyedAt: destroyedAt,
	}
}

func activeDataKeyRowToDomain(row *GetActiveDataKeyRow) *datakeysdomain.TenantDataEncryptionKey {
	return &datakeysdomain.TenantDataEncryptionKey{
		ID:          row.ID,
		TenantID:    row.TenantID,
		Version:     int(row.Version),
		Status:      datakeysdomain.DataKeyStatus(row.Status),
		WrappedDEK:  row.WrappedDek,
		MasterKeyID: row.MasterKeyID,
		CreatedAt:   row.CreatedAt,
		ActivatedAt: timePtr(row.ActivatedAt),
		DisabledAt:  timePtr(row.DisabledAt),
		DestroyedAt: timePtr(row.DestroyedAt),
	}
}

func byVersionRowToDomain(row *GetDataKeyByVersionRow) *datakeysdomain.TenantDataEncryptionKey {
	return &datakeysdomain.TenantDataEncryptionKey{
		ID:          row.ID,
		TenantID:    row.TenantID,
		Version:     int(row.Version),
		Status:      datakeysdomain.DataKeyStatus(row.Status),
		WrappedDEK:  row.WrappedDek,
		MasterKeyID: row.MasterKeyID,
		CreatedAt:   row.CreatedAt,
		ActivatedAt: timePtr(row.ActivatedAt),
		DisabledAt:  timePtr(row.DisabledAt),
		DestroyedAt: timePtr(row.DestroyedAt),
	}
}
