// Package spec: 仕様の Go バインディング。
//
// 仕様本体（language-agnostic）は spec/**/*.tsp と spec/ の Markdown。
// 本ファイルはランタイム検証のための Go バインディングで、仕様を変更したら合わせて
// 更新する。
package spec

// DelegationMode は TypeSpec の同名の列挙の Go バインディングである。
// 値の導出は OAuth2 が所有し、ここにはワイヤ語彙だけを置く。
type DelegationMode string

const (
	DelegationModeDirect     DelegationMode = "direct"
	DelegationModeAutonomous DelegationMode = "autonomous"
	DelegationModeOnBehalfOf DelegationMode = "on_behalf_of"
)

// ===============================================================
// TypeSpec の enum を Go の typed string で表す。
// ワイヤ形式は TypeSpec の宣言と同じ snake_case。
// ===============================================================

type ClientType string

const (
	ClientPublic       ClientType = "public"
	ClientConfidential ClientType = "confidential"
)

func (c ClientType) Valid() bool { return c == ClientPublic || c == ClientConfidential }

type GrantType string

const (
	GrantAuthorizationCode GrantType = "authorization_code"
	GrantRefreshToken      GrantType = "refresh_token"
	GrantClientCredentials GrantType = "client_credentials"
	GrantDeviceCode        GrantType = "urn:ietf:params:oauth:grant-type:device_code"
	GrantTokenExchange     GrantType = "urn:ietf:params:oauth:grant-type:token-exchange"
	GrantCiba              GrantType = "urn:openid:params:grant-type:ciba"
	// GrantJWTBearer は RFC 7523 の認可グラント、GrantJWTDPoP は DPoP に束縛した JWT の認可グラントである。
	GrantJWTBearer GrantType = "urn:ietf:params:oauth:grant-type:jwt-bearer"
	GrantJWTDPoP   GrantType = "urn:ietf:params:oauth:grant-type:jwt-dpop"
)

func (g GrantType) Valid() bool {
	switch g {
	case GrantAuthorizationCode, GrantRefreshToken, GrantClientCredentials, GrantDeviceCode,
		GrantTokenExchange, GrantCiba, GrantJWTBearer, GrantJWTDPoP:
		return true
	}
	return false
}

type ResponseType string

const ResponseTypeCode ResponseType = "code"

func (r ResponseType) Valid() bool { return r == ResponseTypeCode }

type CodeChallengeMethod string

const CodeChallengeMethodS256 CodeChallengeMethod = "S256"

func (c CodeChallengeMethod) Valid() bool { return c == CodeChallengeMethodS256 }

type MfaFactorType string

const (
	MfaFactorTOTP     MfaFactorType = "totp"
	MfaFactorWebAuthn MfaFactorType = "webauthn"
	MfaFactorHWK      MfaFactorType = "hwk"
	MfaFactorSWK      MfaFactorType = "swk"
)

func (m MfaFactorType) Valid() bool {
	switch m {
	case MfaFactorTOTP, MfaFactorWebAuthn, MfaFactorHWK, MfaFactorSWK:
		return true
	}
	return false
}

// AuthenticatorResetTarget は管理者による認証器リセット が
// 対象にできる要素。
type AuthenticatorResetTarget string

const (
	AuthenticatorResetTotp         AuthenticatorResetTarget = "totp"
	AuthenticatorResetWebauthn     AuthenticatorResetTarget = "webauthn"
	AuthenticatorResetRecoveryCode AuthenticatorResetTarget = "recovery_code"
)

func (a AuthenticatorResetTarget) Valid() bool {
	switch a {
	case AuthenticatorResetTotp, AuthenticatorResetWebauthn, AuthenticatorResetRecoveryCode:
		return true
	}
	return false
}

// WebAuthnTransport は authenticator の接続方式のヒント (WebAuthn Level 3 §5.8.4)。
type WebAuthnTransport string

const (
	WebAuthnTransportUSB      WebAuthnTransport = "usb"
	WebAuthnTransportNFC      WebAuthnTransport = "nfc"
	WebAuthnTransportBLE      WebAuthnTransport = "ble"
	WebAuthnTransportInternal WebAuthnTransport = "internal"
	WebAuthnTransportHybrid   WebAuthnTransport = "hybrid"
)

// ===============================================================
// 状態機械 (SCL state_machines)
// ===============================================================

type AuthorizationCodeFlowState string

const (
	AuthFlowReceived              AuthorizationCodeFlowState = "received"
	AuthFlowAuthenticationPending AuthorizationCodeFlowState = "authentication_pending"
	AuthFlowAuthenticated         AuthorizationCodeFlowState = "authenticated"
	AuthFlowConsentPending        AuthorizationCodeFlowState = "consent_pending"
	AuthFlowConsented             AuthorizationCodeFlowState = "consented"
	AuthFlowCodeIssued            AuthorizationCodeFlowState = "code_issued"
	AuthFlowExchanged             AuthorizationCodeFlowState = "exchanged"
	AuthFlowRejected              AuthorizationCodeFlowState = "rejected"
	AuthFlowExpired               AuthorizationCodeFlowState = "expired"
)

func (s AuthorizationCodeFlowState) Valid() bool {
	switch s {
	case AuthFlowReceived, AuthFlowAuthenticationPending, AuthFlowAuthenticated,
		AuthFlowConsentPending, AuthFlowConsented, AuthFlowCodeIssued,
		AuthFlowExchanged, AuthFlowRejected, AuthFlowExpired:
		return true
	}
	return false
}

type AuthorizationCodeRecordState string

