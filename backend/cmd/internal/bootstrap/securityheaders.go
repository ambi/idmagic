package bootstrap

import (
	httpsupport "github.com/ambi/idmagic/backend/shared/http/support_http"
)

// LoadSecurityHeaders builds the security response header configuration
// (SecurityResponseHeaders / FrameAncestorsPolicy objectives) from env,
// falling back to production-safe defaults. HSTS is off by default (dev http)
// because the TLS terminator owns it; CSP enforces by default and can be dropped
// to report-only for staged rollout. A malformed HSTS_MAX_AGE_SECONDS fails
// startup instead of silently keeping the default.
func LoadSecurityHeaders(l *ConfigLoader) httpsupport.SecurityHeadersConfig {
	values := loadDeclaredHeaders(l)
	return httpsupport.SecurityHeadersConfig{
		ReportOnly:            values.CSP_REPORT_ONLY,
		ReportURI:             values.CSP_REPORT_URI,
		HSTSEnabled:           values.HSTS_ENABLED,
		HSTSMaxAgeSeconds:     values.HSTS_MAX_AGE_SECONDS,
		HSTSIncludeSubdomains: values.HSTS_INCLUDE_SUBDOMAINS,
	}
}
