package domain

import "time"

// 以下は UpstreamOAuth のドメインイベントである。トークン、本文、URL のパスとクエリを載せない
// (REQ-UPSTREAMOAUTH-015)。

// UpstreamRevocation の値。
const (
	UpstreamRevocationSucceeded     = "succeeded"
	UpstreamRevocationFailed        = "failed"
	UpstreamRevocationNotConfigured = "not_configured"
)

type UpstreamOAuthConnectorCreated struct {
	At          time.Time `json:"-"`
	TenantID    string    `json:"tenantId"`
	ConnectorID string    `json:"connectorId"`
}

func (e *UpstreamOAuthConnectorCreated) EventType() string     { return "UpstreamOAuthConnectorCreated" }
func (e *UpstreamOAuthConnectorCreated) OccurredAt() time.Time { return e.At }

type UpstreamOAuthConnectorUpdated struct {
	At          time.Time       `json:"-"`
	TenantID    string          `json:"tenantId"`
	ConnectorID string          `json:"connectorId"`
	Status      ConnectorStatus `json:"status"`
}

func (e *UpstreamOAuthConnectorUpdated) EventType() string     { return "UpstreamOAuthConnectorUpdated" }
func (e *UpstreamOAuthConnectorUpdated) OccurredAt() time.Time { return e.At }

type UpstreamOAuthConnectorDeleted struct {
	At          time.Time `json:"-"`
	TenantID    string    `json:"tenantId"`
	ConnectorID string    `json:"connectorId"`
}

func (e *UpstreamOAuthConnectorDeleted) EventType() string     { return "UpstreamOAuthConnectorDeleted" }
func (e *UpstreamOAuthConnectorDeleted) OccurredAt() time.Time { return e.At }

type UpstreamOAuthConnectionLinked struct {
	At          time.Time `json:"-"`
	TenantID    string    `json:"tenantId"`
	ConnectorID string    `json:"connectorId"`
	UserID      string    `json:"userId"`
}

func (e *UpstreamOAuthConnectionLinked) EventType() string     { return "UpstreamOAuthConnectionLinked" }
func (e *UpstreamOAuthConnectionLinked) OccurredAt() time.Time { return e.At }

type UpstreamOAuthConnectionLinkFailed struct {
	At          time.Time `json:"-"`
	TenantID    string    `json:"tenantId"`
	ConnectorID string    `json:"connectorId"`
	UserID      string    `json:"userId"`
}

func (e *UpstreamOAuthConnectionLinkFailed) EventType() string {
	return "UpstreamOAuthConnectionLinkFailed"
}
func (e *UpstreamOAuthConnectionLinkFailed) OccurredAt() time.Time { return e.At }

type UpstreamOAuthConnectionUnlinked struct {
	At                 time.Time `json:"-"`
	TenantID           string    `json:"tenantId"`
	ConnectorID        string    `json:"connectorId"`
	UserID             string    `json:"userId"`
	UpstreamRevocation string    `json:"upstreamRevocation"`
}

func (e *UpstreamOAuthConnectionUnlinked) EventType() string {
	return "UpstreamOAuthConnectionUnlinked"
}
func (e *UpstreamOAuthConnectionUnlinked) OccurredAt() time.Time { return e.At }

type UpstreamOAuthConnectionReauthorizationRequired struct {
	At          time.Time `json:"-"`
	TenantID    string    `json:"tenantId"`
	ConnectorID string    `json:"connectorId"`
	UserID      string    `json:"userId"`
}

func (e *UpstreamOAuthConnectionReauthorizationRequired) EventType() string {
	return "UpstreamOAuthConnectionReauthorizationRequired"
}
func (e *UpstreamOAuthConnectionReauthorizationRequired) OccurredAt() time.Time { return e.At }

type UpstreamOAuthExecutionPerformed struct {
	At             time.Time `json:"-"`
	TenantID       string    `json:"tenantId"`
	ConnectorID    string    `json:"connectorId"`
	UserID         string    `json:"userId"`
	AgentID        string    `json:"agentId"`
	RuleID         string    `json:"ruleId"`
	Method         string    `json:"method"`
	Origin         string    `json:"origin"`
	UpstreamStatus int       `json:"upstreamStatus"`
}

func (e *UpstreamOAuthExecutionPerformed) EventType() string {
	return "UpstreamOAuthExecutionPerformed"
}
func (e *UpstreamOAuthExecutionPerformed) OccurredAt() time.Time { return e.At }

type UpstreamOAuthExecutionDenied struct {
	At          time.Time `json:"-"`
	TenantID    string    `json:"tenantId"`
	ConnectorID string    `json:"connectorId"`
	UserID      string    `json:"userId,omitempty"`
	AgentID     string    `json:"agentId,omitempty"`
	Reason      string    `json:"reason"`
}

func (e *UpstreamOAuthExecutionDenied) EventType() string     { return "UpstreamOAuthExecutionDenied" }
func (e *UpstreamOAuthExecutionDenied) OccurredAt() time.Time { return e.At }
