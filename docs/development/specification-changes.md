# 仕様の置き場所と生成

この文書は、製品の振る舞いを変えるときに、仕様と設計のどこを直し、何を再生成するかを定める。

## 仕様と設計の配置

内容の担当は[文書ガイド](../formats/documentation-guide.md)が、書式は[仕様フォーマット](../formats/specification-format.md)が定める。
変更でよく使う置き場所は次のとおりである。

| 対象 | 置き場所と手順 |
| --- | --- |
| 公開契約 | モデル、操作、HTTP のバインディング、ステータス、エラー、認証方式は `spec/<product>/modules/<module>/{models,main}.tsp` に置く |
| 機能の振る舞い | 機能仕様 `docs/modules/<module>/features/<feature>.md` の `## 操作` の下に、操作ごとの H3 と要件を置く。例は `<feature>.feature.md` に置き、`testdata/*.examples.json` から生成するほうを選ぶ |
| 状態機械 | `testdata/<Machine>.statemachine.json` で編集し、`mise run generate-spec-from-testdata` で機能仕様へ反映する |
| モジュールの境界と共有の値 | `docs/modules/<module>/README.md`、値オブジェクトは `data.md`、語彙は `glossary.md`、採用したプロトコルの規則は `standards.md` |
| 複数のモジュールにまたがる保証 | `docs/modules/scenarios.feature.md`。参加するモジュールを名指す |
| 細かな認可 | コードとテストに置き、共有の規則は `docs/design/security/authorization.md` に書く |
| 現在の設計 | 責務表は `docs/modules/README.md`、実装構成と依存規則は `docs/design/application/backend.md`、信頼境界の変化は `docs/design/security/threat-model.md` |

## 検査と生成

仕様を変えたら、`mise run check-spec` を通してから派生物を再生成する。

- `mise run build-site` で、文書サイトと OpenAPI ができることを確かめる。`spec/*/generated/` と `site/` はコミットしない。
- TypeSpec の操作か、要求と応答のモデルを変えたら `mise run generate-contract` を実行し、書き換わったファイルを変更と一緒にコミットする。画面の要求と応答の型は手で書かず、生成した型を使う。
- `mise run check-rule -- published-api-compat` で互換性を検査する。ベースラインはリリースの手順でだけ更新する。互換性と利用者向け告知の要求は、[公開状態](release.md#公開状態と日常開発)に従う。

`unspecified-vocabulary` か `event-contract` の検査が失敗したら、[検査が示す仕様の漏れ](specification-gap-checks.md)に従う。

仕様に書く範囲は[仕様フォーマット](../formats/specification-format.md#仕様として書く実装上の細部)が定める。特性化テストが固定した振る舞いも、この基準を満たすものだけを要件にする。
期待結果を仕様の例としても示す場合は、[実行可能な具体例](../formats/specification-format.md#実行可能な具体例と派生表示)を一次情報にする。特性化テストには使わない。

## 脅威モデルの見直し

信頼境界、プリンシパルの種類、外部連携、または新しい種類の秘密情報、個人データ、後で証明が必要な記録を追加する変更では、同じ作業で[脅威モデル](../design/security/threat-model.md)を見直す。
統制が欠けていても、ほかの検査では見つからないためである。

## コードを探す手掛かり

機能仕様 `features/<feature>.md` は `idmagic/<module>/<feature>/` に対応する。
名前の対応から外れる機能は、モジュールの `README.md` の機能一覧が置き場所を示す。
要件 ID からは、それを `//spec:covers` で名指すテストをたどる。
