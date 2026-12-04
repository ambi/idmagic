---
status: pending
authors: ["tn"]
risk: high
created_at: 2026-12-05
priority: p2
group: directory-and-entra
depends_on: []
change_kind: feature
affected_spec:
  - { path: docs/modules/ws-federation/features/relying-party.md, requirement: REQ-WSFEDERATION-001 }
  - { path: docs/modules/ws-federation/features/passive-sign-in.md, requirement: REQ-WSFEDERATION-002 }
  - { path: docs/modules/ws-federation/features/active-sts.md, requirement: REQ-WSFEDERATION-004 }
  - { path: docs/modules/application/features/catalog.md, requirement: REQ-APPLICATION-001 }
  - { path: docs/modules/application/features/catalog.md, requirement: REQ-APPLICATION-005 }
  - { path: docs/modules/application/features/catalog.md, requirement: REQ-APPLICATION-006 }
  - { path: docs/modules/application/features/catalog.md, requirement: REQ-APPLICATION-007 }
  - { path: docs/modules/application/features/catalog.md, requirement: REQ-APPLICATION-008 }
  - { path: docs/modules/application/features/catalog.md, requirement: REQ-APPLICATION-017 }
  - { path: docs/modules/application/features/catalog.md, requirement: REQ-APPLICATION-018 }
  - { path: docs/modules/application/features/sign-in-policy.md, requirement: REQ-APPLICATION-009 }
  - { path: docs/modules/application/features/assignment.md, requirement: REQ-APPLICATION-011 }
  - { path: docs/modules/application/features/portal.md, requirement: REQ-APPLICATION-003 }
---

# Microsoft Entra ID 連携の設定を簡潔にし、Microsoft 365 のアプリから利用者のアクセスを管理できるようにする

## 動機

既存の設定画面は Entra ID のドメインを IdMagic に接続し、適用と照合を案内する。[[wi-96973-guide-entra-federation-setup-and-verify-applied-settings]]
サイドバーの「Entra 連携」、一覧見出しの「Entra ドメインフェデレーション」、ブラウザーのタブの「Entra ID 連携」は、同じ画面を別の名前で示している。
一覧の説明は「本 IdP」やクレーム、RP の内部構成から始まり、何を設定すると誰のサインインが変わるかを把握しづらい。 [サイドバーの辞書](../../frontend/src/components/shell.i18n.ts) [画面の辞書](../../frontend/src/features/admin-entra-federation/AdminEntraFederationPage.i18n.ts) [タブのタイトル](../../frontend/src/routes/-page.tsx)

追加画面では「検証済み domain」が混在し、テナント ID を空欄にした場合の動作や、`IssuerUri` と `wreply` のデフォルトが伝わらない。
詳細画面では構成値、JSON、複数の PowerShell コマンド、端末参加の手順、解除の説明を同時に見せているため、設定のどこまでが済み、次に何をすればよいか探す必要がある。 [画面の辞書](../../frontend/src/features/admin-entra-federation/AdminEntraFederationPage.i18n.ts)

