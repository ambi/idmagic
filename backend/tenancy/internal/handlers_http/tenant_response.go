package handlers_http

import (
	"time"

	tenancydomain "github.com/ambi/idmagic/backend/tenancy/domain"
)

// tenantResponse は管理 API が返す Tenant の外部形である。ドメインの Tenant を直接
// 直列化すると、ドメインのフィールドやタグの変更が応答へそのまま出るため、ここで写す。
type tenantResponse struct {
	ID                         string                            `json:"id"`
	Realm                      string                            `json:"realm"`
	DisplayName                string                            `json:"display_name"`
	Status                     tenancydomain.TenantStatus        `json:"status"`
	PasswordPolicyOverride     *passwordPolicyOverrideResponse   `json:"password_policy_override,omitempty"`
	PasswordPolicyUpdatedAt    *time.Time                        `json:"password_policy_updated_at,omitempty"`
	MaxDelegationDepth         *int                              `json:"max_delegation_depth,omitempty"`
	TrustedDeviceMaxAgeSeconds *int                              `json:"trusted_device_max_age_seconds,omitempty"`
	DefaultLocale              *string                           `json:"default_locale,omitempty"`
	EndpointStyle              tenancydomain.TenantEndpointStyle `json:"endpoint_style,omitempty"`
	Quota                      *tenantQuotaResponse              `json:"quota,omitempty"`
	Usage                      *tenantUsageResponse              `json:"usage,omitempty"`
	CreatedAt                  time.Time                         `json:"created_at"`
	UpdatedAt                  time.Time                         `json:"updated_at"`
	DisabledAt                 *time.Time                        `json:"disabled_at,omitempty"`
}

type passwordPolicyOverrideResponse struct {
	MinLength    *int `json:"min_length,omitempty"`
	MaxLength    *int `json:"max_length,omitempty"`
	HistoryDepth *int `json:"history_depth,omitempty"`
	MaxAgeDays   *int `json:"max_age_days,omitempty"`
}

type tenantQuotaResponse struct {
	Users                *int `json:"users,omitempty"`
	Groups               *int `json:"groups,omitempty"`
	Agents               *int `json:"agents,omitempty"`
	Applications         *int `json:"applications,omitempty"`
	OAuth2Clients        *int `json:"oauth2_clients,omitempty"`
	ActiveSessions       *int `json:"active_sessions,omitempty"`
	Consents             *int `json:"consents,omitempty"`
	ActiveJobs           *int `json:"active_jobs,omitempty"`
	SsfStreams           *int `json:"ssf_streams,omitempty"`
	AuditEventsRetained  *int `json:"audit_events_retained,omitempty"`
	ExportArtifactsBytes *int `json:"export_artifacts_bytes,omitempty"`
}

type tenantUsageResponse struct {
	Users                int `json:"users"`
	Groups               int `json:"groups"`
	Agents               int `json:"agents"`
	Applications         int `json:"applications"`
	OAuth2Clients        int `json:"oauth2_clients"`
	ActiveSessions       int `json:"active_sessions"`
	Consents             int `json:"consents"`
	ActiveJobs           int `json:"active_jobs"`
	SsfStreams           int `json:"ssf_streams"`
	AuditEventsRetained  int `json:"audit_events_retained"`
	ExportArtifactsBytes int `json:"export_artifacts_bytes"`
}

type footerLinkResponse struct {
	Label string `json:"label,omitempty"`
	URL   string `json:"url,omitempty"`
}

func toTenantResponse(t *tenancydomain.Tenant) *tenantResponse {
	if t == nil {
		return nil
	}
	return &tenantResponse{
		ID:                         t.ID,
		Realm:                      t.Realm,
		DisplayName:                t.DisplayName,
		Status:                     t.Status,
		PasswordPolicyOverride:     toPasswordPolicyOverrideResponse(t.PasswordPolicyOverride),
		PasswordPolicyUpdatedAt:    t.PasswordPolicyUpdatedAt,
		MaxDelegationDepth:         t.MaxDelegationDepth,
		TrustedDeviceMaxAgeSeconds: t.TrustedDeviceMaxAgeSeconds,
		DefaultLocale:              t.DefaultLocale,
		EndpointStyle:              t.EndpointStyle,
		Quota:                      toTenantQuotaResponse(t.Quota),
		Usage:                      toTenantUsageResponse(t.Usage),
		CreatedAt:                  t.CreatedAt,
		UpdatedAt:                  t.UpdatedAt,
		DisabledAt:                 t.DisabledAt,
	}
}

func toTenantResponses(tenants []*tenancydomain.Tenant) []*tenantResponse {
	if tenants == nil {
		return nil
	}
	out := make([]*tenantResponse, len(tenants))
	for i, t := range tenants {
		out[i] = toTenantResponse(t)
	}
	return out
}

func toPasswordPolicyOverrideResponse(p *tenancydomain.PasswordPolicyOverride) *passwordPolicyOverrideResponse {
	if p == nil {
		return nil
	}
	return &passwordPolicyOverrideResponse{
		MinLength: p.MinLength, MaxLength: p.MaxLength, HistoryDepth: p.HistoryDepth, MaxAgeDays: p.MaxAgeDays,
	}
}

func toTenantQuotaResponse(q *tenancydomain.TenantQuota) *tenantQuotaResponse {
	if q == nil {
		return nil
	}
	return &tenantQuotaResponse{
		Users:                q.Users,
		Groups:               q.Groups,
		Agents:               q.Agents,
		Applications:         q.Applications,
		OAuth2Clients:        q.OAuth2Clients,
		ActiveSessions:       q.ActiveSessions,
		Consents:             q.Consents,
		ActiveJobs:           q.ActiveJobs,
		SsfStreams:           q.SsfStreams,
		AuditEventsRetained:  q.AuditEventsRetained,
		ExportArtifactsBytes: q.ExportArtifactsBytes,
	}
}

func toTenantUsageResponse(u *tenancydomain.TenantUsage) *tenantUsageResponse {
	if u == nil {
		return nil
	}
	return &tenantUsageResponse{
		Users:                u.Users,
		Groups:               u.Groups,
		Agents:               u.Agents,
		Applications:         u.Applications,
		OAuth2Clients:        u.OAuth2Clients,
		ActiveSessions:       u.ActiveSessions,
		Consents:             u.Consents,
		ActiveJobs:           u.ActiveJobs,
		SsfStreams:           u.SsfStreams,
		AuditEventsRetained:  u.AuditEventsRetained,
		ExportArtifactsBytes: u.ExportArtifactsBytes,
	}
}

// toFooterLinkResponse は未設定のリンクを nil にし、応答から省略させる。
func toFooterLinkResponse(l tenancydomain.TenantFooterLink) *footerLinkResponse {
	if !l.IsSet() {
		return nil
	}
	return &footerLinkResponse{Label: l.Label, URL: l.URL}
}
