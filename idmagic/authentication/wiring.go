package authentication

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/labstack/echo/v5"

	auditports "github.com/ambi/idmagic/idmagic/audit/ports"
	authnpostgres "github.com/ambi/idmagic/idmagic/authentication/internal/db_postgres"
	authhttpdeps "github.com/ambi/idmagic/idmagic/authentication/internal/deps_http"
	federationpostgres "github.com/ambi/idmagic/idmagic/authentication/internal/federation/db_postgres"
	federationdomain "github.com/ambi/idmagic/idmagic/authentication/internal/federation/domain"
	federationhttp "github.com/ambi/idmagic/idmagic/authentication/internal/federation/handlers_http"
	federationports "github.com/ambi/idmagic/idmagic/authentication/internal/federation/ports"
	oidcprotocol "github.com/ambi/idmagic/idmagic/authentication/internal/federation/protocol_oidc"
	federationsecrets "github.com/ambi/idmagic/idmagic/authentication/internal/federation/secrets_env"
	federationusecases "github.com/ambi/idmagic/idmagic/authentication/internal/federation/usecases"
	authhttp "github.com/ambi/idmagic/idmagic/authentication/internal/handlers_http"
	mfapostgres "github.com/ambi/idmagic/idmagic/authentication/internal/mfa/db_postgres"
	passwordpostgres "github.com/ambi/idmagic/idmagic/authentication/internal/password/db_postgres"
	authnports "github.com/ambi/idmagic/idmagic/authentication/internal/ports"
	recoverypostgres "github.com/ambi/idmagic/idmagic/authentication/internal/recovery/db_postgres"
	securitynotificationpostgres "github.com/ambi/idmagic/idmagic/authentication/internal/securitynotification/db_postgres"
	securitynotificationusecases "github.com/ambi/idmagic/idmagic/authentication/internal/securitynotification/usecases"
	sessionpostgres "github.com/ambi/idmagic/idmagic/authentication/internal/session/db_postgres"
	sessionusecases "github.com/ambi/idmagic/idmagic/authentication/internal/session/usecases"
	signinhttp "github.com/ambi/idmagic/idmagic/authentication/internal/signin/handlers_http"
	signinriskpostgres "github.com/ambi/idmagic/idmagic/authentication/internal/signinrisk/db_postgres"
	totppostgres "github.com/ambi/idmagic/idmagic/authentication/internal/totp/db_postgres"
	totpusecases "github.com/ambi/idmagic/idmagic/authentication/internal/totp/usecases"
	trusteddevicepostgres "github.com/ambi/idmagic/idmagic/authentication/internal/trusteddevice/db_postgres"
	authusecases "github.com/ambi/idmagic/idmagic/authentication/internal/usecases"
	userriskpostgres "github.com/ambi/idmagic/idmagic/authentication/internal/userrisk/db_postgres"
	webauthnpostgres "github.com/ambi/idmagic/idmagic/authentication/internal/webauthn/db_postgres"
	webauthnusecases "github.com/ambi/idmagic/idmagic/authentication/internal/webauthn/usecases"
	passwordports "github.com/ambi/idmagic/idmagic/authentication/password/ports"
	sessionports "github.com/ambi/idmagic/idmagic/authentication/session/ports"
	signinports "github.com/ambi/idmagic/idmagic/authentication/signin/ports"
	totpports "github.com/ambi/idmagic/idmagic/authentication/totp/ports"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	notificationports "github.com/ambi/idmagic/idmagic/shared/notification/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	postgres "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	policyports "github.com/ambi/idmagic/idmagic/signinpolicy/ports"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

// SessionManager は対話のログインセッションを管理する。組み立て地点が起動の後半で発行先と使用量を結ぶ。
type SessionManager = sessionusecases.SessionManager

// PasswordHistoryWriterInTx は呼び出し側の Tx へパスワードの履歴を追加する操作を返す。
func PasswordHistoryWriterInTx(tx pgx.Tx) userports.PasswordHistoryWriter {
	return passwordpostgres.PasswordHistoryWriterInTx(tx)
}

