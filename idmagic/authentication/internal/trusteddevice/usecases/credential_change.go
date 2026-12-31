package usecases

import (
	"context"
	"errors"
	"time"

	trusteddevicedomain "github.com/ambi/idmagic/idmagic/authentication/trusteddevice/domain"
	trusteddeviceports "github.com/ambi/idmagic/idmagic/authentication/trusteddevice/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
)

// ErrTrustedDeviceRevokerMissing は、全セッションを失効させるユースケースの依存に失効の契約が渡されていない
// ことを表す。端末の失効だけを黙って省かないよう、ユースケースは最初の作用より前に拒否する。
var ErrTrustedDeviceRevokerMissing = errors.New("trusted device revoker is not wired")

// RequireRevoker は、REQ-AUTHENTICATION-028 の契機となるユースケースが入口で呼び、失効の契約が
// 渡されていなければ ErrTrustedDeviceRevokerMissing を返す。
func RequireRevoker(revoker trusteddeviceports.UserDeviceRevoker) error {
	if revoker == nil {
		return ErrTrustedDeviceRevokerMissing
	}
	return nil
}

// RevokeOnCredentialChange は、全セッションを失効させたユースケースが呼び、対象の User の
// 記憶済みの端末をすべて失効させる (REQ-AUTHENTICATION-028)。資格情報の変更は、その保存先が失効も一緒に
// 確定するので、これを呼ばない。TrustedDeviceRevoked は呼び出し側の
// emit で発行する。失効したすべての端末のイベントを発行してから、発行の最初のエラーを返す。
// emit が nil なら発行を省く。
func RevokeOnCredentialChange(
	ctx context.Context,
	revoker trusteddeviceports.UserDeviceRevoker,
	emit func(spec.DomainEvent) error,
	tenantID, userID string,
	reason spec.TrustedDeviceRevokeReason,
	now time.Time,
) error {
	if err := RequireRevoker(revoker); err != nil {
		return err
	}
	events, err := revoker.RevokeAllForUser(ctx, tenantID, userID, reason, now)
	if err != nil {
		return err
	}
	return emitAll(emit, events)
}

// EmitRevoked は、資格情報の変更と一緒に失効した devices の TrustedDeviceRevoked を、確定の後に発行する。
// すべてを発行してから、最初のエラーを返す。emit が nil なら発行を省く。
func EmitRevoked(emit func(spec.DomainEvent) error, devices []*trusteddevicedomain.TrustedDevice, now time.Time) error {
	events := make([]spec.DomainEvent, len(devices))
	for i, device := range devices {
		events[i] = trusteddevicedomain.RevokedEvent(device, now)
	}
	return emitAll(emit, events)
}

func emitAll(emit func(spec.DomainEvent) error, events []spec.DomainEvent) error {
	if emit == nil {
		return nil
	}
	var first error
	for _, event := range events {
		if err := emit(event); err != nil && first == nil {
			first = err
		}
	}
	return first
}

// EmitWithoutError は、失敗を返さない発行先を RevokeOnCredentialChange の emit に合わせる。
func EmitWithoutError(emit func(spec.DomainEvent)) func(spec.DomainEvent) error {
	if emit == nil {
		return nil
	}
	return func(event spec.DomainEvent) error {
		emit(event)
		return nil
	}
}
