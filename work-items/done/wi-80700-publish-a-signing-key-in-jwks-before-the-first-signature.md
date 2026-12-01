---
status: completed
---

# 鍵を使う主体と同時に鍵を作り、最初の署名より前から公開する

鍵の集合（テナント、用途、スコープの組）を、それを使う主体の作成で作るようにし、署名、JWKS、メタデータ、ローテーションは鍵を作らなくなった（REQ-SIGNINGKEYS-016 を追加）。
テナントは保存の後に `signing`、`oidc_signing`、`id_jag_signing`、`xml_federation_signing` の `default` を作り、失敗したらテナントを取り消して 503 `key_store_unavailable` を返す（REQ-TENANCY-025、`CreateTenant`）。
起動時の default テナントの確認は、欠けた集合を毎回補う。
SAML の追加の IdP プロファイルとマネージド型 Gateway の資源登録は、保存の前にそれぞれのスコープの鍵を作る（REQ-SAML-004、`CreateSamlIdentityProviderProfile`）。
`Active` の鍵のない集合のローテーションは 404 `key_not_found` になり、集合を作らない（REQ-SIGNINGKEYS-001、`RotateTenantSigningKey`）。
判断：JWKS の取得で欠けた鍵を作る案は、公開の入口ごとに同じ対処が要るので採らなかった。テナントの鍵は `tenants` を参照するので保存の後に作り、失敗時は取り消す。
鍵の集合のライフサイクルは `docs/modules/signing-keys/data.md` に、取り消しの失敗で残るリスクは同じモジュールのリスクに記した。主体の削除による鍵のアーカイブは wi-15220 が扱う。
