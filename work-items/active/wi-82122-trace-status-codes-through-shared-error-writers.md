---
status: pending
authors: [tn]
risk: medium
reversibility: reversible
created_at: 2026-12-06
priority: p2
group: api-contract
depends_on: [wi-55579-align-existing-contract-drift-with-typespec]
change_kind: tooling
spec_impact: { kind: none, reason: "既存の HTTP ステータスと TypeSpec の宣言を照合する検査を変更する。API が返すステータス、本文、Problem Details とイベントの契約は変えない。" }
---

# 共有エラー変換が返す HTTP ステータスを操作ごとに照合する

## 動機

[wi-55579](../done/wi-55579-align-existing-contract-drift-with-typespec.md) で、検出済みの契約の不一致を解消した。
2026-12-06 時点で、[解析漏れの記録](../../tools/check/operation-drift-debt.json) のステータス検査には 321 操作で 380 件が残り、そのうち 378 件が `unread writer` である。
`WriteAccountError` は 27 件、`writeApplicationError` は 21 件に現れる。
共有の変換関数に渡すエラーの候補を追えないと、その経路が返すステータスの宣言漏れは静的解析で検出できず、変更時の契約テストで補うことになる。

## 対象範囲

- ステータス検査が、共有のエラー変換を呼ぶ操作について、到達し得る応答を根拠付きで特定できる範囲を広げる。
- Authentication の `WriteAccountError` と Application の `writeApplicationError` を起点に、実際の呼び出し元とエラーの出所を照合する。
- 解析で解決した理由だけを `status.gaps` から除き、変更前後の件数を理由と操作 ID で比較する。

## 対象外

- HTTP の振る舞いおよび TypeSpec の変更。新たな不一致を検出した場合は、該当する操作と条件を別の作業項目に記録する。
- 本文の解析器の拡張。HTTP 応答型の整理に伴う本文側の再集計は [wi-84348](../done/wi-84348-separate-http-response-shapes-from-domain-models.md) が扱う。
- ルートの発見と、上記の方式が届かない解析漏れの調査。

## 設計

エラーの生成元から変換まで、既存の呼び出し先の解決を使って追う。
呼び出し元から渡り得るエラーと変換の分岐を対応付けられる場合に、その操作のステータスとして TypeSpec と照合する。
実装前に、対象操作ごとに解決できる種類と、インターフェース越しの呼び出しなどで追跡できない種類を確認する。
応答の候補を判定できない呼び出しは解析漏れとして記録し、[変更操作の代替証拠](../../docs/development/testing.md#変更操作の代替証拠) を適用する。

変換関数にある全ステータスをすべての呼び出し元へ割り当てると、操作から到達しない分岐でも未宣言と判定する。
操作ごとにステータスを別表で登録すると、Go と TypeSpec に続く三つ目の記録を更新する必要がある。
呼び出し元で根拠をたどれる分岐から実装し、実際の呼び出し元に即したテストで正負の両方を確かめる。

## 計画

1. 二つの共有変換を使う操作と、変換に渡るエラーの生成元を照合し、同じ規則で追える範囲を決める。
2. 到達する未宣言のステータスを検出するケース、別操作だけで到達するステータスを除くケース、追跡が途中で止まるケースを検査器のテストに追加する。
3. 検査器を更新し、解消した解析漏れと追跡を続ける解析漏れを集計する。

## タスク

- [ ] T001 [Inventory] 対象操作、エラーの生成元、共有変換の分岐と TypeSpec の応答を突き合わせる。
- [ ] T002 [Tooling] 操作ごとに共有変換が返すステータスを照合し、到達性と解析漏れをテストで区別する。
- [ ] T003 [Verify] 本番ツリーで検査を実行し、解消した項目を台帳から除いて前後の件数を示す。

## 検証

- `mise run test-tools-file -- check/src/status-drift.test.ts` で、宣言漏れの検出、到達しない分岐の除外、追跡が不完全な経路の報告を確認する。
- `mise run test-tools-file -- check/src/operation-drift-debt.test.ts` と `mise run check-status-drift` で、実際の解析漏れと台帳が一致し、新規の解析漏れを拒否することを確かめる。
- `mise run verify-changed` で、検査器と影響する範囲の検証を実行する。

## リスク

エラーの出所を取り違えると、到達しないステータスを誤って報告したり、実際の宣言漏れを見逃したりする。
同じ変換を使う複数操作で起こるエラーを変え、操作ごとの判定を確かめる。
