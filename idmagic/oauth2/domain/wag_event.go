package domain

import "time"

type WorkloadAuthorizationGrantExchanged struct {
	At              time.Time `json:"-"`
	TenantID        string    `json:"tenantId"`
	ProviderID      string    `json:"providerId,omitempty"`
	AgentLinkID     string    `json:"agentLinkId,omitempty"`
	AgentID         string    `json:"agentId,omitempty"`
	SubjectID       string    `json:"workloadSubjectId,omitempty"`
	ExternalSubject string    `json:"externalSubject,omitempty"`
	Resource        string    `json:"resource,omitempty"`
	Scopes          []string  `json:"scopes,omitempty"`
	Outcome         string    `json:"outcome"`
	Reason          string    `json:"reason,omitempty"`
	JTI             string    `json:"jti,omitempty"`
}

func (e *WorkloadAuthorizationGrantExchanged) EventType() string {
	return "WorkloadAuthorizationGrantExchanged"
}

func (e *WorkloadAuthorizationGrantExchanged) OccurredAt() time.Time { return e.At }
