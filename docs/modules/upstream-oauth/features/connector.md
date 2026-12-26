# コネクタの管理

## 概要

この文書は、管理者が外部サービスのコネクタを定義する仕様である。

| 項目 | 内容 |
| --- | --- |
| 責務 | コネクタの作成、参照、更新、無効化、削除 |
| 行為者 | テナント管理者、管理 API のクライアント |
| 扱わないもの | 本人の連携は[接続](connection.md)が、実行の評価は[代理実行](execution.md)が扱う |

## 操作

### 管理者によるコネクタの作成と更新

#### REQ-UPSTREAMOAUTH-001 管理者は検証を通ったコネクタを管理でき、クライアントシークレットは応答に現れない

- 管理者が有効な定義でコネクタを作成したとき、UpstreamOAuth は、`active` のコネクタを作り、201 とコネクタを返し、`UpstreamOAuthConnectorCreated` を発行する。
- 管理者がコネクタを参照、一覧したとき、UpstreamOAuth は、自テナントのコネクタを 200 で返す。
- 管理者がコネクタを更新したとき、UpstreamOAuth は、200 とコネクタを返し、`UpstreamOAuthConnectorUpdated` を発行する。
- コネクタを返すとき、UpstreamOAuth は、`client_secret` を含めず、設定の有無だけを `client_secret_configured` で示す。
- `resource` を持つコネクタを返すとき、UpstreamOAuth は、`resource` を含める。
- `token_endpoint_auth_method` が省略されたとき、UpstreamOAuth は、`client_secret_basic` を使う。
- 更新の `client_secret` が省略されたとき、UpstreamOAuth は、保存したシークレットを維持する。
- エンドポイントが HTTPS でないか、利用者情報、フラグメント、内部のアドレスのリテラルを含む場合、UpstreamOAuth は、400 と `invalid_request` で拒否する。
- 同じ名前のコネクタがテナントにある場合、UpstreamOAuth は、409 と `connector_conflict` で拒否する。
- 別のテナントか存在しないコネクタを指定された場合、UpstreamOAuth は、404 と `connector_not_found` で拒否する。
- `admin` のロールを持たない利用者が要求した場合、UpstreamOAuth は、403 と `access_denied` で拒否する。
- `connectors:write` を持たない API アクセストークンで変更を要求された場合、UpstreamOAuth は、403 と `insufficient_scope` で拒否する。

#### REQ-UPSTREAMOAUTH-019 管理者は、検出、サービスのテンプレート、カスタムのどれかでコネクタを登録できる

- 管理者がゲートウェイの管理画面でコネクタを追加するとき、UpstreamOAuth は、接続先の URL からの検出、Google Workspace、Microsoft 365、Slack、GitHub、Box のテンプレート、カスタムを選ばせる。
- 認可サーバーを検出したとき、UpstreamOAuth は、認可サーバーの `issuer`、エンドポイント、スコープを表示だけで示し、保存の前に管理者に確かめさせる。
- 自動で登録できる認可サーバーを検出したとき、UpstreamOAuth は、クライアント ID とシークレットの入力を求めずに保存させる。
- 自動で登録できない認可サーバーを検出したとき、UpstreamOAuth は、クライアント ID とシークレットを入力させる。
- 検出に失敗したとき、UpstreamOAuth は、理由を示し、テンプレートとカスタムの選択を続けさせる。
- 管理者がテンプレートを選んだとき、UpstreamOAuth は、エンドポイント、クライアントの認証方式、スコープに初期値を入れる。
- 管理者が登録を終えたときと、保存済みのコネクタを開いたとき、UpstreamOAuth は、外部サービスに登録するリダイレクト URL を示す。
- 管理者が `issuer` を持つコネクタを開いたとき、UpstreamOAuth は、REQ-UPSTREAMOAUTH-021 が変更を拒む項目を編集させない。
- **判断**：テンプレートのスコープは、読み取りの用途に絞った最小の値にする。広い初期値を入れると、管理者が確かめずに保存した範囲までエージェントが呼べるためである。
- **判断**：リダイレクト URL はコネクタの ID を含み、登録の後に決まる。登録の後にも外部サービスの側へ登録できるので、ID を先に予約しない。
- **判断**：選んだテンプレートを保存しない。保存するコネクタは入力した値だけで決まり、テンプレートを改めても登録済みのコネクタは変わらない。

#### REQ-UPSTREAMOAUTH-020 中継先の URL から、必要な認証と認可サーバーを検出して管理者に示す

