package domain

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/ambi/idmagic/idmagic/authentication/internal/password/common_passwords"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

type PasswordPolicyViolation string

const (
	ViolationTooShort PasswordPolicyViolation = "too_short"
	ViolationTooLong  PasswordPolicyViolation = "too_long"
	ViolationBreached PasswordPolicyViolation = "breached"
	// ViolationContainsIdentifier は、本人の識別子か製品名を含むことを表す。
	ViolationContainsIdentifier PasswordPolicyViolation = "contains_identifier"
	// ViolationCommon は、同梱の辞書にあることを表す。
	ViolationCommon PasswordPolicyViolation = "common"
)

const (
	productName = "idmagic"
	// 短い識別子は無関係なパスワードにも現れるので照合しない。
	minMatchedIdentifierLength = 4
)

// 設定 API と同じ製品共通の既定値を参照する。パスワードの検証と期限の判定は
// Authentication が所有し、テナントの上書きと既定値の定義は Tenancy が持つ。
const (
	PasswordPolicyMinLength    = tenancydomain.PasswordPolicyMinLength
	PasswordPolicyMaxLength    = tenancydomain.PasswordPolicyMaxLength
	PasswordPolicyHistoryDepth = tenancydomain.PasswordPolicyHistoryDepth
	PasswordPolicyMaxAgeDays   = tenancydomain.PasswordPolicyMaxAgeDays
)

type PasswordPolicyResult struct {
	OK         bool
	Violations []PasswordPolicyViolation
}

// DefaultPasswordPolicySnapshot returns the thresholds that apply with no override.
func DefaultPasswordPolicySnapshot() PasswordPolicySnapshot {
	return PasswordPolicySnapshot{
		MinLength:    PasswordPolicyMinLength,
		MaxLength:    PasswordPolicyMaxLength,
		HistoryDepth: PasswordPolicyHistoryDepth,
		MaxAgeDays:   PasswordPolicyMaxAgeDays,
	}
}

// PolicyForTenant applies the tenant's override to the global defaults. A nil
// tenant gets the global defaults: failing a login or a password change over a
// policy lookup would be out of proportion, and the defaults are never weaker
// than an override.
func PolicyForTenant(tenant *tenancydomain.Tenant) PasswordPolicySnapshot {
	return ResolvePasswordPolicy(tenant, DefaultPasswordPolicySnapshot())
}

// ValidatePassword evaluates against the global defaults, for paths that do not
// need the tenant policy (such as the weak re-check on the login path).
//
// Length counts UTF-8 code points (runes). The TypeScript side counts UTF-16
// code units, so the two differ on surrogates; they agree for the ASCII demo
// passwords.
func ValidatePassword(plain string) PasswordPolicyResult {
	return ValidatePasswordWith(plain, DefaultPasswordPolicySnapshot())
}

// ValidatePasswordWith evaluates against tenant-resolved thresholds, for the
// paths that apply the policy in full such as change-password and
// reset-password.
func ValidatePasswordWith(plain string, snap PasswordPolicySnapshot) PasswordPolicyResult {
	var violations []PasswordPolicyViolation
	length := utf8.RuneCountInString(plain)
	// 空のパスワードは短すぎるとだけ報告し、上限とは比べない。
	if plain == "" || length < snap.MinLength {
		violations = append(violations, ViolationTooShort)
	}
	if plain != "" && length > snap.MaxLength {
		violations = append(violations, ViolationTooLong)
	}
	return PasswordPolicyResult{OK: len(violations) == 0, Violations: violations}
}

// ValidateNewPassword は、これから決めるパスワードを評価する。長さに加えて、identifiers（ユーザー名と
// メールアドレス）と製品名を含むこと、同梱の辞書にあることを拒否する。既に決めたパスワードの認証には
// 使わない。規則を加える前に決めたパスワードの利用者を締め出すからである。
func ValidateNewPassword(plain string, snap PasswordPolicySnapshot, identifiers ...string) PasswordPolicyResult {
	violations := ValidatePasswordWith(plain, snap).Violations
	if containsIdentifier(plain, identifiers) {
		violations = append(violations, ViolationContainsIdentifier)
	}
	if common_passwords.Contains(plain) {
		violations = append(violations, ViolationCommon)
	}
	return PasswordPolicyResult{OK: len(violations) == 0, Violations: violations}
}

func containsIdentifier(plain string, identifiers []string) bool {
	folded := strings.ToLower(plain)
	if strings.Contains(folded, productName) {
		return true
	}
	for _, identifier := range identifiers {
		identifier = strings.ToLower(strings.TrimSpace(identifier))
		if at := strings.LastIndexByte(identifier, '@'); at >= 0 {
			if utf8.RuneCountInString(identifier) >= minMatchedIdentifierLength && strings.Contains(folded, identifier) {
				return true
			}
			identifier = identifier[:at]
		}
		if utf8.RuneCountInString(identifier) >= minMatchedIdentifierLength && strings.Contains(folded, identifier) {
			return true
		}
	}
	return false
}

type PasswordPolicyError struct {
	Violations []PasswordPolicyViolation
}

// PasswordPolicyViolations は、HTTP の表示に必要なコードだけを所有者の順序で返す。
func (e *PasswordPolicyError) PasswordPolicyViolations() []string {
	codes := make([]string, len(e.Violations))
	for i, violation := range e.Violations {
		codes[i] = string(violation)
	}
	return codes
}

func (e *PasswordPolicyError) Error() string {
	parts := make([]string, len(e.Violations))
	for i, v := range e.Violations {
		parts[i] = string(v)
	}
	return fmt.Sprintf("password policy violated: %s", strings.Join(parts, ", "))
}
