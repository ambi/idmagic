# 管理 API の認可

## 概要

この文書は、OAuth2 の管理 API の認可と、ロールポリシーの確認の仕様である。

| 項目 | 内容 |
| --- | --- |
| 責務 | 管理 API のクライアントのリソースごとのスコープによる認可、管理者が見えるロールポリシーの一覧 |
| 行為者 | 管理 API のクライアント、テナント管理者 |
| 扱わないもの | システム全体の認可は[認可設計](../../../design/security/authorization.md)が扱う |

## モデル

すべての認可の判定は AuthZEN の形式の `authorize()` ポートを通り、規則表が要件の論理積を評価する。
判定を返せない場合、事実が欠けている場合、ストアへ到達できない場合のいずれも、許可へ退避しない。

- **判断**：AuthZEN 型のポートを使う理由は、[ポリシーの境界をまたぐ認可の判断を AuthZEN 型のポートに通す](../decisions.md#ポリシーの境界をまたぐ認可の判断を-authzen-型のポートに通す)。

## 操作

### 管理 API のクライアントによる操作

#### REQ-OAUTH2-003 管理 API クライアントは OAuth リソースのスコープで許可された操作だけを実行できる

- 管理者の API アクセストークンで OAuth2 の管理 API を要求されたとき、OAuth2 は、`oauth-clients:read` で OAuth2 のクライアントの参照を、`oauth-clients:write` でその変更を、`mcp-resource-servers:read` と `mcp-resource-servers:write` で MCP のリソースサーバーと Cross App Access の許可の参照と変更を許可する。
- 読み取りのスコープだけで変更を要求されるか、別のリソースのスコープで操作を要求された場合、OAuth2 は、403 と `insufficient_scope` で拒否する。
- トークンのテナントとリクエスト先のテナントが一致しない場合、OAuth2 は、401 と `invalid_token` で拒否する。
- `authorize()` のポートが判定を返せないか、事実が欠けているか、ストアへ到達できない場合、OAuth2 は、許可せずに拒否する。
- **例**：EX-OAUTH2-003-01、EX-OAUTH2-003-02、EX-OAUTH2-003-03、EX-OAUTH2-003-04

### 管理者によるロールポリシーの確認

#### REQ-OAUTH2-004 管理者は自身に可視なロールポリシーを確認できる

- `admin` か `system_admin` のロールを持つ管理者がロールポリシーの一覧を取得したとき、OAuth2 は、200 と、参照できるロール、権限、対応する HTTP のインターフェースを返す。
- デフォルトのテナントの管理者がデフォルトのテナントで一覧を取得したとき、OAuth2 は、システム全体のロールも含めて返す。
- `admin` も `system_admin` も持たない主体が一覧を要求した場合、OAuth2 は、403 と `access_denied` で拒否する。
- **例**：EX-OAUTH2-004-01、EX-OAUTH2-004-02

### 管理者による認可詳細の種類の管理

#### REQ-OAUTH2-051 管理者は認可詳細の種類を登録、更新、削除できる

- 管理者が影響度を登録するとき、OAuth2 は、REQ-OAUTH2-097 の規則を適用する。
- 管理者が認可詳細の種類を一覧か取得したとき、OAuth2 は、200 とテナントの種類を返す。
- 管理者が新しい名前の種類を作成したとき、OAuth2 は、201 と種類を返す。
- 管理者が種類を更新したとき、OAuth2 は、200 と更新した種類を返す。
- 管理者が種類を削除したとき、OAuth2 は、204 を返す。
- JSON として読めない本文か `type` のない作成を受けた場合、OAuth2 は、400 と `invalid_request` で拒否する。
- 同じ名前の種類がある作成を受けた場合、OAuth2 は、409 と `type_exists` で拒否する。
- 存在しない種類の取得か更新を受けた場合、OAuth2 は、404 と `type_not_found` で拒否する。
- 項目の規則を検証できないか、未知の項目の意味を含む種類を受けた場合、OAuth2 は、422 と `invalid_type` で拒否し、種類を保存しない。

### 管理者による MCP のリソースサーバーの管理

#### REQ-OAUTH2-052 管理者は MCP のリソースサーバーを登録、更新、削除できる

- 管理者がスコープの影響度を登録するとき、OAuth2 は、REQ-OAUTH2-097 の規則を適用する。
- 管理者が MCP のリソースサーバーを一覧か取得したとき、OAuth2 は、200 とテナントのリソースサーバーを返す。
- 管理者が新しい `resource` のリソースサーバーを作成したとき、OAuth2 は、201 とリソースサーバーを返す。
- 管理者がリソースサーバーを更新したとき、OAuth2 は、200 と更新したリソースサーバーを返す。
- 管理者がリソースサーバーを削除したとき、OAuth2 は、204 を返す。
- JSON として読めない本文か `resource` のない作成を受けた場合、OAuth2 は、400 と `invalid_request` で拒否する。
- 同じ `resource` のリソースサーバーがある作成を受けた場合、OAuth2 は、409 と `resource_exists` で拒否する。
- 存在しないリソースサーバーの取得か更新を受けた場合、OAuth2 は、404 と `resource_server_not_found` で拒否する。
- 検証を通らないリソースサーバーを受けた場合、OAuth2 は、400 と `invalid_resource_server` で拒否し、保存しない。
- 登録を読んだ後に別の要求が登録を変更か削除した場合、OAuth2 は、409 と `resource_server_conflict` で古い更新を拒否し、割当の識別とメタデータを上書きしない。

#### REQ-OAUTH2-064 接続先はスコープを持ち、操作の規則と Gateway の項目を持たない

- 接続先の作成か更新の本文が `client_id`、`hosting`、`downstream`、`access_rules` のどれかを持つ場合、OAuth2 は、400 と `invalid_request` で拒否し、保存しない。
- `scopes` を省略か空の配列で作成したとき、OAuth2 は、登録のスコープを空にして保存する。
- 管理者が接続先を編集するとき、OAuth2 は、登録のスコープを詳細設定に置く。
- `scopes` が段階のスコープ（`mcp.read`、`mcp.write`、`mcp.destructive`）を含む場合、OAuth2 は、400 と `invalid_resource_server` で拒否し、保存しない。
- **判断**：Gateway が執行する構成では、トークンが持つべきスコープは段階のスコープ（[REQ-OAUTH2-124](token.md#req-oauth2-124-接続先宛てのトークンは要求した段階のスコープを主体の現在の割当に絞って発行する)）だけであり、管理者にスコープ名を考えさせない。登録のスコープは、サーバー自身がトークンを検査する構成で、サーバーが定めた名前に使う。
- **判断**：操作の規則を登録に持たない。ツールの集合と変更度の正本は Gateway の規則である（ADR-ARCH-008）。ツール以外の操作の規則は、評価を求める入口がツールの呼び出しだけを受け付けるので、使われる経路がない。
- **判断**：Gateway のクライアント、配置方法、上流の宛先を接続先に持たせない。Gateway を使わない接続先にはどれも要らず、一つの Gateway が複数の接続先を中継するので、Gateway の登録（REQ-OAUTH2-127）が持つ。

#### REQ-OAUTH2-140 IdMagic 経由の中継を選んだ接続先の登録は、接続先とマネージド型の Gateway の上流を一度に保存する

- 管理者が `relay` に公開パス、上流の URL、認証の方式を指定して接続先を作成したとき、OAuth2 は、公開パスから決まる公開 URL（[REQ-OAUTH2-091](hosted-mcp.md#req-oauth2-091-マネージド型の-gateway-の上流は公開パスから決まる公開-url-と上流の-url-と認証の方式を持つ)）を `resource` にした接続先と、その接続先に対応するマネージド型の Gateway の上流を一体に保存し、201 と接続先を返す。
- 中継の上流を保存するとき、OAuth2 は、テナントのマネージド型の Gateway のうち、上流が 50 件未満で、`token_exchange` の中継ではクライアントが Token Exchange のグラントを持つ、作成時刻が最も古いものへ加える。
- 上流を加えられるマネージド型の Gateway がないとき、OAuth2 は、Token Exchange のグラントを持つ機密のクライアントと、そのクライアントに束縛したマネージド型の Gateway を作り、クライアントシークレットを応答に含めない。
- `token_exchange` の中継で上流の URL を `resource` に持つ接続先がテナントにないとき、OAuth2 は、上流の URL を `resource` にし、DPoP の束縛を必須にした接続先を、同じ保存で作る。
- 管理者が `upstream_oauth` の中継に `connector` を指定したとき、OAuth2 は、[REQ-UPSTREAMOAUTH-001](../../upstream-oauth/features/connector.md#req-upstreamoauth-001-管理者は検証を通ったコネクタを管理できクライアントシークレットは応答に現れない) の検証を通ったコネクタを UpstreamOAuth に作らせ、上流に結び、クライアントシークレットを応答に含めない。
- 管理者が `upstream_oauth` の中継に `discovered_connector` を指定したとき、OAuth2 は、[REQ-UPSTREAMOAUTH-021](../../upstream-oauth/features/connector.md#req-upstreamoauth-021-検出した認可サーバーには管理者が確かめた発行者だけを使って接続を登録する) のコネクタを UpstreamOAuth に作らせ、上流に結ぶ。
- `relay` と `resource` の両方を持つ作成か、`relay` を持つ更新を受けた場合、OAuth2 は、400 と `invalid_request` で拒否し、何も保存しない。
- `discovered_connector` を `connector`、`connector_id`、`token_exchange` のどれかと同時に指定した場合、OAuth2 は、400 と `invalid_request` で拒否し、何も保存しない。
- `connector` を `connector_id` か `token_exchange` と同時に指定したか、`connector` がコネクタの検証を通らない場合、OAuth2 は、400 と `invalid_request` で拒否し、何も保存しない。
- `connector` か `discovered_connector` と同じ名前のコネクタがテナントにある場合、OAuth2 は、409 と `connector_conflict` で拒否し、何も保存しない。
- コネクタを作った後に中継の保存が失敗した場合、OAuth2 は、作ったコネクタを消してから拒否する。
- 中継の公開パス、上流の URL、認証の方式、規則が Gateway の上流の検証（REQ-OAUTH2-091、REQ-OAUTH2-123、REQ-OAUTH2-127、REQ-OAUTH2-135）を通らない場合、OAuth2 は、Gateway の保存と同じ状態とエラーで拒否し、接続先、Gateway、クライアントのどれも保存しない。
- 公開 URL を `resource` に持つ接続先がテナントにある場合、OAuth2 は、409 と `resource_exists` で拒否し、何も保存しない。
- 上流を加える Gateway を別の要求が変更か削除した場合、OAuth2 は、409 と `mcp_gateway_conflict` で拒否し、接続先を保存しない。
- 鍵の提供元を利用できない場合、OAuth2 は、503 と `temporarily_unavailable` で拒否し、接続先と Gateway を保存しない。
- 管理者が管理コンソールで MCP サーバーの登録画面を開いたとき、OAuth2 は、名前と URL だけを入力させ、登録した後に、使えるユーザーとエージェントを決める画面を開く。
- 管理者がゲートウェイ コンソールで MCP サーバーの追加画面を開いたとき、OAuth2 は、名前、公開パスと公開 URL、中継先の URL、認証、公開するツールを入力させ、保存した後に、割当を決める画面へのリンクを示す。
- 管理者が中継する MCP サーバーを管理コンソールで編集するとき、OAuth2 は、名前と URL を変更させず、ゲートウェイ コンソールのその MCP サーバーへのリンクを示す。
- **判断**：管理者に MCP サーバーだけを登録させ、Gateway の作成を先に求めない。[登録の流れの判断](../decisions.md#adr-oauth2-012)で比べた製品の多くがこの順序を採る。
- **判断**：上流の接続先を同時に作る。同じ MCP サーバーを管理者に二度登録させないためであり、登録は割当を伴わないので、誰にも権限を与えない。

#### REQ-OAUTH2-133 接続先はアクセストークンの有効期間を持つ

- 管理者が接続先を作成または更新するとき、OAuth2 は、`access_token_ttl_seconds` を 60〜600 の整数として保存し、一覧と詳細を含む管理 API の応答に載せる。
- 作成で省略したとき、OAuth2 は、600 秒を保存する。
- 更新で省略したとき、OAuth2 は、保存済みの値を維持する。
- 範囲外の値を指定したとき、OAuth2 は、400 で拒否し、保存しない。
- **判断**：有効期間を画面で編集させない。上限の 600 秒を短くする必要は限られ、API で変えられる。

#### REQ-OAUTH2-137 接続先は DPoP の束縛を求めるかを持つ

- 管理者が接続先を作成または更新するとき、OAuth2 は、`dpop_bound_access_tokens_required` を真偽値として保存し、一覧と詳細の応答に含める。
- 作成で省略したとき、OAuth2 は、`resource` の保護リソースのメタデータ（RFC 9728）を読み、`resource` が登録の値と一致し、`dpop_bound_access_tokens_required` が真である登録だけを必須とし、それ以外を不要として保存する。
- メタデータを読むとき、OAuth2 は、[REQ-OAUTH2-095](#req-oauth2-095-公開された-mcp-サーバーからの取得は-prm-が-idmagic-を信頼すると宣言した宛先へだけ一覧取得用のトークンを送る) と同じ URL の順と宛先の制限に従い、資格情報を送らず、5 秒で打ち切る。
- `relay` のある作成で省略したとき、OAuth2 は、メタデータを読まずに不要として保存する。
- 属性を持たない既存の登録では、OAuth2 は、DPoP の束縛を必須として扱う。
- 更新で省略したとき、OAuth2 は、保存済みの値を維持する。
- 接続先の保護リソースのメタデータを返すとき、OAuth2 は、同じ値を `dpop_bound_access_tokens_required` に含める。
- **判断**：必須のデフォルトでは、DPoP を使わない AI クライアントや Gateway が、名前と URL だけの登録ではつながらない。MCP サーバーの宣言に従えば、管理者に DPoP を判断させずに済む。Bearer のトークンが盗まれたときのリスクは[脅威モデル](../../../design/security/threat-model.md)に記す。

#### REQ-OAUTH2-117 セルフホスト型の Gateway の上流は、交換で得るトークンの宛先を持てる

- 管理者がセルフホスト型の Gateway の上流に `downstream` の `resource` と `scopes` を指定したとき、OAuth2 は、それを上流の宛先として保存し、応答に含める。
- 上流が `downstream` を持たないとき、OAuth2 は、その上流に交換先を持たせない。
- マネージド型の Gateway の上流に宛先を指定した場合、OAuth2 は、400 と `invalid_mcp_gateway` で拒否し、Gateway を変えない。
- 宛先の `resource` が `https` の絶対 URL でないか、フラグメントを持つか、上流の接続先の `resource` と同じである場合、OAuth2 は、400 と `invalid_mcp_gateway` で拒否し、Gateway を変えない。
- 宛先の `scopes` が空か、33 件以上か、重複を含むか、空白を含むか空の文字列を含むか、`offline_access` か `account:` で始まるスコープを含む場合、OAuth2 は、400 と `invalid_mcp_gateway` で拒否し、Gateway を変えない。
- 管理者がセルフホスト型の Gateway の上流を編集するとき、OAuth2 は、上流の宛先の `resource` とスコープの入力欄を、交換を使う構成の詳細設定に置き、入力した宛先を設定ファイルのその上流の `downstream.resource` に書く値として設定の例に示す。
- **判断**：宛先を Gateway の上流の属性にし、上流を別のリソースサーバーとして登録させない。上流はゲートウェイの交換でだけトークンを受け取り、メタデータを公開する必要も、評価の規則を持つ必要もない。
- **判断**：`offline_access` を宛先のスコープにしない。交換のトークンは呼び出しごとに得るので、リフレッシュする理由がない。`account:` のスコープは IdMagic 自身の API のものなので、上流へ渡さない。

#### REQ-OAUTH2-127 Gateway の登録は、接続先と別に、配置方法、Gateway のクライアント、上流の一覧を持って保存される

- 管理者が `POST /api/admin/v1/mcp-gateways` で名前、配置方法、Gateway のクライアントの `client_id`、上流の一覧を指定したとき、OAuth2 は、Gateway を保存し、201 と、上流ごとに接続先の `resource` を加えた Gateway を返す。
- 管理者が Gateway を一覧か取得したとき、OAuth2 は、200 とテナントの Gateway を返す。
- 管理者が `PATCH` で Gateway を更新したとき、OAuth2 は、本文にある項目だけを変え、`upstreams` と `aggregations` は送った一覧で全体を置き換え、200 と更新した Gateway を返す。
- 管理者が Gateway を削除したとき、OAuth2 は、204 を返し、上流の接続先と Gateway のクライアントを削除しない。
- Gateway を保存か削除したとき、OAuth2 は、次の要求から、公開 URL の解決と Gateway のクライアントの評価に新しい登録を使う。
- JSON として読めない本文か、未知の項目を持つ本文を受けた場合、OAuth2 は、400 と `invalid_request` で拒否する。
- 作成で配置方法か `client_id` がないか、更新で配置方法を変えようとした場合、OAuth2 は、400 と `invalid_mcp_gateway` で拒否し、Gateway を変えない。
- `client_id` が、テナントにないクライアント、機密でないクライアント、同じテナントの別の Gateway に束縛済みのクライアントである場合、OAuth2 は、400 と `invalid_mcp_gateway` で拒否し、Gateway を変えない。
- 上流の公開パスが `^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$` の形でないか、同じ Gateway の上流と集約の中で重複するか、マネージド型でテナントのほかの Gateway の公開パスと重複する場合、OAuth2 は、400 と `invalid_mcp_gateway` で拒否し、Gateway を変えない。
- 上流か集約の接続先が同じテナントにないか、同じテナントのほかの上流か集約に対応済みである場合、OAuth2 は、400 と `invalid_mcp_gateway` で拒否し、Gateway を変えない。
- セルフホスト型の上流が `upstream_url`、`authentication`、`connector_id`、`allowed_origins` のどれかを持つ場合、OAuth2 は、400 と `invalid_mcp_gateway` で拒否し、Gateway を変えない。
- 上流が 50 件を超えるか、集約が 20 件を超える場合、OAuth2 は、400 と `invalid_mcp_gateway` で拒否し、Gateway を変えない。
- 存在しない Gateway の取得か更新を受けた場合、OAuth2 は、404 と `mcp_gateway_not_found` で拒否する。
- Gateway を読んだ後に別の要求が Gateway を変更か削除した場合、OAuth2 は、409 と `mcp_gateway_conflict` で古い更新を拒否する。
- 別テナントの Gateway の取得、更新、削除を受けたとき、OAuth2 は、存在しない Gateway と同じに扱い、Gateway を変えない。
- `upstream_oauth` の上流を持つ本文を、`connectors:write` を持たない API アクセストークンで受けた場合、OAuth2 は、403 と `insufficient_scope` で拒否し、何も保存しない。
- `upstream_oauth` の `relay` を持つ接続先の作成を、`connectors:write` を持たない API アクセストークンで受けた場合、OAuth2 は、403 と `insufficient_scope` で拒否し、何も保存しない。
- 管理者がゲートウェイ コンソールを開いたとき、OAuth2 は、中継する MCP サーバー、集約、自分で運用するゲートウェイを別の画面に示し、マネージド型の Gateway を選ばせない。
- 管理者がセルフホスト型の Gateway の画面で上流を加えるとき、OAuth2 は、公開パスと接続先を示し、接続先を新しく作るか、どの上流にも対応していない既存の接続先から選ばせる。
- **判断**：`upstream_oauth` の上流の保存に `connectors:write` を求める。上流の URL は本人の外部サービスのトークンの送信先を決めるので、コネクタを変えられないトークンに送信先だけを変えさせない。
- **判断**：Gateway を接続先と別の登録にする。一つの Gateway が複数の接続先を中継し、Gateway を使わない接続先には配置方法も Gateway のクライアントも要らない。登録は OAuth2 が持つ。評価、トークン交換、マネージド型の転送がすべて OAuth2 にあり、別のモジュールに置くと読み取りの依存が増えるだけである。
- **判断**：一つの接続先は一つの上流か集約にだけ対応する。評価は Gateway のクライアントと `resource` から接続先を一つに決め（REQ-OAUTH2-062）、規則と回数の上限は上流ごとに持つので、二つの上流が同じ接続先を中継すると、どちらの規則で評価したかが一つに決まらない。
- **判断**：マネージド型の公開パスをテナントの中で一意にする。公開 URL は `{issuer}/mcp/{公開パス}` であり、Gateway の識別子を含めないので、Gateway をまたいで衝突させない。

#### REQ-OAUTH2-128 Gateway の上流か集約が参照する接続先の削除は 409 で拒否される

- 管理者が、Gateway の上流か集約が参照する接続先の削除を要求した場合、OAuth2 は、409 と `resource_server_in_use` で拒否し、接続先と Gateway を変えない。
- 管理者が接続先の一覧で参照された接続先の削除を確認するとき、OAuth2 は、拒否の理由と、参照している Gateway の画面へのリンクを示す。
- **判断**：参照された接続先を Gateway ごと消さない。公開 URL と規則が黙って消えると、AI クライアントの接続が理由の分からない 404 になる。

#### REQ-OAUTH2-085 ツールの操作の識別子はサーバーが所有し、削除と再登録で引き継がない (superseded by REQ-OAUTH2-123)

ツールを接続先の登録に持たなくなり、操作はツール名で識別する。古い更新の拒否は [REQ-OAUTH2-052](#req-oauth2-052-管理者は-mcp-のリソースサーバーを登録更新削除できる) に移した。

### 管理者による MCP リソースサーバーの準備

#### REQ-OAUTH2-087 管理者はカタログのツールを公開中のツールと区別して確認できる (superseded by REQ-OAUTH2-123)

ツールのカタログをなくした。ツールの候補は、公開された MCP サーバーからの取得（REQ-OAUTH2-095）の結果から Gateway の規則へ入れる。

#### REQ-OAUTH2-088 管理コンソールは Gateway の登録で Gateway のクライアントを作成して紐付け、配置の設定を示す

- 管理者がゲートウェイ コンソールで自分で運用するゲートウェイを登録したとき、OAuth2 は、`client_credentials` と Token Exchange のグラントを持つ機密のサービスクライアントを作成し、その `client_id` を紐付けたセルフホスト型の Gateway の登録を作成する。
- 登録画面では、OAuth2 は、名前だけを入力させ、配置方法と既存のクライアントを選ばせない。
- 登録が完了したとき、OAuth2 は、「ゲートウェイの資格情報」として `client_id` を示し、クライアントシークレットを一度だけ示す。
- セルフホスト型 Gateway の詳細では、OAuth2 は、上流ごとの `resource`、realm の URL、各上流の `rules` の雛形を含む設定の例と、保護する MCP サーバーの URL およびシークレットを置くファイルの指定方法を示す。
- クライアントの作成後に登録の作成が失敗した場合、OAuth2 は、作成したクライアントを保持し、クライアントを再作成せず登録の作成だけを再試行できるようにする。
- **判断**：セルフホスト型では二つの作成を画面で順に呼ぶ。資格情報の一体の作成（REQ-IDMANAGEMENT-104）と同じ部分失敗の扱いにし、一度だけ示すシークレットを画面に残すためである。シークレットを示さないマネージド型の中継は、一つの API で保存する（REQ-OAUTH2-140）。

#### REQ-OAUTH2-102 管理者はセルフホスト型の接続 URL と対応条件を登録後にも確認できる

- **上位の要件**：[REQ-OAUTH2-100](hosted-mcp.md#req-oauth2-100-管理者は接続-url-と対応条件を登録後にも確認できる)
- 管理者がセルフホスト型の登録結果か一覧の詳細を開いたとき、OAuth2 は、登録の `resource` をコピー可能な接続 URL として示し、Gateway をその URL で公開することを示す。
- セルフホスト型の接続の案内を示すとき、OAuth2 は、MCP 2026-07-28 の stateless HTTP に対応したクライアントを使うことと、`proxy` のモードでだけ `tools/list` を現在の割当で絞り、URL の elicitation で人の承認へ導き、`envoy_ext_authz` のモードではその二つが働かないことを示す。
- セルフホスト型の接続の案内を示すとき、OAuth2 は、Gateway の規則へのツールと変更度の記入、Agent と本人への利用割当、クライアントの認可を経て呼び出す順序と、Gateway のクライアントの資格情報を MCP クライアントへ配らないことを示す。
- **判断**：クライアントごとの設定例は示さない。クライアントの設定画面はバージョンごとに変わり、接続 URL と認可の `resource` を同じ値にすれば足りるためである。

#### REQ-OAUTH2-090 管理コンソールはツールの承認、上限、条件を行の入力欄で編集させる (superseded by REQ-OAUTH2-123)

承認、上限、条件は接続先の規則から Gateway の規則へ移り、マネージド型の規則は [REQ-OAUTH2-123](hosted-mcp.md#req-oauth2-123-マネージド型の-gateway-の規則は上流ごとに保存され次の要求から適用される) の欄で編集する。

### 管理者による接続先の利用の許可

MCP サーバーの画面（`/admin/mcp-resource-servers/{id}`）は、その MCP サーバーを使うための許可を一か所に集める。
使えるユーザー、使えるエージェント、接続の手順を同じ画面に置く。

#### REQ-OAUTH2-119 管理者は MCP サーバーの画面で、使えるユーザーと使えるエージェントを分けて割り当てる

- 管理者が MCP サーバーの画面を開いたとき、OAuth2 は、割当を「使えるユーザー」（ユーザーと人の Group）と「使えるエージェント」（Agent、エージェントの Group、WAG の発行ポリシー）の二つの一覧に分け、種類、名前、段階とともに示す。
- OAuth2 は、二つの一覧に、ユーザーの代理での利用には両方の割当が要り、エージェント自身の ID での利用にはエージェントの割当だけで足りることを示す。
- 管理者が一方の一覧から追加するとき、OAuth2 は、その一覧に属する種類の主体だけを候補に示す。
- 管理者が MCP サーバーの画面を開いたとき、OAuth2 は、MCP サーバーの `resource` の URL と、Claude Code での接続の手順（`claude mcp add --transport http <名前> <URL>`）を、マネージド型の Gateway の上流と集約でも同じ形で示す。
- 管理者が MCP サーバーの画面を開いたとき、OAuth2 は、三つの段階（読み取りだけ、取り消せる変更まで、すべて）ごとに、トークンに載る段階のスコープと、その段階が含むツールの変更度を示し、変更度のないツールが「すべて」にだけ含まれることを示す。
- 管理者がマネージド型の MCP サーバーの画面を開いたとき、OAuth2 は、各段階に、規則の変更度からその段階が含むツール名を示す。
- 管理者が種類を選び、名前で検索して主体を選び、段階を選んで追加を確定したとき、OAuth2 は、その主体のこの接続先への既存の割当を消し、選んだ段階の関係（REQ-AUTHORIZATION-016）を、REQ-AUTHORIZATION-002 の一つの差分として書く。
- Group を追加するとき、OAuth2 は、主体を `group#member` にし、Group の種別（人かエージェント）を示す。
- 管理者が割当の段階を変えて確定したとき、OAuth2 は、その主体の旧い段階の割当の削除と新しい段階の割当の追加を一つの差分として書く。
- 管理者が割当を取り消したとき、OAuth2 は、その主体のこの接続先へのすべての段階の割当を一つの差分として削除する。
- 管理者が主体を検索するとき、OAuth2 は、有効な利用者、Group、`active` の Agent のうち、この接続先にまだ割り当てていないものだけを候補に示す。
- 管理者が種類に WAG 発行ポリシーを選んだとき、OAuth2 は、接続先の `resource` を宛先とする発行ポリシーを、発行元の名前とクレーム条件で示し、選んだポリシーの主体を `wag_policy:<発行元 ID>/<発行ポリシー ID>` として書く。
- 発行ポリシーを取得できない場合、OAuth2 は、発行ポリシーの選択肢と名前を示せないことを表示し、ほかの種類の割当の操作を妨げない。
- 割当の一覧が取得上限に達した場合、OAuth2 は、ほかの割当が存在し得ることを示し、取消と段階の変更を確定させない。
- 追加、変更、取消が失敗した場合、OAuth2 は、失敗を表示し、選択を保持する。
- **判断**：割当済みの主体だけを一覧に出し、追加する主体を検索で選ばせる。テナントの主体が多くても画面の大きさが割当の数で決まるためである。Okta のアプリケーションの割り当ても、割当済みの一覧と検索による追加で構成する。
- **判断**：Group の所属は関係タプルへ同期せず、判定のたびに IdManagement から読む。動的グループの所属の変化はメンバーのイベントを発行せず、同期では変化を取りこぼすためである。

#### REQ-OAUTH2-120 管理者は接続先の画面で、利用者と Agent の組が実行できるかを判定の結論で確かめる (superseded by REQ-OAUTH2-119)

ユーザーとエージェントを別の一覧に分け、両方に載っている組が使えることを画面から読み取れるようにしたので、組を選んで確かめる操作は置かない。

#### REQ-OAUTH2-121 管理者は接続先の画面で、使ってよい AI アプリを選び、接続の手順を得る (superseded by REQ-OAUTH2-122)

AI クライアントは Agent として登録し（[REQ-IDMANAGEMENT-105](../../identity-management/features/agent.md)）、MCP サーバーの「使えるエージェント」に割り当てる。

### 管理者による MCP 接続の確認

#### REQ-OAUTH2-094 管理コンソールは Agent 詳細のアクセスの節で MCP 接続の確認項目と不足の案内を示す

- 管理者が Agent 詳細のアクセスの節を表示したとき、OAuth2 は、MCP リソースサーバーごとに、登録、割当、トークンの上限の確認項目の状態を示す。
- OAuth2 は、登録の項目で、登録が `Active` であることを確認する。
- OAuth2 は、割当の項目で、Agent が `active` であることと、資格情報を束縛していることと、REQ-AUTHORIZATION-016 の判定で Agent がどれかの段階を持つことを確認し、その段階のスコープを示す。
- 段階の判定を完了できない場合、OAuth2 は、割当の項目で、割当がないとは示さず、割当を確かめられないことを示す。
- OAuth2 は、違反時の扱いが `require_approval` の項目の違反と、ポリシー全体の `require_approval` を、トークンの上限の不足に数えない。
- OAuth2 は、トークンの上限の項目で、Agent 別とテナントのデフォルトの各層のガードレールについて、次の表の拒否を、拒否した層と種類で区別して示す（違反時の扱いの省略は [REQ-OAUTH2-073](guardrail.md#req-oauth2-073-agent-が関わるトークンの発行はグラントによらず関わるすべての-agent-のポリシーで評価される) と同じく `deny` とする）。

| 拒否の種類 | 不足とする条件 |
| --- | --- |
| 資源 | `allowed_resources` があり、この接続先の `resource` を含まず、違反時の扱いが `deny` である |
| 期限 | `expires_at` があり、表示した時刻がその時刻以降で、違反時の扱いが `deny` である |

- 管理者が Agent 詳細のアクセスの節を表示したとき、OAuth2 は、不足ごとに、不足している設定と、次の表の修正先を示す。

| 不足 | 修正先 |
| --- | --- |
| 登録が `Active` でない | MCP サーバーの編集画面へのリンク |
| Agent が `active` でない | Agent の編集画面へのリンク |
| 資格情報の束縛がない | Agent の資格情報の画面へのリンク |
| 割当がない、割当を確かめられない | 接続先の画面（REQ-OAUTH2-119）へのリンク |
| Agent 別のガードレールの拒否 | Agent のガードレールの編集画面へのリンク |
| テナントのデフォルトのガードレールの拒否 | 管理 API の `PUT /api/admin/v1/agent-guardrail-default`。管理コンソールに編集画面がないため、リンクを示さない |

- **判断**：アクセスの節の表示では MCP サーバーへ接続しない。表示のたびに外へ接続すると、閲覧が外向きの作用と流量を生むためである。ツールの変更度は Gateway の規則にあるので、ツールの単位の確認は示さない。

### 管理者による MCP サーバーからの取得

#### REQ-OAUTH2-095 公開された MCP サーバーからの取得は PRM が IdMagic を信頼すると宣言した宛先へだけ一覧取得用のトークンを送る

取得の宛先は、Gateway の上流ごとに決まり、セルフホスト型では上流の接続先の `resource`、マネージド型では `token_exchange` の上流 URL（上流の `upstream_url`）である。
取得したツールは保存せず、Gateway の規則の候補として応答で返す。
変更度の提案は、MCP のツールの注釈（デフォルトは `readOnlyHint` が偽、`destructiveHint` が真）から次の表で求める。

| 注釈 | 提案する変更度 |
| --- | --- |
| `readOnlyHint` が真 | `none` |
| `readOnlyHint` が偽で、`destructiveHint` が偽 | `reversible` |
| それ以外（`destructiveHint` が真か省略） | `irreversible` |

- 管理者が `POST /api/admin/v1/mcp-gateways/{id}/upstreams/{path}/tool-discovery` を要求したとき、OAuth2 は、取得の宛先の Protected Resource Metadata（RFC 9728）を取得し、200 と、メタデータと一覧の取得の結果と、一覧取得用の主体の `client_id` を返す。
- メタデータを取得するとき、OAuth2 は、取得の宛先の origin の `/.well-known/oauth-protected-resource` に取得の宛先の path を継いだ URL を GET する。
- path を継いだ URL が 404 を返し、取得の宛先の path が空でない場合、OAuth2 は、続けて path を継がない URL を GET する。
- 応答が 200 の JSON オブジェクトで、`resource` が取得の宛先と文字列として一致し、`authorization_servers` が文字列の配列であるとき、OAuth2 は、メタデータの `status` を `found` にし、`authorization_servers`、`scopes_supported`、テナントの issuer を含むかを返す。
- メタデータの `resource` が取得の宛先と異なる場合、OAuth2 は、`status` を `resource_mismatch` にし、メタデータの値を返さない。
- メタデータの URL がすべて 404 を返した場合、OAuth2 は、`status` を `not_found` にする。
- メタデータの応答が 200 と 404 以外か、JSON オブジェクトでないか、`authorization_servers` が文字列の配列でない場合、OAuth2 は、`status` を `invalid` にする。
- メタデータへ接続できない場合、OAuth2 は、`status` を `unreachable` にする。
- メタデータが `found` で `authorization_servers` がテナントの issuer を含むとき、OAuth2 は、[REQ-OAUTH2-096](#req-oauth2-096-一覧取得用のトークンは登録の資源だけを宛先とし-idmagic-のどの入口でも受け付けない) のトークンを付けて、取得の宛先へ 2026-07-28 バージョンの `tools/list` を送り、空文字列を含む文字列の `nextCursor` をたどり、`nextCursor` がないか `null` のページで一覧を終える。
- メタデータが `found` でないか、`authorization_servers` がテナントの issuer を含まない場合、OAuth2 は、トークンを発行せず、`tools/list` を送らず、一覧の `status` を `skipped` にする。
- 一覧の一ページ目が成功したとき、OAuth2 は、一覧の `status` を `fetched` にし、取得したツールごとに `name`、`title`、注釈の `readOnlyHint` と `destructiveHint`、提案する変更度を、100 件と 10 ページまでで返す。
- 一覧を上限で打ち切ったか、二ページ目以降が失敗した場合、OAuth2 は、一覧の `complete` を偽にする。
- 一ページ目が 401 を返した場合、OAuth2 は、一覧の `status` を `unauthorized` にする。
- 一ページ目が 403 を返した場合、OAuth2 は、一覧の `status` を `forbidden` にする。
- 一ページ目へ接続できない場合、OAuth2 は、一覧の `status` を `unreachable` にする。
- 一ページ目が 200 と 401 と 403 以外を返すか、JSON-RPC の結果でないか、空か 129 文字以上か重複したツール名を含む場合、OAuth2 は、一覧の `status` を `invalid_response` にする。
- 外へ接続するとき、OAuth2 は、HTTPS の取得の宛先とその origin のメタデータの URL だけへ、名前解決したすべてのアドレスを接続時に検査して接続し、非公開アドレスへは接続せず、リダイレクトを追わない。
- 転送プロキシの設定があるとき、OAuth2 は、[REQ-SYSTEM-038](../../system/features/startup-configuration.md#req-system-038-外向きの-http-通信は運用者の転送プロキシを検査済みの宛先に限って使う) の規則に従う。
- 外へ接続するとき、OAuth2 は、メタデータの本文を 64 KiB、一覧の一ページの本文を 4 MiB、一回の要求を 10 秒、取得の全体を 30 秒、ページを 10 までとし、上限を超えた要求を失敗として扱う。
- 取得が失敗したとき、OAuth2 は、自動で再試行しない。
- 取得を終えたとき、OAuth2 は、操作した管理者、上流の接続先、メタデータと一覧の `status` を持つ `McpToolDiscoveryAttempted` を発行し、トークンと応答の本文をログ、イベント、応答に含めない。
- Gateway が存在しない場合、OAuth2 は、404 と `mcp_gateway_not_found` で拒否する。
- 公開パスの上流がないか、上流の接続先が `Active` でないか、`token_exchange` 以外のマネージド型の上流であるか、取得の宛先が利用者情報、クエリ、フラグメント、非公開の IP リテラル、曖昧な path を持つ HTTPS の URL でない場合、OAuth2 は、400 と `invalid_mcp_gateway` で拒否し、外へ接続しない。
- 同じ上流の接続先の取得が 60 秒に 6 回を超える場合、OAuth2 は、429 と `rate_limited` で拒否し、外へ接続しない。
- 流量制限を実行できない場合、OAuth2 は、503 で拒否し、外へ接続しない。
- 管理者が Gateway の上流を編集するとき、OAuth2 は、「MCP サーバーから取得」の操作を示し、取得の結果をメタデータと一覧に分けて示す。
- 一覧が `fetched` でないとき、OAuth2 は、状態ごとの理由と、MCP サーバーの運用者が許可する一覧取得用の `client_id` を示す。
- マネージド型の上流で一覧が `fetched` のとき、OAuth2 は、規則にないツールを、提案する変更度を入力済みの規則の行の候補として示し、管理者が選んで保存するまで規則を変えない。
- セルフホスト型の上流で一覧が `fetched` のとき、OAuth2 は、取得したツールと提案する変更度を、Gateway の設定ファイルのその上流の `rules` の雛形として示す。
- 提案する変更度を示すとき、OAuth2 は、MCP サーバーの注釈からの提案であり、管理者が確かめて確定することを示す。
- **判断**：取得は管理者の操作だけを契機にする。閲覧や登録のたびに外へ接続しないためである。定期的な取得は扱わない。
- **判断**：取得したツールを保存しない。ツールの集合の正本は Gateway の規則であり（ADR-ARCH-008）、保存すると二つ目の正本になる。
- **判断**：注釈を提案にだけ使う。注釈は上流のサーバーの自己申告であり、MCP の仕様も信頼できない値として扱うよう求める。注釈の省略を `irreversible` にするのは、MCP の注釈のデフォルト（`destructiveHint` が真）に従うためである。
- **判断**：PRM が IdMagic を認可サーバーとして宣言した宛先へだけトークンを送る。MCP サーバーが IdMagic のトークンを検査すると宣言していない宛先へ、IdMagic のトークンを出さないためである。

#### REQ-OAUTH2-096 一覧取得用のトークンは登録の資源だけを宛先とし IdMagic のどの入口でも受け付けない

- REQ-OAUTH2-095 で一覧を取得するとき、OAuth2 は、`sub` と `client_id` を `urn:idmagic:mcp-tool-discovery`、`aud` を取得の宛先だけ、スコープを空、寿命を 60 秒とし、`token_use` に `mcp_tool_discovery` を持つアクセストークンを発行する。
- メタデータの `dpop_signing_alg_values_supported` が `ES256` を含むとき、OAuth2 は、取得ごとに作る P-256 の鍵へトークンを束縛し、`DPoP` の方式と証明を付けて送り、取得を終えたら鍵を保存せず捨てる。
- メタデータの `dpop_signing_alg_values_supported` が `ES256` を含まないとき、OAuth2 は、トークンを `Bearer` の方式で送る。
- 一覧取得用のトークンを提示されたとき、OAuth2 は、`/introspect` に `active: false` を返し、トークン交換の `subject_token` と `actor_token`、資源アクセスの評価、管理 API と account API の Bearer 認証で、無効なトークンとして拒否する。
- OAuth2 は、`urn:idmagic:mcp-tool-discovery` の主体へ token エンドポイントからトークンを発行しない。
- **判断**：一覧取得用の主体は IdMagic 内部だけで使い、資格情報を持たない。MCP サーバーが受け取ったトークンを IdMagic で使えないようにし、外へ出したトークンが登録の資源の外で価値を持たないようにするためである。
- **判断**：DPoP は対応を宣言したサーバーにだけ使う。トークンは IdMagic でも他の資源でも受け付けられないので、DPoP に対応しないサーバーで一覧を得られなくなる損失のほうが大きいためである。

### 管理者による権限の影響度の登録

#### REQ-OAUTH2-097 権限の影響度は登録者の申告として保存され、変更前後が監査に残る

- 管理者がリソースサーバーの `scope_hints`、認可詳細の種類の `impact` を登録したとき、OAuth2 は、変更の有無を表す `changes` と個人データを扱うかを表す `personal_data` を保存し、一覧と詳細で返す。
- `changes` が `none`、`reversible`、`irreversible` のいずれかで、`personal_data` が明示した真偽値の影響度を受け取ったとき、OAuth2 は、その影響度を保存する。
- 不完全か未知の値を持つ影響度を受け取った場合、OAuth2 は、認可詳細の種類では 422 と `invalid_type`、リソースサーバーでは 400 と `invalid_resource_server` で拒否し、登録を変えず、影響度の監査イベントを発行しない。
- 登録の `scopes` に含まれない名前の `scope_hints` を受け取った場合、OAuth2 は、400 と `invalid_resource_server` で拒否し、登録を変えない。
- 管理者が更新で `scope_hints` か認可詳細の種類の `impact` を省いたとき、OAuth2 は、現在の影響度を維持する。
- 段階のスコープの名前の `scope_hints` を受け取った場合、OAuth2 は、400 と `invalid_resource_server` で拒否し、登録を変えない。
- 管理者が `scope_hints: {}` か `impact: null` を指定したとき、OAuth2 は、該当する影響度を未登録に戻す。
- 管理者が影響度を作成、変更、解除するか、影響度を持つ登録を削除したとき、OAuth2 は、保存の成功後に操作者、対象、変更前後を持つ `PermissionImpactChanged` を発行する。
- 管理者が認可詳細の種類の影響度を編集するとき、OAuth2 は、三値と個人データの真偽値、未登録の選択肢を入力欄で示し、登録者の申告であることを説明する。
- **判断**：`none` は変更しない、`reversible` は取り消せる変更、`irreversible` は取り消せない変更である。語彙と形式は [Poppy 1.0 §4.7](https://personalagentprotocol.org/docs/1.0/spec) に合わせる。登録値は権限の許可と認証水準を変えない。段階のスコープの影響度はスコープの定義で決まり（REQ-OAUTH2-098）、登録しない。
- **判断**：接続先の `scope_hints` は管理 API だけで登録する。MCP サーバー自身がスコープを検査する構成だけが使い、画面に置くと、ほかの構成の管理者にも判断を求めるためである。
- **判断**：ツールの変更度は登録しない。ツールの変更度の正本は Gateway の規則である（ADR-ARCH-008、REQ-OAUTH2-123）。

## セキュリティ上の考慮

管理 API では、API アクセストークンにロールに加えて、リソースごとのスコープを求める。
リソースをまたぐ流用はできず、あるリソースのスコープで別のリソースを操作することはない。

## 実現方式

### アーキテクチャ

#### 認可ポリシー（AuthZEN）

AuthZEN の要求ポートと管理ロール一覧の計算および HTTP 表示は [AccessControl](../../authorization/README.md) が担当する。
要求と結果、アクション、規則、操作の生成表は仕様バインディングに置き、ローカルとリモートの評価器は組み立て地点でポートへ結ぶ。

ポリシー境界をまたぐ認可判断には、AuthZEN 型の `authorize({subject, action, resource, context})` ポートを使う。ローカル実装は、アプリケーションが定めるアクションと要件の表、および名前付きのルール関数を Go で評価する。ロールポリシーの検査も同じ表を読み、表示する要件を実行時のローカル認可と一致させる。リモート AuthZEN アダプターは同じポートを実装し、組み立て時に選択する。ポリシーの失敗、未定義のアクション、不正なリモートレスポンス、利用できないリモート評価器では、許可へフォールバックせず保護対象の操作を拒否する。

Cedar は実行時ポリシーの正ではない。Go 実装は既存のリクエスト形式を評価できるが、スキーマバリデーターはまだ実験的 API である。実行時の評価だけを移すと、ロールポリシー検査用の Go の要件表が残る。検証機能に安定した互換性の契約があり、1 つのポリシー表現で、2 つ目の認可の正を導入せずに実行時ルールと検査用メタデータの両方を置き換えられるようになった場合だけ、Cedar を再検討する。
