# MCP ゲートウェイの導入と運用

## 概要

この手順書は、改修していない MCP サーバーの手前に `idmagic-mcp-gateway` を配置し、トークンと規則が許す要求だけを転送させるための運用作業を扱う。
ゲートウェイの設定と振る舞いは [MCP Gateway の実行環境](../modules/mcp-gateway/features/runtime.md)が定め、この手順書は設定の項目を複製しない。

セルフホスト型とマネージド型は同じ実行ファイルを使う。
利用者が自分の環境に置く構成をセルフホスト型、IdMagic の運用者が複数のテナントへ提供する構成を[マネージド型](#マネージド型としてテナントへ提供する)と呼ぶ。
どの運用場所を選ぶかは[運用場所の設計判断](../modules/mcp-gateway/decisions.md#同じ実行単位をどの運用場所でも使う)に従う。

IdMagic のゲートウェイを置かず、SASE/SSE などの別製品のゲートウェイに執行を任せる構成も選べる。
IdMagic には、どちらの場合も公開 URL を MCP サーバーとして登録し、割当を決めるだけでよい。

| ゲートウェイ | 選ぶ条件 | 手順 |
| --- | --- | --- |
| IdMagic のゲートウェイ | 閉じたネットワークの上流を守る、人の承認を使う、別製品を持たない | この手順書 |
| 別製品で、JWT のアクセストークンを検証するもの | agentgateway や AgentCore Gateway をすでに使っている | [別製品の Gateway の手引き](../../examples/mcp-client-walkthrough/external-gateways.md) |
| 別製品で、利用者のログインで判定するもの | Cloudflare などの SASE/SSE か ContextForge をすでに使っている | [ログイン連携型 MCP Gateway の導入と運用](login-connected-mcp-gateway.md) |

## 停止と取り消しが反映されるまでの時間

ゲートウェイは、通常の呼び出しをトークンの署名、期限、スコープだけで判定する。
割当の取り消しとエージェントの停止は、IdMagic が新しいトークンを出さないことで反映される。

| 操作 | 反映までの上限 |
| --- | --- |
| 割当の縮小と取り消し、エージェントの無効化と緊急停止、利用者の無効化 | 発行済みのアクセストークンの期限まで。デフォルトは 600 秒であり、接続先の `access_token_ttl_seconds` で 60 秒まで短くできる |
| 同じ操作で、人の承認か下流のトークン交換を使う呼び出し | 次の呼び出しから。IdMagic が現在の割当と失効を確かめる |
| 利用者の無効化による、外部サービスの接続の停止 | SSF の配送が届いた時点。配送に失敗している間は、トークンの期限まで |
| ゲートウェイの規則の変更 | 管理の構成では次の要求から。設定ファイルの構成では再起動から |
| 上流か集約の削除 | 管理の構成では次の要求から |

すぐに止める必要があるときは、上流をゲートウェイの設定から外す。
集約を使う構成では、上流の割当だけを外しても集約からは呼べる。集約の割当も外すか、集約から上流を外す。
別の IdP とつなぐ構成では、反映の上限はその IdP のアクセストークンの有効期間になる。

## 構成の選び方

| 構成 | 選ぶ条件 | 追加の手順 |
| --- | --- | --- |
| `proxy`、MCP サーバーの近く | MCP サーバーと同じホストか同じ閉じたネットワークにゲートウェイを置ける | なし。この手順書の基本の手順 |
| `proxy`、専用ホスト | MCP サーバーのネットワークを制限できないが、上流が IdMagic の発行した DPoP のトークンを検査できる | [下流のトークンへの差し替え](#下流のトークンへの差し替え) |
| `proxy`、外部サービス | 上流が利用者ごとの OAuth を求める | [設定ファイルで上流 OAuth を使う](#設定ファイルで上流-oauth-を使う) |
| `proxy`、管理画面 | 運用者とは別の管理者が上流と規則を変えるか、複数のテナントで共用するか、別の IdP で外部サービスの接続を使う | [管理画面で上流を管理する](#管理画面で上流を管理する) |
| `envoy_ext_authz` | 既存の Envoy を執行の位置にする | [Envoy の背後に置く](#envoy-の背後に置く) |

`envoy_ext_authz` では、ゲートウェイがツールの一覧をトークンのスコープで絞らず、URL の elicitation で人の承認へ導かない。
この二つが要るなら `proxy` を選ぶ。

## 配置

| 項目 | 要件 |
| --- | --- |
| 内向きの通信 | TLS を終端する前段から `listen` への HTTP。ゲートウェイは TLS を終端しない |
| 外向きの通信 | IdMagic の realm の URL への HTTPS と、`upstream` への HTTP か HTTPS |
| 上流への到達 | ゲートウェイからだけ。[上流へ直接届かないことの確認](#上流へ直接届かないことの確認)で確かめる |
| 指標の待ち受け | `metrics_listen` は認証を持たないので、監視の収集元だけが届くアドレスに置く。不要なら書かない |
| 実行のアカウント | ゲートウェイだけに使う非 root のアカウント。シークレットと鍵のファイルを、このアカウントだけが読めるようにする |
| 配置の数 | 設定ファイルの構成は永続の状態を持たないので、同じ設定とシークレットで複数台を並べられる。承認を待つ要求の `requestState` はクライアントシークレットから導いた鍵で封じるため、どの台が再送を受けても読める |

前段の TLS の終端は、公開 URL（`resource`）の経路を変えずにゲートウェイへ渡す。
ゲートウェイは `resource` の経路だけを MCP の入口とし、ほかの経路には 404 を返すためである。
保護リソースのメタデータの位置（`/.well-known/oauth-protected-resource` と、その後に `resource` の経路を続けた位置）も、同じ前段からゲートウェイへ渡す。

## 成果物を作る

リポジトリの根で、配置先の OS とアーキテクチャを指定して実行ファイルを作る。

```sh
GOOS=linux GOARCH=amd64 mise run build-mcp-gateway -- "$HOME/idmagic-mcp-gateway"
```

このタスクは管理画面を先にビルドし、実行ファイルに埋め込む。
画面のビルドに失敗すると、実行ファイルも作らない。
実行ファイルは静的にリンクされ、設定ファイルと、そこから参照するファイルだけを読む。
環境変数は読まない。

コンテナで動かす場合は、この実行ファイルを `gcr.io/distroless/static-debian13:nonroot` などの基底イメージへ複製する。
設定、クライアントシークレット、鍵のファイルは読み取り専用で載せ、イメージへ焼き込まない。
コンテナの中では `listen` をコンテナのネットワークのアドレス（例 `0.0.0.0:8090`）にし、公開するポートは前段からだけ届くようにする。

## IdMagic 側の準備

1. 管理コンソールの「MCP サーバー」で、名前、ゲートウェイの公開 URL、スコープを登録する。スコープだけで判定するなら、これで足りる。
2. 人の承認か下流のトークン交換を使うなら、「アプリケーション」でゲートウェイの機密クライアントを作り、クライアント ID と一度だけ表示するシークレットを控える。
   MCP サーバーの編集画面の「MCP Gateway との連携」で、そのクライアント ID を指定する（REQ-OAUTH2-143）。一つのクライアントを複数の MCP サーバーで共有できる。
3. Gateway のクライアントの資格情報は MCP クライアントへ配らない。MCP クライアントには `resource` だけを接続 URL として渡す。

Agent と本人への利用割当は、MCP サーバーの割当の画面でスコープを選ぶ。どのツールにどのスコープが必要かは、ゲートウェイの設定ファイルの `rules` で決める。

## 導入

1. 実行ファイルを `/opt/idmagic-mcp-gateway/` へ置く。
2. 設定のディレクトリ（例 `/etc/idmagic-mcp-gateway`）を作る。
3. 控えたクライアントシークレットを 1 行でファイルに置き、実行のアカウントだけが読める権限（`0600`）にする。末尾の改行は除いて読まれる。
4. 次の例を元に設定ファイルを作り、`listen`、`upstream`、`idmagic.client_secret_file` を環境に合わせる。上流の `scopes` には、接続先に登録したスコープをすべて書く（なければ `[]`）。

```yaml
listen: 127.0.0.1:8090
metrics_listen: 127.0.0.1:9090
upstreams:
  - resource: https://mcp.example.com/mcp
    scopes: [docs.read, docs.write, payments.send]
    upstream: http://127.0.0.1:3001/
    rules:
      tools:
        search_documents:
          scopes: [docs.read]
        update_document:
          scopes: [docs.write]
        send_payment:
          scopes: [payments.send]
          require_approval_when: 'arguments.amount > 10000.0'
          limits:
            - { by: [user], max_requests: 10, window_seconds: 3600 }
idmagic:
  realm_url: https://idp.example.com/realms/acme
  client_id: "<Gateway のクライアント ID>"
  client_secret_file: /etc/idmagic-mcp-gateway/client-secret
```

IdMagic のサーバーの証明書を OS の信頼する CA で検証できないときは `idmagic.ca_file` を、ブラウザーから接続する MCP クライアントがあるときは `allowed_origins` を足す。
各項目の意味とデフォルト値は[設定](../modules/mcp-gateway/features/runtime.md#設定)にある。

## REST API をツールとして公開する

MCP サーバーを持たない上流では、`proxy` の上流の項目に `rest` を追加する。
[トークン交換を使う設定例](../../mcpgateway/internal/cli/testdata/rest.yaml)の `upstreams` を設定へ組み込み、URL と秘密鍵のファイルを配置先に合わせる。
この例は、正式な設定読み込みのテストでも使う。
`idmagic` と秘密鍵の準備は[下流のトークンへの差し替え](#下流のトークンへの差し替え)と共通であり、IdMagic の接続先の交換先にも `downstream.resource` と同じ宛先とスコープを設定する。

OpenAPI 文書は JSON または YAML を文字列として埋め込む。
文書中の `servers` から宛先を取らず、固定の `upstream` を使う。
公開する操作を明示し、選ばなかった操作は公開しない。ツールに必要なスコープを `rules` に書かなければ、上流の `scopes` のすべてを求める。
対応範囲と起動時の検証は [REST 操作の公開](../modules/mcp-gateway/features/runtime.md#rest-操作の公開)にある。

上流が利用者ごとの OAuth を求めるなら、`downstream` を外し、代わりに[設定ファイルの上流 OAuth](#設定ファイルで上流-oauth-を使う) の `connector_id` と `upstream_oauth` を設定する。
認証なしと、二つの認証方式の併用、`envoy_ext_authz` での REST 変換は提供しない。

設定を置いて再起動した後、割当のあるトークンで公開 URL の `tools/list` を呼び、選択した操作のうちトークンのスコープで呼べるものだけが出ることを確かめる。
続いて `tools/call` の `arguments` に `{"id":"7"}` を指定し、上流が `GET /v1/documents/7` を一回受けることを確かめる。

本人の接続がないトークン、スコープの足りないトークン、未公開のツールでは、上流の呼び出し回数が増えないことも確かめる。
一覧と準備操作は上流へ送らない。

REST の応答は HTTP のヘッダーを中継せず、本文を MCP のテキスト結果として返す。
HTTP が 2xx 以外なら `isError` が真になる。
上流への呼び出しを自動再送せず、リダイレクトにも追従しない。
旧バイナリへ戻すときは、先に REST の上流の項目を設定から外す。
既存の MCP 上流と DB の移行は不要である。

## 起動

```sh
/opt/idmagic-mcp-gateway/idmagic-mcp-gateway --config /etc/idmagic-mcp-gateway/config.yaml
```

Linux では systemd のユニットとして実行のアカウントで動かし、`SIGTERM` で止める。
止めるとき、処理中の要求を最大 10 秒待つ。
設定の誤りでは起動せず、理由を標準エラーへ 1 行で書く。
監査ログは標準出力へ JSON Lines で出るので、サービスマネージャーのログか収集基盤へ集める。

起動を確かめる。

| 確認 | 操作 | 期待する結果 |
| --- | --- | --- |
| 待ち受けている | `curl -s https://mcp.example.com/.well-known/oauth-protected-resource/mcp` | 200 と、`resource` が公開 URL、`authorization_servers` が realm の URL の JSON。評価を呼ばないので、生存の確認にも使える |
| トークンがなければ通さない | `curl -i -X POST https://mcp.example.com/mcp -H 'Content-Type: application/json' -d '{}'` | 401 と、`resource_metadata` を持つ `WWW-Authenticate` |
| スコープを確かめる | 一部のスコープだけを割り当てた Agent のトークンで `tools/list` を呼ぶ | そのスコープで呼べるツールだけが並ぶ |

ツールに必要なスコープ、引数による拒否、承認、回数の上限は、設定ファイルの `rules` に書き、ゲートウェイを再起動して反映する。
`scopes` を書かないツールは、上流の `scopes` のすべてを持つトークンにだけ使わせる。
接続先のスコープの登録を変えたら、上流の `scopes` も同じ値に直して再起動する。

ツール名は、上流の `tools/list` の結果から書き写す。管理の構成では、管理画面の MCP サーバーの編集で取得できる（REQ-MCPGATEWAY-039）。
規則の書き方は [Gateway の規則](../modules/mcp-gateway/features/runtime.md#gateway-の規則)にある。

同じ接続先に複数のゲートウェイを置くときは、すべてに同じ `rules` を置く。
上限の回数は各ゲートウェイがプロセスのメモリーで数え、ゲートウェイの間で共有しない。
再起動すると回数は 0 に戻る。
複数台で動かすときは、全体で許したい回数を台数で割った値を `max_requests` に書く。
振り分けが偏ると、上限より早く止まる呼び出し元が出る。

上限を超えた呼び出しは、監査ログの `reasons` が `limit_exceeded` になり、超えた上限の `exceeded_limit_by` と `exceeded_limit_window_seconds` が載る。

## 上流へ直接届かないことの確認

上流がゲートウェイを通らない要求を受け付けると、すべての執行を迂回できる（[セキュリティ上の考慮](../modules/mcp-gateway/features/runtime.md#セキュリティ上の考慮)）。
配置とネットワークの設定を変えるたびに、次を確かめる。

| 構成 | 確認 | 期待する結果 |
| --- | --- | --- |
| MCP サーバーの近く | ゲートウェイの外のホストか Agent の動くネットワークから、`upstream` のホストとポートへ接続する | 接続できない。上流がループバックで待ち受けるなら、`ss -ltn`（Windows では `netstat -an`）で待ち受けのアドレスが `127.0.0.1` か `::1` だけであることも確かめる |
| 専用ホスト | ゲートウェイを通さずに、Agent が自分で得た `downstream.resource` 宛てのトークンで上流を呼ぶ | 上流が拒否する |
| どちらでも | 割り当てていないツールを、有効なトークンでゲートウェイ経由で呼ぶ | 403。MCP サーバーのログにその呼び出しが現れない |
| どちらでも | 割り当てた範囲のツールを、有効なトークンでゲートウェイ経由で呼ぶ | MCP サーバーで実行され、監査ログの結果が `forwarded` になる |

有効なトークンを得て呼び出す手順は、[実在の MCP クライアントで確かめる手順](../../examples/mcp-client-walkthrough/README.md#4-クライアントで呼ぶ)の Agent のクライアントを使える。

## 下流のトークンへの差し替え

専用ホストでは、上流をネットワークで隔てる代わりに、ゲートウェイの鍵に束縛したトークンだけを上流に受け付けさせる（REQ-MCPGATEWAY-008）。

1. 管理コンソールで MCP サーバーの編集画面の「MCP Gateway との連携」を開き、ゲートウェイのクライアント ID、交換先の URL、交換先のスコープを保存する（REQ-OAUTH2-143）。交換先の URL が `downstream.resource` になる。上流を別の接続先として登録する必要はなく、クライアントのトークン交換のグラントと宛先のスコープは IdMagic が導く。
2. P-256 の秘密鍵を作り、実行のアカウントだけが読める権限（`0600`）で置く。

```sh
openssl genpkey -algorithm EC -pkeyopt ec_paramgen_curve:P-256 -out /etc/idmagic-mcp-gateway/downstream-dpop.pem
```

3. 設定ファイルに `downstream.resource` と `downstream.dpop_key_file` を足して再起動する。`downstream.resource` は 1 で登録した宛先と同じ値にする。異なると、IdMagic が交換を `invalid_target` で拒否し、要求は上流へ届かない。
4. 上流で、`aud` が宛先の `resource` であり、`cnf.jkt` がこの鍵の公開部分の JWK サムプリント（RFC 7638、SHA-256 の base64url）であるトークンだけを受け付ける。上流は DPoP の証明もこの鍵で検証する。

上流が独自の OAuth を求める場合は、次の構成を使う。

鍵を更新するときは、新しい鍵のサムプリントを上流に追加してからゲートウェイの鍵を差し替え、古いサムプリントを上流から外す。

## 設定ファイルで上流 OAuth を使う

設定ファイルの構成で上流 OAuth を使う場合は、Gateway 専用の PostgreSQL に `mcpgateway/internal/upstreamoauth/selfhost/schema.sql` を適用する。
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
    scopes: [docs.read]
    rules:
      tools:
        read_document:
          scopes: [docs.read]
```

鍵セットは `mise run generate-data-master-keyset` で生成できる。
OpenBao Transit を使う場合は `keyset_file` の代わりに `openbao` の `address`、`token_file`、任意の `mount`、`key_prefix` を設定する。

IdMagic の SSF 送信側ストリームを作り、`account-disabled`、`account-enabled`、`account-purged` を購読する。
配送先と audience はどちらも `https://gateway.example.com/connections/security-events` を指定する。

利用者は `https://gateway.example.com/connections` で本人のアカウントから接続し、エージェントを MCP の公開 URL に接続する。
公開 URL の `/connections` と `/connections/security-events` を Gateway に届ける。
RISC の送信側ストリームの配送が成功することを確認する。

複数台の Gateway は同じ DB と鍵を使い、DB と鍵のバックアップは別々に保管する。

## Envoy の背後に置く

`envoy_ext_authz` では、Envoy が上流へ転送し、ゲートウェイは判定だけを返す（REQ-MCPGATEWAY-007）。
設定例と手順は [Envoy の背後の MCP ゲートウェイ](../../examples/envoy-mcp-gateway/README.md)にあり、ここでは基本の手順との違いだけを示す。

- 設定ファイルに `mode: envoy_ext_authz` を書き、`upstream` と `downstream` を書かない。`resource` は Envoy の公開 URL にする。
- ゲートウェイの `listen` へは Envoy からだけ届くようにする。直接届いても上流へは転送されないが、承認の API の流量の予算を消費する。
- 配置の後と設定の変更のたびに、設定例の[迂回の検査](../../examples/envoy-mcp-gateway/README.md#迂回の検査)を行う。
- 上流へ接続できないときの応答は Envoy の 503 になり、監査ログの結果は `forwarded` ではなく `permitted` になる。

## トークンの手元の検証

ゲートウェイは、トークンと DPoP の証明を手元で検証する（REQ-MCPGATEWAY-018）。
鍵は `idmagic.realm_url` の Discovery の `jwks_uri` から取り、未知の鍵 ID を見たときに取り直す（30 秒に一回まで）。
IdMagic の署名鍵を入れ替えた直後に 401 が続くときは、30 秒待ってから呼び直させる。

ツールの呼び出しは、必要なスコープをトークンがすべて持つかを手元で判定し、持たなければ IdMagic を呼ばずに 403 と必要なスコープを返す（REQ-MCPGATEWAY-019）。

割当の範囲を広げても、発行済みのトークンのスコープは広がらない。MCP クライアントにトークンを取り直させる。
割当の縮小と取消は、通常の操作では接続先のトークンの有効期間まで遅れる。

承認を求める操作では、IdMagic の承認の API が現在の割当と失効を確かめる。
`require_approval`、`require_approval_when` または `downstream` を使う構成では、接続先に指定した機密クライアントの資格情報を設定する。
通常の要求の監査ログでは `evaluation_request_id` が空になる。

## 別の IdP とつなぐ

IdMagic 以外の OpenID の IdP が発行した JWT のアクセストークンを受け付けるときは、`idmagic` の代わりに `identity_provider` を書く（REQ-MCPGATEWAY-025）。
割当はその IdP で行い、結果をスコープとしてトークンに載せる。

人の承認、トークンの差し替え、上流 OAuth、Agent 単位の上限は使えず、書くと起動しない（REQ-MCPGATEWAY-026）。
上流 OAuth を別の IdP で使うときは、[管理画面で上流を管理する](#管理画面で上流を管理する)構成にする。

1. IdP で MCP サーバーを API として登録し、スコープを定義する。上流ごとに別の宛先を割り当てる。
2. IdP が発行したアクセストークンを一つ復号し、ヘッダーの `typ` と `alg`、クレームの `iss`、`aud` と、スコープのクレームの名前を確かめる。
3. 確かめた値だけを設定に書く。次は、`typ` が `JWT`、スコープが `scp`、宛先が API のクライアント ID になる IdP の例である。

```yaml
listen: 127.0.0.1:8090
identity_provider:
  issuer: https://idp.example.com/tenant/v2.0
  token_types: [JWT]
  signing_algorithms: [RS256]
  scope_claim: scp
upstreams:
  - resource: https://mcp.example.com/mcp
    audience: 11111111-1111-4111-8111-111111111111
    scopes: [docs.read, docs.write]
    upstream: http://127.0.0.1:3001/
    rules:
      tools:
        search_documents:
          scopes: [docs.read]
```

`typ` を載せない IdP では、`token_types` に `none` と書く。
`issuer` は、Discovery の `issuer` と末尾の `/` まで同じ値にする。異なると、すべての呼び出しが 503 になる。

4. 起動の後、スコープの足りないトークンで 403、同じ IdP の ID トークンで 401 になることを確かめる。

割当の取り消しと利用者の停止は、発行済みのトークンが切れるまで反映されない。
反映の遅れの上限は IdP のアクセストークンの有効期間で決まるので、IdP の側で短くする。

## 管理画面で上流を管理する

上流と規則を設定ファイルではなく、ゲートウェイ自身の DB と管理画面で管理する。
管理画面は、上流を「MCP サーバー」、集約を「仮想 MCP サーバー」と呼ぶ（[管理画面の用語](../modules/mcp-gateway/features/management.md#管理画面の用語)）。
振る舞いは [MCP Gateway の管理](../modules/mcp-gateway/features/management.md)が定める。

### 導入する

1. ゲートウェイ専用の空の PostgreSQL のデータベースを作り、次の順にスキーマを適用する。
   IdMagic の DB と、設定ファイルの構成の `upstream_oauth` で使っている DB には適用しない。

   ```sh
   cat mcpgateway/internal/upstreamoauth/selfhost/schema.sql mcpgateway/internal/upstreamoauth/selfhost/connectors.sql mcpgateway/schema.sql \
     | psql --single-transaction --set ON_ERROR_STOP=1 "$GATEWAY_DATABASE_URL"
   ```

2. `mise run generate-data-master-keyset` で鍵セットを作るか、OpenBao Transit を用意する。
3. テナントごとに、IdP へ機密クライアントを登録する。
   クライアント認証は `client_secret_basic`、許可する流れは認可コードと PKCE とし、次の二つをリダイレクト URI にする。
   - `https://gateway.example.com/t/<テナント>/admin/login/callback`
   - `https://gateway.example.com/t/<テナント>/connections/login/callback`
4. 管理者のグループかロールを ID トークンのクレームに載せるよう、IdP を設定する。
5. [本人を表すクレームを選ぶ](#本人を表すクレームを選ぶ)。
6. 設定ファイルを書き、全台に同じファイル、DB、鍵を渡して起動する。

   ```yaml
   listen: 127.0.0.1:8090
   management:
     public_url: https://gateway.example.com
     database_url_file: /run/secrets/gateway-database-url
     keyset_file: /run/secrets/gateway-keyset.json
     tenants:
       - name: acme
         identity_provider:
           issuer: https://idp.example.com/tenant/v2.0
           token_types: [JWT]
           scope_claim: scp
           subject_claim: oid
         private_networks: [10.20.0.0/16]
         login:
           client_id: 22222222-2222-4222-8222-222222222222
           client_secret_file: /run/secrets/acme-login-secret
           scopes: [openid, profile]
           subject_claim: oid
           admin_claim: roles
           admin_values: [GatewayAdmin]
   ```

7. 前段から、`/t/` と `/.well-known/oauth-protected-resource/t/` の経路を変えずにゲートウェイへ渡す。
8. `https://gateway.example.com/t/acme/admin` を開き、管理者がログインできることと、管理者でない利用者が 403 になることを確かめる。
9. 管理画面で MCP サーバーを登録し、詳細に示された URL を、IdP の API の宛先と MCP クライアントの接続先に使う。
   IdP が別の宛先を発行するなら、MCP サーバーの「オーディエンス」にその値を書く。

IdMagic のテナントでは、公開 URL を `resource` とする MCP サーバーを IdMagic に登録する。
集約も、その公開 URL とスコープの和を持つ一つの MCP サーバーとして登録し、利用者とエージェントに割り当てる。

管理者を表すクレームには `roles` を使える。ゲートウェイのログイン用のアプリケーションの[属性の公開](../modules/claim-mapping/features/issuance.md)で `roles` を ID トークンに載せ、`login.admin_claim` を `roles`、`login.admin_values` を管理者のロールにする。

外部サービスの接続を使うなら、SSF のストリームの配送先と audience を `https://gateway.example.com/t/<テナント>/connections/security-events` にする。

`private_networks` には、そのテナントの上流がある範囲だけを書く。
ゲートウェイの DB、`metrics_listen`、クラウドのメタデータのアドレス（`169.254.169.254` など）を含めない。
互いに信頼しない組織には、オリジンを共有させず、別の配置を用意する。

### マネージド型としてテナントへ提供する

IdMagic の運用者が、この管理の構成を IdMagic の API とは別に配置し、一つの配置を複数のテナントで共用する。

1. ゲートウェイ専用の公開ホスト、DB、鍵を用意する。IdMagic の公開ホスト、DB、DEK の鍵を共用しない。
2. `management.tenants` に、提供するテナントを IdMagic の realm ごとに一つずつ書く。

   ```yaml
   management:
     public_url: https://mcp-gateway.example.com
     database_url_file: /run/secrets/gateway-database-url
     keyset_file: /run/secrets/gateway-keyset.json
     max_concurrent_requests: 64
     tenants:
       - name: acme
         max_concurrent_requests: 8
         max_requests_per_minute: 60
         idmagic:
           realm_url: https://idp.example.com/realms/acme
           client_id: 33333333-3333-4333-8333-333333333333
           client_secret_file: /run/secrets/acme-gateway-secret
         login:
           client_id: 44444444-4444-4444-8444-444444444444
           client_secret_file: /run/secrets/acme-login-secret
           admin_claim: roles
           admin_values: [admin]
   ```

3. テナントの同時の要求の上限を、台の全体の上限より小さくする。一つのテナントが上限に達しても、ほかのテナントの中継が続く（REQ-MCPGATEWAY-040）。
4. `private_networks` を書かない。テナントの管理者に、運用者の内部のネットワークへ中継させないためである。
5. ゲートウェイを全台止めた状態で、IdMagic のログイン、トークンの発行、管理コンソールが動くことを確かめる。
6. IdMagic とは別に、次の表の項目を監視し、[専用 DB のバックアップ](backup-restore-dr.md#mcp-gateway-の専用-db)を取る。

| 監視する値 | 見る理由 |
| --- | --- |
| `mcp_gateway_requests_total` の `unavailable` と `upstream_failed` の割合 | IdMagic、DB、上流への経路の障害を見分ける |
| `mcp_gateway_evaluation_duration_seconds` | 承認の API の遅れを見る |
| ゲートウェイの DB の接続数と容量 | 設定のバージョンを確かめられない間は、すべての要求を拒否する |
| 監査ログの `reasons` の `tenant_busy`、`too_many_requests`、`gateway_busy` | 上限に達したテナントか台を見つけ、上限か台数を見直す |

テナントの追加と削除、IdP の変更は、設定ファイルを直して全台を再起動する。

### 本人を表すクレームを選ぶ

外部サービスの接続は、ID トークンとアクセストークンの両方から、同じ本人を選べなければ使えない。

1. 同じ利用者の ID トークンとアクセストークンを一つずつ復号する。
2. 両方に同じ値で現れ、変わらず、別の利用者へ再び割り当てられないクレームを選ぶ。メールアドレスとログイン名は選ばない。
3. ID トークンのクレーム名を `login.subject_claim` に、アクセストークンのクレーム名を `identity_provider.subject_claim` に書く。

| IdP | `login.subject_claim` | `identity_provider.subject_claim` |
| --- | --- | --- |
| Entra ID | `oid`（`profile` スコープが要る） | `oid` |
| Okta | `sub` | `uid` |

運用を始めた後にクレームを変えると、それまでの接続は使われなくなる。
変える前に、管理画面で接続を削除する。

### 利用者を無効にしたとき

別の IdP は、利用者の無効化をゲートウェイへ知らせない。
IdP で利用者を無効にした後、管理画面の「接続済みアカウント」でその利用者のすべての接続を削除する。
削除するまで、発行済みのアクセストークンの期限の間は接続を使える。
削除の前から開いている接続画面のセッションは最長 1 時間残るので、1 時間後に一覧をもう一度確かめる。

### バックアップと復元

DB には上流、規則、集約、コネクタ、暗号化した資格情報、本人を表すクレームの値がある。
手順は[バックアップ、復元、災害復旧](backup-restore-dr.md#mcp-gateway-の専用-db)に従う。

### 設定ファイルの構成との切り替え

二つの構成の間で、上流、規則、接続を自動では移さない。
切り替えるときは、公開 URL が変わるので IdP の宛先と MCP クライアントの接続先も変え、利用者に外部サービスへ接続し直させる。
切り替えの前の構成の DB と設定ファイルは、確認が終わるまで残す。

## 監査ログと評価の記録の突き合わせ

ゲートウェイは要求ごとに、`kind` が `mcp_gateway_request` の 1 行を標準出力へ書く（REQ-MCPGATEWAY-006）。
人の承認を求めた呼び出しの主体と Agent は、IdMagic の `ResourceAccessEvaluated` と相関して確かめる。

1. ゲートウェイの行の `evaluation_request_id` を控える。行の `correlation_id` は、MCP クライアントへの応答と上流への要求の `X-Request-ID` と同じ値である。
2. 管理画面の「監査イベント」で `ResourceAccessEvaluated` を開き、`requestId` が控えた値と一致する記録を探す。
3. 記録の `userId`、`agentId`、`actorChain` が呼び出した主体である。

`evaluation_request_id` が空の行は、評価まで届かなかったか評価できなかった要求で、IdMagic に対応する記録はない。

ゲートウェイの結果と、MCP サーバー側で調べることは次のとおりである。

| 結果 | 意味 | MCP サーバーへの到達 |
| --- | --- | --- |
| `forwarded` | 許可され、上流が応答した | 届いた |
| `permitted` | `envoy_ext_authz` で許可を返したか、REST の準備操作と一覧に手元で応答した | Envoy の構成なら上流の結果を Envoy のログで確かめる。REST の準備操作と一覧は上流へ届かない |
| `denied`、`unauthenticated`、`invalid`、`input_required` | 拒否、トークンの不備、解釈できない要求、人の承認待ち | 届いていない |
| `unavailable` | 評価か下流のトークンの交換ができなかった | 届いていない |
| `upstream_failed` | 許可した要求の上流との通信が失敗し、502 を返した | 接続の前に失敗したなら届いていない。途中で切れた場合は届いた可能性があるので、MCP サーバーのログで確かめる |
| `approval_outcome_unknown` | 承認した操作の転送の後で通信が失敗した | 不明。MCP サーバーで実行の有無を確かめ、確かめる前に新たな承認で再実行しない |

指標は `metrics_listen` の `GET /metrics` で、`mcp_gateway_requests_total` と `mcp_gateway_evaluation_duration_seconds` を公開する。

## 障害時の対応

| 症状 | 原因の候補 | 対応 |
| --- | --- | --- |
| ゲートウェイが起動しない | 設定の誤り。標準エラーに項目名を含む理由が出る | 理由の項目を[設定](../modules/mcp-gateway/features/runtime.md#設定)に合わせて直す。`resource` と `idmagic.realm_url` は `https://` か、ループバック宛ての `http://` だけを、`downstream.resource` は `https://` だけを受け付ける |
| すべての呼び出しが 503 になり、結果が `unavailable` で理由が `evaluation_failed` | IdMagic へ届かない、IdMagic の CA を検証できない、Gateway のクライアントの資格情報が無効、評価の流量制限 | 同じ相関 ID の `evaluation failed` の行の `error` に、接続の失敗か IdMagic の状態コード（資格情報の無効なら 401、流量制限なら 429）が出る。realm の URL への HTTPS の到達、`idmagic.ca_file`、シークレットのファイルとクライアントの状態を確かめる。上流へは届かないので、復旧後に MCP クライアントが再送する |
| 理由が `token_exchange_failed` | 接続先の登録に交換先がない、`downstream.resource` が登録の交換先と異なる、接続先の `client_id` が Gateway のクライアントでない、操作が人の承認を求める | 接続先の編集画面の「MCP Gateway との連携」と、[下流のトークンへの差し替え](#下流のトークンへの差し替え)の 1 と 3 を確かめる。承認を求める操作は交換で転送できない |
| 結果が `upstream_failed` で 502 | 上流が止まっている、`upstream` の誤り | 上流を復旧する。ゲートウェイは再送しない |
| MCP クライアントが保護リソースのメタデータを拒否する | 接続先の URI、設定の `resource`、MCP クライアントの接続 URL が末尾まで一致しない | 三つを同じ値に揃える。前段で経路を書き換えていないかも確かめる |
| 管理の構成で、一つのテナントの呼び出しだけが 503 になる | 起動時の設定を変え、保存済みの設定が検証を通らなくなった。`gateway settings are unavailable` の行の `error` に理由が出る | 起動時の設定を戻すか、管理画面で理由の項目を直して保存する |
| 管理の構成で、すべての呼び出しが 503 になる | DB へ届かない | DB を復旧する。設定のバージョンを確かめられない間は、古い規則で続けない |
| 管理画面で登録した上流だけが 502 になる | 上流のアドレスが公開されておらず、`private_networks` にもない | 上流の範囲をテナントの `private_networks` に足し、全台を再起動する |
| 公開 URL へ 404 が返る | 前段がゲートウェイへ渡す経路が `resource` の経路と違う、`envoy_ext_authz` でクエリを付けた | 前段の転送の設定を直す |
| ブラウザーのクライアントだけ 403 になる | `Origin` が `allowed_origins` にない | 値を足して再起動する |
| すべての呼び出しが 401 になる | トークンの宛先（`aud`）が `resource` と違う、IdMagic の発行者が Discovery の `issuer` と違う、DPoP の証明の `htu` が `resource` と違う | トークンの `aud` と `iss` を確かめ、MCP クライアントの接続 URL を `resource` に揃える |
| すべての呼び出しが 503 になり、理由が `token_verification_unavailable` | Discovery か `jwks_uri` へ届かない、`jwks_uri` が `https` でない | 同じ相関 ID の `token verification unavailable` の行の `error` を確かめる。`jwks_uri` はループバック以外では `https` に限る |
| ツールが 403 で、`WWW-Authenticate` に `insufficient_scope` がある | トークンが必要なスコープを持たない | 応答の `scope` と割当の範囲を比べ、広げた後ならトークンを取り直させる。`rules` に `scopes` を書き忘れたツールは、上流の `scopes` のすべてを求める |
| 承認の後の再送が拒否され、理由が `request_state_invalid` | クライアントシークレットを更新した、台ごとにシークレットが違う | 承認を待つ要求は最初から呼び直させる。複数台は同じシークレットで同時に再起動する |
| 割り当てたツールが 403 になる | 規則の条件、トークンのスコープ、承認 | ゲートウェイの監査ログの `reasons` を確かめる。承認を求める操作なら `ResourceAccessEvaluated` の記録の理由も確かめる |
| 一つのテナントの呼び出しが 429 になる | テナントの同時の要求か、公開パスの回数の上限 | `Retry-After` を待って呼び直させる。常に達するなら `max_concurrent_requests` か `max_requests_per_minute` を見直す |

クライアントシークレットを更新するときは、新しいシークレットのファイルを置いてから全台を再起動する。
古いシークレットで動く台が残る間、その台の評価は `evaluation_failed` で 503 になる。
