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
- `token_endpoint_auth_method` が省略されたとき、UpstreamOAuth は、`client_secret_basic` を使う。
- 更新の `client_secret` が省略されたとき、UpstreamOAuth は、保存したシークレットを維持する。
- エンドポイントが HTTPS でないか、利用者情報、フラグメント、内部のアドレスのリテラルを含む場合、UpstreamOAuth は、400 と `invalid_request` で拒否する。
- 同じ名前のコネクタがテナントにある場合、UpstreamOAuth は、409 と `connector_conflict` で拒否する。
- 別のテナントか存在しないコネクタを指定された場合、UpstreamOAuth は、404 と `connector_not_found` で拒否する。
- `admin` のロールを持たない利用者が要求した場合、UpstreamOAuth は、403 と `access_denied` で拒否する。
- `connectors:write` を持たない API アクセストークンで変更を要求された場合、UpstreamOAuth は、403 と `insufficient_scope` で拒否する。

#### REQ-UPSTREAMOAUTH-019 管理者は MCP サーバーの追加画面で、サービスのテンプレートかカスタムを選んでコネクタを登録できる

- 管理者がゲートウェイ コンソールの MCP サーバーの追加画面で認証に外部サービスの OAuth を選んだとき、UpstreamOAuth は、Google Workspace、Microsoft 365、Slack、GitHub、Box のテンプレート、カスタムと、登録済みのコネクタを同じ選択欄に示す。
- 管理者がテンプレートを選んだとき、UpstreamOAuth は、クライアント ID、シークレット、スコープだけを入力させ、スコープに初期値を入れ、外部サービスで行う準備を示す。
- 管理者がカスタムを選んだとき、UpstreamOAuth は、エンドポイントとクライアントの認証方式も入力させる。
- 管理者が登録済みのコネクタを選んだとき、UpstreamOAuth は、そのコネクタを使い、値を入力させない。
- 管理者が登録を終えたときと、中継する MCP サーバーの画面を開いたとき、UpstreamOAuth は、外部サービスに登録するリダイレクト URL をコピーできる形で示す。
- 管理者が中継する MCP サーバーの画面を開いたとき、UpstreamOAuth は、コネクタのクライアント ID、シークレット、スコープを更新させる。
- 管理者が中継する MCP サーバーを削除したとき、UpstreamOAuth は、ほかの上流が使っていないコネクタを同時に消し、確認の画面で、本人の接続も消えることを示す。
- **判断**：コネクタだけの登録画面を設けない。コネクタを使うのは Gateway の上流だけであり、単独の画面では、管理者がその用途を判断できない。
- **判断**：テンプレートのスコープは、読み取りの用途に絞った最小の値にする。広い初期値を入れると、管理者が確かめずに保存した範囲までエージェントが呼べるためである。
- **判断**：リダイレクト URL はコネクタの ID を含み、登録の後に決まる。登録の後にも外部サービスの側へ登録できるので、ID を先に予約しない。
- **判断**：選んだテンプレートを保存しない。保存するコネクタは入力した値だけで決まり、テンプレートを改めても登録済みのコネクタは変わらない。

### 管理者によるコネクタの無効化と削除

#### REQ-UPSTREAMOAUTH-002 無効化は連携と実行を次の要求から止め、削除は接続も消す

- 管理者がコネクタの `status` を `disabled` にしたとき、UpstreamOAuth は、接続を保持し、以後の連携の開始と代理実行を拒否する。
- 管理者が `disabled` のコネクタを `active` へ戻したとき、UpstreamOAuth は、保持した接続での代理実行を再び許す。
- 管理者がコネクタを削除したとき、UpstreamOAuth は、コネクタと接続と進行中の連携を消し、204 を返し、`UpstreamOAuthConnectorDeleted` を発行する。
- **判断**：削除では上流へ失効を試みない。接続の数だけ外部呼び出しが要り、失敗を管理者の操作の結果にできないためである。残留は[リスク](../risks.md)に記す。
