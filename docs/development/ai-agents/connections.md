# MCP と外部サービスの接続

この文書は、Agent から MCP や業務 API へ接続する構成の選び方、ツール発見、上流の資格情報、外部 OAuth 連携を説明する。
[ID と認証](identity.md)、[本人の委任](delegation.md)、[認可と人の承認](authorization.md)と組み合わせて使う。
[ガイドの入口](README.md)に使い方の一覧がある。

## 配置の選択

| 構成 | 向く接続先 | 配置するもの | 上流の資格情報 |
| --- | --- | --- | --- |
| Gateway を使わない | IdMagic のアクセストークンを直接検証する MCP | MCP サーバー | 接続先を宛先とするトークン |
| セルフホスト型 Gateway | 閉域やローカルの MCP、自分で運用する MCP | `idmagic-mcp-gateway` と HTTPS の公開口 | デフォルトでは呼び出し元の資格情報を除去。必要なら下流 Token Exchange |
| マネージド型、`token_exchange` | IdMagic のトークンと DPoP を検証できる公開 MCP | IdMagic の API プロセス内で動作 | Gateway 専用鍵に束縛した上流用トークン |
| マネージド型、`upstream_oauth` | 外部 OAuth で本人が接続する公開 MCP | IdMagic 内の Gateway と UpstreamOAuth コネクタ | 本人が接続した外部サービスのトークン |
| Envoy `ext_authz` | Envoy の前段がある既存 MCP | Envoy と判定用 Gateway | 設定例は呼び出し元の資格情報を除去 |
| 独自 PEP | MCP 以外の業務 API | 操作直前の評価を組み込んだアプリ | 業務側の設計に従う |

「マネージド型」は Gateway を別途配置しない意味であり、IdMagic を自社運用する場合も選べる。
上流は公開アドレスの HTTPS が前提で、localhost やプライベート IP の MCP はセルフホスト型を選ぶ。
マネージド型の公開 URL と配置方法は作成後に変えられないため、変更時は新しい登録へ移行する。

## Gateway を使わない接続

1. 管理画面の「MCP リソースサーバー」で、MCP サーバーの公開 URL をリソース URI として登録する。
2. MCP サーバーが検査するスコープを登録し、接続先の画面で AI アプリと主体の利用を許可する。
3. MCP サーバーは IdMagic の issuer、署名、有効期限、接続先と一致する `aud`、操作に必要なスコープを検証する。
4. AI アプリは公開 URL を接続先と認可の `resource` に指定して取得したトークンを使う。

## アクセストークンの有効期間

管理画面の接続先の登録・編集で、アクセストークンの有効期間を 60〜600 秒の範囲で設定する。デフォルトは 600 秒である。
JWT を署名と有効期限で検証する接続先では、この期間が割当の縮小と Agent や所有者の停止の反映にかかる遅れの上限になる。時刻のずれを許容する検証器では、その許容時間も加わる。
短い期間に設定すると、MCP クライアントはより頻繁にトークンを更新する。設定を変更すると、次に発行または更新するトークンから新しい期間が適用される。

## セルフホスト型 Gateway

### 接続先の登録と配置

1. 「MCP Gateway」でセルフホスト型の Gateway を登録する。
2. 上流ごとに公開パスと接続先を追加し、Agent に公開する HTTPS のリソース URI を指定する。登録結果の評価用クライアント ID とシークレットは Gateway 側に配置する。
3. Gateway の設定を作り、前段の TLS、Agent からの経路、上流への到達経路を構成する。
4. Gateway の設定の `rules.tools` に、上流のツール名と変更度（`impact`）を書いて起動する。
5. 接続先の画面で、Agent と、本人かその所属する Group に段階を割り当てる。
6. Agent の接続先とトークン要求の `resource` を、Gateway の公開 URL にする。

