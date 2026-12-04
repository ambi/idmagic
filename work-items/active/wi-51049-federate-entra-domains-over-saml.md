---
status: pending
authors: ["tn"]
risk: high
reversibility: reversible
created_at: 2026-12-05
priority: p3
group: directory-and-entra
depends_on: [wi-30759-one-microsoft-365-application-per-entra-tenant]
change_kind: feature
affected_spec:
  - { path: docs/modules/ws-federation/features/relying-party.md, requirement: REQ-WSFEDERATION-001 }
  - { path: docs/modules/saml/features/sso.md, requirement: REQ-SAML-006 }
---

# Entra ID のドメインフェデレーションを SAML 2.0 でも構成できるかを判断する

## 動機

Entra ID のドメインフェデレーションは、`preferredAuthenticationProtocol` に `wsFed` と `saml` を受け付ける（[internalDomainFederation resource type](https://learn.microsoft.com/en-us/graph/api/resources/internaldomainfederation?view=graph-rest-beta)、要約、2026-12-05）。
IdMagic の Entra の連携は WS-Federation と WS-Trust だけで構成する。 [Entra の定型設定](../../backend/wsfederation/domain/entra.go)
画面に WS-Federation と表示されるため、SAML でも構成できるのではないかという疑問が出た（2026-12-05）。

OpenID Connect は、社員のサインインのドメインフェデレーションには使えない。
Microsoft が OIDC の IdP を受け付けるのは External ID と、MFA だけを外部に任せる仕組みである。この点は着手時に Microsoft の文書で確かめる。

新しい方式の採否の判断から始めるので、`directory-and-entra` の基準の p3 とする。

## 対象範囲

- SAML 2.0 による Entra のドメインフェデレーションで、使えなくなるクライアントと機能（WS-Trust を使うリッチクライアント、ハイブリッド参加など）を Microsoft の文書で確かめ、採否を判断する。
- 採る場合は、[[wi-30759-one-microsoft-365-application-per-entra-tenant]] が決めたとおりアプリが連携を所有するので、Okta と同じくアプリごとのサインインの方式として WS-Federation と SAML 2.0 を選べるようにし、SAML の発行と PowerShell の設定値を用意する。
- 採らない場合は、WS-Federation を使う理由を画面と文書に短く示す。

## 対象外

- OpenID Connect によるフェデレーション。Entra が受け付けないため扱わない。
- Microsoft Graph による自動化。[[wi-33604-automate-entra-domain-federation-through-microsoft-graph]] が扱う。

## 設計

### 既存製品との比較

着手時に、Okta、PingFederate、Shibboleth が Entra の連携でどちらのプロトコルを選ばせるかを調べて書く。
Okta の Office 365 のアプリは、サインオンの方式に WS-Federation（自動と手動）と SAML 2.0 を選べる（起票時の記憶であり、着手時に確かめる）。

## 計画

採否を判断してから仕様を書く。

## タスク

- [ ] T001 [Design] Microsoft の制約と同種の製品を調べ、採否を判断する。
- [ ] T002 [Spec] 採る場合は仕様を書く。
- [ ] T003 [App] 実装する。
- [ ] T004 [Verify] 変更を検証する。

## 検証

- 採る場合は、SAML の応答の形を Entra の要求（NameID、ImmutableID、IssuerUri）と照合するテストを足す。実テナントでの確認は [[wi-79-entra-real-tenant-end-to-end-verification]] に加える。

## リスク

プロトコルの切り替えは、Entra 側の設定の書き換えを伴う。
既存の WS-Federation の構成を既定のまま保つ。
