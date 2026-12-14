package bootstrap

import (
	"net/netip"
	"time"

	httpsupport "github.com/ambi/idmagic/backend/shared/http/support_http"
	wsfedports "github.com/ambi/idmagic/backend/wsfederation/ports"
)

type declaredSharedValues struct {
	AUDIT_EXPORT_MAX_EVENTS      int
	AUDIT_EXPORT_MAX_BYTES       int
	AUDIT_EXPORT_TTL             time.Duration
	ISSUER                       string
	PERSISTENCE                  string
	OBSERVABILITY                string
	AUTHZEN                      string
	AUTHZEN_URL                  string
	WEBAUTHN_RP_ID               string
	WEBAUTHN_RP_ORIGINS          []string
	WEBAUTHN_RP_DISPLAY_NAME     string
	DATABASE_URL                 Secret
	DB_MAX_CONNS                 int32
	DB_MIN_CONNS                 int32
	DB_MAX_CONN_IDLE_TIME        time.Duration
	DB_MAX_CONN_LIFETIME         time.Duration
	DB_CONNECT_TIMEOUT           time.Duration
	DB_QUERY_TIMEOUT             time.Duration
	DB_BREAKER_FAILURE_THRESHOLD float64
	DB_BREAKER_COOLDOWN          time.Duration
	DB_BREAKER_MIN_REQUESTS      uint32
	KEY_PROVIDER                 string
	VAULT_ADDR                   string
	VAULT_TOKEN                  Secret
	VAULT_TRANSIT_MOUNT          string
	VAULT_KEY_PREFIX             string
	DATA_KEY_PROVIDER            string
	DATA_MASTER_KEYSET_FILE      string
	OPENBAO_ADDR                 string
	OPENBAO_TOKEN                Secret
	OPENBAO_TRANSIT_MOUNT        string
	OPENBAO_DATA_KEY_PREFIX      string
	EMAIL_SENDER                 string
	SMTP_HOST                    string
	SMTP_FROM                    string
	SMTP_TLS                     string
	SMTP_PORT                    int
	SMTP_USERNAME                string
	SMTP_PASSWORD                Secret
	SMTP_HELO                    string
	SMTP_TIMEOUT_SECONDS         int
	DEFAULT_LOCALE               string
	BREACHED_PASSWORD_CHECKER    string
}

func loadDeclaredShared(l *ConfigLoader) declaredSharedValues {
	var values declaredSharedValues
	values.AUDIT_EXPORT_MAX_EVENTS = l.PositiveInt("AUDIT_EXPORT_MAX_EVENTS", 1000000)
	values.AUDIT_EXPORT_MAX_BYTES = l.PositiveInt("AUDIT_EXPORT_MAX_BYTES", 268435456)
	values.AUDIT_EXPORT_TTL = l.PositiveDuration("AUDIT_EXPORT_TTL", 86400*time.Second)
	values.ISSUER = l.URL("ISSUER", "http://localhost:8080")
	values.PERSISTENCE = l.Enum("PERSISTENCE", "memory", "memory", "postgres")
	values.OBSERVABILITY = l.EnumFold("OBSERVABILITY", "noop", "noop", "otel")
	values.AUTHZEN = l.Enum("AUTHZEN", "local", "local", "remote")
	values.AUTHZEN_URL = l.URL("AUTHZEN_URL", "")
	values.WEBAUTHN_RP_ID = l.String("WEBAUTHN_RP_ID", "")
	values.WEBAUTHN_RP_ORIGINS = l.StringList("WEBAUTHN_RP_ORIGINS", nil)
	values.WEBAUTHN_RP_DISPLAY_NAME = l.String("WEBAUTHN_RP_DISPLAY_NAME", "idmagic")
	values.DATABASE_URL = l.Secret("DATABASE_URL")
	values.DB_MAX_CONNS = l.NonNegativeInt32("DB_MAX_CONNS", 20)
	values.DB_MIN_CONNS = l.NonNegativeInt32("DB_MIN_CONNS", 2)
	values.DB_MAX_CONN_IDLE_TIME = l.PositiveDuration("DB_MAX_CONN_IDLE_TIME", 30*time.Second)
	values.DB_MAX_CONN_LIFETIME = l.PositiveDuration("DB_MAX_CONN_LIFETIME", 3600*time.Second)
	values.DB_CONNECT_TIMEOUT = l.PositiveDuration("DB_CONNECT_TIMEOUT", 5*time.Second)
	values.DB_QUERY_TIMEOUT = l.PositiveDuration("DB_QUERY_TIMEOUT", 5*time.Second)
	values.DB_BREAKER_FAILURE_THRESHOLD = l.FloatRange("DB_BREAKER_FAILURE_THRESHOLD", 0.5, 0, 1)
	values.DB_BREAKER_COOLDOWN = l.PositiveDuration("DB_BREAKER_COOLDOWN", 30*time.Second)
	values.DB_BREAKER_MIN_REQUESTS = l.NonNegativeUint32("DB_BREAKER_MIN_REQUESTS", 10)
	values.KEY_PROVIDER = l.OptionalEnumFold("KEY_PROVIDER", "local", "vault")
	values.VAULT_ADDR = l.String("VAULT_ADDR", "")
	values.VAULT_TOKEN = l.Secret("VAULT_TOKEN")
	values.VAULT_TRANSIT_MOUNT = l.String("VAULT_TRANSIT_MOUNT", "")
	values.VAULT_KEY_PREFIX = l.String("VAULT_KEY_PREFIX", "")
	values.DATA_KEY_PROVIDER = l.RequiredEnumFold("DATA_KEY_PROVIDER", "static", "openbao")
	values.DATA_MASTER_KEYSET_FILE = l.String("DATA_MASTER_KEYSET_FILE", "")
	values.OPENBAO_ADDR = l.String("OPENBAO_ADDR", "")
	values.OPENBAO_TOKEN = l.Secret("OPENBAO_TOKEN")
	values.OPENBAO_TRANSIT_MOUNT = l.String("OPENBAO_TRANSIT_MOUNT", "")
	values.OPENBAO_DATA_KEY_PREFIX = l.String("OPENBAO_DATA_KEY_PREFIX", "idmagic-datakeys")
	values.EMAIL_SENDER = l.Enum("EMAIL_SENDER", "console", "console", "smtp")
	values.SMTP_HOST = l.String("SMTP_HOST", "")
	values.SMTP_FROM = l.String("SMTP_FROM", "")
	values.SMTP_TLS = l.Enum("SMTP_TLS", "starttls", "starttls", "implicit", "none")
	values.SMTP_PORT = l.NonNegativeInt("SMTP_PORT", 0)
	values.SMTP_USERNAME = l.String("SMTP_USERNAME", "")
	values.SMTP_PASSWORD = l.Secret("SMTP_PASSWORD")
	values.SMTP_HELO = l.String("SMTP_HELO", "")
	values.SMTP_TIMEOUT_SECONDS = l.PositiveInt("SMTP_TIMEOUT_SECONDS", 10)
	values.DEFAULT_LOCALE = l.String("DEFAULT_LOCALE", "en")
	values.BREACHED_PASSWORD_CHECKER = l.Enum("BREACHED_PASSWORD_CHECKER", "noop", "noop", "hibp")
	l.RequiredWhen("AUTHZEN_URL", "AUTHZEN=remote")
	if values.AUTHZEN == "remote" {
		l.Require("AUTHZEN_URL", values.AUTHZEN_URL != "", "is required when AUTHZEN=remote")
	}
	l.RequiredWhen("WEBAUTHN_RP_ORIGINS", "WEBAUTHN_RP_ID != \"\"")
	if values.WEBAUTHN_RP_ID != "" {
		l.Require("WEBAUTHN_RP_ORIGINS", len(values.WEBAUTHN_RP_ORIGINS) > 0, "is required when WEBAUTHN_RP_ID != \"\"")
	}
	l.RequiredWhen("DATABASE_URL", "PERSISTENCE=postgres")
	if values.PERSISTENCE == "postgres" {
		l.Require("DATABASE_URL", !values.DATABASE_URL.Empty(), "is required when PERSISTENCE=postgres")
	}
	l.RequiredWhen("KEY_PROVIDER", "PERSISTENCE=postgres")
	if values.PERSISTENCE == "postgres" {
		l.Require("KEY_PROVIDER", values.KEY_PROVIDER != "", "is required when PERSISTENCE=postgres")
	}
	l.RequiredWhen("VAULT_ADDR", "KEY_PROVIDER=vault")
	if values.KEY_PROVIDER == "vault" {
		l.Require("VAULT_ADDR", values.VAULT_ADDR != "", "is required when KEY_PROVIDER=vault")
	}
	l.RequiredWhen("VAULT_TOKEN", "KEY_PROVIDER=vault")
	if values.KEY_PROVIDER == "vault" {
		l.Require("VAULT_TOKEN", !values.VAULT_TOKEN.Empty(), "is required when KEY_PROVIDER=vault")
	}
	l.RequiredWhen("DATA_MASTER_KEYSET_FILE", "DATA_KEY_PROVIDER=static")
	if values.DATA_KEY_PROVIDER == "static" {
		l.Require("DATA_MASTER_KEYSET_FILE", values.DATA_MASTER_KEYSET_FILE != "", "is required when DATA_KEY_PROVIDER=static")
	}
	l.RequiredWhen("OPENBAO_ADDR", "DATA_KEY_PROVIDER=openbao")
	if values.DATA_KEY_PROVIDER == "openbao" {
		l.Require("OPENBAO_ADDR", values.OPENBAO_ADDR != "", "is required when DATA_KEY_PROVIDER=openbao")
	}
	l.RequiredWhen("OPENBAO_TOKEN", "DATA_KEY_PROVIDER=openbao")
	if values.DATA_KEY_PROVIDER == "openbao" {
		l.Require("OPENBAO_TOKEN", !values.OPENBAO_TOKEN.Empty(), "is required when DATA_KEY_PROVIDER=openbao")
	}
	if values.DATA_KEY_PROVIDER == "openbao" {
		validateDeclaredOpenbaoKeyPrefix(l, "OPENBAO_DATA_KEY_PREFIX", values.OPENBAO_DATA_KEY_PREFIX)
	}
	l.RequiredWhen("SMTP_HOST", "EMAIL_SENDER=smtp")
	if values.EMAIL_SENDER == "smtp" {
		l.Require("SMTP_HOST", values.SMTP_HOST != "", "is required when EMAIL_SENDER=smtp")
	}
	l.RequiredWhen("SMTP_FROM", "EMAIL_SENDER=smtp")
	if values.EMAIL_SENDER == "smtp" {
		l.Require("SMTP_FROM", values.SMTP_FROM != "", "is required when EMAIL_SENDER=smtp")
	}
	if values.SMTP_PORT == 0 {
		switch values.SMTP_TLS {
		case "starttls":
			values.SMTP_PORT = 587
		case "implicit":
			values.SMTP_PORT = 465
		case "none":
			values.SMTP_PORT = 25
		}
	}
	validateDeclaredLocale(l, "DEFAULT_LOCALE", values.DEFAULT_LOCALE)
	return values
}

