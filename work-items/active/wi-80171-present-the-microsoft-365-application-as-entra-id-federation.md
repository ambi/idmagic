---
status: pending
authors: ["tn"]
risk: medium
reversibility: reversible
created_at: 2026-12-05
priority: p2
group: frontend-ui
depends_on: []
change_kind: feature
affected_spec:
  - { path: docs/modules/application/features/catalog.md, requirement: REQ-APPLICATION-019 }
  - { path: spec/modules/application/main.tsp, symbol: IdMagic.Application.Operations.RegisterMicrosoft365Application }
primary_use_cases:
  - id: register-without-assignments
    requirement: REQ-APPLICATION-019
    observable_result: 管理者が割り当てを指定せずに Entra のテナント ID だけで登録でき、アプリとドメインのない連携ができ、割り当ては 0 件である。
    boundary: acceptance
    test: { path: backend/shared/http/server_http/microsoft_365_application_test.go, name: TestMicrosoft365ApplicationRegistersWithoutAssignments, task: test-go }
    fault_model: 登録が割り当ての 0 件を拒否し続け、大規模テナントの管理者が登録の時点で主体を選ばされる。
    setup: { state: 管理者のセッションがあり、同じ Entra のテナント ID のアプリがない。, entry_points: 公開の管理 API の登録の操作。, fixtures: なし }
---

# Microsoft 365 のアプリを Microsoft Entra ID の連携として示し、登録から割り当ての選択を外す

## 動機

Entra のドメインフェデレーションを持つアプリは、画面で「Microsoft 365」と呼ばれている。
しかし IdMagic が構成するのは Entra のドメインフェデレーションであり、連携したドメインの利用者は Microsoft 365 に限らず、Azure ポータル、Entra の SSO を使うほかの SaaS、Windows の hybrid join など、Entra へのサインインのすべてで IdMagic を通る。
判定も `wtrealm` が `urn:federation:MicrosoftOnline` であることだけで（`AdminApplicationDetailPage.tsx`）、Microsoft 365 に固有の処理はない。
一覧と詳細の種別は、プロトコルの種類から「WS-Federation」と出るので、何の連携かが分からない。

登録の画面は、Entra のテナント ID とともに一つ以上の割り当てを求める（REQ-APPLICATION-019、`@minItems(1)`）。
画面のルートは利用者とグループを全件読み込み（`listAdminUsers({ all: true })`、`listAdminGroups({ all: true })`）、`<select>` に並べるので、1 万の利用者と 1 万のグループがあるテナントでは読み込みも選択も実用にならない。
また、割り当てがないまま締め出しが起きるのは、ドメインを追加して Entra にスクリプトを適用した時点であり、登録の時点では誰のサインインも変わらない。
確かめる時点が実際の危険の時点からずれている。

アプリの詳細の連携の節は、「再読み込み」「署名鍵を更新」「ドメインを追加」を横に並べる。
確認の状態は管理者が取り込んだ照合の結果からしか変わらないので、「再読み込み」が新しい状態を示すのは別のタブや別の管理者が操作したときだけである。
ほかの詳細の画面にはない操作で、押す場面が分からない。

アプリケーションの作成の画面では、「Microsoft 365」のボタンが見出しも説明もなくフォームの上にあり、それが Entra ID の連携の入口だと分からない。

既存の画面の規則への追従と、既存の機能の操作の補正なので、`frontend-ui` の基準の p2 とする。

## 対象範囲

- 画面の表記を「Microsoft 365」から「Microsoft Entra ID」へ変え、説明で「Microsoft 365 などへのサインイン」と補う。一覧と詳細の種別も「Microsoft Entra ID」と示す。
- 規範の文書（REQ-APPLICATION-019 ほか）、TypeSpec の操作と画面の説明、runbook の散文で、このアプリを「Microsoft Entra ID のアプリ」と呼ぶ。
- 画面の URL とページの ID を `/admin/applications/entra-id/new`、`admin-entra-id-register` に変える（未リリースのため互換を持たない）。
- 登録の操作で割り当てを任意にする。画面からは割り当ての選択と、初期のサインインポリシーの表示を外し、Entra のテナント ID だけを入力させる。全件の読み込みをやめる。
- アプリに割り当てがない間、アプリの詳細の連携の節と、ドメインの詳細（スクリプトを示す画面）で、適用すると連携したドメインの全員がサインインできなくなることを警告し、割り当てへの入口を示す。
- 連携の節から「再読み込み」を外し、「ドメインを追加」だけを主操作にする。「署名鍵を更新」は、全ドメインに共通の設定としてテナント ID の近くに置く。
- アプリケーションの作成の画面の入口に、見出しと一行の説明を付ける。

## 対象外

- 公開 API の経路（`/api/admin/v1/applications/microsoft-365`）、操作の ID（`RegisterMicrosoft365Application`）、モデルの名前、Go と TypeScript の識別子の改名。利用者に見えず、機械的な改名で済むので、ここでは混ぜない。公開の後は改名に互換の経路が要るので、初回リリースの前に扱うかを判断する。
- テンプレートのカタログからの作成。入口は [wi-72](wi-72-application-integration-template-catalog.md) がカタログの一覧に置き換える。この項目は、それまでの入口の見出しと説明だけを扱う。
- ドメインの追加や適用を、割り当てが 0 件のときにサーバーで拒否すること。設計の代替案を参照。
- Graph による適用の自動化（[wi-33604](wi-33604-automate-entra-domain-federation-through-microsoft-graph.md)）。

## 設計

### 既存製品との比較

