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
| [ADR-ARCH-008](#adr-arch-008) | AI エージェントの統制を、IdMagic が標準のトークンとクレームで公開する割当と、Gateway の執行に分ける |
| [ADR-ARCH-009](#adr-arch-009) | SQL を手で書き、sqlc で型付きの Go コードを生成する |
| [ADR-ARCH-010](#adr-arch-010) | 製品のコードを、製品の名前の最上位のディレクトリに置く |
| [ADR-ARCH-011](#adr-arch-011) | メモリの永続化アダプターを廃止し、PostgreSQL に統一する |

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
使う時点では製品の構成とクラウド側の仕様が変わっており、先に作っても見直しが要るためである。
単一ホストと汎用 Kubernetes の設定値は、それぞれの構成ファイルに直接書く。
Cloudflare は計算リソースに使わず、段階 1 のエッジでも必須にしない。

段階 2 では、Cloud Run の受信を Google Cloud の HTTPS ロードバランサーに集める。
frontend と API を同じサービスに置くと、API のための公開経路を増やさずに既存のルーティングを使える。
段階 3 では、GKE 標準の同期で Secret Manager の値を Kubernetes Secret へ反映する。
同期後の接続 URL と鍵ファイルは、既存のプロセス設定で参照できる。

### 検討した代替案

| 案 | 採否と理由 |
| --- | --- |
| OpenTofu | 採用。宣言的な構成と Google provider を使え、オープンなライセンスの下で運用できる |
| Terraform | 不採用。今回の構成に OpenTofu で不足する機能がなく、ライセンスの違いを受け入れる理由がない |
| Pulumi | 不採用。汎用言語のランタイムとコードの構造を増やす利点が、少数の宣言的リソースでは小さい |
| 初めから GKE | 不採用。利用者が少ない段階の月額と運用に見合わない |
| Cloudflare Containers | 不採用。Go は Workers で直接動かず、Containers と外部 PostgreSQL が必要になる。worker が定期的に DB を読むため常時の実行費用が残る |
| Cloudflare を最初からエッジに置く | 不採用。テスト環境は Caddy だけで TLS を終端できる。自分のドメインと WAF が必要になった時点で追加する |
| Cloudflare を段階 2 の入口にする | 不採用。Cloud Run への直接到達の防止と、別の管理境界が加わる |
| 段階 3 の Kubernetes Secret を運用基盤が作る | 不採用。Secret Manager のバージョンの反映を、運用手順で同期することになる |
| 三段階の構成をすべて先に作り、共通のパラメーターから生成する | 不採用。一度は採ったが、段階 2 と 3 の構成を GCP に適用しないまま、生成処理と検査を保守することになった。生成先が単一ホストと定期バッチだけなら、共有する値は起動コマンドなどに限られ、生成処理を保つ利点が小さい |

2026-12-13 に [OpenTofu の状態保管](https://opentofu.org/docs/language/settings/backends/gcs/)、[Cloudflare Containers の料金](https://developers.cloudflare.com/containers/platform/pricing/)と [Cloud SQL の料金](https://cloud.google.com/sql/pricing)を参照した。

### 結果と再検討の条件

段階 1 ではホスト障害と更新中の停止を受容する。
移行は[測れる条件](../infrastructure/platform.md#段階を上がる条件)で判断し、DB とマスター鍵を一緒に復元する。
Cloud Run の終了猶予や worker のスケールの制約が変わったら段階 2 と 3 の境界を見直す。
GKE 標準の同期を使えないクラスターや、別のエッジを共通管理する環境に広げる場合は、シークレットの供給方法とアクセス境界を見直す。
複数の段階を並行して稼働させ、同じ値の変更が一部の段階に届かなくなったら、値を共有する方法を見直す。

一度作った段階 2 と 3 の構成、生成処理、適用手順は、コミット `6a89b6d91be76abbc49dee11ade1b1a1a0e65c7a` から取り出せる。
対象は `infra/deploy/cloud-run/`、`infra/deploy/gke/`、`infra/k8s/overlays/gke/`、`infra/parameters.ts`、`tools/generate-infra/`、`docs/runbooks/cloud-deployment.md` である。
確かめたのは模擬 plan とマニフェストの描画までで、GCP には適用していない。

### 関連する要件

[品質要件](../../requirements/quality.md)と[復旧設計](../reliability/recovery.md)。

<a id="adr-arch-002"></a>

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
利用者の環境へ別に配布する実行単位（Directory Connector、MCP Gateway）は、この判断の例外として公開 HTTP 契約で結ぶ（[境界を選ぶ判断手順](../../development/module-boundaries.md#境界を選ぶ判断手順)の D9）。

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
依存は[バックエンド設計の共通規則](../application/backend.md#モジュール間の依存規則)で検査し、[モジュール間でのモデルの扱い](../../development/module-boundaries.md#モジュール間でのモデルの扱い)は別に判断する。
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

監査、パスワードの履歴、プロビジョニングの実行のように、IdMagic は変更の履歴を必要とする。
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

要件が求める履歴は、追記だけの監査の記録と、機能ごとの履歴（パスワードの履歴、プロビジョニングタスクの記録）で満たす。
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

段階 3 では、GKE Autopilot、ネットワーク、Cloud SQL と IAM を OpenTofu で管理する。
アプリの Deployment、単発の Job、定期処理の CronJob は Kustomize で環境ごとに組み立てる。
単一ホストを退役させ、運用者が構成する VM がなくなった時点で Ansible も廃止する。

### 関連する要件

[移行と復旧の条件](../reliability/recovery.md)。

<a id="adr-arch-008"></a>
## AI エージェントの統制を、IdMagic が標準のトークンとクレームで公開する割当と、Gateway の執行に分ける

### 背景

AI エージェントの統制は、OAuth2（接続先の登録と評価）、Authorization（関係タプル）、IdentityManagement（Agent と Group）、UpstreamOAuth（外部サービスの資格情報）、MCP Gateway（実行点）にまたがる。
最初の分担では、IdMagic が接続先の登録と割当とツールの分類を持ち、Gateway がツールごとの規則（引数の条件、回数の上限、承認を求める条件）を持った。
Gateway は呼び出しのたびに IdMagic の独自の評価 API（`POST /resource-access/evaluate` と `POST /resource-access/tools`）を呼び、割当の判定と回数の数え上げは IdMagic が行った。

この形では、別製品の Gateway を実行点（PEP）に使えない。
独自 API を実装しない Gateway は割当を判定できず、Envoy の構成でも判定を返すのは IdMagic の Gateway である。
また、外部サービスのトークンは IdMagic が保管し、IdMagic が代理で外部 API を呼ぶ（UpstreamOAuth）。
トークンを使うのは中継する側だけなのに、その一次情報源がアイデンティティの関心の中にある。

同種の製品が、IdP と Gateway の間をどうつなぎ、どこで判定するかを比べた。
確認日は 2026-12-17 と 2026-12-19 であり、公式文書の本文を読んだ。
各製品の画面を操作した結果ではない。
表の「記載がない」は、読んだ範囲の文書に記載がないことを示し、機能がないことを確かめたものではない。

まず、IdP の側の製品と、IdP と組んで判定する製品である。

| 製品と出典 | 判定と規則の置き場所 | 回数の上限 | 外部サービスのトークン |
| --- | --- | --- | --- |
| Okta（[AI agents](https://help.okta.com/oie/en-us/content/topics/ai-agents/ai-agents.htm)、[Resource connections](https://help.okta.com/oie/en-us/content/topics/ai-agents/ai-agent-connected-resource.htm)、[Add an Agent Gateway](https://help.okta.com/oie/en-us/content/topics/ai-agents/add-agent-gateway.htm)） | エージェントのリソース接続（すべて許可、指定だけ許可、不許可）を IdP に置き、Gateway がツールを選ぶ。AI エージェントの無効化は、発行済みのトークンの期限前でも Gateway の要求を止める | 記載がない | IdP（Okta と Auth0 の Token Vault）がアプリに返す |
| Microsoft Entra Agent ID（[Key concepts](https://learn.microsoft.com/en-us/entra/agent-id/key-concepts)）、[Continuous access evaluation](https://learn.microsoft.com/en-us/entra/identity/conditional-access/concept-continuous-access-evaluation) | 許可の単位はアプリロールとスコープで、トークンに載る。利用者の削除と無効化、パスワードの変更、更新トークンの取り消し、高いリスクをリソースへ伝え、リソースは期限前のトークンを拒否してクライアントに取り直させる。伝わるまで最大 15 分かかることがある | 記載がない | 対象外 |
| Azure API Management（[Credential manager](https://learn.microsoft.com/en-us/azure/api-management/credentials-overview)） | Gateway のポリシーで判定する | Gateway のポリシー | Gateway の側が更新トークンを暗号化して保管し、期限が近づくと更新する。利用者は一度だけ同意する |
| PingOne（[MCP authorization flow](https://docs.pingidentity.com/pingone/authorization_using_pingone_authorize/p1az_mcp_authorization_flow.html)） | Gateway は判定をせず、MCP サーバー全体への要求を PDP に問い合わせる。人の承認は CIBA で行う | 記載がない | 対象外 |

次に、IdMagic の割当を執行させたい MCP Gateway である。
OSS と製品から二つずつ選んだ。
Envoy AI Gateway も候補にしたが、文書の URL が別のドメインへ転送され、同じ事業の文書かを確かめられなかったので読んでいない。

| 製品と出典 | IdMagic から受け取るもの | ツールの単位の判定 | 取り消し | 回数の上限 | 上流の資格情報 |
| --- | --- | --- | --- | --- | --- |
| agentgateway（OSS。[JWT](https://agentgateway.dev/docs/standalone/latest/documentation/configuration/security/authentication/jwt-authn.md)、[MCP の認証](https://agentgateway.dev/docs/standalone/latest/documentation/configuration/security/authentication/mcp-authn.md)、[MCP の認可](https://agentgateway.dev/docs/standalone/latest/documentation/configuration/security/authorization/mcp-authz.md)、[回数の上限](https://agentgateway.dev/docs/standalone/latest/documentation/configuration/resiliency/rate-limits.md)、[トークン交換](https://agentgateway.dev/docs/standalone/latest/documentation/configuration/security/backend-authn/token-exchange/standard.md)） | JWT を JWKS で検証する。`audiences` はリスナーか経路の方針に置く。保護リソースのメタデータを返す | JWT のクレームとツール名の CEL の規則。拒否したツールを `tools/list` から除き、呼び出しには JSON-RPC の -32602 を返す。403 と `insufficient_scope` は記載がない | SSF、イントロスペクション、DPoP は記載がない。外部の判定は Envoy の `ext_authz` | 手元か Envoy の Rate Limit サービス。ツールごとのキーを書ける | RFC 8693 のトークン交換、ID-JAG、パススルー |
| IBM ContextForge（OSS。[SSO](https://ibm.github.io/mcp-context-forge/manage/sso/)、[RBAC](https://ibm.github.io/mcp-context-forge/manage/rbac/)、[RFC 9728](https://ibm.github.io/mcp-context-forge/architecture/rfc9728-compliance/)、[上流の OAuth](https://ibm.github.io/mcp-context-forge/manage/oauth/)） | IdP へ SSO し、Gateway が自分の JWT を発行する。IdP の属性をチームとロールへ対応させる | チーム、ツールの公開範囲、RBAC のロール。OPA と Cedar のプラグイン | Gateway のトークンの `jti` による失効。SSF と SCIM は記載がない | プラグインで利用者、テナント、ツールごと | 利用者ごとの認可コードのトークンを暗号化して保管する |
| Cloudflare MCP server portal（[MCP server portals](https://developers.cloudflare.com/cloudflare-one/access-controls/ai-controls/mcp-portals/)、[OIDC のカスタムクレーム](https://developers.cloudflare.com/cloudflare-one/integrations/identity-providers/generic-oidc/)、[SCIM](https://developers.cloudflare.com/cloudflare-one/team-and-resources/users/scim/)、[Managed OAuth](https://developers.cloudflare.com/cloudflare-one/access-controls/applications/http-apps/managed-oauth/)） | Access が OIDC の RP として IdMagic にログインし、ID トークンのカスタムクレームを Access ポリシーの条件に使う。MCP クライアントには Access が不透明なトークンを発行する | MCP サーバーごとの Access ポリシー。ツールはポータルごとに有効と無効を切り替え、利用者ごとには変えられない | IdP の SCIM で利用者を削除すると Access のセッションを取り消す。トークンの更新のたびにポリシーを評価し直す | 記載がない | 利用者ごとの OAuth の許可か管理者の資格情報を Cloudflare が保管する |
| AWS Bedrock AgentCore Gateway（[受信の認可](https://docs.aws.amazon.com/bedrock-agentcore/latest/devguide/gateway-inbound-auth.html)、[Policy](https://docs.aws.amazon.com/bedrock-agentcore/latest/devguide/policy-getting-started.html)、[インターセプター](https://docs.aws.amazon.com/bedrock-agentcore/latest/devguide/gateway-interceptors.html)、[送信の認証](https://docs.aws.amazon.com/bedrock-agentcore/latest/devguide/gateway-outbound-auth.html)） | Discovery の URL、許可する `aud`、クライアント、スコープで JWT を検証する。設定は Gateway ごとに一つ。保護リソースのメタデータと、403 と `insufficient_scope` を返す | Cedar の方針はツールと引数を条件にし、JWT のクレームを参照する方法は記載がない。クレームでの判定は要求のインターセプター（Lambda）で行う | 記載がない | 記載がない | OAuth のクライアントクレデンシャル、認可コード、トークン交換、API キー |

MCP Gateway には二つの型がある。
agentgateway と AgentCore Gateway は、IdMagic のアクセストークンを受け取って手元で検証する（以下、**リソースサーバー型**）。
ContextForge と Cloudflare は、Gateway 自身が MCP クライアントにトークンを発行し、IdMagic をログインにだけ使う（以下、**ログイン連携型**）。
ログイン連携型には IdMagic のアクセストークンが届かないので、スコープでは割当を伝えられない。
また、読んだ 4 製品のどれも、SSF の受信、AuthZEN の PEP、DPoP の検証、人の承認を記載していない。

IdP が外部サービスのトークンを持つ Okta と Auth0 は、トークンをアプリに返す方式である。
IdMagic はトークンを Agent に渡さないので、この理由は当てはまらない。

つなぐための標準は次のとおりである。

- [RFC 9068](https://www.rfc-editor.org/rfc/rfc9068.html) の JWT のアクセストークンは、Gateway が JWKS だけで検証できる。IdMagic はこれをデフォルトにし、有効期間を 600 秒にしている（[トークンの設計](../../modules/oauth2/features/token.md#データ)）。
- [MCP の認可](https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization)は、スコープの不足を 403 と `insufficient_scope` で示し、クライアントにスコープを足して取り直させる。MCP のクライアントが認可で送るのは `resource` とスコープであり、`authorization_details` を送らないクライアントがある。
- [OpenID Connect Core](https://openid.net/specs/openid-connect-core-1_0.html) の ID トークンは、ログインした RP へ主体の属性をクレームで渡す。
- [SCIM 2.0](https://www.rfc-editor.org/rfc/rfc7644.html) は、下流のサービスへ利用者と Group の作成、変更、無効化、削除を送る。
- [RFC 9728](https://www.rfc-editor.org/rfc/rfc9728.html) の保護リソースのメタデータは、`dpop_bound_access_tokens_required` で、DPoP で束縛したトークンを求めるかを示す。
- [SSF 1.0、CAEP 1.0、RISC 1.0](https://openid.net/wg/sharedsignals/specifications/) と [AuthZEN Authorization API 1.0](https://openid.net/specs/authorization-api-1_0-final.html) も比べたが、読んだ MCP Gateway はどれも記載していない。
- [MCP のツールの注釈](https://modelcontextprotocol.io/specification/2026-07-28/server/tools)（`readOnlyHint`、`destructiveHint`）は、信頼できるサーバーから来たもの以外は信頼しないことがクライアントに求められている。

### 決定

IdMagic はアイデンティティの関心（誰が、誰の代わりに、どの接続先で、どのスコープを使えるか）を持つ。
それを、Gateway の型に合わせた標準の形で公開する。
Gateway は資源へのアクセスの執行の関心を持ち、判定を手元で行う。
分担の基準は二つある。
一つは、Gateway を外しても IdMagic の割当がトークンの `aud` とスコープで意味を保つことである。
もう一つは、同じ事実の一次情報源を二か所に置かないことである。

| 層 | 持つもの |
| --- | --- |
| IdMagic | 主体、Group（人とエージェントの種別）、接続先と割当、割当を表すトークンとクレームの発行、委任、承認の実行、停止、下流への SCIM の送信、監査 |
| Gateway | トークンの検証、ツールの集合とツールに必要なスコープ、スコープによるツールの判定と `tools/list` の絞り込み、ツールごとの規則（引数の条件、承認を求める条件、回数の上限と数え上げ）、上流と上流の資格情報（外部サービスのトークンを含む） |

#### 割当を、トークンの形とクレームの形で公開する

割当は「誰に」と「何を」の組である。
「誰に」はユーザー、エージェント、Group で選び、「何を」は接続先に登録したスコープで選ぶ。
管理画面ではスコープを一つずつ選び、スコープを定めない接続先では、使えるかどうかだけを割当で決める。
IdMagic 独自の段階やスコープ名は持たない（#248）。最初の分担では三段階の共通のスコープを置いたが、接続先が定めたスコープと二重になり、管理者が対応を覚える必要があったので廃止した。
IdMagic はこれを、Gateway の型に応じて次の二つの形で公開する。
Gateway の判定には IdMagic の独自 API を使わせず、IdMagic の Gateway も同じ形だけで判定する。

| 形 | 対象の Gateway | IdMagic が出すもの | Gateway の執行 |
| --- | --- | --- | --- |
| トークンの形 | リソースサーバー型（agentgateway、AgentCore Gateway、IdMagic の Gateway） | RFC 9068 のアクセストークン。`aud` は接続先、`scope` は割当が許すスコープ | ツールごとに判定する（agentgateway の CEL、IdMagic の Gateway の規則）か、Gateway の入口ごとに判定する（AgentCore の許可するスコープと要求のインターセプター） |
| クレームの形 | ログイン連携型（Cloudflare MCP server portal、ContextForge） | Gateway をアプリケーションとして登録した OIDC の ID トークンに、接続先とスコープの組のクレームを載せる | Gateway に入口（ポータル、仮想サーバー）を作り、クレームの値を条件にした方針で振り分ける |

IdMagic は、トークンを発行するときに、要求されたスコープを主体の現在の割当の範囲に絞る。
本人の代理で動くエージェントのトークンは、本人とエージェントの両方の割当が許すスコープに絞る（REQ-AUTHORIZATION-004）。

クレームの形は、ツールの単位ではなく、Gateway が作る入口の単位で効く。
クレームの形で使う接続先も、IdMagic の側では一つの接続先であり、スコープごとの入口を別の接続先として登録しない。
管理者は OIDC アプリケーションごとにクレームを公開する接続先を選ぶ。
クレーム名は `idmagic_mcp_entitlements` とし、値は `resource` の URL とスコープを `#` で結ぶ。スコープを登録していない接続先では `resource` の URL だけにする。
Cloudflare の Access ポリシーが配列の値全体を照合することと、`resource` がフラグメントを許さない URI であることから、この表現を選んだ。
ログイン連携型 Gateway の構成は [導入と運用](../../runbooks/login-connected-mcp-gateway.md) に記す。

ツールと、ツールに必要なスコープの一次情報源は、どちらの形でも Gateway の設定である。
必要なスコープを決めていないツールは、登録のすべてのスコープを求める。
MCP のツールの注釈は、ツールを取り込むときの参考として示すだけにする。
IdMagic の Gateway の設定は、マネージド型でもセルフホスト型でも Gateway の管理画面か設定ファイルが持ち、IdMagic の登録には複製しない。

#### Gateway を IdMagic の外で動かし、Gateway のための登録を持たない

マネージド型は、セルフホスト型と同じ実行単位を、IdMagic の運用者が複数テナントの構成で動かしたものである。
公開 URL は Gateway 専用のホストに置き、上流、規則、資格情報は Gateway 専用の DB に置く。
中継の負荷と停止を、ログインとトークンの発行から切り離すためである。
同じ中継を、配置方法ごとに二つ実装する必要もなくなる。

IdMagic は Gateway の有無と配置を区別しない。
Gateway が公開する URL は、ほかの MCP サーバーと同じ接続先として登録する。
承認とトークン交換の照合に要る値は、接続先の任意の項目である、扱うクライアントと交換先だけにする（REQ-OAUTH2-143）。

#### 取り消しを、製品が従う標準の手段で伝える

Gateway 向けに失効を押し出す経路（SSF の受信、要求ごとの問い合わせ）は設けない。
読んだ MCP Gateway のどれも、それを受けないからである。
取り消しは、形ごとに次の手段で伝える。

| 形 | 割当の縮小 | 利用者と Agent の無効化、削除、強制終了 |
| --- | --- | --- |
| トークンの形 | トークンの更新のたびに割当へ絞り直す。遅れの上限はアクセストークンの有効期間 | 更新と取り直しを拒否する。遅れの上限はアクセストークンの有効期間 |
| クレームの形 | Gateway がセッションかトークンの更新でログインを評価し直すまで遅れる | SCIM で Gateway に無効化と削除を送る。Cloudflare は削除でセッションを取り消す |

アクセストークンの有効期間は接続先ごとに短くでき、デフォルトは 600 秒とする。
Agent をすぐに止めたい接続先では、有効期間を短くする。
クレームの形では、管理者が Gateway のセッションを短くして遅れを抑える。
人の承認を求める呼び出しは、承認の使用を確定するために IdMagic へ問い合わせるので、その時点の割当と失効で止まる。

SharedSignals の SSF の送信は、SSF の受信者一般のために残す。
Gateway の要件にはしない。

上流 OAuth の資格情報を保管する Gateway は、利用者のライフサイクルを保管済みの接続へ反映するため、RISC の通知を受ける。

#### 判定の評価 API をなくし、承認の API だけを残す

独自の評価 API はなくす。
判定はトークンの形かクレームの形で足りる。

人の承認の依頼、承認者への通知、承認の記録と一回の消費は、IdMagic が実行する。
Gateway は、どの呼び出しに承認を求めるかの条件だけを持つ。
読んだ MCP Gateway のどれも人の承認を持たないので、承認は IdMagic の Gateway の機能とし、承認の起票と一回の消費だけを行う API を残す。
この API は、提示されたトークンの主体についてだけ起票し、任意の主体を問う入口にしない。
PEP の資格情報を持つ者が、他人の権限を探索できないようにするためである。

起票と参照と消費は `POST /resource-access/approval` にまとめる。
Gateway は一つの要求で一回だけこの API を呼び、IdMagic は DPoP の証明と現在の割当を確かめて承認を扱う。
複数の上流を束ねる集約は、集約宛てのトークンのスコープだけで判定し、集約への割当を、載せた上流への割当とみなす。
上流の割当だけを外した利用者も、集約の割当が残る限り集約から呼べる。

上流への交換は RFC 8693 の `token` エンドポイントで行う。
IdMagic は、接続先の登録が名指す機密クライアントを、元トークンの送信者制約を検証する主体として信頼し、元トークンの宛先と登録の交換先の対応を確かめ、Gateway が証明した鍵に発行トークンを束縛する。
Gateway の資格情報とその Gateway 宛てのトークンを取得した者は、登録された交換先へのトークンを自分の鍵に束縛できるため、機密クライアントの資格情報の保護と Gateway の実行環境の信頼が必要になる。

#### 回数の上限を Gateway の配置ごとに数える

回数の上限の一次情報源は Gateway の規則なので、数えるのも Gateway である。
読んだ MCP Gateway も、上限を Gateway の側に持つ。
回数は Gateway の配置ごとに持ち、同じ接続先の複数の配置の間でも、マネージド型とセルフホスト型の間でも共有しない。
当面は台ごとに数え、複数台の間で共有しない。
複数台で動かす運用者は、上限を台数で割って設定する。
上限の目的は暴走した Agent を止めることであり、偏った振り分けで早めに止まる誤差は安全側にある。
これは最初の実装の範囲を絞るための判断であり、共有を禁じる決定ではない。
共有が要る運用が出てきたら、Envoy の Rate Limit サービスなどの共有の保存先を任意の設定として足す。

#### 外部サービスのトークンを Gateway の側に置く

外部サービスへのコネクタ、本人の接続、トークンの更新は、Gateway の側の部品として持つ。
読んだ MCP Gateway も、上流の資格情報を自分で保管するか、トークン交換で得る。
したがって、この部品は IdMagic の Gateway のためのものであり、別製品の Gateway には求めない。
マネージド型とセルフホスト型の両方がこの部品を持つ。
更新トークンは失うと利用者全員が同意をやり直すので元のデータであり、配置ごとに一か所の DB に暗号化して置き、更新の排他もそこで行う。
アクセストークンは更新トークンから取り直せるキャッシュとして扱う。
本人の接続の画面は Gateway が配信し、本人の認証は Gateway を IdMagic の OIDC の RP にして行う。
本人がその接続の利用を委任した根拠は、Gateway 宛てのトークンの主体が接続の持ち主と一致することに置き、以前の認可詳細の種類 `token_vault_connection` を廃止する。
Auth0 の製品名である Token Vault の名前は使わない。

#### 権限の影響度を申告させない

スコープ、認可詳細の種類、ツールのどれにも、変更の大きさや個人データの扱いを申告させない。
同意の画面では、接続先に登録したスコープの説明を示し（REQ-OAUTH2-008、REQ-OAUTH2-145）、承認の画面では、ツール名と引数を示す。
影響度は OAuth 2.0 にない独自の分類で、申告のない権限には一律の警告が出て、読み取りだけの権限と区別できなかった。

#### 別製品の Gateway が PEP になる条件

トークンの形の Gateway には、次の条件を求める。

| 区分 | 条件 |
| --- | --- |
| 必須 | RFC 9068 の JWT の署名、`iss`、`exp` を検証し、`aud` が経路の接続先と一致することを検証する。経路の間で `aud` の一覧を共有しない |
| 必須 | ツールに必要なスコープをトークンが持たなければ、`tools/call` を拒否する |
| 必須 | 提示されたトークンを上流へ渡さない（MCP の認可） |
| 推奨 | `tools/list` から呼べないツールを除く |
| 推奨 | スコープが足りないとき、403 と `insufficient_scope` で必要なスコープを示す |
| 接続先が求めるとき | `cnf.jkt` を持つトークンで DPoP の証明を検証する（RFC 9449） |
| 任意 | 上流へのトークン交換（RFC 8693）か ID-JAG |

別の接続先が同じ名前のスコープを登録することがあるので、`aud` だけが接続先を分ける。
経路の間で `aud` の一覧を共有すると、ある接続先宛てのトークンが、同じ名前のスコープを持つ別の接続先でも通る。

IdMagic は、接続先の登録が DPoP を求めるときだけ、トークンを DPoP で束縛する。
DPoP を検証できない Gateway の前で束縛したトークンを発行すると、拒否されるか、`cnf` を無視して Bearer として通るかのどちらかになるからである。

クレームの形の Gateway には、割当のクレームを条件にできる方針と、SCIM の無効化と削除でセッションを止めることを求める。

#### 引き継ぐ判断

次の判断は、最初の分担から変えない。

管理者が扱う名詞は四つにし、既存の型に次のように対応させる。

| 名詞 | 内容 | 既存の型 |
| --- | --- | --- |
| アプリケーション | ユーザーがサインインする先 | OIDC、SAML、WS-Federation のアプリケーション、ID-JAG の要求元 |
| エージェント | MCP サーバーなどを呼び出す側。自分の ID で動くものと、Claude Code のようにユーザーの代理で動くものを含む | Agent と、それに紐付けた OAuth クライアント（CIMD で識別する公開クライアントを含む） |
| MCP サーバー | 守る MCP サーバーと API | リソースサーバーの登録（`mcp_resource_server`） |
| 外部サービス接続 | 外部 SaaS の資格情報を Gateway の側が預かる接続 | UpstreamOAuth のコネクタと本人の接続 |

- **割当の保存先**：割当は、関係タプルの組み込みの型 `idmagic_mcp_operation` に保存し続ける。管理者には型とタプルを見せない。
- **廃止したもの**：テナントが定義する認可モデル、関係タプルの直接の編集、管理者が登録する認可詳細の型。業務データの単位の認可は業務システムの役割とする。
- **Group の種別**：Group に人とエージェントの種別を持たせ、エージェントの Group はエージェントだけを含む。人の Group の割当をエージェントの許可の根拠にしない規則（REQ-AUTHORIZATION-016）を保ったまま、エージェントをまとめて割り当てられるようにするためである。
- **ユーザーの代理**：エージェントがユーザーの代理で動くときは、ユーザーとエージェントの両方に MCP サーバーの割当を求める。エージェントが自分の ID で動くときは、エージェントの割当だけで決める。
- **AI クライアントの置き場所**：Claude Code のような AI クライアントはエージェントとして登録する。責任者、停止、棚卸し、監査を、自分の ID で動くエージェントと同じ一覧で扱うためである（#247）。最初の分担では「AI アプリ」という別の名詞を置いたが、管理者がどこに登録するかを判断できなかったので廃止した。

管理画面では、四つの名詞を管理対象ごとの領域に置く。
エージェントはディレクトリに、MCP サーバーはアプリケーションの領域に置き、配置は[管理コンソールのサイドバー](../../modules/frontend/features/admin-console.md#サイドバー)が定める。
外部サービス接続は、IdMagic の Gateway の中継だけが使うので、管理コンソールには置かず、Gateway の管理画面で設定する（REQ-FRONTEND-011）。
使い方ごとの設定と、承認、棚卸し、停止、監査の運用は、[AI エージェントのガイド](../../development/ai-agents/README.md#使い方)が案内する。

### 検討した代替案

| 問い | 方式 | 採否と理由 | 再検討の条件 |
| --- | --- | --- | --- |
| 判定の分担 | 割当を公開し、Gateway が手元で判定する | 採用。標準のトークンの検証とスコープの検査、またはログインのクレームだけで、別製品の Gateway が判定できる。Gateway がなくても、スコープを検査するリソースサーバーで割当が効く | なし |
| 判定の分担 | IdMagic が毎回判定する（最初の分担） | 不採用。独自 API を実装しない Gateway は割当を判定できず、別製品の Gateway を PEP に使えない | なし |
| 割当の公開の形 | トークンの形だけにする | 不採用。ログイン連携型の Gateway（Cloudflare、ContextForge）には IdMagic のアクセストークンが届かず、割当を使えない | なし |
| 割当の公開の形 | ログイン連携型で、スコープごとの入口を別の接続先として登録する | 不採用。一つの割当が複数の接続先に分かれ、割当の一次情報源が二重になる | なし |
| 割当の単位 | IdMagic が定める三段階（読み取りだけ、取り消せる変更まで、すべて）の共通のスコープ | 不採用（最初の分担を改めた）。Auth0、Okta、Entra ID は API ごとに登録したスコープや権限を割り当てる。独自の段階は接続先のスコープと二重になり、別製品の MCP サーバーがそのままでは検査できない | なし |
| トークンへの載せ方 | ツールごとの `authorization_details` | 不採用。明細を送らない MCP クライアントがあり、トークンがツールの数だけ大きくなる | MCP のクライアントが明細を送るのが一般的になる |
| トークンへの載せ方 | `roles` などの独自のクレーム | 不採用。接続先ごとの権限を表す標準の意味がなく、MCP のステップアップはスコープで行う | なし |
| ツールに必要なスコープの一次情報源 | IdMagic に置く（最初の分担） | 不採用。Gateway の判定が要するのに IdMagic にあると、別製品の Gateway は IdMagic の独自 API で取りに来る必要がある | Gateway なしでツールの単位を判定する経路が主な使い方になる |
| ツールに必要なスコープの一次情報源 | MCP のツールの注釈から決める | 不採用。注釈は上流の自己申告であり、MCP 仕様も信頼しないことを求める | 上流のサーバーを信頼できるものとして登録する仕組みを持つ |
| 取り消しの反映 | Gateway 向けに SSF を送り、受信を任意にする（#219 の分担） | 不採用。読んだ MCP Gateway のどれも受信しない。受けるのが IdMagic の Gateway だけなら、有効期間を短くして同じ遅れを得られる | 主要な MCP Gateway が SSF の受信を備える |
| 取り消しの反映 | イントロスペクションを毎回求める | 不採用。要求ごとの往復を全構成に課し、読んだ MCP Gateway も記載していない | なし |
| 要求ごとの問い合わせ | 独自の評価 API を残す | 不採用。判定はトークンとクレームで足り、別製品の Gateway は使えない | なし |
| 要求ごとの問い合わせ | AuthZEN の Access Evaluation に置き換える（#219 の分担） | 不採用。読んだ MCP Gateway に AuthZEN の PEP として動くものがなく、汎用の判定の入口はトークンの形と役割が重なる | 主要な MCP Gateway が AuthZEN の PEP を備える |
| DPoP | 検証を Gateway の必須の条件にする | 不採用。読んだ MCP Gateway のどれも DPoP の検証を記載していない | 主要な MCP Gateway が DPoP を検証する |
| 回数の上限 | IdMagic が数え、全配置で共有する（最初の分担） | 不採用。規則の一次情報源は Gateway にあり、数えるためだけに要求ごとの往復が要る | 配置をまたいだ総回数の上限が要件になる |
| 回数の上限 | セルフホスト型の複数台で Envoy の Rate Limit サービスを使い共有する | 最初の実装では見送り。gRPC と型定義の依存が増え、任意の秒数の窓には上限の上書きと単位の倍率への対応が要る。台数で割る設定で目的を果たせ、agentgateway の手元の回数もレプリカの間で共有しない | 複数台の間での回数の共有が要件になる |
| 外部サービスのトークン | IdMagic に残す（最初の分担） | 不採用。トークンを使うのは中継する側だけであり、別製品の Gateway からは独自 API で代理実行を頼むことになる | なし |
| マネージド型の置き場所 | IdMagic の API のプロセスで動かす（最初の実装） | 不採用。中継の負荷と停止がログインとトークンの発行へ及び、セルフホスト型と別の実装を保つ必要がある | なし |
| マネージド型の置き場所 | API と同じ公開 URL のまま、前段で Gateway へ振り分ける | 不採用。Gateway の経路が発行者のホストに残り、振り分けの設定が常に要る | なし |
| 承認と交換の照合の根拠 | IdMagic に Gateway の登録を持つ（最初の実装） | 不採用。IdMagic の Gateway だけのための登録になる。照合に要るのは接続先ごとのクライアントと交換先だけである | 一つの接続先を複数のクライアントが別々の交換先で扱う使い方が必要になる |
| 外部サービスのトークン | マネージド型だけに持たせる | 不採用。ドメインの処理は両方で同じであり、閉じたネットワークの中の Gateway からも外部 SaaS を呼べるほうがよい | なし |
| 外部サービスのトークン | アクセストークンを Agent に渡す（Okta、Auth0 の方式） | 不採用。渡した後の呼び出しを統制できず、漏洩の範囲が広がる | なし |
| 割当の保存先 | 専用のテーブルへすぐ移す | 不採用。管理者には見えない違いであり、後から移せる | 関係タプルの汎用の機能を外し、組み込みの型だけが残る |
| AI クライアントの置き場所 | Claude Code などをアプリケーションとして登録する | 不採用（最初の分担を改めた）。AI の台帳が二か所に分かれ、責任者、停止、監査をエージェントと同じに扱えない | なし |
| AI クライアントの置き場所 | エージェントとアプリケーションを作って紐付ける（Okta の方式） | 不採用。使えるユーザーは MCP サーバーの割当で決まり、二つ目の登録が要らない | なし |

### 結果と再検討の条件

リソースサーバー型の Gateway は、JWT の検証とスコープの検査だけで、IdMagic の割当を接続先とツールの単位まで効かせられる。
ログイン連携型の Gateway は、ID トークンのクレームで、割当を Gateway の入口の単位まで効かせられる。
どちらの形でも、IdMagic の独自 API は人の承認を使うときだけ要る。

一方、割当の縮小と停止の反映は、トークンの形ではアクセストークンの有効期間まで、クレームの形では Gateway がログインを評価し直すまで遅れる。
トークンの形ではアクセストークンの有効期間を短くし、クレームの形では Gateway のセッションを短くすることで割当の縮小の反映までの遅れを抑える。
人の承認は IdMagic の Gateway だけが使える。
ツールに必要なスコープを管理者が決める場所は、Gateway の管理画面か設定ファイルになる。
回数の上限は台ごとになる。
配置と台をまたいだ総回数は数えない。
外部サービスのトークンを保管する Gateway は専用の DB と鍵を持ち、その運用、監視、バックアップが IdMagic とは別に要る。
Gateway の管理者は、IdMagic の管理コンソールとは別の画面を使う。
業務データの単位の認可（文書ごとの共有など）は IdMagic で表現せず、業務システムが持つ。

次のときに見直す。

- 同種の製品が、ツールの分類や承認の条件を Gateway に置かず ID 基盤に置くように変わったとき。
- 主要な MCP Gateway が、SSF の受信、AuthZEN の PEP、DPoP の検証、人の承認の連携のいずれかを備えたとき。
- 有効期間の遅れが許されない使い方が主になったとき。
- 配置または台をまたいで回数を共有する上限が要件になったとき。

### 関連する要件

| 要件 | 機能仕様 |
| --- | --- |
| REQ-OAUTH2-143、REQ-OAUTH2-145 | [接続先の登録](../../modules/oauth2/features/admin-access.md) |
| REQ-OAUTH2-062、REQ-OAUTH2-083 | [リソースアクセス](../../modules/oauth2/features/resource-access.md) |
| REQ-OAUTH2-124、REQ-OAUTH2-138 | [トークン](../../modules/oauth2/features/token.md) |
| REQ-APPLICATION-023 | [アプリケーションの管理](../../modules/application/features/catalog.md) |
| REQ-MCPGATEWAY-030、REQ-MCPGATEWAY-034、REQ-MCPGATEWAY-040 | [MCP Gateway の管理](../../modules/mcp-gateway/features/management.md) |
| REQ-OAUTH2-008 | [同意](../../modules/oauth2/features/consent.md) |
| REQ-AUTHORIZATION-004、REQ-AUTHORIZATION-016 | [判定](../../modules/authorization/features/check.md) |
| REQ-AUTHORIZATION-002、REQ-AUTHORIZATION-020 | [関係タプル](../../modules/authorization/features/relation-tuple.md) |
| REQ-MCPGATEWAY-016、REQ-MCPGATEWAY-017 | [MCP Gateway の実行](../../modules/mcp-gateway/features/runtime.md) |
| REQ-SHAREDSIGNALS-012 | [失効エポック](../../modules/sharedsignals/features/revocation.md) |
| REQ-UPSTREAMOAUTH-016 | [代理実行](../../modules/upstream-oauth/features/execution.md) |
| REQ-FRONTEND-010、REQ-FRONTEND-011 | [管理コンソールのリソース操作](../../modules/frontend/features/admin-console.md) |

<a id="adr-arch-009"></a>

## SQL を手で書き、sqlc で型付きの Go コードを生成する

### 背景

PostgreSQL のアダプターは、行ロック、upsert、書き込みを含む CTE、期限の判定を SQL で直接書く。
その SQL の結果と引数を Go の型で受け、書き込むテーブルの所有者と時計の利用を、実行前に SQL の構文木から検査する必要がある。
検査は集約検査の中で並列に動くので、構文解析の起動費用が時間の制限に響く。

### 決定

静的な SQL はモジュールの `db_postgres` に手で書き、sqlc でスキーマファイルから型付きの Go コードを生成する。
生成コードは pgx/v5 を直接使い、実行時にコード生成のライブラリへ依存しない。
所有と時計の検査は、`sqlc parse` が出す PostgreSQL の構文木を読む。

### 検討した代替案

| 案 | 利点 | 欠点 | 採らない理由 |
| --- | --- | --- | --- |
| bob の SQL からのコード生成 | SQL を手で書け、生成した問い合わせにクエリビルダーの修飾を足せる | PostgreSQL の解析が WebAssembly の libpg_query で、起動のたびにコンパイルする。スキーマの読み取りに稼働中の DB か、testcontainers で起動する PostgreSQL が要る。構文木を出力する CLI がない。生成コードが bob の実行器に依存し、v0 系の破壊的変更を受ける | 解析の起動費用が減らず、生成に Docker が要り、所有と時計の検査の入力を別に作る必要がある |
| ORM またはクエリビルダーで SQL を組み立てる | 単純な CRUD を短く書ける | 行ロック、upsert、CTE の SQL が実行時まで確定せず、所有と時計を構文木から静的に検査できない | 書き込み先と時計の利用を、実行前に SQL から判定できない |
| SQL を書き、pgx で直接読み書きする | 生成の工程が要らない | 列と引数の対応を手で保ち、スキーマとの不一致が実行まで見つからない | 型の不一致をコンパイル時に検出できない |

### 結果と再検討の条件

SQL とスキーマの不一致は生成とコンパイルで見つかり、書き込みの所有と時計の利用は構文木から検査できる。
その代わり、条件の数が要求ごとに変わる SQL は sqlc で表せず、`//sql:raw` の例外として扱う。
所有と時計の検査は、sqlc が構文木へ変換しない文（`MERGE` など）を判定できず、診断として失敗させる。

次のいずれかが起きたら見直す。

- sqlc が `sqlc parse` の構文木の出力をやめるか、PostgreSQL の構文の主要な部分を変換しなくなったとき。
- bob などの代替が、純 Go の PostgreSQL 解析、スキーマファイルからの静的な型推論、構文木の出力を備えたとき。
- `//sql:raw` の例外が、静的な SQL の数に比べて無視できないほど増えたとき。

### 関連する要件

[データベース設計：所有と書き込みの境界](../data/database.md#所有と書き込みの境界)、[データベース設計：ポートとアダプター](../data/database.md#ポートとアダプター)。

<a id="adr-arch-010"></a>

## 製品のコードを、製品の名前の最上位のディレクトリに置く

### 背景

このリポジトリは、別々に配布する IdMagic と MCP Gateway を収める。
IdMagic のコードが最上位の `backend/` と `frontend/` にあると、名前だけではどちらの製品のものか分からない。
一方、リポジトリの名前も `idmagic` なので、製品の名前のディレクトリを作ると名前が重なる。

2026-12-26 に、公開リポジトリのディレクトリの一覧を比べた。
coder、headscale、netbird、beats は、`coderd/`、`hscontrol/`、`management/`、`filebeat/` のように、製品か役割の名前のディレクトリの直下に部品を並べる。
authentik は、リポジトリと同じ名前の `authentik/` の直下に部品を並べる。
Infisical は、`backend/` と `frontend/` を最上位に置く。

### 決定

IdMagic のコードを `idmagic/`、MCP Gateway のコードを `mcpgateway/` に置く。
どちらも、モジュール、`cmd/`、画面の `frontend/` を直下に並べ、`backend/` の段を挟まない。
IdMagic の初期データは IdMagic のコードだけが読む形式なので、`idmagic/seed/` に置く。

契約の `spec/`、環境の構成の `infra/`、外部から負荷をかける `load/`、文書の `docs/` は、二つの製品のものを一か所にまとめる。

### 検討した代替案

| 案 | 利点 | 欠点 | 採らない理由 |
| --- | --- | --- | --- |
| `idp/` に置く | import のパスで名前が重ならない | 文書の「IdP」は上流の IdP か SAML の役割を指し、IdMagic の範囲より狭い | ディレクトリのためだけに製品の呼び名が増える |
| `idmagic/backend/` と `idmagic/frontend/` に分ける | 元の名前が残る | すべての Go のパスが一段深くなる | 段を足しても、製品を見分ける役には立たない |
| `apps/` の下に製品を並べる | 製品が増えても最上位が増えない | 一段深くなる | 製品は二つだけである |
| `backend/` と `frontend/` を残す | 移動が要らない | 製品を説明文で読み分ける必要が残る | 名前から製品が分からない |

### 結果と再検討の条件

import のパスは `github.com/ambi/idmagic/idmagic/oauth2` のように、`idmagic` が二度続く。
`idmagic/` には Go のパッケージでない `frontend/` と `seed/` も入るので、Go のコードを選ぶ検査はこの二つを除く。
コンテナイメージの中では `/app/idmagic` が実行ファイルなので、初期データは `/app/seed` に置く。

製品が増えて最上位が見渡せなくなったら、`apps/` の案を見直す。
`spec/` は、別々に配布する二つの契約が混ざらないよう、`spec/idmagic/` と `spec/mcpgateway/` に分ける。
`infra/` に MCP Gateway のものを足すときも、その中で製品を分ける形を決める。

### 関連する要件

[リポジトリ構成](../../development/repository-layout.md#ディレクトリ)

<a id="adr-arch-011"></a>

## メモリの永続化アダプターを廃止し、PostgreSQL に統一する

### 背景

この判断の前は、永続化のポートに、本番環境で使う PostgreSQL の実装と、開発とテストだけで使うメモリの実装があった。
ポートを変えるたびに両方の実装と共有契約を直し、トランザクションの巻き戻しや一意性の判定をメモリ側で再現していた。

メモリの実装は、本番環境の SQL の誤りを隠す。
テナント一覧の SQL は PostgreSQL で必ず失敗したが、画面シナリオはメモリの実装で動くので成功し続けた。
同じ理由で、PostgreSQL の構成だけ `refresh_token` のグラントを常に拒否する欠陥も、約 5 か月残った。

2026-12-28 に、グループ管理のテスト 201 件を PostgreSQL へ移して測った（macOS、8 論理 CPU、起動済みの共有サーバー）。
本番のコードを変えずに、すべてのテストが成功した。

| 対象 | メモリ | PostgreSQL |
| --- | --- | --- |
| ユースケースのテスト | 0.3 秒 | 3.6 秒 |
| 同じテストで、1 万件のデータを一括で入れるように直したもの | — | 1.1 秒 |
| HTTP のテスト | 0.03 秒 | 0.35 秒 |
| 画面シナリオ 54 件 | 24 秒 | 約 23 秒（上の誤りで待ち続けた 2 件の時間を除く） |

### 決定

メモリの永続化アダプターと、保存先を選ぶ起動時の設定を廃止し、テスト、画面シナリオ、E2E、開発環境を PostgreSQL に統一する。

並行させないテストは、終わるたびに全テーブルの行を `DELETE` で消し、次のテストを空のデータベースから始める。
メモリの実装を使っていたテストは空の保存先を前提にしているので、書き換えが少なくて済む。
並行させるテストは、テストごとに新しいテナントと UUID を作ってデータを分ける。
PostgreSQL のアダプターのテストが、すでにこの方法を使っている。
どちらの方法も、自分でトランザクションを確定する本番のコードで成り立つ。

保存先を持たないポートを置き換えるテストダブルは、廃止の対象に含めない。

### 検討した代替案

| 案 | 利点 | 欠点 | 採らない理由 |
| --- | --- | --- | --- |
| 二つの実装を保つ | DB を起動できない環境でもテストが動き、最も速い | ポートの変更のたびに二つを直す。SQL の誤りを隠す | 節約できる時間より、見逃す欠陥と保守の負担が大きい |
| 画面シナリオと開発環境だけを移す | 小さな変更で SQL の誤りを見つけられる | 二つの実装を保つ負担が残る | 最初の段階としては採るが、そこで終えない |
| PGlite（WebAssembly の PostgreSQL）を使う | サーバーのプロセスが要らず、サンドボックスでも動く可能性がある | 接続が一つで、並行するトランザクションを検査できない。公式の実装は JavaScript 向けである | バージョン 0.6.4 をソケット経由で測ると、`INSERT` の往復が 66 µs から 125 µs に延び、並行する `INSERT` は失敗した |
| SQLite などの別の DB に替える | サーバーを起動しなくてよい | SQL、制約、ロックの意味が PostgreSQL と違う | 二つの実装の差が残る |
| PostgreSQL のデータを RAM ディスクに置く | 設定だけで済む | 環境ごとに RAM ディスクの用意が要る | 共有サーバーは `fsync` を切っており、一括投入に直す前のテストで 3.6 秒が 3.5 秒になるだけだった |

テストの分離では、次の方法も同じテストで比べた。

| 方法 | 201 件の合計 | 採らない理由 |
| --- | --- | --- |
| テストごとにデータベースを複製する | 32 秒 | 1 件に 0.1 秒以上かかる |
| テストごとに全テーブルを `TRUNCATE` する | 21 秒 | 空のテーブルにも時間がかかる。`DELETE` なら同じ条件で 3.6 秒で済む |
| トランザクションを巻き戻す | 失敗 | 一つの接続を共有するので、同時の問い合わせが `conn busy` で失敗する。制約違反の後は、残りの SQL もすべて失敗する |

### 結果と再検討の条件

SQL の誤りを、ユースケース、HTTP、画面のテストで見つけられる。
その代わり、DB を起動できない環境で動かせないテストのパッケージが約 90 個増え、Go のテスト全体は 4 並列で 8〜10 秒ほど延びる見込みである。
この見込みは、グループ管理の 1 件あたりの時間を約 1,900 件のテストに当てはめたもので、大量のデータを用意するテストの増加分を含まない。
外部キーの親の行を用意し、テストの ID を UUID にする手間もかかる。

移行を終えた 2026-12-29 に、同じ条件（8 論理 CPU、4 並列、テスト結果のキャッシュなし）で Go のテスト全体を測った。
移行前は 72 秒、移行後は約 110 秒で、延びは約 37 秒だった。
テストごとにデータベースを複製していた状態では約 200 秒だったので、共有のデータベースが空いていれば使い回すように直した。
延びは下の再検討の条件を超えるが、移行で本番の構成だけの不具合が多く見つかったので、この延びは受け入れる。

次のいずれかが起きたら見直す。

- Go のテスト全体が、4 並列、テスト結果のキャッシュなしで、移行を終えた時点の約 110 秒から 20 秒を超えて延びたとき。
- DB を起動できない環境でテストを実行する必要が生じたとき。

### 関連する要件

[テスト用 PostgreSQL の共有](../../development/testing-postgresql.md#テスト用-postgresql-の共有)、[PostgreSQL アダプターの契約](../../development/testing-postgresql.md#postgresql-アダプターの契約)。
