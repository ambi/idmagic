---
status: pending
authors: [tn]
risk: low
reversibility: reversible
created_at: 2026-12-05
priority: p2
group: design-conformance
depends_on: []
change_kind: maintenance
spec_impact: { kind: none, reason: "同じ行を受け入れて同じ行を拒否する等価な CHECK へ書き直し、規則違反を静的検査で拒否する。テーブル、カラム、規範シナリオ、TypeSpec の契約は変えない。" }
---

# mcp_tool_catalogs の CHECK を psqldef が読める形へ書き直し、同じ形の再発を検査で防ぐ

## 動機

[スキーマ管理](../../docs/design/data/schema-management.md#psqldef-の性質から来る規則)は、二つの条件が同時に成り立つか同時に成り立たないことを求める `CHECK` を、`(P) = (Q)` ではなく `(P AND Q) OR (NOT P AND NOT Q)` の形で書くと定める。
`psqldef` の汎用パーサーが括弧で囲んだ真偽値どうしの `=` を読めず、望ましいスキーマと現在のスキーマが別のパーサーで解析されると差分が収束しないためである。
規則は 2026-10-08 のコミット `f02539d3d` で入り、同じ文書は、ファイル内の別の文が両側を同じ代替パーサーへ落とすと検査が偶然合格するので、検査だけには頼れないと書く。

`infra/schema/postgres.sql` の `mcp_tool_catalogs_previous_together` は、規則の後の 2026-11-08 のコミット `9d6fabc9a` で、禁じた形のまま入った（2026-12-05 に確認）。

```sql
(previous_tools IS NULL) = (previous_complete IS NULL) AND (previous_tools IS NULL) = (changed_at IS NULL)
```

`mise run check-schema` は現在通るが、規則が述べる偶然の合格と区別できない。
規則を守らせる静的検査がないので、同じ形は今後も入り得る。

## 対象範囲

- `mcp_tool_catalogs_previous_together` を、三つのカラムが揃って `NULL` か、揃って非 `NULL` かを直接述べる形へ書き直す。
- `mise run check-schema-tables` が、`postgres.sql` の文字列の外にある `) = (` の形（括弧で囲んだ式どうしの `=`）を拒否する。

## 対象外

- `psqldef` の継続採用の判断。
- 汎用パーサーが読めないほかの構文の網羅的な検出。規則の表にある形だけを扱う。

## 設計

### 書き直す形

```sql
(previous_tools IS NULL AND previous_complete IS NULL AND changed_at IS NULL)
OR (previous_tools IS NOT NULL AND previous_complete IS NOT NULL AND changed_at IS NOT NULL)
```

`IS NULL` は `NULL` を返さないので、元の式の両辺は常に真か偽であり、二つの式はすべての行で同じ値になる。
三つのカラムの `NULL` と非 `NULL` の 8 通りの組を PostgreSQL で評価し、元の式と一致することを確かめる。

### 検査

`tools/check/src/schema-tables.ts` の `sqlComments` と同じ走査（単一引用符の文字列、二重引用符の識別子、ドル引用符を読み飛ばす）で、閉じ括弧、空白、`=`、空白、開き括弧の並びを探す。
走査を共有するため、文字列の外の文字だけを返す関数へ抜き出し、コメントの検出とこの検出の両方が使う。
関数呼び出しの引数どうしの比較（`lower(a) = lower(b)`）は、`=` の右が開き括弧で始まらないので当たらない。
`(a) = (b)` の形の正当な比較が将来必要になれば、そのとき例外の書き方を決める。

## 計画

1. 検査をテストから足し、現在の `postgres.sql` で失敗することを確かめる。
2. 制約を書き直し、8 通りの組で元の式と一致することを確かめる。
3. 収束を確かめる。

## タスク

- [ ] T001 [Check] 括弧で囲んだ式どうしの `=` を拒否する検査を足す。
- [ ] T002 [Schema] `mcp_tool_catalogs_previous_together` を書き直す。
- [ ] T003 [Verify] 変更を検証する。

## 検証

- `schema-tables.test.ts`：`) = (` の検出、文字列の中の同じ並びの無視、関数呼び出しどうしの比較の無視。
- `mise run check-schema-tables`：現在の `postgres.sql` に禁じた形がないこと。
- `mise run check-schema`：書き直した制約の収束と、生成物の更新。サンドボックスの外で実行する。

## リスク

- 書き直しは制約の定義を変えるので、既存の環境への適用で制約の削除と追加が出る。テーブルの行を走査して検証するが、ツールカタログの行数は MCP リソースサーバーの数に限られる。
