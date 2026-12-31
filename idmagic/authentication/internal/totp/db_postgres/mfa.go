package db_postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	totpdomain "github.com/ambi/idmagic/idmagic/authentication/totp/domain"
	totpports "github.com/ambi/idmagic/idmagic/authentication/totp/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

const (
	mfaFactorRecordContext = "Authentication"
	mfaFactorTable         = "mfa_factors"
	mfaFactorSecretField   = "secret"
)

// MfaFactorRepository (Authentication). Cipher envelope-encrypts Secret at
// rest: Save always encrypts and never writes the legacy plaintext
// column; Find/ListBySub dual-read rows written before this migration
// (secret populated, secret_ciphertext NULL) until the data_key_reencryption job backfills them.
type MfaFactorRepository struct {
	Pool   sharedpg.DB
	Cipher totpports.SecretCipher
}

func (r *MfaFactorRepository) queries() *Queries { return New(r.Pool) }

func (r *MfaFactorRepository) ListBySub(ctx context.Context, sub string) ([]*totpdomain.MfaFactor, error) {
	rows, err := r.queries().ListMfaFactorsBySub(ctx, sub)
	if err != nil {
		return nil, err
	}
	out := make([]*totpdomain.MfaFactor, 0, len(rows))
	for _, row := range rows {
		factor, err := r.mfaFactorFromRow(ctx, (*GetMfaFactorRow)(row))
		if err != nil {
			return nil, err
		}
		out = append(out, factor)
	}
	return out, nil
}

func (r *MfaFactorRepository) Find(
	ctx context.Context,
	sub string,
	factorType spec.MfaFactorType,
) (*totpdomain.MfaFactor, error) {
	row, err := r.queries().GetMfaFactor(ctx, GetMfaFactorParams{UserID: sub, Type: string(factorType)})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return r.mfaFactorFromRow(ctx, row)
}

func (r *MfaFactorRepository) Create(ctx context.Context, factor *totpdomain.MfaFactor) error {
	create, err := r.PrepareCreate(ctx, factor)
	if err != nil {
		return err
	}
	return create(ctx, r.Pool)
}

// PrepareCreate は、シークレットを暗号化し、factor を登録する書き込みを返す。暗号化は鍵の取得と作成を
// 伴うので、トランザクションで登録する呼び出し側は、始める前にこれを呼ぶ。
func (r *MfaFactorRepository) PrepareCreate(ctx context.Context, factor *totpdomain.MfaFactor) (func(context.Context, DBTX) error, error) {
	if err := factor.Validate(); err != nil {
		return nil, err
	}
	params := CreateMfaFactorParams{
		UserID:     factor.UserID,
		Type:       string(factor.Type),
		Label:      textOrNil(factor.Label),
		CreatedAt:  factor.CreatedAt,
		LastUsedAt: timestamptzOrNil(factor.LastUsedAt),
	}
	if factor.LastUsedStep != nil {
		params.LastUsedStep = pgtype.Int8{Int64: *factor.LastUsedStep, Valid: true}
	}
	if factor.Secret != nil {
		version, ciphertext, err := r.Cipher.Encrypt(
			ctx, tenantports.TenantID(ctx), mfaFactorRecordContext, mfaFactorTable,
			mfaFactorRecordID(factor.UserID, factor.Type), mfaFactorSecretField, *factor.Secret,
		)
		if err != nil {
			return nil, err
		}
		params.SecretKeyVersion = pgtype.Int4{Int32: int32(version), Valid: true} //nolint:gosec // G115: DEK version is a small monotonic counter, well under int32 max
		params.SecretCiphertext = ciphertext
	}
	return func(ctx context.Context, db DBTX) error {
		err := New(db).CreateMfaFactor(ctx, params)
		if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.Code == "23505" {
			return totpports.ErrMfaFactorExists
		}
		return err
	}, nil
}

func (r *MfaFactorRepository) ConsumeTOTPStep(ctx context.Context, sub string, step int64, now time.Time) (bool, error) {
	updated, err := r.queries().ConsumeTOTPStep(ctx, ConsumeTOTPStepParams{
		UserID: sub, Type: string(spec.MfaFactorTOTP), Step: step, UsedAt: now,
	})
	return updated == 1, err
}

func (r *MfaFactorRepository) Delete(ctx context.Context, sub string, factorType spec.MfaFactorType) error {
	return r.queries().DeleteMfaFactor(ctx, DeleteMfaFactorParams{UserID: sub, Type: string(factorType)})
}

func (r *MfaFactorRepository) DeleteAllForSub(ctx context.Context, sub string) error {
	return r.queries().DeleteMfaFactorsForSub(ctx, sub)
}

func (r *MfaFactorRepository) mfaFactorFromRow(
	ctx context.Context,
	row *GetMfaFactorRow,
) (*totpdomain.MfaFactor, error) {
	factor := &totpdomain.MfaFactor{
		UserID:     row.UserID,
		Type:       spec.MfaFactorType(row.Type),
		Label:      textPtr(row.Label),
		CreatedAt:  row.CreatedAt,
		LastUsedAt: timestamptzPtr(row.LastUsedAt),
	}
	if row.LastUsedStep.Valid {
		factor.LastUsedStep = &row.LastUsedStep.Int64
	}
	switch {
	case row.SecretKeyVersion.Valid && len(row.SecretCiphertext) > 0:
		plaintext, err := r.Cipher.Decrypt(
			ctx, tenantports.TenantID(ctx), mfaFactorRecordContext, mfaFactorTable,
			mfaFactorRecordID(factor.UserID, factor.Type), mfaFactorSecretField,
			int(row.SecretKeyVersion.Int32), row.SecretCiphertext,
		)
		if err != nil {
			return nil, err
		}
		factor.Secret = &plaintext
	case row.Secret.Valid:
		factor.Secret = &row.Secret.String
	}
	return factor, factor.Validate()
}

func mfaFactorRecordID(userID string, factorType spec.MfaFactorType) string {
	return userID + ":" + string(factorType)
}
