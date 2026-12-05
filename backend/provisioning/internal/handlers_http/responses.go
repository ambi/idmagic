package handlers_http

import (
	"time"

	provisioningdomain "github.com/ambi/idmagic/backend/provisioning/internal/domain"
	provisioningusecases "github.com/ambi/idmagic/backend/provisioning/internal/usecases"
)

// connectionResponse は管理 API が返すプロビジョニング接続の外部形である。資格情報は
// 秘密を含まないメタデータだけを写す。
type connectionResponse struct {
	ApplicationID                     string                                          `json:"application_id"`
	TenantID                          string                                          `json:"tenant_id"`
	Status                            provisioningdomain.ProvisioningConnectionStatus `json:"status"`
	BaseURL                           string                                          `json:"base_url"`
	Credential                        credentialMetadataResponse                      `json:"credential"`
	Capabilities                      *capabilitiesResponse                           `json:"capabilities,omitempty"`
	FeatureFlags                      featureFlagsResponse                            `json:"feature_flags"`
	Scope                             provisioningdomain.ProvisioningScope            `json:"scope"`
	GroupPush                         *groupPushConfigResponse                        `json:"group_push,omitempty"`
	AttributeMappings                 []attributeMappingResponse                      `json:"attribute_mappings"`
	Matching                          matchingRuleResponse                            `json:"matching"`
	DeprovisionPolicy                 deprovisionPolicyResponse                       `json:"deprovision_policy"`
	RateLimitPerMinute                int                                             `json:"rate_limit_per_minute"`
	MaxAttempts                       int                                             `json:"max_attempts"`
	NotificationEmail                 *string                                         `json:"notification_email,omitempty"`
	QuarantineAfterConsecutiveFailure int                                             `json:"quarantine_after_consecutive_failures"`
	Health                            provisioningdomain.ProvisioningHealth           `json:"health"`
	ConsecutiveFailureCount           int                                             `json:"consecutive_failure_count"`
	LastFullSyncAt                    *time.Time                                      `json:"last_full_sync_at,omitempty"`
	QuarantinedAt                     *time.Time                                      `json:"quarantined_at,omitempty"`
	QuarantineReason                  *string                                         `json:"quarantine_reason,omitempty"`
	CreatedAt                         time.Time                                       `json:"created_at"`
	UpdatedAt                         time.Time                                       `json:"updated_at"`
}

type credentialMetadataResponse struct {
	CredentialID   string                                    `json:"credential_id"`
	AuthMethod     provisioningdomain.ProvisioningAuthMethod `json:"auth_method"`
	OAuth2TokenURL string                                    `json:"oauth2_token_url,omitempty"`
	OAuth2ClientID string                                    `json:"oauth2_client_id,omitempty"`
	OAuth2Scope    string                                    `json:"oauth2_scope,omitempty"`
	CreatedAt      time.Time                                 `json:"created_at"`
	RotatedAt      *time.Time                                `json:"rotated_at,omitempty"`
}

type capabilitiesResponse struct {
	SupportsPatch  bool      `json:"supports_patch"`
	SupportsBulk   bool      `json:"supports_bulk"`
	SupportsFilter bool      `json:"supports_filter"`
	SupportsEtag   bool      `json:"supports_etag"`
	SupportsSort   bool      `json:"supports_sort"`
	DiscoveredAt   time.Time `json:"discovered_at"`
}

type featureFlagsResponse struct {
	CreateUsers     bool `json:"create_users"`
	UpdateUsers     bool `json:"update_users"`
	DeactivateUsers bool `json:"deactivate_users"`
	DeleteUsers     bool `json:"delete_users"`
	PushGroups      bool `json:"push_groups"`
}

type groupPushConfigResponse struct {
	Selection         provisioningdomain.ProvisioningGroupSelection         `json:"selection"`
	ExplicitGroupIDs  []string                                              `json:"explicit_group_ids,omitempty"`
	DisplayNameSource provisioningdomain.ProvisioningGroupDisplayNameSource `json:"display_name_source,omitempty"`
}