- 管理者が管理 API の `discoveries` に中継先の URL を指定したとき、UpstreamOAuth は、資格情報のない MCP の要求を一度だけ送り、保護リソースのメタデータ（RFC 9728）と認可サーバーのメタデータを読み、200 と検出の結果を返し、何も保存しない。
- 保護リソースのメタデータを探すとき、UpstreamOAuth は、401 の `WWW-Authenticate` の `resource_metadata`、中継先のパスを継いだ well-known URL、オリジン直下の well-known URL の順に試し、404 の応答では次の URL へ進む。
- 認可サーバーのメタデータを探すとき、UpstreamOAuth は、RFC 8414 の URL、OpenID Connect Discovery のパスを挿入した URL、パスの後に加えた URL の順に試し、404 の応答では次の URL へ進む。
- 保護リソースのメタデータがテナントの IdP の発行者を認可サーバーとして宣言するとき、UpstreamOAuth は、`authentication` に `tenant_token` を返す。
- 宣言した先頭の認可サーバーのメタデータが使えるとき、UpstreamOAuth は、`authentication` に `upstream_oauth` を返し、`issuer`、エンドポイント、スコープの候補、選んだ登録方法を示す。
- 401 の `WWW-Authenticate` が `scope` を持つとき、UpstreamOAuth は、その値をスコープの候補にする。
- 401 の `WWW-Authenticate` が `scope` を持たないとき、UpstreamOAuth は、保護リソースのメタデータの `scopes_supported` をスコープの候補にする。
- 認可サーバーの `scopes_supported` が `offline_access` を含むとき、UpstreamOAuth は、更新トークンを得られるように、スコープの候補へ `offline_access` を加える。
- 検出できない場合、UpstreamOAuth は、`authentication` に `unknown` を返し、次の表の理由を `failure` に示す。

| `failure` | 条件 |
| --- | --- |
| `authentication_not_required` | 資格情報のない要求が成功し、メタデータがない |
| `metadata_not_found` | 保護リソースのメタデータがどの URL にもない |
| `metadata_invalid` | 保護リソースのメタデータを読めないか、認可サーバーを宣言していない |
| `resource_mismatch` | メタデータの `resource` が中継先の URL と一致しない。オリジン直下のメタデータでは、オリジンとも一致しない |
| `authorization_server_metadata_not_found` | 認可サーバーのメタデータがどの URL にもない |
| `authorization_server_metadata_invalid` | 認可サーバーのメタデータを読めないか、エンドポイントが REQ-UPSTREAMOAUTH-001 の検証を通らない |
| `issuer_mismatch` | メタデータの `issuer` が、宣言された認可サーバーの値と一致しない |
| `pkce_not_supported` | `code_challenge_methods_supported` が `S256` を含まない |
| `unreachable` | 接続できないか、公開アドレスでないか、時間内に応答しない |

