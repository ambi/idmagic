package bootstrap

import (
	"net/netip"

	httpsupport "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	rlports "github.com/ambi/idmagic/idmagic/shared/ratelimit/ports"
	"github.com/ambi/idmagic/idmagic/wsfederation"
	wsfedports "github.com/ambi/idmagic/idmagic/wsfederation/ports"
)

// APIConfig is the startup configuration read only by the idmagic (API)
// process: HTTP listener, hardening, security headers, rate limits, and the
// fields SharedConfig does not cover. Parsed once via LoadAPIConfig using
// the same ConfigLoader as LoadSharedConfig, so a caller that checks
// l.Err() once after both calls sees every problem from the whole startup
// attempt together (REQ-SYSTEM-016).
type APIConfig struct {
	Addr                  string
	OTelServiceName       string
	LogLevel              string
	RequestIDTrustInbound bool
	TrustedProxies        []netip.Prefix
	DrainGracePeriod      int // seconds

	PaginationCursorSecret Secret
	NegotiateConfigFile    string

	// IPIntelligenceDatabases と TorExitListFile は、要求元の IP の情報を引くファイルのパス。空なら使わない。
	IPIntelligenceDatabases []string
	TorExitListFile         string

	// EntraRealmDiscovery は、Entra のドメインの解除の前に Microsoft のレルム探索を呼ぶかを選ぶ。
	// 無効なら nil で、解除は取り込んだ観測記録だけで判定する。
	EntraRealmDiscovery wsfedports.EntraRealmDiscovery

	RateLimits rlports.RateLimitConfigs

	Admission       httpsupport.AdmissionBudget
	Hardening       httpServerHardening
	SecurityHeaders httpsupport.SecurityHeadersConfig
}

// LoadAPIConfig parses every APIConfig field from l, recording every
// missing/malformed value on l (see LoadSharedConfig). It performs no I/O.
func LoadAPIConfig(l *ConfigLoader) APIConfig {
	values := loadDeclaredAPI(l)
	var cfg APIConfig

	cfg.Addr = values.ADDR
	cfg.OTelServiceName = values.OTEL_SERVICE_NAME
	cfg.LogLevel = values.LOG_LEVEL
	cfg.RequestIDTrustInbound = values.REQUEST_ID_TRUST_INBOUND
	cfg.TrustedProxies = loadTrustedProxies(l, "TRUSTED_PROXY_CIDRS", values.TRUSTED_PROXY_CIDRS)
	cfg.DrainGracePeriod = values.DRAIN_GRACE_PERIOD_SECONDS
	cfg.PaginationCursorSecret = values.PAGINATION_CURSOR_SECRET
	cfg.NegotiateConfigFile = values.NEGOTIATE_CONFIG_FILE
	cfg.IPIntelligenceDatabases = values.IP_INTELLIGENCE_DATABASES
	cfg.TorExitListFile = values.TOR_EXIT_LIST_FILE
	if values.ENTRA_REALM_DISCOVERY == "microsoft" {
		cfg.EntraRealmDiscovery = loadEntraRealmDiscovery(l, "ENTRA_REALM_DISCOVERY_URL", values.ENTRA_REALM_DISCOVERY_URL)
	}

	cfg.RateLimits = rlports.RateLimitConfigs{
		"resource_access": {
			MaxRequests:   values.RATE_LIMIT_RESOURCE_ACCESS_MAX_REQUESTS,
			WindowSeconds: values.RATE_LIMIT_RESOURCE_ACCESS_WINDOW_SECONDS,
		},
		"token": {
			MaxRequests:   values.RATE_LIMIT_TOKEN_MAX_REQUESTS,
			WindowSeconds: values.RATE_LIMIT_TOKEN_WINDOW_SECONDS,
		},
		"authorize": {
			MaxRequests:   values.RATE_LIMIT_AUTHORIZE_MAX_REQUESTS,
			WindowSeconds: values.RATE_LIMIT_AUTHORIZE_WINDOW_SECONDS,
		},
		"par": {
			MaxRequests:   values.RATE_LIMIT_PAR_MAX_REQUESTS,
			WindowSeconds: values.RATE_LIMIT_PAR_WINDOW_SECONDS,
		},
		"device_authorization": {
			MaxRequests:   values.RATE_LIMIT_DEVICE_AUTHORIZATION_MAX_REQUESTS,
			WindowSeconds: values.RATE_LIMIT_DEVICE_AUTHORIZATION_WINDOW_SECONDS,
		},
		"backchannel_authentication": {
			MaxRequests:   values.RATE_LIMIT_BACKCHANNEL_AUTHENTICATION_MAX_REQUESTS,
			WindowSeconds: values.RATE_LIMIT_BACKCHANNEL_AUTHENTICATION_WINDOW_SECONDS,
		},
		"password_reset": {
			MaxRequests:   values.RATE_LIMIT_PASSWORD_RESET_MAX_REQUESTS,
			WindowSeconds: values.RATE_LIMIT_PASSWORD_RESET_WINDOW_SECONDS,
		},
		"login": {
			MaxRequests:   values.RATE_LIMIT_LOGIN_MAX_REQUESTS,
			WindowSeconds: values.RATE_LIMIT_LOGIN_WINDOW_SECONDS,
		},
	}

	cfg.Admission = loadAdmissionBudget(values)
	cfg.Hardening = LoadHTTPServerHardening(l)
	cfg.SecurityHeaders = LoadSecurityHeaders(l)

	return cfg
}

func loadTrustedProxies(l *ConfigLoader, key string, values []string) []netip.Prefix {
	proxies := make([]netip.Prefix, 0, len(values))
	for _, value := range values {
		prefix, err := netip.ParsePrefix(value)
		if err != nil {
			l.fail(key, "must contain only CIDR prefixes")
			continue
		}
		proxies = append(proxies, prefix)
	}
	return proxies
}

// loadEntraRealmDiscovery は、Entra のドメインの解除の前に問い合わせる Microsoft のレルム探索を組み立てる。
// 通信はしない。URL は https に限り、試験のために loopback の http だけを許す。
func loadEntraRealmDiscovery(l *ConfigLoader, urlKey, rawURL string) wsfedports.EntraRealmDiscovery {
	discovery, err := wsfederation.NewEntraRealmDiscovery(rawURL)
	if err != nil {
		l.fail(urlKey, "must be an https URL (http only for loopback) without userinfo, query, or fragment")
		return nil
	}
	return discovery
}

// loadAdmissionBudget reads the per-priority-class concurrency limits the
// admission controller sheds load with (REQ-SYSTEM-018). The defaults are a
// Planning assumption, not a measurement: 256 concurrent requests against the
// default 20-connection pool already means a deep wait for a connection, and
// the management classes are cut at 75% and 50% of that.
//
// The order of the three limits is itself validated. A configuration where
// management_bulk may run more concurrently than interactive_auth inverts the
// degradation order — the single worst way for this mechanism to be wrong — so
// it stops startup rather than falling back to the defaults (REQ-SYSTEM-016).
func loadAdmissionBudget(values declaredAPIValues) httpsupport.AdmissionBudget {
	return loadDeclaredAdmissionBudget(values)
}
