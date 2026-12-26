package usecases

import (
	"context"
	"errors"
	"net/netip"
	"slices"
	"strings"
	"time"

	"github.com/ambi/idmagic/idmagic/shared/spec"
	policydomain "github.com/ambi/idmagic/idmagic/signinpolicy/domain"
	policyports "github.com/ambi/idmagic/idmagic/signinpolicy/ports"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

var (
	ErrApplicationNotFound = errors.New("application not found")
	ErrInvalidSignInPolicy = errors.New("invalid application sign-in policy")
	ErrPolicyDenied        = errors.New("application sign-in policy denied access")
	ErrPolicyStepUp        = errors.New("application sign-in policy requires step-up")
)

type SignInPolicyDeps struct {
	AppRepo     policyports.ApplicationLookup
	PolicyRepo  policyports.SignInPolicyRepository
	DefaultRepo policyports.DefaultSignInPolicyRepository
	Emit        func(spec.DomainEvent)
}

type UpdateSignInPolicyInput struct {
	CheckCurrent  func(*policydomain.AppSignInPolicy) error
	ActorUserID   string
	ApplicationID string
	Rules         []policydomain.SignInRule
	Now           time.Time
}

func EmptySignInPolicy(tenantID, applicationID string, now time.Time) *policydomain.AppSignInPolicy {
	at := now
	return &policydomain.AppSignInPolicy{
		TenantID: tenantID, ApplicationID: applicationID, Rules: []policydomain.SignInRule{}, CreatedAt: at, UpdatedAt: at,
	}
}

func GetSignInPolicy(ctx context.Context, deps SignInPolicyDeps, applicationID string) (*policydomain.AppSignInPolicy, error) {
	tenantID := tenantports.TenantID(ctx)
	if err := ensureApplicationExists(ctx, deps.AppRepo, tenantID, applicationID); err != nil {
		return nil, err
	}
	if deps.PolicyRepo == nil {
		return EmptySignInPolicy(tenantID, applicationID, time.Time{}), nil
	}
	policy, err := deps.PolicyRepo.Get(ctx, tenantID, applicationID)
	if err != nil {
		return nil, err
	}
	if policy == nil {
		return EmptySignInPolicy(tenantID, applicationID, time.Time{}), nil
	}
	if policy.Rules == nil {
		policy.Rules = []policydomain.SignInRule{}
	}
	return policy, nil
}

func UpdateSignInPolicy(ctx context.Context, deps SignInPolicyDeps, in UpdateSignInPolicyInput) (*policydomain.AppSignInPolicy, error) {
	tenantID := tenantports.TenantID(ctx)
	if err := ensureApplicationExists(ctx, deps.AppRepo, tenantID, in.ApplicationID); err != nil {
		return nil, err
	}
	rules := slices.Clone(in.Rules)
	if err := ValidateSignInPolicyRulesAt(rules, in.Now); err != nil {
		return nil, err
	}
	now := adminNow(in.Now)
	policy := &policydomain.AppSignInPolicy{
		TenantID: tenantID, ApplicationID: in.ApplicationID, Rules: rules, CreatedAt: now, UpdatedAt: now,
	}
	if deps.PolicyRepo != nil {
		var err error
		policy, err = deps.PolicyRepo.Update(ctx, tenantID, in.ApplicationID, func(existing *policydomain.AppSignInPolicy) (*policydomain.AppSignInPolicy, error) {
			if in.CheckCurrent != nil {
				current := existing
				if current == nil {
					current = EmptySignInPolicy(tenantID, in.ApplicationID, time.Time{})
				}
				if err := in.CheckCurrent(current); err != nil {
					return nil, err
				}
			}
			if existing != nil && !existing.CreatedAt.IsZero() {
				policy.CreatedAt = existing.CreatedAt
			}
			return policy, nil
		})
		if err != nil {
			return nil, err
		}
	}
	emit(deps.Emit, &policydomain.AppSignInPolicyUpdated{
		At: policy.UpdatedAt, TenantID: tenantID, ActorUserID: in.ActorUserID, ApplicationID: in.ApplicationID,
	})
	return policy, nil
}

// EmptyDefaultSignInPolicy は未設定テナントの空のデフォルトポリシーを返す。
func EmptyDefaultSignInPolicy(tenantID string, now time.Time) *policydomain.TenantDefaultSignInPolicy {
	at := now
	return &policydomain.TenantDefaultSignInPolicy{
		TenantID: tenantID, Rules: []policydomain.SignInRule{}, CreatedAt: at, UpdatedAt: at,
	}
}

// GetDefaultSignInPolicy はテナントデフォルト sign-in policy を取得する。未設定なら空ルールを返す。
func GetDefaultSignInPolicy(ctx context.Context, deps SignInPolicyDeps) (*policydomain.TenantDefaultSignInPolicy, error) {
	tenantID := tenantports.TenantID(ctx)
	if deps.DefaultRepo == nil {
		return EmptyDefaultSignInPolicy(tenantID, time.Time{}), nil
	}
	policy, err := deps.DefaultRepo.Get(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	if policy == nil {
		return EmptyDefaultSignInPolicy(tenantID, time.Time{}), nil
	}
	if policy.Rules == nil {
		policy.Rules = []policydomain.SignInRule{}
	}
	return policy, nil
}

type UpdateDefaultSignInPolicyInput struct {
	CheckCurrent func(*policydomain.TenantDefaultSignInPolicy) error
	ActorUserID  string
	Rules        []policydomain.SignInRule
	Now          time.Time
}

// UpdateDefaultSignInPolicy はテナントデフォルト sign-in policy を置き換える。
// 空 rules で保存すればデフォルトは allow-all に戻る。
func UpdateDefaultSignInPolicy(ctx context.Context, deps SignInPolicyDeps, in UpdateDefaultSignInPolicyInput) (*policydomain.TenantDefaultSignInPolicy, error) {
	tenantID := tenantports.TenantID(ctx)
	rules := slices.Clone(in.Rules)
	if err := ValidateSignInPolicyRulesAt(rules, in.Now); err != nil {
		return nil, err
	}
	now := adminNow(in.Now)
	policy := &policydomain.TenantDefaultSignInPolicy{
		TenantID: tenantID, Rules: rules, CreatedAt: now, UpdatedAt: now,
	}
	if deps.DefaultRepo != nil {
		var err error
		policy, err = deps.DefaultRepo.Update(ctx, tenantID, func(existing *policydomain.TenantDefaultSignInPolicy) (*policydomain.TenantDefaultSignInPolicy, error) {
			if in.CheckCurrent != nil {
				current := existing
				if current == nil {
					current = EmptyDefaultSignInPolicy(tenantID, time.Time{})
				}
				if err := in.CheckCurrent(current); err != nil {
					return nil, err
				}
			}
			if existing != nil && !existing.CreatedAt.IsZero() {
				policy.CreatedAt = existing.CreatedAt
			}
			return policy, nil
		})
		if err != nil {
			return nil, err
		}
	}
	emit(deps.Emit, &policydomain.TenantDefaultSignInPolicyUpdated{
		At: policy.UpdatedAt, TenantID: tenantID, ActorUserID: in.ActorUserID,
	})
	return policy, nil
}

// サインインポリシーの評価は入力だけで決まる計算なので、公開パッケージの domain に置く。
// ここではモジュールの内部の呼び出し側のために同じ名前で参照できるようにする。
var (
	EffectiveSignInRules         = policydomain.EffectiveSignInRules
	EffectivePolicyForEvaluation = policydomain.EffectivePolicyForEvaluation
	TrustedDeviceAllowedByRules  = policydomain.TrustedDeviceAllowedByRules
	MfaEnrollmentPolicyFromRules = policydomain.MfaEnrollmentPolicyFromRules
	UpcomingMfaEnforcementStart  = policydomain.UpcomingMfaEnforcementStart
)

// signInSettings は 1 ポリシー分の設定を強度比較のために平坦化した表現。
// UI は常に単一ルールを書き込むため、有効な最初のルールから読み取る。
type signInSettings struct {
	requireMfa         bool
	allowTrustedDevice bool
	reauth             *int
	cidrs              []string
}

func settingsFromRules(rules []policydomain.SignInRule) signInSettings {
	for _, rule := range rules {
		if !rule.Enabled || rule.RiskConditioned() {
			continue
		}
		return signInSettings{
			requireMfa:         rule.RequiredAuthn.Strength == policydomain.RequiredAuthnMfa,
			allowTrustedDevice: rule.TrustedDeviceAllowed(),
			reauth:             rule.Condition.ReauthMaxAgeSeconds,
			cidrs:              rule.Condition.NetworkAllowCIDRs,
		}
	}
	return signInSettings{}
}

// AppPolicyWeakerThanDefault はアプリ独自ポリシーがデフォルトより弱いかを返す (UI 警告用)。
// アプリが独自ポリシーを持たなければ (=デフォルトを適用) 常に false。弱さは認証強度・再認証時間・
// 許可ネットワークの 3 項目のいずれかで判定する。
func AppPolicyWeakerThanDefault(def *policydomain.TenantDefaultSignInPolicy, app *policydomain.AppSignInPolicy) bool {
	return app != nil && rulesWeakerThanDefault(def, app.Rules)
}

// rulesWeakerThanDefault は、上書きの規則がデフォルトより弱いかを返す。有効な規則がなければデフォルトを
// 適用するので false である。
func rulesWeakerThanDefault(def *policydomain.TenantDefaultSignInPolicy, override []policydomain.SignInRule) bool {
	if !policydomain.Overrides(override) {
		return false
	}
	var defSettings signInSettings
	if def != nil {
		defSettings = settingsFromRules(def.Rules)
	}
	appSettings := settingsFromRules(override)

	// 認証強度: デフォルトが MFA 必須なのにアプリがそうでない。
	if defSettings.requireMfa && !appSettings.requireMfa {
		return true
	}
	// 記憶済みデバイスによる充足: デフォルトが毎回 MFA を求めるのにアプリが許している。
	if defSettings.requireMfa && appSettings.requireMfa &&
		!defSettings.allowTrustedDevice && appSettings.allowTrustedDevice {
		return true
	}
	// 再認証時間: デフォルトに上限があるのにアプリが未設定、または上限を延ばしている。
	if defSettings.reauth != nil {
		if appSettings.reauth == nil || *appSettings.reauth > *defSettings.reauth {
			return true
		}
	}
	// リスクの処置: 二つのリスクの水準のどれかの組で、デフォルトより軽い処置しか課さない。
	levels := []policydomain.SignInRiskLevel{
		policydomain.SignInRiskNone, policydomain.SignInRiskLow, policydomain.SignInRiskMedium, policydomain.SignInRiskHigh,
	}
	for _, signIn := range levels {
		for _, user := range levels {
			if riskActionAt(override, signIn, user) < riskActionAt(defRules(def), signIn, user) {
				return true
			}
		}
	}
	// 許可ネットワーク: デフォルトが制限しているのにアプリが未制限、またはデフォルト外を許可する。
	if len(defSettings.cidrs) > 0 {
		if len(appSettings.cidrs) == 0 {
			return true
		}
		for _, entry := range appSettings.cidrs {
			if !slices.Contains(defSettings.cidrs, entry) {
				return true
			}
		}
	}
	return false
}

// riskAction はリスクの規則が課す処置の強さ。
type riskAction int

const (
	riskActionNone riskAction = iota
	riskActionMfa
	riskActionPasswordChange
	riskActionBlock
)

// riskActionAt は、サインインのリスクが signIn、利用者のリスクが user のときに、有効なリスクの規則が課す
// 最も強い処置を返す。
func riskActionAt(rules []policydomain.SignInRule, signIn, user policydomain.SignInRiskLevel) riskAction {
	met := func(level policydomain.SignInRiskLevel, minimum *policydomain.SignInRiskLevel) bool {
		return minimum == nil || level.AtLeast(*minimum)
	}
	action := riskActionNone
	for _, rule := range rules {
		if !rule.Enabled || !rule.RiskConditioned() ||
			!met(signIn, rule.Condition.MinSignInRisk) || !met(user, rule.Condition.MinUserRisk) {
			continue
		}
		switch {
		case rule.BlockAccess:
			action = max(action, riskActionBlock)
		case rule.RequirePasswordChange:
			action = max(action, riskActionPasswordChange)
		case rule.RequiredAuthn.Strength == policydomain.RequiredAuthnMfa:
			action = max(action, riskActionMfa)
		}
	}
	return action
}

func defRules(def *policydomain.TenantDefaultSignInPolicy) []policydomain.SignInRule {
	if def == nil {
		return nil
	}
	return def.Rules
}

func ValidateSignInPolicyRulesAt(rules []policydomain.SignInRule, now time.Time) error {
	seen := map[string]struct{}{}
	for i := range rules {
		r := &rules[i]
		r.RuleID = strings.TrimSpace(r.RuleID)
		r.Name = strings.TrimSpace(r.Name)
		if r.RequiredAuthn.Strength == "" {
			r.RequiredAuthn.Strength = policydomain.RequiredAuthnPassword
		}
		if r.RuleID == "" {
			id, err := spec.NewUUIDv4()
			if err != nil {
				return err
			}
			r.RuleID = id
		}
		if _, ok := seen[r.RuleID]; ok {
			return ErrInvalidSignInPolicy
		}
		seen[r.RuleID] = struct{}{}
		if r.Name == "" {
			return ErrInvalidSignInPolicy
		}
		if !r.RequiredAuthn.Strength.Valid() {
			return ErrInvalidSignInPolicy
		}
		cidrs, err := normalizeCIDRs(r.Condition.NetworkAllowCIDRs)
		if err != nil {
			return err
		}
		r.Condition.NetworkAllowCIDRs = cidrs
		if r.Condition.ReauthMaxAgeSeconds != nil && *r.Condition.ReauthMaxAgeSeconds <= 0 {
			return ErrInvalidSignInPolicy
		}
		for _, minimum := range []*policydomain.SignInRiskLevel{r.Condition.MinSignInRisk, r.Condition.MinUserRisk} {
			if minimum != nil && !minimum.ValidCondition() {
				return ErrInvalidSignInPolicy
			}
		}
		if r.RequirePasswordChange && (r.Condition.MinUserRisk == nil || r.BlockAccess ||
			r.RequiredAuthn.Strength != policydomain.RequiredAuthnMfa) {
			return ErrInvalidSignInPolicy
		}
		if r.BlockAccess && !r.RiskConditioned() {
			return ErrInvalidSignInPolicy
		}
		if r.MfaEnrollment != nil {
			if r.RequiredAuthn.Strength != policydomain.RequiredAuthnMfa || r.RiskConditioned() ||
				r.MfaEnrollment.EnforcementStartAt == nil ||
				r.MfaEnrollment.GracePeriodSeconds == nil ||
				*r.MfaEnrollment.GracePeriodSeconds <= 0 {
				return ErrInvalidSignInPolicy
			}
			if !now.IsZero() && r.MfaEnrollment.EnforcementStartAt.Before(now) {
				return ErrInvalidSignInPolicy
			}
		}
	}
	return nil
}

// normalizeCIDRs は許可 CIDR を検証・正規化する。空要素は無視し、パースできない値は拒否する。
func normalizeCIDRs(raw []string) ([]string, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	out := make([]string, 0, len(raw))
	for _, entry := range raw {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		prefix, err := netip.ParsePrefix(entry)
		if err != nil {
			return nil, ErrInvalidSignInPolicy
		}
		out = append(out, prefix.Masked().String())
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}

type (
	PolicyDecision   = policydomain.PolicyDecision
	PolicyEvaluation = policydomain.PolicyEvaluation
)

const (
	PolicyAllow          = policydomain.PolicyAllow
	PolicyDeny           = policydomain.PolicyDeny
	PolicyStepUpRequired = policydomain.PolicyStepUpRequired
)

func ensureApplicationExists(ctx context.Context, repo policyports.ApplicationLookup, tenantID, applicationID string) error {
	if repo == nil {
		return ErrApplicationNotFound
	}
	exists, err := repo.ApplicationExists(ctx, tenantID, applicationID)
	if err != nil {
		return err
	}
	if !exists {
		return ErrApplicationNotFound
	}
	return nil
}
