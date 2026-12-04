---
status: pending
authors: ["tn"]
risk: high
reversibility: irreversible
created_at: 2026-12-05
priority: p2
group: directory-and-entra
depends_on: []
change_kind: feature
affected_spec:
  - { path: docs/modules/application/features/catalog.md, requirement: REQ-APPLICATION-019 }
  - { path: docs/modules/ws-federation/features/relying-party.md, requirement: REQ-WSFEDERATION-001 }
  - { path: docs/modules/ws-federation/features/passive-sign-in.md, requirement: REQ-WSFEDERATION-002 }
---

# Microsoft 365 のアプリと Entra ID の連携の関係を決め、Entra のテナントごとにアプリを持てるようにする

## 動機

Entra ID のドメインフェデレーションでは、Microsoft はどの Entra のテナントからも同じ realm（`urn:federation:MicrosoftOnline`）で IdMagic へ要求する。
そのため IdMagic は IdMagic のテナントに Entra の RP を一つだけ持ち、異なる Entra のテナントのドメインも同じ RP にまとめる。 [Entra の定型設定](../../backend/wsfederation/domain/entra.go)
REQ-APPLICATION-019 は、この一つの RP に Microsoft 365 のアプリを一つ関連付ける。
複数の Microsoft 365 のテナントを持つ組織は、テナントごとに割り当て、サインインポリシー、ポータルの表示を分けられない。

また、今のモデルでは連携（RP とドメイン）が本体であり、アプリは後から関連付けるアクセスの制限である。
Okta などは、Office 365 のアプリの中でドメインとフェデレーションを設定し、アプリが連携を所有する形をとる。
どちらのモデルを採るかで、アプリの削除と無効化（[[wi-96392-delete-and-disable-microsoft-365-application]]）、プロトコルの選択（[[wi-51049-federate-entra-domains-over-saml]]）、画面の入口が変わる。

ほかの二つの項目の前提を決めるので、`directory-and-entra` の基準の p3 より上げて p2 とする。

## 対象範囲

- モデルの判断：アプリが連携を所有する（アプリごとにドメインと信頼の設定を持つ）か、連携にアプリを関連付ける今の形を保つかを、同種の製品と Entra の制約から決め、設計に記録する。
- 判断したモデルで、Entra のテナントごとに Microsoft 365 のアプリを持てるようにする。要求のドメイン（UPN の接尾辞）から、対象の Entra のテナントとアプリを決める。
- 既存の一つのアプリと一つの RP の構成を、新しいモデルへ移す。

## 対象外

- アプリの削除と無効化の操作。モデルの判断を受けて [[wi-96392-delete-and-disable-microsoft-365-application]] が扱う。
- SAML による連携。[[wi-51049-federate-entra-domains-over-saml]] が扱う。
- Microsoft Graph による自動化。[[wi-33604-automate-entra-domain-federation-through-microsoft-graph]] が扱う。

## 設計

### 判断する問い

- Entra のテナント ID は今は任意の入力である。テナントごとにアプリを分けるなら、ドメインごとのテナント ID を必須にするか、確認ファイルの観測値から決めるか。
- 同じ realm の要求から、どのアプリのアクセス条件を適用するかは、名前の解決（UPN のドメイン）の後にしか決まらない。今の判定の順序（RP の特定、利用者の認証、アプリの判定）で足りるかを確かめる。
- IssuerUri はドメインごとに持つ。署名鍵をアプリごとに分ける必要があるか。

### 既存製品との比較

着手時に、Okta、Microsoft Entra のほかの IdP（AD FS、PingFederate、OneLogin）が、複数の Microsoft 365 のテナントとアプリの削除をどう扱うかを調べて書く。
起票時に確認した事実は次のとおり（2026-12-05、要約）。

- Okta は、自動の WS-Federation で一つの Office 365 のアプリに同じテナントの複数のドメインをまとめられる。手動の方式ではドメインごとにアプリを分ける。別のテナントをどう扱うかを明記した文書は見つけていない（[Okta: Federate multiple Office 365 domains in a single app instance](https://help.okta.com/en-us/content/topics/apps/office365/multiple-domains-support.htm)）。

## 計画

1. モデルの判断を設計に書き、利用者と合意する。
2. 仕様（REQ-APPLICATION-019 と RP の定型設定）を変え、移行を設計する。
3. 実装する。

## タスク

- [ ] T001 [Design] 同種の製品を調べ、モデルを判断する。
- [ ] T002 [Spec] 仕様と移行を更新する。
- [ ] T003 [App] 実装する。
- [ ] T004 [Verify] 変更を検証する。

## 検証

- 判断の後に選ぶ。少なくとも、別の Entra のテナントのドメインの利用者に別のアプリの割り当てとポリシーが適用されることを HTTP の統合テストで確かめる。

## リスク

アプリと RP の対応を変えると、既存のテナントのサインインの可否が変わる。
移行で、既存のアプリの割り当てとポリシーを保つ。
