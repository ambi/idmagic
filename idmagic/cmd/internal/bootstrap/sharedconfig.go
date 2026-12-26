package bootstrap

import (
	"strings"
	"time"

	auditdomain "github.com/ambi/idmagic/idmagic/audit/domain"

	emailSMTP "github.com/ambi/idmagic/idmagic/shared/notification/email_smtp"
	"github.com/ambi/idmagic/idmagic/shared/notification/template"
	"github.com/ambi/idmagic/idmagic/shared/resilience"
	"github.com/ambi/idmagic/idmagic/shared/security/envelope_openbao"
	postgres "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
)

// SharedConfig is the startup configuration read by both the API and worker
// processes (everything reachable from Assemble/AssembleNotification), so a
// typo in a key they share is caught the same way regardless of which
// process starts first. It is parsed once via LoadSharedConfig and passed
// down instead of each adapter re-reading env.
type SharedConfig struct {
	AuditExportPolicy auditdomain.ExportPolicy
	// Issuer は API がトークンを、worker が失効を伝える SET を発行するときの公開 URL である。
	Issuer           string
	TenantBaseDomain string

	Persistence   string
	Observability string
	Features      FeatureResolution

	AuthZEN    string
	AuthZENURL string

	WebAuthnRPID          string
	WebAuthnRPOrigins     []string
	WebAuthnRPDisplayName string

	DatabaseURL Secret
	DB          postgres.DBConfig
	DBBreaker   resilience.Settings

	KeyProvider       string
	VaultAddr         string
	VaultToken        Secret
	VaultTransitMount string
	VaultKeyPrefix    string

	DataKeyProvider      string
	DataMasterKeysetFile string
	OpenBaoAddr          string
	OpenBaoToken         Secret
	OpenBaoTransitMount  string
	OpenBaoDataKeyPrefix string

	EmailSender string
	SMTPHost    string
	SMTPFrom    string
	SMTPTLSMode emailSMTP.SMTPTLSMode
	SMTPPort    int
	SMTPUser    string
	SMTPPass    Secret
	SMTPHelo    string
	SMTPTimeout time.Duration

	DefaultLocale string

	BreachedPasswordChecker string
}

