# MCP Gateway の実行環境

## 概要

この文書は、改修していない MCP サーバーの手前で `tools/call` を実行前に認可する実行単位 `idmagic-mcp-gateway` の仕様である。

| 項目 | 内容 |
| --- | --- |
| 責務 | 2026-07-28 バージョンの MCP の要求の解釈、評価する操作の選択、[Gateway の規則](#gateway-の規則)の評価、[リソースアクセスの評価](../../oauth2/features/resource-access.md)の呼び出し、許可した要求の転送、監査ログと指標 |
| 行為者 | ゲートウェイを配置する運用者、MCP クライアント、McpGateway |
| 扱わないもの | トークン、割当、主体の判定と、上限の数え上げ、承認の起票と使用は OAuth2 と AccessControl が扱う。Envoy の `ext_proc` と Envoy の構成での一覧の絞り込みと下流向けのトークンの差し替え、業務処理の成功と結果の回収、mTLS に束縛したトークン |

ゲートウェイは単体のバイナリで、状態を持たない。
対象は [MCP の 2026-07-28 バージョン](https://modelcontextprotocol.io/specification/2026-07-28/basic/transports/streamable-http)の Streamable HTTP に固定する。
配置、IdMagic 側の準備、障害時の運用の手順は [MCP ゲートウェイの導入と運用](../../../runbooks/mcp-gateway.md)が扱う。

## モデル

### 設定

ゲートウェイは、起動の引数で与えた YAML の設定ファイルと、そこから参照するシークレットのファイルだけを読み、環境変数を読まない。

| 項目 | 内容 | デフォルト値 |
| --- | --- | --- |
| `mode` | `proxy` は自分で上流へ転送する。`envoy_ext_authz` は Envoy の判定の入口になり、転送しない | `proxy` |
| `listen` | MCP クライアントか Envoy を受ける待ち受けのアドレス | 必須 |
| `metrics_listen` | 指標を公開する待ち受けのアドレス | なし（公開しない） |
| `resource` | 登録の `resource` と同じ、ゲートウェイの公開 URL。経路がゲートウェイの MCP の入口になる | 必須 |
| `upstream` | 保護する MCP サーバーの MCP の入口の URL | `proxy` では必須。`envoy_ext_authz` では指定できない |
| `idmagic.realm_url` | テナントの realm の `https://` の URL | 必須 |
| `idmagic.ca_file` | IdMagic のサーバーの証明書を検証する CA の PEM。省くと OS の信頼する CA を使う | なし |
| `idmagic.client_id` | 登録に束縛した機密クライアントの ID | 必須 |
| `idmagic.client_secret_file` | クライアントシークレットを置いたファイル。末尾の改行を除いて使う | 必須 |
| `idmagic.timeout` | 一回の評価の上限 | `5s` |
| `allowed_origins` | 受け入れる `Origin` の値の一覧 | なし |
| `max_body_bytes` | 要求の本文の上限 | `4194304` |
| `downstream.resource` | 下流へ渡すトークンの宛先で、IdMagic に登録した `resource`。指定すると転送ごとにトークンを差し替える | なし（資格情報を除いて転送する） |
| `downstream.dpop_key_file` | 下流のトークンを束縛する P-256 の秘密鍵の PEM。`downstream.resource` を指定すると必須 | なし |
| `catalog` | `proxy` で、起動後と上流の変更通知のたびに、上流のツールのカタログを IdMagic へ送る | `false` |
| `rules` | ツールごとの規則。形は[Gateway の規則](#gateway-の規則)にある | なし（どのツールにも規則を適用しない） |

### 評価する操作

ゲートウェイは、`tools/call` を `idmagic_mcp_operation`／`invoke`／ツール名の操作として評価する。
`server/discover`、`initialize`、`notifications/initialized`、`ping`、`tools/list` は、`idmagic_mcp_method`／`access`／方法名の操作として評価する。
どのツールと方法を誰が使えるかは、IdMagic の接続先の登録と割当が決める。
マネージド型の Gateway（[REQ-OAUTH2-092](../../oauth2/features/hosted-mcp.md#req-oauth2-092-マネージド型は毎回の評価と外向きの防御を通った要求だけを転送する)）も同じ操作を評価する。

### Gateway の規則

規則は、IdMagic の割当が許可したツールの呼び出しに、引数による拒否、人の承認、回数の上限を加える。
セルフホスト型は設定ファイルの `rules` に、マネージド型は接続先のマネージド型の設定に置き、どちらも同じ形と同じ評価を使う。

```yaml
rules:
  tools:
    send_payment:
      deny_when: 'arguments.amount > 100000.0'
      require_approval_when: 'arguments.amount > 10000.0'
      limits:
        - { by: [user], max_requests: 10, window_seconds: 3600 }
    delete_repository:
      require_approval: true
```

| 項目 | 内容 |
| --- | --- |
| `tools` | ツール名から、そのツールの規則への対応。ツール名は 1 文字以上 128 文字以下 |
| `deny_when` | 真なら拒否する [CEL](https://cel.dev/) の式。`require_approval_when` より優先する |
| `require_approval_when` | 真なら人の承認を求める CEL の式 |
| `require_approval` | `true` なら常に人の承認を求める。`require_approval_when` と併用できない |
| `limits` | 許可する回数の固定窓の上限。8 個まで。各要素は `by`（`agent` と `user` の部分集合）、`max_requests`（1 以上 10 億以下）、`window_seconds`（1 以上 2592000 以下）を持つ |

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

規則の版は、規則全体を正規化した JSON の SHA-256 の 16 進表現である。
同じ内容は同じ版になるので、IdMagic の判定の記録を規則の変更と突き合わせられる。

上限の回数はツールごとに分かれ、`by` を省くとそのツールの全体で一つの回数を持つ。
`by` の値は IdMagic が導く。`agent` は主体か先頭の行為者である Agent、`user` は利用者である主体である。
上限は IdMagic が数えるので、同じ接続先の複数のゲートウェイと、マネージド型とセルフホスト型の間でも回数を共有する。
数え方は[実行回数の上限](../../oauth2/features/resource-access.md#実行回数の上限)にある。

### 公開 URL と登録の関係

MCP クライアントは `resource` を宛先としてトークンを取得し、DPoP の証明の `htu` に `resource` を書く。
ゲートウェイは `htm` を `POST`、`htu` を `resource` として評価へ渡す。
このため `htu` は常に登録の `resource` の配下であり、前段のプロキシで内部の URL が変わっても値は変わらない。

## 操作

### 要求の執行

#### REQ-MCPGATEWAY-001 設定の誤りでは起動せず、シークレットをログへ出さない

- 必須の項目がないか、未知のキーがあるか、`resource`、`upstream`、`realm_url` の URL が不正な場合、McpGateway は、起動せず、標準エラーへ理由を出して 0 以外で終了する。
- `realm_url` か `resource` が `https://` でない場合、McpGateway は、起動しない。
- `mode` が `proxy` と `envoy_ext_authz` のどちらでもないか、`mode` が `envoy_ext_authz` で `upstream` を持つ場合、McpGateway は、起動しない。
- `downstream.resource` が `https://` の URL でないか、`downstream.dpop_key_file` を P-256 の秘密鍵として読めないか、`mode` が `envoy_ext_authz` で `downstream` を持つ場合、McpGateway は、起動しない。
- `rules` が [REQ-MCPGATEWAY-016](#req-mcpgateway-016-規則は検証を通ったものだけを使い版は内容から決まる) の検証を通らない場合、McpGateway は、起動しない。
- ログと指標を書くとき、McpGateway は、提示されたトークン、DPoP の証明、クライアントシークレット、ツールの引数を含めない。
- **判断**：`resource` にも `https://` を求める。トークンの宛先と DPoP の `htu` になる値であり、TLS を前段で終端しても利用者から見える URL は `https://` である。

#### REQ-MCPGATEWAY-002 解釈できない要求は評価せず上流へ送らない

- `resource` の経路以外への要求を受けたとき、McpGateway は、保護リソースのメタデータを除いて 404 を返す。
- `POST` 以外の方法を受けたとき、McpGateway は、405 と `Allow: POST` を返す。
- `Origin` があり `allowed_origins` にない場合、McpGateway は、403 を返す。
- `Content-Type` が `application/json` でないか、`Content-Encoding` が `identity` 以外の場合、McpGateway は、415 を返す。
- 本文が `max_body_bytes` を超える場合、McpGateway は、413 を返す。
- 本文が UTF-8 の JSON として不正か、後続のデータを持つ場合、McpGateway は、400 と JSON-RPC の `-32700` を返す。
- 本文が配列（JSON-RPC のバッチ）であるか、`jsonrpc` が `2.0` でないか、文字列か数の `id` がないか、文字列の `method` がないか、`params` がオブジェクトでない場合、McpGateway は、400 と JSON-RPC の `-32600` を返す。
- 本文のどの階層のオブジェクトでも、大文字と小文字を区別せずに同じになるキーが複数ある場合、McpGateway は、400 と JSON-RPC の `-32600` を返す。
- `MCP-Protocol-Version`、`Mcp-Method`、`Mcp-Name` のヘッダーが必要なのにないか、複数あるか、本文の値と一致しない場合、McpGateway は、400 と JSON-RPC の `-32020` を返す。
- `Mcp-Name` が `=?base64?...?=` の形の場合、McpGateway は、復号した値を本文と比べる。
- `params._meta` の `io.modelcontextprotocol/protocolVersion` が `2026-07-28` でない場合、McpGateway は、400、JSON-RPC の `-32022`、`supported` に `2026-07-28` だけを持つ `data` を返す。
- [評価する操作](#評価する操作)のどの方法でもない場合、McpGateway は、404 と JSON-RPC の `-32601` を返す。
- この要件のどれかで拒否した場合、McpGateway は、評価を呼ばず、上流へ送らない。
- **判断**：バッチ、通知、古いバージョンを通さない。2026-07-28 バージョンは一つの本文に一つの要求だけを許し、通知を定めていない。
- **判断**：キーの重複を拒否する。JSON の実装ごとに先勝ちと後勝ち、大文字と小文字の扱いが異なり、ゲートウェイと上流で別の方法やツール名に読まれると許可の取り違えになる。
- **例**：EX-MCPGATEWAY-002-01

#### REQ-MCPGATEWAY-003 評価が許可した要求だけを上流へ送る

- `tools/call` と[評価する操作](#評価する操作)の方法を受けたとき、McpGateway は、一つの要求につき一回だけ評価を呼び、結果を再利用しない。
- `decision=true` の応答を受けたとき、McpGateway は、[承認した操作の転送](#req-mcpgateway-013-承認した操作の転送は最大一回であり結果不明でも再送しない)の条件を満たせば、受け取った本文を REQ-MCPGATEWAY-014 で除く項目のほかはそのまま上流へ一回だけ転送する。
- `Authorization` が一つでないか、`Bearer` か `DPoP` のトークンを持たないか、トークンがカンマを含む場合、McpGateway は、401、`resource_metadata` を持つ `WWW-Authenticate`、JSON-RPC の `-32001` を返し、評価を呼ばず、上流へ送らない。
- `DPoP` のヘッダーが複数あるか、値がカンマを含む場合、McpGateway は、401、`error="invalid_token"` を持つ `WWW-Authenticate`、JSON-RPC の `-32001` を返し、評価を呼ばず、上流へ送らない。
- 理由が `token_rejected` か `sender_proof_invalid` の不許可を受けたとき、McpGateway は、401、`error="invalid_token"` を持つ `WWW-Authenticate`、JSON-RPC の `-32001` を返し、上流へ送らない。
- `authorization_remediation` を伴う不許可を、REQ-MCPGATEWAY-014 の起票を求めなかった要求で受けたとき、McpGateway は、403、`error="insufficient_authorization"` と base64url で符号化した `authorization_remediation` と `resource_metadata` を持つ `WWW-Authenticate`、JSON-RPC の `-32000` と、同じ明細の JSON の `error.data.authorization_remediation` を返し、上流へ送らない。
- 符号化した `authorization_remediation` が 8 KiB を超える場合、McpGateway は、`WWW-Authenticate` から `authorization_remediation` を除き、`error.data` だけで明細を返す。
- `authorization_remediation` が、`authorization_details` に配列を持つ JSON のオブジェクトでない場合、McpGateway は、解釈できない評価の応答として扱う。
- それ以外の不許可を受けたとき、McpGateway は、403 と JSON-RPC の `-32000` を返し、上流へ送らない。
- 評価の通信が失敗するか、200 以外の応答か、解釈できない応答を受けた場合、McpGateway は、503 と JSON-RPC の `-32002` を返し、上流へ送らない。
- 評価が 429 と `Retry-After` を返した場合、McpGateway は、同じ `Retry-After` を 503 に付ける。
- 不許可と評価不能で応答するとき、McpGateway は、承認の使用済みを表す REQ-MCPGATEWAY-013 の応答と、承認に求める明細を除き、評価の理由を MCP クライアントへ返さない。
- ツール名が 129 文字以上の `tools/call` を受けたとき、McpGateway は、403 と JSON-RPC の `-32000` を返し、評価を呼ばず、上流へ送らない。
- **判断**：カンマを複数の値として扱う。トークンと DPoP の証明はカンマを含まず、Envoy は重複したヘッダーを連結して渡すので、値だけでは一つか複数かを区別できない。
- **判断**：`tools/list` と `server/discover` も評価する。未認証の呼び出しへ 401 を返すことが MCP の認可の入口であり、公開の例外を設けると設定の誤りが素通しになる。
- **判断**：通常の拒否の理由を返さない。別の資源宛てのトークンの有効性や権限の構成を呼び出し元へ知らせない。承認の使用済みは、結果を確認せずに再実行することを防ぐため区別する。承認に求める明細は、IdMagic がトークンと割当の判定を許可した後にだけ返すので、権限のない呼び出し元には届かない。
- **判断**：明細の不足を 401 ではなく 403 で返す。採用する草案は 401 を使うが、MCP は無効なトークンに 401、実行時の権限の不足に 403 を求め、MCP の SDK は 401 で認可をやり直す。
- **判断**：明細を `error.data` にも載せる。MCP の SDK が HTTP のヘッダーを呼び出し元へ渡さない場合も Agent が読め、ヘッダーの大きさの上限を超える `fields` も伝えられる。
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

- `/.well-known/oauth-protected-resource` か、その後に `resource` の経路を続けた位置への `GET` を受けたとき、McpGateway は、評価を呼ばず、`resource` と `authorization_servers` に `idmagic.realm_url` を持つ JSON を 200 で返す。
- **判断**：改修しないサーバーはゲートウェイの `resource` を知らないので、RFC 9728 の文書はゲートウェイが返す。MCP クライアントはこの文書から認可サーバーを見つける。
- **上位の要件**：マネージド型のメタデータは [REQ-OAUTH2-092](../../oauth2/features/hosted-mcp.md#req-oauth2-092-マネージド型は毎回の評価と外向きの防御を通った要求だけを転送する) が定める。

#### REQ-MCPGATEWAY-006 要求ごとに監査ログと指標を残し、IdMagic の記録と相関できるようにする

- 要求を処理したとき、McpGateway は、標準出力へ JSON の 1 行で、種類 `mcp_gateway_request`、相関 ID、方法、ツール名、資源の型、関係、資源の識別子、結果、判断の理由、評価の応答の `X-Request-ID` を書く。
- 要求を受けたとき、McpGateway は、MCP クライアントの `X-Request-ID` を使わずに相関 ID を作り、評価と上流への要求と応答の `X-Request-ID` に載せる。
- 承認した操作の許可を得たとき、McpGateway は、監査ログに `approval_request_id` と `operation_digest` を載せ、引数と `operation_key` を載せない。
- 結果は、`forwarded`、`permitted`、`denied`、`unauthenticated`、`invalid`、`unavailable`、`upstream_failed`、`approval_outcome_unknown`、`input_required` のどれかにする。
- 承認を求める `InputRequiredResult` を返したとき、McpGateway は、結果を `input_required` にし、監査ログに `approval_request_id` を載せる。
- 承認した操作の上流との通信が失敗したとき、McpGateway は、結果を `approval_outcome_unknown` にする。
- ツール別の呼び出しを数えるとき、McpGateway は、`mcp_gateway_requests_total` のラベル `method`、`tool`、`outcome` を使い、`tool` を宣言したツール名か `unmapped` か空に限る。
- 評価の時間を測るとき、McpGateway は、`mcp_gateway_evaluation_duration_seconds` を使う。
- **判断**：主体と Agent をゲートウェイに持たせない。評価に使った主体は IdMagic の `ResourceAccessEvaluated` が記録し、評価の応答の `X-Request-ID` で突き合わせる。評価まで届かない要求と評価できなかった要求には、信頼できる主体がなく、主体を残さない。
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

- `downstream` があるとき、McpGateway は、評価の要求の `token_exchange_resource` に `downstream.resource` を載せる。
- 許可の判断と `token_exchange_grant` を受けたとき、McpGateway は、提示されたトークンと許可を `downstream.dpop_key_file` の鍵の証明とともに `/token` で交換し、結果を `Authorization: DPoP` と `downstream.resource` を `htu` にした新しい証明で上流へ一回だけ転送する。
- 許可の判断に `token_exchange_grant` がないか、交換が失敗した場合、McpGateway は、503 と JSON-RPC の `-32002` を返し、上流へ送らない。
- 交換の結果の `token_type` が `DPoP` でない場合、McpGateway は、503 と JSON-RPC の `-32002` を返し、上流へ送らない。
- 交換が失敗した要求を記録するとき、McpGateway は、結果を `unavailable`、判断の理由を `token_exchange_failed` にし、トークンと許可をログへ出さない。
- `downstream` がないとき、McpGateway は、`token_exchange_resource` を送らず、交換しない。
- **判断**：トークンを呼び出しごとに得て、再利用しない。REQ-OAUTH2-079 の許可は一回限りで、結果を保持しないことでゲートウェイを状態のないままにできる。
- **判断**：`htu` に `downstream.resource` を使う。REQ-MCPGATEWAY の公開 URL と同じ考え方で、下流の前段で内部の URL が変わっても値は変わらない。

### 例

#### EX-MCPGATEWAY-002-01 重複したキーで読み替える要求は上流へ届かない

- **前提**：`read_document` を許可するトークンがある。
- **操作**：`params` に `name` と `NAME` を持つ本文を送る。
- **結果**：400 と `-32600` になり、評価も上流の呼び出しも起きない。

#### EX-MCPGATEWAY-003-01 許可されたツールの呼び出しだけが上流で実行される

- **前提**：Agent に `read_document` は割り当てられ、`delete_document` は割り当てられていない。
- **操作**：`read_document`、`delete_document` の順に呼ぶ。
- **結果**：`read_document` は上流のツールを一回実行し、`delete_document` は 403 になり実行しない。

#### EX-MCPGATEWAY-003-02 評価できないときは上流へ届かない

- **前提**：IdMagic へ接続できない。
- **操作**：`read_document` を呼ぶ。
- **結果**：503 になり、上流のツールは実行されない。

#### EX-MCPGATEWAY-007-01 Envoy の背後でも不許可の呼び出しは上流へ届かない

- **前提**：設定例の Envoy が `envoy_ext_authz` のゲートウェイを判定に使い、`read_document` だけが割り当てられている。
- **操作**：`read_document`、`delete_document` の順に Envoy へ送る。
- **結果**：`read_document` は資格情報のない要求として上流へ一回届き、`delete_document` はゲートウェイの 403 と `-32000` になり上流へ届かない。

#### EX-MCPGATEWAY-017-01 規則の引数の条件が金額の閾値を判定する

- **前提**：`send_payment` が割り当てられ、規則が `deny_when: 'arguments.amount > 100.0'` を持つ。
- **操作**：`send_payment` を `amount` が 80 と 150 で呼ぶ。
- **結果**：80 は上流のツールを一回実行し、150 は 403 になり実行しない。IdMagic には 150 の評価が理由 `condition_denied` と規則の版とともに記録される。

#### EX-MCPGATEWAY-017-02 二つのゲートウェイが上限の回数を共有する

- **前提**：同じ接続先の二つのゲートウェイが、`send_payment` に `{ by: [user], max_requests: 2, window_seconds: 3600 }` の規則を持つ。
- **操作**：同じ利用者が一つ目へ二回、二つ目へ一回、窓の中で呼ぶ。
- **結果**：初めの二回は上流で実行され、三回目は 403 になり実行しない。

### 規則の適用

#### REQ-MCPGATEWAY-016 規則は検証を通ったものだけを使い、版は内容から決まる

- 規則が、未知のキー、空のツール名か 129 文字以上のツール名、規則を一つも持たないツール、コンパイルできない式、真偽値を返さない式、入れ子の内包、1024 文字を超える式、`require_approval` と `require_approval_when` の併用を含む場合、McpGateway は、その規則を使わない。
- 上限が 9 個以上あるか、`by` に `agent` と `user` 以外の値か重複した値を含むか、`max_requests` か `window_seconds` が範囲の外か、同じ `by` の集合と `window_seconds` の組を二つ以上含む場合、McpGateway は、その規則を使わない。
- 規則の版を求めるとき、McpGateway は、ツール名の順、`by` の値の順に正規化し、省略と `false` と空の一覧を同じものとして符号化した JSON の SHA-256 を 16 進で表す。
- **判断**：数の正規化と省略の同一視で、書き方だけが違う規則に同じ版を与える。版を変えずに意味を変える書き換えはできない。
- **判断**：式は IdMagic の検証を受けない。規則を持つのは Gateway であり、IdMagic は Gateway の結果だけを受け取る。

#### REQ-MCPGATEWAY-017 ツールの呼び出しは規則の結果と上限を添えて評価する

- `tools/call` を評価するとき、McpGateway は、そのツールの規則を `tool`、`arguments`、評価の直前の時刻で[Gateway の規則](#gateway-の規則)の表に従って評価し、結果、上限、規則の版を評価の `gateway_rule` に載せる。
- 規則のないツールの `tools/call` を評価するとき、McpGateway は、結果を許可、上限を空として、規則の版とともに `gateway_rule` に載せる。
- `arguments` に、絶対値が 2 の 53 乗以上の数、有効桁が 15 桁を超える数がある場合、McpGateway は、結果を評価不能とする。
- 式の評価が費用の上限を超えるか、式の参照する値がないか型が演算に合わない場合、McpGateway は、結果を評価不能とする。
- `tools/call` 以外の方法を評価するとき、McpGateway は、`gateway_rule` を載せない。
- 規則の結果によらず、McpGateway は、IdMagic の評価が許可した要求だけを転送する（[REQ-MCPGATEWAY-003](#req-mcpgateway-003-評価が許可した要求だけを上流へ送る)）。
- **判断**：規則の結果を評価の前に求めて一回の往復に収める。IdMagic はトークンと割当を先に判定してから結果を使うので、権限のない呼び出し元に規則の結果は届かず、上限も数えない。
- **判断**：式にトークンを読ませない。ゲートウェイはトークンを検証できず、主体の種類や所属による区別は IdMagic の割当で行う。
- **判断**：評価不能を拒否として扱うのは IdMagic である。結果をすべて IdMagic へ送り、不許可の判定と記録を一か所に保つ。
- **例**：EX-MCPGATEWAY-017-01、EX-MCPGATEWAY-017-02

### 呼び出し元に提示するツール一覧の絞り込み

#### REQ-MCPGATEWAY-015 ゲートウェイは一覧の評価で選んだツール定義だけを返す

- `proxy` で `tools/list` を許可されたとき、McpGateway は、REQ-OAUTH2-099 の `allowed_tools` にある名前の定義だけを上流の一覧の各ページに残す。
- 絞り込むとき、McpGateway は、残す定義と順序と `nextCursor` を保ち、そのページのツールがなくてもカーソルを保つ。
- 一覧の応答を返すとき、McpGateway は、`ttlMs` を `0`、`cacheScope` を `private`、HTTP の `Cache-Control` を `no-store` にして JSON で返す。
- `allowed_tools` が欠落か `null`、空でない文字列の配列でないか、重複または 101 件以上を含む場合、McpGateway は、503 で拒否し、上流へ一覧を要求しない。
- 一覧を上流から受けるとき、McpGateway は、200 の非圧縮 JSON または SSE の本文を 30 秒と 4 MiB の上限で読み、要求の `id` に対応する一つの JSON-RPC 結果を検査する。
- SSE の一覧を受けるとき、McpGateway は、複数行の `data` を一つのイベントとして読み、途中通知を返さず、対応する一つの結果だけを JSON で返す。
- 上流の本文が上限を超えるか、不正な JSON、重複キー、不正または重複したツール名、エラー、対応する結果の欠落や複数の結果を含む場合、McpGateway は、上流の本文を返さず 502 にする。
- `envoy_ext_authz` の構成では、McpGateway は、この絞り込みを適用しない。
- **判断**：応答本文を扱わない `ext_authz` に一覧の秘匿を保証しない。必要な場合は `proxy` を使う。古い評価サーバーに対しては未検査の一覧を透過せず、両方を更新する。

### 接続先の操作カタログの参照

#### REQ-MCPGATEWAY-010 カタログ参照は登録と割当の判定を通った操作だけを転送する (superseded by REQ-MCPGATEWAY-003)

ツールと方法の対応の設定をなくし、すべての構成が[評価する操作](#評価する操作)を評価するようにした。

#### REQ-MCPGATEWAY-011 カタログを参照する構成は、起動後に上流のツールカタログを IdMagic へ送る

- `proxy` の構成で `catalog` が有効なとき、McpGateway は、起動後に上流へ `tools/list` を送り、`nextCursor` をたどって集めたツールをカタログとして `/resource-access/tools` へ送る。
- ページの応答が文字列の `nextCursor` を持つとき、McpGateway は、空文字列であってもその値を `cursor` に載せて次のページを要求し、`nextCursor` がないか `null` のページで一覧を終える。
- 送信するとき、McpGateway は、`downstream` があれば `downstream.resource` を `downstream_resource` として載せる。
- 送信するとき、McpGateway は、ツールの `name`、`title`、`description`、`inputSchema.properties` のキーだけを送り、`title` を256文字、`description` を2048文字、キーを32件までに切り詰める。
- ツールが100件を超えるか、10ページを超えるか、二ページ目以降の取得が失敗した場合、McpGateway は、取得できたツールを `complete=false` で送信する。
- 最初のページを取得できないか、カタログの送信が失敗した場合、McpGateway は、ログに理由を残してその回のカタログの送信をやめ、要求の執行を続ける。
- `envoy_ext_authz` の構成と、`catalog` が無効な構成では、McpGateway は、カタログを送らない。
- ログを書くとき、McpGateway は、クライアントシークレットとツールの説明を含めない。
- **判断**：一覧の終わりを `nextCursor` の有無で決める。MCP の 2026-07-28 バージョンの[ページング](https://modelcontextprotocol.io/specification/2026-07-28/server/utilities/pagination)は、空文字列を有効なカーソルとし、終わりとして扱うことを禁じるためである。

#### REQ-MCPGATEWAY-012 カタログを参照する構成は、上流の変更通知を受けてツールカタログを再送する

- REQ-MCPGATEWAY-011 で送信する構成では、McpGateway は、起動後に上流へ `notifications.toolsListChanged` を真にした `subscriptions/listen` を送り、応答のストリームを開いたままにする。
- 受信確認に `toolsListChanged` があったとき、McpGateway は、REQ-MCPGATEWAY-011 の手順でカタログを送る。
- 開いたストリームで要求の `id` を持つ `notifications/tools/list_changed` を受けたとき、McpGateway は、カタログを再送する。
- 前回の送信の開始から10秒以内に送信の契機があった場合、McpGateway は、10秒が経ってから一回だけ送信する。
- 最初の待ち受けで受信確認を得られなかった場合、McpGateway は、受信確認を待たずにカタログを送る。
- 受信確認に `toolsListChanged` がないか、上流が JSON-RPC のエラーか、408 と 429 以外の4xxを返した場合、McpGateway は、ログに理由を残して待ち受けをやめる。
- ストリームが閉じたか、接続、5xx、408、429 で失敗したか、10秒以内に受信確認がない場合、McpGateway は、1秒から倍にして5分を上限とする間隔をおいて待ち受けを開き直し、受信確認を得たら間隔を1秒に戻す。
- **判断**：受信確認の後に送信する。カタログの送信と待ち受けの間の変更と、切断中の変更を取りこぼさないためである。
- **判断**：通知を再取得の契機にだけ使う。通知は一覧を持たず、カタログの内容は常に `tools/list` の結果から作るためである。

## セキュリティ上の考慮

上流へゲートウェイを通らずに届く要求を上流が受け付けると、すべての執行を迂回できる。
迂回は、次のどちらかの配置で防ぐ。
運用場所の選び方は[設計判断](../decisions.md#運用場所を段階的に増やす)にある。

| 配置 | 迂回を防ぐ条件 |
| --- | --- |
| MCP サーバーの近く | 上流をループバックか、ゲートウェイからだけ到達できるネットワークに置く |
| 専用ホスト | `downstream` を指定し、上流は `cnf.jkt` が `downstream.dpop_key_file` の鍵のサムプリントであるトークンだけを受け付ける |

専用ホストでは、上流の宛先へ届くことを止められない。
`downstream.resource` は登録した宛先なので、Agent も同じ宛先のトークンを自分で得られる。
REQ-OAUTH2-079 の交換が発行するトークンだけがゲートウェイの鍵に束縛されるので、上流はこの鍵で区別する。
API キーや独自の OAuth を求める上流には、ゲートウェイが資格情報を注入しないので、専用ホストの構成を使えない。

クライアントシークレットのファイルは、ゲートウェイを動かすアカウントだけが読めるように置く。
ゲートウェイは TLS を終端しないので、MCP クライアントとの間に TLS を終端する前段を置く。
指標の待ち受けは認証を持たないので、内部のネットワークにだけ公開する。

下流の DPoP の鍵のファイルは、クライアントシークレットと同じく、ゲートウェイを動かすアカウントだけが読めるように置く。
下流へ差し替えるとき、IdMagic の登録の上流の宛先（[REQ-OAUTH2-117](../../oauth2/features/admin-access.md#req-oauth2-117-管理者はセルフホスト型の登録に上流の宛先を設定できる)）を `downstream.resource` と同じ値にする。評価用のクライアントのグラントとスコープは、IdMagic が宛先から導く。

`envoy_ext_authz` では、上流へ Envoy 以外から到達できず、Envoy のすべての経路が `ext_authz` を通ることが執行の前提になる。
`allowed_headers` から `origin` を除くと `Origin` の検査だけが効かなくなり、ゲートウェイから検出できない。
配置後は[迂回の検査](../../../../examples/envoy-mcp-gateway/README.md#迂回の検査)を行う。
判定の入口へ直接届いても上流へは転送されないが、評価の流量の予算を消費するので、Envoy からだけ到達できるように置く。

規則の式が読む `arguments` は MCP クライアントが送った引数であり、業務の事実ではない。
ゲートウェイは評価した本文を変えずに転送し、キーの重複を拒否するので、上流は規則と同じ値を受け取る。
規則が実行される引数を判定できるのは、上流がその値で実行する場合に限られる。
承認の照合のため、`operation_parameters` は転送するツールの引数全体を IdMagic へ TLS で送る。
引数は承認時の `fields` と同じくシークレットを含めず、ゲートウェイの監査へも出さない。

規則の結果と上限は、登録に束縛した評価用クライアントの申告である。
IdMagic はトークンと割当を先に判定するので、規則を偽っても割当の外の操作はできない。
規則を書き換えるか上限を送らないゲートウェイは、規則による拒否、承認、上限を外せる。
これはゲートウェイが転送の可否を決める位置にあることの帰結であり、規則と評価用クライアントのシークレットはゲートウェイを管理する者が守る。

承認の消費後にゲートウェイや通信が止まっても、同じ承認を未使用に戻さない。
実行結果の確認前に新たな承認を出すと、実行済みの処理をもう一度許可し得る。
この保証は上流への転送を最大一回にするもので、MCP サーバーの内部の再試行や処理の原子性を保証しない。

`requestState` は MCP クライアントを通る攻撃者の入力である。
ゲートウェイは状態を認証付き暗号で保護し、改ざんした状態を評価へ渡さない。
状態は承認リクエストの識別子を運ぶだけで許可を表さず、許可は IdMagic が参照する評価で利用者、クライアント、Agent、登録、明細、引数を照合して決める。
承認の URL を MCP クライアントが別人に開かせても、ポータルは本人宛ての承認リクエストだけを判断させる。

`Mcp-Param-*` のヘッダーと本文の一致は、ツールのスキーマを持つ上流が検査する。
ゲートウェイの判断は本文だけを読むので、ヘッダーの値は判断に影響しない。

## 実現方式

### アーキテクチャ

中核は `Inspect(headers, body) -> Message`、`Decide(message) -> Evaluation`、`rules.Evaluate(tool, arguments, now) -> Result` の決定論的な計算である。
評価の呼び出しと HTTP の転送は、この計算の外の作用として編成する。

規則の解析、検証、版、評価は、作用のない共有のパッケージ `backend/shared/protocol/mcp/rules` が持ち、セルフホスト型とマネージド型が同じものを使う。
式の解析には CEL の Pratt パーサーと標準マクロを使い、公開 API で AST を変換して、共通の CEL 環境の型検査と AST 検証器へ渡す。
両パーサーで再帰の数え方が異なるため、再帰を生み得る構文文字が 249 個以上の式と、Pratt が構文を拒否した式は、従来のパーサーへ渡して受理範囲を維持する。
式は規則の読み込みで一度だけコンパイルし、評価では最適化と評価費用の上限を維持し、評価に失敗した式を許可へ倒さない。
採用の比較と局所測定は[条件式のコンパイル費用](../../../design/performance/scaling.md#条件式のコンパイル費用)にある。
