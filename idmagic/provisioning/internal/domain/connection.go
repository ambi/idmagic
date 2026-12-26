package domain

import (
	"errors"
	"fmt"
	"net/url"
	"time"

	"github.com/ambi/idmagic/idmagic/shared/spec"
)

// ValidateOutboundBaseURL enforces docs/modules/provisioning/
// ProvisioningConnection.base_url's contract: https required, no userinfo, no
// fragment, non-empty host (mirrors idmagic/shared/security/tokens_jose.ValidateJWKSURI,
// the equivalent guard for jwks_uri). It is a pure syntax check with no network
// I/O; the SSRF-relevant DNS/connect-time guard lives in the scim protocol
// package's newSafeHTTPClient (decision 2: usecases must not depend on
// a protocol adapter package, so this pure rule lives in domain instead).
func ValidateOutboundBaseURL(raw string) error {
	parsed, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("provisioning: base_url: %w", err)
	}
	if parsed.Scheme != "https" {
		return errors.New("provisioning: base_url: https is required")
	}
	if parsed.Hostname() == "" || parsed.User != nil || parsed.Fragment != "" {
		return errors.New("provisioning: base_url: invalid authority, userinfo, or fragment")
	}
	return nil
}

// ProvisioningAuthMethod is a downstream authentication method
// (docs/modules/provisioning/ models.ProvisioningAuthMethod).
type ProvisioningAuthMethod string

const (
	AuthBearerToken             ProvisioningAuthMethod = "bearer_token"
	AuthOAuth2ClientCredentials ProvisioningAuthMethod = "oauth2_client_credentials"
)

func (m ProvisioningAuthMethod) Valid() bool {
	return m == AuthBearerToken || m == AuthOAuth2ClientCredentials
}

// ProvisioningScope selects which subjects a connection provisions
// (docs/modules/provisioning/ models.ProvisioningScope).
type ProvisioningScope string

const (
	ScopeAssignedOnly ProvisioningScope = "assigned_only"
	ScopeAllUsers     ProvisioningScope = "all_users"
)

func (s ProvisioningScope) Valid() bool {
	return s == ScopeAssignedOnly || s == ScopeAllUsers
}

// ProvisioningConnectionStatus is the admin-controlled enabled/disabled toggle
// (docs/modules/provisioning/ models.ProvisioningConnectionStatus). Deletion has
// no status value; DeleteProvisioningConnection removes the row (Application precedent).
type ProvisioningConnectionStatus string

const (
	ConnectionActive   ProvisioningConnectionStatus = "active"
	ConnectionDisabled ProvisioningConnectionStatus = "disabled"
)

func (s ProvisioningConnectionStatus) Valid() bool {
	return s == ConnectionActive || s == ConnectionDisabled
}

// ProvisioningHealth is the provisioning engine's view of connection health
// (docs/modules/provisioning/ models.ProvisioningHealth).
type ProvisioningHealth string

const (
	HealthOK          ProvisioningHealth = "ok"
	HealthDegraded    ProvisioningHealth = "degraded"
	HealthQuarantined ProvisioningHealth = "quarantined"
)

func (h ProvisioningHealth) Valid() bool {
	return h == HealthOK || h == HealthDegraded || h == HealthQuarantined
}

// ProvisioningGroupSelection selects which groups push_groups targets
// (docs/modules/provisioning/ models.ProvisioningGroupSelection).
type ProvisioningGroupSelection string

const (
	GroupSelectionAssignedGroups ProvisioningGroupSelection = "assigned_groups"
	GroupSelectionExplicit       ProvisioningGroupSelection = "explicit"
)

func (s ProvisioningGroupSelection) Valid() bool {
	return s == GroupSelectionAssignedGroups || s == GroupSelectionExplicit
}

// ProvisioningGroupDisplayNameSource is which IdMagic Group attribute becomes the
// downstream `displayName` (spec/idmagic/modules/provisioning/models.tsp
// models.ProvisioningGroupDisplayNameSource). The set is closed because these are
// the attributes an IdMagic Group has; an open string would let a typo save,
// succeed, and change nothing downstream.
type ProvisioningGroupDisplayNameSource string

const (
	GroupDisplayNameSourceName        ProvisioningGroupDisplayNameSource = "name"
	GroupDisplayNameSourceDescription ProvisioningGroupDisplayNameSource = "description"
	GroupDisplayNameSourceEmail       ProvisioningGroupDisplayNameSource = "email"
)

func (s ProvisioningGroupDisplayNameSource) Valid() bool {
	return s == GroupDisplayNameSourceName ||
		s == GroupDisplayNameSourceDescription ||
		s == GroupDisplayNameSourceEmail
}

