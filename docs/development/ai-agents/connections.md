# MCP と外部サービスの接続

この文書は、Agent から MCP や業務 API へ接続する構成の選び方、ツール発見、上流の資格情報、外部 OAuth 連携を説明する。
[ID と認証](identity.md)、[本人の委任](delegation.md)、[認可と人の承認](authorization.md)と組み合わせて使う。
[ガイドの入口](README.md)に使い方の一覧がある。

## 配置の選択

IdMagic はユーザーとエージェントの利用の許可、トークンの発行を担い、ツールごとの規則は Gateway が担う。
Gateway には IdMagic のもののほか、別製品も使える。
別製品を使う手順は[別製品の Gateway](../../../examples/mcp-client-walkthrough/external-gateways.md)に示す。IdMagic のゲートウェイ コンソールは使わない。

| 構成 | 向く接続先 | 配置するもの | 上流の資格情報 |
| --- | --- | --- | --- |
| Gateway を使わない | IdMagic のアクセストークンを直接検証する MCP | MCP サーバー | 接続先を宛先とするトークン |
| 別製品の Gateway | IdMagic の JWT を検証できる Gateway の背後の MCP | その製品 | 製品の設計に従う |
| セルフホスト型 Gateway | 閉域やローカルの MCP、自分で運用する MCP | `idmagic-mcp-gateway` と HTTPS の公開口 | デフォルトでは呼び出し元の資格情報を除去。必要なら下流 Token Exchange |
| マネージド型、`token_exchange` | IdMagic のトークンと DPoP を検証できる公開 MCP | IdMagic の API プロセス内で動作 | Gateway 専用鍵に束縛した上流用トークン |
| マネージド型、`upstream_oauth` | 外部 OAuth で本人が接続する公開 MCP | IdMagic 内の Gateway と UpstreamOAuth コネクタ | 本人が接続した外部サービスのトークン |
| Envoy `ext_authz` | Envoy の前段がある既存 MCP | Envoy と判定用 Gateway | 設定例は呼び出し元の資格情報を除去 |
| 独自 PEP | MCP 以外の業務 API | 操作直前の評価を組み込んだアプリ | 業務側の設計に従う |

「マネージド型」は Gateway を別途配置しない意味であり、IdMagic を自社運用する場合も選べる。
上流は公開アドレスの HTTPS が前提で、localhost やプライベート IP の MCP はセルフホスト型を選ぶ。
マネージド型の公開 URL と配置方法は作成後に変えられないため、変更時は新しい登録へ移行する。

## Gateway を使わない接続

1. 管理コンソールの「MCP サーバー」で、名前と MCP サーバーの公開 URL を登録する。
2. 続けて開く画面で、使えるユーザーと使えるエージェントに段階を割り当てる。ユーザーの代理で使うには両方の割り当てが要る。
3. MCP サーバーは IdMagic の issuer、署名、有効期限、接続先と一致する `aud`、操作に必要なスコープを検証する。
4. エージェントは公開 URL を MCP サーバーの URL と認可の `resource` に指定して取得したトークンを使う。

## アクセストークンの有効期間

アクセストークンの有効期間は 600 秒である。
短くする必要があるときは、管理 API の `access_token_ttl_seconds` に 60〜600 を指定する。
JWT を署名と有効期限で検証する接続先では、この期間が割当の縮小と Agent や所有者の停止の反映にかかる遅れの上限になる。時刻のずれを許容する検証器では、その許容時間も加わる。
短い期間に設定すると、MCP クライアントはより頻繁にトークンを更新する。設定を変更すると、次に発行または更新するトークンから新しい期間が適用される。

## セルフホスト型 Gateway

### 接続先の登録と配置

1. ゲートウェイ コンソールの「自分で運用するゲートウェイ」で、名前だけを入れて登録する。結果に出るクライアント ID とシークレットは Gateway 側に配置する。
2. 「守る MCP サーバーを追加」で、Agent に公開する Gateway の HTTPS の URL を登録する。
3. Gateway の設定を作り、前段の TLS、Agent からの経路、上流への到達経路を構成する。
4. Gateway の設定の `rules.tools` に、上流のツール名と変更度（`impact`）を書いて起動する。
5. 接続先の画面で、Agent と、本人かその所属する Group に段階を割り当てる。
6. Agent の接続先とトークン要求の `resource` を、Gateway の公開 URL にする。

