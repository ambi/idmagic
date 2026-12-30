package db_postgres

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
	"github.com/jackc/pgx/v5"
)

// DeviceCodeStore は RFC 8628 device authorization を PostgreSQL に保持する。
// full record を payload JSONB に持ち、device_code_hash を PK、(tenant_id,user_code) を
// UNIQUE 鍵、state を Exchange の CAS 述語、user_id を DeleteAllForSub の索引に昇格する。
// Save は upsert、Update は行を FOR UPDATE で固定して読み直した記録に変更を当てて同じ upsert で書く。
// read では state を payload に overlay する。
type DeviceCodeStore struct{ Pool sharedpg.DB }

func deviceFromPayload(payload []byte, state string) (*oauthdomain.DeviceAuthorization, error) {
	var rec oauthdomain.DeviceAuthorization
	if err := json.Unmarshal(payload, &rec); err != nil {
		return nil, err
	}
	rec.State = spec.DeviceCodeFlowState(state)
	return &rec, rec.Validate()
}

// devicePayload は、保存の境界で rec を検証して直列化する。
func devicePayload(ctx context.Context, rec *oauthdomain.DeviceAuthorization) ([]byte, error) {
	rec.TenantID = tenantports.TenantID(ctx)
	if err := rec.Validate(); err != nil {
		return nil, err
	}
	return json.Marshal(rec)
}

func (s *DeviceCodeStore) Create(ctx context.Context, rec *oauthdomain.DeviceAuthorization) error {
	payload, err := devicePayload(ctx, rec)
	if err != nil {
		return err
	}
	return New(s.Pool).CreateDeviceCode(ctx, CreateDeviceCodeParams{
		DeviceCodeHash: rec.DeviceCodeHash,
		TenantID:       rec.TenantID,
		UserCode:       rec.UserCode,
		UserID:         uuidOrNil(strDeref(rec.UserID)),
		State:          string(rec.State),
		ExpiresAt:      rec.ExpiresAt,
		Payload:        payload,
	})
}

func (s *DeviceCodeStore) Update(ctx context.Context, deviceCodeHash string, change func(*oauthdomain.DeviceAuthorization) (*oauthdomain.DeviceAuthorization, error)) (*oauthdomain.DeviceAuthorization, error) {
	return sharedpg.InTransaction(ctx, s.Pool, func(tx pgx.Tx) (*oauthdomain.DeviceAuthorization, error) {
		queries := New(tx)
		row, err := queries.LockDeviceCodeByHash(ctx, LockDeviceCodeByHashParams{
			DeviceCodeHash: deviceCodeHash,
			TenantID:       tenantports.TenantID(ctx),
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		current, err := deviceFromPayload(row.Payload, row.State)
		if err != nil {
			return nil, err
		}
		updated, err := change(current)
		if err != nil {
			return nil, err
		}
		payload, err := devicePayload(ctx, updated)
		if err != nil {
			return nil, err
		}
		if err := queries.UpdateDeviceCode(ctx, UpdateDeviceCodeParams{
			DeviceCodeHash: deviceCodeHash, TenantID: updated.TenantID,
			UserID: uuidOrNil(strDeref(updated.UserID)), State: string(updated.State),
			ExpiresAt: updated.ExpiresAt, Payload: payload,
		}); err != nil {
			return nil, err
		}
		return updated, nil
	})
}

func (s *DeviceCodeStore) FindByDeviceCodeHash(ctx context.Context, hash string) (*oauthdomain.DeviceAuthorization, error) {
	row, err := New(s.Pool).FindDeviceCodeByHash(ctx, FindDeviceCodeByHashParams{
		DeviceCodeHash: hash,
		TenantID:       tenantports.TenantID(ctx),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return deviceFromPayload(row.Payload, row.State)
}

func (s *DeviceCodeStore) FindByUserCode(ctx context.Context, userCode string) (*oauthdomain.DeviceAuthorization, error) {
	row, err := New(s.Pool).FindDeviceCodeByUserCode(ctx, FindDeviceCodeByUserCodeParams{
		UserCode: userCode,
		TenantID: tenantports.TenantID(ctx),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return deviceFromPayload(row.Payload, row.State)
}

func (s *DeviceCodeStore) Exchange(ctx context.Context, deviceCodeHash string) (*oauthdomain.DeviceAuthorization, error) {
	row, err := New(s.Pool).ExchangeDeviceCode(ctx, ExchangeDeviceCodeParams{
		DeviceCodeHash: deviceCodeHash,
		TenantID:       tenantports.TenantID(ctx),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return deviceFromPayload(row.Payload, row.State)
}

func (s *DeviceCodeStore) DeleteAllForSub(ctx context.Context, sub string) error {
	return New(s.Pool).DeleteDeviceCodesForUser(ctx, DeleteDeviceCodesForUserParams{
		TenantID: tenantports.TenantID(ctx),
		UserID:   uuidOrNil(sub),
	})
}

func (s *DeviceCodeStore) DeleteExpiredBatch(ctx context.Context, cutoff time.Time, limit int) (int, error) {
	deleted, err := New(s.Pool).DeleteExpiredDeviceCodesBatch(ctx, DeleteExpiredDeviceCodesBatchParams{
		Cutoff:     cutoff,
		BatchLimit: int32(limit), //nolint:gosec // G115: small housekeeping batch size
	})
	return int(deleted), err
}
