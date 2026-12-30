# 開発文書

この索引は、開発環境の準備、変更、検証、リリースの文書を場面ごとに示す。
Pull Request の手順は[貢献の手引き](../../CONTRIBUTING.md)を参照する。

## セットアップと起動

- [ローカル開発](local-development.md)：開発環境の準備、起動、ビルド、生成の手順
- [リポジトリ構成](repository-layout.md)：ディレクトリごとの役割
- [AI エージェントのガイド](ai-agents/README.md)：エージェントと MCP サーバーの設定、確認、停止
- [AI クライアントの対応表](ai-agents/clients.md)：Claude Code などの製品ごとに、接続できるかと設定する値
- [Claude Code で見せるデモ](ai-agents/demo.md)：割り当てによるアクセスの許可と拒否を 5 分で見せる手順

## 変更の進め方

- [IdMagic での適用](idmagic-conventions.md)：共通の開発文書の規則を IdMagic で適用するときの違いと、規範 ID の参照
- [仕様先行の開発ワークフロー](workflow.md)：振る舞いを変える作業の順序と、必要な証拠
- [仕様の置き場所と生成](specification-changes.md)：仕様と設計のどこを直し、何を再生成するか
- [検査が示す仕様の漏れ](specification-gap-checks.md)：検査が名指した語彙とイベントの扱い
- [既存コードの変更](existing-code.md)：振る舞いを保つ変更、特性化テスト、仕様の書き起こし
- [製品と外部制約の調査](product-comparison.md)：製品の振る舞いを決める前に比べる項目
- [仕様の漏れと分類](unspecified-behavior.md)：仕様にない振る舞いの扱い
- [変更の記録](change-record.md)：仕様影響の宣言と、Pull Request の説明に書く内容
- [issue の分類](issue-labels.md)と[作業領域](issue-groups.md)：ラベルの語彙と選び方

## コードと文書の規則

- [信頼境界で守るルール](trust-boundaries.md)：外部入力、秘密の値、外向きの接続の扱い
- [コーディングスタイル](coding-style.md)：コードを書くときとレビューするときの基準。言語の慣用は [Go](https://google.github.io/styleguide/go/)、[TypeScript](https://google.github.io/styleguide/tsguide.html)、[Shell](https://google.github.io/styleguide/shellguide.html)、[SQL](https://www.sqlstyle.guide/) のスタイルガイドを出発点とする
- [依存の選び方](dependencies.md)：ライブラリやツールを追加するときと外すときの基準
- [モジュールの境界](module-boundaries.md)：境界を選ぶ手順と、モジュール間でのモデルの扱い
- [モジュールの設計](../development/module-design.md)：型、依存、作用、失敗の設計
- [文書と仕様の形式](../formats/README.md)と[文章の言語](writing-language.md)：文書の置き場所、書式、言語
- [リポジトリツール](../../tools/README.md)：検査や生成などの開発用ツールの作り方

## 検証と CI

- [検証の進め方](verification.md)：変更中と完了前に実行する検査の選び方
- [テスト方針](testing.md)：テストの水準、主要ユースケース、テストダブル
- [HTTP と配線のテスト](testing-http.md)、[画面のテスト](testing-ui.md)、[PostgreSQL を使うテスト](testing-postgresql.md)、[外部契約のテスト](testing-external-contracts.md)と[記録の置き場所](testing-external-records.md)：対象ごとの規則
- [追加検査](testing-exploration.md)：プロパティテスト、ファジング、ミューテーションテストの採否。実行するタスクは[追加検査のタスク](testing-exploration-tools.md)が示す
- [テストの実行と結果](testing-results.md)：結果の区分、代替証拠、race 検査
- [要件の証拠](testing-requirements.md)：要件の群ごとに、満たしたと判断する証拠
- [継続的インテグレーション](continuous-integration.md)：CI の構成と、失敗したときの調べ方
- [OpenID Foundation の適合試験スイート](conformance-suite.md)、[独立した SP による SAML の出力の判定](saml-consumers.md)、[easyssf による SSF の接続の確認](easyssf.md)：外部の実装を使う確認
- 品質目標を変える場合は、[サービス目標](../requirements/quality.md#サービス目標)と[性能設計](../design/performance/README.md)を読む。

## エージェントへの指示

- [エージェント向けの指示](agent-guidance.md)：AGENTS.md と skill の置き場所と書き方
- [作業中の妨げの記録](agent-friction.md)：つまずいたことと利用者の訂正をコミットへ残す書き方と、振り返りの基準
- [ast-grep のパターンの解析](ast-grep.md)：パターンが一致しないときの直し方

## リリース

- [リリース](release.md)：バージョン付け、成果物、段階的な展開
- リリースを後退させる場合は[リリースの後退](../runbooks/release-rollback.md)を参照する。ほかの障害対応と手動作業は[運用手順書](../runbooks/)にある。
