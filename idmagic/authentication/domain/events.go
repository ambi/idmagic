package domain

import (
	"time"

	"github.com/ambi/idmagic/idmagic/shared/spec"
)

type UserAuthenticated struct {
	At       time.Time `json:"-"`
	TenantID string    `json:"tenantId"`
	UserID   string    `json:"userId"`
	AMR      []string  `json:"amr"`
	// 産業標準の optional 属性 (後方互換: 既存 payload は破壊しない)。
	// 平文のまま持つ。hash / truncate はしない。
	SessionID         string `json:"sessionId,omitempty"`
	ClientID          string `json:"clientId,omitempty"`
	ACR               string `json:"acr,omitempty"`
	IP                string `json:"ip,omitempty"`
	UserAgent         string `json:"userAgent,omitempty"`
	CountryCode       string `json:"countryCode,omitempty"`
	DeviceFingerprint string `json:"deviceFingerprint,omitempty"`
	// RiskLevel と RiskSignals は一次認証の時点で算出したサインインのリスク。
	// リスクを算出しない経路では省く。
	RiskLevel   string   `json:"riskLevel,omitempty"`
	RiskSignals []string `json:"riskSignals,omitempty"`
}

func (e *UserAuthenticated) EventType() string { return "UserAuthenticated" }

// SignInRiskDetected は一次認証の成功の時点で none でないリスクを算出したことを記録する。
// サインインポリシーで拒否されたサインインも、UserAuthenticated なしにこのイベントで残る。
type SignInRiskDetected struct {
	At          time.Time `json:"-"`
	TenantID    string    `json:"tenantId"`
	UserID      string    `json:"userId"`
	SessionID   string    `json:"sessionId"`
	RiskLevel   string    `json:"riskLevel"`
	RiskSignals []string  `json:"riskSignals"`
	IP          string    `json:"ip,omitempty"`
	CountryCode string    `json:"countryCode,omitempty"`
	UserAgent   string    `json:"userAgent,omitempty"`
}

func (e *SignInRiskDetected) EventType() string     { return "SignInRiskDetected" }
func (e *SignInRiskDetected) OccurredAt() time.Time { return e.At }
func (e *UserAuthenticated) OccurredAt() time.Time  { return e.At }

type AuthenticationFailed struct {
	At       time.Time `json:"-"`
	TenantID string    `json:"tenantId"`
	Username string    `json:"username"`
	Reason   string    `json:"reason"`
	// 平文のまま持つ。hash / truncate はしない。
	SessionID         string `json:"sessionId,omitempty"`
	ClientID          string `json:"clientId,omitempty"`
	IP                string `json:"ip,omitempty"`
	UserAgent         string `json:"userAgent,omitempty"`
	CountryCode       string `json:"countryCode,omitempty"`
	DeviceFingerprint string `json:"deviceFingerprint,omitempty"`
}

func (e *AuthenticationFailed) EventType() string     { return "AuthenticationFailed" }
func (e *AuthenticationFailed) OccurredAt() time.Time { return e.At }

type LoginThrottled struct {
	At                time.Time `json:"-"`
	TenantID          string    `json:"tenantId"`
	Kind              string    `json:"kind"`
	KeyHash           string    `json:"keyHash"`
	RetryAfterSeconds int       `json:"retryAfterSeconds"`
}

func (e *LoginThrottled) EventType() string     { return "LoginThrottled" }
func (e *LoginThrottled) OccurredAt() time.Time { return e.At }

type AuthenticationEventAggregated struct {
	At        time.Time `json:"-"`
	TenantID  string    `json:"tenantId"`
	Kind      string    `json:"kind"` // failed_login | throttled | mfa_failed
	BucketKey string    `json:"bucketKey"`
	KeyHash   string    `json:"keyHash"`
	Count     int       `json:"count"`
	FirstSeen time.Time `json:"firstSeen"`
	LastSeen  time.Time `json:"lastSeen"`
	TopKeys   []string  `json:"topKeys"`
}

func (e *AuthenticationEventAggregated) EventType() string     { return "AuthenticationEventAggregated" }
func (e *AuthenticationEventAggregated) OccurredAt() time.Time { return e.At }

