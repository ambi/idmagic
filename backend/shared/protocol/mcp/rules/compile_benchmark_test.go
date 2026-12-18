package rules

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"cel.dev/cel-go/common/types"
)

type measurementCase struct {
	name, expression string
	valid            bool
}

// すべて上限ちょうどにし、文字種と構文の差を長さの差から分ける。
func measurementCases() []measurementCase {
	pad := func(expression string) string {
		return expression + strings.Repeat(" ", 1024-utf8.RuneCountInString(expression))
	}
	literal := func(character string) string {
		return "arguments.name == '" + strings.Repeat(character, 1024-len("arguments.name == ''")) + "'"
	}
	return []measurementCase{
		{"ascii", literal("x"), true},
		{"japanese", literal("あ"), true},
		{"supplementary", literal("𠮷"), true},
		{"logical-or", pad(strings.TrimSuffix(strings.Repeat("false||", 146), "||")), true},
		{"parentheses", pad(strings.Repeat("(", 200) + "false" + strings.Repeat(")", 200)), true},
		{"comprehension", pad("arguments.items.exists(x, " + strings.Repeat("x < 0 || ", 100) + "false)"), true},
		{"regex", "arguments.name.matches('^" + strings.Repeat("a", 1024-len("arguments.name.matches('^$')")) + "$')", true},
		{"syntax-error", "arguments.name == '" + strings.Repeat("x", 1024-len("arguments.name == '")), false},
		{"recursion-limit", pad(strings.Repeat("(", 509) + "false" + strings.Repeat(")", 509)), false},
		{"nested-comprehension", pad("arguments.items.exists(x, arguments.items.exists(y, x == y))"), false},
	}
}

func measurementVars() map[string]any {
	return map[string]any{
		"tool": "measure", "now": time.Unix(0, 0).UTC(),
		"arguments": map[string]any{"name": "", "items": []any{int64(1), int64(2), int64(3)}},
	}
}

// 初回はケースを一つだけ選び、GOFLAGS=-benchtime=1x、count=1 の新しいプロセスで測る。
// 反復では同じ環境を再利用する製品のコンパイル経路をそのまま測る。
func BenchmarkRuleExpressionCompile(b *testing.B) {
	for _, sample := range measurementCases() {
		b.Run(sample.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				_, err := compileExpression(sample.expression)
				if (err == nil) != sample.valid {
					b.Fatalf("コンパイルの成否が想定と異なる: valid=%t err=%v", sample.valid, err)
				}
			}
			b.ReportMetric(float64(utf8.RuneCountInString(sample.expression)), "codepoints")
			b.ReportMetric(float64(len(sample.expression)), "input-bytes")
		})
	}
}

// コンパイルと変数の準備を計測区間から外し、同じプログラムの評価だけを測る。
func BenchmarkRuleExpressionEvaluation(b *testing.B) {
	vars := measurementVars()
	for _, sample := range measurementCases() {
		if !sample.valid {
			continue
		}
		b.Run(sample.name, func(b *testing.B) {
			program, err := compileExpression(sample.expression)
			if err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			for b.Loop() {
				out, _, err := program.Eval(vars)
				if err != nil || out != types.False {
					b.Fatalf("評価結果が想定と異なる: out=%v err=%v", out, err)
				}
			}
		})
	}
}

// 規則の読み込みで一度コンパイルした二つの式で、呼び出しごとの判定を測る。引数の読み取りを含む。
func BenchmarkRuleRepeatedDecision(b *testing.B) {
	const arguments = `{"name":"","items":[1,2,3]}`
	now := time.Unix(0, 0).UTC()
	for _, sample := range measurementCases() {
		if !sample.valid {
			continue
		}
		b.Run(sample.name, func(b *testing.B) {
			set, err := New(map[string]ToolRule{"measure": {DenyWhen: sample.expression, RequireApprovalWhen: sample.expression}})
			if err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			for b.Loop() {
				if got := set.Evaluate("measure", arguments, now); got.Outcome != Allow {
					b.Fatalf("判定結果が想定と異なる: %s", got.Outcome)
				}
			}
		})
	}
}
