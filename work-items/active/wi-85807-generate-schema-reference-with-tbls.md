---
status: pending
authors: [tn]
risk: low
reversibility: reversible
created_at: 2026-12-05
priority: p2
group: development-process
depends_on: []
change_kind: tooling
spec_impact: { kind: none, reason: "infra/schema/postgres.sql から読み取り専用のスキーマ文書を生成し、文書サイトに載せる。スキーマ、規範シナリオ、TypeSpec の契約、製品の振る舞いは変えない。" }
---

# tbls でスキーマのリファレンスを生成し、文書サイトに載せる

## 動機

物理スキーマの一次情報は `infra/schema/postgres.sql`（2331 行、104 テーブル）であり、カラム、索引、制約を確かめるにはこのファイルを読むしかない。
[データベース設計](../../docs/design/data/database.md)はテーブルの役割と外部キーだけの ER 図を示し、カラムを描かない。
[文書ガイド](../../docs/formats/documentation-guide.md)と[設計フォーマット](../../docs/formats/design-format.md)は、カラムと索引の定義を設計文書に書かずスキーマファイルに任せると定めている。
手書きで写すと SQL との差を検出できないので、この方針は維持する。
一方、テーブルごとのカラム、制約、索引、参照元と参照先を一覧できる文書がない。
SQL から機械的に生成する文書なら、方針を変えずにこの不足を補える。

## 対象範囲

- `tbls` を `mise.toml` の `[tools]` に固定し、生成用のタスク（仮称 `generate-schema-docs`）を追加する。
- `check-schema` と同じ `idmagic-dev-infra` の空の組み込み PostgreSQL に `postgres.sql` を適用し、tbls でスキーマの JSON を抽出する。
- JSON をリポジトリにコミットし、`mise run build-site` が `database.md` のテーブル一覧と結合して、テーブルごとのページと Mermaid の ER 図を描画する。
- 生成物が `postgres.sql` と一致することを検査する。
- [データ設計の入口](../../docs/design/data/README.md)、[データベース設計](../../docs/design/data/database.md)の「スキーマの読み方」、[スキーマ管理](../../docs/design/data/schema-management.md)の表、`infra/schema/README.md` の変更手順から、生成した文書へ案内する。

## 対象外

- カラムの意味をコメントとして書く規則と、既存の SQL コメントの整理は [wi-63757](wi-63757-assign-column-meaning-to-schema-comments.md) が扱う。この項目はコメントがない状態でも成立する生成だけを扱う。
- `tbls lint` の `requireColumnComment` のようなコメントの網羅の強制は、wi-63757 の規則が決まってから判断する。
- `database.md` の手書きの ER 図とテーブル一覧を生成物で置き換えること。手書きの一覧はテーブルの役割と所有モジュールを示し、`check-schema-tables` で SQL と照合済みであり、生成物とは役割が違う。

## 設計

### 道具の選択

生成は、スキーマの情報を取り出す「抽出」と、ページにする「描画」に分けて選ぶ。
描画まで外部の道具に任せると、[データベース設計](../../docs/design/data/database.md)のテーブル一覧が持つ所有モジュール、役割、機能領域の図の分け方を、生成したページに載せられない。
同じ情報を `.tbls.yml` の `comments` や `viewpoints` へ写すと、手書きの一覧と二重になる。

| 候補 | 抽出 | 描画 | 評価 |
| --- | --- | --- | --- |
| A. tbls の Markdown をそのまま載せる | tbls（稼働中の DB） | tbls | 最も安い。英語の固定の書式で、所有モジュールと役割を載せられない。サイトの見た目とも揃わない |
| B. tbls の JSON を `build-site` で描画する | tbls（`tbls out -t json`） | `build-site` | 部分索引、検査制約、生成列のような PostgreSQL 固有の抽出を tbls に任せ、`database.md` のテーブル一覧と結合して描画できる。採る |
| C. カタログを自分で問い合わせて描画する | `pg_catalog` への自作の問い合わせ | `build-site` | 外部の道具が要らない。PostgreSQL の版の差と固有の構文の抽出を保守し続けることになり、B に比べて得るものが少ない |
| D. `postgres.sql` を構文解析する | 自作の構文解析 | `build-site` | DB が要らないが、DDL の解析の保守が最も重い。`check-schema-tables` の解析はテーブル単位の宣言に限られる |
| E. SchemaSpy、SchemaCrawler | Java の道具（JDBC） | 道具の HTML | Java と Graphviz を要し、出力は独自の HTML サイトである。A と同じく、所有モジュールと役割を載せられない |

