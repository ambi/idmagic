package domain

import (
	"net/netip"
	"slices"
	"strings"
	"time"
)

// SignInAuthentication は、ポリシーが読む認証事実だけを表す。
// ACR と AMR の解釈は供給元に閉じ、認証方式を評価器へ持ち込まない。
// 各メソッドは作用を持たず、Pending は認証結果がない場合も true を返す。
type SignInAuthentication interface {
	Pending() bool
	MFAAuthenticated() bool
	SecondFactorAuthenticated() bool
	AuthenticatedAt() int64
	SteppedUpAt() int64
	// SignInRisk は一次認証の時点で算出したリスクの水準を返す。evaluated=false は
	// リスクを算出していない認証 (セッションを持たない文脈など) を表す。
	SignInRisk() (level SignInRiskLevel, evaluated bool)
}

type PolicyDecision string

const (
	PolicyAllow          PolicyDecision = "allow"
	PolicyDeny           PolicyDecision = "deny"
	PolicyStepUpRequired PolicyDecision = "step_up_required"
	// PolicyPasswordChangeRequired は、認証強度は足りているが、利用者のリスクを解消するための
	// パスワードの変更が残っていることを表す。
	PolicyPasswordChangeRequired PolicyDecision = "password_change_required"
)

// PolicyEvaluation は評価の結果。StepUpRequired のときだけ、追加認証の満たし方を
// TrustedDeviceAllowed と EnrollmentAllowed が表す。リスクの規則が追加認証を求めた
// 場合は、記憶済みの端末による省略も、その場での MFA の登録も許さない。
type PolicyEvaluation struct {
	Decision             PolicyDecision
	Reason               string
	TrustedDeviceAllowed bool
	EnrollmentAllowed    bool
}

// Configured は、アプリが独自のポリシーを持つか (有効なルールが 1 つ以上あるか) を返す。
// 持たなければテナントのデフォルトが適用される。
func (p *AppSignInPolicy) Configured() bool {
	return p != nil && Overrides(p.Rules)
}

// Overrides は、規則の並びがテナントのデフォルトを上書きするか (有効な規則が 1 つ以上あるか) を返す。
func Overrides(rules []SignInRule) bool {
	return slices.ContainsFunc(rules, func(rule SignInRule) bool { return rule.Enabled })
}

// EffectiveSignInRules は上書きモデルで実際に適用されるルール列を返す。
// アプリが独自ポリシーを持てばそれがデフォルトを完全に置換し、持たなければデフォルトを適用する。
func EffectiveSignInRules(def *TenantDefaultSignInPolicy, app *AppSignInPolicy) []SignInRule {
	if app == nil {
		return OverriddenRules(def, nil)
	}
	return OverriddenRules(def, app.Rules)
}

// OverriddenRules は、override が有効な規則を持てばそれを、持たなければテナントのデフォルトの規則を返す。
// Application と Agent のポリシーは、どちらもこの規則で実効の規則を決める。
func OverriddenRules(def *TenantDefaultSignInPolicy, override []SignInRule) []SignInRule {
	if Overrides(override) {
		return slices.Clone(override)
	}
	if def != nil {
		return slices.Clone(def.Rules)
	}
	return nil
}

// EffectivePolicyForEvaluation は上書き後の実効ルールで評価用 policy を組み立てる。ルールが無ければ nil。
func EffectivePolicyForEvaluation(def *TenantDefaultSignInPolicy, app *AppSignInPolicy) *AppSignInPolicy {
	rules := EffectiveSignInRules(def, app)
	if len(rules) == 0 {
		return nil
	}
	out := &AppSignInPolicy{Rules: rules}
	if app != nil {
		out.TenantID = app.TenantID
		out.ApplicationID = app.ApplicationID
	}
	return out
}

// TrustedDeviceAllowedByRules は、記憶済みの信頼済みデバイスで MFA 要件を満たしてよいかを
// 実効ルールから返す。MFA を要求する有効なルールが 1 つでもこれを禁じていれば false
// (「毎回 MFA」が優先される)。MFA を要求するルールが無い場合は判断の対象自体が無いので true。
func TrustedDeviceAllowedByRules(rules []SignInRule) bool {
	for i := range rules {
		rule := &rules[i]
		if rule.Enabled && rule.RequiredAuthn.Strength == RequiredAuthnMfa && !rule.TrustedDeviceAllowed() {
			return false
		}
	}
	return true
}

