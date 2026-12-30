# 検証の進め方

この文書は、変更中と完了前に、どの検査をどの順で実行するかを定める。
直前に変えた内容について失敗し得る最も安価な検査から実行し、完了前に実際の差分から必要な範囲を確かめる。

## 変更中の検査

1. 必要な依存だけを準備する。tools は `mise run setup-tools`、UI は `mise run install-ui`、両方なら `mise run setup` を使う。
2. 仕様を変えている間は `mise run check-spec` を実行する。
3. 振る舞いの実装前に、選んだ境界のテストが、振る舞いがないために失敗することを観測する。
4. RED、GREEN、故障注入の反復には、Go は `mise run test-go-one -- <package> <test>`、UI は `mise run test-ui-unit -- <file>` を使う。
5. GREEN になったら、変更した層の検査を実行する。Go は `mise run lint-go`、契約に触れたら `mise run check-rule -- contract-drift` と `mise run check-rule -- published-api-compat` を使う。RED の途中へ lint の修正を混ぜない。
6. 変更したパッケージと、それを使う側へテストを広げる。Go は `mise run test-go-changed` を使う。
7. [最終検査](#最終検査の選択)を選んで実行する。

製品の HTTP 契約へ影響するコードを変えるときは、実装前に、影響する操作に契約テストがあるかを確かめ、不足を計画へ含める（[変更操作の代替証拠](testing-results.md#変更操作の代替証拠)）。
成功、スキップ、解析対象外の読み方は[検証結果の区分](testing-results.md#検証結果の区分)に従う。

複数のパッケージの検査は `mise run -c test-go-package <package> ::: test-go-package <package>` で並列に実行できる。
この形では `--` を入れない。`mise run <task> -- <args> ::: ...` は `:::` 以降のタスクを実行しないためである。

`check`、`verify`、`verify-changed` は、失敗した構成要素をすべて報告してから終わる。
検査が遅くなった、または速くなったという主張は、同じ条件で変更の前後に測った結果で判断する。

## 最終検査の選択

最終検査は、実際の差分と影響範囲で起こり得る故障を検出できる最小の組み合わせを選ぶ。
選んだタスク、対象、理由は[変更の記録](change-record.md)の `## 検証` に書く。

| 変更 | 検査 |
| --- | --- |
| 開発文書と skill だけ | `mise run check-docs` |
| そのほかの文書だけ | 触れた参照、形式、仕様の検査。仕様文書なら `mise run check-spec` |
| コード | `mise run verify-changed -- [base]`。差分が届く層と Go のパッケージだけを選ぶ |
| 画面に届く変更 | 上に加え、作業の最後に `mise run test-ui-scenarios` を一度。辞書（`*.i18n.ts`）の値だけの変更では省ける |
| キーボード操作、フォーカス、描画、配信の経路 | さらに `mise run test-ui-e2e -- <file>`、または全体の `test-ui-e2e` |
| LDAP アダプター、Connector の入口 | さらに `mise run test-go-openldap` |
| `infra/` の構成ファイル | さらに[宣言的なファイルの検証](continuous-integration.md#宣言的なファイルの検証)のタスク |
| `mcpgateway/`、Envoy の設定例、クライアント認証、保護リソースのメタデータ | さらに[定期実行](continuous-integration.md#定期実行)だけが行う試験のうち、触れたもの |

- `verify-changed` は、画面シナリオ、E2E、Docker を使う試験を選ばない。
- 失敗した層の出力は `.verification/verify-changed/` に残る。実行し直す前に、このファイルで原因を読む。選ばなかった層と理由は `.verification/verify-selection.json` に残る。
- 全体のゲート（`verify`、`verify-full`）は、リリースの準備や、利用者が全体の検証を求めたときに使う。変更と無関係な失敗を結果に混ぜるので、念のためには選ばない。
- 選んだ検査が最終の差分を既に検証していれば繰り返さない。新たな差分、失敗、未解決の懸念が生じたときに、該当する検査を実行する。
- この選択で、[開発ワークフロー](workflow.md)と[既存コードの変更](existing-code.md)が求める RED や特性化を省かない。

## 取り込み前の検査

`mise run verify-changed -- <基準のコミット>` は、変更が `main` と合わさるときに、そのツリーで一度だけ通す。
通す時点と基準のコミットの選び方は、`end-work` の手順が定める。
