package domain

import "time"

type AgentWorkloadBindingUpdated struct {
	At            time.Time `json:"-"`
	TenantID      string    `json:"tenantId"`
	TrustBundleID string    `json:"trustBundleId"`
	BindingID     string    `json:"bindingId"`
	AgentID       string    `json:"agentId"`
}

func (e *AgentWorkloadBindingUpdated) EventType() string     { return "AgentWorkloadBindingUpdated" }
func (e *AgentWorkloadBindingUpdated) OccurredAt() time.Time { return e.At }

type WorkloadTrustBundleConfigured struct {
	At            time.Time `json:"-"`
	TenantID      string    `json:"tenantId"`
	TrustBundleID string    `json:"trustBundleId"`
	Issuer        string    `json:"issuer"`
}

func (e *WorkloadTrustBundleConfigured) EventType() string     { return "WorkloadTrustBundleConfigured" }
func (e *WorkloadTrustBundleConfigured) OccurredAt() time.Time { return e.At }

type WorkloadTrustBundleUpdated struct {
	At            time.Time `json:"-"`
	TenantID      string    `json:"tenantId"`
	TrustBundleID string    `json:"trustBundleId"`
}

func (e *WorkloadTrustBundleUpdated) EventType() string     { return "WorkloadTrustBundleUpdated" }
func (e *WorkloadTrustBundleUpdated) OccurredAt() time.Time { return e.At }

type WorkloadTrustBundleDisabled struct {
	At            time.Time `json:"-"`
	TenantID      string    `json:"tenantId"`
	TrustBundleID string    `json:"trustBundleId"`
}

func (e *WorkloadTrustBundleDisabled) EventType() string     { return "WorkloadTrustBundleDisabled" }
func (e *WorkloadTrustBundleDisabled) OccurredAt() time.Time { return e.At }

type WorkloadTrustBundleEnabled struct {
	At            time.Time `json:"-"`
	TenantID      string    `json:"tenantId"`
	TrustBundleID string    `json:"trustBundleId"`
}

func (e *WorkloadTrustBundleEnabled) EventType() string     { return "WorkloadTrustBundleEnabled" }
func (e *WorkloadTrustBundleEnabled) OccurredAt() time.Time { return e.At }

type WorkloadTrustBundleDeleted struct {
	At            time.Time `json:"-"`
	TenantID      string    `json:"tenantId"`
	TrustBundleID string    `json:"trustBundleId"`
}

func (e *WorkloadTrustBundleDeleted) EventType() string     { return "WorkloadTrustBundleDeleted" }
func (e *WorkloadTrustBundleDeleted) OccurredAt() time.Time { return e.At }

type WorkloadTrustBundleJWKSRefreshed struct {
	At            time.Time `json:"-"`
	TenantID      string    `json:"tenantId"`
	TrustBundleID string    `json:"trustBundleId"`
	Reachable     bool      `json:"reachable"`
}

func (e *WorkloadTrustBundleJWKSRefreshed) EventType() string {
	return "WorkloadTrustBundleJWKSRefreshed"
}
func (e *WorkloadTrustBundleJWKSRefreshed) OccurredAt() time.Time { return e.At }

type AgentWorkloadBindingCreated struct {
	At            time.Time `json:"-"`
	TenantID      string    `json:"tenantId"`
	TrustBundleID string    `json:"trustBundleId"`
	BindingID     string    `json:"bindingId"`
	AgentID       string    `json:"agentId"`
}

func (e *AgentWorkloadBindingCreated) EventType() string     { return "AgentWorkloadBindingCreated" }
func (e *AgentWorkloadBindingCreated) OccurredAt() time.Time { return e.At }

type AgentWorkloadBindingDisabled struct {
	At        time.Time `json:"-"`
	TenantID  string    `json:"tenantId"`
	BindingID string    `json:"bindingId"`
}

func (e *AgentWorkloadBindingDisabled) EventType() string     { return "AgentWorkloadBindingDisabled" }
func (e *AgentWorkloadBindingDisabled) OccurredAt() time.Time { return e.At }

type AgentWorkloadBindingEnabled struct {
	At        time.Time `json:"-"`
	TenantID  string    `json:"tenantId"`
	BindingID string    `json:"bindingId"`
}

func (e *AgentWorkloadBindingEnabled) EventType() string     { return "AgentWorkloadBindingEnabled" }
func (e *AgentWorkloadBindingEnabled) OccurredAt() time.Time { return e.At }

type AgentWorkloadBindingDeleted struct {
	At        time.Time `json:"-"`
	TenantID  string    `json:"tenantId"`
	BindingID string    `json:"bindingId"`
}

func (e *AgentWorkloadBindingDeleted) EventType() string     { return "AgentWorkloadBindingDeleted" }
func (e *AgentWorkloadBindingDeleted) OccurredAt() time.Time { return e.At }