// RecordLogoutInTx はログアウトの失効と同時に確定する作用である。失敗しても失効を妨げない。
type RecordLogoutInTx = sessionpostgres.RecordLogoutInTx

// WithLogoutRecord は、ログアウトの失効と record の書き込みを同じ Tx で確定する。WithAccessRevocation の後に呼ぶ。
func (m Module) WithLogoutRecord(record RecordLogoutInTx) Module {
	sessions, ok := m.SessionStore.(*sessionpostgres.SessionRepository)
	if !ok || record == nil {
		panic("authentication: the logout record requires PostgreSQL sessions and a transactional writer")
	}
	m.logoutRevoker = sessionpostgres.LogoutRevoker{Sessions: sessions, Record: record}
	return m
}

// AccessRevocation は、アクセスを止める変更と同じ Tx で確定する、ほかのモジュールの失効である。
type AccessRevocation struct {
	// SessionTokens は、ログインセッションで発行したトークンを失効させる。
	SessionTokens sessionpostgres.RevokeSessionTokensInTx
	// PasswordChanged は、パスワードを変えた User の、変更より前に発行したトークンを失効させる。
	PasswordChanged passwordpostgres.RevokeUserAccessInTx
}

// WithAccessRevocation は、アクセスを止める変更に d の失効を参加させる。
func (m Module) WithAccessRevocation(d AccessRevocation) Module {
	storedSessions, sessionsOK := m.SessionStore.(*sessionpostgres.SessionRepository)
	storedChanges, changesOK := m.PasswordChanges.(*passwordpostgres.PasswordChangeStore)
	resets, resetsOK := m.PasswordResetTokenStore.(*passwordpostgres.PasswordResetTokenStore)
	if !sessionsOK || !changesOK || !resetsOK || d.SessionTokens == nil || d.PasswordChanged == nil {
		panic("authentication: access revocation requires PostgreSQL stores and transactional revokers")
	}
	sessions, changes := *storedSessions, *storedChanges
	sessions.RevokeTokensInTx = d.SessionTokens
	changes.RevokeInTx = d.PasswordChanged
	m.SessionStore, m.PasswordChanges = &sessions, &changes
	m.PasswordResetTokenStore = resets.WithAccessRevocation(d.PasswordChanged)
	return m
}

// AuthEventBucketStore は認証イベントの集計の保存先である。
type AuthEventBucketStore = authnports.AuthEventBucketStore

// FederatedClaims は、外部の IdP の主張を正規化したものである。
type FederatedClaims = federationdomain.NormalizedClaims

// NewPostgresModule は Authentication が所有する保存先を PostgreSQL で作る。cipher は MFA と外部 IdP の
// 秘密情報を暗号化し、usersInTx は資格情報の変更と同じトランザクションで User を保存する。
func NewPostgresModule(pool postgres.DB, cipher totpports.SecretCipher, usersInTx func(pgx.Tx) userports.UserWriter) Module {
	factors := &totppostgres.MfaFactorRepository{Pool: pool, Cipher: cipher}
	return Module{
		FederationConnectionRepo: &federationpostgres.ConnectionRepository{Pool: pool, Cipher: cipher},
		FederationIdentityRepo:   &federationpostgres.IdentityRepository{Pool: pool},
		LinkInTransaction: func(ctx context.Context, run func(pgx.Tx, federationports.IdentityRepository) error) error {
			_, err := postgres.InTransaction(ctx, pool, func(tx pgx.Tx) (struct{}, error) {
				return struct{}{}, run(tx, &federationpostgres.IdentityRepository{Pool: postgres.BindTransaction(tx)})
			})
			return err
		},
		FederationAttemptStore:   &federationpostgres.AttemptStore{Pool: pool},
		FederationReplayStore:    &federationpostgres.ReplayStore{Pool: pool},
		FederationSecretResolver: federationsecrets.Resolver{},
		MfaFactorRepo:            factors,
		FactorChanges:            &mfapostgres.FactorChangeStore{Pool: pool, Factors: factors, UsersInTx: usersInTx},
		MfaEnrollmentBypassRepo:  &mfapostgres.MfaEnrollmentBypassRepository{Pool: pool},
		PasswordHistoryRepo:      &passwordpostgres.PasswordHistoryRepository{Pool: pool},
		PasswordChanges:          &passwordpostgres.PasswordChangeStore{Pool: pool, UsersInTx: usersInTx},
		PasswordResetTokenStore:  passwordpostgres.NewPasswordResetTokenStore(pool, usersInTx),
		SessionStore:             &sessionpostgres.SessionRepository{Pool: pool},
		WebAuthnCredentialRepo:   &webauthnpostgres.WebAuthnCredentialRepository{Pool: pool},
		WebAuthnSessionStore:     &webauthnpostgres.WebAuthnSessionStore{Pool: pool},
		RecoveryCodeRepo:         &recoverypostgres.RecoveryCodeRepository{Pool: pool},
		TrustedDeviceRepo:        &trusteddevicepostgres.TrustedDeviceRepository{Pool: pool},

		NotificationPreferenceRepo: &securitynotificationpostgres.PreferenceRepository{Pool: pool},
		KnownSignInDeviceRepo:      &securitynotificationpostgres.KnownDeviceRepository{Pool: pool},
		SignInRiskRepo:             &signinriskpostgres.Repository{Pool: pool},
		UserRiskRepo:               &userriskpostgres.Repository{Pool: pool},
		NewLoginAttemptThrottle: func(configs sessionports.LoginThrottleConfigs) sessionports.LoginAttemptThrottle {
			return &sessionpostgres.LoginAttemptThrottle{Pool: pool, Configs: configs}
		},
		AuthEventBucketStore: &authnpostgres.AuthEventBucketStore{Pool: pool},
	}
}

