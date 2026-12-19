// Package rules は、MCP Gateway のツールごとの規則の検証、版、評価を、作用のない計算として持つ
// (REQ-MCPGATEWAY-016、REQ-MCPGATEWAY-017)。セルフホスト型とマネージド型が同じものを使う。
// 時刻は引数で受け、上限は宣言だけを返す。数えるのは IdMagic である。
package rules

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"
	"unicode/utf8"

	"cel.dev/cel-go/cel"
	"cel.dev/cel-go/common/types"

	"github.com/ambi/idmagic/backend/shared/protocol/jsonobject"
	"github.com/ambi/idmagic/backend/shared/spec"
)

// Outcome は規則の結果である。
type Outcome string

const (
	Allow           Outcome = "allow"
	Deny            Outcome = "deny"
	RequireApproval Outcome = "require_approval"
	Indeterminate   Outcome = "indeterminate"
)

// Impact はツールの変更度である。語彙は権限の影響度の changes と同じである (REQ-OAUTH2-097)。
type Impact string

const (
	ImpactNone         Impact = "none"
	ImpactReversible   Impact = "reversible"
	ImpactIrreversible Impact = "irreversible"
)

// Valid は値が三つの変更度のどれかかを返す。
func (i Impact) Valid() bool {
	return i == ImpactNone || i == ImpactReversible || i == ImpactIrreversible
}

// LimitUnit は上限の回数を分ける単位である。
type LimitUnit string

const (
	LimitByAgent LimitUnit = "agent"
	LimitByUser  LimitUnit = "user"
)

const (
	// MaxLimits は一つのツールが持てる上限の数である。
	MaxLimits = 8
	// MaxToolNameChars はツール名のコードポイント数の上限である。
	MaxToolNameChars = 128
	maxLimitCount    = 1_000_000_000
	maxLimitWindow   = 30 * 24 * 60 * 60
	// MaxExpressionChars は式のコードポイント数の上限である。
	MaxExpressionChars = 1024
)

// Limit は許可する回数の固定窓の上限である。By が空ならツールの全体で一つの回数を持つ。
type Limit struct {
	By            []LimitUnit `json:"by,omitempty" yaml:"by,omitempty"`
	MaxRequests   int         `json:"max_requests" yaml:"max_requests"`
	WindowSeconds int         `json:"window_seconds" yaml:"window_seconds"`
}

// ToolRule は一つのツールの規則である。
type ToolRule struct {
	// Impact はツールの変更度で、none、reversible、irreversible のどれかである。省くと変更度のないツールとして
	// 扱い、最も広い段階のスコープを求める (REQ-MCPGATEWAY-019)。
	Impact              Impact  `json:"impact,omitempty" yaml:"impact,omitempty"`
	DenyWhen            string  `json:"deny_when,omitempty" yaml:"deny_when,omitempty"`
	RequireApprovalWhen string  `json:"require_approval_when,omitempty" yaml:"require_approval_when,omitempty"`
	RequireApproval     bool    `json:"require_approval,omitempty" yaml:"require_approval,omitempty"`
	Limits              []Limit `json:"limits,omitempty" yaml:"limits,omitempty"`
}

// Result は一つの呼び出しの規則の結果である。Limits は結果によらず、そのツールの上限である。
// JSON の形は評価 API の gateway_rule である。
type Result struct {
	Version string  `json:"version"`
	Outcome Outcome `json:"outcome"`
	Limits  []Limit `json:"limits,omitempty"`
}

type compiledRule struct {
	rule            ToolRule
	denyWhen        cel.Program
	requireApproval cel.Program
}

// Set は検証済みの規則の集合である。nil の Set は規則のない集合として振る舞う。
type Set struct {
	tools   map[string]compiledRule
	version string
}

// Empty は規則のない集合である。
func Empty() *Set {
	set, err := New(nil)
	if err != nil {
		panic(err) // 規則のない集合は必ず検証を通る。
	}
	return set
}

// New は規則を検証してコンパイルする (REQ-MCPGATEWAY-016)。誤りはツール名と項目を名指す。
func New(tools map[string]ToolRule) (*Set, error) {
	set := &Set{tools: make(map[string]compiledRule, len(tools))}
	for _, name := range slices.Sorted(maps.Keys(tools)) {
		compiled, err := compileRule(name, tools[name])
		if err != nil {
			return nil, err
		}
		set.tools[name] = compiled
	}
	canonical := make(map[string]ToolRule, len(set.tools))
	for name, compiled := range set.tools {
		canonical[name] = compiled.rule
	}
	set.version = version(canonical)
	return set, nil
}

