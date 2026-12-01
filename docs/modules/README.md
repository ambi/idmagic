# モジュール設計文書

この文書は、モジュールごとの責務、公開契約、振る舞い、内部の設計を収めるモジュール設計文書の入口である。
システム全体の構造と、モジュールへの割り当ては[全体設計文書](../design/README.md)、製品の目的と要件は[要件文書](../requirements/README.md)で定める。
モジュール設計文書は、全体設計文書からの割り当てと例外だけを書き、同じ内容を書き写さない。

モジュールは、保存表現、正規化、外部プロトコルの変換など、変わりうる設計判断を内部へ隠す単位として設計する。
境界の追加や変更は、要件と不変条件、状態の更新元、公開範囲、変更の波及を[境界を選ぶ判断手順](../design/application/design-guidelines.md#境界を選ぶ判断手順)で比較して決める。

## 読み始める順序

初めて読む場合は、次の順にモジュールの `README.md` を開く。
後のモジュールは前のモジュールの語と状態を前提にする。

| 順序 | モジュール | 先に読む理由 |
| --- | --- | --- |
| 1 | [Tenancy](tenancy/README.md) | すべての業務データはテナントに属し、テナントの境界がほかのモジュールの操作の範囲を決める |
| 2 | [IdManagement](identity-management/README.md) | 認証、認可、連携のどれもが参照する主体（User、Group、Agent）を持つ |
| 3 | [Authentication](authentication/README.md) | ログインとセッションを持ち、連携プロトコルはこのモジュールの認証の結果を使う |
| 4 | [OAuth2](oauth2/README.md) | 代表的な連携プロトコルであり、Application、ClaimMapping、SigningKeys との協調が最もよく現れる |

残りのモジュールは、下の区分と依存の図から、関心のある区分を選んで読む。

## モジュール

**モジュール**は、次の責務表に宣言した責務と、その実装、モジュール設計文書、TypeSpec の対応を一つの単位として呼ぶ名前である。
責務表の一行、`docs/modules/<module>/` のモジュール設計文書、実装パスの範囲は一対一に対応し、名前、実装と仕様のディレクトリの対応はこの表だけで定める。
Go パッケージを持たず公開 HTTP 契約で接続する実装も、一つのモジュールとして宣言する。
表の各列は、境界検査（`mise run check-boundaries`）の入力として次の意味を持つ。

| 列 | 意味 |
| --- | --- |
| モジュール | モジュールの名前と、モジュール設計文書の入口 |
| 公開方式 | `internal` は列挙した Go パッケージだけを公開する（[公開範囲](../design/application/backend.md#公開範囲と-internal)）。`HTTP` は公開 HTTP 契約で接続し Go パッケージを公開しない。System 行はサーバーの組み立て地点を表す |
| 公開パッケージ | `internal` のモジュールがほかのモジュールへ公開するパッケージの完全なパス。配下のパッケージは自動的には公開しない |
| 実装パス | モジュールの実装の接頭辞。`internal` と System は `backend/` 内、`HTTP` はその外のパスを必須とする。同一パスの重複した割り当ては拒否する |
| 責務 | モジュールが担う状態と操作 |

公開方式と公開パッケージの判定、組み立て地点と共有ライブラリの扱いは[バックエンド設計](../design/application/backend.md#モジュール間の依存規則)が定める。
モジュールは、扱う対象の性質で次の五つの区分に分けて並べる。

### 基盤

テナント、実行基盤、鍵、監査のように、ほかのモジュールが前提にする状態と仕組みを持つ。System は組み立て地点であり、モジュールの間の依存の図には現れない。

| モジュール | 公開方式 | 公開パッケージ | 実装パス | 責務 |
| --- | --- | --- | --- | --- |
| [System](system/README.md) | 組み立て地点 | なし | `backend/cmd`, `backend/shared/http/server_http`, `backend/shared/http/testing_stack`, `backend/shared/testing/fixtures_postgres` | 起動、機能選択、経路の組み立て、テスト前提の組み立て、健全性と共通の HTTP 境界 |
| [Tenancy](tenancy/README.md) | `internal` | `backend/tenancy/domain`, `backend/tenancy/ports`, `backend/tenancy/testing_tenant` | `backend/tenancy` | Tenant と realm、テナント設定、制御面の管理 |
| [Jobs](jobs/README.md) | `internal` | `backend/jobs/domain`, `backend/jobs/ports` | `backend/jobs` | テナント境界を保つ非同期ジョブ基盤 |
| [Seeding](seeding/README.md) | `internal` | `backend/seeding/domain` | `backend/seeding` | 環境構成のプレビュー、計画、初期データ適用 |
| [SigningKeys](signing-keys/README.md) | `internal` | `backend/signingkeys/domain`, `backend/signingkeys/ports` | `backend/signingkeys` | 用途別署名鍵、証明書、ローテーション、提供元アダプター |
| [DataKeys](data-keys/README.md) | `internal` | なし | `backend/datakeys` | 可逆な秘密情報を保護するテナント別 DEK のライフサイクル |
| [ApiTokens](api-tokens/README.md) | `internal` | `backend/apitoken/domain`, `backend/apitoken/ports` | `backend/apitoken` | 管理 API と SCIM API のテナント単位アクセストークン |
| [Audit](audit/README.md) | `internal` | `backend/audit/ports`, `backend/audit/domain` | `backend/audit` | 全モジュールの監査イベントを統合する Read Model、保持と監査エクスポート |

### フロントエンド

ブラウザーの表示と入力、OIDC RP、静的ファイルの配信と公開 HTTP の中継を担当する。

| モジュール | 公開方式 | 公開パッケージ | 実装パス | 責務 |
| --- | --- | --- | --- | --- |
| [Frontend](frontend/README.md) | `HTTP` | なし | `frontend/` | 認証画面、管理とアカウントのポータル、表示言語、公開 HTTP 契約の利用とゲートウェイの中継 |

### アイデンティティ

主体（User、Group、Agent）とそのライフサイクル、外部との取り込みと送り出しを扱う。

| モジュール | 公開方式 | 公開パッケージ | 実装パス | 責務 |
| --- | --- | --- | --- | --- |
| [IdManagement](identity-management/README.md) | `internal` | `backend/idmanagement/domain`, `backend/idmanagement/user/domain`, `backend/idmanagement/user/ports`, `backend/idmanagement/group/domain`, `backend/idmanagement/group/ports`, `backend/idmanagement/agent/domain`, `backend/idmanagement/agent/ports` | `backend/idmanagement` | User、Group、Agent、プロフィール、属性定義の管理、アイデンティティのライフサイクル |
| [IdGovernance](identity-governance/README.md) | `internal` | — | `backend/idgovernance` | LifecycleWorkflow とアクセスの見直しのポリシーとオーケストレーション |
| [Sourcing](sourcing/README.md) | `internal` | `backend/sourcing/scim/ports`, `backend/sourcing/directory/ports` | `backend/sourcing` | 上流の権威からの内向きアイデンティティ取り込み |
| [DirectoryConnector](directory-connector/README.md) | `internal` | なし | `backend/directoryconnector` | 利用者の閉域で AD と OpenLDAP を読み、Connector API へ差分を送る別配布の実行単位 |
| [Provisioning](provisioning/README.md) | `internal` | `backend/provisioning/testing_scim` | `backend/provisioning` | IdMagic を正とする外向き SCIM プロビジョニング。`testing_scim` はテスト用の下流 HTTP クライアントの組み立て専用 |
| [WorkloadIdentity](workloadidentity/README.md) | `internal` | `backend/workloadidentity/domain` | `backend/workloadidentity` | 外部アテステーションと Agent の対応付け |

### 認証と認可

ログインで本人を確かめ、アプリケーションへの割り当て、細粒度の認可、開示する属性を決める。

| モジュール | 公開方式 | 公開パッケージ | 実装パス | 責務 |
| --- | --- | --- | --- | --- |
| [Authentication](authentication/README.md) | `internal` | `backend/authentication/domain`, `backend/authentication/mfa/domain`, `backend/authentication/password/domain`, `backend/authentication/password/ports`, `backend/authentication/recovery/domain`, `backend/authentication/recovery/ports`, `backend/authentication/session/domain`, `backend/authentication/session/ports`, `backend/authentication/signin/ports`, `backend/authentication/testing_federation`, `backend/authentication/testing_kerberos`, `backend/authentication/totp/domain`, `backend/authentication/totp/ports`, `backend/authentication/trusteddevice/domain`, `backend/authentication/trusteddevice/ports`, `backend/authentication/webauthn/domain`, `backend/authentication/webauthn/ports` | `backend/authentication` | 資格情報、MFA、ログインセッション、ステップアップ、認証イベント。`testing_kerberos` はテスト入力の生成専用 |
| [AccessControl](authorization/README.md) | `internal` | `backend/accesscontrol/ports` | `backend/accesscontrol` | 認可の要求契約、管理ロールと権限の表示、細粒度認可モデル、関係タプル、グラフ評価、整合トークン |
| [Application](application/README.md) | `internal` | `backend/application/domain`, `backend/application/ports`, `backend/application/usecases` | `backend/application` | Application、プロトコルのバインディング、割り当て、表示分類の状態と更新、サインイン条件を適用するアクセス判定 |
| [SignInPolicy](sign-in-policy/README.md) | `internal` | `backend/signinpolicy/domain`, `backend/signinpolicy/ports`, `backend/signinpolicy/usecases` | `backend/signinpolicy` | サインイン条件の定義、検証、デフォルトと上書きの選択、評価、保存と更新イベント |
| [ApplicationCatalog](application-catalog/README.md) | `internal` | なし | `backend/applicationcatalog` | Application と各プロトコルの管理の編成、管理とポータルの HTTP、表示用の変換 |
| [ClaimMapping](claim-mapping/README.md) | `internal` | `backend/claimmapping/domain`, `backend/claimmapping/ports` | `backend/claimmapping` | プロトコル非依存のクレーム開示ポリシーとマッピング |

### 連携プロトコル

外部のアプリケーションやサービスと、標準のプロトコルで連携する。

| モジュール | 公開方式 | 公開パッケージ | 実装パス | 責務 |
| --- | --- | --- | --- | --- |
| [OAuth2](oauth2/README.md) | `internal` | `backend/oauth2/domain`, `backend/oauth2/ports`, `backend/oauth2/client/ports`, `backend/oauth2/consent/ports`, `backend/oauth2/logout/ports`, `backend/oauth2/testing_clientauth` | `backend/oauth2` | OAuth 2.0 と OIDC のプロトコル、クライアント、同意、トークン、マネージド型 MCP Gateway。`testing_clientauth` はテスト入力の生成専用 |
| [Saml](saml/README.md) | `internal` | `backend/saml/domain`, `backend/saml/ports` | `backend/saml` | SAML 2.0 IdP、SP の信頼、SSO、SLO、メタデータ |
| [WsFederation](ws-federation/README.md) | `internal` | `backend/wsfederation/domain`, `backend/wsfederation/ports` | `backend/wsfederation` | WS-Federation、WS-Trust、メタデータ、RP の信頼 |
| [SharedSignals](sharedsignals/README.md) | `internal` | `backend/sharedsignals/domain`, `backend/sharedsignals/ports` | `backend/sharedsignals` | SSF、SET、CAEP による継続的アクセス評価と失効 |
| [TokenVault](token-vault/README.md) | `internal` | なし | `backend/tokenvault` | 外部サービスのコネクタと本人の接続、上流トークンの保管と更新、Agent の要求の代理実行 |
| [McpGateway](mcp-gateway/README.md) | `internal` | なし | `backend/mcpgateway` | 利用者の環境で既存の MCP サーバーの手前に置き、IdMagic の評価が許可した要求だけを転送する別配布の実行単位 |

### モジュールの間の依存

次の表は各モジュールの「責務と境界」を要約し、モデルの関係の種類と、利用、変換、更新の担当を示す。
文書サイトは、この表と境界検査が抽出する import の辺から、[論理アーキテクチャの Context Map](../design/architecture/logical.md#モジュールの関係)を生成する。
コードの参照に現れない HTTP とポート越しの関係も表に含める。

「関係の種類」には、[モジュール間でのモデルの扱い](../design/application/design-guidelines.md#モジュール間でのモデルの扱い)に対応する次の値を書く。

| 関係の種類 | 意味 |
| --- | --- |
| `使う` | 利用先の公開型と操作をそのまま使う |
| `変換` | 利用元が、利用先のモデルを自分のモデルへ変換する |
| `共同管理` | モデルの一部を同じ意味と実装で保つ |
| `公開契約` | Go パッケージを共有せず、公開 HTTP 契約だけで結ぶ |

表に行のない import は、利用先の公開型をそのまま使う関係（`使う`）として図に描く。
変換、共同管理、公開契約の関係と、import に現れない関係は、表に宣言する。
未知のモジュール、同じ組の重複、未知の関係の種類、import を持つ `公開契約` は検査が拒否し、値の意味は設計としてレビューする。

| 利用元 | 利用先 | 関係の種類 | 関係 |
| --- | --- | --- | --- |
| Application | SignInPolicy | 使う | サインイン条件を評価 |
| ApplicationCatalog | Application | 使う | Application の更新を依頼 |
| ApplicationCatalog | OAuth2 | 使う | クライアントを管理 |
| ApplicationCatalog | Saml | 使う | SP を管理 |
| ApplicationCatalog | SignInPolicy | 使う | 条件の更新を依頼 |
| ApplicationCatalog | WsFederation | 使う | RP を管理 |
| Authentication | IdManagement | 使う | User を照会 |
| Authentication | SignInPolicy | 使う | 認証事実を渡して評価 |
| Authentication | Tenancy | 使う | 設定とデフォルト値を利用 |
| ClaimMapping | IdManagement | 使う | 属性定義を利用 |
| IdGovernance | Application | 使う | 割り当ての更新を依頼 |
| IdGovernance | IdManagement | 使う | User、Group の所属と Agent の状態の更新を依頼 |
| OAuth2 | Application | 使う | アクセスを判定 |
| OAuth2 | Authentication | 使う | 認証結果を利用 |
| OAuth2 | ClaimMapping | 使う | クレームを組み立て |
| OAuth2 | SharedSignals | 使う | 失効エポックを照会 |
| OAuth2 | SigningKeys | 使う | 署名と公開鍵を利用 |
| Provisioning | Application | 使う | 割り当てを照会 |
| Provisioning | IdManagement | 変換 | User と Group を読み下流向けに変換 |
| Saml | ClaimMapping | 変換 | クレームを Assertion へ変換 |
| Saml | SigningKeys | 使う | XML の署名器と証明書を利用し、IdP プロファイルの作成で鍵の集合を始める。共有ライブラリの署名器のインターフェースを組み立て地点が結ぶ |
| Tenancy | SigningKeys | 使う | テナントの作成と起動時の default テナントの確認で鍵の集合を始める。Tenancy が宣言するポートを組み立て地点が結ぶ |
| SharedSignals | IdManagement | 使う | Agent と資格情報の束縛を照会 |
| Sourcing | IdManagement | 使う | 外部の属性と操作を User と Group の公開操作へ渡す |
| WorkloadIdentity | IdManagement | 使う | 外部の主体を Agent へ対応付け |
| WsFederation | ClaimMapping | 変換 | クレームを WS-Fed の表現へ変換 |
| DirectoryConnector | Sourcing | 公開契約 | LDAP の属性を Connector API へ変換 |
| McpGateway | OAuth2 | 公開契約 | MCP の要求を評価の HTTP へ変換 |
| Frontend | ApplicationCatalog | 公開契約 | 管理とポータルの HTTP |
| Frontend | Authentication | 公開契約 | 認証の HTTP |
| Frontend | IdManagement | 公開契約 | User と Group の管理 HTTP |
| Frontend | OAuth2 | 公開契約 | OIDC RP として認可を要求 |
| IdManagement | Authentication | 使う | 資格情報の更新と削除を依頼 |
| IdManagement | IdGovernance | 使う | User の変更時にワークフローを捕捉 |
| IdManagement | OAuth2 | 使う | 同意の照会と削除を依頼 |
| IdManagement | Provisioning | 使う | 確定後に同期を通知 |
| IdManagement | SharedSignals | 使う | Agent と所有者の停止を通知 |
| Audit | IdManagement | 使う | username を User の ID へ対応付け |
| SignInPolicy | Application | 使う | アプリの実在を照会 |

イベントの語彙と配信点は[モジュール間イベント](../design/application/backend.md#モジュール間イベント)、複数のモジュールにまたがる保証は[横断シナリオ](scenarios.feature.md)が定める。

## モジュール設計文書の構成

### 仕様と設計

モジュール設計文書の文には、仕様と設計の二種類がある。
**仕様**は、検証の対象になる規範である。
機能仕様の要件（`REQ-*`）、受け入れ例、横断シナリオ、`standards.md` の準拠と逸脱、品質要件の割り当て、TypeSpec の契約がこれにあたり、テストと検査がこれを参照する。
**設計**は、仕様を満たす構造、仕組み、判断の説明である。

二つは文の性質による区別であり、ファイルの区別ではない。
たとえば機能仕様は、要件の後ろの節「実現方式」にその機能に閉じた設計を書く。
ファイルは、何についての文書か（モジュール全体、設計領域、機能）で分ける。

モジュールの内部は、開発者と運用者にとって最も素直な形をデフォルトとし、文書に書かない。
そうでない構造を選んだときだけ、その構造と理由を書く（[共通設計の適用範囲](../design/README.md#共通設計の適用範囲)）。
外から観測できる振る舞いは、このデフォルトによらず、機能仕様と TypeSpec が漏れなく定める。

### 適用範囲ごとの置き場所

| 適用範囲 | 置き場所 |
| --- | --- |
| すべてのモジュール | `docs/modules/` の直下 |
| 一つのモジュール | `docs/modules/<module>/` の直下 |
| 一つの機能 | `docs/modules/<module>/features/` |

| 文書 | 内容 |
| --- | --- |
| [共通用語集](glossary.md) | すべてのモジュールが同じ意味で使う語 |
| [横断シナリオ](scenarios.feature.md) | 複数のモジュールの協調による保証と、複数のモジュールへ共通に適用する保証 |

### 一つのモジュールの文書

各モジュールには `README.md` を置く。
その他の文書は、書くべき内容があるときに置く。
並びは、全体設計文書と同じく、概要、語彙と外部規範、品質、設計領域、設計の記録の順である。

| 文書 | 対象 | 内容 |
| --- | --- | --- |
| `README.md` | モジュール全体 | 外から見た概要と道案内。責務と境界、主な流れ、設計の要点、機能一覧と、最後の節「文書」の索引 |
| `glossary.md` | モジュール全体 | モジュール固有の語義と、全体の語を狭めた定義 |
| `standards.md` | モジュール全体 | 採用する外部規範と逸脱 |
| `quality.md` | モジュール全体 | システムから割り当てられた品質要件と固有の値 |
| `data.md`、`security.md` など | 設計領域 | 全体設計文書と同じ設計領域ごとの、このモジュールに固有の設計。`data.md` の「集約」が Aggregate と値オブジェクトを定める。アーキテクチャ設計の文書は持たない |
| `decisions.md` | 設計の記録 | 代替案を比べた、現在有効な判断と見直し条件 |
| `risks.md` | 設計の記録 | 既知の欠陥、技術的負債、受容したリスク |
| `features/<feature>.md` | 機能 | 一つの機能の要件、操作、状態遷移。最後の節「実現方式」に、その機能に閉じた設計を書く |
| `features/<feature>.<chapter>.md` | 機能 | 長くなった機能仕様の章 |
| `features/<feature>.feature.md` | 機能 | 要件に付ける任意の受け入れ例 |
| `pages/README.md`、`pages/<page-id>.md` | ページ | TypeSpec から生成する、主担当の UI ページ一覧、主要な利用手順、個別ページの入力と操作の詳細 |

モジュールの直下には、この表の名前の文書と `features/`、`pages/` だけを置く。
複数の機能が共有する仕組みは、それを担う機能の「実現方式」（CSV の転送など）か、最も関係の深い設計領域の文書に書く。
関係の深い機能は、`README.md` の機能の表で機能群として並べ、機能群のためのディレクトリは置かない。

モデル、API、認証機構の契約は `spec/modules/<module>/` の TypeSpec が定める。
散文の側に同じ契約を書かない。
仕様の記述規則は[仕様フォーマット](../formats/specification-format.md)、設計の記述規則は[設計フォーマット](../formats/design-format.md)、配置は[文書ガイド](../formats/documentation-guide.md#配置)が定める。
