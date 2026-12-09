---
status: completed
---

# ワークロード ID 連携先の鍵の取得元を、URL から取得するか貼り付けるかの二者択一にする

- ワークロード ID 連携先の登録と編集の画面で、署名の検証に使う鍵を「URL から取得する / 貼り付ける」の二者択一にし、選んだ方の欄だけを示して送るようにした。エージェントの公開鍵の渡し方と同じ形である。SPIFFE の貼り付けるバンドルも詳細設定から出した。
- サーバーも取得元を一方に限った（REQ-WORKLOADIDENTITY-008）。登録で両方を指定すると 422 `workload_trust_bundle_jwks_source_conflict`（EX-WORKLOADIDENTITY-008-04）で拒否し、更新で一方を指定するともう一方を消す。空の `jwks_uri` は指定しなかったものとして扱う。これまでは一度入れたインラインの鍵を消せず、両方を持つと検証はインラインの鍵を使うのに詳細の画面は URL を示していた。
- 規則はユースケースの入力で掛け、両方を持つ既存の設定は移行しない。検証はこれまでどおりインラインの鍵を使い、詳細の画面もそちらを示す。取得元を指定する更新で一方に揃う。
- 空の `jwks_uri` で URL を消していた API の使い方は、以後は取得元を変えない。代わりに `jwks` を指定する。
- 検証：`verify-changed -- main`（test-go、verify-ui）、`check-repository -- main`、`test-ui-e2e-file -- tests/e2e/workload-identity-setup.spec.ts`。
