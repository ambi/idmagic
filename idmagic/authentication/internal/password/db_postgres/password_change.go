package db_postgres

import (
	"context"
	"time"

	trusteddevicepostgres "github.com/ambi/idmagic/idmagic/authentication/internal/trusteddevice/db_postgres"
	passwordports "github.com/ambi/idmagic/idmagic/authentication/password/ports"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"

	"github.com/jackc/pgx/v5"
)

// RevokeUserAccessInTx は、パスワードを変えた User の at より前に発行したトークンを、tx の中で失効させる。
type RevokeUserAccessInTx func(ctx context.Context, tx pgx.Tx, tenantID, userID string, at time.Time) error

// PasswordChangeStore は、新しいパスワードに伴う書き込みを一つのトランザクションで確定する。
type PasswordChangeStore struct {
	Pool sharedpg.DB
	// UsersInTx は IdManagement の UserWriter を作る。
	UsersInTx func(pgx.Tx) userports.UserWriter
	// RevokeInTx は、失効の所有者を知らずに済むよう、組み立て地点が結ぶ。nil なら失効させない。
	RevokeInTx RevokeUserAccessInTx
}

var _ passwordports.PasswordChangeStore = (*PasswordChangeStore)(nil)

// ApplyChange は、passwordports.PasswordChangeStore を満たす。
func (s *PasswordChangeStore) ApplyChange(ctx context.Context, change passwordports.PasswordChange) (*passwordports.PasswordChangeResult, error) {
	return sharedpg.InTransaction(ctx, s.Pool, func(tx pgx.Tx) (*passwordports.PasswordChangeResult, error) {
		return s.applyInTx(ctx, tx, change)
	})
}

func (s *PasswordChangeStore) applyInTx(ctx context.Context, tx pgx.Tx, change passwordports.PasswordChange) (*passwordports.PasswordChangeResult, error) {
	updated, err := s.UsersInTx(tx).Update(ctx, change.UserID, change.Apply)
	if err != nil || updated == nil {
		return nil, err
	}
	if err := PasswordHistoryWriterInTx(tx).Add(ctx, change.UserID, change.PasswordEncoded, change.Now); err != nil {
		return nil, err
	}
	if s.RevokeInTx != nil {
		if err := s.RevokeInTx(ctx, tx, updated.TenantID, updated.ID, change.Now); err != nil {
			return nil, err
		}
	}
	devices := &trusteddevicepostgres.TrustedDeviceRepository{Pool: sharedpg.BindTransaction(tx)}
	// パスワードが変わった以上、それ以前に成立した第二要素の証明も古くなる (REQ-AUTHENTICATION-028)。
	revoked, err := devices.RevokeAllForUser(ctx, updated.TenantID, updated.ID, spec.TrustedDevicePasswordChange, change.Now)
	if err != nil {
		return nil, err
	}
	return &passwordports.PasswordChangeResult{User: updated, RevokedDevices: revoked}, nil
}
