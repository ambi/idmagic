---
status: completed
---

# HTTP 応答の表現をドメイン型から分離し、アダプターで変換する

HTTP 応答がドメインの構造体を直接シリアライズする箇所を、各モジュールの HTTP アダプターが持つ応答型と明示的な変換へ置き換えた。
着手前後の JSON の形（名前、順序、省略条件、ポインター、配列、マップ）は一致し、条件の `MarshalJSON` を応答型のフィールドとして明示した 1 か所だけが表記上変わった。
基底が文字列で独自の符号化を持たない列挙型は、値が外部の語彙そのものなので応答型にそのまま使うと決め、設計ガイドラインの型の共有の基準に書いた。
プロトコルのメッセージ型、`shared/spec` の AuthorizationDetail、CLI 出力、Connector API への要求本文は除外した。
応答型の明示で `check-contract-drift` が新たに照合した操作に既存の不一致が出たため、検査の `allOf` の扱いを直した。
spec-diff のとおり、TypeSpec は `TenantSummaryResponse` に既存の出力の `endpoint_style` と `password_policy_updated_at` を宣言し、応答の `IdentityProviderConnection` から書き込み専用の `secret_reference` を外した。応答そのものは変えていない。
現行リスクの該当行を削除し、解消した解析の漏れを `tools/check/operation-drift-debt.json` から外した。