登録の後に MCP クライアントへ配る値は、「アプリケーション」の「MCP リソースサーバー」の一覧で接続先を選んだ詳細の「接続の準備と配布」に出る。
接続 URL は登録のリソース URI であり、`tools/list` を割当で絞ることと URL の elicitation で人の承認へ導くことは `mode: proxy` でだけ働く。
評価用クライアントの資格情報は Gateway だけに置き、MCP クライアントへ配らない。
MCP クライアントにスコープを設定する必要はない。
`scope` を省いて接続先の `resource` を送ると、IdMagic は段階のスコープ（`mcp.read`、`mcp.write`、`mcp.destructive`）を主体の現在の割当に絞って発行する。
段階を広げた後は、次に発行するトークンから新しい段階のスコープが載る。
Gateway が `insufficient_scope` で拒否したら、MCP クライアントはトークンを取り直す。
ネイティブの MCP クライアントの `redirect_uri` は、`http://localhost/callback` のようにポートを付けずに登録する。

以下は配置先で使う設定例で、各値を自分の登録結果と URL に置き換える。
`client_secret_file` はシークレットだけを格納したファイルへのパスである。

```yaml
mode: proxy
listen: 127.0.0.1:8090
upstreams:
  - resource: https://mcp.example.com/mcp/documents
    upstream: http://127.0.0.1:3001/
    rules:
      tools:
        read_document:
          impact: none
        update_document:
          impact: reversible
          deny_when: 'arguments.document_id == "handbook"'
        delete_document:
          impact: irreversible
  - resource: https://mcp.example.com/mcp/calendar
    upstream: http://127.0.0.1:3002/
    rules:
      tools:
        read_events:
          impact: none
idmagic:
  realm_url: https://id.example.com/realms/default
  client_id: "<評価用クライアント ID>"
  client_secret_file: /etc/idmagic-mcp-gateway/client-secret
```

Gateway の実行ファイルは `idmagic-mcp-gateway --config <設定ファイル>` で起動する。
この設定で公開口を作るには、別途 HTTPS の前段が必要である。
`realm_url` と `resource` は HTTPS が必須のため、ローカルの HTTP の issuer をそのまま指定しない。
リポジトリ内で接続までまとめて再現する場合は、TLS の準備も含む `mise run test-mcp-client-walkthrough` を使う。

ツールと変更度は Gateway の規則にだけ書き、IdMagic には登録しない。
変更度は、ツールを含む段階と、呼び出しに要る段階のスコープを決める。
`none` は `mcp.read`、`reversible` は `mcp.write`、`irreversible` と変更度のないツールは `mcp.destructive` を要る。
規則にないツールは転送しない。
既存の YAML を更新するときは `catalog` を削除し、ツールごとに `impact` を書く。
転送には、規則にあるツール、トークンの段階のスコープ、接続先の利用割当が要る。
上流は Gateway からだけ到達できるようにし、Agent が上流へ直接接続して認可を迂回できないことを確認する。

### ツールの発見と規則への記入

| 方法 | 前提 | 動作と管理者の作業 |
| --- | --- | --- |
| IdMagic から直接取得 | 公開 HTTPS の MCP と、対応する Protected Resource Metadata。マネージド型では `token_exchange` の上流 | 管理画面で「MCP サーバーから取得」を実行し、取得したツールと、注釈から提案した変更度を確かめる。セルフホスト型では Gateway の設定の `rules.tools` に書き、マネージド型では「規則に加える」で Gateway の規則へ入れて保存する |
| 管理者が記入 | 自動取得できないサーバー、閉域の上流 | Gateway の規則にツール名と変更度を書く。マネージド型では編集画面でツール名を入れて加える |

直接取得は、対象のメタデータが登録した resource と IdMagic の issuer を信頼すると宣言していることを確かめてから、一覧取得専用のトークンを送る。
任意の URL に Agent の資格情報を送って探索する方式ではない。
取得したツールは保存せず、登録、規則、割当を自動で変更しない。
変更度の提案は MCP サーバーの注釈（`readOnlyHint`、`destructiveHint`）から求めた自己申告なので、管理者が確かめてから規則に書く。
直接取得は管理者が実行する操作であり、定期的な自動発見ではない。

## マネージド型 Gateway の別々の URL

### 上流が IdMagic のトークンを受け入れる構成