// WorkloadTokenExchanged は外部 attestation の検証を通過し、束縛先 Agent の資格情報として
// idmagic token を発行したことを表す。OAuth2 の token-exchange usecase が
// 実際の発行成功後に emit する (検証成功だけでは emit しない)。
type WorkloadTokenExchanged struct {
	At            time.Time `json:"-"`
	TenantID      string    `json:"tenantId"`
	TrustBundleID string    `json:"trustBundleId"`
	BindingID     string    `json:"bindingId"`
	AgentID       string    `json:"agentId"`
	Audience      string    `json:"audience"`
	// Subject と Issuer は検証した主体である (VerifiedWorkloadSubject)。
	Subject string `json:"subject"`
	Issuer  string `json:"issuer,omitempty"`
}

func (e *WorkloadTokenExchanged) EventType() string     { return "WorkloadTokenExchanged" }
func (e *WorkloadTokenExchanged) OccurredAt() time.Time { return e.At }

// AttestationUsage は外部 attestation token を何の検証に使ったかである。
type AttestationUsage string

const (
	// AttestationUsageTokenExchange は Token Exchange の subject_token の検証である。
	AttestationUsageTokenExchange AttestationUsage = "token_exchange"
	// AttestationUsageClientAuthentication は spiffe_jwt と federated_jwt のクライアントアサーションの検証である。
	AttestationUsageClientAuthentication AttestationUsage = "client_authentication"
)

// WorkloadAttestationRejected は外部 attestation token の検証が fail-closed で拒否
// されたことを表す。TrustBundleID は issuer が登録済みだった場合のみ設定する。
type WorkloadAttestationRejected struct {
	At            time.Time        `json:"-"`
	TenantID      string           `json:"tenantId"`
	Reason        string           `json:"reason"`
	TrustBundleID string           `json:"trustBundleId,omitempty"`
	Usage         AttestationUsage `json:"usage"`
	// Subject と Issuer は検証した主体である (VerifiedWorkloadSubject)。署名を検証できなければ、
	// 誰でも書ける値なので空にする。
	Subject string `json:"subject,omitempty"`
	Issuer  string `json:"issuer,omitempty"`
}

func (e *WorkloadAttestationRejected) EventType() string     { return "WorkloadAttestationRejected" }
func (e *WorkloadAttestationRejected) OccurredAt() time.Time { return e.At }

// WorkloadClientAuthenticated は spiffe_jwt または federated_jwt のクライアントがワークロードの
// トークンで認証したことを表す。OAuth2 が WorkloadIdentity の検証の後 (spiffe_jwt では jti の
// 再生の確認の後) に emit する (WorkloadTokenExchanged と同じく、検証の成功だけでは emit しない)。
type WorkloadClientAuthenticated struct {
	At            time.Time `json:"-"`
	TenantID      string    `json:"tenantId"`
	TrustBundleID string    `json:"trustBundleId"`
	BindingID     string    `json:"bindingId"`
	AgentID       string    `json:"agentId"`
	ClientID      string    `json:"clientId"`
	// AuthMethod は spiffe_jwt か federated_jwt である。
	AuthMethod string `json:"authMethod"`
	// Subject は検証したトークンの sub である。spiffe_jwt では SPIFFE ID である。
	Subject string `json:"subject"`
	// Issuer は一致を確かめた発行者である (VerifiedWorkloadSubject)。
	Issuer string `json:"issuer,omitempty"`
}

func (e *WorkloadClientAuthenticated) EventType() string     { return "WorkloadClientAuthenticated" }
func (e *WorkloadClientAuthenticated) OccurredAt() time.Time { return e.At }

type WAGAgentLinkCreated struct {
	At          time.Time `json:"-"`
	TenantID    string    `json:"tenantId"`
	ProviderID  string    `json:"providerId"`
	AgentLinkID string    `json:"agentLinkId"`
	AgentID     string    `json:"agentId"`
}

func (e *WAGAgentLinkCreated) EventType() string     { return "WAGAgentLinkCreated" }
func (e *WAGAgentLinkCreated) OccurredAt() time.Time { return e.At }

type WAGAgentLinkUpdated struct {
	At          time.Time `json:"-"`
	TenantID    string    `json:"tenantId"`
	ProviderID  string    `json:"providerId"`
	AgentLinkID string    `json:"agentLinkId"`
	AgentID     string    `json:"agentId,omitempty"`
	Enabled     bool      `json:"enabled"`
}

func (e *WAGAgentLinkUpdated) EventType() string     { return "WAGAgentLinkUpdated" }
func (e *WAGAgentLinkUpdated) OccurredAt() time.Time { return e.At }

type WAGAgentLinkDeleted struct {
	At          time.Time `json:"-"`
	TenantID    string    `json:"tenantId"`
	ProviderID  string    `json:"providerId"`
	AgentLinkID string    `json:"agentLinkId"`
	AgentID     string    `json:"agentId,omitempty"`
}

func (e *WAGAgentLinkDeleted) EventType() string     { return "WAGAgentLinkDeleted" }
func (e *WAGAgentLinkDeleted) OccurredAt() time.Time { return e.At }