type MfaChallengeIssued struct {
	At          time.Time            `json:"-"`
	TenantID    string               `json:"tenantId"`
	UserID      string               `json:"userId"`
	FactorTypes []spec.MfaFactorType `json:"factorTypes"`
	SessionID   string               `json:"sessionId,omitempty"`
}

func (e *MfaChallengeIssued) EventType() string     { return "MfaChallengeIssued" }
func (e *MfaChallengeIssued) OccurredAt() time.Time { return e.At }

type MfaChallengeSucceeded struct {
	At         time.Time          `json:"-"`
	TenantID   string             `json:"tenantId"`
	UserID     string             `json:"userId"`
	FactorType spec.MfaFactorType `json:"factorType"`
	SessionID  string             `json:"sessionId,omitempty"`
}

func (e *MfaChallengeSucceeded) EventType() string     { return "MfaChallengeSucceeded" }
func (e *MfaChallengeSucceeded) OccurredAt() time.Time { return e.At }

type MfaChallengeFailed struct {
	At         time.Time          `json:"-"`
	TenantID   string             `json:"tenantId"`
	UserID     string             `json:"userId,omitempty"`
	FactorType spec.MfaFactorType `json:"factorType"`
	SessionID  string             `json:"sessionId,omitempty"`
}

func (e *MfaChallengeFailed) EventType() string     { return "MfaChallengeFailed" }
func (e *MfaChallengeFailed) OccurredAt() time.Time { return e.At }

type BackupCodeConsumed struct {
	At             time.Time `json:"-"`
	TenantID       string    `json:"tenantId"`
	UserID         string    `json:"userId"`
	RemainingCount *int      `json:"remainingCount,omitempty"`
}

func (e *BackupCodeConsumed) EventType() string     { return "BackupCodeConsumed" }
func (e *BackupCodeConsumed) OccurredAt() time.Time { return e.At }

type FederatedAuthenticated struct {
	At        time.Time `json:"-"`
	TenantID  string    `json:"tenantId"`
	UserID    string    `json:"userId"`
	Provider  string    `json:"provider"`
	SessionID string    `json:"sessionId,omitempty"`
}

func (e *FederatedAuthenticated) EventType() string     { return "FederatedAuthenticated" }
func (e *FederatedAuthenticated) OccurredAt() time.Time { return e.At }

type SessionImpersonationStarted struct {
	At           time.Time `json:"-"`
	TenantID     string    `json:"tenantId"`
	ActorUserID  string    `json:"actorUserId"`
	TargetUserID string    `json:"targetUserId"`
	SessionID    string    `json:"sessionId"`
}

func (e *SessionImpersonationStarted) EventType() string     { return "SessionImpersonationStarted" }
func (e *SessionImpersonationStarted) OccurredAt() time.Time { return e.At }

type SessionImpersonationEnded struct {
	At           time.Time `json:"-"`
	TenantID     string    `json:"tenantId"`
	ActorUserID  string    `json:"actorUserId"`
	TargetUserID string    `json:"targetUserId"`
	SessionID    string    `json:"sessionId"`
}

func (e *SessionImpersonationEnded) EventType() string     { return "SessionImpersonationEnded" }
func (e *SessionImpersonationEnded) OccurredAt() time.Time { return e.At }

type PasswordChanged struct {
	At       time.Time `json:"-"`
	TenantID string    `json:"tenantId"`
	UserID   string    `json:"userId"`
}

func (e *PasswordChanged) EventType() string     { return "PasswordChanged" }
func (e *PasswordChanged) OccurredAt() time.Time { return e.At }

type PasswordResetRequested struct {
	At        time.Time `json:"-"`
	TenantID  string    `json:"tenantId"`
	EmailHash string    `json:"emailHash"`
}

func (e *PasswordResetRequested) EventType() string     { return "PasswordResetRequested" }
func (e *PasswordResetRequested) OccurredAt() time.Time { return e.At }

// EmailSent は、パスワードのリセットのメールを送信境界へ渡した結果である。送信境界は
// フェイルオープンなので、送信の失敗は Delivered だけに現れる。IdManagement も同じ
// ワイヤ表現（TypeSpec の EmailSent）で自分の送信を記録する。
type EmailSent struct {
	At        time.Time `json:"-"`
	ToHash    string    `json:"toHash"`
	Purpose   string    `json:"purpose"`
	Delivered bool      `json:"delivered"`
}