1. 上流の MCP を、同じテナントの有効なリソースサーバーとして登録する。
2. Gateway の評価用クライアントで Token Exchange のグラントを有効にする。
3. 「MCP Gateway」でマネージド型の Gateway を登録し、上流ごとに公開パス、接続先、上流の HTTPS URL と認証方式 `token_exchange` を指定する。交換先はその上流の URL である。
4. 上流ごとの公開 URL と Gateway 専用の公開 JWK を控える。
5. 上流は上流宛てのトークンに加え、その公開鍵の JKT に束縛した DPoP Proof だけを受け入れるように設定する。
6. 編集画面の Gateway の規則にツールと変更度を書き、接続先の画面で Agent に段階を割り当て、公開 URL を `resource` として取得したトークンで接続する。

公開 URL は `<issuer>/mcp/{path}` であり、接続先のリソース URI と一致させる。
一つの Gateway に複数の上流を追加すると、公開パスごとに中継する。
Gateway は毎回操作を評価し、許可された要求だけに、一回限りの交換許可で取得した短命な上流用 DPoP トークンを注入する。
元のトークン、Cookie、任意の認証ヘッダーを上流へそのまま流さない。

公開 URL と上流で audience を分けるだけでは、Agent が直接上流用のトークンを取得したときの迂回を防げない。
上流が専用鍵の JKT まで検査することを接続試験に含める。
操作承認を求める操作には交換許可を発行しないため、承認済み操作をこの交換で引き継ぐ構成にしない。

### セルフホスト型で上流へ別のトークンを渡す構成

上流が IdMagic の別の宛先のトークンを求める場合は、管理画面だけで設定できる。

1. セルフホスト型 Gateway の上流の設定に、下流の宛先の `resource` とスコープを入力する。
2. Gateway の設定の対応する `upstreams` の項目に、同じ値の `downstream.resource` と `downstream.dpop_key_file` を書く。
3. 上流は、宛先の `resource` を `aud` に持ち、Gateway の鍵の JKT に束縛したトークンだけを受け入れるように設定する。

上流を別の接続先として登録する必要はない。
評価用クライアントの Token Exchange のグラントと宛先のスコープは、交換許可を伴う宛先への交換に限って IdMagic が導く。
交換したトークンは宛先のスコープを持ち、`offline_access` と更新トークンを持たない。
Gateway が報告した `downstream.resource` と登録の宛先が異なると、編集画面が警告を示す。

### 外部 OAuth を使うマネージド MCP

先に次節のコネクタと本人の接続を用意する。
マネージド型の登録で認証方式 `upstream_oauth`、上流の HTTPS URL、コネクタ ID を指定し、上流への `POST` とその URL を許すコネクタ規則を設定する。
AI アプリには Gateway 宛てのトークンを発行し、利用者に MCP の操作を割り当てる。

Gateway は現在の操作割当と条件を検査し、UpstreamOAuth は本人の接続、コネクタ規則とスコープを検査する。
Agent 自身の M2M トークンを、本人の接続を選ぶ代わりには使えない。
別の利用者の接続が混ざらないことと、委任または接続の取消後に転送されないことを確かめる。

## マネージド型 Gateway の集約

1. 一つの Gateway に中継する上流を登録し、それぞれの接続先に必要な割当を設定する。
2. Gateway の詳細で「集約を追加」を選び、集約の公開パスと接続先を指定する。
3. 集約に載せる上流とツールを選び、集約の接続先にも段階を割り当てる。
4. AI アプリには集約の公開 URL と、その URL を `resource` に指定する手順を配る。

集約のツール名は上流の公開パスと元のツール名を `_` でつないだ名前になる。
一覧には、現在の割当とスコープで利用できるツールが載る。
一つの上流から一覧を取得できなくなっても、ほかの上流のツールを利用できる。
呼び出しでは集約と上流の両方の割当を評価し、上流ごとの認証で取得した資格情報を使う。
利用者は集約に含まれる接続先を確認して集約の URL に同意する。

## 外部サービスとの OAuth 連携

### セルフホスト型の配置

セルフホスト型で上流 OAuth を使う場合は、Gateway 専用の PostgreSQL に `backend/upstreamoauth/selfhost/schema.sql` を適用する。
二台以上の Gateway は同じ DB と暗号化の鍵、コネクタの設定を使う。
IdMagic に認可コードフローを使う機密クライアントを登録し、ID Token の署名方式を RS256、クライアント認証を `client_secret_basic` とする。
リダイレクト先は Gateway の公開 HTTPS URL に `/connections/login/callback` を継いだ URL とする。
外部サービスの OAuth クライアントには `/connections/{connector_id}/callback` を登録する。

