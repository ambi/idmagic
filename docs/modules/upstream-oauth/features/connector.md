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
- エンドポイントかルールのオリジンが HTTPS でないか、利用者情報、フラグメント、内部のアドレスのリテラルを含む場合、UpstreamOAuth は、400 と `invalid_request` で拒否する。
- ルールが 100 件を超えるか、`method` が `GET`、`HEAD`、`POST`、`PUT`、`PATCH`、`DELETE` でないか、`path_prefix` が `/` で始まらないか `..` を含むか、`required_scopes` が `allowed_scopes` の部分集合でない場合、UpstreamOAuth は、400 と `invalid_request` で拒否する。
- 同じ名前のコネクタがテナントにある場合、UpstreamOAuth は、409 と `connector_conflict` で拒否する。
- 別のテナントか存在しないコネクタを指定された場合、UpstreamOAuth は、404 と `connector_not_found` で拒否する。
- `admin` のロールを持たない利用者が要求した場合、UpstreamOAuth は、403 と `access_denied` で拒否する。
- `connectors:write` を持たない API アクセストークンで変更を要求された場合、UpstreamOAuth は、403 と `insufficient_scope` で拒否する。

#### REQ-UPSTREAMOAUTH-019 管理者はテンプレートかカスタムを選んでコネクタを登録し、実行の規則を行で編集できる

- 管理者が外部サービスの登録画面を開いたとき、UpstreamOAuth は、Google Workspace、Microsoft 365、Slack、GitHub、Box のテンプレートとカスタムを示し、カスタムを選んだ状態にする。
- 管理者がテンプレートを選んだとき、UpstreamOAuth は、エンドポイント、クライアントの認証方式、許可するスコープ、実行の規則に初期値を入れ、外部サービスで行う準備を示し、入力済みのクライアント ID とシークレットを変えない。
- 管理者がテンプレートからカスタムへ戻したとき、UpstreamOAuth は、入力した値を変えない。
- テンプレートの値を入れたとき、UpstreamOAuth は、すべての値を管理者に編集させる。
- 管理者が実行の規則を編集するとき、UpstreamOAuth は、規則ごとにメソッド、オリジン、パスの先頭、必要なスコープの欄を示し、必要なスコープを許可するスコープから選ばせる。
- 規則の値が REQ-UPSTREAMOAUTH-001 の検証を通らない場合、UpstreamOAuth は、登録を送らず、誤りのある欄に理由を示す。
- コネクタの一覧を示すとき、UpstreamOAuth は、外部サービスに登録するリダイレクト URL をコネクタごとにコピーできる形で示す。
- **判断**：テンプレートのスコープと規則は、読み取りの用途に絞った最小の値にする。広い初期値を入れると、管理者が確かめずに保存した範囲までエージェントが呼べるためである。
- **判断**：選んだテンプレートを保存しない。保存するコネクタは入力した値だけで決まり、テンプレートを改めても登録済みのコネクタは変わらない。

### 管理者によるコネクタの無効化と削除

#### REQ-UPSTREAMOAUTH-002 無効化は連携と実行を次の要求から止め、削除は接続も消す

- 管理者がコネクタの `status` を `disabled` にしたとき、UpstreamOAuth は、接続を保持し、以後の連携の開始と代理実行を拒否する。
- 管理者が `disabled` のコネクタを `active` へ戻したとき、UpstreamOAuth は、保持した接続での代理実行を再び許す。
- 管理者がコネクタを削除したとき、UpstreamOAuth は、コネクタと接続と進行中の連携を消し、204 を返し、`UpstreamOAuthConnectorDeleted` を発行する。
- **判断**：削除では上流へ失効を試みない。接続の数だけ外部呼び出しが要り、失敗を管理者の操作の結果にできないためである。残留は[リスク](../risks.md)に記す。