func (e *EmailSent) EventType() string     { return "EmailSent" }
func (e *EmailSent) OccurredAt() time.Time { return e.At }

type MfaFactorEnrolled struct {
	At         time.Time          `json:"-"`
	TenantID   string             `json:"tenantId"`
	UserID     string             `json:"userId"`
	FactorType spec.MfaFactorType `json:"factorType"`
}

func (e *MfaFactorEnrolled) EventType() string     { return "MfaFactorEnrolled" }
func (e *MfaFactorEnrolled) OccurredAt() time.Time { return e.At }

type MfaFactorRemoved struct {
	At         time.Time          `json:"-"`
	TenantID   string             `json:"tenantId"`
	UserID     string             `json:"userId"`
	FactorType spec.MfaFactorType `json:"factorType"`
}

func (e *MfaFactorRemoved) EventType() string     { return "MfaFactorRemoved" }
func (e *MfaFactorRemoved) OccurredAt() time.Time { return e.At }

type WebAuthnCredentialRegistered struct {
	At       time.Time `json:"-"`
	TenantID string    `json:"tenantId"`
	UserID   string    `json:"userId"`
}

func (e *WebAuthnCredentialRegistered) EventType() string     { return "WebAuthnCredentialRegistered" }
func (e *WebAuthnCredentialRegistered) OccurredAt() time.Time { return e.At }

type WebAuthnCredentialRemoved struct {
	At       time.Time `json:"-"`
	TenantID string    `json:"tenantId"`
	UserID   string    `json:"userId"`
}

func (e *WebAuthnCredentialRemoved) EventType() string     { return "WebAuthnCredentialRemoved" }
func (e *WebAuthnCredentialRemoved) OccurredAt() time.Time { return e.At }

type RecoveryCodesGenerated struct {
	At       time.Time `json:"-"`
	TenantID string    `json:"tenantId"`
	UserID   string    `json:"userId"`
	Count    int       `json:"count"`
}

func (e *RecoveryCodesGenerated) EventType() string     { return "RecoveryCodesGenerated" }
func (e *RecoveryCodesGenerated) OccurredAt() time.Time { return e.At }

type RecoveryCodesRevoked struct {
	At       time.Time `json:"-"`
	TenantID string    `json:"tenantId"`
	UserID   string    `json:"userId"`
}

func (e *RecoveryCodesRevoked) EventType() string     { return "RecoveryCodesRevoked" }
func (e *RecoveryCodesRevoked) OccurredAt() time.Time { return e.At }

type StepUpRequested struct {
	At        time.Time `json:"-"`
	TenantID  string    `json:"tenantId"`
	UserID    string    `json:"userId"`
	SessionID string    `json:"sessionId"`
}

func (e *StepUpRequested) EventType() string     { return "StepUpRequested" }
func (e *StepUpRequested) OccurredAt() time.Time { return e.At }

type StepUpCompleted struct {
	At        time.Time `json:"-"`
	TenantID  string    `json:"tenantId"`
	UserID    string    `json:"userId"`
	SessionID string    `json:"sessionId"`
	Method    string    `json:"method"`
}

func (e *StepUpCompleted) EventType() string     { return "StepUpCompleted" }
func (e *StepUpCompleted) OccurredAt() time.Time { return e.At }

type SessionEnded struct {
	At          time.Time             `json:"-"`
	TenantID    string                `json:"tenantId"`
	UserID      string                `json:"userId"`
	SessionID   string                `json:"sessionId"`
	ActorUserID string                `json:"actorUserId"`
	Reason      spec.SessionEndReason `json:"reason"`
	AllSessions bool                  `json:"allSessions,omitempty"`
}

func (e *SessionEnded) EventType() string     { return "SessionEnded" }
func (e *SessionEnded) OccurredAt() time.Time { return e.At }

