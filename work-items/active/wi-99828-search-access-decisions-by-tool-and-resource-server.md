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
  - { path: docs/modules/oauth2/features/resource-access.md, requirement: REQ-OAUTH2-062 }
  - { path: docs/modules/audit/features/event-search.md, requirement: REQ-AUDIT-005 }
---

# アクセス判定の記録をツール名と接続先で検索し、接続先の画面から辿れるようにする

## 動機

`ResourceAccessEvaluated` は判定ごとの主体、Agent、結果、理由を持つが、MCP のツール名を持たない（`backend/oauth2/domain/events.go`、2026-11-30 に確認）。
カタログ方式のツールは `resourceType` が `idmagic_mcp_operation`、`relation` が `invoke` で共通なので、記録からどのツールの判定かを読めない。
`resourceServerId` は記録にあるが、監査の検索属性（`backend/audit/internal/usecases/audit_search_extractor.go`）に載らず、接続先で絞れない。
MCP リソースサーバーの画面から判定の記録へ移る導線もない。

[[wi-85214-refresh-the-agent-demo-with-current-mcp-features]] は Agent の詳細から判定の記録へのリンクを足したが、接続先からの導線とツールの区別はこの項目に残した。

## 対象範囲

- `ResourceAccessEvaluated` に、MCP のツール操作の判定ではツール名を残す。引数の平文と対象の識別子は残さない既存の判断を保つ。
- 監査の検索属性に接続先とツール名を足し、検索の画面で条件にできるようにする。
- MCP リソースサーバーの詳細から、その接続先の判定に絞った監査の検索へのリンクを置く。

## 対象外

- 上流の業務の成否の記録。Gateway のログと上流が持つ。
- 判定の記録の保持期間の変更。

## 設計

### 既存製品との比較

| 製品と出典 | 読んだ範囲と調査日 | 扱い |
| --- | --- | --- |
| [Okta: View Agent Gateway activity](https://help.okta.com/OIE/en-us/content/topics/ai-agents/agent-gateway-activity.htm) | 2026-11-30。本文 | ゲートウェイの画面に 30 日分のツール呼び出しを並べる。記録の項目は書かれていない |
| [Cloudflare MCP server portals](https://developers.cloudflare.com/cloudflare-one/access-controls/ai-controls/mcp-portals/) | 2026-11-30。ログの節は要約だけ | ポータルとサーバーごとに、時刻、状態、サーバー、機能、所要時間のログを持つ（要約による） |

着手時に Cloudflare のログの節を本文で読み直し、ツール名を検索の条件にする粒度を決める。
ツール名は登録者が決める名前であり、個人データを含まない前提を確かめる。

## 計画

1. 比較を補い、記録と検索属性の差分を決める。
2. `spec-change` で REQ-OAUTH2-062 と監査の検索の要件を更新する。
3. 記録、検索属性、画面のリンクを実装する。

## タスク

- [ ] T001 [Research] Cloudflare のログの節を読み直す。
- [ ] T002 [Spec] 記録と検索の要件を書く。
- [ ] T003 [App] 記録、検索属性、リンクを実装する。

## 検証

- 記録の内容と検索の絞り込みを Go のテストで、リンクを画面の単体テストで確かめる。

## リスク

検索属性を足すと、既存の記録には値がなく、絞り込みに出ない。
画面で、属性の追加より前の記録が条件に一致しないことを示す。