func declaredSharedFields() []ConfigField {
	return []ConfigField{
		{Key: "AUDIT_EXPORT_MAX_EVENTS", Type: "integer", Default: "1000000", Constraint: "> 0", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "AUDIT_EXPORT_MAX_BYTES", Type: "integer", Default: "268435456", Constraint: "> 0", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "AUDIT_EXPORT_TTL", Type: "duration", Default: "24h0m0s", Constraint: "> 0", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "ISSUER", Type: "url", Default: "http://localhost:8080", Constraint: "", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "PERSISTENCE", Type: "enum", Default: "memory", Constraint: "", Allowed: []string{"memory", "postgres"}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "OBSERVABILITY", Type: "enum", Default: "noop", Constraint: "", Allowed: []string{"noop", "otel"}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "AUTHZEN", Type: "enum", Default: "local", Constraint: "", Allowed: []string{"local", "remote"}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "AUTHZEN_URL", Type: "url", Default: "", Constraint: "", Allowed: []string{}, Required: false, RequiredWhen: "AUTHZEN=remote", Secret: false},
		{Key: "WEBAUTHN_RP_ID", Type: "string", Default: "", Constraint: "", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "WEBAUTHN_RP_ORIGINS", Type: "list", Default: "", Constraint: "", Allowed: []string{}, Required: false, RequiredWhen: "WEBAUTHN_RP_ID != \"\"", Secret: false},
		{Key: "WEBAUTHN_RP_DISPLAY_NAME", Type: "string", Default: "idmagic", Constraint: "", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "DATABASE_URL", Type: "secret", Default: "", Constraint: "", Allowed: []string{}, Required: false, RequiredWhen: "PERSISTENCE=postgres", Secret: true},
		{Key: "DB_MAX_CONNS", Type: "integer", Default: "20", Constraint: ">= 0", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "DB_MIN_CONNS", Type: "integer", Default: "2", Constraint: ">= 0", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "DB_MAX_CONN_IDLE_TIME", Type: "duration", Default: "30s", Constraint: "> 0", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "DB_MAX_CONN_LIFETIME", Type: "duration", Default: "1h0m0s", Constraint: "> 0", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "DB_CONNECT_TIMEOUT", Type: "duration", Default: "5s", Constraint: "> 0", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "DB_QUERY_TIMEOUT", Type: "duration", Default: "5s", Constraint: "> 0", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "DB_BREAKER_FAILURE_THRESHOLD", Type: "number", Default: "0.5", Constraint: "0..1", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "DB_BREAKER_COOLDOWN", Type: "duration", Default: "30s", Constraint: "> 0", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "DB_BREAKER_MIN_REQUESTS", Type: "integer", Default: "10", Constraint: ">= 0", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "KEY_PROVIDER", Type: "enum", Default: "", Constraint: "", Allowed: []string{"local", "vault"}, Required: false, RequiredWhen: "PERSISTENCE=postgres", Secret: false},
		{Key: "VAULT_ADDR", Type: "string", Default: "", Constraint: "", Allowed: []string{}, Required: false, RequiredWhen: "KEY_PROVIDER=vault", Secret: false},
		{Key: "VAULT_TOKEN", Type: "secret", Default: "", Constraint: "", Allowed: []string{}, Required: false, RequiredWhen: "KEY_PROVIDER=vault", Secret: true},
		{Key: "VAULT_TRANSIT_MOUNT", Type: "string", Default: "", Constraint: "", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "VAULT_KEY_PREFIX", Type: "string", Default: "", Constraint: "", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "DATA_KEY_PROVIDER", Type: "enum", Default: "", Constraint: "", Allowed: []string{"static", "openbao"}, Required: true, RequiredWhen: "", Secret: false},
		{Key: "DATA_MASTER_KEYSET_FILE", Type: "string", Default: "", Constraint: "", Allowed: []string{}, Required: false, RequiredWhen: "DATA_KEY_PROVIDER=static", Secret: false},
		{Key: "OPENBAO_ADDR", Type: "string", Default: "", Constraint: "", Allowed: []string{}, Required: false, RequiredWhen: "DATA_KEY_PROVIDER=openbao", Secret: false},
		{Key: "OPENBAO_TOKEN", Type: "secret", Default: "", Constraint: "", Allowed: []string{}, Required: false, RequiredWhen: "DATA_KEY_PROVIDER=openbao", Secret: true},
		{Key: "OPENBAO_TRANSIT_MOUNT", Type: "string", Default: "", Constraint: "", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "OPENBAO_DATA_KEY_PREFIX", Type: "string", Default: "idmagic-datakeys", Constraint: "", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "EMAIL_SENDER", Type: "enum", Default: "console", Constraint: "", Allowed: []string{"console", "smtp"}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "SMTP_HOST", Type: "string", Default: "", Constraint: "", Allowed: []string{}, Required: false, RequiredWhen: "EMAIL_SENDER=smtp", Secret: false},
		{Key: "SMTP_FROM", Type: "string", Default: "", Constraint: "", Allowed: []string{}, Required: false, RequiredWhen: "EMAIL_SENDER=smtp", Secret: false},
		{Key: "SMTP_TLS", Type: "enum", Default: "starttls", Constraint: "", Allowed: []string{"starttls", "implicit", "none"}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "SMTP_PORT", Type: "integer", Default: "0", Constraint: ">= 0", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "SMTP_USERNAME", Type: "string", Default: "", Constraint: "", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "SMTP_PASSWORD", Type: "secret", Default: "", Constraint: "", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: true},
		{Key: "SMTP_HELO", Type: "string", Default: "", Constraint: "", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "SMTP_TIMEOUT_SECONDS", Type: "integer", Default: "10", Constraint: "> 0", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "DEFAULT_LOCALE", Type: "string", Default: "en", Constraint: "", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "BREACHED_PASSWORD_CHECKER", Type: "enum", Default: "noop", Constraint: "", Allowed: []string{"noop", "hibp"}, Required: false, RequiredWhen: "", Secret: false},
	}
}

