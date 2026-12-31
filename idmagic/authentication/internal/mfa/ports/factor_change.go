package ports

import (
	"context"
	"time"

	totpdomain "github.com/ambi/idmagic/idmagic/authentication/totp/domain"
	trusteddevicedomain "github.com/ambi/idmagic/idmagic/authentication/trusteddevice/domain"
	webauthndomain "github.com/ambi/idmagic/idmagic/authentication/webauthn/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	"github.com/ambi/idmagic/idmagic/shared/spec"
)

// FactorWrite は、User の認証の要素を変える一つの書き込みである。
type FactorWrite interface{ factorWrite() }

type (
	// EnrollTOTP は TOTP の要素を登録する。すでにあれば totpports.ErrMfaFactorExists で失敗する。
	EnrollTOTP struct{ Factor *totpdomain.MfaFactor }
	// RemoveTOTP は、AcceptedStep のコードを受け付けて TOTP の要素を消す。すでに受け付けたステップか
	// それより古いステップなら、totpports.ErrTOTPStepConsumed で失敗する。
	RemoveTOTP struct{ AcceptedStep int64 }
	// RegisterWebAuthn は WebAuthn の資格情報を登録する。credential ID が登録済みなら
	// webauthnports.ErrWebAuthnCredentialExists で失敗する。
	RegisterWebAuthn struct {
		Credential *webauthndomain.WebAuthnCredential
	}
	// RemoveWebAuthn は User の WebAuthn の資格情報を一つ消す。
	RemoveWebAuthn struct{ CredentialID string }
	// ResetAuthenticators は、指定した種類の要素をすべて消す。
	ResetAuthenticators struct {
		Targets []spec.AuthenticatorResetTarget
	}
)

func (EnrollTOTP) factorWrite()          {}
func (RemoveTOTP) factorWrite()          {}
func (RegisterWebAuthn) factorWrite()    {}
func (RemoveWebAuthn) factorWrite()      {}
func (ResetAuthenticators) factorWrite() {}

// FactorChange は、認証の要素の変更として一緒に確定する作用である。
type FactorChange struct {
	UserID string
	Write  FactorWrite
	// Reason は、一緒に失効させる信頼済みデバイスに残す理由である。
	Reason spec.TrustedDeviceRevokeReason
	Now    time.Time
}

// FactorChangeResult は、確定した変更の結果である。
type FactorChangeResult struct {
	// User は、MfaEnrolled を要素に合わせて保存した User である。
	User *userdomain.User
	// RevokedDevices は、この変更が失効させた信頼済みデバイスである。
	RevokedDevices []*trusteddevicedomain.TrustedDevice
}

// FactorChangeStore は、認証の要素、User の MfaEnrolled、信頼済みデバイスの失効を
// 一つのトランザクションで確定する境界である。本人の操作も管理者のリセットも、要素をこれで変える。
type FactorChangeStore interface {
	// ApplyFactorChange は、User がなければ何も変えずに nil を返す。
	ApplyFactorChange(ctx context.Context, change FactorChange) (*FactorChangeResult, error)
}
