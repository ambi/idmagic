---
status: pending
authors: ["tn"]
risk: low
reversibility: reversible
created_at: 2026-12-05
priority: p2
group: frontend-ui
depends_on: []
change_kind: feature
affected_spec:
  - { path: docs/modules/frontend/features/admin-console.md, requirement: REQ-FRONTEND-006 }
  - { path: docs/modules/ws-federation/features/relying-party.md, requirement: REQ-WSFEDERATION-007 }
---

# Microsoft Entra ID 連携の追加画面と詳細画面で、設定項目と手順を同じ形にそろえて短くする

## 動機

[[wi-35233-simplify-microsoft-entra-id-integration]] の後に管理者として画面を操作したところ、次の点が分かりづらかった（2026-12-05）。

- ドメインの追加の詳細設定で、「ユーザー識別子の確認手順」を開いた内容に枠もインデントもなく、どこまでが開いた範囲か分からない。 [追加画面](../../frontend/src/features/admin-entra-federation/AdminEntraFederationPage.tsx)
- 同じ詳細設定のうち「IdMagic の ImmutableID の保存先」だけが、値を読み取りで表示し、別のボタンで入力欄を開く。IssuerUri と返信先は最初から入力欄であり、設定の仕方と値の見え方がそろっていない。
- ドメインの詳細で、確認ファイルの選択と確認結果の貼り付けが別の操作に見える。両者は同じ JSON の取り込みであり、貼り付けはファイルを持ち出せない環境の代替だが、画面はそれを示さない。 [詳細画面](../../frontend/src/features/admin-entra-federation/AdminEntraFederationDomainPage.tsx)
- 詳細設定の「Graph PowerShell の手順」は、適用用と確認用のスクリプトに加えて、その部品である接続、保存、差分、適用、読み戻しの各手順と、作成と更新の単発コマンドを並べる。REQ-WSFEDERATION-007 で二つのスクリプトを足した後は同じ内容の重複であり、詳細設定が長く見づらい。

既存の画面の規則への追従なので、`frontend-ui` の基準の p2 とする。

## 対象範囲

- ドメインの追加と編集の詳細設定で、ユーザー識別子の保存先を IssuerUri、返信先と同じく、現在値またはデフォルトの入った入力欄にする。
- ユーザー識別子の確認手順を、開いた範囲が分かる枠とインデントで示す。
- ドメインの詳細で、確認ファイルの取り込みを一つの操作にまとめ、ファイルの選択を主にし、貼り付けを「ファイルを持ち出せない場合」の代替として同じ枠の中に置く。
- ドメインの詳細の詳細設定から、個別の PowerShell の手順と単発コマンドの表示を外し、適用用と確認用のスクリプトの全文だけを示す。保存した設定、期待値、証明書、前提、事後確認の各節の説明を短くする。
- REQ-FRONTEND-006 と画面の宣言の表示内容を、上の構成に合わせる。

## 対象外

- 詳細の API が返す `procedure` と `commands` の廃止。公開の契約の変更であり、画面が使わなくなった後に利用者の有無を見て判断する。
- Microsoft 365 のアプリの削除。[[wi-96392-delete-and-disable-microsoft-365-application]] が扱う。
- Microsoft Graph による適用と照合の自動化。[[wi-33604-automate-entra-domain-federation-through-microsoft-graph]] が扱う。

## 設計

### 既存製品との比較

- Okta の Office 365 アプリは、手動の WS-Federation の設定で、管理者が実行する PowerShell のコマンドを一つの塊として示し、部品の手順を別に並べない（[Okta: Configure WS-Federation for Office 365](https://help.okta.com/en-us/Content/topics/apps/apps_configuring_ws-federation.htm)、要約、2026-12-05）。
- IdMagic も、実行するスクリプトを二つに絞り、全文を確認用に示す。部品の手順は API の応答に残すが、画面からは外す。

### 採らない案

- 個別の手順を折り畳んで残す案。スクリプトの全文と同じ内容を二度見せることになり、どちらを実行するかの迷いを残すため採らない。
- 貼り付けを廃止する案。Cloud Shell や別のマシンでスクリプトを実行した場合に、ファイルを持ち出さずに取り込む手段がなくなるため採らない。

## 計画

画面の宣言と REQ-FRONTEND-006 を先に直し、画面のテストで構成を固定してから実装する。

## タスク

- [ ] T001 [Spec] REQ-FRONTEND-006 と画面の宣言の表示内容を更新する。
- [ ] T002 [UI] 追加と編集の詳細設定の入力欄と確認手順の枠をそろえる。
- [ ] T003 [UI] 詳細画面の取り込みを一つにまとめ、詳細設定から重複する手順を外す。
- [ ] T004 [Verify] 画面のテストと E2E を通す。

## 検証

- `mise run verify-ui`：画面の構成と文言の変更である。
- Entra の E2E（`entra-federation-setup.spec.ts`）：取り込みと設定の導線を通しで確かめる。

## リスク

画面の構成だけの変更で、API と保存状態を変えない。
E2E と画面のテストが要素の位置に依存していれば、構成の変更に合わせて直す。