const (
	AuthCodeRecordIssued   AuthorizationCodeRecordState = "issued"
	AuthCodeRecordRedeemed AuthorizationCodeRecordState = "redeemed"
	AuthCodeRecordExpired  AuthorizationCodeRecordState = "expired"
)

func (s AuthorizationCodeRecordState) Valid() bool {
	switch s {
	case AuthCodeRecordIssued, AuthCodeRecordRedeemed, AuthCodeRecordExpired:
		return true
	}
	return false
}

// SessionEndReason は LoginSession 終了の理由。self_revoke / admin_revoke は
// 明示的なセッション失効、それ以外は自動失効・ライフサイクル起因。
type SessionEndReason string

const (
	SessionEndLogout         SessionEndReason = "logout"
	SessionEndIdle           SessionEndReason = "idle"
	SessionEndAbsolute       SessionEndReason = "absolute"
	SessionEndSelfRevoke     SessionEndReason = "self_revoke"
	SessionEndAdminRevoke    SessionEndReason = "admin_revoke"
	SessionEndPasswordChange SessionEndReason = "password_change"
	SessionEndMfaChange      SessionEndReason = "mfa_change"
	SessionEndOther          SessionEndReason = "other"
)

func (r SessionEndReason) Valid() bool {
	switch r {
	case SessionEndLogout, SessionEndIdle, SessionEndAbsolute, SessionEndSelfRevoke,
		SessionEndAdminRevoke, SessionEndPasswordChange, SessionEndMfaChange, SessionEndOther:
		return true
	}
	return false
}

// WithdrawsTokens は、この理由の終了が、セッションで発行したリフレッシュトークンも失効させるかを返す。
// 期限と主体の状態による終了は、利用者や管理者がアクセスを止めた操作ではないので、トークンに触れない。
func (r SessionEndReason) WithdrawsTokens() bool {
	switch r {
	case SessionEndLogout, SessionEndSelfRevoke, SessionEndAdminRevoke, SessionEndPasswordChange, SessionEndMfaChange:
		return true
	case SessionEndIdle, SessionEndAbsolute, SessionEndOther:
		return false
	}
	return false
}

// TrustedDeviceRevokeReason は信頼済みデバイスの失効理由。self_revoke は本人の
// 明示的な失効、それ以外は資格情報の変更・管理操作・アカウント状態の変化に伴う一括失効。
type TrustedDeviceRevokeReason string

const (
	TrustedDeviceSelfRevoke      TrustedDeviceRevokeReason = "self_revoke"
	TrustedDevicePasswordChange  TrustedDeviceRevokeReason = "password_change"
	TrustedDeviceMfaChange       TrustedDeviceRevokeReason = "mfa_change"
	TrustedDeviceAdminRevoke     TrustedDeviceRevokeReason = "admin_revoke"
	TrustedDeviceAccountDisabled TrustedDeviceRevokeReason = "account_disabled"
	TrustedDeviceSessionRevoke   TrustedDeviceRevokeReason = "session_revoke"
)

func (r TrustedDeviceRevokeReason) Valid() bool {
	switch r {
	case TrustedDeviceSelfRevoke, TrustedDevicePasswordChange, TrustedDeviceMfaChange,
		TrustedDeviceAdminRevoke, TrustedDeviceAccountDisabled, TrustedDeviceSessionRevoke:
		return true
	}
	return false
}

type DeviceCodeFlowState string

const (
	DeviceFlowIssued          DeviceCodeFlowState = "issued"
	DeviceFlowUserCodeEntered DeviceCodeFlowState = "user_code_entered"
	DeviceFlowApproved        DeviceCodeFlowState = "approved"
	DeviceFlowDenied          DeviceCodeFlowState = "denied"
	DeviceFlowExchanged       DeviceCodeFlowState = "exchanged"
	DeviceFlowExpired         DeviceCodeFlowState = "expired"
)

func (s DeviceCodeFlowState) Valid() bool {
	switch s {
	case DeviceFlowIssued, DeviceFlowUserCodeEntered,
		DeviceFlowApproved, DeviceFlowDenied, DeviceFlowExchanged, DeviceFlowExpired:
		return true
	}
	return false
}

// ApprovalRequestState represents the lifecycle of a human approval request.
type ApprovalRequestState string

const (
	ApprovalPending  ApprovalRequestState = "pending"
	ApprovalApproved ApprovalRequestState = "approved"
	ApprovalDenied   ApprovalRequestState = "denied"
	ApprovalExpired  ApprovalRequestState = "expired"
	ApprovalConsumed ApprovalRequestState = "consumed"
)

func (s ApprovalRequestState) Valid() bool {
	switch s {
	case ApprovalPending, ApprovalApproved, ApprovalDenied, ApprovalExpired, ApprovalConsumed:
		return true
	}
	return false
}

// レスポンスモード（authorize エンドポイントから redirect_uri に code を運ぶ方式）
type ResponseMode string

const (
	ResponseModeQuery    ResponseMode = "query"
	ResponseModeFormPost ResponseMode = "form_post"
)

func (r ResponseMode) Valid() bool { return r == ResponseModeQuery || r == ResponseModeFormPost }

// SenderConstraint は DPoP / mTLS による proof-of-possession トークン拘束。
type SenderConstraintType string

const (
	SenderConstraintDPoP SenderConstraintType = "dpop"
	SenderConstraintMTLS SenderConstraintType = "mtls"
)

// AgentStatus / AgentKind / UserStatus / RequiredAction / AttributeType / AttrVisibility は
// idmanagement/domain へ移設した。
// TenantStatus は tenancy/domain へ移設した。
