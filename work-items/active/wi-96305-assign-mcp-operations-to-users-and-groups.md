---
status: pending
authors: [tn]
risk: medium
reversibility: reversible
created_at: 2026-11-30
priority: p2
group: mcp-gateway
depends_on: []
change_kind: feature
affected_spec:
  - { path: docs/modules/oauth2/features/resource-access.md, requirement: REQ-OAUTH2-083 }
  - { path: docs/modules/oauth2/features/hosted-mcp.md, requirement: REQ-OAUTH2-100 }
---

# 管理コンソールで MCP の操作を利用者とグループへ割り当てる

## 動機

MCP のツール操作の割当（`idmagic_mcp_operation` の `invoke`）は、主体が利用者のトークンでは利用者にも求められる（REQ-OAUTH2-083）。
CIBA で操作の明細を承認したトークンは承認した本人を主体にし、Agent を行為者にするので、承認者にも割当が要る。
利用者の委任や、認可コードで接続した汎用の MCP クライアントでも同じである。

管理コンソールで MCP の操作を割り当てる画面は、Agent を主体にするものだけである。
`frontend/src/features/admin-mcp-resource-servers/AdminMcpAgentAccessPage.tsx` と Agent の「利用する MCP リソースサーバー」は `subject_type` が `agent` の関係だけを扱う（2026-11-30 に確認）。
利用者やグループへの割当は、汎用の関係の書き込み（`POST /api/admin/v1/authorization/relation-tuples`）で、不透明な操作の識別子を写して作るしかない。
接続の案内（REQ-OAUTH2-100）は「本人と Agent に利用を割り当てます」と書くが、本人への割当の画面がない。

[[wi-85214-refresh-the-agent-demo-with-current-mcp-features]] のデモでは、承認者の割当を管理 API の関係の書き込みで作っており、自分で設定する手順では承認の場面を試せない。

## 対象範囲

- 接続先の操作ごとに、利用者とグループへの割当を一覧、追加、取消する管理画面。
- Agent の割当と同じ操作の識別子と関係を使い、新しい関係の種類を足さない。
- 接続の案内とデモの手引きから、この画面へ案内する。

## 対象外

- 割当の評価規則そのものの変更。REQ-OAUTH2-083 の論理積は保つ。
- 入れ子のグループの継承は [[wi-289-nested-group-hierarchy-and-inherited-membership]] が扱う。

## 設計

### 既存製品との比較

| 製品と出典 | 読んだ範囲と調査日 | 扱い |
| --- | --- | --- |
| [Cloudflare MCP server portals](https://developers.cloudflare.com/cloudflare-one/access-controls/ai-controls/mcp-portals/) | 2026-11-30。本文の約 8 割 | ポータルとサーバーに Access のポリシーを付け、利用者とグループの条件で使える人を決める |
| [Okta Agent Gateway](https://help.okta.com/OIE/en-us/content/topics/ai-agents/agent-gateway.htm) | 2026-11-30。本文 | ゲートウェイの接続先を Okta の割当で管理する。利用者とグループの割当の画面の詳細は未読 |

着手時に、利用者とグループの割当を操作の単位で持つか接続先の単位で持つかを、Okta の割当の手順を読んでから決める。

## 計画

1. 比較を補い、画面の単位を決める。
2. `spec-change` で管理画面の要件を書く。
3. 画面と E2E を実装し、デモの承認の場面を自分で設定する手順でも試せるようにする。

## タスク

- [ ] T001 [Research] 利用者とグループの割当の画面を比べる。
- [ ] T002 [Spec] 管理画面の要件を書く。
- [ ] T003 [App] 画面を実装する。
- [ ] T004 [Docs] 接続の案内とデモの手引きを更新する。

## 検証

- 画面の単体テストと、利用者の割当で承認後の削除が通る E2E。

## リスク

利用者への割当を広く作れるようにすると、Agent の割当と合わせた論理積の意味が管理者に伝わらないおそれがある。
画面で、利用者の割当だけでは Agent が実行できないことを示す。