func MfaEnrollmentPolicyFromRules(rules []SignInRule) *MfaEnrollmentPolicy {
	for i := range rules {
		if rules[i].Enabled && rules[i].RequiredAuthn.Strength == RequiredAuthnMfa {
			return rules[i].MfaEnrollment
		}
	}
	return nil
}

// UpcomingMfaEnforcementStart は、実効ルールが now より後に MFA の強制を始めるとき、その開始日時を返す。
// 強制が既に始まっているか予定がなければ nil を返す。
func UpcomingMfaEnforcementStart(rules []SignInRule, now time.Time) *time.Time {
	policy := MfaEnrollmentPolicyFromRules(rules)
	if policy == nil || policy.EnforcementStartAt == nil || !now.Before(*policy.EnforcementStartAt) {
		return nil
	}
	start := *policy.EnforcementStartAt
	return &start
}

// EvaluateSignInPolicy はサインインポリシーを fail-closed で評価する。
// userRisk は ports.UserRiskForRules で読む。
// clientIP は許可 CIDR 条件の評価に使う。IP が空で許可 CIDR が設定されていれば拒否する。
func EvaluateSignInPolicy(
	policy *AppSignInPolicy, authn SignInAuthentication, userRisk UserRisk, clientIP string, now time.Time,
) PolicyEvaluation {
	if policy == nil {
		return PolicyEvaluation{Decision: PolicyAllow}
	}
	return EvaluateSignInRules(policy.Rules, authn, userRisk, clientIP, now)
}

// EvaluateSignInRules は、実効の規則の並びを EvaluateSignInPolicy と同じ基準で評価する。
func EvaluateSignInRules(
	rules []SignInRule, authn SignInAuthentication, userRisk UserRisk, clientIP string, now time.Time,
) PolicyEvaluation {
	if len(rules) == 0 {
		return PolicyEvaluation{Decision: PolicyAllow}
	}
	if authn == nil || authn.Pending() {
		return PolicyEvaluation{Decision: PolicyDeny, Reason: "authentication context is unavailable"}
	}
	// 拒否はどの規則のものでも追加認証より優先する。前の規則の追加認証で評価を打ち切ると、
	// 追加認証の後に後の規則の拒否を評価する経路がない呼び出し元で拒否を迂回できる。
	// パスワードの変更は追加認証の後に置く。第二要素のない変更は、漏洩したパスワードを持つ攻撃者にもできる。
	passwordChange := false
	stepUp := PolicyEvaluation{TrustedDeviceAllowed: true, EnrollmentAllowed: true}
	for _, rule := range rules {
		if !rule.Enabled || !riskConditionMet(rule, authn, userRisk) {
			continue
		}
		if rule.BlockAccess {
			return PolicyEvaluation{Decision: PolicyDeny, Reason: blockReason(rule)}
		}
		if rule.RequirePasswordChange {
			// リスクを読めないと変更で解消したかを確かめられず、変更を繰り返し求めることになる。
			if !userRisk.Evaluated {
				return PolicyEvaluation{Decision: PolicyDeny, Reason: "user risk is unavailable"}
			}
			passwordChange = true
		}
		if len(rule.Condition.NetworkAllowCIDRs) > 0 && !ClientIPAllowed(clientIP, rule.Condition.NetworkAllowCIDRs) {
			return PolicyEvaluation{Decision: PolicyDeny, Reason: "client network is not allowed"}
		}
		if reason, ok := unmetRequirement(rule, authn, now); ok {
			if stepUp.Decision == "" {
				stepUp.Decision, stepUp.Reason = PolicyStepUpRequired, reason
			}
			if rule.RiskConditioned() {
				stepUp.TrustedDeviceAllowed, stepUp.EnrollmentAllowed = false, false
			} else if rule.RequiredAuthn.Strength == RequiredAuthnMfa && !rule.TrustedDeviceAllowed() {
				stepUp.TrustedDeviceAllowed = false
			}
		}
	}
	if stepUp.Decision != "" {
		return stepUp
	}
	if passwordChange {
		return PolicyEvaluation{Decision: PolicyPasswordChangeRequired, Reason: "user risk requires a password change"}
	}
	return PolicyEvaluation{Decision: PolicyAllow}
}