```yaml
upstream_oauth:
  public_url: https://gateway.example.com
  database_url_file: /run/secrets/gateway-database-url
  keyset_file: /run/secrets/gateway-keyset.json
  login_client_id: gateway-login
  login_client_secret_file: /run/secrets/gateway-login-secret
  connectors:
    - id: "33333333-3333-4333-8333-333333333333"
      name: External MCP
      authorization_endpoint: https://login.example.com/authorize
      token_endpoint: https://login.example.com/token
      client_id: gateway
      client_secret_file: /run/secrets/external-client-secret
      allowed_scopes: [read]
      rules:
        - id: mcp
          method: POST
          origin: https://api.example.com
          path_prefix: /mcp
          required_scopes: [read]
upstreams:
  - resource: https://gateway.example.com/mcp
    upstream: https://api.example.com/mcp
    connector_id: "33333333-3333-4333-8333-333333333333"
    rules:
      tools:
        read_document: {impact: none}
```

鍵セットは `mise run generate-data-master-keyset` で生成できる。
OpenBao Transit を使う場合は `keyset_file` の代わりに `openbao` の `address`、`token_file`、任意の `mount`、`key_prefix` を設定する。
IdMagic の SSF 送信側ストリームを作り、`account-disabled`、`account-enabled`、`account-purged` を購読する。
配送先と audience はどちらも `https://gateway.example.com/connections/security-events` を指定する。
利用者は `https://gateway.example.com/connections` で本人のアカウントから接続し、AI アプリを MCP の公開 URL に接続する。

UpstreamOAuth は、本人が外部 SaaS に接続して得たアクセストークンと refresh token を暗号化して保管し、Agent に渡さず代理実行する。
Agent への本人の委任と、外部サービスへの本人の OAuth 接続は別々に作る。

### 管理者によるコネクタの準備

1. 外部サービスで OAuth アプリを登録し、IdMagic のコールバック `<issuer>/api/upstream-oauth/v1/callback/{connector_id}` を許可する。コネクタ作成後に得た ID を使って確定する。
2. 管理コンソールの「アプリケーション」の「外部サービスの OAuth 設定」で、認可エンドポイント、トークンエンドポイント、任意の失効エンドポイント、外部のクライアント ID とシークレットを登録する。
3. 外部に要求してよい `allowed_scopes` と、HTTP メソッド、オリジン、パス接頭辞、必要スコープの実行規則を登録する。

管理 API の入口は `/api/admin/v1/upstream-oauth/connectors` である。
外部 OAuth のクライアント認証は `client_secret_basic` または `client_secret_post` であり、Agent の認証用クライアントとは別物である。
シークレットは後から読み出せない。
規則は、たとえば `method=GET`、`origin=https://api.example.com`、`path_prefix=/documents`、`required_scopes=["documents.read"]` とし、必要な範囲だけを許す。

### 本人の接続と委任

1. 本人がアカウント画面の「外部サービス」から対象の外部サービスを選ぶ。
2. 外部サービスへリダイレクトされ、本人がログインして必要なスコープに同意する。
3. IdMagic へ戻り、接続が有効になったことと付与スコープを確認する。
4. AI アプリを Gateway の公開 URL に接続し、本人の認可を行う。

外部接続の作成はブラウザーセッションと PKCE、state の検証を使い、API トークンで本人の接続を勝手に作れない。
ローカルの接続画面は <http://localhost:5173/realms/default/account/connections> である。

### 外部 API の実行

Gateway の公開 URL に MCP の要求を送り、本人が接続した上流のサービスを使う。
上流への転送は HTTPS の公開アドレスとコネクタの規則を満たすものに限り、リダイレクトを追わない。
上流の 401 では同じ要求を再送せず、承認の使用を未使用に戻さない。
結果不明の更新を新しい承認でやり直す前には、上流で実行結果を確認する。

### 拒否と切断の確認