type attributeMappingResponse struct {
	TargetPath    string                                 `json:"target_path"`
	SourceKind    provisioningdomain.AttributeSourceKind `json:"source_kind"`
	SourceKey     string                                 `json:"source_key,omitempty"`
	ConstantValue any                                    `json:"constant_value,omitempty"`
	ApplyOn       provisioningdomain.AttributeApplyOn    `json:"apply_on"`
	Required      bool                                   `json:"required"`
	DefaultValue  any                                    `json:"default_value,omitempty"`
}

type matchingRuleResponse struct {
	ConflictMatchAttribute string `json:"conflict_match_attribute"`
}

type deprovisionPolicyResponse struct {
	OnUnassign                         provisioningdomain.ProvisioningDeprovisionAction `json:"on_unassign"`
	OnDelete                           provisioningdomain.ProvisioningDeprovisionAction `json:"on_delete"`
	OnGroupDeletedOrUnassigned         provisioningdomain.ProvisioningDeprovisionAction `json:"on_group_deleted_or_unassigned,omitempty"`
	GracePeriodDays                    int                                              `json:"grace_period_days"`
	AccidentalDeletionCountThreshold   *int                                             `json:"accidental_deletion_count_threshold,omitempty"`
	AccidentalDeletionPercentThreshold *int                                             `json:"accidental_deletion_percent_threshold,omitempty"`
}

type taskResponse struct {
	ID            string                                    `json:"id"`
	TenantID      string                                    `json:"tenant_id"`
	ConnectionID  string                                    `json:"connection_id"`
	SourceType    provisioningdomain.ProvisioningSourceType `json:"source_type"`
	SourceID      string                                    `json:"source_id"`
	SourceVersion int64                                     `json:"source_version"`
	Operation     provisioningdomain.ProvisioningOperation  `json:"operation"`
	Status        provisioningdomain.ProvisioningTaskStatus `json:"status"`
	JobID         *string                                   `json:"job_id,omitempty"`
	LastError     *string                                   `json:"last_error,omitempty"`
	CreatedAt     time.Time                                 `json:"created_at"`
	UpdatedAt     time.Time                                 `json:"updated_at"`
	CompletedAt   *time.Time                                `json:"completed_at,omitempty"`
}

type testConnectionResponse struct {
	Reachable    bool                  `json:"reachable"`
	Capabilities *capabilitiesResponse `json:"capabilities,omitempty"`
	Error        string                `json:"error,omitempty"`
}

