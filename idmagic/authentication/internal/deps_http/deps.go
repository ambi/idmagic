// Package httpdeps holds the Authentication HTTP layer's Deps type. It is a
// leaf package (no dependency on the feature handlers_http packages) so that
// password/totp/webauthn/mfa/session/recovery handlers_http can depend on it
// without an import cycle back to the context-root handlers_http package
// that wires routes.
package deps_http

import (
	"context"
	"time"

	auditports "github.com/ambi/idmagic/idmagic/audit/ports"
	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	ipintelligenceports "github.com/ambi/idmagic/idmagic/authentication/internal/ipintelligence/ports"
	mfaports "github.com/ambi/idmagic/idmagic/authentication/internal/mfa/ports"
	negotiateusecases "github.com/ambi/idmagic/idmagic/authentication/internal/negotiate/usecases"
	authnports "github.com/ambi/idmagic/idmagic/authentication/internal/ports"
	securitynotificationports "github.com/ambi/idmagic/idmagic/authentication/internal/securitynotification/ports"
	securitynotificationusecases "github.com/ambi/idmagic/idmagic/authentication/internal/securitynotification/usecases"
	sessionusecases "github.com/ambi/idmagic/idmagic/authentication/internal/session/usecases"
	signinriskports "github.com/ambi/idmagic/idmagic/authentication/internal/signinrisk/ports"
	signinriskusecases "github.com/ambi/idmagic/idmagic/authentication/internal/signinrisk/usecases"
	trusteddeviceusecases "github.com/ambi/idmagic/idmagic/authentication/internal/trusteddevice/usecases"
	authusecases "github.com/ambi/idmagic/idmagic/authentication/internal/usecases"
	userriskports "github.com/ambi/idmagic/idmagic/authentication/internal/userrisk/ports"
	userriskusecases "github.com/ambi/idmagic/idmagic/authentication/internal/userrisk/usecases"
	webauthnusecases "github.com/ambi/idmagic/idmagic/authentication/internal/webauthn/usecases"
	passwordports "github.com/ambi/idmagic/idmagic/authentication/password/ports"
	recoveryports "github.com/ambi/idmagic/idmagic/authentication/recovery/ports"
	sessionports "github.com/ambi/idmagic/idmagic/authentication/session/ports"
	signinports "github.com/ambi/idmagic/idmagic/authentication/signin/ports"
	totpports "github.com/ambi/idmagic/idmagic/authentication/totp/ports"
	trusteddeviceports "github.com/ambi/idmagic/idmagic/authentication/trusteddevice/ports"
	webauthnports "github.com/ambi/idmagic/idmagic/authentication/webauthn/ports"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	notificationports "github.com/ambi/idmagic/idmagic/shared/notification/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	policyports "github.com/ambi/idmagic/idmagic/signinpolicy/ports"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"

	"github.com/labstack/echo/v5"
)

// Deps は authentication HTTP ハンドラが必要とする依存。
type Deps struct {
	support.Deps
	*support.Authenticator

	AuditEventRepo      auditports.AuditEventRepository
	UserRepo            userports.UserRepository
	SessionManager      *sessionusecases.SessionManager
	PasswordHasher      passwordports.PasswordHasher
	PasswordDelegation  passwordports.PasswordDelegation
	PasswordHistoryRepo passwordports.PasswordHistoryRepository
	// SessionTokens はセッションの失効に合わせて、その sid に結び付いた OAuth のトークンを
	// 失効させる。RegisterRoutes が必須の引数として受け取る。
	SessionTokens           SessionTokenRevoker
	MfaFactorRepo           totpports.MfaFactorRepository
	MfaEnrollmentBypassRepo mfaports.MfaEnrollmentBypassRepository
	AuthEventBucketStore    authnports.AuthEventBucketStore
	TenantRepo              tenantports.TenantRepository
	PasswordResetTokenStore passwordports.PasswordResetTokenStore
	EmailSender             notificationports.EmailSender
	Notifier                notificationports.Notifier
	BreachedPasswordChecker passwordports.BreachedPasswordChecker

	// WebAuthn / Passkey と backup recovery code の self-service 管理。
	// WebAuthnRP が nil の場合 WebAuthn 登録は無効。
	WebAuthnRP             *webauthnusecases.RelyingParty
	WebAuthnCredentialRepo webauthnports.WebAuthnCredentialRepository
	WebAuthnSessionStore   webauthnports.WebAuthnSessionStore
	RecoveryCodeRepo       recoveryports.RecoveryCodeRepository

	// TrustedDeviceRepo は信頼済みデバイスの一覧・失効と、資格情報が変わったときの
	// 一括失効に使う。nil なら信頼済みデバイスは存在しないものとして扱う。
	TrustedDeviceRepo trusteddeviceports.TrustedDeviceRepository

	// SignInRiskRepo は一次認証の時点のサインインのリスクの算出に使う見慣れた性質。
	// nil ならリスクを算出せず、サインインポリシーはリスクの規則を条件を満たしたものとして評価する。
	SignInRiskRepo signinriskports.Repository

	// IPIntelligence は要求元の IP の国、ASN、位置、匿名性を引く。nil ならどれも得られないものとして扱う。
	IPIntelligence ipintelligenceports.Intelligence

	// UserRiskRepo は解消していない利用者のリスク。nil なら利用者のリスクを持たない。
	UserRiskRepo userriskports.Repository

	// NotificationPreferenceRepo は本人によるセキュリティ通知の受信設定。
	// nil なら取得は「すべて有効」を返し、更新は保存できないことを明示して失敗する。
	NotificationPreferenceRepo securitynotificationports.PreferenceRepository

	// DefaultSignInPolicyRepo はアカウントポータルに適用されるテナントデフォルトの sign-in policy。
	// セキュリティ設定の応答で MFA の強制開始を予告し、対話のログインで IdMagic 自身の画面への
	// サインインに適用する。nil ならどちらも行わない。
	DefaultSignInPolicyRepo policyports.DefaultSignInPolicyRepository

	// LoginAttemptThrottle、SentinelPasswordHash、TenantSaltStore は対話のログインの
	// パスワードの照合と失敗の抑制に使う。
	LoginAttemptThrottle sessionports.LoginAttemptThrottle
	SentinelPasswordHash string
	TenantSaltStore      auditports.TenantSaltStore
	// Authorizations は、対話のログインが認証を終えたあとに続ける認可要求を引く。
	Authorizations         signinports.PendingAuthorizations
	NegotiateService       *negotiateusecases.Service
	NegotiateAttemptSecret []byte
	AutomaticNegotiate     bool
	// Now は対話のログインが MFA の登録期限を決め、確定の時点で期限と比べる時刻を返す。
	// nil なら実時計を使う。
	Now func() time.Time
}

