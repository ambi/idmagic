// Package authentication は Authentication モジュールの組み立てを所有する。保存先と実行時の依存を
// Module に束ね、経路の登録、サインインの手順、セキュリティ通知、保持期間の掃除を、組み立て地点が渡す
// ほかのモジュールの依存とともに組み立てる。
package authentication

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	federationports "github.com/ambi/idmagic/idmagic/authentication/internal/federation/ports"
	ipintelligenceports "github.com/ambi/idmagic/idmagic/authentication/internal/ipintelligence/ports"
	mfaports "github.com/ambi/idmagic/idmagic/authentication/internal/mfa/ports"
	negotiateusecases "github.com/ambi/idmagic/idmagic/authentication/internal/negotiate/usecases"
	authnports "github.com/ambi/idmagic/idmagic/authentication/internal/ports"
	securitynotificationports "github.com/ambi/idmagic/idmagic/authentication/internal/securitynotification/ports"
	sessionusecases "github.com/ambi/idmagic/idmagic/authentication/internal/session/usecases"
	signinriskports "github.com/ambi/idmagic/idmagic/authentication/internal/signinrisk/ports"
	trusteddeviceusecases "github.com/ambi/idmagic/idmagic/authentication/internal/trusteddevice/usecases"
	userriskports "github.com/ambi/idmagic/idmagic/authentication/internal/userrisk/ports"
	userriskusecases "github.com/ambi/idmagic/idmagic/authentication/internal/userrisk/usecases"
	passwordports "github.com/ambi/idmagic/idmagic/authentication/password/ports"
	recoveryports "github.com/ambi/idmagic/idmagic/authentication/recovery/ports"
	sessionports "github.com/ambi/idmagic/idmagic/authentication/session/ports"
	totpports "github.com/ambi/idmagic/idmagic/authentication/totp/ports"
	trusteddeviceports "github.com/ambi/idmagic/idmagic/authentication/trusteddevice/ports"
	webauthnports "github.com/ambi/idmagic/idmagic/authentication/webauthn/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	policyports "github.com/ambi/idmagic/idmagic/signinpolicy/ports"
)

// Module は authentication context が所有する永続化 port と実行時依存の束。
// bootstrap は backend ごとの adapter を組み立て、起動時に実行時依存を補完する。
type Module struct {
	// logoutRevoker は、WithLogoutRecord がログアウトの失効と一緒に確定する作用を結んだ失効の操作である。
	logoutRevoker            sessionports.LogoutRevoker
	negotiateService         *negotiateusecases.Service
	negotiateAttemptSecret   []byte
	automaticNegotiate       bool
	FederationConnectionRepo federationports.ConnectionRepository
	FederationIdentityRepo   federationports.IdentityRepository
	// LinkInTransaction は、ほかの所有者が作る User と、外部の subject との関連付けを一つに確定する。
	LinkInTransaction        func(ctx context.Context, run func(pgx.Tx, federationports.IdentityRepository) error) error
	FederationAttemptStore   federationports.AttemptStore
	FederationReplayStore    federationports.ReplayStore
	FederationSecretResolver federationports.SecretResolver
	MfaFactorRepo            totpports.MfaFactorRepository
	// FactorChanges は、認証の要素の登録、解除、リセットを、mfa_enrolled と信頼済みデバイスの失効と一緒に確定する。
	FactorChanges           mfaports.FactorChangeStore
	MfaEnrollmentBypassRepo mfaports.MfaEnrollmentBypassRepository
	PasswordHistoryRepo     passwordports.PasswordHistoryRepository
	PasswordChanges         passwordports.PasswordChangeStore
	PasswordResetTokenStore passwordports.PasswordResetTokenStore
	SessionStore            sessionports.SessionStore
	WebAuthnCredentialRepo  webauthnports.WebAuthnCredentialRepository
	WebAuthnSessionStore    webauthnports.WebAuthnSessionStore
	WebAuthnRP              *WebAuthnRelyingParty
	RecoveryCodeRepo        recoveryports.RecoveryCodeRepository
	TrustedDeviceRepo       trusteddeviceports.TrustedDeviceRepository
	// NotificationPreferenceRepo / KnownSignInDeviceRepo はアカウントのセキュリティ
	// 通知。どちらも nil なら「すべて有効・端末は記録しない」として振る舞い、
	// 通知の配線が無い構成でも認証と資格情報の変更は変わらない。
	NotificationPreferenceRepo securitynotificationports.PreferenceRepository
	KnownSignInDeviceRepo      securitynotificationports.KnownDeviceRepository
	// SignInRiskRepo はサインインのリスクの算出が読む見慣れた性質。
	// nil ならリスクを算出しない。
	SignInRiskRepo signinriskports.Repository
	// IPIntelligence は要求元の IP の国、ASN、位置、匿名性を引く。nil ならこれらの信号を出さず、
	// イベントに国コードを載せない。
	IPIntelligence ipintelligenceports.Intelligence
	// UserRiskRepo は解消していない利用者のリスク。nil なら利用者のリスクを持たない。
	UserRiskRepo            userriskports.Repository
	NewLoginAttemptThrottle func(sessionports.LoginThrottleConfigs) sessionports.LoginAttemptThrottle
	AuthEventBucketStore    authnports.AuthEventBucketStore

	PasswordHasher          passwordports.PasswordHasher
	BreachedPasswordChecker passwordports.BreachedPasswordChecker
	LoginAttemptThrottle    sessionports.LoginAttemptThrottle
	SentinelPasswordHash    string
	SessionManager          *sessionusecases.SessionManager
	AuthnResolver           authdomain.AuthenticationContextResolver
	// Now は対話のログインが MFA の登録期限を決め、確定の時点で期限と比べる時刻を返す。
	// nil なら実時計を使う。
	Now func() time.Time
}

// UserDeviceRevoker は、利用者の信頼済みデバイスをまとめて失効させる契約を返す。保存先が
// 未配線なら nil を返し、受け取る側は失効を行わない。nil の保存先を包んだ値を返すと、
// 受け取る側の nil の確認をすり抜けて呼び出しで panic するからである。
func (m Module) UserDeviceRevoker() trusteddeviceports.UserDeviceRevoker {
	if m.TrustedDeviceRepo == nil {
		return nil
	}
	return trusteddeviceusecases.UserDeviceRevoker{Repo: m.TrustedDeviceRepo}
}

// LogoutSessions は、RP-Initiated Logout がログインセッションを終わらせる操作を返す。
// SessionManager が未配線なら、組み立て地点は値を渡さない。
func (m Module) LogoutSessions(emit func(spec.DomainEvent)) sessionusecases.LogoutSessions {
	return sessionusecases.LogoutSessions{Manager: m.SessionManager, Emit: emit, Revoker: m.logoutRevoker}
}

// UserRisks は、サインインポリシーの評価が利用者のリスクの現在の水準を読む契約を返す。保存先が未配線なら
// nil を返し、評価は利用者のリスクを読めなかったものとして安全な側に倒れる。
func (m Module) UserRisks() policyports.UserRisks {
	if m.UserRiskRepo == nil {
		return nil
	}
	return userriskusecases.Deps{Repo: m.UserRiskRepo}
}
