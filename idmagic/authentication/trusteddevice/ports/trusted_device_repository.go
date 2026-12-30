package ports

import (
	"context"
	"time"

	trusteddevicedomain "github.com/ambi/idmagic/idmagic/authentication/trusteddevice/domain"
	"github.com/ambi/idmagic/idmagic/shared/spec"
)

// TrustedDeviceRepository は信頼済みデバイスの永続化。cookie の平文は保存せず、
// selector と verifier_hash だけを持つ。失効は行を削除せず tombstone として残す。
type TrustedDeviceRepository interface {
	// FindBySelector は selector で 1 件を引く。テナント境界は呼び出し側ではなく
	// この照合で閉じるため、tenantID が一致しない行は「無い」として扱う。
	FindBySelector(ctx context.Context, tenantID, selector string) (*trusteddevicedomain.TrustedDevice, error)
	// FindByID は本人のデバイス 1 件を失効済みも含めて引く。tenantID / userID が
	// 一致しない行は「無い」として扱うので、他人のデバイス ID の存在は試せない。
	FindByID(ctx context.Context, tenantID, userID, deviceID string) (*trusteddevicedomain.TrustedDevice, error)
	// ListActiveByUser は now の時点で失効しておらず絶対期限内の行を last_used_at の降順で返す。
	// idle 期限の判定は時刻の比較なので呼び出し側 (domain.Active) が行う。
	ListActiveByUser(ctx context.Context, tenantID, userID string, now time.Time) ([]*trusteddevicedomain.TrustedDevice, error)
	// Create は新しい端末を保存する。同じ識別子の行があれば失敗し、その行を変えない。
	Create(ctx context.Context, device *trusteddevicedomain.TrustedDevice) error
	// SaveRotation は Rotate の結果（verifier_hash と last_used_at）だけを、失効していない行に書く。
	// 読んだ後に失効したか消えた行には書かず、false を返す。
	SaveRotation(ctx context.Context, device *trusteddevicedomain.TrustedDevice) (bool, error)
	// SaveRevocation は Revoke の結果（revoked_at と revoke_reason）だけを、失効していない行に書く。
	// 読んだ後に失効したか消えた行には書かず、false を返す。
	SaveRevocation(ctx context.Context, device *trusteddevicedomain.TrustedDevice) (bool, error)
	// RevokeAllForUser は対象ユーザーの未失効の行をすべて失効させ、失効した行を返す。
	// 既に失効済みの行は idempotent にスキップする。
	RevokeAllForUser(
		ctx context.Context, tenantID, userID string,
		reason spec.TrustedDeviceRevokeReason, now time.Time,
	) ([]*trusteddevicedomain.TrustedDevice, error)
	// DeleteAllForSub は匿名化 cascade から呼ばれる物理削除。
	DeleteAllForSub(ctx context.Context, userID string) error
}