// LoadSharedConfig parses every SharedConfig field from l and records every
// missing-required-value, malformed-value, and conflicting-combination
// problem on l instead of stopping at the first one, so a caller that
// checks l.Err() once after every Load*Config call sees the full set
// (REQ-SYSTEM-016). It performs no I/O: adapters are constructed from the
// returned struct only after the caller has confirmed l.Err() == nil.
func LoadSharedConfig(l *ConfigLoader) SharedConfig {
	var cfg SharedConfig
	values := loadDeclaredShared(l)
	cfg.AuditExportPolicy = auditdomain.ExportPolicy{
		MaxEvents: values.AUDIT_EXPORT_MAX_EVENTS,
		MaxBytes:  int64(values.AUDIT_EXPORT_MAX_BYTES),
		TTL:       values.AUDIT_EXPORT_TTL,
	}

	cfg.Issuer = values.ISSUER
	cfg.TenantBaseDomain = values.TENANT_BASE_DOMAIN
	cfg.Persistence = values.PERSISTENCE
	cfg.Observability = values.OBSERVABILITY
	cfg.Features = LoadFeatureConfig(l, ProductFeatureRegistry())

	cfg.AuthZEN = values.AUTHZEN
	cfg.AuthZENURL = values.AUTHZEN_URL

	cfg.WebAuthnRPID = values.WEBAUTHN_RP_ID
	cfg.WebAuthnRPOrigins = values.WEBAUTHN_RP_ORIGINS
	cfg.WebAuthnRPDisplayName = values.WEBAUTHN_RP_DISPLAY_NAME

	cfg.DatabaseURL = values.DATABASE_URL
	cfg.DB = postgres.DBConfig{
		MaxConns:        values.DB_MAX_CONNS,
		MinConns:        values.DB_MIN_CONNS,
		MaxConnIdleTime: values.DB_MAX_CONN_IDLE_TIME,
		MaxConnLifetime: values.DB_MAX_CONN_LIFETIME,
		ConnectTimeout:  values.DB_CONNECT_TIMEOUT,
		QueryTimeout:    values.DB_QUERY_TIMEOUT,
	}
	cfg.DBBreaker = resilience.Settings{
		Name:             "postgres",
		FailureThreshold: values.DB_BREAKER_FAILURE_THRESHOLD,
		Cooldown:         values.DB_BREAKER_COOLDOWN,
		MinRequests:      values.DB_BREAKER_MIN_REQUESTS,
	}

	// 鍵素材が永続化されるのは PERSISTENCE=postgres のときだけであり、そこでは
	// local が秘密 JWK を signing_keys.private_jwk に平文で残す。保管先の選択を
	// 既定に委ねさせず、運用者に書かせる (REQ-SIGNINGKEYS-012)。
	cfg.KeyProvider = values.KEY_PROVIDER
	cfg.VaultAddr = values.VAULT_ADDR
	cfg.VaultToken = values.VAULT_TOKEN
	cfg.VaultTransitMount = values.VAULT_TRANSIT_MOUNT
	cfg.VaultKeyPrefix = values.VAULT_KEY_PREFIX

	// マスター鍵は永続化の方式によらず常にプロセスの外から受け取る。プロセスの
	// 中で生成した鍵では、ほかのプロセスも再起動後のプロセスも DEK を開けない
	// (REQ-DATAKEYS-011)。
	cfg.DataKeyProvider = values.DATA_KEY_PROVIDER
	cfg.DataMasterKeysetFile = values.DATA_MASTER_KEYSET_FILE
	cfg.OpenBaoAddr = values.OPENBAO_ADDR
	cfg.OpenBaoToken = values.OPENBAO_TOKEN
	cfg.OpenBaoTransitMount = values.OPENBAO_TRANSIT_MOUNT
	cfg.OpenBaoDataKeyPrefix = values.OPENBAO_DATA_KEY_PREFIX
	if cfg.DataKeyProvider == "openbao" {
		validateDeclaredOpenbaoKeyPrefix(l, "OPENBAO_DATA_KEY_PREFIX", cfg.OpenBaoDataKeyPrefix)
	}

	cfg.EmailSender = values.EMAIL_SENDER
	cfg.SMTPHost = values.SMTP_HOST
	cfg.SMTPFrom = values.SMTP_FROM
	cfg.SMTPTLSMode = emailSMTP.SMTPTLSMode(values.SMTP_TLS)
	cfg.SMTPPort = smtpPort(values.SMTP_PORT, cfg.SMTPTLSMode)
	cfg.SMTPUser = values.SMTP_USERNAME
	cfg.SMTPPass = values.SMTP_PASSWORD
	cfg.SMTPHelo = values.SMTP_HELO
	cfg.SMTPTimeout = time.Duration(values.SMTP_TIMEOUT_SECONDS) * time.Second
	cfg.DefaultLocale = values.DEFAULT_LOCALE
	validateDeclaredLocale(l, "DEFAULT_LOCALE", cfg.DefaultLocale)
	cfg.BreachedPasswordChecker = values.BREACHED_PASSWORD_CHECKER
	return cfg
}

func smtpPort(port int, mode emailSMTP.SMTPTLSMode) int {
	if port != 0 {
		return port
	}
	switch mode {
	case emailSMTP.SMTPTLSSTARTTLS:
		return 587
	case emailSMTP.SMTPTLSImplicit:
		return 465
	case emailSMTP.SMTPTLSNone:
		return 25
	default:
		return 0
	}
}

func validateDeclaredOpenbaoKeyPrefix(l *ConfigLoader, key, value string) {
	l.Require(key, envelope_openbao.ValidKeyNamePrefix(value),
		"must start with a letter, digit or '_' and contain only letters, digits, '_', '-', '.' and '@' to form a Transit key name")
}

func validateDeclaredLocale(l *ConfigLoader, key, value string) {
	if value != "" && !template.LocaleSupported(value) {
		l.fail(key, "must be one of "+strings.Join(template.SupportedLocales(), ", "))
	}
}
