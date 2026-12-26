package domain

import (
	"slices"
	"time"
)

// RequiredAuthnStrength はサインインポリシーが要求する認証強度。制約された選択肢を
// 内部の acr / amr へ写像する。Password は追加要求なし、Mfa は第二要素必須。
type RequiredAuthnStrength string

const (
	RequiredAuthnPassword RequiredAuthnStrength = "password"
	RequiredAuthnMfa      RequiredAuthnStrength = "mfa"
)

func (s RequiredAuthnStrength) Valid() bool {
	switch s {
	case RequiredAuthnPassword, RequiredAuthnMfa:
		return true
	}
	return false
}

// RequiredAuthnLevel は Application sign-in policy が要求する認証強度 (制約された選択肢)。
type RequiredAuthnLevel struct {
	Strength RequiredAuthnStrength `json:"strength"`
}

// AccessCondition は Application sign-in policy の静的条件。初期実装で実際に評価できる
// 構造化条件のみを持つ。旧 network / device の自由入力は廃止した。
type AccessCondition struct {
	// NetworkAllowCIDRs は許可するクライアント IP の CIDR 一覧。空なら制限なし。
	NetworkAllowCIDRs   []string `json:"network_allow_cidrs,omitempty"`
	ReauthMaxAgeSeconds *int     `json:"reauth_max_age_seconds,omitempty"`
	// MinSignInRisk は規則を適用するサインインのリスクの最小の水準。nil はすべての
	// サインインに適用する (既存の規則の意味)。
	MinSignInRisk *SignInRiskLevel `json:"min_sign_in_risk,omitempty"`
	// MinUserRisk は規則を適用する利用者のリスクの最小の水準。MinSignInRisk と両方を持つ規則は、
	// 両方を満たすときだけ適用する。
	MinUserRisk *SignInRiskLevel `json:"min_user_risk,omitempty"`
}

// SignInRiskLevel は、一次認証の時点で算出したサインインのリスクと、利用者のリスクに共通の水準。
// 信号と理由の種類は Authentication が持ち、ポリシーは水準だけを比べる。
type SignInRiskLevel string

const (
	SignInRiskNone   SignInRiskLevel = "none"
	SignInRiskLow    SignInRiskLevel = "low"
	SignInRiskMedium SignInRiskLevel = "medium"
	SignInRiskHigh   SignInRiskLevel = "high"
)

// rank は水準の順序を返す。未知の値は最も高い水準として扱い、壊れた値で規則を
// 読み飛ばさない (fail-closed)。
func (l SignInRiskLevel) rank() int {
	switch l {
	case SignInRiskNone:
		return 0
	case SignInRiskLow:
		return 1
	case SignInRiskMedium:
		return 2
	default:
		return 3
	}
}

// AtLeast は l が minimum 以上の水準かを返す。
func (l SignInRiskLevel) AtLeast(minimum SignInRiskLevel) bool { return l.rank() >= minimum.rank() }

// ValidCondition は規則の条件として指定できる水準 (low、medium、high) かを返す。
func (l SignInRiskLevel) ValidCondition() bool {
	switch l {
	case SignInRiskLow, SignInRiskMedium, SignInRiskHigh:
		return true
	}
	return false
}

// SignInRule は Application sign-in policy の 1 ルール。
type SignInRule struct {
	RuleID        string               `json:"rule_id"`
	Name          string               `json:"name"`
	Enabled       bool                 `json:"enabled"`
	RequiredAuthn RequiredAuthnLevel   `json:"required_authn"`
	Condition     AccessCondition      `json:"condition"`
	MfaEnrollment *MfaEnrollmentPolicy `json:"mfa_enrollment,omitempty"`
	// AllowTrustedDevice は required_authn=Mfa のとき、記憶済みの信頼済みデバイス
	// (amr に tdev) で MFA 要件を満たしてよいかどうか。nil は既定の true と読む:
	// この列を知らずに保存された既存ルールが、暗黙に「毎回 MFA」へ倒れないようにする。
	// テナントが信頼済みデバイスを有効にしていなければ、そもそも発行も評価もされない。
	AllowTrustedDevice *bool `json:"allow_trusted_device,omitempty"`
	// BlockAccess は規則を適用したら追加認証の機会を与えずに拒否する。
	// RiskConditioned の規則だけに指定できる。
	BlockAccess bool `json:"block_access,omitempty"`
	// RequirePasswordChange は規則を適用したら、第二要素の後にパスワードの変更を求める。
	// Condition.MinUserRisk を持ち MFA を求める規則だけに指定できる。変更が利用者のリスクを
	// 解消するので、規則は変更の後に条件から外れる。
	RequirePasswordChange bool `json:"require_password_change,omitempty"`
}