type declaredFeaturesValues struct {
	FEATURES_ENABLE  []string
	FEATURES_DISABLE []string
}

func loadDeclaredFeatures(l *ConfigLoader, registry []string) declaredFeaturesValues {
	var values declaredFeaturesValues
	values.FEATURES_ENABLE = l.EnumList("FEATURES_ENABLE", nil, registry...)
	values.FEATURES_DISABLE = l.EnumList("FEATURES_DISABLE", nil, registry...)
	return values
}

func declaredFeaturesFields(registry []string) []ConfigField {
	return []ConfigField{
		{Key: "FEATURES_ENABLE", Type: "enum list", Default: "", Constraint: "", Allowed: registry, Required: false, RequiredWhen: "", Secret: false},
		{Key: "FEATURES_DISABLE", Type: "enum list", Default: "", Constraint: "", Allowed: registry, Required: false, RequiredWhen: "", Secret: false},
	}
}

type declaredAPIValues struct {
	ADDR                                                 string
	OTEL_SERVICE_NAME                                    string
	LOG_LEVEL                                            string
	REQUEST_ID_TRUST_INBOUND                             bool
	TENANT_BASE_DOMAIN                                   string
	TRUSTED_PROXY_CIDRS                                  []netip.Prefix
	DRAIN_GRACE_PERIOD_SECONDS                           int
	PAGINATION_CURSOR_SECRET                             Secret
	NEGOTIATE_CONFIG_FILE                                string
	ENTRA_REALM_DISCOVERY                                string
	ENTRA_REALM_DISCOVERY_URL                            wsfedports.EntraRealmDiscovery
	RATE_LIMIT_RESOURCE_ACCESS_MAX_REQUESTS              int
	RATE_LIMIT_RESOURCE_ACCESS_WINDOW_SECONDS            int
	RATE_LIMIT_TOKEN_MAX_REQUESTS                        int
	RATE_LIMIT_TOKEN_WINDOW_SECONDS                      int
	RATE_LIMIT_AUTHORIZE_MAX_REQUESTS                    int
	RATE_LIMIT_AUTHORIZE_WINDOW_SECONDS                  int
	RATE_LIMIT_PAR_MAX_REQUESTS                          int
	RATE_LIMIT_PAR_WINDOW_SECONDS                        int
	RATE_LIMIT_DEVICE_AUTHORIZATION_MAX_REQUESTS         int
	RATE_LIMIT_DEVICE_AUTHORIZATION_WINDOW_SECONDS       int
	RATE_LIMIT_BACKCHANNEL_AUTHENTICATION_MAX_REQUESTS   int
	RATE_LIMIT_BACKCHANNEL_AUTHENTICATION_WINDOW_SECONDS int
	RATE_LIMIT_PASSWORD_RESET_MAX_REQUESTS               int
	RATE_LIMIT_PASSWORD_RESET_WINDOW_SECONDS             int
	RATE_LIMIT_LOGIN_MAX_REQUESTS                        int
	RATE_LIMIT_LOGIN_WINDOW_SECONDS                      int
	ADMISSION_CONTROL_ENABLED                            bool
	ADMISSION_MAX_CONCURRENT_REQUESTS                    int
	ADMISSION_MANAGEMENT_MAX_CONCURRENT_REQUESTS         int
	ADMISSION_MANAGEMENT_BULK_MAX_CONCURRENT_REQUESTS    int
}

func loadDeclaredAPI(l *ConfigLoader) declaredAPIValues {
	var values declaredAPIValues
	values.ADDR = l.String("ADDR", ":8080")
	values.OTEL_SERVICE_NAME = l.String("OTEL_SERVICE_NAME", "idmagic")
	values.LOG_LEVEL = l.Enum("LOG_LEVEL", "info", "debug", "info", "warn", "warning", "error")
	values.REQUEST_ID_TRUST_INBOUND = l.Bool("REQUEST_ID_TRUST_INBOUND", false)
	values.TENANT_BASE_DOMAIN = l.String("TENANT_BASE_DOMAIN", "")
	rawTRUSTED_PROXY_CIDRS := l.StringList("TRUSTED_PROXY_CIDRS", nil)
	l.constrain("TRUSTED_PROXY_CIDRS", "CIDR")
	values.DRAIN_GRACE_PERIOD_SECONDS = l.NonNegativeInt("DRAIN_GRACE_PERIOD_SECONDS", 5)
	values.PAGINATION_CURSOR_SECRET = l.Secret("PAGINATION_CURSOR_SECRET")
	values.NEGOTIATE_CONFIG_FILE = l.String("NEGOTIATE_CONFIG_FILE", "")
	values.ENTRA_REALM_DISCOVERY = l.Enum("ENTRA_REALM_DISCOVERY", "microsoft", "microsoft", "disabled")
	rawENTRA_REALM_DISCOVERY_URL := l.String("ENTRA_REALM_DISCOVERY_URL", "https://login.microsoftonline.com/getuserrealm.srf")
	values.RATE_LIMIT_RESOURCE_ACCESS_MAX_REQUESTS = l.PositiveInt("RATE_LIMIT_RESOURCE_ACCESS_MAX_REQUESTS", 100)
	values.RATE_LIMIT_RESOURCE_ACCESS_WINDOW_SECONDS = l.PositiveInt("RATE_LIMIT_RESOURCE_ACCESS_WINDOW_SECONDS", 1)
	values.RATE_LIMIT_TOKEN_MAX_REQUESTS = l.PositiveInt("RATE_LIMIT_TOKEN_MAX_REQUESTS", 60)
	values.RATE_LIMIT_TOKEN_WINDOW_SECONDS = l.PositiveInt("RATE_LIMIT_TOKEN_WINDOW_SECONDS", 60)
	values.RATE_LIMIT_AUTHORIZE_MAX_REQUESTS = l.PositiveInt("RATE_LIMIT_AUTHORIZE_MAX_REQUESTS", 30)
	values.RATE_LIMIT_AUTHORIZE_WINDOW_SECONDS = l.PositiveInt("RATE_LIMIT_AUTHORIZE_WINDOW_SECONDS", 60)
	values.RATE_LIMIT_PAR_MAX_REQUESTS = l.PositiveInt("RATE_LIMIT_PAR_MAX_REQUESTS", 30)
	values.RATE_LIMIT_PAR_WINDOW_SECONDS = l.PositiveInt("RATE_LIMIT_PAR_WINDOW_SECONDS", 60)
	values.RATE_LIMIT_DEVICE_AUTHORIZATION_MAX_REQUESTS = l.PositiveInt("RATE_LIMIT_DEVICE_AUTHORIZATION_MAX_REQUESTS", 20)
	values.RATE_LIMIT_DEVICE_AUTHORIZATION_WINDOW_SECONDS = l.PositiveInt("RATE_LIMIT_DEVICE_AUTHORIZATION_WINDOW_SECONDS", 60)
	values.RATE_LIMIT_BACKCHANNEL_AUTHENTICATION_MAX_REQUESTS = l.PositiveInt("RATE_LIMIT_BACKCHANNEL_AUTHENTICATION_MAX_REQUESTS", 20)
	values.RATE_LIMIT_BACKCHANNEL_AUTHENTICATION_WINDOW_SECONDS = l.PositiveInt("RATE_LIMIT_BACKCHANNEL_AUTHENTICATION_WINDOW_SECONDS", 60)
	values.RATE_LIMIT_PASSWORD_RESET_MAX_REQUESTS = l.PositiveInt("RATE_LIMIT_PASSWORD_RESET_MAX_REQUESTS", 5)
	values.RATE_LIMIT_PASSWORD_RESET_WINDOW_SECONDS = l.PositiveInt("RATE_LIMIT_PASSWORD_RESET_WINDOW_SECONDS", 900)
	values.RATE_LIMIT_LOGIN_MAX_REQUESTS = l.PositiveInt("RATE_LIMIT_LOGIN_MAX_REQUESTS", 20)
	values.RATE_LIMIT_LOGIN_WINDOW_SECONDS = l.PositiveInt("RATE_LIMIT_LOGIN_WINDOW_SECONDS", 60)
	values.ADMISSION_CONTROL_ENABLED = l.Bool("ADMISSION_CONTROL_ENABLED", true)
	values.ADMISSION_MAX_CONCURRENT_REQUESTS = l.PositiveInt("ADMISSION_MAX_CONCURRENT_REQUESTS", 256)
	values.ADMISSION_MANAGEMENT_MAX_CONCURRENT_REQUESTS = l.PositiveInt("ADMISSION_MANAGEMENT_MAX_CONCURRENT_REQUESTS", 192)
	values.ADMISSION_MANAGEMENT_BULK_MAX_CONCURRENT_REQUESTS = l.PositiveInt("ADMISSION_MANAGEMENT_BULK_MAX_CONCURRENT_REQUESTS", 128)
	values.TRUSTED_PROXY_CIDRS = loadTrustedProxies(l, "TRUSTED_PROXY_CIDRS", rawTRUSTED_PROXY_CIDRS)
	if values.ENTRA_REALM_DISCOVERY == "microsoft" {
		values.ENTRA_REALM_DISCOVERY_URL = loadEntraRealmDiscovery(l, "ENTRA_REALM_DISCOVERY_URL", rawENTRA_REALM_DISCOVERY_URL)
	}
	l.Require("ADMISSION_MANAGEMENT_MAX_CONCURRENT_REQUESTS", values.ADMISSION_MANAGEMENT_MAX_CONCURRENT_REQUESTS <= values.ADMISSION_MAX_CONCURRENT_REQUESTS, "must not exceed ADMISSION_MAX_CONCURRENT_REQUESTS")
	l.Require("ADMISSION_MANAGEMENT_BULK_MAX_CONCURRENT_REQUESTS", values.ADMISSION_MANAGEMENT_BULK_MAX_CONCURRENT_REQUESTS <= values.ADMISSION_MANAGEMENT_MAX_CONCURRENT_REQUESTS, "must not exceed ADMISSION_MANAGEMENT_MAX_CONCURRENT_REQUESTS")
	return values
}

