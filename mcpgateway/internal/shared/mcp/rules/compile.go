package rules

// 規則の式のコンパイル。CEL は副作用がなく、費用に上限を付けられる。

import (
	"errors"
	"strings"
	"sync"

	"cel.dev/cel-go/cel"
	"cel.dev/cel-go/common"
	celast "cel.dev/cel-go/common/ast"
	"cel.dev/cel-go/parser"
	exprpb "google.golang.org/genproto/googleapis/api/expr/v1alpha1"
)

const (
	// costLimit を超える評価は評価不能になる。評価の遅延の上限を式の作者に委ねない。
	costLimit = 10_000
	// 内包を入れ子にすると、費用が引数の大きさの積になる。
	comprehensionNesting = 1
	// 従来の CEL パーサーのデフォルト値。解析方式ごとの深さの数え方の差を境界で吸収する。
	parserRecursionLimit = 250
)

var environment = sync.OnceValues(func() (*cel.Env, error) {
	return cel.NewEnv(
		cel.ParserRecursionLimit(parserRecursionLimit),
		cel.Variable("tool", cel.StringType),
		cel.Variable("arguments", cel.MapType(cel.StringType, cel.DynType)),
		cel.Variable("now", cel.TimestampType),
		cel.ASTValidators(
			cel.ValidateComprehensionNestingLimit(comprehensionNesting),
			cel.ValidateTimestampLiterals(),
			cel.ValidateDurationLiterals(),
			cel.ValidateRegexLiterals(),
		),
	)
})

var prattParser = sync.OnceValues(func() (*parser.Parser, error) {
	return parser.NewParser(parser.EnablePrattParser(true), parser.Macros(parser.AllMacros...), parser.MaxRecursionDepth(parserRecursionLimit))
})

func compile(expression string) (cel.Program, error) {
	env, err := environment()
	if err != nil {
		return nil, err
	}
	parsed, err := parse(expression)
	if err != nil {
		return nil, err
	}
	ast, issues := env.Check(parsed)
	if issues != nil && issues.Err() != nil {
		return nil, issues.Err()
	}
	if ast.OutputType() != cel.BoolType {
		return nil, errors.New("expression must return bool")
	}
	return env.Program(ast, cel.EvalOptions(cel.OptOptimize), cel.CostLimit(costLimit))
}

// CEL の Env は Pratt の選択を公開しないため、パーサーの公開 API から共通の型検査へ接続する。
// 式、マクロ展開とソース位置を変換し、式ごとの AST を返す。
func parse(expression string) (*cel.Ast, error) {
	// 深い構文の受理範囲は従来のパーサーに委ねる。文字列やコメント内も数える
	// 保守的な判定とし、ここではトークンや再帰の構造を独自に解析しない。
	structuralChars := 0
	for _, r := range expression {
		if strings.ContainsRune("([{.+-*/%<>=!?:", r) {
			structuralChars++
		}
		if structuralChars >= parserRecursionLimit-1 {
			return parseLegacy(expression)
		}
	}
	p, err := prattParser()
	if err != nil {
		return nil, err
	}
	source := common.NewTextSource(expression)
	parsed, issues := p.Parse(source)
	if len(issues.GetErrors()) != 0 {
		return parseLegacy(expression)
	}
	expr, err := celast.ExprToProto(parsed.Expr())
	if err != nil {
		return nil, err
	}
	info, err := celast.SourceInfoToProto(parsed.SourceInfo())
	if err != nil {
		return nil, err
	}
	return cel.ParsedExprToAstWithSource(&exprpb.ParsedExpr{Expr: expr, SourceInfo: info}, source), nil
}

func parseLegacy(expression string) (*cel.Ast, error) {
	env, err := environment()
	if err != nil {
		return nil, err
	}
	parsed, issues := env.Parse(expression)
	if issues != nil && issues.Err() != nil {
		return nil, issues.Err()
	}
	return parsed, nil
}
