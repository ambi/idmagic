package bootstrap

import (
	"fmt"
	"slices"
	"strings"
)

// configReferenceSection は宣言から生成したプロセスごとの表示情報である。
// Fields は環境変数の値に依存せず、読む可能性があるすべてのキーを含む。
// 読むプロセスと節の説明も同じ宣言から導く。
// 文書生成は読み込み処理を実行しない (REQ-SYSTEM-017)。
type configReferenceSection struct {
	Title     string
	Processes string
	Summary   string
	Fields    []ConfigField
}

var configReferenceSections = declaredConfigReferenceSections()

// configFieldDescriptions は設定の宣言から生成した説明である。
// 説明だけを Go で手入れする別の一覧は持たない。
// 型、デフォルト値、必須条件も同じ宣言から生成する。
// 説明のないキーと、どの節にもない説明は描画の時に拒否する。
// 未使用の説明が残る場合も、該当するキーをエラーに含める。
// 共通と API の設定で同じキーを使う場合も、説明を重複して管理しない。
// ワーカー固有のデフォルト値は、そのプロセスの節に残す。
// シードの条件付き必須も、読み込み時の分岐に依存せず表示する。
// テストは生成された表示情報と実際に読むキーを照合する。
var configFieldDescriptions = declaredConfigDescriptions()

// externallyOwnedConfigNote documents the variables idmagic responds to
// without reading them itself, so an operator reading the reference is not
// left thinking they do not exist.
const externallyOwnedConfigNote = `## テナント設定が参照するシークレット

外部 IdP の資格情報などは、テナント設定に ` + "`env:<名前>`" + ` 形式の参照を保存し、利用時にプロセスの環境変数から解決する。
変数名はテナント設定が選ぶため、上の起動時設定の固定キー一覧には含めない。
変数名は英大文字かアンダースコアで始め、以降は英大文字、数字、アンダースコアだけを使う。
値が未設定か空なら、その参照を使う処理が失敗する。参照の登録だけでは起動時に値の存在を検査しない。
値はシークレットとして供給し、設定のエクスポートや参照文書へ含めない。

## 外部が所有する変数

次の変数は idmagic ではなくライブラリーやビルドが読む。上の検証済みの設定には含まれず、
不正な値でも起動は失敗しない。

| 変数 | 所有者 | 用途 |
| --- | --- | --- |
| ` + "`OTEL_EXPORTER_OTLP_ENDPOINT`" + ` | OpenTelemetry SDK | OBSERVABILITY=otel のときに使う OTLP/HTTP のコレクターのエンドポイント。 |
| ` + "`OTEL_TRACES_SAMPLER`、`OTEL_TRACES_SAMPLER_ARG`" + ` | OpenTelemetry SDK | トレースの標本化の方式と率。未設定なら、親の判断に従い、親がなければ常に採る。 |
| ` + "`VITE_DEFAULT_LOCALE`" + ` | フロントエンドのビルド | React のビルドへ埋め込む、起動時のデフォルトの UI ロケール。 |
| ` + "`VITE_DEMO_LOGIN_ENABLED`" + ` | フロントエンドのビルド | Vite の開発サーバーの外でも、デモ用のログインの近道を表示する。 |
`

// RenderConfigReference は起動時設定と共通の宣言から生成した情報を使い、
// docs/operations/configuration.md を描画する。環境変数の値は読まない。
// 読み込み時の分岐に依存せず全項目を示す (REQ-SYSTEM-017)。シークレットは
// 値やデフォルト値を出さず、secret として表示する。
func RenderConfigReference() (string, error) {
	return renderConfigReference(configReferenceSections, configFieldDescriptions, ProductFeatureRegistry())
}

func mustDescribeConfigField(read func(*ConfigLoader), value string) ConfigField {
	l := NewConfigLoader(func(string) string { return value })
	read(l)
	if err := l.Err(); err != nil {
		panic(fmt.Errorf("invalid configuration declaration: %w", err))
	}
	return l.Fields()[0]
}