func blockReason(rule SignInRule) string {
	if rule.Condition.MinUserRisk != nil {
		return "user risk is blocked"
	}
	return "sign-in risk is blocked"
}

// riskConditionMet は、規則が持つリスクの条件をすべて満たすかを返す。条件を持たない規則では true である。
// 評価していないリスクは条件を満たしたものとして扱う (fail-closed)。
func riskConditionMet(rule SignInRule, authn SignInAuthentication, userRisk UserRisk) bool {
	if minimum := rule.Condition.MinSignInRisk; minimum != nil {
		if level, evaluated := authn.SignInRisk(); evaluated && !level.AtLeast(*minimum) {
			return false
		}
	}
	minimum := rule.Condition.MinUserRisk
	return minimum == nil || !userRisk.Evaluated || userRisk.Level.AtLeast(*minimum)
}

// unmetRequirement は、規則の認証の要件のうち満たしていないものの理由を返す。
func unmetRequirement(rule SignInRule, authn SignInAuthentication, now time.Time) (string, bool) {
	if rule.RequiredAuthn.Strength == RequiredAuthnMfa && mfaEnforced(rule, now) && !mfaSatisfied(rule, authn) {
		return "mfa requirement is not satisfied", true
	}
	if rule.Condition.ReauthMaxAgeSeconds != nil {
		recent := max(authn.AuthenticatedAt(), authn.SteppedUpAt())
		if recent <= 0 || now.Unix()-recent > int64(*rule.Condition.ReauthMaxAgeSeconds) {
			return "reauth max age exceeded", true
		}
	}
	return "", false
}

// mfaEnforced は MFA の登録の猶予の適用の開始を過ぎたかを返す。リスクの規則は登録の猶予を
// 持たず常に強制する。猶予は未登録の利用者のためのもので、リスクの規則は未登録の利用者を拒否する。
func mfaEnforced(rule SignInRule, now time.Time) bool {
	if rule.RiskConditioned() {
		return true
	}
	return rule.MfaEnrollment == nil || rule.MfaEnrollment.EnforcementStartAt == nil || !now.Before(*rule.MfaEnrollment.EnforcementStartAt)
}

// mfaSatisfied は、毎回の MFA を求める規則とリスクの規則では実際の第二要素を要求する。
func mfaSatisfied(rule SignInRule, authn SignInAuthentication) bool {
	if !authn.MFAAuthenticated() {
		return false
	}
	if rule.TrustedDeviceAllowed() && !rule.RiskConditioned() {
		return true
	}
	return authn.SecondFactorAuthenticated()
}

// ClientIPAllowed は clientIP が許可 CIDR のいずれかに含まれるかを返す。
// IP が空・パース不能・ゾーン付きなら fail-closed で false。IPv4 射影の IPv6 アドレスは
// IPv4 として照合する。パースできない CIDR は読み飛ばす。
func ClientIPAllowed(clientIP string, cidrs []string) bool {
	addr, err := netip.ParseAddr(strings.TrimSpace(clientIP))
	if err != nil || addr.Zone() != "" {
		return false
	}
	addr = addr.Unmap()
	for _, entry := range cidrs {
		prefix, err := netip.ParsePrefix(entry)
		if err != nil {
			continue
		}
		prefix = prefix.Masked()
		// IPv4 射影の接頭辞 (::ffff:a.b.c.d/96 以上) は、その IPv4 部分の接頭辞として照合する。
		if prefix.Addr().Is4In6() {
			prefix = netip.PrefixFrom(prefix.Addr().Unmap(), prefix.Bits()-96)
		}
		if prefix.Contains(addr) {
			return true
		}
	}
	return false
}