// FieldMigrator は、暗号化した列を有効な鍵のバージョンへ再暗号化する。DataKeys の移行器と同じ操作を持つ。
type FieldMigrator interface {
	ReencryptBatch(ctx context.Context, tenantID string, activeVersion, batchSize int, excludedVersions []int32) (migrated int, err error)
	PendingCount(ctx context.Context, tenantID string, activeVersion int) (int, error)
}

// RegisterFieldMigrators は、PostgreSQL の保存先が暗号化する MFA の秘密と外部 IdP の秘密の移行器を
// 名前とともに register へ渡す。
func (m Module) RegisterFieldMigrators(register func(name string, migrator FieldMigrator)) {
	if factors, ok := m.MfaFactorRepo.(*totppostgres.MfaFactorRepository); ok {
		register(totppostgres.MfaFactorMigratorName, &totppostgres.MfaFactorReencryptor{Repo: factors})
	}
	if connections, ok := m.FederationConnectionRepo.(*federationpostgres.ConnectionRepository); ok {
		register(federationpostgres.IdentityProviderSecretMigratorName, &federationpostgres.ConnectionSecretReencryptor{
			Repo: connections, EnvResolver: federationsecrets.Resolver{},
		})
	}
}

// WebAuthnRelyingParty は構築済みの WebAuthn の Relying Party である。組み立て地点は
// NewWebAuthn で作って Module.WebAuthnRP へ渡すだけで、WebAuthn ライブラリの型には触れない。
type WebAuthnRelyingParty = webauthnusecases.RelyingParty

// NewWebAuthn は WebAuthn の Relying Party を設定から作る。
func NewWebAuthn(rpID, rpDisplayName string, rpOrigins []string) (*WebAuthnRelyingParty, error) {
	return webauthnusecases.NewRelyingParty(webauthnusecases.WebAuthnConfig{
		RPID: rpID, RPDisplayName: rpDisplayName, RPOrigins: rpOrigins,
	})
}

// NewSessionManager は、この Module のセッションの保存先でログインセッションを管理する SessionManager を作る。
func (m Module) NewSessionManager() *SessionManager {
	return sessionusecases.NewSessionManager(m.SessionStore)
}

// SessionAuthentications は、管理 API と account API の認証がログインセッションを読む先を返す。
func (m Module) SessionAuthentications() support.SessionAuthenticator {
	return authhttpdeps.SessionAuthentications{Resolver: m.AuthnResolver, Sessions: m.SessionManager}
}

