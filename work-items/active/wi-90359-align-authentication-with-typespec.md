---
status: pending
authors: [tn]
risk: medium
reversibility: reversible
created_at: 2026-12-05
priority: p2
group: api-contract
depends_on: [wi-12283-detect-undeclared-errors-and-unread-operations]
change_kind: bugfix
affected_spec:
  - { path: spec/modules/authentication/main.tsp, symbol: IdMagic.Authentication.Operations.SubmitBrowserLogin }
---

# Authentication の Problem Details コードを TypeSpec にそろえる

## 動機

ログイン、外部認証連携、MFA、通知設定、信頼済みデバイスの応答から、`invalid_credentials`、`federation_failed`、`invalid_totp`、`mandatory_notification_category`、`trusted_device_not_found` などのコードが照合に残った。共有のアカウント用変換は複数機能の分岐を持つ。
検出元は [[wi-12283-detect-undeclared-errors-and-unread-operations]] の許容リストである。

## 対象範囲

- 許容リストの Authentication にある 17 コードについて、実際に到達する操作と条件を確認し、応答の union と実装をそろえる。

## 対象外

- ほかの Context の照合結果と静的解析器の対応範囲の拡大。

## 設計

TypeSpec の応答と機能要件を基準に、ハンドラーから書き込みまでの経路を確かめる。
契約または実装の修正により解消した項目を許容リストから外す。
汎用の Problem Details や名前の似たモデルで一律に吸収すると、呼び出し元が使えるコードや項目を特定できない。

## 計画

1. 既存の要件、TypeSpec、実装とテストを確認し、食い違いごとに合わせる側を決める。
2. 公開の応答または発行されたイベントを観測する検査を追加し、照合を通す。

## タスク

- [ ] T001 [Spec] 照合結果と公開契約を確認する。
- [ ] T002 [Acceptance] 契約と実装をそろえ、該当する許容項目を取り除く。

## 検証

- `mise run check-unspecified-vocabulary`
- `mise run check-status-drift`

## リスク

共有の応答型や変換を変更すると、ほかの操作にも影響する。
共有する呼び出し元を確かめ、変更したメディア型と応答を操作単位で検証する。
