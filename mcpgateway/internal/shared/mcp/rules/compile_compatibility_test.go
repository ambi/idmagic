package rules

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"cel.dev/cel-go/cel"
	"cel.dev/cel-go/common/types"
)

func compatibilityExpressions() []string {
	expressions := []string{
		"true", "false", "", "arguments.", "arguments.flag", "1 + 1", "user.name == 'a'",
		"arguments.amount > 100", "has(arguments.amount) && arguments.amount > 100",
		`token.sub == "u1"`,
		`tool == "delete_repo"`, `now < timestamp("2026-10-31T12:00:00Z")`,
		`now.getHours("UTC") >= 12`, `now > timestamp("yesterday")`, `duration("invalid") > duration("1s")`,
		`arguments.name.matches("(")`, `arguments.items.exists(x, x.matches("^a+b$"))`,
		`arguments.items.exists(x, arguments.items.exists(y, x == y))`,
		"1 + 2 * 3 == 7 && (false || true) ? !false : false",
		"10 / 2 - 3 == 2 && 10 % 3 == 1", "-1 < 0 && 0x10u == 16u && 1e2 == 100.0",
		`"あ𠮷\n" == '\u3042\U00020BB7\n'`, `r'\n' == '\\n'`, `'''a
b''' == 'a\nb'`,
		`b'abc' == b'\x61bc'`, `{'a': [1, 2]}['a'][1] == 2`,
		`[1, 2, 3].all(x, x > 0)`, `[1, 2, 3].exists_one(x, x == 2)`,
		`[1, 2, 3].map(x, x + 1) == [2, 3, 4]`, `[1, 2, 3].filter(x, x > 1) == [2, 3]`,
		`[1, 2, 3].map(x, x > 1, x + 1) == [3, 4]`,
		"true // コメント\n && false", "true false", "false && arguments.missing > 0",
		strings.Repeat("(", 249) + "false" + strings.Repeat(")", 249),
		strings.Repeat("(", 250) + "false" + strings.Repeat(")", 250),
	}
	for _, depth := range []int{247, 248, 249, 250, 251} {
		for _, body := range []string{"false", "1 + 2 == 3", "true ? false : true", "[1][0] == 1"} {
			expressions = append(expressions, strings.Repeat("(", depth)+body+strings.Repeat(")", depth))
		}
	}
	for _, sample := range measurementCases() {
		expressions = append(expressions, sample.expression)
	}
	for _, character := range []string{"x", "あ", "𠮷"} {
		for _, length := range []int{1023, 1024, 1025} {
			expressions = append(expressions, "arguments.name == '"+strings.Repeat(character, length-len("arguments.name == ''"))+"'")
		}
	}
	return expressions
}

// 従来の公開コンパイル経路を比較先として残し、新しい解析・変換を通さない。
func compileLegacy(expression string) (cel.Program, error) {
	if utf8.RuneCountInString(expression) > MaxExpressionChars {
		return nil, errors.New("expression too long")
	}
	env, err := environment()
	if err != nil {
		return nil, err
	}
	checked, issues := env.Compile(expression)
	if issues != nil && issues.Err() != nil {
		return nil, issues.Err()
	}
	if checked.OutputType() != cel.BoolType {
		return nil, errors.New("expression must return bool")
	}
	return env.Program(checked, cel.EvalOptions(cel.OptOptimize), cel.CostLimit(costLimit))
}