// Tools は検証済みの規則の写しを返す。保存と表示に使う。
func (s *Set) Tools() map[string]ToolRule {
	out := map[string]ToolRule{}
	if s == nil {
		return out
	}
	for name, compiled := range s.tools {
		out[name] = canonicalRule(compiled.rule)
	}
	return out
}

// Version は規則の内容から導いた SHA-256 の 16 進表現である。
func (s *Set) Version() string {
	if s == nil {
		return Empty().version
	}
	return s.version
}

// Has はツールが規則を持つかを返す。指標のラベルを規則のあるツールに限るのに使う。
func (s *Set) Has(tool string) bool {
	if s == nil {
		return false
	}
	_, ok := s.tools[tool]
	return ok
}

// Impact はツールの変更度を返す。規則にないツールと impact を省いたツールは空を返す (REQ-MCPGATEWAY-019)。
func (s *Set) Impact(tool string) Impact {
	if s == nil {
		return ""
	}
	return s.tools[tool].rule.Impact
}

// RequiredScope はツールの呼び出しに求める段階のスコープを返す (REQ-MCPGATEWAY-019)。規則にないツールと
// impact を省いたツールは mcp.destructive を求める。
func (s *Set) RequiredScope(tool string) string {
	return spec.McpRequiredScope(string(s.Impact(tool)))
}

// Permits は、scopes の段階のスコープがツールの変更度の求める段階を満たすかを返す (REQ-MCPGATEWAY-019)。
func (s *Set) Permits(tool string, scopes []string) bool {
	return spec.McpScopeHolds(scopes, s.RequiredScope(tool))
}

// Evaluate はツールの呼び出しに規則を適用する (REQ-MCPGATEWAY-017)。arguments は params.arguments の
// JSON で、空なら空のオブジェクトである。読めない引数と評価できない式は許可へ倒さず評価不能にする。
func (s *Set) Evaluate(tool, arguments string, now time.Time) Result {
	if s == nil {
		s = Empty()
	}
	compiled, ok := s.tools[tool]
	if !ok {
		return Result{Outcome: Allow, Version: s.version}
	}
	result := Result{Limits: slices.Clone(compiled.rule.Limits), Version: s.version}
	result.Outcome = compiled.evaluate(tool, arguments, now)
	return result
}

func (c compiledRule) evaluate(tool, arguments string, now time.Time) Outcome {
	needsArguments := c.denyWhen != nil || c.requireApproval != nil
	var decoded map[string]any
	if needsArguments {
		var err error
		if decoded, err = jsonobject.DecodeStrict(arguments); err != nil {
			return Indeterminate
		}
	}
	vars := map[string]any{"tool": tool, "arguments": decoded, "now": now}
	deny, err := run(c.denyWhen, vars)
	if err != nil {
		return Indeterminate
	}
	if deny {
		return Deny
	}
	if c.rule.RequireApproval {
		return RequireApproval
	}
	approval, err := run(c.requireApproval, vars)
	if err != nil {
		return Indeterminate
	}
	if approval {
		return RequireApproval
	}
	return Allow
}

func run(program cel.Program, vars map[string]any) (bool, error) {
	if program == nil {
		return false, nil
	}
	out, _, err := program.Eval(vars)
	if err != nil {
		return false, err
	}
	value, ok := out.(types.Bool)
	if !ok {
		return false, fmt.Errorf("expression returned %T", out)
	}
	return bool(value), nil
}

