package db_postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	mfaports "github.com/ambi/idmagic/idmagic/authentication/internal/mfa/ports"
	recoverypostgres "github.com/ambi/idmagic/idmagic/authentication/internal/recovery/db_postgres"
	totppostgres "github.com/ambi/idmagic/idmagic/authentication/internal/totp/db_postgres"
	trusteddevicepostgres "github.com/ambi/idmagic/idmagic/authentication/internal/trusteddevice/db_postgres"
	webauthnpostgres "github.com/ambi/idmagic/idmagic/authentication/internal/webauthn/db_postgres"
	totpports "github.com/ambi/idmagic/idmagic/authentication/totp/ports"
	trusteddevicedomain "github.com/ambi/idmagic/idmagic/authentication/trusteddevice/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
)

// FactorChangeStore は、mfaports.FactorChangeStore を PostgreSQL で満たす。
type FactorChangeStore struct {
	Pool sharedpg.DB
	// Factors は、TOTP のシークレットを暗号化して保存する。
	Factors *totppostgres.MfaFactorRepository
	// UsersInTx は IdManagement の UserWriter を作る。
	UsersInTx func(pgx.Tx) userports.UserWriter
}

var _ mfaports.FactorChangeStore = (*FactorChangeStore)(nil)

// writeInTx は、呼び出し側のトランザクションで認証の要素を変える。
type writeInTx func(ctx context.Context, tx pgx.Tx) error

// ApplyFactorChange は、User の行を固定してから要素を変え、残った要素を数える。同じ User の変更は
// 順に確定するので、重なっても、後の変更は前の変更が残した要素を数える。
func (s *FactorChangeStore) ApplyFactorChange(ctx context.Context, change mfaports.FactorChange) (*mfaports.FactorChangeResult, error) {
	write, err := s.prepare(ctx, change)
	if err != nil {
		return nil, err
	}
	return sharedpg.InTransaction(ctx, s.Pool, func(tx pgx.Tx) (*mfaports.FactorChangeResult, error) {
		var revoked []*trusteddevicedomain.TrustedDevice
		user, err := s.UsersInTx(tx).Update(ctx, change.UserID, func(latest *userdomain.User) (bool, error) {
			if err := write(ctx, tx); err != nil {
				return false, err
			}
			enrolled, err := New(tx).HasSecondFactor(ctx, change.UserID)
			if err != nil {
				return false, err
			}
			devices := &trusteddevicepostgres.TrustedDeviceRepository{Pool: sharedpg.BindTransaction(tx)}
			revoked, err = devices.RevokeAllForUser(ctx, latest.TenantID, latest.ID, change.Reason, change.Now)
			if err != nil || latest.MfaEnrolled == enrolled {
				return false, err
			}
			latest.MfaEnrolled = enrolled
			latest.UpdatedAt = change.Now
			return true, nil
		})
		if err != nil || user == nil {
			return nil, err
		}
		return &mfaports.FactorChangeResult{User: user, RevokedDevices: revoked}, nil
	})
}

// prepare は、鍵の取得を伴う暗号化をトランザクションの前に済ませ、書き込みを返す。
func (s *FactorChangeStore) prepare(ctx context.Context, change mfaports.FactorChange) (writeInTx, error) {
	switch write := change.Write.(type) {
	case mfaports.EnrollTOTP:
		create, err := s.Factors.PrepareCreate(ctx, write.Factor)
		if err != nil {
			return nil, err
		}
		return func(ctx context.Context, tx pgx.Tx) error { return create(ctx, tx) }, nil
	case mfaports.RemoveTOTP:
		return func(ctx context.Context, tx pgx.Tx) error {
			factors := s.factorsIn(tx)
			// コードの受理も一緒に巻き戻すので、確定できなければ同じコードでやり直せる。
			accepted, err := factors.ConsumeTOTPStep(ctx, change.UserID, write.AcceptedStep, change.Now)
			if err != nil {
				return err
			}
			if !accepted {
				return totpports.ErrTOTPStepConsumed
			}
			return factors.Delete(ctx, change.UserID, spec.MfaFactorTOTP)
		}, nil
	case mfaports.RegisterWebAuthn:
		return func(ctx context.Context, tx pgx.Tx) error {
			return credentialsIn(tx).Create(ctx, write.Credential)
		}, nil
	case mfaports.RemoveWebAuthn:
		return func(ctx context.Context, tx pgx.Tx) error {
			return credentialsIn(tx).Delete(ctx, change.UserID, write.CredentialID)
		}, nil
	case mfaports.ResetAuthenticators:
		return func(ctx context.Context, tx pgx.Tx) error {
			return s.resetInTx(ctx, tx, change.UserID, write.Targets)
		}, nil
	default:
		return nil, fmt.Errorf("authentication: unsupported factor write %T", change.Write)
	}
}

func (s *FactorChangeStore) resetInTx(ctx context.Context, tx pgx.Tx, userID string, targets []spec.AuthenticatorResetTarget) error {
	for _, target := range targets {
		var err error
		switch target {
		case spec.AuthenticatorResetTotp:
			err = s.factorsIn(tx).Delete(ctx, userID, spec.MfaFactorTOTP)
		case spec.AuthenticatorResetWebauthn:
			err = credentialsIn(tx).DeleteAllForSub(ctx, userID)
		case spec.AuthenticatorResetRecoveryCode:
			err = (&recoverypostgres.RecoveryCodeRepository{Pool: sharedpg.BindTransaction(tx)}).DeleteAllForSub(ctx, userID)
		default:
			err = fmt.Errorf("authentication: unsupported authenticator reset target %q", target)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *FactorChangeStore) factorsIn(tx pgx.Tx) *totppostgres.MfaFactorRepository {
	return &totppostgres.MfaFactorRepository{Pool: sharedpg.BindTransaction(tx), Cipher: s.Factors.Cipher}
}

func credentialsIn(tx pgx.Tx) *webauthnpostgres.WebAuthnCredentialRepository {
	return &webauthnpostgres.WebAuthnCredentialRepository{Pool: sharedpg.BindTransaction(tx)}
}