// SecurityNotificationDeps は、アカウントのセキュリティ通知がほかのモジュールと共通基盤から受け取る依存である。
type SecurityNotificationDeps struct {
	UserRepo            userports.UserRepository
	Notifier            notificationports.Notifier
	TenantSource        notificationports.TenantNotificationSource
	SaltStore           auditports.TenantSaltStore
	IssuerResolver      func(ctx context.Context, tenantID string) string
	SystemDefaultLocale string
	Emit                func(spec.DomainEvent)
}

// DispatchSecurityNotification は、イベント 1 件に対応するアカウントのセキュリティ通知を送る。
// カタログに載らないイベント種別では何もしない。
func (m Module) DispatchSecurityNotification(ctx context.Context, d SecurityNotificationDeps, event spec.DomainEvent) error {
	return securitynotificationusecases.Dispatch(ctx, securitynotificationusecases.DispatchDeps{
		UserRepo:            d.UserRepo,
		Preferences:         m.NotificationPreferenceRepo,
		KnownDevices:        m.KnownSignInDeviceRepo,
		Notifier:            d.Notifier,
		TenantSource:        d.TenantSource,
		SaltStore:           d.SaltStore,
		IssuerResolver:      d.IssuerResolver,
		SystemDefaultLocale: d.SystemDefaultLocale,
		Emit:                d.Emit,
	}, event)
}

// RunRetentionSweep は、認証イベントの集計、期限切れのログインセッション、使われなくなった
// 既知の端末を保持期間に従って削除する。期限切れの削除を持つ保存先が一つもなければ ran を false にする。
// 監査の記録は Audit の掃引が消す。
func (m Module) RunRetentionSweep(
	ctx context.Context, now time.Time,
) (result authusecases.RetentionSweepResult, ran bool, err error) {
	buckets, _ := m.AuthEventBucketStore.(authusecases.AuthEventBucketPurger)
	sessions, _ := m.SessionStore.(authusecases.SessionPurger)
	knownDevices, _ := m.KnownSignInDeviceRepo.(authusecases.KnownDevicePurger)
	familiar, _ := m.SignInRiskRepo.(authusecases.KnownDevicePurger)
	riskySignIns, _ := m.SignInRiskRepo.(authusecases.RiskySignInPurger)
	stores := authusecases.RetentionStores{
		Buckets: buckets, Sessions: sessions, KnownDevices: knownDevices, FamiliarProperties: familiar,
		RiskySignIns: riskySignIns,
	}
	if stores.Empty() {
		return result, false, nil
	}
	result, err = authusecases.RunRetentionSweep(ctx, stores, authusecases.DefaultRetentionPolicy(), now)
	return result, true, err
}

// RouteDeps は Authentication の経路が共通基盤とほかのモジュールから受け取る依存である。
type RouteDeps struct {
	support.Deps
	*support.Authenticator
	AuditEventRepo          auditports.AuditEventRepository
	UserRepo                userports.UserRepository
	PasswordDelegation      passwordports.PasswordDelegation
	TenantRepo              tenantports.TenantRepository
	EmailSender             notificationports.EmailSender
	Notifier                notificationports.Notifier
	TenantSaltStore         auditports.TenantSaltStore
	DefaultSignInPolicyRepo policyports.DefaultSignInPolicyRepository
	// RevokeUserAccess は、管理者が User のアクセスを止める操作で、発行済みのトークンを先に失効させる。
	RevokeUserAccess RevokeUserAccess
}

// RevokeUserAccess は、User の発行済みのトークンを失効させる操作である。
type RevokeUserAccess = sessionports.RevokeUserAccess

// UserAccessEnd は、管理者が User のアクセスを止めた操作である。
type UserAccessEnd = sessionports.UserAccessEnd

// RegisterRoutes は、対話のログイン、アカウントの資格情報、MFA、セッションの経路を登録する。
// 対話のログインは認証を終えたら認可要求を続けるので、authorizations を必須とする。
func (m Module) RegisterRoutes(
	g *echo.Group, d RouteDeps, authorizations signinports.PendingAuthorizations,
) {
	authhttp.RegisterRoutes(g, m.httpDeps(d), authorizations)
}