func toConnectionResponse(c *provisioningdomain.ProvisioningConnection) *connectionResponse {
	if c == nil {
		return nil
	}
	out := &connectionResponse{
		ApplicationID: c.ApplicationID,
		TenantID:      c.TenantID,
		Status:        c.Status,
		BaseURL:       c.BaseURL,
		Credential: credentialMetadataResponse{
			CredentialID:   c.Credential.CredentialID,
			AuthMethod:     c.Credential.AuthMethod,
			OAuth2TokenURL: c.Credential.OAuth2TokenURL,
			OAuth2ClientID: c.Credential.OAuth2ClientID,
			OAuth2Scope:    c.Credential.OAuth2Scope,
			CreatedAt:      c.Credential.CreatedAt,
			RotatedAt:      c.Credential.RotatedAt,
		},
		Capabilities: toCapabilitiesResponse(c.Capabilities),
		FeatureFlags: featureFlagsResponse{
			CreateUsers:     c.FeatureFlags.CreateUsers,
			UpdateUsers:     c.FeatureFlags.UpdateUsers,
			DeactivateUsers: c.FeatureFlags.DeactivateUsers,
			DeleteUsers:     c.FeatureFlags.DeleteUsers,
			PushGroups:      c.FeatureFlags.PushGroups,
		},
		Scope:    c.Scope,
		Matching: matchingRuleResponse{ConflictMatchAttribute: c.Matching.ConflictMatchAttribute},
		DeprovisionPolicy: deprovisionPolicyResponse{
			OnUnassign:                         c.DeprovisionPolicy.OnUnassign,
			OnDelete:                           c.DeprovisionPolicy.OnDelete,
			OnGroupDeletedOrUnassigned:         c.DeprovisionPolicy.OnGroupDeletedOrUnassigned,
			GracePeriodDays:                    c.DeprovisionPolicy.GracePeriodDays,
			AccidentalDeletionCountThreshold:   c.DeprovisionPolicy.AccidentalDeletionCountThreshold,
			AccidentalDeletionPercentThreshold: c.DeprovisionPolicy.AccidentalDeletionPercentThreshold,
		},
		RateLimitPerMinute:                c.RateLimitPerMinute,
		MaxAttempts:                       c.MaxAttempts,
		NotificationEmail:                 c.NotificationEmail,
		QuarantineAfterConsecutiveFailure: c.QuarantineAfterConsecutiveFailure,
		Health:                            c.Health,
		ConsecutiveFailureCount:           c.ConsecutiveFailureCount,
		LastFullSyncAt:                    c.LastFullSyncAt,
		QuarantinedAt:                     c.QuarantinedAt,
		QuarantineReason:                  c.QuarantineReason,
		CreatedAt:                         c.CreatedAt,
		UpdatedAt:                         c.UpdatedAt,
	}
	if gp := c.GroupPush; gp != nil {
		out.GroupPush = &groupPushConfigResponse{
			Selection: gp.Selection, ExplicitGroupIDs: gp.ExplicitGroupIDs,
			DisplayNameSource: gp.DisplayNameSource,
		}
	}
	if c.AttributeMappings != nil {
		out.AttributeMappings = make([]attributeMappingResponse, len(c.AttributeMappings))
		for i, rule := range c.AttributeMappings {
			out.AttributeMappings[i] = attributeMappingResponse{
				TargetPath: rule.TargetPath, SourceKind: rule.SourceKind, SourceKey: rule.SourceKey,
				ConstantValue: rule.ConstantValue, ApplyOn: rule.ApplyOn, Required: rule.Required,
				DefaultValue: rule.DefaultValue,
			}
		}
	}
	return out
}

func toConnectionResponses(connections []*provisioningdomain.ProvisioningConnection) []*connectionResponse {
	if connections == nil {
		return nil
	}
	out := make([]*connectionResponse, len(connections))
	for i, c := range connections {
		out[i] = toConnectionResponse(c)
	}
	return out
}

func toCapabilitiesResponse(c *provisioningdomain.ProvisioningCapabilities) *capabilitiesResponse {
	if c == nil {
		return nil
	}
	return &capabilitiesResponse{
		SupportsPatch: c.SupportsPatch, SupportsBulk: c.SupportsBulk, SupportsFilter: c.SupportsFilter,
		SupportsEtag: c.SupportsEtag, SupportsSort: c.SupportsSort, DiscoveredAt: c.DiscoveredAt,
	}
}

func toTaskResponse(t *provisioningdomain.ProvisioningTask) *taskResponse {
	if t == nil {
		return nil
	}
	return &taskResponse{
		ID:            t.ID,
		TenantID:      t.TenantID,
		ConnectionID:  t.ConnectionID,
		SourceType:    t.SourceType,
		SourceID:      t.SourceID,
		SourceVersion: t.SourceVersion,
		Operation:     t.Operation,
		Status:        t.Status,
		JobID:         t.JobID,
		LastError:     t.LastError,
		CreatedAt:     t.CreatedAt,
		UpdatedAt:     t.UpdatedAt,
		CompletedAt:   t.CompletedAt,
	}
}

func toTaskResponses(tasks []*provisioningdomain.ProvisioningTask) []*taskResponse {
	if tasks == nil {
		return nil
	}
	out := make([]*taskResponse, len(tasks))
	for i, t := range tasks {
		out[i] = toTaskResponse(t)
	}
	return out
}

func toTestConnectionResponse(r provisioningusecases.TestConnectionResult) testConnectionResponse {
	return testConnectionResponse{
		Reachable: r.Reachable, Capabilities: toCapabilitiesResponse(r.Capabilities), Error: r.Error,
	}
}