B を採る。
道具の差し替えは抽出に閉じ、JSON を同じ形へ変換する層を `build-site` に置く。
tbls が更新を止めた場合は C へ移る。

出典：tbls の [README](https://github.com/k1LoW/tbls/blob/main/README.md)（本文。DSN、Document format、ER diagram、Comments、Lint、Viewpoints、`tbls diff` の節）。調査日 2026-12-05。
`tbls out` の JSON の形は、着手時に README の Output formats の節と実際の出力で確かめる。

### 生成の時点と生成物の置き場所

| 案 | 内容 | 評価 |
| --- | --- | --- |
| A. サイトの構築時に生成する | `build-site` が組み込み PostgreSQL を起動して tbls を実行する | `check-site` は今は DB なしで動く。DB の起動とサンドボックスの外での実行を全ての文書検査に持ち込む。採らない |
| B. 生成物をコミットし、DB を使う検査で鮮度を確かめる | 生成タスクが JSON を書き、`check-schema`（すでに組み込み PostgreSQL を使う）が再生成した JSON と比べる。`build-site` は JSON を読むだけ | サイトの構築は DB なしのまま保てる。スキーマの差分と同じ変更に生成物の差分が並ぶ。採る |

生成した JSON は `infra/schema/schema.json` に置き、生成元の `postgres.sql` と並べる。
`build-site` は JSON と `database.md` のテーブル一覧を結合し、文書サイトの「スキーマリファレンス」として、機能領域ごとの索引とテーブルごとのページ（カラム、制約、索引、参照元と参照先、Mermaid の ER 図、所有モジュールと役割）を描画する。
`database.md` にないテーブルは `check-schema-tables` がすでに拒否するので、結合に失敗する場合を作らない。

## 計画

1. tbls を `mise.toml` に固定し、`generate-schema-docs` タスクを追加する。`check-convergence.sh` と同じ方法で組み込み PostgreSQL を起動して適用し、`tbls out -t json` で `infra/schema/schema.json` を書く。
2. `check-schema` で JSON を再生成して比べ、古ければ失敗させる。
3. `build-site` に、JSON を内部の形へ変換する層と、`database.md` のテーブル一覧との結合と、索引とテーブルのページの描画を加える。ER 図はテーブルと隣接するテーブルだけを Mermaid で描く。
4. 案内の文書を更新する。

## タスク

- [ ] T001 [Tooling] tbls を固定し、生成タスクを追加して JSON をコミットする。
- [ ] T002 [Tooling] `check-schema` に生成物の鮮度の検査を加え、`postgres.sql` だけを変えたときに失敗することを確かめる。
- [ ] T003 [Site] `build-site` で JSON を変換、結合、描画し、変換と結合を単体テストで確かめる。
- [ ] T004 [Docs] データ設計の入口、データベース設計、スキーマ管理、`infra/schema/README.md` から案内する。
- [ ] T005 [Verify] 変更を検証する。

## 検証

- `mise run check-schema`：生成物の鮮度の検査を含めた収束の検査。サンドボックスの外で実行する。
- `mise run check-site`：生成物を含めたサイトの構築と検査。
- `mise run check-links`、`mise run check-work-items`：案内の追加と記録の形式。

## リスク

- 生成した JSON の差分が大きく、スキーマ変更のレビューを読みにくくする。`.gitattributes` で `linguist-generated` にして、既定の差分表示で畳む。
- tbls の更新で出力の形が変わり、スキーマを変えていない差分が出る。版を `mise.toml` で固定し、依存の更新と同じ変更で再生成する。