登録の後に MCP クライアントへ配る値は、管理コンソールの「MCP サーバー」の一覧で選ぶと、詳細の「使い始めるまで」に出る。
接続 URL は登録のリソース URI であり、`tools/list` を割当で絞ることと URL の elicitation で人の承認へ導くことは `mode: proxy` でだけ働く。
Gateway のクライアントの資格情報は Gateway だけに置き、MCP クライアントへ配らない。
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
  client_id: "<Gateway のクライアント ID>"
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
| IdMagic から直接取得 | 公開 HTTPS の MCP と、対応する Protected Resource Metadata。マネージド型では `token_exchange` の上流 | ゲートウェイ コンソールで「MCP サーバーから取得」を実行し、取得したツールと、注釈から提案した変更度を確かめる。セルフホスト型では Gateway の設定の `rules.tools` に書き、マネージド型では「規則に加える」で Gateway の規則へ入れて保存する |
| 管理者が記入 | 自動取得できないサーバー、閉域の上流 | Gateway の規則にツール名と変更度を書く。マネージド型では編集画面でツール名を入れて加える |

直接取得は、対象のメタデータが登録した resource と IdMagic の issuer を信頼すると宣言していることを確かめてから、一覧取得専用のトークンを送る。
任意の URL に Agent の資格情報を送って探索する方式ではない。
取得したツールは保存せず、登録、規則、割当を自動で変更しない。
変更度の提案は MCP サーバーの注釈（`readOnlyHint`、`destructiveHint`）から求めた自己申告なので、管理者が確かめてから規則に書く。
直接取得は管理者が実行する操作であり、定期的な自動発見ではない。

## マネージド型 Gateway の別々の URL

### 上流が IdMagic のトークンを受け入れる構成

1. ゲートウェイ コンソールの「MCP サーバー」で「MCP サーバーを追加」を開き、名前、公開パス、中継先の HTTPS URL と、ツールごとの変更度を指定して保存する。認証は「IdMagic のトークン」のままにする。
   IdMagic は、中継先の URL が MCP サーバーとして未登録ならそれも登録する。
2. 続けて開く画面で公開 URL を控え、「ゲートウェイを通らない呼び出しを防ぐ」にある Gateway 専用の公開 JWK を控える。
3. 上流は上流宛てのトークンに加え、その公開鍵の JKT に束縛した DPoP Proof だけを受け入れるように設定する。
4. 接続先の画面で Agent に段階を割り当て、公開 URL を `resource` として取得したトークンで接続する。

公開 URL は `<issuer>/mcp/{path}` であり、接続先のリソース URI と一致させる。
中継する MCP サーバーごとに公開パスを決める。
Gateway は毎回操作を評価し、許可された要求だけに、一回限りの交換許可で取得した短命な上流用 DPoP トークンを注入する。
元のトークン、Cookie、任意の認証ヘッダーを上流へそのまま流さない。

公開 URL と上流で audience を分けるだけでは、Agent が直接上流用のトークンを取得したときの迂回を防げない。
上流が専用鍵の JKT まで検査することを接続試験に含める。
操作承認を求める操作には交換許可を発行しないため、承認済み操作をこの交換で引き継ぐ構成にしない。

### セルフホスト型で上流へ別のトークンを渡す構成

上流が IdMagic の別の宛先のトークンを求める場合は、ゲートウェイ コンソールだけで設定できる。

1. セルフホスト型 Gateway の上流の設定に、下流の宛先の `resource` とスコープを入力する。
2. Gateway の設定の対応する `upstreams` の項目に、同じ値の `downstream.resource` と `downstream.dpop_key_file` を書く。
3. 上流は、宛先の `resource` を `aud` に持ち、Gateway の鍵の JKT に束縛したトークンだけを受け入れるように設定する。

上流を別の接続先として登録する必要はない。
Gateway のクライアントの Token Exchange のグラントと宛先のスコープは、交換許可を伴う宛先への交換に限って IdMagic が導く。
交換したトークンは宛先のスコープを持ち、`offline_access` と更新トークンを持たない。
Gateway が報告した `downstream.resource` と登録の宛先が異なると、編集画面が警告を示す。

