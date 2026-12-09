---
status: pending
authors: [tn]
risk: medium
reversibility: reversible
created_at: 2026-12-10
priority: p3
group: workload-identity
depends_on: []
change_kind: feature
affected_spec:
  - { path: docs/modules/workloadidentity/features/attestation-exchange.md, requirement: REQ-WORKLOADIDENTITY-001 }
  - { path: docs/modules/oauth2/features/client.md, requirement: REQ-OAUTH2-089 }
  - { path: docs/modules/identity-management/features/agent.md, requirement: REQ-IDMANAGEMENT-104 }
---

# Kubernetes と OIDC のワークロードのトークンを、Agent のクライアント認証のアサーションとして受け付ける

## 動機

2026-12-10 に確かめた時点で、鍵を持たずに Agent が認証できるのは SPIFFE の JWT-SVID（`spiffe_jwt` のクライアント、REQ-OAUTH2-089）だけである。
`oidc` の信頼設定（Kubernetes の ServiceAccount トークン、外部の OIDC の発行者）の証明は Token Exchange の `subject_token` に限られ、要求するクライアント自身の認証を別に求める（REQ-WORKLOADIDENTITY-001）。
Agent に束縛できるクライアントの認証方式は `private_key_jwt`、`tls_client_auth`、`spiffe_jwt` だけなので、SPIRE を使わない Kubernetes のワークロードは、ServiceAccount トークンを持っていても秘密鍵を配る必要がある。

[wi-46542](../done/wi-46542-choose-workload-attestation-as-an-agent-credential.md) は、この制約のために、Agent の資格情報の画面で鍵と同列に示すワークロードの証明を SPIFFE だけにし、この項目を対象外として切り出した。

優先度は workload-identity の基準の p2 から始め、新しい認証方式であり、求める利用者をまだ挙げられないので p3 とした。
比べた項目は、同じグループの [wi-76418](wi-76418-exchange-spire-issued-jwt-svid-end-to-end.md)（既存の経路の確認、p2）と [wi-73570](wi-73570-accept-x509-svid-over-mtls.md)（新しい証明の手段）である。
SPIRE を使わない Kubernetes での鍵なしの認証を求める利用者が現れたら、p2 へ見直す。

## 対象範囲

- `oidc` の信頼設定が検証できる外部のトークンを、Agent に束縛したクライアントの `client_assertion`（`urn:ietf:params:oauth:client-assertion-type:jwt-bearer`）として受け付ける認証方式を足す。
- 受け付けたトークンの主体を、既存の関連付けで Agent に対応付け、要求のクライアントがその Agent に束縛されていることを確かめる。
- Agent の資格情報の画面と登録の画面で、ワークロードの証明の選択肢を `oidc` の信頼設定へ広げる。

## 対象外

- X.509-SVID などの新しい証明の手段。[wi-73570](wi-73570-accept-x509-svid-over-mtls.md) が扱う。
- 既存の Token Exchange の経路の変更。

## 設計

### 既存製品との比較

[wi-46542](../done/wi-46542-choose-workload-attestation-as-an-agent-credential.md) の設計の比較（2026-12-10、公式文書の検索結果の要約）を出発点にする。
Microsoft Entra ID は、外部の発行者のトークンを `client_assertion` としてそのまま受け付け、フェデレーション資格情報だけで鍵を要らなくする。
Google Cloud と AWS は、クライアント認証なしの Token Exchange（STS、`AssumeRoleWithWebIdentity`）で外部のトークンを受け付ける。
着手時に一次資料の本文を読み、`client_assertion` の `aud`、`jti` の再生の確認、最大 TTL の扱いを比べる。

### 未解決の問い

- 新しい認証方式の名前と、メタデータの `token_endpoint_auth_methods_supported` への載せ方。
- `aud` に求める値。`spiffe_jwt` と同じくテナントの発行者識別子だけにするか、信頼設定の受理する audience を使うか。
- Bearer のトークンを提示するだけで認証になるので、`jti` のないトークン（Kubernetes の ServiceAccount トークン）の再生をどう抑えるか。

## 計画

1. 一次資料を読み、問いを解決して設計に書く。
2. 標準の対応、要件、TypeSpec を更新する。
3. OAuth2 のクライアント認証と WorkloadIdentity の検証、画面の順に実装する。

## タスク

- [ ] T001 [Research] Entra ID のフェデレーション資格情報と、関連する標準のクライアント認証の規則を読む。
- [ ] T002 [Spec] 認証方式と要件を足す。
- [ ] T003 [Backend] クライアント認証で `oidc` の信頼設定のトークンを検証する。
- [ ] T004 [UI] ワークロードの証明の選択肢を `oidc` の信頼設定へ広げる。
- [ ] T005 [Verify] 変更を検証する。

## 検証

- `mise run test-go-changed`
- `mise run test-ui-unit-file`
- `mise run verify-changed`

## リスク

- Bearer のトークンだけで認証できる経路が増える。漏えいしたトークンの有効期間と再生の扱いを、`spiffe_jwt` と同じ水準で決めてから公開する。
