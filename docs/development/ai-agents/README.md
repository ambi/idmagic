# AI エージェントの ID 管理、認証、認可ガイド

この文書は、IdMagic の AI エージェント向け機能の全体像と、使い方ごとの設定、実行、確認、停止の手順を案内する。
初めて試す場合は[社内文書アシスタントのデモ](demo.md)を動かし、自分の Agent や接続先を使う場合は下の[使い方](#使い方)から進む。
詳細ページもこのガイドの一部であり、手順に必要な前提と期待結果を各ページに記載する。

## 文書の関係

このガイドは、入口のこの文書、二つのデモ、五つの詳細ページからなる。
それぞれのデモは単独で動く。
詳細ページは、前のページで作った Agent、認証用クライアント、接続先、委任を使って次の設定へ進む。

```mermaid
flowchart LR
  G[入口<br>README.md] --> D[デモ<br>demo.md]
  G --> R[ファイルストレージのライブデモ<br>live-demo.md]
  G --> I[ID と認証<br>identity.md]
  I --> L[委任とトークン<br>delegation.md]
  I --> C[MCP と外部サービスの接続<br>connections.md]
  L --> C
  C --> A[認可と人の承認<br>authorization.md]
  L --> A
  A --> O[停止、棚卸し、監査<br>operations.md]
  D -.設定を詳しく.-> A
  D -.-> C
  D -.-> O
```

実線の矢印は、矢印の先のページが元のページで作るものを前提にすることを示す。
点線の矢印は、デモで見た設定を詳しく調べるときの行き先である。
利用者の権限を使わない自律実行だけなら、委任とトークンのページを飛ばしてよい。

| ページ | 前提にするもの | 作るもの、確かめること | 次に読む |
| --- | --- | --- | --- |
| [社内文書アシスタントのデモ](demo.md) | [ローカル開発の環境](../local-development.md#環境の準備) | 接続先、公開ツール、Agent、操作と対象の割当を作り、ツールの一覧の絞り込み、許可と拒否、一回の削除の承認、停止、記録を確かめる | [認可と人の承認](authorization.md)、[接続](connections.md)、[運用](operations.md) |
| [ファイルストレージのライブデモ](live-demo.md) | ローカル開発の環境と AI エージェントの CLI | 自然文でファイルの取得を頼み、端末と管理画面で許可、拒否、割当の取消を確かめる | [認可と人の承認](authorization.md)、[接続](connections.md) |
| [Agent の ID と認証](identity.md) | ローカル開発の環境 | Agent、認証用クライアント、ワークロードの信頼設定、Agent 自身のトークン | [委任](delegation.md)、[接続](connections.md) |
| [利用者からの委任とトークン](delegation.md) | ID と認証の Agent と認証用クライアント | 本人の委任、代理実行のトークン、複数 Agent の `act`、ID-JAG、トークンの更新 | [接続](connections.md)、[認可と人の承認](authorization.md) |
| [MCP と外部サービスの接続](connections.md) | Agent と認証用クライアント。本人の外部接続を使うなら委任 | MCP サーバー、Gateway、公開ツール、UpstreamOAuth のコネクタと本人の接続、Envoy と業務 API の PEP | [認可と人の承認](authorization.md) |
| [操作の認可と人の承認](authorization.md) | Agent と接続先。利用者の権限を使うなら委任 | 操作と対象の割当、条件と回数、発行ガードレール、権限の影響、人の承認 | [運用](operations.md) |
| [Agent の停止、棚卸し、監査](operations.md) | 上のページで作った Agent、委任、接続 | 停止と復旧、所有者と資格情報の交換、棚卸し、外部観測の照合、監査 | なし |

## 使い方

自分の Agent や接続先を設定するときは、四つの使い方から一つを選んで進む。
「最初の画面」の列は、管理コンソールのメニューの領域と項目を示す。
IdMagic は主体、割当、トークンの発行、委任、承認、停止、監査を持ち、ツールごとの規則は MCP Gateway が持つ（[ADR-ARCH-008](../../design/architecture/decisions.md#adr-arch-008)）。

| 使い方 | 内容 | IdMagic の役割 | 最初の画面 | 進むページ |
| --- | --- | --- | --- | --- |
| 社員が使うエージェント | 社員の手元のエージェント（Claude Code、ChatGPT、Cursor など）から、社内の MCP サーバーと API を本人の権限で使う | 接続先の認可サーバー | 管理コンソールの「エージェント」と「MCP サーバー」 | [ファイルストレージのライブデモ](live-demo.md)、[MCP と外部サービスの接続](connections.md)、[接続先への段階の割り当て](authorization.md#mcp-の接続先への段階の割り当て) |
| アプリ間の ID 連携 | 会社が許可したアプリにだけ、業務アプリへのアクセスを ID-JAG で許す | IdP、および社内アプリの認可サーバー | 「アプリケーション」の「Cross App Access」 | [アプリをまたぐアクセス](delegation.md#アプリをまたぐアクセス) |
| 自律エージェント | 夜間の集計やバッチのような人のいない自律ジョブを、Agent 自身の ID で動かす。CI、コンテナー、SPIFFE の ID を Agent の ID に結び付けられる | Agent の ID 管理と認証 | 「ディレクトリ」の「エージェント」の登録 | [社内文書アシスタントのデモ](demo.md)、[自律エージェントの公開鍵認証](identity.md#自律エージェントの公開鍵認証)、[ワークロードによる認証](identity.md#ワークロードによる認証)、[操作の認可](authorization.md) |
| 外部 SaaS の代理実行 | サーバー側のエージェントが、本人の外部 SaaS の接続を代わりに使う。外部のトークンは Agent に渡さない | 外部サービスの資格情報の保管 | ゲートウェイ コンソールの「MCP サーバー」 | [利用者の代理実行](delegation.md#利用者の代理実行)、[外部サービスとの OAuth 連携](connections.md#外部サービスとの-oauth-連携) |

### 共通の運用

承認、棚卸し、停止、監査は、どの使い方でも同じ手順で行う。
管理画面では、同意と委任は「ガバナンス」の「同意と委任」、棚卸しと停止は「ディレクトリ」の「エージェント」、監査は「運用と設定」の「監査イベント」で行う。

| やりたいこと | 進むページ |
| --- | --- |
| 人が承認したときだけトークンを発行する | [発行前の人の承認](authorization.md#発行前の人の承認) |
| 削除や高額操作を、指定した引数で一回だけ承認する | [一回の操作の承認](authorization.md#一回の操作の承認) |
| 本人の同意と Agent への委任を確かめ、取り消す | [利用者からの委任](delegation.md#利用者の代理実行)、[停止、棚卸し、監査](operations.md) |
| 誰の Agent が動いているか調べ、権限を取り消す | [停止、棚卸し、監査](operations.md) |

### 主な導線から外した機能

次の機能はプロトコルとして残すが、四つの使い方の導線では扱わない。
必要なときだけ詳細ページを読む。

| やりたいこと | 実行する主体と認証 | 進むページ |
| --- | --- | --- |
| 別の Agent に仕事を引き継ぐ | 元の利用者と `act` の連鎖 | [複数エージェントの委任](delegation.md#複数エージェントの委任) |
| ブラウザーを開けない端末や CLI から本人の認可を得る | 別端末の利用者、Device Authorization Grant | [端末からの利用者の認可](delegation.md#端末からの利用者の認可) |
| 既存の Envoy や業務 API に判定を組み込む | Gateway のクライアントと実行する主体を分離 | [Envoy と業務 API](connections.md#envoy-と業務-api) |

## 機能の全体像

IdMagic は、Agent の ID、認証に使うクライアント、利用者の委任、接続先の操作を別々に管理する。
Agent を登録しただけではツールの実行権限は付かない。
トークンを取得できることと、そのトークンで業務操作が許されることも別の判定である。

```mermaid
flowchart LR
  U[利用者] -->|本人の委任・承認| I[IdMagic]
  A[Agent / ワークロード] -->|認証・トークン要求| I
  A -->|対象に束縛したトークン| G[MCP Gateway / 業務 API]
  G -->|操作ごとの現在の権限を照会| I
  G -->|許可された操作| R[MCP / 外部サービス]
  I --> O[棚卸し・監査イベント]
```

| 分野 | 利用できる機能 | 手順 |
| --- | --- | --- |
| ID 管理 | 所有者、種別、複数の認証用クライアントの紐付け、所有者の変更、無効化、有効化、緊急停止、削除 | [ID と認証](identity.md)、[運用](operations.md) |
| 認証 | `private_key_jwt`、`tls_client_auth`、`spiffe_jwt`、`federated_jwt`、外部ワークロード証明の Token Exchange | [ID と認証](identity.md) |
| トークンの保護 | リソース指定、スコープと RAR の上限、DPoP または mTLS による送信者の束縛、refresh token のローテーション | [委任とトークン](delegation.md) |
| 委任 | 本人が許可する Agent、スコープ、有効期限、取消、複数 Agent の `act`、ID-JAG | [委任とトークン](delegation.md) |
| 発行の制限 | テナントのデフォルトと Agent 個別のガードレール、発行頻度、期限、リソース、明細の種類、委任の深さ、トークン有効期間、承認 | [認可と人の承認](authorization.md) |
| 実行の認可 | Gateway の規則のツールと変更度、段階のスコープ、接続先への段階の割当、ReBAC、CEL 条件、回数制限、操作一回の承認 | [認可と人の承認](authorization.md) |
| 権限の説明 | スコープ、段階のスコープ、RAR の種類、Gateway が申告したツールの変更度と個人情報の有無を、同意、委任、承認の前に表示 | [認可と人の承認](authorization.md#権限の影響の説明) |
| 接続 | MCP のツール発見と変更度の提案、段階のスコープと割当による `tools/list` の絞り込み、配置方法ごとの接続 URL と対応条件の案内、マネージド型 Gateway、上流への Token Exchange、UpstreamOAuth、Envoy、独自 PEP | [接続](connections.md) |
| 運用 | 所有者が停止した Agent の停止、既発行トークンのオンライン失効、棚卸し、外部観測の照合と確認、権限資料、Agent の詳細から辿るアクセス判定の記録、監査 | [停止、棚卸し、監査](operations.md) |

## 識別子と役割

値をコピーするときは、その値を作った画面と使う場所を確認する。
とくに Agent ID と OAuth クライアント ID は交換できない。

| 名前 | 意味と入手先 | 使う場所 |
| --- | --- | --- |
| issuer / realm URL | 認可サーバーの識別子。ローカルでは `http://localhost:5173/realms/default`。公開メタデータの `issuer` で確認する | メタデータ取得、鍵とトークンの検証、信頼設定 |
| Agent ID | 「エージェント」の登録結果 | 資格情報の紐付け、操作の割当、本人の委任、停止、監査 |
| 認証用クライアント ID | Agent に紐付けた OAuth クライアントの ID | Agent がトークンを要求するときの `client_id` |
| Gateway のクライアント ID | ゲートウェイ コンソールの「自分で運用するゲートウェイ」の登録時に作成する資格情報 | Gateway や業務 API が IdMagic に認可を照会するときの認証 |
| リソース URI | MCP サーバーなどに登録した保護対象の URI | トークン要求の `resource` と対象の照合。末尾の `/` も含めて一致させる |
| ツール名 | MCP の `tools/call` で使う名前 | Gateway の規則、承認の明細、アクセス判定の記録 |
| 対象 ID | 文書システムなどが決める `handbook` のような識別子 | ツール引数、対象ごとのアクセス権、承認明細 |
| 所有者 | Agent の管理責任を持つ利用者 | ライフサイクル、棚卸し、ガードレールの承認。所有者であるだけでは本人の代理実行の委任にならない |
| 委任する本人 | 自分の権限を Agent に使わせる利用者 | 「接続済みアプリ」での委任、UpstreamOAuth の接続。所有者と同じ人物である必要はない |

Agent の種別 `autonomous`（自律）と `supervised`（監督下）は、通常のトークン発行を許すか、人の承認を必須にするかの区別である。
トークンの `delegation_mode` は、`direct`、`autonomous`、`on_behalf_of` のいずれかを主体と委任の連鎖から導く。
この二つを同じ設定として扱わない。

## 最初の実行

[ローカル開発の環境の準備](../local-development.md#環境の準備)を済ませ、リポジトリのルートで用途に合うコマンドを一つ選ぶ。

| 目的 | コマンド | 実行後 |
| --- | --- | --- |
| 画面で統制を試す | `mise run demo-agent` | <http://localhost:5180/> と <http://localhost:5173/realms/default/admin> を開く |
| 実クライアントから統制を試す | `mise run demo-live-agent` | 表示された一時ディレクトリと管理画面を開く |
| 自分で認証や委任を設定する | `mise run dev-memory` | 管理画面とアカウント画面を使い、以下の詳細ページの手順を進める |
| 実在の MCP SDK クライアントで検証する | `mise run test-mcp-client-walkthrough` | TLS の前段、IdMagic、Gateway、SDK クライアントを自動起動し、許可、拒否、取消を検証して終了する |

ローカルの管理者は `alice`、パスワードは `demo-password-1234` である。
これらのローカル環境のデータは使い捨てであり、再起動後に同じ ID や鍵を使い回さない。
`demo-agent` と `dev-memory` は同じポートを使うため、同時に起動しない。
SDK の自動検証は[実在の MCP クライアントの手順](../../../examples/mcp-client-walkthrough/README.md)が構成と検証範囲を示す。
外部 IdP、外部 SaaS、実際の SPIFFE 基盤までこのコマンドで構築するわけではない。

このガイドの `/api/...`、`/token`、`/resource-access/...` は realm 内のパスであり、呼び出す際は issuer の後ろに継ぐ。
たとえばローカルの Agent 登録 API は `http://localhost:5173/realms/default/api/admin/v1/agents` になる。
`<...>` は登録結果などで置き換える値であり、そのまま送信しない。
フォームの表は `application/x-www-form-urlencoded`、JSON の要求例は `application/json` で送る。

管理画面の手順には有効なテナント管理者のセッションが必要である。
管理 API を API アクセストークンで使う場合は、Agent に `agents:read` / `agents:write`、クライアントに `oauth-clients:read` / `oauth-clients:write`、接続先に `mcp-resource-servers:read` / `mcp-resource-servers:write` など、その操作用のスコープを付ける。
本人の委任や外部接続の作成、操作と対象の関係の書き込みには本人または管理者のブラウザー操作が必要であり、管理用 API トークンだけで一括して代行できるとは限らない。

## 設定から停止までの流れ

1. 接続先のリソース URI、公開する操作、必要なスコープを登録する。
2. 所有者と種別を決めて Agent を登録し、公開鍵などの認証方式を持つクライアントを紐付ける。
3. Agent に操作と対象を割り当て、必要なら条件、回数制限、発行ガードレールを追加する。
4. 本人の代理実行なら、本人が Agent に委任し、外部サービスを使うなら本人の OAuth 接続も作る。
5. フローに応じたトークンを取得し、Gateway または業務 API から毎回認可を照会して操作する。
6. 許可だけでなく、未割当の操作、範囲外の対象、期限切れ、委任取消、Agent の停止で拒否されることを確かめる。
7. 監査イベントで発行、委任、操作判定、停止を追い、不要になった委任、接続、Agent を停止する。

発行ガードレールの変更は次の発行に、操作割当や実行条件の変更は次のオンライン評価に効く。
停止と復旧の効果は[運用の変更と反映時点](operations.md#変更と反映時点)を参照する。
Gateway を迂回して上流を直接呼べる構成では、この流れによる制御を保証できないため、上流への到達経路や受け入れる送信者を接続時に制限する。

## 参照した公式ドキュメント

次の公式資料を、機能の分類、手順の導線、デモの筋書きの参考にした。
このガイドのコマンドと期待結果は IdMagic の実装と仕様に基づく。
以下は公式資料の本文から読んだ扱いであり、製品間の機能の同等性や設定作業数を実測した比較ではない。

| 公式資料と確認日 | 資料が示す扱い | このガイドとデモへの取り入れ |
| --- | --- | --- |
| [Cloudflare MCP server portals](https://developers.cloudflare.com/cloudflare-one/access-controls/ai-controls/mcp-portals/)（2026-11-30） | 複数の MCP サーバーを一つのポータルに集め、ツールは接続時に取得して新しいものをデフォルトで有効にする。利用者はポータルのホームページで接続 URL を得る | IdMagic は Gateway の規則にないツールを実行させず、段階のスコープと割当が覆わないツールを `tools/list` から除く。デモの第 3 節で見せる |
| [Okta Agent Gateway](https://help.okta.com/OIE/en-us/content/topics/ai-agents/agent-gateway.htm)、[View Agent Gateway activity](https://help.okta.com/OIE/en-us/content/topics/ai-agents/agent-gateway-activity.htm)（2026-11-30） | ゲートウェイの画面に 30 日分のツール呼び出しを並べる。接続はクライアントの設定にゲートウェイの URL を足す | Agent の詳細からアクセス判定の記録へ移る導線と、接続先の詳細の接続 URL の案内 |
| [PingOne: Managing AI agents](https://docs.pingidentity.com/pingone/ai_agents/p1_managing_ai_agents.html)（2026-11-30） | Agent を OAuth クライアントとして登録し、CIBA を含むグラントと認証方式を選ぶ | Agent の登録、認証方式、利用するリソースとスコープを分けて示す |
| [Microsoft Entra Agent ID: Key concepts](https://learn.microsoft.com/en-us/entra/agent-id/key-concepts)（2026-11-30） | 利用者の代理で動く対話型 Agent と、自分の ID で動く自律型 Agent を区別し、所有者とスポンサーの役割を分ける | 自律型の Agent は承認者がクライアントの前にいないので、デモの承認は所有者への CIBA で行う |

読んだ資料のいずれも、操作ごとに人の承認を得る手順は示していなかった。

## 仕様と検証の入口

このガイドは現行機能を動かす手引きであり、契約の詳細は次の仕様が定める。
各詳細ページに、設定に対応する確認方法も記載する。

| 対象 | 仕様 |
| --- | --- |
| Agent と所有者 | [Agent](../../modules/identity-management/features/agent.md) |
| 認証、委任、DPoP、ID-JAG | [トークン](../../modules/oauth2/features/token.md) |
| 実行時の認可と操作承認 | [リソースアクセス](../../modules/oauth2/features/resource-access.md) |
| MCP の配置と上流の認証 | [マネージド MCP](../../modules/oauth2/features/hosted-mcp.md)、[Gateway 実行環境](../../modules/mcp-gateway/features/runtime.md) |
| ワークロードの信頼 | [信頼設定](../../modules/workloadidentity/features/trust-configuration.md)、[証明の交換](../../modules/workloadidentity/features/attestation-exchange.md) |
| 外部 OAuth の資格情報 | [UpstreamOAuth](../../modules/upstream-oauth/README.md) |