func compileRule(name string, rule ToolRule) (compiledRule, error) {
	if name == "" || utf8.RuneCountInString(name) > MaxToolNameChars {
		return compiledRule{}, fmt.Errorf("rules tools %q: tool name must have 1 to %d characters", name, MaxToolNameChars)
	}
	if rule.Impact == "" && rule.DenyWhen == "" && rule.RequireApprovalWhen == "" && !rule.RequireApproval && len(rule.Limits) == 0 {
		return compiledRule{}, fmt.Errorf("rules tools %q: rule must set impact, deny_when, require_approval_when, require_approval or limits", name)
	}
	if rule.Impact != "" && !rule.Impact.Valid() {
		return compiledRule{}, fmt.Errorf("rules tools %q: impact must be none, reversible or irreversible", name)
	}
	if rule.RequireApproval && rule.RequireApprovalWhen != "" {
		return compiledRule{}, fmt.Errorf("rules tools %q: require_approval must not be combined with require_approval_when", name)
	}
	if err := ValidateLimits(rule.Limits); err != nil {
		return compiledRule{}, fmt.Errorf("rules tools %q: %w", name, err)
	}
	compiled := compiledRule{rule: canonicalRule(rule)}
	for _, field := range []struct {
		key        string
		expression string
		program    *cel.Program
	}{
		{"deny_when", rule.DenyWhen, &compiled.denyWhen},
		{"require_approval_when", rule.RequireApprovalWhen, &compiled.requireApproval},
	} {
		if field.expression == "" {
			continue
		}
		program, err := compileExpression(field.expression)
		if err != nil {
			return compiledRule{}, fmt.Errorf("rules tools %q %s: %w", name, field.key, err)
		}
		*field.program = program
	}
	return compiled, nil
}

func compileExpression(expression string) (cel.Program, error) {
	if utf8.RuneCountInString(expression) > MaxExpressionChars {
		return nil, fmt.Errorf("expression must not exceed %d characters", MaxExpressionChars)
	}
	return compile(expression)
}

// ValidateLimits は上限の宣言を検証する。評価の入口が Gateway の申告を確かめるときにも使う。
func ValidateLimits(limits []Limit) error {
	if len(limits) > MaxLimits {
		return fmt.Errorf("limits must not exceed %d", MaxLimits)
	}
	seen := make(map[string]struct{}, len(limits))
	for _, limit := range limits {
		if limit.MaxRequests < 1 || limit.MaxRequests > maxLimitCount {
			return fmt.Errorf("limits max_requests must be between 1 and %d", maxLimitCount)
		}
		if limit.WindowSeconds < 1 || limit.WindowSeconds > maxLimitWindow {
			return fmt.Errorf("limits window_seconds must be between 1 and %d", maxLimitWindow)
		}
		units := make(map[LimitUnit]struct{}, len(limit.By))
		for _, unit := range limit.By {
			if unit != LimitByAgent && unit != LimitByUser {
				return errors.New("limits by must be agent or user")
			}
			if _, duplicate := units[unit]; duplicate {
				return errors.New("limits by must not repeat a unit")
			}
			units[unit] = struct{}{}
		}
		key := fmt.Sprintf("%v|%d", sortedUnits(limit.By), limit.WindowSeconds)
		if _, duplicate := seen[key]; duplicate {
			return errors.New("limits must not repeat a by and window_seconds pair")
		}
		seen[key] = struct{}{}
	}
	return nil
}

// CanonicalLimit は By の順序によらない上限の表現を返す。
func CanonicalLimit(limit Limit) Limit {
	limit.By = sortedUnits(limit.By)
	return limit
}

func sortedUnits(units []LimitUnit) []LimitUnit {
	if len(units) == 0 {
		return nil
	}
	return slices.Sorted(slices.Values(units))
}

// canonicalRule は省略と空の一覧を同じものにし、上限を書き方によらない順に並べる。
func canonicalRule(rule ToolRule) ToolRule {
	limits := make([]Limit, 0, len(rule.Limits))
	for _, limit := range rule.Limits {
		limits = append(limits, CanonicalLimit(limit))
	}
	slices.SortFunc(limits, func(a, b Limit) int {
		return cmp.Or(
			cmp.Compare(fmt.Sprint(a.By), fmt.Sprint(b.By)),
			cmp.Compare(a.WindowSeconds, b.WindowSeconds),
			cmp.Compare(a.MaxRequests, b.MaxRequests),
		)
	})
	if len(limits) == 0 {
		limits = nil
	}
	rule.Limits = limits
	return rule
}

// version は正規化した規則の JSON から版を導く。encoding/json は map のキーを整列する。
func version(canonical map[string]ToolRule) string {
	encoded, err := json.Marshal(canonical)
	if err != nil {
		panic(err) // 文字列、真偽値、数だけの構造は必ず符号化できる。
	}
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:])
}