func declaredAPIFields() []ConfigField {
	return []ConfigField{
		{Key: "ADDR", Type: "string", Default: ":8080", Constraint: "", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "OTEL_SERVICE_NAME", Type: "string", Default: "idmagic", Constraint: "", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "LOG_LEVEL", Type: "enum", Default: "info", Constraint: "", Allowed: []string{"debug", "info", "warn", "warning", "error"}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "REQUEST_ID_TRUST_INBOUND", Type: "boolean", Default: "false", Constraint: "", Allowed: []string{"true", "false"}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "TENANT_BASE_DOMAIN", Type: "string", Default: "", Constraint: "", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "TRUSTED_PROXY_CIDRS", Type: "list", Default: "", Constraint: "CIDR", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "DRAIN_GRACE_PERIOD_SECONDS", Type: "integer", Default: "5", Constraint: ">= 0", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "PAGINATION_CURSOR_SECRET", Type: "secret", Default: "", Constraint: "", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: true},
		{Key: "NEGOTIATE_CONFIG_FILE", Type: "string", Default: "", Constraint: "", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "ENTRA_REALM_DISCOVERY", Type: "enum", Default: "microsoft", Constraint: "", Allowed: []string{"microsoft", "disabled"}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "ENTRA_REALM_DISCOVERY_URL", Type: "string", Default: "https://login.microsoftonline.com/getuserrealm.srf", Constraint: "", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "RATE_LIMIT_RESOURCE_ACCESS_MAX_REQUESTS", Type: "integer", Default: "100", Constraint: "> 0", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "RATE_LIMIT_RESOURCE_ACCESS_WINDOW_SECONDS", Type: "integer", Default: "1", Constraint: "> 0", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "RATE_LIMIT_TOKEN_MAX_REQUESTS", Type: "integer", Default: "60", Constraint: "> 0", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "RATE_LIMIT_TOKEN_WINDOW_SECONDS", Type: "integer", Default: "60", Constraint: "> 0", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "RATE_LIMIT_AUTHORIZE_MAX_REQUESTS", Type: "integer", Default: "30", Constraint: "> 0", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "RATE_LIMIT_AUTHORIZE_WINDOW_SECONDS", Type: "integer", Default: "60", Constraint: "> 0", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "RATE_LIMIT_PAR_MAX_REQUESTS", Type: "integer", Default: "30", Constraint: "> 0", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "RATE_LIMIT_PAR_WINDOW_SECONDS", Type: "integer", Default: "60", Constraint: "> 0", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "RATE_LIMIT_DEVICE_AUTHORIZATION_MAX_REQUESTS", Type: "integer", Default: "20", Constraint: "> 0", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "RATE_LIMIT_DEVICE_AUTHORIZATION_WINDOW_SECONDS", Type: "integer", Default: "60", Constraint: "> 0", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "RATE_LIMIT_BACKCHANNEL_AUTHENTICATION_MAX_REQUESTS", Type: "integer", Default: "20", Constraint: "> 0", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "RATE_LIMIT_BACKCHANNEL_AUTHENTICATION_WINDOW_SECONDS", Type: "integer", Default: "60", Constraint: "> 0", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "RATE_LIMIT_PASSWORD_RESET_MAX_REQUESTS", Type: "integer", Default: "5", Constraint: "> 0", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "RATE_LIMIT_PASSWORD_RESET_WINDOW_SECONDS", Type: "integer", Default: "900", Constraint: "> 0", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "RATE_LIMIT_LOGIN_MAX_REQUESTS", Type: "integer", Default: "20", Constraint: "> 0", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "RATE_LIMIT_LOGIN_WINDOW_SECONDS", Type: "integer", Default: "60", Constraint: "> 0", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "ADMISSION_CONTROL_ENABLED", Type: "boolean", Default: "true", Constraint: "", Allowed: []string{"true", "false"}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "ADMISSION_MAX_CONCURRENT_REQUESTS", Type: "integer", Default: "256", Constraint: "> 0", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "ADMISSION_MANAGEMENT_MAX_CONCURRENT_REQUESTS", Type: "integer", Default: "192", Constraint: "> 0", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "ADMISSION_MANAGEMENT_BULK_MAX_CONCURRENT_REQUESTS", Type: "integer", Default: "128", Constraint: "> 0", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
	}
}

type declaredHardeningValues struct {
	HTTP_READ_HEADER_TIMEOUT time.Duration
	HTTP_READ_TIMEOUT        time.Duration
	HTTP_WRITE_TIMEOUT       time.Duration
	HTTP_IDLE_TIMEOUT        time.Duration
	HTTP_MAX_BODY_BYTES      int
}

func loadDeclaredHardening(l *ConfigLoader) declaredHardeningValues {
	var values declaredHardeningValues
	values.HTTP_READ_HEADER_TIMEOUT = l.PositiveDuration("HTTP_READ_HEADER_TIMEOUT", 10*time.Second)
	values.HTTP_READ_TIMEOUT = l.PositiveDuration("HTTP_READ_TIMEOUT", 30*time.Second)
	values.HTTP_WRITE_TIMEOUT = l.PositiveDuration("HTTP_WRITE_TIMEOUT", 60*time.Second)
	values.HTTP_IDLE_TIMEOUT = l.PositiveDuration("HTTP_IDLE_TIMEOUT", 120*time.Second)
	values.HTTP_MAX_BODY_BYTES = l.PositiveInt("HTTP_MAX_BODY_BYTES", 1048576)
	return values
}

func declaredHardeningFields() []ConfigField {
	return []ConfigField{
		{Key: "HTTP_READ_HEADER_TIMEOUT", Type: "duration", Default: "10s", Constraint: "> 0", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "HTTP_READ_TIMEOUT", Type: "duration", Default: "30s", Constraint: "> 0", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "HTTP_WRITE_TIMEOUT", Type: "duration", Default: "1m0s", Constraint: "> 0", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "HTTP_IDLE_TIMEOUT", Type: "duration", Default: "2m0s", Constraint: "> 0", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "HTTP_MAX_BODY_BYTES", Type: "integer", Default: "1048576", Constraint: "> 0", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
	}
}

type declaredHeadersValues struct {
	CSP_REPORT_ONLY         bool
	CSP_REPORT_URI          string
	HSTS_ENABLED            bool
	HSTS_MAX_AGE_SECONDS    int
	HSTS_INCLUDE_SUBDOMAINS bool
}

func loadDeclaredHeaders(l *ConfigLoader) declaredHeadersValues {
	var values declaredHeadersValues
	values.CSP_REPORT_ONLY = l.Bool("CSP_REPORT_ONLY", false)
	values.CSP_REPORT_URI = l.String("CSP_REPORT_URI", "")
	values.HSTS_ENABLED = l.Bool("HSTS_ENABLED", false)
	values.HSTS_MAX_AGE_SECONDS = l.NonNegativeInt("HSTS_MAX_AGE_SECONDS", 31536000)
	values.HSTS_INCLUDE_SUBDOMAINS = l.Bool("HSTS_INCLUDE_SUBDOMAINS", true)
	return values
}

func declaredHeadersFields() []ConfigField {
	return []ConfigField{
		{Key: "CSP_REPORT_ONLY", Type: "boolean", Default: "false", Constraint: "", Allowed: []string{"true", "false"}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "CSP_REPORT_URI", Type: "string", Default: "", Constraint: "", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "HSTS_ENABLED", Type: "boolean", Default: "false", Constraint: "", Allowed: []string{"true", "false"}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "HSTS_MAX_AGE_SECONDS", Type: "integer", Default: "31536000", Constraint: ">= 0", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "HSTS_INCLUDE_SUBDOMAINS", Type: "boolean", Default: "true", Constraint: "", Allowed: []string{"true", "false"}, Required: false, RequiredWhen: "", Secret: false},
	}
}

type declaredWorkerValues struct {
	OTEL_SERVICE_NAME                        string
	LOG_LEVEL                                string
	ADDR                                     string
	WORKER_ID                                string
	JOB_WORKER_LANES                         []string
	JOB_WORKER_CONCURRENCY                   int
	JOB_WORKER_CONCURRENCY_LATENCY_SENSITIVE int
	JOB_WORKER_CONCURRENCY_DEFAULT           int
	JOB_WORKER_CONCURRENCY_BULK              int
	JOB_POLL_INTERVAL                        time.Duration
	JOB_LEASE_DURATION                       time.Duration
	JOB_BACKOFF_BASE                         time.Duration
	JOB_BACKOFF_CAP                          time.Duration
	EPHEMERAL_SWEEP_INTERVAL                 time.Duration
	SHARED_SIGNALS_DELIVERY_INTERVAL         time.Duration
	PROVISIONING_RECONCILE_INTERVAL          time.Duration
	DRAIN_GRACE_PERIOD_SECONDS               int
}

func loadDeclaredWorker(l *ConfigLoader) declaredWorkerValues {
	var values declaredWorkerValues
	values.OTEL_SERVICE_NAME = l.String("OTEL_SERVICE_NAME", "idmagic-worker")
	values.LOG_LEVEL = l.Enum("LOG_LEVEL", "info", "debug", "info", "warn", "warning", "error")
	values.ADDR = l.String("ADDR", ":8080")
	values.WORKER_ID = l.String("WORKER_ID", "")
	values.JOB_WORKER_LANES = l.EnumList("JOB_WORKER_LANES", []string{"latency_sensitive", "default", "bulk"}, "latency_sensitive", "default", "bulk")
	values.JOB_WORKER_CONCURRENCY = l.PositiveInt("JOB_WORKER_CONCURRENCY", 4)
	values.JOB_WORKER_CONCURRENCY_LATENCY_SENSITIVE = l.PositiveInt("JOB_WORKER_CONCURRENCY_LATENCY_SENSITIVE", values.JOB_WORKER_CONCURRENCY)
	values.JOB_WORKER_CONCURRENCY_DEFAULT = l.PositiveInt("JOB_WORKER_CONCURRENCY_DEFAULT", values.JOB_WORKER_CONCURRENCY)
	values.JOB_WORKER_CONCURRENCY_BULK = l.PositiveInt("JOB_WORKER_CONCURRENCY_BULK", values.JOB_WORKER_CONCURRENCY)
	values.JOB_POLL_INTERVAL = l.PositiveDuration("JOB_POLL_INTERVAL", 2*time.Second)
	values.JOB_LEASE_DURATION = l.PositiveDuration("JOB_LEASE_DURATION", 300*time.Second)
	values.JOB_BACKOFF_BASE = l.PositiveDuration("JOB_BACKOFF_BASE", 30*time.Second)
	values.JOB_BACKOFF_CAP = l.PositiveDuration("JOB_BACKOFF_CAP", 1800*time.Second)
	values.EPHEMERAL_SWEEP_INTERVAL = l.PositiveDuration("EPHEMERAL_SWEEP_INTERVAL", 60*time.Second)
	values.SHARED_SIGNALS_DELIVERY_INTERVAL = l.PositiveDuration("SHARED_SIGNALS_DELIVERY_INTERVAL", 5*time.Second)
	values.PROVISIONING_RECONCILE_INTERVAL = l.PositiveDuration("PROVISIONING_RECONCILE_INTERVAL", 300*time.Second)
	values.DRAIN_GRACE_PERIOD_SECONDS = l.NonNegativeInt("DRAIN_GRACE_PERIOD_SECONDS", 5)
	return values
}

func declaredWorkerFields() []ConfigField {
	return []ConfigField{
		{Key: "OTEL_SERVICE_NAME", Type: "string", Default: "idmagic-worker", Constraint: "", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "LOG_LEVEL", Type: "enum", Default: "info", Constraint: "", Allowed: []string{"debug", "info", "warn", "warning", "error"}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "ADDR", Type: "string", Default: ":8080", Constraint: "", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "WORKER_ID", Type: "string", Default: "", Constraint: "", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "JOB_WORKER_LANES", Type: "enum list", Default: "latency_sensitive,default,bulk", Constraint: "", Allowed: []string{"latency_sensitive", "default", "bulk"}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "JOB_WORKER_CONCURRENCY", Type: "integer", Default: "4", Constraint: "> 0", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "JOB_WORKER_CONCURRENCY_LATENCY_SENSITIVE", Type: "integer", Default: "参照: JOB_WORKER_CONCURRENCY", Constraint: "> 0", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "JOB_WORKER_CONCURRENCY_DEFAULT", Type: "integer", Default: "参照: JOB_WORKER_CONCURRENCY", Constraint: "> 0", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "JOB_WORKER_CONCURRENCY_BULK", Type: "integer", Default: "参照: JOB_WORKER_CONCURRENCY", Constraint: "> 0", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "JOB_POLL_INTERVAL", Type: "duration", Default: "2s", Constraint: "> 0", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "JOB_LEASE_DURATION", Type: "duration", Default: "5m0s", Constraint: "> 0", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "JOB_BACKOFF_BASE", Type: "duration", Default: "30s", Constraint: "> 0", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "JOB_BACKOFF_CAP", Type: "duration", Default: "30m0s", Constraint: "> 0", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "EPHEMERAL_SWEEP_INTERVAL", Type: "duration", Default: "1m0s", Constraint: "> 0", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "SHARED_SIGNALS_DELIVERY_INTERVAL", Type: "duration", Default: "5s", Constraint: "> 0", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "PROVISIONING_RECONCILE_INTERVAL", Type: "duration", Default: "5m0s", Constraint: "> 0", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "DRAIN_GRACE_PERIOD_SECONDS", Type: "integer", Default: "5", Constraint: ">= 0", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
	}
}

type declaredSeedValues struct {
	SEED_PROFILE                   string
	SEED_ENVIRONMENT               string
	SEED_MANIFEST                  string
	SEED_GENERATOR_SEED            string
	SEED_SECRET_ROOT               string
	SEED_FIRST_PARTY_REDIRECT_URIS []string
}

func loadDeclaredSeed(l *ConfigLoader) declaredSeedValues {
	var values declaredSeedValues
	values.SEED_PROFILE = l.OptionalEnum("SEED_PROFILE", "bootstrap", "development", "test", "performance")
	values.SEED_ENVIRONMENT = l.OptionalEnum("SEED_ENVIRONMENT", "development", "test", "staging", "production")
	values.SEED_MANIFEST = l.String("SEED_MANIFEST", "")
	values.SEED_GENERATOR_SEED = l.String("SEED_GENERATOR_SEED", "")
	values.SEED_SECRET_ROOT = l.String("SEED_SECRET_ROOT", "")
	values.SEED_FIRST_PARTY_REDIRECT_URIS = l.StringList("SEED_FIRST_PARTY_REDIRECT_URIS", nil)
	l.RequiredWhen("SEED_ENVIRONMENT", "SEED_PROFILE != \"\"")
	if values.SEED_PROFILE != "" {
		l.Require("SEED_ENVIRONMENT", values.SEED_ENVIRONMENT != "", "is required when SEED_PROFILE != \"\"")
	}
	l.RequiredWhen("SEED_FIRST_PARTY_REDIRECT_URIS", "SEED_ENVIRONMENT=production && SEED_PROFILE=bootstrap")
	if values.SEED_ENVIRONMENT == "production" && values.SEED_PROFILE == "bootstrap" {
		l.Require("SEED_FIRST_PARTY_REDIRECT_URIS", len(values.SEED_FIRST_PARTY_REDIRECT_URIS) > 0, "is required when SEED_ENVIRONMENT=production && SEED_PROFILE=bootstrap")
	}
	return values
}

func declaredSeedFields() []ConfigField {
	return []ConfigField{
		{Key: "SEED_PROFILE", Type: "enum", Default: "", Constraint: "", Allowed: []string{"bootstrap", "development", "test", "performance"}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "SEED_ENVIRONMENT", Type: "enum", Default: "", Constraint: "", Allowed: []string{"development", "test", "staging", "production"}, Required: false, RequiredWhen: "SEED_PROFILE != \"\"", Secret: false},
		{Key: "SEED_MANIFEST", Type: "string", Default: "", Constraint: "", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "SEED_GENERATOR_SEED", Type: "string", Default: "", Constraint: "", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "SEED_SECRET_ROOT", Type: "string", Default: "", Constraint: "", Allowed: []string{}, Required: false, RequiredWhen: "", Secret: false},
		{Key: "SEED_FIRST_PARTY_REDIRECT_URIS", Type: "list", Default: "", Constraint: "", Allowed: []string{}, Required: false, RequiredWhen: "SEED_ENVIRONMENT=production && SEED_PROFILE=bootstrap", Secret: false},
	}
}

func declaredConfigDescriptions() map[string]string {
	return map[string]string{
		"AUDIT_EXPORT_MAX_EVENTS":                 "監査エクスポート一件の最大イベント数。超過はジョブを失敗させる。",
		"AUDIT_EXPORT_MAX_BYTES":                  "監査エクスポート一件の JSON 全体の最大バイト数。部分成果物は公開しない。",
		"AUDIT_EXPORT_TTL":                        "完成した監査エクスポートを取得できる期間。",
		"ISSUER":                                  "このデプロイメントがトークンと Security Event Token を発行する公開のベース URL。Relying Party と SSF の受信者が解決する値と一致させる。",
		"PERSISTENCE":                             "ストレージのバックエンド。`postgres` には DATABASE_URL が必要である。",
		"OBSERVABILITY":                           "`otel` にすると OTLP でトレースとメトリクスを送る。この設定にかかわらず、取得型の /metrics は常に提供する。",
		"AUTHZEN":                                 "認可の判定点。`remote` は判定を AuthZEN の PDP へ委ね、AUTHZEN_URL を必要とする。",
		"AUTHZEN_URL":                             "AuthZEN のポリシー判定点のエンドポイント。AUTHZEN=remote のとき必須である。",
		"WEBAUTHN_RP_ID":                          "WebAuthn の Relying Party ID。例：`localhost`。未設定の間は WebAuthn とパスキーを無効のままにする。",
		"WEBAUTHN_RP_ORIGINS":                     "WebAuthn のセレモニーを実行してよいブラウザーのオリジン。例：`http://localhost:5173`。WEBAUTHN_RP_ID を設定したとき必須である。",
		"WEBAUTHN_RP_DISPLAY_NAME":                "認証器が表示する Relying Party の表示名。",
		"DATABASE_URL":                            "PostgreSQL の接続文字列。PERSISTENCE=postgres のとき必須である。",
		"DB_MAX_CONNS":                            "PostgreSQL のコネクションプールの上限。",
		"DB_MIN_CONNS":                            "プールが常に確保しておく接続の数。",
		"DB_MAX_CONN_IDLE_TIME":                   "プール内の接続を閉じるまでのアイドル時間。",
		"DB_MAX_CONN_LIFETIME":                    "プール内の接続の最長寿命。",
		"DB_CONNECT_TIMEOUT":                      "PostgreSQL への接続を確立するまでの期限。",
		"DB_QUERY_TIMEOUT":                        "一つのクエリの期限。結果を読み終えるまで有効である。",
		"DB_BREAKER_FAILURE_THRESHOLD":            "PostgreSQL のサーキットブレーカーを開く失敗率。",
		"DB_BREAKER_COOLDOWN":                     "PostgreSQL のサーキットブレーカーが開いてから、再び試行するまでの時間。",
		"DB_BREAKER_MIN_REQUESTS":                 "失敗率でブレーカーを開いてよくなるまでに、一つのウィンドウで観測するリクエストの数。",
		"KEY_PROVIDER":                            "署名鍵の保管先。鍵を永続化するときは明示的に選ぶ。`local` は秘密 JWK を平文のままアプリケーションのデータベースへ保存するので、そのデータベースのバックアップにも含まれる。`vault` は Vault に保管し、VAULT_ADDR と VAULT_TOKEN を必要とする。PERSISTENCE=postgres のとき必須である。",
		"VAULT_ADDR":                              "Vault のベースアドレス。KEY_PROVIDER=vault のとき必須である。",
		"VAULT_TOKEN":                             "Vault のトークン。KEY_PROVIDER=vault のとき必須である。",
		"VAULT_TRANSIT_MOUNT":                     "署名鍵に使う Vault Transit エンジンのマウントパス。",
		"VAULT_KEY_PREFIX":                        "テナントごとの Vault Transit 署名鍵の名前に付ける接頭辞。",
		"DATA_KEY_PROVIDER":                       "エンベロープ暗号化した可逆なシークレットのマスター鍵の保管先。`static` は DATA_MASTER_KEYSET_FILE の鍵セットを、`openbao` は OPENBAO_ADDR と OPENBAO_TOKEN を必要とする。PERSISTENCE によらず必須であり、プロセスの中で鍵を生成して起動することはない。",
		"DATA_MASTER_KEYSET_FILE":                 "DATA_KEY_PROVIDER=static で読む、Tink の JSON 形式の平文の鍵セットのファイル。`idmagic-batch generate-data-master-keyset` で作る。データベースのバックアップと別の場所に保管する。DATA_KEY_PROVIDER=static のとき必須である。",
		"OPENBAO_ADDR":                            "OpenBao のベースアドレス。DATA_KEY_PROVIDER=openbao のとき必須である。",
		"OPENBAO_TOKEN":                           "OpenBao のトークン。DATA_KEY_PROVIDER=openbao のとき必須である。",
		"OPENBAO_TRANSIT_MOUNT":                   "OpenBao Transit エンジンのマウントパス。",
		"OPENBAO_DATA_KEY_PREFIX":                 "テナントごとの OpenBao Transit 鍵の名前に付ける接頭辞（`{prefix}-{tenant_id}`）。英数字か `_` で始め、英数字、`_`、`-`、`.`、`@` だけを使う。",
		"EMAIL_SENDER":                            "パスワードリセットと通知のメールを送る経路。`smtp` には SMTP_HOST と SMTP_FROM が必要である。",
		"SMTP_HOST":                               "SMTP サーバーのホスト名。EMAIL_SENDER=smtp のとき必須である。",
		"SMTP_FROM":                               "送信するメールの From アドレス。EMAIL_SENDER=smtp のとき必須である。",
		"SMTP_TLS":                                "SMTP の通信の保護方式。",
		"SMTP_PORT":                               "SMTP のポート。`0` は SMTP_TLS の方式に応じたデフォルトのポートを選ぶ（starttls は 587、implicit は 465、none は 25）。",
		"SMTP_USERNAME":                           "SMTP のユーザー名。認証のないリレーでは設定しない。",
		"SMTP_PASSWORD":                           "SMTP のパスワード。",
		"SMTP_HELO":                               "SMTP サーバーへ名乗る HELO/EHLO の名前。",
		"SMTP_TIMEOUT_SECONDS":                    "一回の SMTP 配送の試行の期限。",
		"DEFAULT_LOCALE":                          "通知メールの最後の手段となる言語。対応しない値を設定すると起動に失敗する。",
		"BREACHED_PASSWORD_CHECKER":               "パスワードの変更時に行う漏えいパスワードの検査。`hibp` は Have I Been Pwned の range API を呼ぶ。",
		"FEATURES_ENABLE":                         "明示的に有効にする実行時の機能 ID をカンマ区切りで並べる。使える ID と成熟度は、製品の機能レジストリから生成する。",
		"FEATURES_DISABLE":                        "明示的に無効にする実行時の機能 ID をカンマ区切りで並べる。必須の依存は無効にできない。",
		"ADDR":                                    "HTTP サーバーの待ち受けアドレス。",
		"OTEL_SERVICE_NAME":                       "ログ、メトリクス、トレースに付ける service.name。",
		"LOG_LEVEL":                               "標準出力へ書く最低の重大度。",
		"REQUEST_ID_TRUST_INBOUND":                "受け取った X-Request-ID を生成せずに再利用する。このヘッダーを所有して無害化するプロキシの背後でだけ有効にする。",
		"TENANT_BASE_DOMAIN":                      "`{realm}.<domain>` のサブドメイン形式のエンドポイントを有効にする親ホスト名。例：`id.example.com`。未設定ではすべてのテナントをパスで振り分ける。",
		"TRUSTED_PROXY_CIDRS":                     "送信元の解決で信頼する代理の CIDR をカンマ区切りで指定する。デフォルトは空で、転送ヘッダーを読まず接続相手を使う。設定した場合は接続相手から X-Forwarded-For を右から左へたどり、信頼しない最初のアドレスを使う。代理の背後で設定しないと、全利用者が代理の IP 単位の抑制を共有する。偽装を避けるため、実際の代理だけを含む狭い範囲を指定する。",
		"DRAIN_GRACE_PERIOD_SECONDS":              "SIGTERM を受けてから待ち受けを閉じるまで処理を続ける秒数（idmagic）、または実行中のジョブを終えさせる秒数（idmagic-worker）。",
		"PAGINATION_CURSOR_SECRET":                "キーセット方式のページングのカーソルに署名する HMAC のシークレット。複数のレプリカで動かすデプロイメントでは明示的に設定する。設定しないと各レプリカが起動時に自身の値を生成し、他のレプリカが発行したカーソルを拒否する。",
		"NEGOTIATE_CONFIG_FILE":                   "Kerberos の信頼と利用者の明示的な対応付けを含む JSON ファイル。未設定なら Windows のサインインは無効。keytab と TLS 終端証明書をファイル参照で指定する。",
		"ENTRA_REALM_DISCOVERY":                   "Entra のドメインの解除の前に、Microsoft のレルム探索で Entra がまだそのドメインを IdMagic へ送るかを確かめる。`disabled` では探索を呼ばず、管理者が取り込んだ読み戻しの観測だけで判定する。API のサーバーから ENTRA_REALM_DISCOVERY_URL への外向きの HTTPS の通信が要る。",
		"ENTRA_REALM_DISCOVERY_URL":               "レルム探索のエンドポイント。Microsoft の公式な API の文書にないエンドポイントであり、ソブリンクラウドや試験のスタブで差し替える。https に限り、loopback の http だけを許す。",
		"RATE_LIMIT_RESOURCE_ACCESS_MAX_REQUESTS": "`/resource-access/evaluate` の固定窓の上限。テナントと認証したクライアント ID ごとに数える。",
		"RATE_LIMIT_RESOURCE_ACCESS_WINDOW_SECONDS":            "`/resource-access/evaluate` の固定窓の長さ（秒）。",
		"RATE_LIMIT_TOKEN_MAX_REQUESTS":                        "`/token` の固定ウィンドウの上限。client_id と IP ごとに数える。",
		"RATE_LIMIT_TOKEN_WINDOW_SECONDS":                      "`/token` の上限のウィンドウの長さ。",
		"RATE_LIMIT_AUTHORIZE_MAX_REQUESTS":                    "`/authorize` の固定ウィンドウの上限。IP と client_id ごとに数える。",
		"RATE_LIMIT_AUTHORIZE_WINDOW_SECONDS":                  "`/authorize` の上限のウィンドウの長さ。",
		"RATE_LIMIT_PAR_MAX_REQUESTS":                          "`/par` の固定ウィンドウの上限。IP と client_id ごとに数える。",
		"RATE_LIMIT_PAR_WINDOW_SECONDS":                        "`/par` の上限のウィンドウの長さ。",
		"RATE_LIMIT_DEVICE_AUTHORIZATION_MAX_REQUESTS":         "`/device_authorization` の固定ウィンドウの上限。client_id と IP ごとに数える。",
		"RATE_LIMIT_DEVICE_AUTHORIZATION_WINDOW_SECONDS":       "`/device_authorization` の上限のウィンドウの長さ。",
		"RATE_LIMIT_BACKCHANNEL_AUTHENTICATION_MAX_REQUESTS":   "`/bc-authorize` の固定ウィンドウの上限。client_id と IP ごとに数える。",
		"RATE_LIMIT_BACKCHANNEL_AUTHENTICATION_WINDOW_SECONDS": "`/bc-authorize` の上限のウィンドウの長さ。",
		"RATE_LIMIT_PASSWORD_RESET_MAX_REQUESTS":               "`/api/auth/forgot-password` の固定ウィンドウの上限。送信された識別子と IP ごとに数える。",
		"RATE_LIMIT_PASSWORD_RESET_WINDOW_SECONDS":             "パスワードリセットの上限のウィンドウの長さ。",
		"RATE_LIMIT_LOGIN_MAX_REQUESTS":                        "`/api/auth/login` の固定ウィンドウの上限。IP ごとに数える。アカウントごとのログインの抑制とは別に、それに加えて働く。",
		"RATE_LIMIT_LOGIN_WINDOW_SECONDS":                      "ログインの上限のウィンドウの長さ。",
		"ADMISSION_CONTROL_ENABLED":                            "プロセスが飽和したとき、リクエストの優先度クラスに応じて負荷を落とす。無効にすると、対話的な認証を管理系のトラフィックより優先させる唯一の仕組みがなくなる。誤って設定した閾値を、変更をデプロイせずに運用者が止められるようにするための設定である。",
		"ADMISSION_MAX_CONCURRENT_REQUESTS":                    "対話的な認証まで拒否し始める前に、このプロセスが同時に実行してよいリクエストの数（ロードシェディングのステージ 5）。一つのリクエストが同時に保持する PostgreSQL の接続は一つまでなので、この値はプールの待ち行列の長さも抑える。",
		"ADMISSION_MANAGEMENT_MAX_CONCURRENT_REQUESTS":         "管理 API、アカウントポータル、SCIM、Shared Signals の受信、動的クライアント登録の同時実行数の上限（ロードシェディングのステージ 4）。ADMISSION_MAX_CONCURRENT_REQUESTS を超えてはならない。",
		"ADMISSION_MANAGEMENT_BULK_MAX_CONCURRENT_REQUESTS":    "集計、エクスポート、インポート、完全な再同期の経路の同時実行数の上限。最初に負荷を落とす対象である（ロードシェディングのステージ 3）。ADMISSION_MANAGEMENT_MAX_CONCURRENT_REQUESTS を超えてはならない。",
		"HTTP_READ_HEADER_TIMEOUT":                             "リクエストヘッダーを読み終えるまでの期限。",
		"HTTP_READ_TIMEOUT":                                    "リクエスト全体を読み終えるまでの期限。",
		"HTTP_WRITE_TIMEOUT":                                   "レスポンスを書き終えるまでの期限。",
		"HTTP_IDLE_TIMEOUT":                                    "アイドル状態の keep-alive 接続を開いたままにする時間。",
		"HTTP_MAX_BODY_BYTES":                                  "リクエストボディの上限。これより大きいボディは 413 で拒否する。",
		"CSP_REPORT_ONLY":                                      "段階的に導入するため、Content Security Policy を Content-Security-Policy-Report-Only として送る。",
		"CSP_REPORT_URI":                                       "Content Security Policy の違反を集める report-uri。",
		"HSTS_ENABLED":                                         "Strict-Transport-Security を送る。TLS の終端がこのヘッダーを所有するので、デフォルトでは送らない。",
		"HSTS_MAX_AGE_SECONDS":                                 "有効にしたときの Strict-Transport-Security ヘッダーの max-age。",
		"HSTS_INCLUDE_SUBDOMAINS":                              "Strict-Transport-Security に includeSubDomains を付ける。",
		"WORKER_ID":                                            "ジョブのリースでこのワーカーを識別する値。デフォルトはホスト名で、取得できなければ生成した ID を使う。",
		"JOB_WORKER_LANES":                                     "このプロセスが引き受ける実行レーン。デフォルトでは一つのプロセスがすべてのレーンを担う。レーンごとに分けた本番のデプロイメントでは、ちょうど一つを設定する。",
		"JOB_WORKER_CONCURRENCY":                               "レーンごとに並行して実行するジョブの数。下のレーン別の設定があればそちらを使う。",
		"JOB_WORKER_CONCURRENCY_LATENCY_SENSITIVE":             "latency_sensitive レーンの JOB_WORKER_CONCURRENCY を上書きする。",
		"JOB_WORKER_CONCURRENCY_DEFAULT":                       "default レーンの JOB_WORKER_CONCURRENCY を上書きする。",
		"JOB_WORKER_CONCURRENCY_BULK":                          "bulk レーンの JOB_WORKER_CONCURRENCY を上書きする。",
		"JOB_POLL_INTERVAL":                                    "ランナーが引き受けられるジョブを探してレーンを問い合わせる間隔。",
		"JOB_LEASE_DURATION":                                   "引き受けたジョブに保持するリースの期間。期限が切れると別のワーカーがジョブを引き取る。",
		"JOB_BACKOFF_BASE":                                     "ジョブの試行が失敗した後の最初の再試行までの遅延。",
		"JOB_BACKOFF_CAP":                                      "指数的に伸びる再試行の遅延の上限。",
		"EPHEMERAL_SWEEP_INTERVAL":                             "TTL の短い一時ストアから期限切れの行を回収する間隔。",
		"SHARED_SIGNALS_DELIVERY_INTERVAL":                     "配送期限の来た送信用の Security Event Token を配送する間隔。",
		"PROVISIONING_RECONCILE_INTERVAL":                      "ワーカーが有効なすべてのプロビジョニング接続を、記録している下流の状態と照合し、差分についてプロビジョニングタスクを作る間隔。",
		"SEED_PROFILE":                                         "起動時に適用する明示的なシードのプロファイル。未設定ではシードしない。",
		"SEED_ENVIRONMENT":                                     "シードを適用する環境。SEED_PROFILE を設定したとき必須である。",
		"SEED_MANIFEST":                                        "ルートとなるシードのマニフェストのパス。デフォルトはプロファイル自身のマニフェストである。",
		"SEED_GENERATOR_SEED":                                  "performance プロファイルで使う、決定的な生成器のシード値。",
		"SEED_SECRET_ROOT":                                     "マニフェスト中の相対パスの `file` シークレットロケーターを解決するルートディレクトリ。",
		"SEED_FIRST_PARTY_REDIRECT_URIS":                       "シードするファーストパーティのクライアントのリダイレクト URI。本番の初期構築では必須である。",
	}
}

func declaredConfigReferenceSections() []configReferenceSection {
	registry := make([]string, 0)
	for _, feature := range ProductFeatureRegistry() {
		registry = append(registry, string(feature.ID))
	}
	return []configReferenceSection{
		{Title: "共通", Processes: "idmagic、idmagic-worker、idmagic-batch、idmagic-seed", Summary: "すべてのプロセスがアダプターを組み立てるときに読む、永続化、通知、WebAuthn、認可、鍵の保管の設定。", Fields: append(declaredSharedFields(), declaredFeaturesFields(registry)...)},
		{Title: "API", Processes: "idmagic", Summary: "HTTP の待ち受け、堅牢化、セキュリティヘッダー、エンドポイントごとのレート制限。", Fields: append(append(declaredAPIFields(), declaredHardeningFields()...), declaredHeadersFields()...)},
		{Title: "ワーカー", Processes: "idmagic-worker", Summary: "永続ジョブキューのレーン、ランナーの実行間隔、常駐する掃除ループ。", Fields: declaredWorkerFields()},
		{Title: "シード", Processes: "idmagic（起動時のシード）、idmagic-seed", Summary: "明示的なシードの要求。idmagic は SEED_PROFILE が設定されているとき起動時に一度だけ適用し、idmagic-seed は自身のフラグのデフォルト値として使う。", Fields: declaredSeedFields()},
	}
}

func loadDeclaredAdmissionBudget(values declaredAPIValues) httpsupport.AdmissionBudget {
	return httpsupport.AdmissionBudget{
		Enabled:             values.ADMISSION_CONTROL_ENABLED,
		ManagementBulkLimit: values.ADMISSION_MANAGEMENT_BULK_MAX_CONCURRENT_REQUESTS,
		ManagementLimit:     values.ADMISSION_MANAGEMENT_MAX_CONCURRENT_REQUESTS,
		MaxConcurrent:       values.ADMISSION_MAX_CONCURRENT_REQUESTS,
	}
}
