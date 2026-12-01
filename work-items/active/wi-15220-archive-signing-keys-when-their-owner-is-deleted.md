---
status: pending
authors: [tn]
risk: medium
created_at: 2026-12-02
priority: p2
group: spec-conformance
depends_on: [wi-80700-publish-a-signing-key-in-jwks-before-the-first-signature]
change_kind: feature
affected_spec:
  - { path: docs/modules/saml/features/idp-profile.md, requirement: REQ-SAML-004 }
  - { path: docs/modules/oauth2/features/hosted-mcp.md, requirement: REQ-OAUTH2-091 }
  - { path: docs/modules/signing-keys/features/lifecycle.md, requirement: REQ-SIGNINGKEYS-010 }
---

# 鍵を使う主体を削除したとき、その鍵の集合の鍵をアーカイブする

## 動機

[[wi-80700-publish-a-signing-key-in-jwks-before-the-first-signature]] で、鍵の集合（テナント、用途、スコープの組）を、それを使う主体と同時に作るようにした（[鍵の集合のライフサイクル](../../docs/modules/signing-keys/data.md#鍵の集合のライフサイクル)）。
主体の削除は集合を変えないので、削除した SAML の追加の IdP プロファイルと、マネージド型 Gateway の資源登録の鍵は、どこからも使われないまま `Active` で残る。
2026-12-02 に、`handleDeleteIDPProfile`（`backend/saml/internal/handlers_http/admin_idp_profile_handler.go`）と `handleDeleteAdminMcpResourceServer`（`backend/oauth2/internal/handlers_http/admin_mcp_resource_server_handler.go`）が鍵に触れないことを確かめた。

残った `Active` の鍵は、鍵の一覧と健全性の表示に主体のない集合として現れ、周期のバッチが回し続ける。
秘密鍵の素材が目的なく有効なまま残ることは、鍵の管理の最小化に反する。

## 対象範囲

- 主体の削除のとき、その集合の `Active`、`Prepared`、`Verifying` の鍵を `Archived` にし、鍵素材は監査のために保持する。
- 削除の後に同じ ID の集合が署名、公開、ローテーションに使われないことを要件にする。
- 削除とアーカイブの順序、アーカイブの失敗の扱い（削除を拒否するか、後で回収するか）を決める。
- 周期のバッチが、アーカイブした集合を回さないことを確かめる。

## 対象外

- テナントの削除。テナントは削除の API を持たない。
- 鍵素材の完全な削除。アーカイブした鍵素材の保管は[署名鍵のライフサイクル](../../docs/modules/signing-keys/features/lifecycle.md#モデル)の保管期間に従う。

## 設計

未着手。
着手時に、Keycloak の鍵プロバイダーのコンポーネントの削除と、レルムの削除での鍵の扱いを調べて比べる。
`Active` の鍵は管理者の無効化では `Archived` にできない（REQ-SIGNINGKEYS-010）ので、主体の削除による遷移を状態遷移の表へ足す。
主体を所有するモジュール（Saml、OAuth2）から SigningKeys のアーカイブの操作を呼ぶ向きは、作成の操作と同じ経路を使う。

## 計画

1. 主体の削除の経路と、残った集合を列挙する経路（鍵の一覧、健全性、バッチ）を読む。
2. 製品を比べ、状態遷移と要件を書いてから実装する。

## タスク

- [ ] T001 [Research] 削除の経路と製品の扱いを確かめる。
- [ ] T002 [Spec] 主体の削除による遷移と要件を書く。
- [ ] T003 [App] RED と GREEN。
- [ ] T004 [Verify] 差分から選んだ検査を実行する。

## 検証

- SAML の追加の IdP プロファイルと Gateway の資源登録を削除した後、その集合の鍵が `Archived` になり、JWKS、メタデータ、鍵の一覧の有効な鍵に現れないこと。

## リスク

削除とアーカイブが別々に確定するので、片方だけが確定した状態の扱いを決めないと、主体のない `Active` の鍵か、鍵のない主体が残る。