// PasswordAuthentication は、対話のログインとほかのモジュールが共有するパスワード認証を組み立てる。
func (d Deps) PasswordAuthentication() authusecases.PasswordAuthentication {
	return authusecases.PasswordAuthentication{
		UserRepo: d.UserRepo, PasswordHasher: d.PasswordHasher, SentinelPasswordHash: d.SentinelPasswordHash,
		PasswordDelegation:   d.PasswordDelegation,
		LoginAttemptThrottle: d.LoginAttemptThrottle, AuthEventBucketStore: d.AuthEventBucketStore,
		TenantSaltStore: d.TenantSaltStore, Emit: d.Emit, Metrics: d.Metrics,
		BreachedPasswordChecker: d.BreachedPasswordChecker, UserRisk: d.UserRiskDeps(),
		IPIntelligence: d.IPIntelligence,
	}
}

// CredentialAttempts は、第二要素のコードと再認証のパスワードの試行の制限を組み立てる。
func (d Deps) CredentialAttempts() authusecases.CredentialAttempts {
	return authusecases.CredentialAttempts{
		Throttle: d.LoginAttemptThrottle, TenantSaltStore: d.TenantSaltStore, Metrics: d.Metrics, Emit: d.Emit,
	}
}

// ResolveAuthentication はリクエストの認証を、AMR や保留の目的まで読める認証の文脈として返す。
func (d Deps) ResolveAuthentication(c *echo.Context) (*authdomain.AuthenticationContext, error) {
	authn, err := d.Authenticate(c)
	if err != nil || authn == nil {
		return nil, err
	}
	return authdomain.ContextOf(authn), nil
}

// SessionTokenRevoker は、sid のログインセッションに結び付いた OAuth のトークンを失効させる。
// 実装は OAuth2 が所有し、組み立て地点が結ぶ。
type SessionTokenRevoker interface {
	RevokeTokensBySid(ctx context.Context, sid string) error
}

// NotificationPreferenceDeps はセキュリティ通知の受信設定の use case へ渡す依存。
func (d Deps) NotificationPreferenceDeps() securitynotificationusecases.PreferenceDeps {
	return securitynotificationusecases.PreferenceDeps{Repo: d.NotificationPreferenceRepo}
}

// SignInRiskDeps はサインインのリスクの算出と記録の use case へ渡す依存を組み立てる。
func (d Deps) SignInRiskDeps() signinriskusecases.Deps {
	return signinriskusecases.Deps{Repo: d.SignInRiskRepo, SaltStore: d.TenantSaltStore, Emit: d.Emit}
}

// UserRiskDeps は利用者のリスクの記録と解消の use case へ渡す依存を組み立てる。
func (d Deps) UserRiskDeps() userriskusecases.Deps {
	return userriskusecases.Deps{Repo: d.UserRiskRepo, Emit: d.Emit}
}

// UserRiskReader は、サインインポリシーの評価が利用者のリスクを読む契約を返す。保存先が未配線なら nil を返す。
func (d Deps) UserRiskReader() policyports.UserRisks {
	if d.UserRiskRepo == nil {
		return nil
	}
	return d.UserRiskDeps()
}

// TrustedDeviceDeps は信頼済みデバイスの use case へ渡す依存を組み立てる。
func (d Deps) TrustedDeviceDeps() trusteddeviceusecases.Deps {
	return trusteddeviceusecases.Deps{Repo: d.TrustedDeviceRepo, Emit: d.Emit}
}

// TrustedDeviceRevoker は、資格情報を変えるユースケース (REQ-AUTHENTICATION-028 の契機) へ渡す
// 失効の契約を返す。保存先が未配線なら nil を返し、ユースケースが最初の作用より前に拒否する。
func (d Deps) TrustedDeviceRevoker() trusteddeviceports.UserDeviceRevoker {
	if d.TrustedDeviceRepo == nil {
		return nil
	}
	return trusteddeviceusecases.UserDeviceRevoker{Repo: d.TrustedDeviceRepo}
}

// LegacyEmit adapts the fire-and-forget support.Deps.Emit to the
// error-returning signature ChangePasswordDeps requires. It is
// the default for handlers not yet migrated to the transaction runner.
// Exported so the password/totp/webauthn/mfa/
// session/recovery feature packages can call it across the Phase 2
// package boundary.
func (d Deps) LegacyEmit() func(spec.DomainEvent) error {
	return func(event spec.DomainEvent) error {
		if d.Emit != nil {
			d.Emit(event)
		}
		return nil
	}
}
