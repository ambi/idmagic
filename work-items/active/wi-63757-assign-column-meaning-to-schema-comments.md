---
status: pending
authors: [tn]
risk: low
reversibility: reversible
created_at: 2026-12-05
priority: p2
group: design-conformance
depends_on: [wi-85807-generate-schema-reference-with-tbls]
change_kind: docs
spec_impact: { kind: none, reason: "カラムの意味と設計の理由を書く場所の分担を文書の規則として定め、postgres.sql のコメントを分担に合わせて移す。テーブル、カラム、索引、制約の定義、規範シナリオ、TypeSpec の契約は変えない。" }
---

# カラムの意味は COMMENT ON、DDL の理由は SQL コメント、構造の理由はモジュールの data.md に書く分担を定める

## 動機

名前と型から読み取れないカラムの意味を、どこに書くかの規則がない。
例は、JSONB の中身の形、`NULL` と `0` が同じ意味になる値、状態を時刻の組で表す符号化である。

[スキーマ管理](../../docs/design/data/schema-management.md)の「宣言的スキーマ」の表は、構造を選んだ理由の置き場所を[データベース設計](../../docs/design/data/database.md)とスキーマ管理とし、「DDL の中の説明は、一次情報の設計から離れても検出できない」と書く。
一方、`infra/schema/postgres.sql` には `--` のコメントが 108 行ある。
中身は、カラムの意味（`tenants.password_policy_override`、登録トークンのダイジェストの表記）、索引が支える問い合わせ（keyset pagination の tie-break）、制約の形を選んだ理由（psqldef の差分の収束）が混ざり、英語と日本語も混ざる。
規則と現状が食い違い、書くかどうかが担当者次第になっている。

[コーディングスタイル](../../docs/development/coding-style.md#コードから復元できない情報を伝えるコメント)の一般則は、コードから復元できない理由と前提をコメントに書くと定めており、DDL もこれに当たる。
食い違っているのはスキーマ管理の表の一行である。

[wi-85807](../done/wi-85807-generate-schema-reference-with-tbls.md) が tbls でスキーマのリファレンスを生成すると、`COMMENT ON` の内容はテーブルごとの文書に表示されるが、`--` のコメントは表示されない。
書く場所の選択が、生成した文書に意味が載るかを決める。

## 対象範囲

- 次の分担を、スキーマ管理の「宣言的スキーマ」の表と、[文書ガイド](../../docs/formats/documentation-guide.md)の `design/data/` の行に書く。
- `postgres.sql` の既存の `--` コメントを分類し、カラムとテーブルの意味を `COMMENT ON` へ移す。理由は `--` のまま残す。
- 言語の規則を[文章の言語](../../docs/development/writing-language.md)に照らして決め、移すコメントに当てる。

| 書くもの | 置く場所 | 例 |
| --- | --- | --- |
| テーブルとカラムの意味。名前と型から読めない値の形、`NULL` の意味、値の符号化 | `postgres.sql` の `COMMENT ON TABLE`、`COMMENT ON COLUMN` | `password_policy_override` の JSONB の形 |
| 個々の DDL を選んだ理由。索引が支える問い合わせ、制約の形、ツールの制約への回避 | `postgres.sql` の該当する定義の隣の `--` | psqldef の差分が収束しないため制約を一つにまとめる |
| 複数のカラムやテーブルにまたがる構造の理由。状態の表し方、排他、一意性の範囲、集約の境界 | モジュールの `data.md` | 署名鍵の状態を時刻の組で表す |
| テーブルの役割、所有モジュール、型と制約の横断的な規則 | [データベース設計](../../docs/design/data/database.md) | 現在のまま |

## 対象外

- すべてのカラムへの `COMMENT ON` の網羅。名前と型で足りるカラムにはコメントを書かない。`tbls lint` の `requireColumnComment` は採らない。
- スキーマリファレンスの生成そのもの。[wi-85807](../done/wi-85807-generate-schema-reference-with-tbls.md) が扱う。

## 設計

### カラムの意味の置き場所

| 案 | 生成した文書への表示 | 定義との距離 | 評価 |
| --- | --- | --- | --- |
| A. `--` コメントに書く | 表示されない | 隣 | 生成した文書だけを読む人に意味が届かない。採らない |
| B. `COMMENT ON` に書く | 表示される | `CREATE TABLE` の後の別の文。テーブルの直後に置けば同じ画面に収まる | DB のカタログにも残り、`psql` の `\d+` でも読める。採る |
| C. `.tbls.yml` の `comments:` に書く | 表示される | 別ファイル | スキーマを変える人が見落とす。採らない |
| D. モジュールの `data.md` に書く | 表示されない | 別ファイル | 一つのカラムの意味のために文書を開かせる。複数のカラムにまたがる理由だけをここに書く |

理由まで `COMMENT ON` に移さないのは、理由は DDL を変える人に向けたもので、生成した文書を読んでテーブルを使う人には要らないためである。

psqldef 3.11.31 のオフラインモード（`psqldef current.sql < desired.sql`）で、`COMMENT ON TABLE` と `COMMENT ON COLUMN` の追加は対応する DDL を出し、同じ内容の再適用は差分なしになり、削除は `IS NULL` を出すことを確かめた（2026-12-05）。
稼働中の DB に対する収束は `mise run check-schema` で確かめる。

### スキーマ管理の表の一行の扱い

「DDL の中の説明は、一次情報の設計から離れても検出できない」は、構造の理由を DDL だけに書くと設計文書から辿れない、という懸念として読み替える。
一つの DDL に閉じた理由は定義の隣が最も古くなりにくく、複数の定義にまたがる理由は `data.md` に書く、という分担で懸念に答える。

## 計画

1. スキーマ管理の表と文書ガイドに分担を書く。
2. `postgres.sql` の `--` コメントを、意味、DDL の理由、構造の理由に分類する。
3. 意味を `COMMENT ON` へ移し、構造の理由で `data.md` にないものを該当するモジュールの `data.md` へ移す。
4. wi-85807 の生成物を再生成する。

## タスク

- [ ] T001 [Docs] スキーマ管理と文書ガイドに分担を書く。
- [ ] T002 [Schema] 既存のコメントを分類し、意味を `COMMENT ON` へ、構造の理由を `data.md` へ移す。
- [ ] T003 [Verify] 変更を検証する。

## 検証

- `mise run check-schema`：`COMMENT ON` を含むスキーマの収束と、生成物の鮮度。サンドボックスの外で実行する。
- `mise run check-terminology`、`mise run check-links`、`mise run check-work-items`：文書の変更。

## リスク

- `COMMENT ON` は `CREATE TABLE` と別の文なので、カラムの改名や削除で取り残される。PostgreSQL は存在しないカラムへの `COMMENT ON` を拒否するので、`check-schema` の適用で検出される。