// renderConfigReference は描画の計算そのものである。節・説明・registry を引数で受けるのは、
// 乖離を報告する経路をテストから踏めるようにするためである。製品の表を書き換えて踏ませると、
// 並行して走る他のテストが同じ表を読むので競合になる。
func renderConfigReference(
	sections []configReferenceSection,
	descriptions map[string]string,
	registry FeatureRegistry,
) (string, error) {
	var out strings.Builder
	out.WriteString("<!-- `mise run generate-config-reference` が生成する。手で編集しない。 -->\n\n")
	out.WriteString("# 設定リファレンス\n\n")
	out.WriteString("この文書は、idmagic が起動時に読むすべての環境変数を、それを読むプロセスごとに示す。\n")
	out.WriteString("値は、どのプロセスも待ち受けを開く前、依存先へ接続する前、シードを適用する前に検証する。\n")
	out.WriteString("必須の値の欠落、形式または範囲の誤り、矛盾する組み合わせは、すべての問題をまとめて報告して起動を中止する。\n\n")
	out.WriteString("型が `secret` の値は、エラーメッセージ、ログ、この文書のどこにも書かない。\n")

	documented := map[string]bool{}
	var missing []string
	for _, section := range sections {
		fields := section.Fields

		fmt.Fprintf(&out, "\n## %s\n\n", section.Title)
		fmt.Fprintf(&out, "読むプロセス：%s\n\n", section.Processes)
		fmt.Fprintf(&out, "%s\n\n", section.Summary)
		out.WriteString("| 変数 | 型 | デフォルト値 | 必須 | 用途 |\n| --- | --- | --- | --- | --- |\n")

		for _, field := range fields {
			documented[field.Key] = true
			description, ok := descriptions[field.Key]
			if !ok {
				missing = append(missing, field.Key)
				continue
			}
			fmt.Fprintf(&out, "| `%s` | %s | %s | %s | %s |\n",
				field.Key, fieldTypeColumn(field), fieldDefaultColumn(field), requiredColumn(field), description)
		}
	}

	if len(missing) > 0 {
		slices.Sort(missing)
		return "", fmt.Errorf("configFieldDescriptions has no entry for %s", strings.Join(missing, ", "))
	}
	if orphans := undocumentedDescriptions(descriptions, documented); len(orphans) > 0 {
		return "", fmt.Errorf("configFieldDescriptions describes %s, which no process reads", strings.Join(orphans, ", "))
	}

	out.WriteString(RenderFeatureRegistryReference(registry))
	out.WriteString("\n")
	out.WriteString(externallyOwnedConfigNote)
	return out.String(), nil
}

// RenderFeatureRegistryReference は設定と同じ正本から機能の成熟度と更新影響を描画する。
func RenderFeatureRegistryReference(registry FeatureRegistry) string {
	var out strings.Builder
	out.WriteString("\n## 実行時の機能\n\n")
	if len(registry) == 0 {
		out.WriteString("このビルドには、実行時に選択できる機能はない。常に使える静的な機能は、意図してここに載せない。\n")
		return out.String()
	}
	out.WriteString("| 機能 ID | バージョン | 成熟度 | デフォルトの有効化 | 依存 | 更新の方針 | 仕様 |\n")
	out.WriteString("| --- | --- | --- | --- | --- | --- | --- |\n")
	for _, feature := range registry {
		dependencies := "—"
		if len(feature.Dependencies) > 0 {
			values := make([]string, len(feature.Dependencies))
			for i, dependency := range feature.Dependencies {
				values[i] = "`" + string(dependency) + "`"
			}
			dependencies = strings.Join(values, ", ")
		}
		specification := "—"
		if feature.SpecificationRef != "" {
			specification = "`" + feature.SpecificationRef + "`"
		}
		fmt.Fprintf(&out, "| `%s` | `%s` | %s | %s | %s | %s | %s |\n",
			feature.ID, feature.Version, feature.Maturity, feature.DefaultEnablement, dependencies, feature.UpdatePolicy, specification)
	}
	return out.String()
}

func undocumentedDescriptions(descriptions map[string]string, read map[string]bool) []string {
	var orphans []string
	for key := range descriptions {
		if !read[key] {
			orphans = append(orphans, key)
		}
	}
	slices.Sort(orphans)
	return orphans
}

func fieldTypeColumn(field ConfigField) string {
	column := field.Type
	if len(field.Allowed) > 0 {
		column += ": " + "`" + strings.Join(field.Allowed, "`, `") + "`"
	} else if field.Constraint != "" {
		column += " (" + field.Constraint + ")"
	}
	return column
}

func fieldDefaultColumn(field ConfigField) string {
	if field.Secret || field.Default == "" {
		return "—"
	}
	return "`" + field.Default + "`"
}

func requiredColumn(field ConfigField) string {
	if field.Required {
		return "はい"
	}
	if field.RequiredWhen != "" {
		return "`" + field.RequiredWhen + "` のとき"
	}
	return "いいえ"
}