// RiskConditioned は、サインインのリスクか利用者のリスクを条件にした規則かを返す。
func (r SignInRule) RiskConditioned() bool {
	return r.Condition.MinSignInRisk != nil || r.Condition.MinUserRisk != nil
}

// UserRisk は、評価の時点で読んだ利用者のリスクである。ゼロ値は読めなかったことを表し、評価器は
// 条件を満たしたものとして扱う (fail-closed)。
type UserRisk struct {
	Level     SignInRiskLevel
	Evaluated bool
}

// ReadsUserRisk は、有効な規則が利用者のリスクを条件にしているかを返す。
func ReadsUserRisk(rules []SignInRule) bool {
	return slices.ContainsFunc(rules, func(rule SignInRule) bool { return rule.Enabled && rule.Condition.MinUserRisk != nil })
}

// TrustedDeviceAllowed は AllowTrustedDevice のゼロ値 (nil) を既定の true として読む。
func (r SignInRule) TrustedDeviceAllowed() bool {
	return r.AllowTrustedDevice == nil || *r.AllowTrustedDevice
}

type MfaEnrollmentPolicy struct {
	EnforcementStartAt *time.Time `json:"enforcement_start_at,omitempty"`
	GracePeriodSeconds *int       `json:"grace_period_seconds,omitempty"`
	AllowAdminBypass   bool       `json:"allow_admin_bypass"`
}

// AppSignInPolicy は Application ごとの federation 開始条件。
// 設定されるとテナントデフォルトを上書き (置換) する。
type AppSignInPolicy struct {
	TenantID      string       `json:"tenant_id"`
	ApplicationID string       `json:"application_id"`
	Rules         []SignInRule `json:"rules"`
	CreatedAt     time.Time    `json:"created_at"`
	UpdatedAt     time.Time    `json:"updated_at"`
}

// TenantDefaultSignInPolicy はテナントデフォルトの federation 開始条件。
// 有効な上書きを持たない Application と IdMagic 自身のサインインに適用する。
type TenantDefaultSignInPolicy struct {
	TenantID  string       `json:"tenant_id"`
	Rules     []SignInRule `json:"rules"`
	CreatedAt time.Time    `json:"created_at"`
	UpdatedAt time.Time    `json:"updated_at"`
}

// AgentSignInPolicy は、ユーザーが Agent に代理を任せるサインインの条件。
// 有効な規則を持つとテナントデフォルトを上書き (置換) する。
type AgentSignInPolicy struct {
	TenantID  string       `json:"tenant_id"`
	AgentID   string       `json:"agent_id"`
	Rules     []SignInRule `json:"rules"`
	CreatedAt time.Time    `json:"created_at"`
	UpdatedAt time.Time    `json:"updated_at"`
}

// AgentSignInPolicyUpdated は Agent の sign-in policy を更新した event。
type AgentSignInPolicyUpdated struct {
	At          time.Time `json:"-"`
	TenantID    string    `json:"tenantId"`
	ActorUserID string    `json:"actorUserId"`
	AgentID     string    `json:"agentId"`
}

func (e *AgentSignInPolicyUpdated) EventType() string     { return "AgentSignInPolicyUpdated" }
func (e *AgentSignInPolicyUpdated) OccurredAt() time.Time { return e.At }

// AppSignInPolicyUpdated は Application の sign-in policy を更新した event。
type AppSignInPolicyUpdated struct {
	At            time.Time `json:"-"`
	TenantID      string    `json:"tenantId"`
	ActorUserID   string    `json:"actorUserId"`
	ApplicationID string    `json:"applicationId"`
}

func (e *AppSignInPolicyUpdated) EventType() string     { return "AppSignInPolicyUpdated" }
func (e *AppSignInPolicyUpdated) OccurredAt() time.Time { return e.At }

// TenantDefaultSignInPolicyUpdated はテナント既定 sign-in policy を更新した event。
type TenantDefaultSignInPolicyUpdated struct {
	At          time.Time `json:"-"`
	TenantID    string    `json:"tenantId"`
	ActorUserID string    `json:"actorUserId"`
}

func (e *TenantDefaultSignInPolicyUpdated) EventType() string {
	return "TenantDefaultSignInPolicyUpdated"
}
func (e *TenantDefaultSignInPolicyUpdated) OccurredAt() time.Time { return e.At }