Entra ID の定型設定は全対象ドメインに共通の WS-Federation の RP を持つ。
カタログで同じ realm の Application を後から新規作成すると競合になり、Application に紐づかない RP には既存のアプリ別アクセス判定がかからない。
REQ-APPLICATION-007 は、既存の RP を Application へ引き取ることも、作成後にプロトコル設定をつなぎ直すことも拒否すると判断している。
このため、Entra ID の RP を Application へ関連付けるには、この判断の例外を規範として定める必要がある。
このため、ドメインフェデレーションだけを設定しても、既存のアプリ管理から Microsoft 365 のサインインポリシー、ユーザーやグループの割り当て、利用者ポータルのアイコンを管理できない。 [Entra ID の定型設定](../../docs/modules/ws-federation/features/relying-party.md#モデル) [アプリの作成仕様](../../docs/modules/application/features/catalog.md#管理者によるアプリケーションの作成) [アクセス判定](../../backend/application/usecases/access_gate.go) [ポータルの表示条件](../../docs/modules/application/features/portal.md#モデル)

既存の機能に欠けている設定導線とアクセス管理を補うため、p2 とする。

## 対象範囲

- Microsoft Entra ID 連携の一覧、追加、編集、詳細、解除の導線と文言を見直す。サイドバー、見出し、タブ、他画面からのリンクで同じ名称を使う。
- Microsoft 365 の利用開始に必要な入力、Entra ID での適用、設定の照合、利用者のサインイン確認を順に案内する。適用用の PowerShell を一つにまとめ、確認だけの実行も用意する。
- アプリケーションの作成から Microsoft 365 を選び、同じ連携設定へ進めるようにする。Microsoft 365 のアプリでサインインポリシー、ユーザーとグループの割り当て、アイコンとポータル表示を管理できるようにする。
- 既存のドメインフェデレーションを運用するテナントに、現在の利用者への影響を確認してから Microsoft 365 のアプリへ関連付ける操作を用意する。

## 対象外

- IdMagic が Microsoft Graph に接続して、Entra ID の設定を直接変更または取得する方式。[[wi-33604-automate-entra-domain-federation-through-microsoft-graph]] が扱う。
- Microsoft 365 以外も含む汎用の統合テンプレートのカタログ。[[wi-72-application-integration-template-catalog]] が扱う。
- Entra ID へのユーザーやグループのプロビジョニング、Microsoft 365 のライセンス割り当て、Entra ID の条件付きアクセスの変更。
- WS-Federation と WS-Trust の対応範囲の拡張、および実際の Entra ID テナントでの相互運用試験。実テナントの試験は [[wi-79-entra-real-tenant-end-to-end-verification]] が扱う。

## 設計

### 既存製品との比較

2026-12-05 に、次の公式文書の本文と、authentik の公開コードの該当箇所を読んだ。

| 製品 | 初期設定と適用 | アクセス管理と表示 | 出典 |
| --- | --- | --- | --- |
| Okta | Microsoft Office 365 の専用アプリのサインオン設定から WS-Federation を選ぶ。自動方式では Microsoft に接続してドメインを選び、手動方式では PowerShell を使う。 | 同じアプリでユーザーとグループを割り当て、アプリのサインオンポリシーを設定する。 | [SSO の設定](https://help.okta.com/en-us/content/topics/apps/office365-deployment/configure-sso.htm) [割り当て](https://help.okta.com/en-us/Content/topics/apps/office365-deployment/assign-o365.htm) [アプリの MFA 設定](https://help.okta.com/en-us/Content/topics/apps/office365/use_okta_mfa_azure_ad_mfa.htm) |
| PingOne | カタログの Microsoft 365 の簡易設定でドメインを入力した後、必要な属性を対応付ける。ドメインごとにアプリを作る。 | アプリのアクセス設定で対象グループとポータルのアイコン表示を指定する。 | [Microsoft 365 の追加](https://docs.pingidentity.com/pingone/applications/p1_adding_microsoft_365.html) [アプリのアクセス制御](https://docs.pingidentity.com/pingone/applications/p1_application_access_control.html) |
| HENNGE Access Control | サービスプロバイダーの Microsoft プリセットを作り、Microsoft 側で同意してから、ドメイン管理で対象を選び適用する。 | 設定を適用する前に、サービスへのアクセスを許可するアクセスポリシーグループを選ぶ。 | [Microsoft 365 とのフェデレーション接続作業](https://support.hdeone.com/hc/ja/articles/14840590341401) |
| authentik | Microsoft 365 用にアプリとプロバイダーを組にし、属性と Entra ID の設定を手動で構成する。Enterprise の WS-Federation プロバイダーはブラウザーでの認証を対象にする。 | OSS のアプリモデルはプロバイダーとの関連付けとポリシーのバインディングを持つ。 | [Microsoft 365 との WS-Federation 連携](https://integrations.goauthentik.io/platforms/microsoft-ws-federation/) [Application モデル](https://github.com/goauthentik/authentik/blob/main/authentik/core/models.py) |

Microsoft の命名ガイドで、製品ファミリー名は「Microsoft Entra」、今回の連携先の製品名は「Microsoft Entra ID」と確認した。 [Microsoft の命名ガイド](https://learn.microsoft.com/en-us/entra/fundamentals/new-name)

Microsoft 365 を選んで設定を始め、連携先での適用前に利用を許可するユーザーやグループを確認できるようにする。
Okta と HENNGE の自動方式には Microsoft への接続と権限の同意が要るため、今回は値を埋めた PowerShell を使う。
PingOne のようにドメインごとにアプリを作ると、現在一つの RP に複数ドメインを持つ IdMagic ではポリシーの適用先を解決する規則が変わる。
今回はこの RP に Microsoft 365 の Application を一つ関連付け、対象ドメイン全体に同じ割り当てとサインインポリシーが効くことを明示する。

### 画面と手順

| 画面 | 表示と操作 |
| --- | --- |
| 一覧 | ナビゲーション名、ページ見出し、タブの親タイトルを「Microsoft Entra ID 連携」にそろえる。日本語と英語の名称をそれぞれ一か所から参照し、関連画面からのリンクにも使う。「Microsoft 365 のサインインに IdMagic を使うドメインを設定します」程度の説明と、ドメインごとの状態、詳細、追加を表示する。 |
| 追加と編集 | 最初に「検証済みドメイン」と「Microsoft Entra テナント ID（任意）」を示し、テナント ID の取得場所を案内する。空欄なら PowerShell で接続したテナントが適用先となり、結果の照合時に保存値とのテナント ID 比較を行わない。適用前に実際の接続先 ID と対象ドメインを表示して管理者が確認する。 |
| 詳細設定 | `IssuerUri` は空欄ならドメインから自動生成し、`wreply` は空欄なら Microsoft の標準の返信先を使う。現在値と変更する条件を各欄に短く添え、既存の独自値を編集で保持する。ImmutableID は「同じユーザーを識別するため、IdMagic と Entra ID の値を合わせます」と説明し、通常は組み込みの保存先を使う。属性の変更、照合コマンドと同期の詳しい説明は、該当操作から開ける詳細と導入手順へ置く。 |
| 詳細の先頭 | 対象のドメイン、検証した状態、次に取る操作を示す。「IdMagic に保存済み・Entra ID 未確認」「設定は一致」「設定に差分あり」「再確認が必要」を区別し、手動照合の確認日時と対象テナントを表示する。照合の成功に続けて「対象ユーザーで Microsoft 365 にサインイン」を示す。 |
| 適用と確認 | 「設定用スクリプトをコピー」「確認ファイルを取り込む」を順に示す。取り込むファイルが PowerShell の出力で、Entra ID に登録された値を IdMagic の設定と比べるために使うと操作の横で説明する。登録値、エンドポイント、証明書、JSON の貼り付け、個別コマンドは必要に応じて開ける詳細に置く。 |
| 前提条件 | 検証済みドメイン、変更先の管理権限、ユーザー識別子の一致は該当ステップの前に短く示す。AD 同期と端末参加の詳しい前提や PRT の確認は、その構成を使う管理者が参照できる導入手順に置く。 |
| 解除 | リソースの操作欄から「連携を解除」に進み、共通の破壊的操作の表示と確認ダイアログを使う。対象ドメインと影響、先に Entra ID 側を切り戻す理由を示し、切り戻しの手順へ案内する。切り戻しを検証できたドメインだけを解除し、他のドメインの信頼とアクセス設定を保持する。 |

設定用スクリプトは、接続先と検証済みドメインを確認し、変更前の設定を保存して差分を表示する。
管理者がその差分を確認してから作成または更新し、確認ファイルを書き出す。
対象の不一致やエラーで止まり、変更後の取得だけで失敗した場合は読み取り専用の確認スクリプトで再開できるようにする。
適用用と確認用は権限を分け、作成や更新の再実行で重複した設定を作らない。
設定変更とファイル取り込みの境界、確認時点とサインイン確認の違いは UI と運用手順の両方に反映する。 [現在の導入手順](../../docs/runbooks/entra-domain-federation.md)

### Microsoft 365 のアプリと既存連携の移行

- Microsoft 365 の専用の作成導線で、対象ドメイン、最初に割り当てるユーザーまたはグループ、実際に適用されるサインインポリシーを確認できるようにする。新規の連携は利用者のアクセスを設定してから Entra ID へ反映する。
- パッシブサインインと WS-Trust は、`wtrealm` から Application を引く既存のアクセス判定をすでに共有している（REQ-WSFEDERATION-004）。関連付けた時点からこの判定が効き、割り当てとポリシーで許可された利用者だけに発行する。判定の実装は変えず、関連付けで判定が効くことを両プロトコルの受付境界で確かめる。
- WS-Trust はパスワードだけの認証として判定されるため、追加の認証を要求するポリシーを Microsoft 365 のアプリに設定すると、WS-Trust を使うクライアントへの発行がすべて拒否される。ポリシーの設定画面とサインイン確認でこの影響を示す。
- 汎用のプロトコル設定の更新（REQ-APPLICATION-005）とクレームの公開の規則（REQ-APPLICATION-006）は、Entra ID の定型設定の audience、NameID、UPN、ImmutableID のクレームを変えられる。Microsoft 365 のアプリでは、これらの操作を拒否するか、定型設定を壊さない項目に限るかを仕様で決める。
- ポータルには通常の表示条件に従い、表示する割り当てを持つ利用者に Microsoft 365 のアイコンとサインインへのリンクを表示する。既存のアイコン管理を使い、初期の表示名とアイコンも指定できるようにする。
- 既存連携は管理者が対象全ドメインと有効になる割り当て、ポリシーを確認してから切り替える。割り当てなしでの切り替えは拒否し、既存の IssuerUri、クレーム、署名鍵、Entra ID の設定、照合記録を保つ。切り替えの失敗では従来のサインインを保ち、再実行してもアプリや関連付けを重複させない。
- アプリの汎用削除から連携中の RP を削除できないようにする。組み込みアプリケーションの削除保護（REQ-APPLICATION-017）と同じく、一覧と詳細に `deletion_protected` を返して削除の操作を出さない形を第一の候補とする。最後のドメインを外す場合は、Microsoft 365 のアプリと割り当ても削除され、ポータルから消えることを解除確認で示す。切り戻しの確認後に、RP とアプリの削除を同じローカルの確定で行う。

### モジュールの境界

入力は、共通の RP とドメイン単位の解除を定める REQ-WSFEDERATION-001 と、Application の作成、削除、割り当て、ポータル、ポリシーを定める `affected_spec` の要件である。
Application はカタログの状態と割り当てを、WsFederation は RP と Entra ID の信頼と照合を、SignInPolicy はポリシーを担当する。
新規作成、並行するドメインの追加、既存連携の切り替え、最後のドメインの解除のどれでも、状態の所有者に検証と更新を残す。 [モジュールの責務](../../docs/modules/README.md#モジュール) [境界の判断手順](../../docs/design/application/design-guidelines.md#境界を選ぶ判断手順) [依存規則](../../docs/design/application/backend.md#モジュール間の依存規則)

| 候補 | 制約と変更の波及 | 判断 |
| --- | --- | --- |
| 画面の説明だけを整理する | RP とアプリの関係は現状のままになる。カタログやアクセス判定に変更は少ないが、割り当てとポータルの要件を満たせない。 | 文言と配置の改善は採用し、アプリとの関連付けを加える。 |
| 通常の WS-Federation アプリとして RP を作り直す | 既存 RP との競合や汎用削除の連鎖があり、既存のドメインや照合の状態に波及する。 | 現在の RP を保持し、Entra ID 専用の操作で関連付ける。 |
| ApplicationCatalog で既存の RP と Application を編成する | 既存のモジュール間の依存とトランザクションの組み立てを確認し、各所有者の公開する操作で更新する。関連付けと最初の割り当てが片方だけ確定することを防ぐ。 | D1〜D4、D7 に沿う第一候補とする。別のモジュールによるテーブルへの直接更新や、ブラウザーから複数の書き込みを並べる方式は、整合性と再試行を保証できないため採らない。 |

作成、既存連携の切り替え、最後のドメインの解除ごとに確定範囲、認可、再試行、監査イベントを定める。
残る仮定は、既存の公開操作の組み合わせで一回のローカル確定を組めることである。組めなければ、各所有者に公開操作を加える案を D2 と D7 で比べ直す。

### セキュリティ、互換性、移行、ロールバックの前提

- セキュリティ：関連付け、切り替え、解除は最初の割り当てを伴うので、既存の `admin:applications_manage` と `admin:application_assignments_manage` を両方要求する形を第一の候補とする。どの場合も対象の RP と Application が呼び出し元のテナントに属することを確かめる。設定の照合は管理者が取り込んだ時点の記録として扱い、別テナントや古い確認データから連携の確認や解除を通さない。 [テナント境界](../../docs/design/security/authorization.md#テナント境界) [脅威モデル](../../docs/design/security/threat-model.md)
- 互換性：Microsoft 365 のアプリを関連付けない既存の連携は、切り替えるまで今のまま割り当てなしで発行を続ける。Entra ID 側に登録した IssuerUri、署名証明書、エンドポイントは関連付けで変えないので、Entra ID の再設定を要しない。ドメインフェデレーションの管理 API の応答は互換を保ち、関連付けた Application の ID を加える場合は任意の項目にする。
- 移行：自動では切り替えない。管理者が割り当てと有効なポリシーを確認して明示的に切り替える。
- ロールバック：切り替えの確定前の失敗では何も変えない。確定後に戻す手段（Microsoft 365 のアプリだけを外して割り当てなしの発行へ戻すか、全利用者を含むグループの割り当てで代えるか）は、REQ-APPLICATION-007 の判断との整合を含めて計画の未解決の問いで決める。

## 計画

1. 現行の一覧、追加、詳細、解除を並べ、上の案で通常導入と既存連携の切り替えを画面遷移に落とす。名称の参照元と各状態で最初に出す操作を決める。
2. Microsoft 365 のアプリと既存 RP を関連付ける確定範囲、許可対象の差分の見せ方、解除と復旧、公開 API の互換性を決める。ポータルのリンク先と WS-Trust に適用できるポリシーも確かめ、規範の差分と主要ユースケースを記録する。
3. 確定した仕様に沿って設定画面、PowerShell、アプリの作成とアクセス管理を実装し、導入と切り戻しの運用手順を更新する。

実装の前に、次の問いを仕様で解決する。

- REQ-APPLICATION-007 の「既存の RP を引き取らない」判断に、Entra ID の RP だけを例外とする条件と理由をどう書くか。
- 切り替えの確定後に、Microsoft 365 のアプリの関連付けを外して戻せるようにするか。
- Microsoft 365 のアプリで、汎用のプロトコル設定の更新とクレームの公開の規則のどの項目を受け付けるか。
- ポータルの Microsoft 365 のリンク先をどこにするか（Microsoft 365 の入口か、IdMagic の WS-Federation のサインイン開始か）。
- 既存の公開操作で一回のローカル確定を組めるか。組めない場合、どの所有者に公開操作を加えるか。
- 既存の管理 API で作成した連携と、関連付けた後の管理 API の応答をどう両立させるか。

## タスク

- [ ] T001 [Spec] 画面遷移と表示文言、観測できる状態、移行と解除の規則を要件に反映する。公開契約が変わる操作は TypeSpec も更新する。
- [ ] T002 [Acceptance] 設定画面で次の操作が分からない故障、設定の照合と利用開始の混同、未割り当てのトークン発行、切り替えの部分確定を観測できる検査を用意する。
- [ ] T003 [App] 名称と説明、入力のデフォルト、詳細と解除の導線、適用用と確認用のスクリプトを実装する。
- [ ] T004 [App] Microsoft 365 の専用の作成と既存連携の切り替え、アプリのポリシーと割り当て、ポータル表示を実装する。
- [ ] T005 [Verify] 正常系とエラーからの再開、既存連携の互換性、両プロトコルのアクセス制御を確かめる。

## 検証

- `mise run test-ui-e2e-file -- entra-federation-setup.spec.ts` と `entra-federation-removal.spec.ts` を使い、正式な入口から追加、詳細、確認ファイルの取り込み、対象ドメインの解除に進めることを確かめる。名称の一致、通常設定から詳細設定を開く操作、入力保持と権限エラーは画面テストで確かめる。
- PowerShell は Entra ID のテストダブルを使い、接続先や検証済みドメインの不一致時に書き込まないこと、確認前に適用しないこと、適用後の読取失敗から確認専用で再開できることを観測する。
- Application のアクセス判定と各プロトコルの受付境界で、直接割り当てとグループ割り当て、拒否、ポリシーの適用を観測する。Microsoft 365 のアプリへの汎用のプロトコル設定の更新、クレームの規則の変更、汎用の削除が、定型設定と RP を変えないことも確かめる。ポータルでは表示する割り当てだけに Microsoft 365 が出ることを確かめる。
- 永続化の統合テストでは、既存連携の維持、同時実行と再試行時の一意性、別テナントの拒否、切り替え失敗で部分確定しないこと、解除で他のドメインに影響しないことを確かめる。
- `mise run check-work-items`、`mise run check-links`、`mise run check-spec`、`mise run check-boundaries`、`mise run verify-changed` で記録、規範、依存範囲、コードを検査し、`mise run spec-diff` で規範差分を確認する。

## リスク

共通の RP をアプリへ関連付けた時点から、配下のすべてのドメインに割り当てとポリシーが効く。
以前サインインできた利用者を締め出す可能性があるため、割り当てと有効なポリシーの差分を事前に示し、明示的な切り替えと復旧手順を設ける。
追加の認証を求めるポリシーは WS-Trust を使うクライアントへの発行をすべて止めるため、ポリシーを保存する前にその影響を示す。
外部の適用とローカルの保存は別に確定するため、スクリプトが途中で失敗した場合は、現在の Entra ID の設定を確認してから再開する。
切り戻し前の解除と汎用のアプリ削除による連携停止は、画面の確認に加えてサーバー側で防ぐ。
