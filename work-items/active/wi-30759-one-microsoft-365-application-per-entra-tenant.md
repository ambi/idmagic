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

- Microsoft 365 のアプリが連携を所有するモデル（設計を参照）へ移し、Entra のテナントごとにアプリを持てるようにする。
- アプリごとのエンドポイントで、要求の経路からアプリとアクセス条件を決める。
- 既存の一つのアプリと一つの RP の構成を、新しいモデルへ移す。

## 対象外

- アプリの削除と無効化の操作。モデルの判断を受けて [[wi-96392-delete-and-disable-microsoft-365-application]] が扱う。
- SAML による連携。[[wi-51049-federate-entra-domains-over-saml]] が扱う。
- Microsoft Graph による自動化。[[wi-33604-automate-entra-domain-federation-through-microsoft-graph]] が扱う。

## 設計

### モデルの判断

Microsoft 365 のアプリが連携を所有するモデルを採る（2026-12-05、利用者と合意）。
一つのアプリは一つの Entra のテナントに対応し、そのテナントのドメインと信頼の設定をアプリの中に持つ。

- **アプリごとのエンドポイント**：Entra に登録する PassiveSignInUri、ActiveSignInUri、MetadataExchangeUri、SignOutUri の経路にアプリの ID を含める。Entra はどのテナントからも同じ realm で要求するため、realm ではアプリを区別できないが、経路なら利用者の認証の前にアプリとそのアクセス条件が決まる。テナント共通の WS-Fed のエンドポイントは Entra の realm を受け付けない。
- **Entra のテナント ID**：ドメインごとの任意の値から、アプリの必須の値へ移す。アプリのドメインはすべてそのテナントに属する。
- **sourceAnchor の属性と返信先**：アプリごとに持つ。Entra のテナントごとに Entra Connect の構成が異なり得るためである。
- **ドメイン**：IdMagic のテナントの中で、一つのドメインは一つのアプリにだけ属する。IssuerUri はドメインごとに一意のまま保つ。
- **署名鍵**：IdMagic のテナントで共有する XML フェデレーションの鍵を使い続ける。Okta はアプリごとに証明書を作るが、IdMagic は鍵の切り替えの仕組みをテナント単位で持ち、アプリごとに分ける利点が切り替えの手間を上回らない。
- **登録の流れ**：Microsoft 365 のアプリを、Entra のテナント ID と最初の割り当てで作り、その中でドメインを追加する。REQ-APPLICATION-019 の既存の RP を関連付ける操作は、この作成に置き換える。
- **削除**：連携したドメインが残る間はアプリを削除できない。ドメインの解除（切り戻しの確認を含む）を先に行い、最後のドメインを外してもアプリは残す。詳細は [[wi-96392-delete-and-disable-microsoft-365-application]] が扱う。
- **移行**：IdMagic は未リリースで、守る外部の構成がない（[作業項目のグループ](../../docs/development/work-item-groups.md) の `release` の基準）。既存の一つの RP は、関連付いたアプリへ移し、アプリがなければアプリを作る。Entra 側の URL の再登録は、移行の後に管理者がスクリプトを再実行して行う。

### 既存製品との比較

調査日は 2026-12-05、いずれも検索結果の要約で読んだ。

| 製品 | 構成の単位 | アプリの削除 |
| --- | --- | --- |
| Okta | Microsoft 365 のテナントごとにアプリを作り、アプリの中でドメインを連携する。エンドポイントの経路にアプリの ID を含む（`/app/office365/<アプリ ID>/sso/wsfed/passive`）。同じテナントの複数のドメインは一つのアプリにまとめる | 自動の方式では連携も外す。手動の方式では外れず、利用者が行き場を失うので、連携を先に外してからアプリを無効化し削除するよう案内する |
| OneLogin | Microsoft 365 のテナントごとに Office 365 のアプリを一つ作る | 調べていない |
| AD FS | `urn:federation:MicrosoftOnline` の信頼関係を一つだけ持ち、複数のテナントを UPN の接尾辞による発行規則で区別する | アプリの概念がない |

- 採る点：Okta と OneLogin のテナントごとのアプリと、経路によるアプリの区別。連携を先に外してからアプリを削除する順序。
- 採らない点：Okta のアプリごとの証明書（上記の署名鍵の判断）と、IdMagic が Graph で自動的に連携を外す方式（[[wi-33604-automate-entra-domain-federation-through-microsoft-graph]] の範囲）。
- AD FS の形（今の IdMagic に近い）は、アプリが UPN を解決した後にしか決まらず、アプリの削除が連携を残したアクセスの拡大になるため採らない。

出典：[Okta: Use Okta MFA for Microsoft Entra ID](https://help.okta.com/en-us/content/topics/apps/office365/use_okta_mfa_azure_ad_mfa.htm)、[Okta: Federate multiple Office 365 domains in a single app instance](https://help.okta.com/en-us/content/topics/apps/office365/multiple-domains-support.htm)、[Okta: Deleting the Microsoft Office 365 Application without Removing the Federation](https://support.okta.com/help/s/article/What-Occurs-if-the-Office-Application-is-Deleted-Without-Removing-the-Federation?language=en_US)、[OneLogin: configuring multiple Microsoft 365 tenants](https://support.oneidentity.com/onelogin/kb/4383118/onelogin-configuring-multiple-microsoft-365-tenants-or-domains-within-one-onelogin-account)、[Microsoft: Federating multiple Microsoft Entra IDs with single AD FS](https://learn.microsoft.com/en-us/entra/identity/hybrid/connect/how-to-connect-fed-single-adfs-multitenant-federation)。

### 画面の入口

連携の設定はアプリの詳細の中に置く（2026-12-05、利用者と合意）。

- アプリの詳細の Microsoft 365 の節に、Entra のテナント、ドメインと確認の状態の一覧、ドメインの追加を置く。OIDC や WS-Fed のアプリがプロトコルの設定をアプリの詳細の節に示すのと同じ形であり、アプリが連携を所有する関係が画面に表れる。
- ドメインの追加、詳細、編集、解除は手順が多いので、アプリの下の画面（`/admin/applications/<アプリ ID>/...`）にする。
- サイドバーの「Microsoft Entra ID 連携」は外す。同じ設定への入口を二つにすると、アプリの管理と連携の管理が別の作業に見えるためである。Okta も Office 365 の連携をアプリのサインオンの設定に置く。未リリースなので、旧 URL の互換は持たない。
- 採らない案：連携の画面をサイドバーに残し、アプリごとの一覧にする案。改修は少ないが、上の理由で採らない。

### 着手時に決める細部

- WS-Fed の RP の保存の一意性（今はテナントと realm）を、Entra ではアプリごとにする方法。

## 計画

1. 着手時に決める細部を決め、仕様（REQ-APPLICATION-019、RP の定型設定、Entra のエンドポイント）を変え、移行を設計する。
2. 保存とエンドポイント、登録の操作、画面の順に実装する。

## タスク

- [x] T001 [Design] 同種の製品を調べ、モデルを判断する。
- [ ] T002 [Spec] 仕様と移行を更新する。
- [ ] T003 [App] 実装する。
- [ ] T004 [Verify] 変更を検証する。

## 検証

- 判断の後に選ぶ。少なくとも、別の Entra のテナントのドメインの利用者に別のアプリの割り当てとポリシーが適用されることを HTTP の統合テストで確かめる。

## リスク

アプリと RP の対応を変えると、既存のテナントのサインインの可否が変わる。
移行で、既存のアプリの割り当てとポリシーを保つ。