- 中継先の URL が REQ-UPSTREAMOAUTH-001 のエンドポイントの検証を通らない場合、UpstreamOAuth は、400 と `invalid_request` で拒否し、外へ接続しない。
- メタデータが示す URL が HTTPS でない場合、UpstreamOAuth は、その URL へ接続しない。
- 検出の要求を送るとき、UpstreamOAuth は、[REQ-UPSTREAMOAUTH-010](execution.md#req-upstreamoauth-010-外向きの要求は公開アドレスだけへ送りリダイレクトを追わない) の宛先の制限に従い、一つの本文を 64 KiB、全体を 15 秒で打ち切る。
- 同じ管理者の検出が 60 秒に 20 回を超えた場合、UpstreamOAuth は、429 と `Retry-After` で拒否し、外へ接続しない。
- 検出の回数を数えるとき、UpstreamOAuth は、[ツール名の取得](../../mcp-gateway/features/management.md#req-mcpgateway-039-管理者は上流のツール名を取得して規則の候補にできる)と合わせて台ごとに数える。
- **判断**：先頭の認可サーバーだけを使う。複数を宣言する MCP サーバーで管理者に選ばせると、判断の材料がないまま選択だけが増える。

#### REQ-UPSTREAMOAUTH-021 検出した認可サーバーには、管理者が確かめた発行者だけを使って接続を登録する

- 管理者が管理 API の `connectors/discovered` に名前、中継先の URL、確かめた `issuer`、スコープを指定したとき、UpstreamOAuth は、REQ-UPSTREAMOAUTH-020 の検出をやり直し、得たエンドポイント、`issuer`、`resource` を持つコネクタを作る。
- 資格情報のない登録を受けたとき、UpstreamOAuth は、次の表の先に当てはまる方法で登録する。

| 方法 | 条件 | 登録 |
| --- | --- | --- |
| `client_id_metadata_document` | メタデータの `client_id_metadata_document_supported` が真で、クライアント認証の `none` を拒まず、ゲートウェイの公開 URL が公開の HTTPS の URL である | クライアント ID に REQ-UPSTREAMOAUTH-022 の文書の URL を使う |
| `dynamic` | メタデータが `registration_endpoint` を持つ | RFC 7591 の登録を一度だけ要求し、応答のクライアント ID とシークレットを保存する |

- 登録がクライアント ID とシークレットを持つとき、UpstreamOAuth は、その値を使う `manual` のコネクタを作り、自動の登録を行わない。
- 動的に登録するとき、UpstreamOAuth は、コネクタのリダイレクト URL だけを `redirect_uris` に載せ、`application_type` を `web` にし、認可サーバーが対応するクライアント認証を `none`、`client_secret_basic`、`client_secret_post` の順に選ぶ。
- やり直した検出の結果が確かめた `issuer` と異なるか、検出に失敗した場合、UpstreamOAuth は、409 と `authorization_server_changed` で拒否し、コネクタを作らない。
- 使える方法がないか、動的な登録を認可サーバーが拒否した場合、UpstreamOAuth は、409 と `client_registration_failed` で拒否し、コネクタを作らない。
- 動的な登録の応答が、クライアント ID を持たないか、選んだ認証に要るシークレットを持たないか、期限のあるシークレットを持つ場合、UpstreamOAuth は、登録の失敗として扱う。
- 動的な登録で得たシークレットを保存するとき、UpstreamOAuth は、[REQ-UPSTREAMOAUTH-003](connection.md#req-upstreamoauth-003-保管するシークレットはレコードに束縛して暗号化する) に従って暗号化し、応答とイベントに含めない。
- コネクタを返すとき、UpstreamOAuth は、`registration_method` と、検出した `issuer` を含める。
- `issuer` を持つコネクタの更新が、エンドポイントを変えるか、`manual` でない登録のクライアント ID、シークレット、認証方式を変える場合、UpstreamOAuth は、400 と `invalid_connector` で拒否し、コネクタを変えない。
- **判断**：エンドポイントを要求の本文から受け取らない。本文の値を検出した値として保存すると、MCP サーバーが宣言していない認可サーバーへ利用者を誘導できる。
- **判断**：期限のあるシークレットを受け入れない。期限の後に、すべての本人の更新が止まるためである。登録の更新（RFC 7592）は扱わない。
- **判断**：認可サーバーに登録したクライアントは、コネクタを消しても残る。残留は[リスク](../risks.md)に記す。

#### REQ-UPSTREAMOAUTH-022 クライアント ID の文書を、コネクタごとに公開する

- `client_id_metadata_document` のコネクタの文書を要求されたとき、UpstreamOAuth は、接続画面の URL に `/{connector_id}/client` を継いだ URL で、認証を求めず、200 と、`client_id`、`client_name`、`redirect_uris`、`grant_types`、`response_types`、`token_endpoint_auth_method` を持つ JSON を返す。
- 文書を返すとき、UpstreamOAuth は、`client_id` をその文書の URL と一致させ、`redirect_uris` をコネクタのリダイレクト URL 一つにし、`token_endpoint_auth_method` を `none` にする。
- 文書を返すとき、UpstreamOAuth は、コネクタの名前、テナントの名前、スコープを含めない。
- コネクタが存在しないか、`disabled` か、ほかの方法で登録したものである場合、UpstreamOAuth は、404 を返す。
- **判断**：文書をコネクタごとに分ける。リダイレクト URL がコネクタごとに異なるので、認可サーバーごとの応答を取り違えない。

### 管理者によるコネクタの無効化と削除

#### REQ-UPSTREAMOAUTH-002 無効化は連携と実行を次の要求から止め、削除は接続も消す

- 管理者がコネクタの `status` を `disabled` にしたとき、UpstreamOAuth は、接続を保持し、以後の連携の開始と代理実行を拒否する。
- 管理者が `disabled` のコネクタを `active` へ戻したとき、UpstreamOAuth は、保持した接続での代理実行を再び許す。
- 管理者がコネクタを削除したとき、UpstreamOAuth は、コネクタと接続と進行中の連携を消し、204 を返し、`UpstreamOAuthConnectorDeleted` を発行する。
- **判断**：削除では上流へ失効を試みない。接続の数だけ外部呼び出しが要り、失敗を管理者の操作の結果にできないためである。残留は[リスク](../risks.md)に記す。