func assertParserCompatibility(t *testing.T, expression string) {
	t.Helper()
	legacy, legacyErr := compileLegacy(expression)
	actual, actualErr := compileExpression(expression)
	if (legacyErr == nil) != (actualErr == nil) {
		t.Fatalf("受理が異なる: expression=%q legacy=%v actual=%v", expression, legacyErr, actualErr)
	}
	if legacyErr != nil {
		return
	}
	manyItems := make([]any, 20_000)
	for i := range manyItems {
		manyItems[i] = "aaaaaaaaaaaaaaaa"
	}
	for _, vars := range []map[string]any{
		{"tool": "t", "now": time.Unix(0, 0).UTC(), "arguments": map[string]any{"amount": 101.0, "name": "あ𠮷", "items": []any{int64(1), int64(2), int64(3)}}},
		{"tool": "read_repo", "now": time.Unix(0, 0).UTC(), "arguments": map[string]any{"amount": "100", "items": manyItems}},
		measurementVars(),
	} {
		want, _, wantErr := legacy.Eval(vars)
		got, _, gotErr := actual.Eval(vars)
		if (wantErr == nil) != (gotErr == nil) || (wantErr == nil && got.Equal(want) != types.True) {
			t.Fatalf("評価が異なる: expression=%q legacy=%v/%v actual=%v/%v", expression, want, wantErr, got, gotErr)
		}
	}
}

//spec:covers REQ-MCPGATEWAY-016, REQ-MCPGATEWAY-017: 従来の解析と受理・拒否、引数による評価、欠落・型不整合・費用超過の失敗が一致する。
func TestRuleParserCompatibility(t *testing.T) {
	for i, expression := range compatibilityExpressions() {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			assertParserCompatibility(t, expression)
		})
	}
}

//spec:covers REQ-MCPGATEWAY-017: 同じ規則の並行評価で、ツール名、時刻、引数を共有しない。
func TestRuleConcurrentInputs(t *testing.T) {
	for worker := range 32 {
		t.Run(fmt.Sprint(worker), func(t *testing.T) {
			t.Parallel()
			for iteration := range 20 {
				now := time.Unix(int64(iteration), 0).UTC()
				tool := fmt.Sprint(iteration)
				expression := fmt.Sprintf(`arguments.tenant == '%d' && tool == '%d' && now == timestamp('%s')`, worker, iteration, now.Format(time.RFC3339))
				set, err := New(map[string]ToolRule{tool: {DenyWhen: expression}})
				if err != nil {
					t.Fatal(err)
				}
				if got := set.Evaluate(tool, fmt.Sprintf(`{"tenant":"%d"}`, worker), now); got.Outcome != Deny {
					t.Fatalf("並行評価: got=%s", got.Outcome)
				}
				if got := set.Evaluate(tool, `{"tenant":"different"}`, now); got.Outcome != Allow {
					t.Fatalf("入力を変更した評価: got=%s", got.Outcome)
				}
			}
		})
	}
}

//spec:covers REQ-MCPGATEWAY-017: 費用超過の後も、次の評価は現在の引数と独立した費用で判定する。
func TestRuleFailuresDoNotAffectNextEvaluation(t *testing.T) {
	set, err := New(map[string]ToolRule{"t": {DenyWhen: `arguments.items.exists(x, x > 0)`}})
	if err != nil {
		t.Fatal(err)
	}
	manyItems := "[" + strings.TrimSuffix(strings.Repeat("0,", 20_000), ",") + "]"
	now := time.Unix(0, 0).UTC()
	for range 2 {
		if got := set.Evaluate("t", `{"items":`+manyItems+`}`, now); got.Outcome != Indeterminate {
			t.Fatalf("費用超過: got=%s", got.Outcome)
		}
		if got := set.Evaluate("t", `{"items":[0]}`, now); got.Outcome != Allow {
			t.Fatalf("次の評価の費用: got=%s", got.Outcome)
		}
		if got := set.Evaluate("t", `{"items":[1]}`, now); got.Outcome != Deny {
			t.Fatalf("次の評価の入力: got=%s", got.Outcome)
		}
	}
}

func FuzzRuleParserCompatibility(f *testing.F) {
	for _, expression := range compatibilityExpressions() {
		f.Add(expression)
	}
	f.Fuzz(func(t *testing.T, expression string) {
		if !utf8.ValidString(expression) || utf8.RuneCountInString(expression) > MaxExpressionChars {
			return
		}
		assertParserCompatibility(t, expression)
	})
}
