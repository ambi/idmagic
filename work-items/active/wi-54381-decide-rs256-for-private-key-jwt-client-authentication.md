---
status: pending
authors: [tn]
risk: medium
created_at: 2026-12-02
priority: p2
group: spec-conformance
depends_on: []
change_kind: feature
affected_spec:
  - { path: docs/modules/oauth2/features/client.md, requirement: REQ-OAUTH2-007 }
  - { path: docs/modules/oauth2/features/protocol-endpoints.md, requirement: REQ-OAUTH2-014 }
  - { path: docs/modules/oauth2/standards.md, requirement: RFC7518-SIGNATURE-ALGORITHMS }
  - { path: spec/modules/oauth2/main.tsp, symbol: IdMagic.Contract.Token }
---

# private_key_jwt のクライアント認証で RS256 を採るか決める

## 動機

OpenID Foundation の Dynamic OP 計画は、動的登録したクライアントのアサーションを RS256 で署名する。
IdMagic は `private_key_jwt` の受理方式として PS256、ES256、PS384 を広告し、RS256 のアサーションをトークンエンドポイントで `invalid_client` として拒否する。
このため、動的登録と認可が成立しても、`oidcc-idtoken-rs256` などの試験はトークンを得られず中断する。
Discovery の勧告への対応を決める項目なので p2 とする。

## 対象範囲

- 通常の OIDC クライアントが RS256 でアサーションに署名できるようにするか、利用側への影響を調べて決める。
- 採る場合は、Discovery の広告とトークンエンドポイントの受理をそろえる。
- 採らない場合は、勧告から外れる理由と、クライアントが選ぶべき署名方式を記録する。

## 対象外

- IdMagic が発行する ID トークンの RS256。wi-19032 で対応済みである。
- Dynamic のほかの不足機能と、FAPI プロファイルの署名方式の変更。

## 設計

2026-12-02 に [OpenID Connect Discovery 1.0 §3](https://openid.net/specs/openid-connect-discovery-1_0.html#ProviderMetadata) の本文を確認した。
`token_endpoint_auth_signing_alg_values_supported` は任意のメタデータであり、条文はクライアント認証で RS256 を使えるようにすることを SHOULD としている。
Dynamic の実行ログと、主要製品が通常の OIDC クライアントに提供する署名方式を照合して採否を判断する。

## 計画

採否を決めた後に対応する規範を更新し、広告とトークン要求を同じ実行で検証する。

## タスク

- [ ] T001 主要製品の扱いと FAPI の制約を調べ、RS256 の採否と適用範囲を決める。
- [ ] T002 決定を仕様、必要な実装、適合試験の期待値へ反映する。

## 検証

- `mise run test-conformance -- --rerun 4` の `oidcc-idtoken-rs256` で、クライアントアサーションに対する決定どおりの結果を確認する。
- 受け入れる方式を変える場合は、広告どおりに認証できること、および署名が不正なアサーションと FAPI で許可しない方式を拒否することを確かめる。

## リスク

通常の OIDC のために受理方式を増やすと、共有する検証処理を通じて FAPI の許可範囲まで広がり得る。
プロファイルの制約を含めて検証する。