// ProvisioningFeatureFlags toggles which operations a connection may perform
// (docs/modules/provisioning/ models.ProvisioningFeatureFlags).
type ProvisioningFeatureFlags struct {
	CreateUsers     bool `json:"create_users"`
	UpdateUsers     bool `json:"update_users"`
	DeactivateUsers bool `json:"deactivate_users"`
	DeleteUsers     bool `json:"delete_users"`
	PushGroups      bool `json:"push_groups"`
}

// ProvisioningCapabilities caches discovery results from the downstream
// /ServiceProviderConfig (docs/modules/provisioning/ models.ProvisioningCapabilities).
type ProvisioningCapabilities struct {
	SupportsPatch  bool      `json:"supports_patch"`
	SupportsBulk   bool      `json:"supports_bulk"`
	SupportsFilter bool      `json:"supports_filter"`
	SupportsEtag   bool      `json:"supports_etag"`
	SupportsSort   bool      `json:"supports_sort"`
	DiscoveredAt   time.Time `json:"discovered_at"`
}

// ProvisioningConnectionCredentialMetadata is the non-secret projection of a
// connection's credential (docs/modules/provisioning/
// models.ProvisioningConnectionCredentialMetadata). It never carries the plaintext
// token/secret.
type ProvisioningConnectionCredentialMetadata struct {
	CredentialID string                 `json:"credential_id"`
	AuthMethod   ProvisioningAuthMethod `json:"auth_method"`
	// auth_method=oauth2_client_credentials が使うトークン取得の設定。いずれも
	// 秘密ではないのでこの投影に載る (秘密は client_secret だけで、それは
	// credential_secret として暗号化して保存する)。bearer_token の接続では空。
	OAuth2TokenURL string     `json:"oauth2_token_url,omitempty"`
	OAuth2ClientID string     `json:"oauth2_client_id,omitempty"`
	OAuth2Scope    string     `json:"oauth2_scope,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
	RotatedAt      *time.Time `json:"rotated_at,omitempty"`
}

// ProvisioningCredentialInput is the write-only credential RegisterProvisioningConnection
// / UpdateProvisioningConnection accept (docs/modules/provisioning/
// models.ProvisioningCredentialInput). Callers must never log or echo it back.
type ProvisioningCredentialInput struct {
	AuthMethod         ProvisioningAuthMethod
	BearerToken        string
	OAuth2TokenURL     string
	OAuth2ClientID     string
	OAuth2ClientSecret string
	OAuth2Scope        string
}

// Secret returns the credential value to store for this auth method
// (bearer_token stores the token directly; oauth2_client_credentials stores the
// client secret — the token URL/client ID are metadata kept on the connection
// itself, not modeled as a separate secret store in this scoped implementation).
func (c ProvisioningCredentialInput) Secret() string {
	if c.AuthMethod == AuthOAuth2ClientCredentials {
		return c.OAuth2ClientSecret
	}
	return c.BearerToken
}

// GroupPushConfig selects push_groups targets and display name source
// (docs/modules/provisioning/ models.GroupPushConfig).
type GroupPushConfig struct {
	Selection         ProvisioningGroupSelection         `json:"selection"`
	ExplicitGroupIDs  []string                           `json:"explicit_group_ids,omitempty"`
	DisplayNameSource ProvisioningGroupDisplayNameSource `json:"display_name_source,omitempty"`
}

// DisplayNameSourceKey is the resolved-attribute key the downstream `displayName`
// is taken from. An unset config and an unknown source both fall back to the
// Group's name: a display name is not a fail-closed decision, and refusing the
// task would let one mistyped setting stop a Group from being pushed at all.
// The nil receiver is the connection that has no GroupPushConfig yet, so callers
// do not each repeat that check.
func (c *GroupPushConfig) DisplayNameSourceKey() string {
	if c == nil || !c.DisplayNameSource.Valid() {
		return string(GroupDisplayNameSourceName)
	}
	return string(c.DisplayNameSource)
}

// ProvisioningConnection is the Provisioning module aggregate: at most
// one per Application (docs/modules/provisioning/ models.ProvisioningConnection).
type ProvisioningConnection struct {
	ApplicationID                     string                                   `json:"application_id"`
	TenantID                          string                                   `json:"tenant_id"`
	Status                            ProvisioningConnectionStatus             `json:"status"`
	BaseURL                           string                                   `json:"base_url"`
	Credential                        ProvisioningConnectionCredentialMetadata `json:"credential"`
	Capabilities                      *ProvisioningCapabilities                `json:"capabilities,omitempty"`
	FeatureFlags                      ProvisioningFeatureFlags                 `json:"feature_flags"`
	Scope                             ProvisioningScope                        `json:"scope"`
	GroupPush                         *GroupPushConfig                         `json:"group_push,omitempty"`
	AttributeMappings                 []AttributeMappingRule                   `json:"attribute_mappings"`
	Matching                          MatchingRule                             `json:"matching"`
	DeprovisionPolicy                 DeprovisionPolicy                        `json:"deprovision_policy"`
	RateLimitPerMinute                int                                      `json:"rate_limit_per_minute"`
	MaxAttempts                       int                                      `json:"max_attempts"`
	NotificationEmail                 *string                                  `json:"notification_email,omitempty"`
	QuarantineAfterConsecutiveFailure int                                      `json:"quarantine_after_consecutive_failures"`
	Health                            ProvisioningHealth                       `json:"health"`
	ConsecutiveFailureCount           int                                      `json:"consecutive_failure_count"`
	LastFullSyncAt                    *time.Time                               `json:"last_full_sync_at,omitempty"`
	QuarantinedAt                     *time.Time                               `json:"quarantined_at,omitempty"`
	QuarantineReason                  *string                                  `json:"quarantine_reason,omitempty"`
	CreatedAt                         time.Time                                `json:"created_at"`
	UpdatedAt                         time.Time                                `json:"updated_at"`
}

// CanProvision は、管理者の有効化と下流の健全性の両方が処理を許すかを返す。
func (c ProvisioningConnection) CanProvision() bool {
	return c.Status == ConnectionActive && c.Health != HealthQuarantined
}

func (c ProvisioningConnection) Validate() error {
	if c.ApplicationID == "" || c.TenantID == "" || c.BaseURL == "" {
		return errors.New("provisioning: connection application_id, tenant_id and base_url are required")
	}
	if !c.Status.Valid() {
		return errors.New("provisioning: invalid connection status")
	}
	if !c.Scope.Valid() {
		return errors.New("provisioning: invalid connection scope")
	}
	if !c.Health.Valid() {
		return errors.New("provisioning: invalid connection health")
	}
	if !c.Credential.AuthMethod.Valid() {
		return errors.New("provisioning: invalid connection credential auth method")
	}
	quarantined := c.Health == HealthQuarantined
	if quarantined != (c.QuarantinedAt != nil) {
		return errors.New("provisioning: health=quarantined must be consistent with quarantined_at")
	}
	// An empty display_name_source means unset, which resolves to the Group's
	// name. A value outside the set is refused here rather than falling back at
	// task time: a setting that saves and then changes nothing downstream is
	// indistinguishable from one that works.
	if c.GroupPush != nil && c.GroupPush.DisplayNameSource != "" && !c.GroupPush.DisplayNameSource.Valid() {
		return errors.New("provisioning: invalid group push display_name_source")
	}
	if err := c.DeprovisionPolicy.Validate(); err != nil {
		return err
	}
	for _, rule := range c.AttributeMappings {
		if err := rule.Validate(); err != nil {
			return err
		}
	}
	return nil
}

// ErrConnectionAlreadyQuarantined is returned by Quarantine when the connection's
// health is already quarantined.
var ErrConnectionAlreadyQuarantined = errors.New("provisioning: connection is already quarantined")

// ErrConnectionNotQuarantined is returned by Resume when the connection's health
// is not quarantined (ResumeProvisioningConnection requires resource.health ==
// "quarantined", docs/modules/provisioning/ interfaces.ResumeProvisioningConnection).
var ErrConnectionNotQuarantined = errors.New("provisioning: connection is not quarantined")

// Quarantine stops task generation for the connection: consecutive failures
// or the accidental deletion guard exceeded a threshold
// (docs/modules/provisioning/ events.ConnectionQuarantined).
func (c *ProvisioningConnection) Quarantine(reason string, now time.Time) error {
	if c.Health == HealthQuarantined {
		return ErrConnectionAlreadyQuarantined
	}
	now = now.UTC()
	// reason は連携先が返したエラー文であり、利用者の入力ではない。長すぎることを
	// 理由に隔離そのものを失敗させると、健全性の記録が失われる方が高くつくので、
	// 拒否せずここで切り詰める。
	reason = spec.TruncateChars(reason, spec.LengthQuarantineReason)
	c.Health, c.QuarantinedAt, c.QuarantineReason, c.UpdatedAt = HealthQuarantined, &now, &reason, now
	return nil
}

// Resume clears quarantine and resets the consecutive failure counter
// (docs/modules/provisioning/ interfaces.ResumeProvisioningConnection,
// events.ProvisioningConnectionQuarantineCleared).
func (c *ProvisioningConnection) Resume(now time.Time) error {
	if c.Health != HealthQuarantined {
		return ErrConnectionNotQuarantined
	}
	c.Health, c.QuarantinedAt, c.QuarantineReason, c.ConsecutiveFailureCount, c.UpdatedAt = HealthOK, nil, nil, 0, now.UTC()
	return nil
}