type MfaEnrollmentRequiredEvent struct {
	At        time.Time `json:"-"`
	TenantID  string    `json:"tenantId"`
	UserID    string    `json:"userId"`
	SessionID string    `json:"sessionId"`
	BypassID  string    `json:"bypassId"`
	Deadline  time.Time `json:"deadline"`
}

func (e *MfaEnrollmentRequiredEvent) EventType() string     { return "MfaEnrollmentRequired" }
func (e *MfaEnrollmentRequiredEvent) OccurredAt() time.Time { return e.At }

type MfaEnrollmentCompleted struct {
	At         time.Time `json:"-"`
	TenantID   string    `json:"tenantId"`
	UserID     string    `json:"userId"`
	SessionID  string    `json:"sessionId"`
	FactorType string    `json:"factorType"`
}

func (e *MfaEnrollmentCompleted) EventType() string     { return "MfaEnrollmentCompleted" }
func (e *MfaEnrollmentCompleted) OccurredAt() time.Time { return e.At }

type MfaEnrollmentBypassIssued struct {
	At          time.Time `json:"-"`
	TenantID    string    `json:"tenantId"`
	ActorUserID string    `json:"actorUserId"`
	UserID      string    `json:"userId"`
	BypassID    string    `json:"bypassId"`
	ExpiresAt   time.Time `json:"expiresAt"`
}

func (e *MfaEnrollmentBypassIssued) EventType() string     { return "MfaEnrollmentBypassIssued" }
func (e *MfaEnrollmentBypassIssued) OccurredAt() time.Time { return e.At }

type MfaEnrollmentBypassConsumed struct {
	At        time.Time `json:"-"`
	TenantID  string    `json:"tenantId"`
	UserID    string    `json:"userId"`
	BypassID  string    `json:"bypassId"`
	SessionID string    `json:"sessionId"`
}

func (e *MfaEnrollmentBypassConsumed) EventType() string     { return "MfaEnrollmentBypassConsumed" }
func (e *MfaEnrollmentBypassConsumed) OccurredAt() time.Time { return e.At }

type MfaEnrollmentBypassRevoked struct {
	At          time.Time `json:"-"`
	TenantID    string    `json:"tenantId"`
	ActorUserID string    `json:"actorUserId"`
	UserID      string    `json:"userId"`
	BypassID    string    `json:"bypassId"`
}

func (e *MfaEnrollmentBypassRevoked) EventType() string     { return "MfaEnrollmentBypassRevoked" }
func (e *MfaEnrollmentBypassRevoked) OccurredAt() time.Time { return e.At }

type MfaEnrollmentBypassExpired struct {
	At       time.Time `json:"-"`
	TenantID string    `json:"tenantId"`
	UserID   string    `json:"userId"`
	BypassID string    `json:"bypassId"`
}

func (e *MfaEnrollmentBypassExpired) EventType() string     { return "MfaEnrollmentBypassExpired" }
func (e *MfaEnrollmentBypassExpired) OccurredAt() time.Time { return e.At }

// AuthenticatorResetRequested / AuthenticatorResetCompleted は管理者による認証器
// リセット (第 2 層) の監査イベント。

type AuthenticatorResetRequested struct {
	At          time.Time                       `json:"-"`
	TenantID    string                          `json:"tenantId"`
	ActorUserID string                          `json:"actorUserId"`
	UserID      string                          `json:"userId"`
	Targets     []spec.AuthenticatorResetTarget `json:"targets"`
}

func (e *AuthenticatorResetRequested) EventType() string     { return "AuthenticatorResetRequested" }
func (e *AuthenticatorResetRequested) OccurredAt() time.Time { return e.At }

type AuthenticatorResetCompleted struct {
	At                   time.Time                       `json:"-"`
	TenantID             string                          `json:"tenantId"`
	ActorUserID          string                          `json:"actorUserId"`
	UserID               string                          `json:"userId"`
	Targets              []spec.AuthenticatorResetTarget `json:"targets"`
	MfaEnrolled          bool                            `json:"mfaEnrolled"`
	ReenrollmentRequired bool                            `json:"reenrollmentRequired"`
}

func (e *AuthenticatorResetCompleted) EventType() string     { return "AuthenticatorResetCompleted" }
func (e *AuthenticatorResetCompleted) OccurredAt() time.Time { return e.At }