### 外部 OAuth を使うマネージド MCP

[管理者による外部サービスの準備](#管理者による外部サービスの準備)の手順で、MCP サーバーと外部サービスを一度に登録する。
エージェントには Gateway 宛てのトークンを発行し、ユーザーとエージェントに MCP サーバーを割り当てる。
本人のトークンは、登録した中継先の URL へだけ送られる。

Gateway は現在の操作割当と条件を検査し、UpstreamOAuth は本人の接続とスコープを検査する。
Agent 自身の M2M トークンを、本人の接続を選ぶ代わりには使えない。
別の利用者の接続が混ざらないことと、委任または接続の取消後に転送されないことを確かめる。

## マネージド型 Gateway の集約

1. 中継する MCP サーバーを追加し、それぞれに必要な割当を設定する。
2. ゲートウェイ コンソールの「集約」で「集約を追加」を開き、名前、公開パス、まとめる MCP サーバーとツールを指定する。
3. 集約にも段階を割り当てる。
4. エージェントの利用者には集約の公開 URL と、その URL を `resource` に指定する手順を配る。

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
利用者は `https://gateway.example.com/connections` で本人のアカウントから接続し、エージェントを MCP の公開 URL に接続する。

UpstreamOAuth は、本人が外部 SaaS に接続して得たアクセストークンと refresh token を暗号化して保管し、Agent に渡さず代理実行する。
Agent への本人の委任と、外部サービスへの本人の OAuth 接続は別々に作る。

### 管理者による外部サービスの準備

ゲートウェイ コンソールの「MCP サーバーを追加」で、名前、公開パス、中継先の URL を入力する。
URL を入力し終えると、IdMagic が中継先の認証を確かめ、結果を示す。

| 結果 | 管理者が行うこと |
| --- | --- |
| 認可サーバーを検出し、自動で登録できる | 表示された認可サーバーとスコープを確かめ、ツールを加えて保存する |
| 認可サーバーを検出したが、自動で登録できない | 認可サーバーで OAuth アプリを登録し、クライアント ID とシークレットを入力して保存する |
| 中継先が IdMagic のトークンを受け付ける | ツールを加えて保存する |
| 検出できない | 次の手順で外部サービスを選ぶ |

検出できない外部サービスは、次の手順で登録する。

1. 外部サービスで OAuth アプリを登録し、クライアント ID とシークレットを得る。
2. 認証に「外部サービスの OAuth」を選び、サービスのテンプレートを選ぶ。
   テンプレートがなければカスタムを選び、認可エンドポイント、トークンエンドポイント、任意の失効エンドポイントを入力する。
3. クライアント ID、シークレットとスコープを入力し、ツールとともに保存する。

クライアント ID を入力して登録したときは、続けて開く画面に出るリダイレクト URL を、外部サービスの OAuth アプリに登録する。
検出した MCP サーバーの URL と認可サーバーは、後から変えられない。変わったときは登録し直す。

管理 API の入口は `/api/admin/v1/upstream-oauth/connectors` である。
クライアント ID を入力して登録したコネクタのクライアント認証は `client_secret_basic` または `client_secret_post` であり、Agent の認証用クライアントとは別物である。
シークレットは後から読み出せない。
同じ外部サービスを使う二つ目からの MCP サーバーでは、登録済みの外部サービスを選ぶ。

### 本人の接続と委任

1. 本人がアカウント画面の「外部サービス」から対象の外部サービスを選ぶ。
2. 外部サービスへリダイレクトされ、本人がログインして必要なスコープに同意する。
3. IdMagic へ戻り、接続が有効になったことと付与スコープを確認する。
4. エージェントを Gateway の公開 URL に接続し、本人の認可を行う。

外部接続の作成はブラウザーセッションと PKCE、state の検証を使い、API トークンで本人の接続を勝手に作れない。
ローカルの接続画面は <http://localhost:5173/realms/default/account/connections> である。

### 外部 API の実行

Gateway の公開 URL に MCP の要求を送り、本人が接続した上流のサービスを使う。
上流への転送は、登録した中継先の HTTPS の公開アドレスに限り、リダイレクトを追わない。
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
