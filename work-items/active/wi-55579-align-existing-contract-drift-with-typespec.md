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
  - { path: spec/modules/application/main.tsp, symbol: IdMagic.Application.Operations.AssignApplication }
  - { path: spec/modules/audit/main.tsp, symbol: IdMagic.Audit.Operations.StartAdminAuditExport }
  - { path: spec/modules/authentication/main.tsp, symbol: IdMagic.Authentication.Operations.SubmitBrowserLogin }
  - { path: spec/modules/identity-governance/main.tsp, symbol: IdMagic.IdGovernance.Operations.DecideAccessReview }
  - { path: spec/modules/identity-management/main.tsp, symbol: IdMagic.IdManagement.Operations.UpdateUserProfile }
  - { path: spec/modules/oauth2/main.tsp, symbol: IdMagic.OAuth2.Operations.CreateAdminMcpResourceServer }
  - { path: spec/modules/sourcing/main.tsp, symbol: IdMagic.Sourcing.Operations.TestDirectoryDelegation }
  - { path: spec/modules/tenancy/main.tsp, symbol: IdMagic.Tenancy.Operations.UpdateTenantQuota }
---

# 既存の API 応答とドメインイベントを TypeSpec にそろえる

## 動機

[[wi-12283-detect-undeclared-errors-and-unread-operations]] の検査で、Go が返す HTTP ステータス、レスポンス項目、Problem Details のコードと、Go で生成するドメインイベントの一部に、TypeSpec との食い違いが見つかった。
既知の食い違いは許容リストで追跡している。

## 対象範囲

| Context | 照合対象 |
| --- | --- |
| Application | 割り当ての成功応答に含まれる `updated_at` |
| Audit | テナント管理と制御面の監査エクスポート 10 操作の `503 temporarily_unavailable`、直接返す `internal_server_error`、7 種の `AuditExport*` イベント |
| Authentication | ログイン、外部認証連携、MFA、通知設定、信頼済みデバイスの Problem Details コード |
| IdGovernance | アクセスレビューの競合を表す `access_review_conflict` |
| IdManagement | User、Group、プロフィールの成功応答の属性と状態、拒否時の `attribute_not_editable`、`dynamic_membership_managed_by_rule`、`internal_server_error` |
| OAuth2 | クライアントの `updated_at`、ブラウザーのトランザクションの `can_remember_device` と `second_factor_methods`、クライアント管理、MCP リソースサーバー管理、トランザクションの Problem Details コード |
| Sourcing | Directory Connector の委譲診断が返す `rate_limited` |
| Tenancy | Quota 更新時の `internal_server_error` と `QuotaExceeded` イベント |

## 対象外

- 静的解析器の対応範囲の拡大と、解析漏れだけが記録されている操作の調査。

## 設計

[エラーコードの許容リスト](../../tools/check/returned-problem-debt.json)、[イベントの許容リスト](../../tools/check/event-model-debt.json)、[ステータスと本文の許容リスト](../../tools/check/operation-drift-debt.json) の `findings` を作業の起点にする。
操作から書き込みまでの経路、既存の要件、呼び出し元が使う形式を確認し、差分ごとに実装と宣言のどちらを直すか決める。
共有の変換は呼び出し元ごとに到達する分岐を確認する。
汎用の Problem Details で差分を吸収すると、呼び出し元が扱うコードを公開契約で特定できなくなるため、操作で観測できる応答に合わせる。

## 計画

1. 許容リストに残る食い違いを Context ごとに確認する。
2. 応答とイベントを観測するテストをそろえ、修正できた項目を許容リストから外す。

## タスク

- [ ] T001 [Spec] 対象の要件、TypeSpec、実装を照合し、契約上の応答とイベントを決める。
- [ ] T002 [Acceptance] 公開の応答と発行イベントを観測するテストを整え、実装と TypeSpec の食い違いを解消する。
- [ ] T003 [Verify] 解消した項目を許容リストから除き、検査を通す。

## 検証

- `mise run check-status-drift` と `mise run check-contract-drift` でステータスと本文の差分を検査する。
- `mise run check-unspecified-vocabulary` と `mise run check-event-contract` でエラーコードとイベントの宣言を照合する。
- `mise run verify-changed` で実際に変更した範囲を検証する。

## リスク

共有の応答型や変換を変更すると、ほかの操作にも影響する。
呼び出し元を確認し、変更したメディア型、応答とイベントを対象の公開経路で検証する。