調査日は 2026-12-05。どれも検索結果の要約だけを読み、本文は読んでいない。

- Okta：アプリの名前は「Microsoft Office 365」で、ギャラリーのアプリとして追加した後に、アプリの割り当てのタブで利用者とグループを割り当てる。作成の時点では割り当てを求めない。コミュニティの回答は、ドメインをフェデレーションする前に利用者を割り当てるよう勧め、フェデレーションは割り当ての有無にかかわらずドメインの全員に効くと述べる。出典：[Typical workflow for deploying Microsoft Office 365 in Okta](https://help.okta.com/en-us/content/topics/apps/office365-deployment/deploy-main.htm)、[Okta のコミュニティの質問](https://support.okta.com/help/s/question/0D54z00007eSD1qCAG/office-365-integration-wsfederation)。
- PingFederate：「Azure AD and Office 365 integration guide」として、`urn:federation:MicrosoftOnline` を realm とする WS-Federation の SP 接続を作る。PingOne Advanced Identity Cloud は「Microsoft 365 application」と呼ぶ。出典：[pf_azuread_office365_integration_creating_a_connection_to_azure_active_directory](https://docs.pingidentity.com/integrations/azure/azure_ad_and_office_365_integration_guide/pf_azuread_office365_integration_creating_a_connection_to_azure_active_directory.html)。

名前は、両製品とも Microsoft 365（Office 365）を使う。
Okta の同じアプリは Microsoft 365 へのプロビジョニングとライセンスの割り当ても持つので、その名前は機能の範囲に合う。
IdMagic のこのアプリは Entra のドメインフェデレーションだけを持つので、名前は「Microsoft Entra ID」とし、利用者が探す語の「Microsoft 365」は説明で補う。
割り当ては Okta に合わせて作成から外し、通常のアプリと同じ割り当ての画面で扱う。
フェデレーションの前に割り当てるという Okta の助言は、適用の画面での警告として採る。

### 割り当ての確認を置く時点

締め出しの原因は、割り当てのないアプリのドメインを Entra に適用することである（REQ-APPLICATION-011 の関門）。
適用は管理者が IdMagic の外でスクリプトを実行して行うので、IdMagic が止められる最後の時点は、スクリプトを示すドメインの詳細の画面である。

| 案 | 利点 | 欠点 | 採否 |
| --- | --- | --- | --- |
| 登録で一つ以上を求める（現状） | 0 件のアプリが生まれない | 危険のない時点で求める。大規模テナントで選べない。登録後に外せば同じ状態になる | 採らない |
| ドメインの追加を、割り当てが 0 件のときサーバーで拒否する | 0 件のまま適用の手順に進めない | WsFederation が Application の割り当てを読む依存が増える。追加の後に割り当てを外せば同じ状態になる。検証用の環境でスクリプトを見るだけの操作も止まる | 採らない |
| 割り当てが 0 件の間、連携の節とドメインの詳細で警告する | 依存を増やさない。適用の直前に見える | 警告を読まずに適用できる | 採る |

警告は Application の既存の割り当ての一覧の API で 0 件かを判定し、画面だけで扱う。

### 名前と URL

規範の文書の中の呼び名も「Microsoft Entra ID のアプリ」へ揃える。
画面と文書の呼び名が違うと、仕様を読む人が画面の要素と結び付けられないためである。
API の識別子は対象外に置いたので、文書は API の名前を引くときだけ `RegisterMicrosoft365Application` の名前を使う。

### 登録の操作の形

`Microsoft365ApplicationRequest.assignments` を任意にし、`@minItems(1)` を外す。
省略と空の配列は、どちらも割り当てなしの登録として受ける。
指定した主体の検査（テナント、種別、存在）は今と同じである。

## 計画

1. `spec-change` で REQ-APPLICATION-019 と TypeSpec の操作と画面を更新する。
2. 受け入れのテストで、割り当てなしの登録が 400 で拒否されることを RED として確かめる。
3. バックエンドの検査を外し、画面を変える。
4. 文言の辞書と画面のテストを直す。

## タスク

- [ ] T001 [Spec] REQ-APPLICATION-019 を割り当て任意に変え、呼び名を改める。TypeSpec の `@minItems(1)` を外し、画面の URL、ID、説明を変える。
- [ ] T002 [Acceptance] `TestMicrosoft365ApplicationRegistersWithoutAssignments` の RED を確かめる。
- [ ] T003 [App] 登録の検査から割り当ての必須を外す。
- [ ] T004 [UI] 登録の画面から割り当てとポリシーを外し、URL とページの ID を変える。
- [ ] T005 [UI] 連携の節とドメインの詳細に割り当て 0 件の警告を加える。
- [ ] T006 [UI] 連携の節から「再読み込み」を外し、操作を並べ直す。
- [ ] T007 [UI] 表記と種別を「Microsoft Entra ID」に変え、作成の画面の入口に見出しと説明を付ける。
- [ ] T008 [Verify] 変更を検証する。

## 検証

- `mise run test-go-package -- ./backend/shared/http/server_http/`：登録の受け入れのテスト。
- `mise run verify-ui`：画面のテスト、型、文言。
- `mise run verify`：TypeSpec の生成、仕様影響、文書の検査を含む全体。

## リスク

割り当てのないアプリのドメインを適用すると、そのドメインの全員がサインインできなくなる。
登録での強制をやめるので、警告を見落とした管理者がこの状態に至りうる。
警告は適用の手順を示す画面の上部に置き、割り当てへの入口を同じ場所に置く。
