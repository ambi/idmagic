# MCP Gateway の実行環境

## 概要

この文書は、改修していない MCP サーバーの手前で `tools/call` を実行前に認可する実行単位 `idmagic-mcp-gateway` の仕様である。

| 項目 | 内容 |
| --- | --- |
| 責務 | MCP の要求の解釈、トークンと DPoP の証明の手元の検証、ツールに必要なスコープによる判定、評価する操作の選択、[Gateway の規則](#gateway-の規則)の評価と上限の数え上げ、[リソースアクセスの評価](../../oauth2/features/resource-access.md)の呼び出し、許可した要求の転送、監査ログと指標 |
| 行為者 | ゲートウェイを配置する運用者、MCP クライアント、McpGateway |
| 扱わないもの | トークンの発行、割当、主体の判定と、承認の起票と使用は OAuth2 と AccessControl が扱う。Envoy の `ext_proc` と Envoy の構成での一覧の絞り込みと下流向けのトークンの差し替え、業務処理の成功と結果の回収、mTLS に束縛したトークン |

ゲートウェイは単体のバイナリである。
上流と規則は設定ファイルから読むか、[管理の構成](management.md)で自身の DB から読む。
この文書の要求の解釈、判定、転送は、どちらの構成にも適用する。

永続の状態は、管理の構成と上流 OAuth を使う構成だけが、ゲートウェイ専用の DB に持つ。
IdMagic または設定した IdP の公開鍵、使用済みの DPoP の証明の `jti`、上限の回数だけをプロセスのメモリーに持つ。

対象は [MCP の 2026-07-28 バージョン](https://modelcontextprotocol.io/specification/2026-07-28/basic/transports/streamable-http)の Streamable HTTP と、従来のバージョンの 2025-11-25 と 2025-06-18 の Streamable HTTP である。
従来のバージョンの扱いは [REQ-MCPGATEWAY-042](#req-mcpgateway-042-従来のバージョンの要求は同じ判定を通し変えずに上流へ送る) に示す。

配置、IdMagic 側の準備、障害時の運用の手順は [MCP ゲートウェイの導入と運用](../../../runbooks/mcp-gateway.md)が扱う。

## モデル

### 設定

ゲートウェイは、起動の引数で与えた YAML の設定ファイルと、そこから参照するシークレットのファイルだけを読み、環境変数を読まない。

| 項目 | 内容 | デフォルト値 |
| --- | --- | --- |
| `mode` | `proxy` は自分で上流へ転送する。`envoy_ext_authz` は Envoy の判定の入口になり、転送しない | `proxy` |
| `listen` | MCP クライアントか Envoy を受ける待ち受けのアドレス | 必須 |
| `metrics_listen` | 指標を公開する待ち受けのアドレス | なし（公開しない） |
| `management` | 上流と規則を自身の DB で管理する構成の設定。[起動時の設定](management.md#起動時の設定)に従い、`upstreams`、`idmagic`、`identity_provider`、`upstream_oauth` と併せて書けない | なし |
| `upstreams` | 上流の一覧。1〜50 件で、各項目は次の表の項目を持つ | `management` がなければ必須 |
| `idmagic` | IdMagic とつなぐ構成の設定。`identity_provider` とはどちらか一方だけを書く | なし |
| `idmagic.realm_url` | テナントの realm の URL。`https://` か、ループバックのホストへの `http://` | `idmagic` では必須 |
| `idmagic.ca_file` | IdMagic のサーバーの証明書を検証する CA の PEM。省くと OS の信頼する CA を使う | なし |
| `idmagic.client_id` | 登録に束縛した機密クライアントの ID | 承認または上流交換を使う場合は必須 |
| `idmagic.client_secret_file` | クライアントシークレットを置いたファイル。末尾の改行を除いて使う | 承認または上流交換を使う場合は必須 |
| `idmagic.timeout` | 承認の API、上流交換、公開鍵の取得の上限 | `5s` |
| `identity_provider` | IdMagic 以外の IdP とつなぐ構成の設定。[別の IdP のトークン](#別の-idp-のトークン)に従う | なし |
| `allowed_origins` | 受け入れる `Origin` の値の一覧 | なし |
| `max_body_bytes` | 要求の本文の上限 | `4194304` |

`upstreams` の各項目は、一つの MCP サーバーとその接続先を表す。
IdMagic の接続先の登録と、`resource` で対応する。

| 項目 | 内容 | デフォルト値 |
| --- | --- | --- |
| `resource` | 上流の接続先の `resource` と同じ、この上流の公開 URL。経路がこの上流の MCP の入口になる | 必須 |
| `upstream` | 保護する MCP サーバーの入口、または REST API の固定の HTTPS 基底 URL | `proxy` では必須。`envoy_ext_authz` では指定できない |
| `rest` | OpenAPI の文書と公開する操作。[REST 操作の公開](#rest-操作の公開)に従う | なし（MCP 上流） |
| `downstream.resource` | 下流へ渡すトークンの宛先で、IdMagic の接続先に登録した交換先（[REQ-OAUTH2-143](../../oauth2/features/admin-access.md)）。指定すると転送ごとにトークンを差し替える | なし（資格情報を除いて転送する） |
| `downstream.dpop_key_file` | 下流のトークンを束縛する P-256 の秘密鍵の PEM。`downstream.resource` を指定すると必須 | なし |
| `scopes` | 上流の接続先に登録したスコープの一覧。IdMagic の登録と同じ値を書き、登録にスコープがなければ `[]` と書く | 必須 |
| `rules` | ツールごとに必要なスコープと規則。形は[Gateway の規則](#gateway-の規則)にある | なし（すべてのツールに `scopes` のすべてを求め、ほかの規則を適用しない） |
| `audience` | トークンの `aud` に求める値。`identity_provider` の構成でだけ書ける | `resource` |

### 別の IdP のトークン

`identity_provider` は、IdMagic 以外の OpenID の IdP が発行した JWT のアクセストークンを受け付ける条件を決める。
署名、発行者、宛先、期限の検証は省けない。

| 項目 | 内容 | デフォルト値 |
| --- | --- | --- |
| `issuer` | IdP の発行者の `https://` の URL。トークンの `iss` と Discovery の `issuer` に、末尾の `/` を含めて一致する値を書く | 必須 |
| `ca_file` | IdP の証明書を検証する CA の PEM。省くと OS の信頼する CA を使う | なし |
| `timeout` | Discovery と公開鍵の取得の上限 | `5s` |
| `token_types` | 受け付ける JOSE ヘッダーの `typ` の一覧。`at+jwt`、`JWT`、`none`（`typ` を持たない）から選ぶ | `[at+jwt]` |
| `signing_algorithms` | 受け付ける署名の方式の一覧。`RS256`、`PS256`、`ES256` から選ぶ | `[RS256]` |
| `scope_claim` | スコープを読むクレーム。`scope` か `scp` | `scope` |

IdMagic の拡張とクレームを使う機能は、この構成では使えない。

| 使えない設定 | 理由 |
| --- | --- |
| `require_approval`、`require_approval_when` | 人の承認は IdMagic の承認の API が行う |
| `by` に `agent` を含む `limits` | Agent を表す標準のクレームがない |
| `downstream`、`upstream_oauth`、`connector_id`、`rest` | IdMagic のトークン交換か、IdMagic へのログインと失効の通知を使う |

### 評価する操作

ゲートウェイは、`tools/call` を `idmagic_mcp_operation`／`invoke`／ツール名の操作として評価する。
`server/discover`、`initialize`、`notifications/initialized`、`ping`、`tools/list` と、従来のバージョンの通知の `notifications/cancelled` は、`idmagic_mcp_method`／`access`／方法名の操作として評価する。

誰にどのスコープを許すかは、IdMagic の割当が決めてトークンに載せる（[REQ-OAUTH2-124](../../oauth2/features/token.md#req-oauth2-124-接続先宛てのトークンは要求したスコープを主体と行為者の現在の割当に絞って発行する)）。どのツールにどのスコープが必要かは、Gateway の規則が決める。

### Gateway の規則

規則は、ツールごとに必要なスコープを決め、スコープを満たした呼び出しに、引数による拒否、人の承認、回数の上限を加える。
設定ファイルの `rules` か、管理の構成の上流の設定に置き、どちらも同じ形と同じ評価を使う。

```yaml
rules:
  tools:
    search_payments:
      scopes: [payments.read]
    send_payment:
      scopes: [payments.write]
      deny_when: 'arguments.amount > 100000.0'
      require_approval_when: 'arguments.amount > 10000.0'
      limits:
        - { by: [user], max_requests: 10, window_seconds: 3600 }
    delete_repository:
      scopes: [repositories.delete]
      require_approval: true
```

| 項目 | 内容 |
| --- | --- |
| `tools` | ツール名から、そのツールの規則への対応。ツール名は 1 文字以上 128 文字以下 |
| `scopes` | ツールの呼び出しに必要なスコープ。1〜100 個で、上流の `scopes` に含まれるものだけを書ける。省くと、上流の `scopes` のすべてを求める |
| `deny_when` | 真なら拒否する [CEL](https://cel.dev/) の式。`require_approval_when` より優先する |
| `require_approval_when` | 真なら人の承認を求める CEL の式 |
| `require_approval` | `true` なら常に人の承認を求める。`require_approval_when` と併用できない |
| `limits` | 許可した呼び出しの回数の固定窓の上限。ゲートウェイが[回数の上限](#回数の上限)に従って数える。8 個まで。各要素は `by`（`agent` と `user` の部分集合）、`max_requests`（1 以上 10 億以下）、`window_seconds`（1 以上 2592000 以下）を持つ |

式は Unicode のコードポイント数で 1024 文字以下とし、次の変数を読んで真偽値を返す。

| 変数 | 内容 |
| --- | --- |
| `tool` | 呼ばれたツール名 |
| `arguments` | `params.arguments` の JSON オブジェクト。省略時は空のオブジェクト。数は `double` になる |
| `now` | 評価の時刻の `timestamp` |

| `require_approval` | `deny_when` | `require_approval_when` | 結果 |
| --- | --- | --- | --- |
| 問わない | 真 | 問わない | 拒否 |
| 問わない | 評価不能 | 問わない | 評価不能 |
| 真 | 偽か省略 | 省略 | 承認要求 |
| 偽か省略 | 偽か省略 | 真 | 承認要求 |
| 偽か省略 | 偽か省略 | 評価不能 | 評価不能 |
| 偽か省略 | 偽か省略 | 偽か省略 | 許可 |

ツールの呼び出しには、必要なスコープのすべてを求める。
規則にないツールと、`scopes` を省いたツールは、必要なスコープが決まっていないツールである。

| 上流の `scopes` | ツールの `scopes` | 呼び出しに求めるスコープ |
| --- | --- | --- |
| `docs.read`、`docs.write` | `docs.read` | `docs.read` |
| `docs.read`、`docs.write` | 省略 | `docs.read` と `docs.write` の両方 |
| `[]` | 省略 | なし（有効なトークンだけを求める） |

規則の版は、規則全体を正規化した JSON の SHA-256 の 16 進表現である。
書き方だけが違う同じ内容の規則は、同じ版になる。

### 回数の上限

規則の `limits` は、そのツールの呼び出しを許可する回数を固定窓で抑える。
数えるのは、ゲートウェイがほかのすべての判定を通して転送しようとした呼び出しであり、上流が実行した数ではない。
上流が失敗した呼び出しも一回に数える。

回数は、ツール名、上限の `by` の集合、`window_seconds`、`by` の単位の値の組ごとに持ち、規則の版を含めない。
`by` を省いた上限は、そのツールの全体で一つの回数を持つ。

流量と総回数は窓の長さの違いであり、たとえば 1 秒の窓で 10 回と 1 日の窓で 1000 回を併せて宣言できる。

`by` の単位の値は、ゲートウェイが検証したトークンのクレームから導く。

| `by` の単位 | `principal_type` が `agent` | それ以外 |
| --- | --- | --- |
| `agent` | `agent_id` | `agent_id`、なければ `agent_chain` の先頭。どちらもなければ値がない |
| `user` | 値がない | `sub` |

単位の値がない呼び出しには、その上限を適用しない。

上限は宣言の順序によらず、`by` の単位の多いものから、同じなら窓の短いものから順に数え、超えた上限で止める。
超えた呼び出しは、超えた上限を含め、止めるまでに数えた上限の回数を減らし、戻さない。
このため、窓の中で `max_requests` を上げても、それまでに拒否した呼び出しの分は回数に残る。
狭い単位と短い窓を先に数えるので、暴走した Agent が共有の回数と長い窓の回数を使い切りにくい。

窓は、その組の最初の呼び出しを数えた時刻から `window_seconds` の間である。
回数は配置ごとに持つ。
セルフホスト型はプロセスのメモリーで数え、再起動で回数を失い、複数台の間で共有しない。
複数台で動かす運用者は、上限を台数で割って設定する。
共有しないのは最初の実装の範囲を絞るためであり（[ADR-ARCH-008](../../../design/architecture/decisions.md#adr-arch-008)）、Envoy の Rate Limit サービスなどの共有の保存先を後から任意の設定として足せる。

### 公開 URL と登録の関係

MCP クライアントは上流の `resource` を宛先としてトークンを取得し、DPoP の証明の `htu` に `resource` を書く。
ゲートウェイは、要求の経路から上流を決め（[REQ-MCPGATEWAY-022](#req-mcpgateway-022-ゲートウェイは要求の経路から上流を決めどの上流にも当たらない要求を評価しない)）、承認の API への要求の `resource` にその上流の `resource`、`htm` に `POST`、`htu` に `resource` を渡す。

このため `htu` は常に上流の接続先の `resource` の配下であり、前段のプロキシで内部の URL が変わっても値は変わらない。

## 操作

### 要求の執行

#### REQ-MCPGATEWAY-001 設定の誤りでは起動せず、シークレットをログへ出さない

- 必須の項目がないか、未知のキーがあるか、上流の `resource`、`upstream`、`realm_url` の URL が不正な場合、McpGateway は、起動せず、標準エラーへ理由を出して 0 以外で終了する。
- `realm_url` か上流の `resource` が、`https://` でも、ループバックのホスト（`localhost`、`127.0.0.0/8`、`::1`）への `http://` でもない場合、McpGateway は、起動しない。
- `upstreams` が空か 51 件以上であるか、二つの上流の `resource` の経路が同じであるか、一方の経路がもう一方の経路の `/` 区切りの前方にある場合、McpGateway は、起動しない。
- `mode` が `proxy` と `envoy_ext_authz` のどちらでもないか、`mode` が `envoy_ext_authz` で `upstream` を持つ場合、McpGateway は、起動しない。
- `downstream.resource` が `https://` の URL でないか、`downstream.dpop_key_file` を P-256 の秘密鍵として読めないか、`mode` が `envoy_ext_authz` で `downstream` を持つ場合、McpGateway は、起動しない。
- 上流の `rules` が [REQ-MCPGATEWAY-016](#req-mcpgateway-016-規則は検証を通ったものだけを使い版は内容から決まる) の検証を通らない場合、McpGateway は、起動しない。
- 承認の規則か `downstream` があり、`idmagic.client_id` か `idmagic.client_secret_file` がない場合、McpGateway は、起動しない。
- 上流の `scopes` を省いたか、`scopes` が重複か RFC 6749 のスコープの文字以外を含む場合、McpGateway は、起動しない。
- ログと指標を書くとき、McpGateway は、提示されたトークン、DPoP の証明、クライアントシークレット、ツールの引数を含めない。
- **判断**：`resource` にも `https://` を求める。トークンの宛先と DPoP の `htu` になる値であり、TLS を前段で終端しても利用者から見える URL は `https://` である。
- **判断**：ループバックのホストへの HTTP は認める。通信が端末の外へ出ないので、手元の開発で証明書を用意させない。宛先だけで決め、緩める設定は持たないので、本番の構成で誤って有効になることがない。

#### REQ-MCPGATEWAY-022 ゲートウェイは要求の経路から上流を決め、どの上流にも当たらない要求を評価しない

- 要求を受けたとき、McpGateway は、要求の経路と一致する `resource` の経路を持つ上流を選び、その上流の `upstream`、`downstream`、`rules` で以降の検査、評価、転送を行う。
- 要求の経路がどの上流の `resource` の経路とも一致しない場合、McpGateway は、保護リソースのメタデータを除いて 404 を返し、評価せず、どの上流へも送らない。
- `envoy_ext_authz` で判定を求められたとき、McpGateway は、Envoy が渡した元の要求の経路で上流を選ぶ。
- 一つの上流の評価、交換、転送が失敗したとき、McpGateway は、ほかの上流への要求を変わらず処理する。
- **判断**：上流を経路で選ぶ。MCP クライアントは上流ごとの公開 URL へ接続し、トークンの `aud` も上流ごとに異なるので、経路のほかに上流を選ぶ手がかりは要らない。経路の前方一致を起動時に拒否するのは、一致を最長一致の規則に頼らせないためである。

#### REQ-MCPGATEWAY-002 解釈できない要求は評価せず上流へ送らない

- `POST` 以外の方法を受けたとき、McpGateway は、405 と `Allow: POST` を返す。
- `Origin` があり `allowed_origins` にない場合、McpGateway は、403 を返す。
- `Content-Type` が `application/json` でないか、`Content-Encoding` が `identity` 以外の場合、McpGateway は、415 を返す。
- 本文が `max_body_bytes` を超える場合、McpGateway は、413 を返す。
- 本文が UTF-8 の JSON として不正か、後続のデータを持つ場合、McpGateway は、400 と JSON-RPC の `-32700` を返す。
- 本文が配列（JSON-RPC のバッチ）であるか、`jsonrpc` が `2.0` でないか、従来のバージョンの通知でないのに文字列か数の `id` がないか、文字列の `method` がないか、`params` がオブジェクトでない場合、McpGateway は、400 と JSON-RPC の `-32600` を返す。
- 本文のどの階層のオブジェクトでも、大文字と小文字を区別せずに同じになるキーが複数ある場合、McpGateway は、400 と JSON-RPC の `-32600` を返す。
- 従来のバージョンでない要求で、`MCP-Protocol-Version`、`Mcp-Method`、`Mcp-Name` のヘッダーが必要なのにないか、複数あるか、本文の値と一致しない場合、McpGateway は、400 と JSON-RPC の `-32020` を返す。
- `Mcp-Name` が `=?base64?...?=` の形の場合、McpGateway は、復号した値を本文と比べる。
- `params._meta` の `io.modelcontextprotocol/protocolVersion` が `2026-07-28` でない場合、McpGateway は、400、JSON-RPC の `-32022`、`supported` に `2026-07-28`、`2025-11-25`、`2025-06-18` を持つ `data` を返す。
- 従来のバージョンでない要求が[評価する操作](#評価する操作)のどの方法でもない場合、McpGateway は、404 と JSON-RPC の `-32601` を返す。
- この要件のどれかで拒否した場合、McpGateway は、評価を呼ばず、上流へ送らない。
- **判断**：バッチを通さない。受け付けるどのバージョンも、一つの本文に一つのメッセージだけを許す。
- **判断**：キーの重複を拒否する。JSON の実装ごとに先勝ちと後勝ち、大文字と小文字の扱いが異なり、ゲートウェイと上流で別の方法やツール名に読まれると許可の取り違えになる。
- **例**：EX-MCPGATEWAY-002-01

#### REQ-MCPGATEWAY-042 従来のバージョンの要求は同じ判定を通し、変えずに上流へ送る

- `params._meta` に `io.modelcontextprotocol/protocolVersion` がなく、`MCP-Protocol-Version` のヘッダーがないか、一つだけあって `2026-07-28` でない要求を受けたとき、McpGateway は、従来のバージョンの要求として扱う。
- 従来のバージョンの `MCP-Protocol-Version` のヘッダーか、`initialize` の `params.protocolVersion` が `2025-11-25` でも `2025-06-18` でもない場合、McpGateway は、REQ-MCPGATEWAY-002 と同じ `-32022` を返す。
- 従来のバージョンの `initialize` の `params.protocolVersion` が文字列でないか、`MCP-Protocol-Version` のヘッダーと異なる場合、McpGateway は、400 と JSON-RPC の `-32020` を返す。
- 従来のバージョンの要求が `Mcp-Method` か `Mcp-Name` のヘッダーを持つ場合、McpGateway は、複数あるか本文の値と一致しなければ、400 と JSON-RPC の `-32020` を返す。
- 従来のバージョンの、`id` がなく `notifications/` で始まる方法の本文を受けたとき、McpGateway は、通知として扱う。
- 従来のバージョンの要求を受けたとき、McpGateway は、2026-07-28 の要求と同じトークンの検証、スコープと規則の判定、承認、上限を適用し、許可した本文と `MCP-Protocol-Version`、`Mcp-Session-Id` のヘッダーを変えずに上流へ送る。
- 従来のバージョンの `tools/call` に人の承認が要る場合、McpGateway は、REQ-MCPGATEWAY-014 の URL を宣言しないクライアントと同じ応答を返す。
- `mode` が `proxy` で、従来のバージョンの要求が[評価する操作](#評価する操作)のどの方法でもない場合、McpGateway は、上流へ送らず、200 と JSON-RPC の `-32601` を返す。
- `mode` が `proxy` で、従来のバージョンの通知が[評価する操作](#評価する操作)のどの方法でもない場合、McpGateway は、上流へ送らず、本文のない 202 を返す。
- `mode` が `envoy_ext_authz` で、従来のバージョンの要求か通知が[評価する操作](#評価する操作)のどの方法でもない場合、McpGateway は、404 と JSON-RPC の `-32601` を返す。
- 従来のバージョンの `tools/list` に上流が 404 を返した場合、McpGateway は、上流の本文を返さず、本文のない 404 を返す。
- 上流へ送らずに答える構成で、従来のバージョンの `initialize` を許可したとき、McpGateway は、応答の `protocolVersion` に要求のバージョンを載せる。
- 上流へ送らずに答える構成で、従来のバージョンの通知を許可したとき、McpGateway は、本文のない 202 を返す。
- **判断**：要求を 2026-07-28 の形に作り直さない。判定した本文と上流が実行する本文を同じに保ち、従来のバージョンだけに対応する上流も使えるようにする。2026-07-28 だけに対応する上流は、従来のバージョンのクライアントから使えない。
- **判断**：設定なしで受け付ける。判定は本文の方法、ツール名、引数だけで決まり、バージョンで許可が変わらない。
- **判断**：2025-03-26 以前で始める接続を受け付けない。確かめた製品が使わず、バッチを含むからである。
- **判断**：`initialize` の後のヘッダーのない要求を拒否しない。仕様はヘッダーを求めるが、付けない主要な製品がある。バージョンは確かめられないが、判定は本文だけで決まるので、許可の範囲は変わらない。
- **判断**：知らない方法に 404 を返さない。従来のバージョンのクライアントは 404 をセッションの終わりと読み、接続をやり直す。Envoy は 200 を許可と読むので、`envoy_ext_authz` では 404 を保つ。
- **判断**：上流からクライアントへの要求（elicitation、sampling）への返答は通さない。返答は方法を持たず、REQ-MCPGATEWAY-002 の `-32600` になる。
- **例**：EX-MCPGATEWAY-042-01

#### REQ-MCPGATEWAY-003 ゲートウェイが許可した要求だけを上流へ送る

- REQ-MCPGATEWAY-018 のトークンと提示の証明の検証、REQ-MCPGATEWAY-019 のスコープの判定、REQ-MCPGATEWAY-017 の規則の判定を通った操作では、McpGateway は、REQ-MCPGATEWAY-021 の上限を超えなければ上流へ一回だけ転送する。
- 規則が人の承認を求める場合、McpGateway は、提示されたトークンと操作を `POST /resource-access/approval` に一回送る。承認の使用を確定した応答を受けた場合だけ、REQ-MCPGATEWAY-013 と REQ-MCPGATEWAY-014 に従って転送する。
- 承認が保留中の場合、McpGateway は、REQ-MCPGATEWAY-014 に従って利用者を承認へ導く。
- 承認の応答が不許可の場合、McpGateway は、上流へ送らない。トークンか証明の拒否では 401、スコープの不足では 403 と `insufficient_scope`、承認の不足では 403 と承認に求める明細、それ以外では 403 と JSON-RPC の `-32000` を返す。
- 承認の通信の失敗、200 以外、応答の解釈の失敗では、McpGateway は、503 と JSON-RPC の `-32002` を返し、上流へ送らない。429 の応答の `Retry-After` があれば引き継ぐ。
- 未承認か使用済みの承認の操作では、McpGateway は、実行を許可しない。
- **例**：EX-MCPGATEWAY-003-01、EX-MCPGATEWAY-003-02

#### REQ-MCPGATEWAY-013 承認した操作の転送は最大一回であり、結果不明でも再送しない

- 転送する `tools/call` を評価するとき、McpGateway は、要求ごとに暗号学的乱数で新しい `operation_key` を生成し、`arguments` 全体の JSON オブジェクトを `operation_parameters` に載せ、引数がなければ `{}` を載せる。
- `operation_parameters` が 64 KiB を超える場合、McpGateway は、403 と JSON-RPC の `-32000` を返し、評価も転送もしない。
- 承認した操作を許可されたとき、McpGateway は、IdMagic が承認の使用を不可分に記録した `approved_operation` の `replayed=false` の応答だけを転送に使う。
- `approved_operation` が相関の識別子、64 桁の SHA-256 の 16 進ダイジェスト、真偽値の `replayed` を持たない場合、McpGateway は、503 と JSON-RPC の `-32002` を返し、転送しない。
- 評価の理由が `approval_already_used` であるか、許可の `approved_operation.replayed` が真の場合、McpGateway は、403 と JSON-RPC の `-32004` を返し、上流へ送らない。
- 同じ承認による要求を再送されたか、複数のゲートウェイへ並行に送られた場合、McpGateway は、要求ごとの新しい鍵と IdMagic の共有する使用記録により、上流への転送を合計で最大一回にする。
- 承認の使用を記録した後に評価の応答や上流の応答を得られない場合、McpGateway は、使用を取り消さず、要求を自動で再試行しない。
- `mode` が `proxy` で、承認した操作の上流への転送が応答を返す前に通信で失敗した場合、McpGateway は、結果不明を表す 502 と JSON-RPC の `-32005` を返し、結果の確認前に新たな承認で再実行しないよう本文に示す。
- `mode` が `proxy` で、承認した操作の応答を返し始めた後に通信が失敗した場合、McpGateway は、接続を切り、結果不明を監査へ記録する。
- **判断**：MCP サーバーへ専用の冪等性の実装を要求しない。承認の消費後に未実行のまま止まる可能性と実行結果が不明になる可能性を受け入れ、成功を一回に保つ保証とは区別する。
- **判断**：本文や JSON-RPC の `id` を鍵にしない。同じ内容の新しい承認を実行でき、再送された要求には使用済みの承認を再発行しない。
- **判断**：使用記録は IdMagic の承認ストアに置く。ゲートウェイの再起動で使用を忘れず、複数台で同じ記録を共有する。本番の複数プロセスには PostgreSQL を使う。

#### REQ-MCPGATEWAY-014 URL の elicitation を宣言したクライアントには、承認を起票して人の承認へ導く

- `mode` が `proxy` で、転送する `tools/call` の `params._meta` の `io.modelcontextprotocol/clientCapabilities` の `elicitation` が `url` をオブジェクトで宣言するとき、McpGateway は、評価に `approval_start=true` を載せる。
- `url` を宣言しない要求か、`mode` が `envoy_ext_authz` の要求を評価するとき、McpGateway は、`approval_start` と `approval_request_id` を送らない。
- 評価が理由 `approval_pending` と `approval_request` を返したとき、McpGateway は、200、`Content-Type: application/json`、`resultType` が `input_required` の JSON-RPC の結果を返し、`inputRequests` の `idmagic_approval` に `mode` が `url`、`url` が `approval_uri`、承認を求める `message` の `elicitation/create` を、`requestState` に封緘した状態を載せ、上流へ送らない。
- 封緘した状態は、`igw1.` で始まり、承認リクエストの識別子、ツール名と引数の digest、承認リクエストの `expires_at` を AES-256-GCM で保護した値で、鍵は `idmagic.client_secret_file` のシークレットから HKDF-SHA256 で導き、関連データに `resource` を使う。
- `igw1.` で始まる `params.requestState` を受けたとき、McpGateway は、状態を開き、ツール名と引数の digest の一致を確かめ、評価に `approval_request_id` と `approval_start=true` を載せる。
- 状態を開けないか、digest が一致しない場合、McpGateway は、403 と JSON-RPC の `-32000` を返し、評価を呼ばず、上流へ送らない。
- 状態の期限を過ぎた場合、McpGateway は、`approval_request_id` を送らず、状態のない要求として評価する。
- `params.inputResponses.idmagic_approval.action` が `accept` でない場合、McpGateway は、403 と JSON-RPC の `-32000` を返し、評価を呼ばず、上流へ送らない。
- `igw1.` で始まらない `params.requestState` を受けたとき、McpGateway は、それを読まず、本文を変えずに扱う。
- 状態を伴う要求の許可を受けたとき、McpGateway は、本文から `params.requestState` と `params.inputResponses.idmagic_approval` を除き、ほかの項目と `arguments` の値を変えずに、REQ-MCPGATEWAY-013 の条件で上流へ一回だけ転送する。
- 評価が理由 `approval_denied` か `approval_request_limit_exceeded` を返したとき、McpGateway は、403 と JSON-RPC の `-32000` を返し、上流へ送らない。
- **判断**：URL を宣言しないクライアントには従来の 403 と明細を返す。CIBA を自分で呼ぶ Agent の経路を保ち、`-32021` で拒否しない。
- **判断**：状態に主体を入れない。ゲートウェイはトークンを検証せず、主体の一致は IdMagic が参照する評価で確かめる。
- **判断**：鍵をクライアントシークレットから導く。同じ登録の複数台のゲートウェイが設定を増やさずに同じ状態を開ける。シークレットを替えると保留中の状態は開けなくなり、利用者は承認をやり直す。
- **判断**：保留中の再送にも `inputRequests` を返す。省くとクライアントが即時に再送を繰り返す。
- **判断**：転送する本文から自分の状態を除く。上流が自分の発行していない状態を受け取らないようにする。

#### REQ-MCPGATEWAY-004 転送は提示された資格情報を上流へ渡さず、応答を逐次返す

- 上流へ転送するとき、McpGateway は、`Authorization`、`DPoP`、`Cookie` のヘッダーと URL のクエリを除く。
- `downstream` がないとき、McpGateway は、上流へ `Authorization` と `DPoP` を送らない。
- 上流の応答を受けたとき、McpGateway は、状態コード、ヘッダー、本文を変えずに返し、`text/event-stream` の各イベントをためずに書き出す。
- MCP クライアントが接続を閉じたとき、McpGateway は、上流への要求を取り消す。
- 上流へ接続できない場合、McpGateway は、502 と JSON-RPC の `-32003` を返し、再送しない。
- **判断**：トークンを渡さない。MCP の認可の仕様はトークンの素通しを禁じ、このトークンの宛先はゲートウェイの `resource` である。上流は、ゲートウェイからだけ到達できるように配置するか、`downstream` の鍵に束縛したトークンだけを受け付ける（[セキュリティ上の考慮](#セキュリティ上の考慮)）。
- **判断**：長く開く `subscriptions/listen` は開始時に一度だけ評価する。開いた後の権限の変更は既存の接続を切らない。

#### REQ-MCPGATEWAY-005 保護リソースのメタデータを公開する

- `/.well-known/oauth-protected-resource` の後に上流の `resource` の経路を続けた位置への `GET` を受けたとき、McpGateway は、評価を呼ばず、その上流の `resource`、`authorization_servers` に `idmagic.realm_url`、`scopes_supported` に上流の `scopes` を持つ JSON を 200 で返す。
- 上流が一つだけの間、`/.well-known/oauth-protected-resource` への `GET` を受けたとき、McpGateway は、その上流のメタデータを 200 で返す。
- 上流が二つ以上ある間、`/.well-known/oauth-protected-resource` への `GET` を受けたとき、McpGateway は、404 を返す。
- **判断**：`scopes_supported` に登録のすべてのスコープを載せる理由は [REQ-OAUTH2-126](../../oauth2/features/token.md#req-oauth2-126-接続先の保護リソースのメタデータは登録のスコープを広告する) にある。
- **判断**：改修しないサーバーはゲートウェイの `resource` を知らないので、RFC 9728 の文書はゲートウェイが返す。MCP クライアントはこの文書から認可サーバーを見つける。

#### REQ-MCPGATEWAY-006 要求ごとに監査ログと指標を残し、IdMagic の記録と相関できるようにする

- 要求を処理したとき、McpGateway は、標準出力へ JSON の 1 行で、種類 `mcp_gateway_request`、相関 ID、方法、ツール名、資源の型、関係、資源の識別子、結果、判断の理由、評価の応答の `X-Request-ID` を書く。
- 要求を受けたとき、McpGateway は、MCP クライアントの `X-Request-ID` を使わずに相関 ID を作り、評価と上流への要求と応答の `X-Request-ID` に載せる。
- 承認した操作の許可を得たとき、McpGateway は、監査ログに `approval_request_id` と `operation_digest` を載せ、引数と `operation_key` を載せない。
- 結果は、`forwarded`、`permitted`、`denied`、`unauthenticated`、`invalid`、`unavailable`、`upstream_failed`、`approval_outcome_unknown`、`input_required` のどれかにする。
- 承認を求める `InputRequiredResult` を返したとき、McpGateway は、結果を `input_required` にし、監査ログに `approval_request_id` を載せる。
- 承認した操作の上流との通信が失敗したとき、McpGateway は、結果を `approval_outcome_unknown` にする。
- ツール別の呼び出しを数えるとき、McpGateway は、`mcp_gateway_requests_total` のラベル `method`、`tool`、`outcome` を使い、`tool` を宣言したツール名か `unmapped` か空に限る。
- 承認の API の応答時間を測るとき、McpGateway は、`mcp_gateway_evaluation_duration_seconds` を使う。
- **判断**：主体と Agent の識別子を Gateway の監査ログに残さない。承認を求めた要求では、IdMagic の `ResourceAccessEvaluated` と承認の応答の `X-Request-ID` で突き合わせる。
- **判断**：指標のラベルを宣言した名前に限る。呼び出し元が決めるツール名で系列を増やさせない。

#### REQ-MCPGATEWAY-007 Envoy の `ext_authz` の入口は判定だけを返し、設定例は失敗時に通さない

- `mode` が `envoy_ext_authz` で許可の判断を得たとき、McpGateway は、本文のない 200、相関 ID の `X-Request-ID`、`x-envoy-auth-headers-to-remove: authorization, dpop, cookie` を返し、結果を `permitted` にして、自分では上流へ送らない。
- `mode` が `envoy_ext_authz` で拒否するとき、McpGateway は、REQ-MCPGATEWAY-002 と REQ-MCPGATEWAY-003 と同じ状態コード、ヘッダー、本文を返す。
- `mode` が `envoy_ext_authz` で要求の URL がクエリを持つ場合、McpGateway は、404 を返し、評価を呼ばない。
- `mode` が `envoy_ext_authz` で `x-envoy-auth-partial-body` が `false` でない MCP の入口への要求を受けた場合、McpGateway は、413 を返し、評価を呼ばない。
- `mode` が `envoy_ext_authz` で `x-envoy-auth-partial-body` を持つメタデータの位置への要求を受けた場合、McpGateway は、404 を返す。
- `x-envoy-auth-partial-body` を持たないメタデータの位置への `GET` を受けたとき、McpGateway は、REQ-MCPGATEWAY-005 の応答を返す。
- [設定例](../../../../examples/envoy-mcp-gateway/README.md)の Envoy は、ゲートウェイの許可の応答を受けたとき、受け取った本文を変えずに、`Authorization`、`DPoP`、`Cookie` を除いて上流へ一回だけ転送し、`text/event-stream` の各イベントをためずに返す。
- 設定例の Envoy は、上流の経路と virtual host に再試行と hedging を設定せず、`x-envoy-retry-on`、`x-envoy-retry-grpc-on`、`x-envoy-max-retries`、`x-envoy-hedge-on-per-try-timeout` を上流の要求から除く。
- 設定例の Envoy は、ゲートウェイの 4xx の拒否の応答を受けたとき、その状態コード、本文、`WWW-Authenticate`、`Allow`、`Retry-After`、`X-Request-ID`、`Content-Type`、`Cache-Control` を MCP クライアントへ返し、上流へ送らない。
- 設定例の Envoy は、ゲートウェイへ接続できないか、応答が遅れるか、ゲートウェイが 5xx を返す場合、503 と JSON-RPC の `-32002` を返し、ゲートウェイの `Retry-After` を含めず、上流へ送らない。
- 設定例の Envoy は、本文が `max_request_bytes` を超える場合、413 を返し、ゲートウェイと上流を呼ばない。
- 設定例の Envoy は、ゲートウェイと上流の `X-Request-ID` が両方あるとき、MCP クライアントと上流へゲートウェイの値だけを渡す。
- **判断**：`ext_proc` ではなく HTTP 版の `ext_authz` を使う。判定まで本文を止める点は変わらず、本文や応答を書き換える要件がなく、gRPC と制御プレーンの依存を増やさない。
- **判断**：評価の流量制限の `Retry-After` を諦める。HTTP 版の `ext_authz` は判定の入口の 5xx を障害として扱い、応答の本文とヘッダーを捨てる。不許可にはならず、再試行の目安だけが失われる。
- **判断**：クエリを拒否する。HTTP 版の `ext_authz` はクエリを除けず、判定していない値を上流へ渡さないためである。
- **判断**：Envoy は 200 を許可と読むので、Envoy 経由の判定の呼び出しへメタデータを返さない。設定例はメタデータだけを `ext_authz` なしでゲートウェイへ送る。
- **判断**：上流へ接続できないときの応答は Envoy の 503 のままにする。認可の結果ではなく、JSON-RPC への変換に設定を増やす理由がない。
- **例**：EX-MCPGATEWAY-007-01

#### REQ-MCPGATEWAY-008 `downstream` があれば許可した呼び出しごとに下流宛のトークンへ差し替える

- `downstream` がある構成で呼び出しを許可するとき、McpGateway は、提示されたトークンを `downstream.dpop_key_file` の鍵の証明とともに RFC 8693 の `/token` で交換し、`Authorization: DPoP` と `downstream.resource` を `htu` にした新しい証明で上流へ一回だけ転送する。
- 交換が失敗した場合、McpGateway は、503 と JSON-RPC の `-32002` を返し、上流へ送らない。
- 承認を求める規則の操作で `downstream` がある場合、McpGateway は、承認の起票と消費の前に拒否し、上流へ送らない。
- **判断**：交換後のトークンは呼び出しごとに取得する。交換は登録済みの宛先に限り、Gateway の鍵で束縛する（REQ-OAUTH2-079）。

### REST 操作の公開

#### REQ-MCPGATEWAY-023 REST の設定は起動時に検証し、公開する操作を明示する

- `upstreams` の項目が `rest` を持つとき、McpGateway は、`rest.openapi` の OpenAPI 3.0 または 3.1 の JSON／YAML と、`rest.tools` の `operation_id`、`name`、`description` から公開する操作を選ぶ。
- 文書の大きさ、操作数、文書内参照、対応するパラメーターと JSON 本文、名前と説明の検証では、McpGateway は、次の表の制約を適用する。
- `rest` が不正な場合、McpGateway は、起動しない。
- `rest` があり、`mode` が `proxy` でないか、`upstream` が固定の HTTPS URL でないか、`connector_id` と `downstream` のどちらもないか両方ある場合、McpGateway は、起動しない。
- `rest` を省いた場合、McpGateway は、従来の MCP 上流として処理する。

| 対象 | 制約 |
| --- | --- |
| OpenAPI 文書の大きさ | 256 KiB 以下。JSON に直した後は 1 MiB 以下 |
| 公開する操作の数 | 1〜200 |
| 文書内参照 | 文書の中だけを参照できる。入れ子は 64 段まで |
| 引数 | パスとクエリの引数、JSON 本文 |
| 選択した操作 | 操作 ID が文書に一つだけあり、公開するツール名が重複しない |
| 名前と説明 | 名前は 128 文字以下。説明は空にできない |

#### REQ-MCPGATEWAY-024 REST の上流には選んだ操作だけを既存の認可と認証を通して送る

- REST の上流への要求を受けたとき、McpGateway は、既存のトークン検証、必要なスコープ、Gateway の規則、承認と回数の上限を適用する。
- 準備操作を許可したとき、McpGateway は、`server/discover` と `initialize` にツールだけの能力と、従来のバージョンの要求でなければ `2026-07-28` のバージョンを返し、`ping` と、従来のバージョンの通知でない `notifications/initialized` に空の結果を返し、上流もトークン交換も呼ばない。
- `tools/list` を許可したとき、McpGateway は、選択した操作のうち必要なスコープをトークンが持つものだけを `tools` に、`ttlMs: 0` と `cacheScope: private` を添えて返し、上流もトークン交換も呼ばない。
- `tools/list` がカーソルを持つか、`tools/call` が未公開のツールまたはスキーマに合わない引数を指定した場合、McpGateway は、200 と JSON-RPC の `-32602` を返し、上流へ送らない。
- 有効な `tools/call` を許可したとき、McpGateway は、登録した操作のメソッド、パス、クエリ、JSON 本文から要求を作り、固定の `upstream` へ一回だけ送る。
- 上流 OAuth を使うとき、McpGateway は、既存の本人とテナント、Agent の代行の規則、コネクタの送信規則と本人の接続を満たす場合だけ、その接続の資格情報で送る。
- トークン交換を使うとき、McpGateway は、`downstream.resource` 宛てに交換し、実際の HTTP メソッドを `htm`、クエリを除いた実際の送信 URL を `htu` に持つ DPoP の証明で送る。
- 上流へ送るとき、McpGateway は、呼び出し元の資格情報と任意のヘッダーを引き継がず、自動再送とリダイレクト追従をしない。
- 上流の応答を受けたとき、McpGateway は、本文を MCP の `content` の `text` とし、HTTP が 2xx 以外なら `isError: true` として 200 の JSON-RPC の結果を返し、上流のヘッダーを返さない。
- REST の送信と応答の読み取りでは、McpGateway は、120 秒と本文 16 MiB を上限とし、失敗では既存の転送失敗または承認の結果不明の応答を返す。
- REST の結果と一覧を返すとき、McpGateway は、`Cache-Control: no-store` を付ける。

### 例

#### EX-MCPGATEWAY-002-01 重複したキーで読み替える要求は上流へ届かない

- **前提**：`read_document` を許可するトークンがある。
- **操作**：`params` に `name` と `NAME` を持つ本文を送る。
- **結果**：400 と `-32600` になり、評価も上流の呼び出しも起きない。

#### EX-MCPGATEWAY-003-01 許可されたツールの呼び出しだけが上流で実行される

- **前提**：上流の `scopes` が `docs.read` と `docs.write` で、規則が `read_document` に `docs.read` を求め、`delete_document` を書かない。トークンには `docs.read` だけが載る。
- **操作**：`read_document`、`delete_document` の順に呼ぶ。
- **結果**：`read_document` は上流のツールを一回実行し、`delete_document` は 403 と `scope="docs.read docs.write"` の `insufficient_scope` になり実行しない。

#### EX-MCPGATEWAY-003-02 承認の API が応答できないときは上流へ届かない

- **前提**：実行に人の承認を求めるツールがあり、承認の API が応答できない。
- **操作**：承認済みの操作を呼ぶ。
- **結果**：503 になり、上流のツールは実行されない。

#### EX-MCPGATEWAY-042-01 従来のバージョンのクライアントも、割り当てたツールだけを呼び出せる

- **前提**：トークンが `docs.read` だけを持ち、`read_document` に `docs.read`、`write_document` に `docs.write` が必要である。
- **操作**：クライアントが `2025-11-25` の `initialize` と `notifications/initialized` の後に、`tools/list`、`read_document`、`write_document` を要求する。
- **結果**：一覧に `read_document` だけがあり、`read_document` は上流で実行され、`write_document` は 403 で上流に届かない。

#### EX-MCPGATEWAY-007-01 Envoy の背後でも不許可の呼び出しは上流へ届かない

- **前提**：設定例の Envoy が `envoy_ext_authz` のゲートウェイを判定に使い、規則が `read_document` だけに `docs.read` を求め、トークンには `docs.read` だけが載る。
- **操作**：`read_document`、`delete_document` の順に Envoy へ送る。
- **結果**：`read_document` は資格情報のない要求として上流へ一回届き、`delete_document` はゲートウェイの 403 と `-32000` になり上流へ届かない。

#### EX-MCPGATEWAY-017-01 規則の引数の条件が金額の閾値を判定する

- **前提**：トークンが `send_payment` に必要なスコープを持ち、規則が `deny_when: 'arguments.amount > 100.0'` を持つ。
- **操作**：`send_payment` を `amount` が 80 と 150 で呼ぶ。
- **結果**：80 は上流のツールを一回実行し、150 は 403 になり実行しない。Gateway の監査ログには拒否の理由が残る。

#### EX-MCPGATEWAY-021-01 二つのゲートウェイはそれぞれの回数を数える

- **前提**：同じ接続先の二つのセルフホスト型のゲートウェイが、`send_payment` に `{ by: [user], max_requests: 2, window_seconds: 3600 }` の規則を持つ。
- **操作**：同じ利用者が、窓の中で一つ目へ三回、二つ目へ一回呼ぶ。
- **結果**：一つ目の初めの二回と二つ目の一回は上流で実行され、一つ目の三回目は 403 になり実行しない。

### 規則の適用

#### REQ-MCPGATEWAY-016 規則は検証を通ったものだけを使い、版は内容から決まる

- 規則が、未知のキー、空のツール名か 129 文字以上のツール名、必要なスコープも規則も一つも持たないツール、上流の `scopes` にないか重複した `scopes`、コンパイルできない式、真偽値を返さない式、入れ子の内包、1024 文字を超える式、`require_approval` と `require_approval_when` の併用を含む場合、McpGateway は、その規則を使わない。
- 上限が 9 個以上あるか、`by` に `agent` と `user` 以外の値か重複した値を含むか、`max_requests` か `window_seconds` が範囲の外か、同じ `by` の集合と `window_seconds` の組を二つ以上含む場合、McpGateway は、その規則を使わない。
- 規則の版を求めるとき、McpGateway は、ツール名の順、`by` の値の順に正規化し、省略と `false` と空の一覧を同じものとして符号化し、`scopes` を含めた JSON の SHA-256 を 16 進で表す。
- **判断**：数の正規化と省略の同一視で、書き方だけが違う規則に同じ版を与える。版を変えずに意味を変える書き換えはできない。
- **判断**：式は IdMagic の検証を受けない。規則を持つのは Gateway であり、IdMagic は Gateway の結果だけを受け取る。

#### REQ-MCPGATEWAY-017 ツールの規則を手元で判定する

- `tools/call` の場合、McpGateway は、規則の式をツール名、引数、現在時刻で評価する。
- `deny_when` が真か式が評価不能の場合、McpGateway は、403 と JSON-RPC の `-32000` を返し、上流へ送らない。
- 規則が承認を求める場合、McpGateway は、承認の API を呼ぶ。承認を求めない場合、McpGateway は、承認の API を呼ばない。
- **例**：EX-MCPGATEWAY-017-01

#### REQ-MCPGATEWAY-021 ゲートウェイは許可した呼び出しを上限で数え、超えた呼び出しを上流へ送らない

- 規則が `limits` を持つツールの `tools/call` が、REQ-MCPGATEWAY-003 の評価の許可か REQ-MCPGATEWAY-020 の手元の判定を通ったとき、McpGateway は、[回数の上限](#回数の上限)に従って、適用する上限の回数を順に一つずつ増やす。
- 適用するどの上限の回数も `max_requests` 以内であるとき、McpGateway は、上限を理由に拒否しない。
- 同じ窓の回数が `max_requests` を超えた場合、McpGateway は、403 と JSON-RPC の `-32000` を返し、上流へ送らず、超えた上限と再試行の時刻を応答に含めない。
- 回数を超えて拒否したとき、McpGateway は、監査ログの結果を `denied`、理由を `limit_exceeded` にし、超えた上限の `by` と `window_seconds` を載せ、単位の値を載せない。
- 評価か手元の判定が不許可にした呼び出し、評価できなかった呼び出し、`tools/call` 以外の方法を受けたとき、McpGateway は、上限の回数を数えない。
- 評価が承認の使用を許可した呼び出しが回数を超えた場合、McpGateway は、403 と JSON-RPC の `-32000` を返し、上流へ送らず、承認を未使用に戻さない。
- 窓を過ぎた組の回数を数えるとき、McpGateway は、新しい窓を始め、その呼び出しを一回目として数える。
- **判断**：評価の許可の後に数える。不許可の呼び出しに予算を減らさせず、評価を偽れない位置で数える。承認を求める操作では承認の使用権が記録された後に数えるので、上限を超えると承認は使われずに失われる。上限は暴走の抑止であり、承認の後に未実行で終わる場合はすでに受け入れている（[承認した操作の評価](../../oauth2/features/resource-access.md#承認した操作の評価)）。
- **判断**：上限の超過を 429 にしない。429 は呼び出し先の過負荷を表し、超過は操作を許さないという判定なので、他の不許可と同じ形で返す。
- **判断**：超えた上限を応答で語らない。Agent が応答から上限を探れないようにし、運用者には監査ログで示す。
- **判断**：組の数に上限を設けない。上限を設けて超えた組を拒否すると、正当な利用者の呼び出しまで止まる。組を作れるのは有効なトークンの持ち主だけであり、窓を過ぎた組は忘れる。
- **例**：EX-MCPGATEWAY-021-01

### トークンの手元の検証とツールの判定

#### REQ-MCPGATEWAY-018 ゲートウェイはトークンと DPoP の証明を手元で検証する

- `tools/call` と[評価する操作](#評価する操作)の方法を受けたとき、McpGateway は、REQ-MCPGATEWAY-003 の `Authorization` と `DPoP` のヘッダーの検査の後に、トークンを RFC 9068 の JWT として検証し、検証を通った要求だけを判定と評価へ進める。
- JWT を検証するとき、McpGateway は、`idmagic.realm_url` の OpenID の Discovery の `issuer` と `jwks_uri` を使い、JOSE ヘッダーの `typ` が `at+jwt`、署名が `jwks_uri` の鍵で検証でき、`iss` が `issuer` と一致し、`aud` が `resource` を含み、`exp` が現在より後で、`nbf` があれば現在以前であることを確かめる。
- トークンが `cnf.jkt` を持つとき、McpGateway は、`DPoP` の方式で提示され、DPoP の証明の公開鍵のサムプリントが `cnf.jkt` と一致し、`htm` が `POST`、`htu` が `resource`、`ath` がトークンのハッシュ、`iat` が現在の前後 60 秒以内で、`jti` が使用済みでないことを確かめ、`jti` を使用済みとして覚える。
- トークンが `cnf.jkt` を持たず `DPoP` の方式で提示された場合、McpGateway は、無効なトークンとして扱う。
- 検証できない場合、McpGateway は、401、`resource_metadata` と `error="invalid_token"` を持つ `WWW-Authenticate`、JSON-RPC の `-32001` を返し、評価を呼ばず、上流へ送らない。
- 署名の鍵 ID が覚えた鍵にないとき、McpGateway は、`jwks_uri` を取り直してから検証し、取り直しを 30 秒に一回までにする。
- Discovery か `jwks_uri` を取得できない場合、McpGateway は、503 と JSON-RPC の `-32002` を返し、上流へ送らない。
- 使用済みの `jti` を覚えるとき、McpGateway は、`iat` から 120 秒を過ぎた値を忘れ、件数が 100000 に達したら新しい証明を 503 で拒否する。
- **判断**：通常の判定では Gateway が手元で検証し、承認が必要な操作では IdMagic も提示の証明を確かめる。
- **判断**：`jti` をプロセスのメモリーで覚える。複数のプロセスで動かすと、別のプロセスへの再送を止められない。DPoP の証明は `ath` と `htu` でこのトークンとゲートウェイに束縛され、再送できるのは同じ要求の写しに限られる。承認の API は `jti` を共有の保存先で確かめる。

#### REQ-MCPGATEWAY-019 ゲートウェイはツールに必要なスコープをトークンがすべて持つかを判定する

- `tools/call` を受けたとき、McpGateway は、[Gateway の規則](#gateway-の規則)の表に従って、そのツールに必要なスコープのすべてをトークンの `scope` が持つかを判定する。
- 必要なスコープを一つでも持たない場合、McpGateway は、403、`error="insufficient_scope"`、必要なスコープのすべてを値にした `scope`、`resource_metadata` を持つ `WWW-Authenticate`、JSON-RPC の `-32000` を返し、評価を呼ばず、上流へ送らない。
- `tools/call` 以外の評価する操作を受けたとき、McpGateway は、トークンの `scope` が上流の `scopes` を一つ以上持つかを判定し、持たなければ `scope` を上流の `scopes` のすべてにした同じ 403 を返す。
- 上流の `scopes` が空のとき、McpGateway は、スコープを理由に要求を拒否しない。
- 必要なスコープを持つとき、McpGateway は、REQ-MCPGATEWAY-003 に従って処理する。
- **判断**：`scope` に必要なスコープだけを載せる。MCP の認可は、現在の操作に要るスコープを載せることを求め、前に与えたスコープを含める必要はないとする。
- **判断**：必要なスコープを決めていないツールに、登録のすべてのスコープを求める。上流が後から足したツールを、狭いスコープのトークンへ開かないためである。
- **判断**：上流の `scopes` を設定ファイルに必ず書かせ、起動時に IdMagic から読まない。ほかの MCP Gateway も必要なスコープを自分の設定に持ち、起動が認可サーバーの状態に左右されない。省略を空とみなすと、書き忘れがすべてのツールを開く。

#### REQ-MCPGATEWAY-020 通常の操作は手元で判定する

- McpGateway は、REQ-MCPGATEWAY-018 と REQ-MCPGATEWAY-019、REQ-MCPGATEWAY-017 の判定を手元で行う。
- 人の承認を求めない操作では、McpGateway は、承認の API を呼ばずに上流へ転送し、監査ログの承認の応答の要求 ID を空にする。
- **判断**：割当の縮小と停止の反映は、接続先宛てトークンの有効期間まで遅れる。

#### REQ-MCPGATEWAY-025 別の IdP のトークンは設定した条件で検証し、省けない検証を保つ

- `identity_provider` の構成でトークンを検証するとき、McpGateway は、REQ-MCPGATEWAY-018 の `idmagic` に固有の値の代わりに[別の IdP のトークン](#別の-idp-のトークン)の設定を使い、ほかの検証と応答を同じにする。
- トークンを検証するとき、McpGateway は、`typ` が `token_types`、署名の方式が `signing_algorithms` に含まれ、`iss` が `issuer` と一致し、`aud` が上流の `audience` を含み、`sub` が空でないことを確かめる。`typ` は大文字と小文字を区別せず、先頭の `application/` を除いて比べる。
- Discovery の `issuer` が設定の `issuer` と一致しないか、`jwks_uri` が `https://` でない場合、McpGateway は、503 と JSON-RPC の `-32002` を返し、上流へ送らない。
- スコープを読むとき、McpGateway は、`scope_claim` のクレームを、空白で区切った文字列か、文字列の配列として読む。
- `typ` が `at+jwt` でないトークンが `scope_claim` のクレームを持たないか、そのクレームがどちらの形でもない場合、McpGateway は、無効なトークンとして扱う。
- `cnf` が `jkt` を持たないトークンを受けた場合、McpGateway は、無効なトークンとして扱う。
- 主体を読むとき、McpGateway は、`sub` だけを使い、`principal_type`、`agent_id`、`agent_chain` を読まない。
- 保護リソースのメタデータを返すとき、McpGateway は、`authorization_servers` に設定の `issuer` を載せる。
- **判断**：`at+jwt` 以外ではスコープのクレームを必須にする。ID トークンも同じ発行者の署名を持ち、IdP によっては API と同じ宛先を持つ。スコープの有無で区別する。
- **判断**：`cnf` の未知の束縛を無視しない。束縛を確かめずに通すと、送信者制約のあるトークンを Bearer として受け付けてしまう。
- **例**：EX-MCPGATEWAY-025-01

#### REQ-MCPGATEWAY-026 別の IdP の構成は、IdMagic の拡張を要する設定を起動時に拒否する

- `management` を書かず、`idmagic` と `identity_provider` の両方があるか、どちらもない場合、McpGateway は、起動しない。
- `identity_provider` の `issuer` が `https://` の URL でないか、`token_types`、`signing_algorithms`、`scope_claim` が定めた値以外を含むか、`token_types` か `signing_algorithms` が空の一覧である場合、McpGateway は、起動しない。
- `identity_provider` の構成が[使えない設定](#別の-idp-のトークン)を持つ場合、McpGateway は、設定の項目と、IdMagic を要することを理由に示し、起動しない。
- `management` を書かず、`identity_provider` が `subject_claim` を持つ場合、McpGateway は、起動しない。
- 二つの上流の `audience` が同じ場合、McpGateway は、起動しない。
- `idmagic` の構成が `audience` を持つ場合、McpGateway は、起動しない。
- **判断**：使えない設定を無視しない。承認や上限が効いていると、運用者に思わせないためである。
- **判断**：同じ `audience` を拒否する。一方の上流のトークンが、もう一方の上流でも通るためである。

#### EX-MCPGATEWAY-025-01 スコープを持たない ID トークンは、宛先が同じでも通らない

- **前提**：`token_types` が `[JWT]`、`scope_claim` が `scp`、`audience` が `api-client-id` である。
- **操作**：`aud` が `api-client-id` で `scp` のない、IdP の署名した ID トークンで `tools/call` を呼ぶ。
- **結果**：401 になり、上流へ届かない。

### 呼び出し元に提示するツール一覧の絞り込み

#### REQ-MCPGATEWAY-015 ゲートウェイはトークンのスコープで呼び出せるツール定義だけを返す

- `proxy` で `tools/list` を許可したとき、McpGateway は、必要なスコープのすべてをトークンの `scope` が持つツールの定義だけを、上流の一覧の各ページに残す。
- 絞り込むとき、McpGateway は、残す定義と順序と `nextCursor` を保ち、そのページのツールがなくてもカーソルを保つ。
- 一覧の応答を返すとき、McpGateway は、`ttlMs` を `0`、`cacheScope` を `private`、HTTP の `Cache-Control` を `no-store` にして JSON で返す。
- 一覧を上流から受けるとき、McpGateway は、200 の非圧縮 JSON または SSE の本文を 30 秒と 4 MiB の上限で読み、要求の `id` に対応する一つの JSON-RPC 結果を検査する。
- SSE の一覧を受けるとき、McpGateway は、複数行の `data` を一つのイベントとして読み、途中通知を返さず、対応する一つの結果だけを JSON で返す。
- 上流の本文が上限を超えるか、不正な JSON、重複キー、不正または重複したツール名、エラー、対応する結果の欠落や複数の結果を含む場合、McpGateway は、上流の本文を返さず 502 にする。
- `envoy_ext_authz` の構成では、McpGateway は、この絞り込みを適用しない。
- **判断**：応答本文を扱わない `ext_authz` に一覧の秘匿を保証しない。必要な場合は `proxy` を使う。

### 接続先の操作カタログの参照

#### REQ-MCPGATEWAY-010 カタログ参照は登録と割当の判定を通った操作だけを転送する (superseded by REQ-MCPGATEWAY-003)

ツールと方法の対応の設定をなくし、すべての構成が[評価する操作](#評価する操作)を評価するようにした。

#### REQ-MCPGATEWAY-011 カタログを参照する構成は、起動後に上流のツールカタログを IdMagic へ送る (superseded by REQ-MCPGATEWAY-019)

ツールの集合とツールに必要なスコープを Gateway の規則に置き、IdMagic へカタログを送らないようにした（ADR-ARCH-008）。設定の `catalog` をなくした。

#### REQ-MCPGATEWAY-012 カタログを参照する構成は、上流の変更通知を受けてツールカタログを再送する (superseded by REQ-MCPGATEWAY-019)

REQ-MCPGATEWAY-011 と同じ理由でなくした。

## セキュリティ上の考慮

上流へゲートウェイを通らずに届く要求を上流が受け付けると、すべての執行を迂回できる。
迂回は、次のどちらかの配置で防ぐ。
運用場所の選び方は[設計判断](../decisions.md#同じ実行単位をどの運用場所でも使う)にある。

| 配置 | 迂回を防ぐ条件 |
| --- | --- |
| MCP サーバーの近く | 上流をループバックか、ゲートウェイからだけ到達できるネットワークに置く |
| 専用ホスト | `downstream` を指定し、上流は `cnf.jkt` が `downstream.dpop_key_file` の鍵のサムプリントであるトークンだけを受け付ける |

専用ホストでは、上流の宛先へ届くことを止められない。
`downstream.resource` は登録した宛先なので、Agent も同じ宛先のトークンを自分で得られる。
REQ-OAUTH2-079 の交換が発行するトークンだけがゲートウェイの鍵に束縛されるので、上流はこの鍵で区別する。

独自の OAuth を求める上流には、[UpstreamOAuth](../../upstream-oauth/README.md) が本人の接続から資格情報を取得し、Gateway が許可した要求を上流へ転送する。
上流のサービスが Gateway の外からの直接利用も許す場合は、上流側の設定がその迂回を制御する。

ゲートウェイは IdMagic の公開鍵を `idmagic.realm_url` の Discovery から TLS で取得し、`idmagic.ca_file` があればその CA で検証する。
公開鍵の取得経路を偽れる者は、任意のトークンを通せる。
時計が進むか遅れると、期限切れのトークンを通すか、有効なトークンを退ける。ゲートウェイのホストの時計を同期する。

クライアントシークレットのファイルは、ゲートウェイを動かすアカウントだけが読めるように置く。
ゲートウェイは TLS を終端しないので、MCP クライアントとの間に TLS を終端する前段を置く。
指標の待ち受けは認証を持たないので、内部のネットワークにだけ公開する。

下流の DPoP の鍵のファイルは、クライアントシークレットと同じく、ゲートウェイを動かすアカウントだけが読めるように置く。
下流へ差し替えるとき、IdMagic の接続先の交換先（[REQ-OAUTH2-143](../../oauth2/features/admin-access.md)）を `downstream.resource` と同じ値にする。接続先の `client_id` には Gateway のクライアントを指定する。

`envoy_ext_authz` では、上流へ Envoy 以外から到達できず、Envoy のすべての経路が `ext_authz` を通ることが執行の前提になる。
`allowed_headers` から `origin` を除くと `Origin` の検査だけが効かなくなり、ゲートウェイから検出できない。
配置後は[迂回の検査](../../../../examples/envoy-mcp-gateway/README.md#迂回の検査)を行う。
判定の入口へ直接届いても上流へは転送されないが、承認の API の流量の予算を消費し得るので、Envoy からだけ到達できるように置く。

規則の式が読む `arguments` は MCP クライアントが送った引数であり、業務の事実ではない。
ゲートウェイは評価した本文を変えずに転送し、キーの重複を拒否するので、上流は規則と同じ値を受け取る。
規則が実行される引数を判定できるのは、上流がその値で実行する場合に限られる。

承認の照合のため、`operation_parameters` は転送するツールの引数全体を IdMagic へ TLS で送る。
引数は承認時の `fields` と同じくシークレットを含めず、ゲートウェイの監査へも出さない。

通常の操作の可否はゲートウェイだけが決め、IdMagic は承認を求める操作だけを判定する（REQ-MCPGATEWAY-020）。
ゲートウェイの規則を書き換えられる者は、必要なスコープ、規則による拒否、承認、上限を外せる。
上限は台ごとに数えるので、台数を増やしたセルフホスト型の構成では、全体で許す回数が設定の台数倍になる。
これはゲートウェイが転送の可否を決める位置にあることの帰結であり、規則と Gateway のクライアントのシークレットはゲートウェイを管理する者が守る。

承認の消費後にゲートウェイや通信が止まっても、同じ承認を未使用に戻さない。
実行結果の確認前に新たな承認を出すと、実行済みの処理をもう一度許可し得る。
この保証は上流への転送を最大一回にするもので、MCP サーバーの内部の再試行や処理の原子性を保証しない。

`requestState` は MCP クライアントを通る攻撃者の入力である。
ゲートウェイは状態を認証付き暗号で保護し、改ざんした状態を評価へ渡さない。
状態は承認リクエストの識別子を運ぶだけで許可を表さず、許可は IdMagic が参照する評価で利用者、クライアント、Agent、登録、明細、引数を照合して決める。
承認の URL を MCP クライアントが別人に開かせても、ポータルは本人宛ての承認リクエストだけを判断させる。

従来のバージョンの上流は、`Mcp-Session-Id` で利用者の状態を保つことがある。
ゲートウェイは要求ごとにトークンで判定するが、セッションの識別子と利用者の対応は確かめない。
利用者ごとの状態をセッションに置く上流には、`downstream` を指定し、上流がトークンの主体とセッションの対応を確かめる。

`Mcp-Param-*` のヘッダーと本文の一致は、ツールのスキーマを持つ上流が検査する。
ゲートウェイの判断は本文だけを読むので、ヘッダーの値は判断に影響しない。

## 実現方式

### アーキテクチャ

中核は `Inspect(headers, body) -> Message`、`Decide(message) -> Evaluation`、`rules.Evaluate(tool, arguments, now) -> Result`、`rules.RequiredScopes(tool, registered) -> []string` の決定論的な計算である。

トークンの検証は、時刻と公開鍵の集合と使用済みの `jti` を引数に取る計算として持ち、公開鍵の取得と `jti` の記憶を外の作用にする。
承認の API の呼び出しと HTTP の転送は、この計算の外の作用として編成する。

規則の解析、検証、版、評価は、作用のない共有のパッケージ `mcpgateway/internal/shared/mcp/rules` が持つ。

式の解析には CEL の Pratt パーサーと標準マクロを使い、公開 API で AST を変換して、共通の CEL 環境の型検査と AST 検証器へ渡す。
両パーサーで再帰の数え方が異なるため、再帰を生み得る構文文字が 249 個以上の式と、Pratt が構文を拒否した式は、従来のパーサーへ渡して受理範囲を維持する。
式は規則の読み込みで一度だけコンパイルし、評価では最適化と評価費用の上限を維持し、評価に失敗した式を許可へ倒さない。

Pratt パーサーを使うのは、従来のパーサーでは多バイト文字を含む式のコンパイルに、同じ長さの ASCII の式の数十倍の時間がかかるためである。