| 試すこと | 期待結果 |
| --- | --- |
| 本人の接続なし、別人の接続だけがある | 本人の接続として利用できない |
| M2M トークン、許可外の URL | 拒否され、上流へ届かない |
| 本人の Agent への付与を撤回する | 代行トークンが止まる |
| 本人が外部接続を切断する | 以後の代理実行が止まる。外部の失効要求が失敗してもローカルの停止は有効 |
| 管理者がコネクタを無効化する | 接続を保持したまま新しい連携と代理実行を止める |
| 更新が `invalid_grant` になる | 接続を再認可待ちにし、本人の再接続が必要になる |

コネクタの削除は関連する接続も削除し、外部の失効処理を自動では行わない。
接続を取り消す範囲の違いは[運用](operations.md)も参照する。

## Envoy と業務 API

### Envoy の前段

1. Gateway の `mode` を `envoy_ext_authz` にし、`upstream` と `downstream` は指定しない。
2. `resource` を Envoy の公開 URL にし、[配布する Envoy 設定](../../../examples/envoy-mcp-gateway/envoy.yaml)の宛先、経路、本文の上限を配置先に合わせる。
3. Envoy が評価不能時に通さず、上流への再試行や hedging を行わず、呼び出し元の再試行指示ヘッダーを除去することを確認する。
4. 上流を Envoy からだけ到達可能にし、トークンなし、許可外 Origin、クエリ付き URL、Gateway 停止時の要求が上流へ届かないことを試す。

この構成は Gateway が判定し、Envoy が転送する。
Gateway の監査の `permitted` は上流の成功を意味しない。
実在の Envoy と配布設定の確認には、Docker を準備して `mise run test-envoy-mcp-gateway` を実行する。
[Envoy の手順](../../../examples/envoy-mcp-gateway/README.md)に期待する HTTP 応答も記載する。

### 業務 API の PEP

1. 保護するリソースを登録し、必要なスコープを決める。
2. OpenID の Discovery と JWKS でアクセストークンの署名、発行者、宛先、期限を検証する。
3. 送信者制約付きトークンでは、DPoP の証明か mTLS の証明書を検証する。
4. 操作に必要なスコープをトークンの `scope` と照合してから業務処理を始める。

人の承認が必要な MCP の操作では、登録した Gateway が承認の API を呼ぶ。
承認した業務操作を同じ鍵で再試行する資源は、実行の重複を自身の永続的な業務記録で排除する。

## MCP クライアントと確認

Agent の MCP クライアントは Gateway の公開 URL に接続し、そのリソース向けのトークンを取得する。
401 の Protected Resource Metadata から認可サーバーを確認できるが、すでに登録したクライアントの認証方式と資格情報も必要である。
任意の MCP クライアントへ URL を貼れば Agent の登録や本人の付与まで自動で完了するわけではない。

現行 Gateway は MCP の `2026-07-28` の構文と必要なメタデータを検査する。
接続確認には `mise run test-mcp-client-walkthrough` を使い、[公式 SDK のサンプル](../../../examples/mcp-client-walkthrough/README.md)の `PrivateKeyJwtProvider` と設定ファイルを自分のクライアントの参考にする。
この自動検証は読み取りの許可、未割当の削除、条件、承認不足の拒否、取消と停止を扱い、外部 SaaS や実際の LLM の判断は扱わない。

| 追加の構成 | 自動確認のコマンド |
| --- | --- |
| マネージド MCP の登録と操作割当 | `mise run test-go-one -- ./backend/shared/http/server_http TestHostedMcpPublicSetupEnforcesAssignments` |
| 委任した本人の外部接続だけを使う | `mise run test-go-one -- ./backend/shared/http/server_http TestHostedMcpUsesOnlyTheDelegatingUsersVaultConnection` |
| 外部トークンを返さず代理実行する | `mise run test-go-one -- ./backend/shared/http/server_http TestExecuteForwardsWithStoredTokenAndNeverReturnsIt` |
| 切断後の実行を拒否する | `mise run test-go-one -- ./backend/shared/http/server_http TestDisconnectRefusesLaterExecution` |

これらはテスト用の上流で検証するため、外部 SaaS では実際のアプリ登録、コールバック、付与スコープ、切断までを別途確認する。
契約の詳細は [Gateway 実行環境](../../modules/mcp-gateway/features/runtime.md)、[マネージド MCP](../../modules/oauth2/features/hosted-mcp.md)、[UpstreamOAuth](../../modules/upstream-oauth/README.md)を参照する。