// SignInSteps は、既存のセッションに追加の認証を求める操作を返す。OAuth2 の認可が使う。
func (m Module) SignInSteps(d RouteDeps) signinhttp.Steps {
	return signinhttp.Steps{Deps: signinhttp.Deps{Deps: m.httpDeps(d)}}
}

// PasswordAuthentication は、対話のログインと同じ試行の制限、照合、失敗の記録と監査で、
// セッションを作らずにパスワード認証する操作を返す。WS-Trust の能動的な STS が使う。
func (m Module) PasswordAuthentication(d RouteDeps) signinports.PasswordAuthenticator {
	return m.httpDeps(d).PasswordAuthentication()
}

// FederatedUserProvisioner は、外部の IdP で初めてログインした利用者を IdManagement の User として作る。
// commit は、渡した Tx で create が作る User と、外部の subject との関連付けを一つに確定する。
type FederatedUserProvisioner func(
	ctx context.Context, claims FederatedClaims, now time.Time,
	commit func(create func(pgx.Tx) (*userdomain.User, error)) error,
) (*userdomain.User, error)

// FederatedLink は、外部の IdP の subject と User の関連付けである。
type FederatedLink = federationdomain.FederatedIdentity

// ProvisionFederatedUser は、provision が作る User と、その User への link を一つに確定する操作を返す。
func (m Module) ProvisionFederatedUser(provision FederatedUserProvisioner) func(context.Context, FederatedClaims, FederatedLink, time.Time) (*userdomain.User, error) {
	return func(ctx context.Context, claims FederatedClaims, link FederatedLink, now time.Time) (*userdomain.User, error) {
		return provision(ctx, claims, now, func(create func(pgx.Tx) (*userdomain.User, error)) error {
			return m.LinkInTransaction(ctx, func(tx pgx.Tx, links federationports.IdentityRepository) error {
				user, err := create(tx)
				if err != nil {
					return err
				}
				link.LocalUserID = user.ID
				return links.Create(ctx, &link)
			})
		})
	}
}

// RegisterFederationRoutes は外部の IdP によるログインの経路を登録する。
func (m Module) RegisterFederationRoutes(
	g *echo.Group, d RouteDeps, provisionUser FederatedUserProvisioner,
) {
	oidcClient := oidcprotocol.Client{SecretResolver: m.FederationSecretResolver}
	broker := federationusecases.BrokerDeps{
		Connections: m.FederationConnectionRepo,
		Identities:  m.FederationIdentityRepo,
		Attempts:    m.FederationAttemptStore,
		Users:       d.UserRepo,
		Sessions:    m.SessionManager,
		Drivers: map[federationdomain.Protocol]federationusecases.ProtocolDriver{
			federationdomain.ProtocolOIDC: federationhttp.OIDCDriver{Client: oidcClient},
			federationdomain.ProtocolSAML: federationhttp.SAMLDriver{Replay: m.FederationReplayStore},
		},
		ProvisionUser: m.ProvisionFederatedUser(provisionUser),
		Emit:          d.Emit,
	}
	federationhttp.RegisterRoutes(g, federationhttp.Deps{Broker: broker, Auth: m.httpDeps(d), OIDC: &oidcClient})
}

