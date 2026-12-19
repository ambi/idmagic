# アーキテクチャ上の判断

この文書は、複数のアーキテクチャ文書に作用する判断のうち、代替案を比べたものを記録する。
一つのモジュールに閉じた判断は、そのモジュールの `decisions.md` に置く。

| ID | 判断 |
| --- | --- |
| [ADR-ARCH-001](#adr-arch-001) | デプロイを三段階に分け、OpenTofu で管理する |
| [ADR-ARCH-002](#adr-arch-002) | Modular Monolith を採る |
| [ADR-ARCH-003](#adr-arch-003) | モジュール間の依存を共通の規則で検査する |
| [ADR-ARCH-004](#adr-arch-004) | 共有状態を PostgreSQL に集める |
| [ADR-ARCH-005](#adr-arch-005) | 現在の値を保存し、イベントソーシングを採らない |
| [ADR-ARCH-006](#adr-arch-006) | ブラウザー向けの UI と API を同一オリジンにする |
| [ADR-ARCH-007](#adr-arch-007) | 単一ホストのクラウドと OS の構成管理を分ける |
| [ADR-ARCH-008](#adr-arch-008) | AI エージェントの統制を、IdMagic の登録と割当と、取り外せる MCP Gateway の規則の二層に分ける |

<a id="adr-arch-001"></a>

## デプロイを三段階に分け、OpenTofu で管理する

### 背景

利用者が少ない時期に、想定規模の冗長化構成の固定費と運用を持つ必要はない。
一方で、後からレーン分離と自動スケールを必要とする構成へ移れることを保つ。

### 決定

単一ホストの Compose、中間の Cloud Run と小さな Cloud SQL、想定規模の GKE Autopilot と冗長化した Cloud SQL の順に進む。
IaC に OpenTofu を採り、状態はバージョニングした GCS に置く。
シークレットは状態と初期化データに含めない。
段階 2 と 3 は指標と移行手順を持つ計画とし、利用するまで構成ファイルを作らない。
Cloudflare は計算リソースに使わず、段階 1 のエッジでも必須にしない。

### 検討した代替案

| 案 | 採否と理由 |
| --- | --- |
| OpenTofu | 採用。宣言的な構成と Google provider を使え、オープンなライセンスの下で運用できる |
| Terraform | 不採用。今回の構成に OpenTofu で不足する機能がなく、ライセンスの違いを受け入れる理由がない |
| Pulumi | 不採用。汎用言語のランタイムとコードの構造を増やす利点が、少数の宣言的リソースでは小さい |
| 初めから GKE | 不採用。利用者が少ない段階の月額と運用に見合わない |
| Cloudflare Containers | 不採用。Go は Workers で直接動かず、Containers と外部 PostgreSQL が必要になる。worker が定期的に DB を読むため常時の実行費用が残る |
| Cloudflare を最初からエッジに置く | 不採用。テスト環境は Caddy だけで TLS を終端できる。自分のドメインと WAF が必要になった時点で追加する |

2026-12-13 に [OpenTofu の状態保管](https://opentofu.org/docs/language/settings/backends/gcs/)、[Cloudflare Containers の料金](https://developers.cloudflare.com/containers/platform/pricing/)と [Cloud SQL の料金](https://cloud.google.com/sql/pricing)を参照した。

### 結果と再検討の条件

段階 1 ではホスト障害と更新中の停止を受容する。
移行は[測れる条件](../infrastructure/platform.md#段階を上がる条件)で判断し、DB とマスター鍵を一緒に復元する。
Cloud Run の終了猶予や worker のスケールの制約が変わったら段階 2 と 3 の境界を見直す。

### 関連する要件

[品質要件](../../requirements/quality.md)と[復旧設計](../reliability/recovery.md)。

<a id="adr-arch-002"></a>

## デプロイ構成をパラメーターから生成する

### 背景

単一ホスト、Cloud Run、GKE は、PostgreSQL のメジャーバージョンやイメージ名、実行コマンドなどの決定を共有する。
同じ決定が対象ごとの構成へ分散すると、一部の段階だけに設定の変更が届く。

### 決定

共有値をパラメーター定義に集め、他の構成と差がある場合は段階ごとの値を記す。
対象固有のリソース構造は Compose、OpenTofu、Kustomize の構成が持つ。
生成物は構成レビューと適用に使うため Git で追跡し、通常の検査で再生成結果と照合する。

Cloud Run の受信は Google Cloud の HTTPS ロードバランサーに集める。
frontend と API を同じサービスに置くと、API のための公開経路を増やさずに既存のルーティングを使える。
GKE では Secret Manager の Kubernetes Secret 同期を使う。
同期後の接続 URL と鍵ファイルは既存のプロセス設定で参照できる。

### 検討した代替案

設計文書から値を抽出する案では、散文の編集が生成処理の変更になる。
Kustomize や OpenTofu の中だけで共有する案では、Compose とクラウド構成が同じ値を扱えない。
Cloudflare を段階 2 の入口にする案には、Cloud Run への直接到達の防止と別の管理境界が加わる。
GKE で運用基盤が Kubernetes Secret を作る案は、Secret Manager のバージョン反映を運用手順で同期する場合に使える。

### 結果と再検討の条件

適用先固有の値、シークレット、リリースイメージはデプロイ時の入力として管理する。
GKE 標準の同期を使えないクラスターや、別のエッジを共通管理する環境に広げる場合は、供給方法とアクセス境界を見直す。

### 関連する要件

- [デプロイの不変条件](deployment.md#デプロイの不変条件)
- [起動時シークレットの供給元](../security/secrets.md#起動時シークレットの供給元)

## Modular Monolith を採る

### 背景

IdMagic は 26 のモジュールを持ち、API、ワーカー、バッチ、初期データの投入という複数の実行単位で動く。
現在のモジュールには、独立したデータ所有、担当チーム、デプロイの周期、サービス目標を要求するものがない。
一方、ログインからトークンの発行までの一つの要求は、複数のモジュールの状態を読む。

### 決定

一つの Go モジュール（`go.mod` が定める依存管理の単位）の中に、責務と公開契約で分けた複数のモジュールを置く。
API、ワーカー、バッチは同じ実装を共有し、モジュールの境界は公開パッケージと依存規則で保つ。

### 検討した代替案

| 案 | 利点 | 欠点 | 採らない理由 |
| --- | --- | --- | --- |
| モジュールごとにサービスへ分割する | モジュールごとに独立してデプロイし、スケールできる | モジュール間の呼び出しがネットワークを越え、失敗、再試行、バージョンのずれを扱う必要が生じる。運用する単位が増える | 独立したデプロイを求めるモジュールがなく、通信と運用の費用だけが増える |
| モジュールごとに Go モジュールを分ける | 依存の境界をコンパイラーが強制する | モジュール間の型の変更に、複数の `go.mod` のバージョンの更新が要る | 同じリリースで一緒に変わる実装に、互換性の管理の手間を持ち込む。境界は依存規則の検査で保てる |

### 結果と再検討の条件

モジュール間の呼び出しは関数呼び出しで済み、一つのトランザクションで複数のモジュールの状態を確定できる。
その代わり、境界はコンパイラーではなく `mise run check-boundaries` の検査で保つ必要がある。
利用者の環境へ別に配布する実行単位（Directory Connector、MCP Gateway）は、この判断の例外として公開 HTTP 契約で結ぶ（[境界を選ぶ判断手順](../application/design-guidelines.md#境界を選ぶ判断手順)の D9）。

独立したデータ所有、担当チーム、デプロイの周期、サービス目標のいずれかを必要とするモジュールが現れたら見直す。

### 関連する要件

[論理アーキテクチャ](logical.md#アーキテクチャ様式)、[ランタイムアーキテクチャ](runtime.md#実行単位)

<a id="adr-arch-003"></a>

## モジュール間の依存を共通の規則で検査する

### 背景

モジュール間の import を放置すると、境界が少しずつ崩れる。
境界を守る方法として、許す辺を一覧にする方法と、規則で判定する方法がある。
また、DDD はモデルの境界を Bounded Context として、実装の単位とは別に分類する。

### 決定

設計と実装の単位を Module に統一し、Bounded Context との二重の分類は行わない。
モデルを使う範囲は、各モジュールの設計で説明する。
依存は[バックエンド設計の共通規則](../application/backend.md#モジュール間の依存規則)で検査し、[モジュール間でのモデルの扱い](../application/design-guidelines.md#モジュール間でのモデルの扱い)は別に判断する。
個別の import を許す一覧は持たない。

### 検討した代替案

| 案 | 利点 | 欠点 | 採らない理由 |
| --- | --- | --- | --- |
| 許す辺を一覧にする | 許した依存がひと目で分かる | 一覧へ辺を書き足すだけで違反が消える。辺を認めてよいかの基準が別に要る | 一覧は境界の選択を説明せず、コードと一覧が別々に古くなる |
| Bounded Context を Module とは別に分類する | モデルの意味の違いを分類の名前で示せる | 同じモデルを使う処理でも、保存、画面の編成、起動時の組み立ては別々に分けられるので、分類と Module が一対一に対応しない | モデルの意味の違いは、相手のモデルを使うか、変換するか、一部を共同管理するかの判断で扱える。分類を増やすと、二つの単位の対応を保つ手間だけが増える |

### 結果と再検討の条件

依存の辺はコードから抽出し、規則で判定する。
モデルの関係は、[モジュールの間の依存](../../modules/README.md#モジュールの間の依存)の表が宣言し、[論理アーキテクチャ](logical.md#モジュールの関係)の Context Map が示す。
Context Map は節点に Module を置き、関係の種類だけを DDD から借りる。

依存が製品の保証を破る場合は、共通の規則へ制約を加える。
別々のモデルの間で共同管理する部分が必要になったら、Shared Kernel を比べる。

### 関連する要件

[バックエンド設計：モジュール間の依存規則](../application/backend.md#モジュール間の依存規則)

<a id="adr-arch-004"></a>

## 共有状態を PostgreSQL に集める

### 背景

API は複数のレプリカで動く。
ログインの試行回数の制限、認可コード、再送の防止は、どのレプリカが要求を受けても同じ結果を返す必要がある。

### 決定

永続状態と、レプリカの間で共有すべき短命な状態を PostgreSQL に集める。

### 検討した代替案

| 案 | 利点 | 欠点 | 採らない理由 |
| --- | --- | --- | --- |
| 短命な状態を Redis などのキーバリューストアに置く | 読み書きの遅延が小さく、期限切れの削除をストアに任せられる | 二つ目のステートフルな基盤の運用、バックアップ、障害の検知が要る。永続状態との整合を、別々の確定で保つ必要がある | 現在の負荷は PostgreSQL で足り、運用の費用だけが増える |
| 短命な状態をプロセスのメモリに置く | 外部の基盤が要らない | レプリカごとに状態が分かれ、再送の防止や試行回数の制限がレプリカ数に応じて緩む | 正しさがレプリカの数に依存する |

### 結果と再検討の条件

正しさがレプリカの数から独立し、運用するステートフルな基盤が一つで済む。
その代わり、PostgreSQL の障害は短命な状態を使う機能にも及び、期限切れの行の削除は自分で実装する必要がある。

キャパシティの測定で PostgreSQL が律速点となり、同じ整合性を保つ別の所有境界が必要になったら見直す。

### 関連する要件

[可用性設計：共有状態](../reliability/availability.md#共有状態)

<a id="adr-arch-005"></a>

## 現在の値を保存し、イベントソーシングを採らない

### 背景

監査、パスワードの履歴、ワークフローの実行のように、IdMagic は変更の履歴を必要とする。
状態をイベントの列として保存すれば、履歴と状態を一つの仕組みで扱える。

### 決定

Aggregate は現在の値を保存する。
状態をイベントの列から組み立て直すイベントソーシングは採らない。
ドメインイベントは状態の一次情報ではなく、確定した変更の通知と監査の記録である。

### 検討した代替案

| 案 | 利点 | 欠点 | 採らない理由 |
| --- | --- | --- | --- |
| イベントソーシングを採る | 任意の時点の状態を再現できる。履歴と状態が食い違わない | イベントの型が永続化の形式になり、公開イベントの名前と項目を削除も改名もしない規則が、すべての Aggregate の内部の表現に及ぶ。追記だけのイベントの列から個人データを消すには、暗号鍵の破棄のような別の仕組みが要る | 任意の時点の状態の再現を求める要件がない。User の完全削除と保持期限の削除が難しくなる |

### 結果と再検討の条件

要件が求める履歴は、追記だけの監査の記録と、機能ごとの履歴（パスワードの履歴、ワークフローの実行の記録）で満たす。
内部の表現は、公開イベントの互換性と切り離して変えられる。
その代わり、過去の任意の時点の状態は再現できない。

ある Aggregate の任意の時点の値を再現することが要件になり、監査の記録と機能ごとの履歴では答えられなくなったら見直す。

### 関連する要件

[バックエンド設計：モジュール間イベント](../application/backend.md#モジュール間イベント)

<a id="adr-arch-006"></a>

## ブラウザー向けの UI と API を同一オリジンにする

### 背景

ブラウザーの画面は、Cookie によるセッションで API を呼ぶ。
Cookie が送られる範囲と、`Origin` ヘッダーによる要求元の検証は、画面と API のオリジンの関係で決まる。

### 決定

ブラウザー向けの UI と API を、ゲートウェイで同一オリジンにする。

### 検討した代替案

| 案 | 利点 | 欠点 | 採らない理由 |
| --- | --- | --- | --- |
| UI と API を別のオリジンに置き、CORS で許す | UI と API を別々のドメインで配信できる | Cookie に `SameSite=None` が要り、クロスサイトの要求の防御を CORS の設定とトークンで別に組む必要がある | 防御が設定の正しさに依存し、誤った設定を検出しにくい |

### 結果と再検討の条件

Cookie のスコープと `Origin` の検証が、同一オリジンという一つの前提で成り立つ。
その代わり、UI と API を別のオリジンに置く構成はとれない。
この前提が崩れたデプロイは THREAT-012 として[脅威モデル](../security/threat-model.md#gateway-と-api-プロセス)に記録している。

ブラウザーの認証と CSRF の防御を、オリジンに依存しない検証可能な仕組みへ移すときに見直す。

### 関連する要件

[ランタイムアーキテクチャ：実行単位](runtime.md#実行単位)

<a id="adr-arch-007"></a>

## 単一ホストのクラウドと OS の構成管理を分ける

### 背景

単一ホストでは、VM の初回起動で cloud-init が OS を構成し、その後の更新では運用者が unit とスクリプトを配置し直す必要があった。
初回と更新に同じ構成を適用し、クラウドと OS のどちらに差分があるかを確認できるようにする。

### 決定

OpenTofu はクラウドリソースを管理し、Ansible は OS の初回構築と設定の反復適用、リリースの編成を管理する。
VM の再作成を伴わない修正や中断したリリースの切り戻しを、クラウドの plan から独立して実行できる。
単一ホストは、停止を許容できる段階の稼働先として維持する。
[管理対象](../infrastructure/platform.md#単一ホストの実現方式)と[費用](../infrastructure/platform.md#費用)。

### 検討した代替案

| 方式 | 採否と理由 | 再検討の条件 |
| --- | --- | --- |
| OpenTofu と Ansible | 採用。VM とネットワークの宣言、パッケージやサービスの反復適用をそれぞれの状態管理で行える | すべてのホストをイメージ交換で運用できる |
| OpenTofu 単独 | 不採用。既存 VM のファイルとサービスの修正には接続後の実行手順が別途要る | OS の構成をクラウド側の宣言だけで管理できる |
| Ansible 単独 | 不採用。クラウドリソースの plan、状態、差分を維持する仕組みを別に持つことになる | クラウドリソースを組織の外部基盤が提供し、IdMagic がホストだけを管理する |
| cloud-init とシェル | 不採用。初回起動と継続更新の定義が重複し、既存 VM のドリフト修正に手順が要る | VM が使い捨てになり、更新は必ず交換で行う |
| Packer | 不採用。一台を更新するためにイメージのビルド、検証、交換を管理する費用が増える | 同一イメージを複数台に反復配布し、復旧時間も短縮できる |
| 初めから GKE Autopilot | 不採用。現段階で許容できる停止に対し、クラウド DB とエッジを含む固定費が増える | [移行の条件](../infrastructure/platform.md#段階を上がる条件)に達する |

### 結果と再検討の条件

GKE Autopilot、ネットワーク、Cloud SQL と IAM は OpenTofu で管理する。
アプリの Deployment、単発の Job、定期処理の CronJob は Kustomize で環境ごとに組み立てる。
単一ホストを退役させ、運用者が構成する VM がなくなった時点で Ansible も廃止する。

### 関連する要件

[移行と復旧の条件](../reliability/recovery.md)。

<a id="adr-arch-008"></a>

## AI エージェントの統制を、IdMagic の登録と割当と、取り外せる MCP Gateway の規則の二層に分ける

### 背景

AI エージェントの統制は、OAuth2（接続先の登録と評価）、Authorization（関係タプルと認可モデル）、IdentityManagement（Agent と Group）、TokenVault（外部サービスの資格情報）、MCP Gateway（評価の実行点）にまたがる。
今の接続先の登録（REQ-OAUTH2-091）は、IdMagic が守る対象の定義、Gateway の配置、ツールごとの規則（条件、回数の上限、承認）を一つの型で持つ。
ツールの規則は Gateway がないと効かないのに IdMagic に置かれ、Gateway を外したときにどこまで効くかが登録からは分からない。
管理画面でも、AI エージェントに関わる項目がほかの管理項目と同じ階層の 8 項目に散らばり、利用を許可する画面が 4 か所ある。

同種の製品が、AI エージェントの管理項目とゲートウェイの規則をどう分けているかを比べた。
確認日は 2026-12-17 であり、公式文書の本文を読んだ。
各製品の画面を操作した結果ではない。

| 製品と出典 | 管理項目の置き場所 | ゲートウェイの規則の置き場所 |
| --- | --- | --- |
| Okta（[AI agents](https://help.okta.com/oie/en-us/content/topics/ai-agents/ai-agents.htm)、[Register an AI agent](https://help.okta.com/oie/en-us/content/topics/ai-agents/ai-agent-register.htm)、[Resource connections](https://help.okta.com/oie/en-us/content/topics/ai-agents/ai-agent-connected-resource.htm)、[Add an Agent Gateway](https://help.okta.com/oie/en-us/content/topics/ai-agents/add-agent-gateway.htm)、[MCP servers](https://help.okta.com/oie/en-us/content/topics/ai-agents/ai-agent-mcp-server.htm)） | AI エージェントはディレクトリの下に、MCP サーバーはアプリケーションとリソースの下に、Agent Gateway はセキュリティの下に置く。接続先とスコープの許可は、エージェントのリソース接続（すべて許可、指定だけ許可、不許可）で行う。AI エージェントの無効化は、発行済みのトークンの期限前でも Gateway の要求を止める | Gateway が上流の MCP サーバーとの接続とツールの選択を持つ。引数の条件、回数の上限、承認を求める条件は、読んだ範囲に記載がない |
| Microsoft Entra Agent ID（[Key concepts](https://learn.microsoft.com/en-us/entra/agent-id/key-concepts)、[Agent lists](https://learn.microsoft.com/en-us/entra/agent-id/agent-lists)、[Agent users](https://learn.microsoft.com/en-us/entra/agent-id/agent-users)、[Control user access to agents](https://learn.microsoft.com/en-us/entra/agent-id/control-user-access-agents)） | Entra ID の下の「Agents」に Agent の ID を集め、Agent の ID はサービスプリンシパルの一種として扱う。利用者の代理で動く対話型 Agent と、自分の ID で動く自律型 Agent を区別し、委任の権限はクライアントの許可と利用者自身のアクセスの両方で制限される。Agent のユーザーは Group に入れられるが、ロールを割り当てられる Group には入れられない | 読んだ範囲では、ツールごとの規則を Entra に置く記載はない。リソースの単位はアプリロールとスコープである |
| PingOne（[AI agents](https://docs.pingidentity.com/pingone/ai_agents/p1_ai_agents.html)、[Managing AI agents](https://docs.pingidentity.com/pingone/ai_agents/p1_managing_ai_agents.html)、[MCP servers](https://docs.pingidentity.com/pingone/authorization_using_pingone_authorize/p1az_mcp_servers.html)、[MCP authorization flow](https://docs.pingidentity.com/pingone/authorization_using_pingone_authorize/p1az_mcp_authorization_flow.html)） | AI エージェントは最上位の項目に、OAuth のクライアントとして置く。MCP サーバーは認可の下に置き、リソースとスコープに結び付ける。人の承認は CIBA で行う | ゲートウェイは実行点であり判定をしない。判定のポリシーは MCP サーバー全体への要求を対象にし、ツールごとの規則を組み込みの機能としては持たない |
| Cloudflare（[MCP server portals](https://developers.cloudflare.com/cloudflare-one/access-controls/ai-controls/mcp-portals/)） | 利用者と Group は外部の IdP から得る。ポータルとサーバーごとのアクセスポリシーで、誰がポータルに接続でき、誰にサーバーが見えるかを決める | ツールの有効と無効はポータル全体の設定であり、利用者や Group ごとではない。引数の条件、回数の上限、承認を求める条件は記載がない |

どの製品も、Agent の ID と接続先の単位の許可を ID 基盤に置き、ツールの選択をゲートウェイに置く。
ツールの分類（読み取りか変更か）を持つ製品はなかった。
また、MCP 仕様（[Tools](https://modelcontextprotocol.io/specification/2026-07-28/server/tools)）は、信頼できるサーバー以外から来たツールの注釈を信頼しないことをクライアントに求める。

### 決定

IdMagic は、Gateway を外しても意味を保つ登録と割当を持ち、MCP Gateway はツールの単位の規則を持つ。
分担の基準は、Gateway を外しても IdMagic の登録と割当が意味を保つことである。

| 層 | 持つもの |
| --- | --- |
| IdMagic | 主体、Group（人とエージェントの種別）、接続先とそのツールの集合と分類、接続先の全体またはツールの分類の単位の割当、トークンの発行、委任、承認の実行、停止、監査 |
| MCP Gateway | ツールごとの許否、引数の条件、対象ごとの制約、回数の上限、承認を求める条件、`tools/list` の絞り込み、複数の上流と上流の資格情報 |

Gateway は、[McpGateway の契約](../../modules/mcp-gateway/README.md)の `POST /resource-access/evaluate` と `POST /resource-access/tools` で、IdMagic から割当と承認を得る。
Gateway なしで IdMagic が効かせる範囲は、接続先の単位（トークンの `aud` とスコープ）までとする。
PEP があれば、ツールの分類の単位まで効かせる。

管理者が扱う名詞を四つにし、既存の型に次のように対応させる。

| 名詞 | 内容 | 既存の型 |
| --- | --- | --- |
| 接続先 | 守る MCP サーバーと API | リソースサーバーの登録（`mcp_resource_server`） |
| AI アプリ | 利用者が使うクライアント。利用者の代理でだけ動き、自分の ID を持たない | OIDC アプリケーション、CIMD で識別するクライアント、ID-JAG の要求元 |
| エージェント | 自分の ID で動く主体 | Agent と、それに紐付けた OAuth クライアント |
| 外部サービス接続 | 外部 SaaS の資格情報を IdMagic が預かる接続 | TokenVault のコネクタと本人の接続 |

ほかの判断は次のとおりである。

- **割当の保存先**：割当は、関係タプルの組み込みの型 `idmagic_mcp_operation` に保存し続ける。管理者には型とタプルを見せない。
- **廃止するもの**：テナントが定義する認可モデル、関係タプルの直接の編集、管理者が登録する認可詳細の型。業務データの単位の認可は業務システムの役割とする。組み込みの認可詳細の型（`token_vault_connection`、承認の明細）は残す。
- **承認の分担**：承認の依頼、承認者への通知、承認の記録と一回の消費は IdMagic が実行する。Gateway は、どの呼び出しに承認を求めるかの条件だけを持つ。
- **Group の種別**：Group に人とエージェントの種別を持たせ、エージェントの Group はエージェントだけを含む。人の Group の割当をエージェントの許可の根拠にしない規則（REQ-AUTHORIZATION-016）を保ったまま、エージェントをまとめて割り当てられるようにするためである。
- **本人の代理**：本人の代理で動くエージェントは、本人とエージェントの両方の割当を満たす範囲で動く（REQ-AUTHORIZATION-004）。AI アプリは自分の ID を持たないので、本人の割当だけで動く。
- **エージェントの一覧**：エージェントの一覧に AI アプリを並べない。読んだ製品はいずれも、自分の ID で動く Agent を、利用者が使うアプリと別に管理する。AI アプリは割当を持たないので、同じ一覧に並べると割当の画面で選べないものが混ざる。
- **ツールの分類**：ツールの分類は、管理者が登録する変更度（`none`、`reversible`、`irreversible`）で決める。MCP のツールの注釈（`readOnlyHint`、`destructiveHint`）は、ツールを取り込むときの初期値の提案にだけ使い、管理者の確定なしに分類にしない。注釈は上流のサーバーが自己申告する値であり、分類は割当の範囲を決めるためである。

管理画面では、四つの名詞を管理対象ごとの領域に置く。
エージェントはディレクトリに、接続先、AI アプリ、外部サービス接続（画面の名前は「外部サービスの OAuth 設定」）はアプリケーションに置き、配置は[管理コンソールのサイドバー](../../modules/frontend/features/admin-console.md#サイドバー)が定める。
四つの使い方（社員の AI アプリ、アプリ間の ID 連携、自律エージェント、外部 SaaS の代理実行）と、すべての使い方に共通する承認、棚卸し、停止、監査の運用は、[AI エージェントのガイド](../../development/ai-agents/README.md#使い方)が案内する。

### 検討した代替案

| 方式 | 採否と理由 | 再検討の条件 |
| --- | --- | --- |
| IdMagic の登録と割当、Gateway の規則の二層に分ける | 採用。Gateway を外しても、残る割当はトークンの `aud` とスコープで効く。ツールの規則は、それを効かせる Gateway と同じ場所で管理できる | なし |
| 規則をすべて IdMagic に残す（今の形） | 不採用。Gateway を外したときに効かない規則が IdMagic に残り、管理者はどの規則が効いているかを登録から判断できない | Gateway なしでツールの単位を判定できる経路（業務 API への組み込みなど）が主な使い方になる |
| ツールごとの割当を IdMagic に残す | 不採用。PEP がなければ効かず、割当がツールの数だけ増える | 一つの接続先のツールを主体ごとに細かく分ける需要が、分類の単位では足りないと分かる |
| 認可モデルと関係タプルを「詳細設定」に下げて残す | 不採用。対象ごとの制約を Gateway へ移すと、IdMagic でテナント定義の型を読む処理がなくなり、どちらで効くかが曖昧になる | 業務データの単位の認可を IdMagic に集める需要が出る |
| 割当の保存先を専用のテーブルへすぐ移す | 不採用。管理者には見えない違いであり、後から移せる | 関係タプルの汎用の機能を外し、組み込みの型だけが残る |
| AI アプリをエージェントの一覧に並べる | 不採用。AI アプリは自分の ID と割当を持たず、同じ一覧では割当の対象と対象でないものが混ざる | AI アプリにも自分の ID で動く使い方が要る |
| ツールの分類を MCP の注釈から決める | 不採用。注釈は上流の自己申告であり、MCP 仕様も信頼できないものとして扱うことを求める | 上流のサーバーを信頼できるものとして登録する仕組みを持つ |

### 結果と再検討の条件

Gateway を使わない接続先は、Gateway の設定を入力せずに登録でき、割当は接続先の単位で効く。
ツールの単位の統制を求める接続先は Gateway を置く必要があり、Gateway を迂回できる構成ではツールの規則を保証できない。
業務データの単位の認可（文書ごとの共有など）は IdMagic で表現できなくなり、業務システムが持つ。

ツールの規則は MCP Gateway の規則（REQ-MCPGATEWAY-016、REQ-MCPGATEWAY-017、REQ-OAUTH2-123）へ移し、テナントの認可モデル、関係タプルの編集、認可詳細の型の管理は廃止した。
同種の製品がツールの分類や承認の条件をゲートウェイに置かず ID 基盤に置くように変わったとき、または Gateway なしで使う接続先が大半になったときに見直す。

### 関連する要件

| 要件 | 機能仕様 |
| --- | --- |
| REQ-OAUTH2-062、REQ-OAUTH2-083 | [リソースアクセス](../../modules/oauth2/features/resource-access.md) |
| REQ-OAUTH2-091 | [マネージド MCP](../../modules/oauth2/features/hosted-mcp.md) |
| REQ-AUTHORIZATION-004、REQ-AUTHORIZATION-016 | [判定](../../modules/authorization/features/check.md) |
| REQ-AUTHORIZATION-002、REQ-AUTHORIZATION-020 | [関係タプル](../../modules/authorization/features/relation-tuple.md) |
| REQ-MCPGATEWAY-016、REQ-MCPGATEWAY-017 | [MCP Gateway の実行](../../modules/mcp-gateway/features/runtime.md) |
| REQ-FRONTEND-010 | [管理コンソールのリソース操作](../../modules/frontend/features/admin-console.md) |