func (m Module) httpDeps(d RouteDeps) authhttp.Deps {
	if m.negotiateService != nil && (m.SessionManager == nil || d.Emit == nil) {
		panic("authentication: Negotiate requires sessions and event emission")
	}
	return authhttp.Deps{
		NegotiateService:        m.negotiateService,
		NegotiateAttemptSecret:  m.negotiateAttemptSecret,
		AutomaticNegotiate:      m.automaticNegotiate,
		Deps:                    d.Deps,
		Authenticator:           d.Authenticator,
		SessionManager:          m.SessionManager,
		AuditEventRepo:          d.AuditEventRepo,
		UserRepo:                d.UserRepo,
		PasswordDelegation:      d.PasswordDelegation,
		PasswordHasher:          m.PasswordHasher,
		PasswordHistoryRepo:     m.PasswordHistoryRepo,
		PasswordChanges:         m.PasswordChanges,
		RevokeUserAccess:        d.RevokeUserAccess,
		MfaFactorRepo:           m.MfaFactorRepo,
		FactorChanges:           m.FactorChanges,
		MfaEnrollmentBypassRepo: m.MfaEnrollmentBypassRepo,
		AuthEventBucketStore:    m.AuthEventBucketStore,
		TenantRepo:              d.TenantRepo,
		PasswordResetTokenStore: m.PasswordResetTokenStore,
		EmailSender:             d.EmailSender,
		Notifier:                d.Notifier,
		BreachedPasswordChecker: m.BreachedPasswordChecker,
		WebAuthnRP:              m.WebAuthnRP,
		WebAuthnCredentialRepo:  m.WebAuthnCredentialRepo,
		WebAuthnSessionStore:    m.WebAuthnSessionStore,
		RecoveryCodeRepo:        m.RecoveryCodeRepo,
		TrustedDeviceRepo:       m.TrustedDeviceRepo,
		LoginAttemptThrottle:    m.LoginAttemptThrottle,

		SignInRiskRepo:       m.SignInRiskRepo,
		IPIntelligence:       m.IPIntelligence,
		UserRiskRepo:         m.UserRiskRepo,
		SentinelPasswordHash: m.SentinelPasswordHash,
		TenantSaltStore:      d.TenantSaltStore,

		NotificationPreferenceRepo: m.NotificationPreferenceRepo,
		DefaultSignInPolicyRepo:    d.DefaultSignInPolicyRepo,
		Now:                        m.Now,
	}
}

// SessionCookie はログインセッションの Cookie の名前である。
const SessionCookie = sessionusecases.SessionCookie

// DemoHeaderResolver は、X-Demo-Sub ヘッダーから認証文脈を作る解決器である。IdMagic の外の結合テストが
// ログインを経ずに主体を与えるときに使う。
type DemoHeaderResolver = authusecases.DemoHeaderResolver

// GenerateTOTP は、Base32 の秘密と時刻から TOTP のコードを計算する。結合テストが MFA の入力を作るときに使う。
func GenerateTOTP(secretBase32 string, unixSeconds int64) (string, error) {
	return totpusecases.GenerateTOTP(secretBase32, unixSeconds)
}

// IDJAGIssuer は ID-JAG の発行者として信頼できる接続の見方である。
type IDJAGIssuer struct {
	ProviderID string
	JWKSURI    string
}

// FindIDJAGIssuer は有効な OIDC の接続のうち issuer と一致するものを返す。一致がないか、
// 複数あって決められなければ nil を返す。
func (m Module) FindIDJAGIssuer(ctx context.Context, tenantID, issuer string) (*IDJAGIssuer, error) {
	if m.FederationConnectionRepo == nil {
		return nil, nil //nolint:nilnil // 接続を持たない構成では何も信頼しない。
	}
	connections, err := m.FederationConnectionRepo.List(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	var found *IDJAGIssuer
	for _, connection := range connections {
		if !connection.Active() || connection.Protocol != federationdomain.ProtocolOIDC || connection.Issuer != issuer {
			continue
		}
		if found != nil {
			return nil, nil //nolint:nilnil // 曖昧な発行者は信頼しない。
		}
		found = &IDJAGIssuer{ProviderID: connection.ID, JWKSURI: connection.JWKSURI}
	}
	return found, nil
}

// FederationProviderExists は接続がテナントにあるかを返す。
func (m Module) FederationProviderExists(ctx context.Context, tenantID, providerID string) (bool, error) {
	if m.FederationConnectionRepo == nil {
		return false, nil
	}
	connection, err := m.FederationConnectionRepo.Find(ctx, tenantID, providerID)
	if err != nil {
		return false, err
	}
	return connection != nil, nil
}

// FederatedLocalUserID は外部の主体に連携した利用者を返す。連携がなければ空を返す。
func (m Module) FederatedLocalUserID(ctx context.Context, tenantID, providerID, externalSubject string) (string, error) {
	if m.FederationIdentityRepo == nil {
		return "", nil
	}
	identity, err := m.FederationIdentityRepo.FindBySubject(ctx, tenantID, providerID, externalSubject)
	if err != nil {
		return "", err
	}
	if identity == nil {
		return "", nil
	}
	return identity.LocalUserID, nil
}
