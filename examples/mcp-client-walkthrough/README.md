# 実在の MCP クライアントで確かめる MCP の執行

公式の MCP TypeScript SDK で書いたクライアントを、改修していない MCP サーバーの手前に置いた `idmagic-mcp-gateway` へ接続し、IdMagic の割当を Gateway が執行する様子を確かめる。
クライアントとサーバーは IdMagic 固有のコードを持たない。
クライアントが行うのは、MCP の 2026-07-28 版の認可で定められた発見とトークンの取得だけである。

同じ手順を `mise run test-mcp-client-walkthrough` が自動で再現し、毎日の定期実行で確かめる。
agentgateway と AgentCore Gateway で執行する場合は、[別製品の Gateway の手引き](external-gateways.md)を参照する。

## 確かめる結果

| 段階 | 操作 | 結果 |
| --- | --- | --- |
| 接続 | クライアントが最初の要求を送る | ゲートウェイが 401 を返し、クライアントは保護リソースのメタデータ（RFC 9728）から IdMagic を見つけ、Agent の秘密鍵で署名したアサーション（RFC 7523）でゲートウェイ宛てのトークン（RFC 8707）を得る |
| 許可 | 割り当てた `docs.read` で足りる `read_document` を呼ぶ | MCP サーバーで実行される |
| 割当のない操作 | 割り当てていない `docs.delete` が要る `delete_document` を呼ぶ | 403。MCP サーバーへ届かない |
| 条件の拒否 | 割り当てたが、条件が拒否する `write_document` を呼ぶ | 403。MCP サーバーへ届かない |
| 承認が必要な操作 | 人の承認を求める `publish_document` を呼ぶ | 403。`WWW-Authenticate` の `insufficient_authorization` が取得すべき承認の明細を示し、MCP サーバーへ届かない |
| 変更の許可 | 条件で拒否しない文書を更新する | MCP サーバーで実行される |
| 割当の縮小 | 管理者が `docs.read` だけへ変更し、既発行のトークンで更新する | 期限までは更新できる |
| 縮小後の発行 | 新しいクライアントがトークンを取得する | `docs.read` だけを持つ。閲覧は通り、更新は 403 で上流へ届かない |
| 全撤回後の発行 | 管理者が残る割当も取り消し、新しいクライアントが発行を要求する | IdMagic が 400 と `invalid_scope` で拒否する |
| 人が使うエージェント | ユーザーのログインと同意で接続し、`docs.read` だけの割り当てに `docs.write` を足し、最後に取り消す。変更のたびにつなぎ直す | 閲覧だけができ、更新は `tools/list` に出ない。足すと更新できる。取り消すと、IdMagic が `access_denied` で認可を拒否する |
| 従来のバージョンのクライアント | `docs.read` だけを割り当てたエージェントが、`initialize` で始まる従来のバージョンの MCP で接続する | 閲覧だけができ、更新は上流へ届かない |
| 停止前のトークン | 管理者が Agent を無効にし、既発行のトークンで閲覧する | 期限までは閲覧できる |
| 停止後の発行 | 新しいクライアントが発行を要求する | IdMagic が発行を拒否し、MCP サーバーへ届かない |
| 期限切れ | 記録した同じトークンを、SDK の取り直しを介さず Gateway に送る | Gateway が 401 と `invalid_token` で拒否し、MCP サーバーへ届かない |

割当の縮小と停止は、すでに発行した JWT の内容を変えない。
通常の操作は Gateway が手元で判定するので、変更の反映はトークンの有効期限まで遅れる。
拒否した要求では、MCP サーバーの実行の記録が増えないことも確かめる。

スコープ不足には `insufficient_scope` を付ける。
SDK が要求するスコープを増やして取り直しても、IdMagic は現在の割当に絞る。
条件による拒否では再認可を求めず、承認の不足には `insufficient_authorization` を付ける。

## 構成

| 構成要素 | このディレクトリのファイル | 役割 |
| --- | --- | --- |
| MCP サーバー | [`server.ts`](server.ts) | 文書を読み書きする 4 つのツールを持つ。認可のコードを持たない |
| Agent | [`agent.ts`](agent.ts) | `@modelcontextprotocol/client` の `PrivateKeyJwtProvider` だけで接続する |
| 鍵の作成 | [`keygen.ts`](keygen.ts) | Agent の鍵の組を作る |
| 再現試験 | [`walkthrough.ts`](walkthrough.ts) | 下の手順を、IdMagic とゲートウェイの実行ファイルと公開の管理 API で順に行う |
| 起動の部品 | [`stack.ts`](stack.ts) | IdMagic を起動し、ログイン、登録、割り当てを行う。再現試験とデモが共有する |
| デモ | [`demo.ts`](demo.ts) | [Claude Code で見せるデモ](../../docs/development/ai-agents/demo.md)の環境を起動する |

ゲートウェイと IdMagic は `https://` の URL を求める。
本番では利用者のリバースプロキシが TLS を終端する。
再現試験は自己署名の証明書で TLS の前段を自分で置く。

## 手順

前提として、`https://` で公開した IdMagic のテナントと、管理画面に入れる管理者が必要である。
リポジトリの開発環境で、Gateway の管理画面から MCP サーバーを登録して試すときは、[ローカル開発の手順](../../docs/development/local-development.md#mcp-gateway)を使う。
手元で一通り試すだけなら、TLS の前段まで用意する[自動の再現](#自動の再現)を使う。
ここでは次の値を使う。

| 値 | 例 |
| --- | --- |
| IdMagic の realm の URL | `https://idp.example/realms/default` |
| ゲートウェイの公開 URL | `https://mcp.example/mcp` |
| MCP サーバーの URL（ゲートウェイからだけ届く） | `http://127.0.0.1:3001/` |

依存を入れる。

```sh
cd examples/mcp-client-walkthrough
bun install --frozen-lockfile
```

### 1. MCP サーバーを起動する

```sh
PORT=3001 bun run server.ts
```

ツールが実行されるたびに `executed:` の行を書くので、拒否した呼び出しが届いていないことをこの出力で確かめられる。

### 2. 接続先を登録し、ゲートウェイを起動する

管理コンソールの「アプリケーション」でゲートウェイの機密クライアントを作り、「MCP サーバー」でゲートウェイの公開 URL を登録する。
`publish_document` が人の承認を求めるので、MCP サーバーの編集画面の「MCP Gateway との連携」に、作ったクライアント ID を指定する。
スコープには `docs.read`、`docs.write`、`docs.delete` を入れる。
この手順は Bearer のトークンを使うため、接続先の DPoP の設定を明示的に不要にする。
省略すると送信者の束縛が必要になり、このクライアントの発行要求は拒否される。
クライアントのシークレットは一度だけ表示される。
シークレットはファイルに置き、ゲートウェイを動かすアカウントだけが読めるようにする。

```yaml
# gateway.yaml
listen: 127.0.0.1:8090
idmagic:
  realm_url: https://idp.example/realms/default
  client_id: "<Gateway のクライアント ID>"
  client_secret_file: /etc/idmagic-mcp-gateway/secret
upstreams:
  - resource: https://mcp.example/mcp
    upstream: http://127.0.0.1:3001/
    scopes: [docs.read, docs.write, docs.delete]
    rules:
      tools:
        read_document:
          scopes: [docs.read]
        write_document:
          scopes: [docs.write]
          deny_when: 'arguments.document_id == "handbook"'
        publish_document:
          scopes: [docs.write]
          require_approval: true
        delete_document:
          scopes: [docs.delete]
```

```sh
idmagic-mcp-gateway --config gateway.yaml
```

設定の各項目は [MCP Gateway の実行環境](../../docs/modules/mcp-gateway/features/runtime.md#設定)が定める。
`https://mcp.example/mcp` から `127.0.0.1:8090` への転送は、TLS を終端するリバースプロキシで行う。
ゲートウェイは、IdMagic の Discovery が示す公開鍵でトークンを手元で検証し、ツールの一覧を IdMagic へ送らない。

各ツールの `scopes` は、呼び出しに必要なスコープである。
`write_document` の `deny_when` は文書 `handbook` の更新を拒否し、`publish_document` は文書の公開に毎回人の承認を求める。
規則の書き方は [Gateway の規則](../../docs/modules/mcp-gateway/features/runtime.md#gateway-の規則)が定める。

### 3. Agent を登録する

鍵の組を作る。

```sh
bun run keygen.ts agent-private.jwk.json > agent-public.jwk.json
```

管理画面の「エージェント」で Agent を登録し、「公開鍵からクレデンシャルを作成」に `agent-public.jwk.json` の内容を貼り付ける。
作成されたクライアント ID を控える。
接続先の画面で、この Agent に `docs.read` と `docs.write` を割り当てる。
閲覧、更新、公開はこのスコープで足り、削除には足りない。

### 4. クライアントで呼ぶ

```sh
export MCP_URL=https://mcp.example/mcp
export IDMAGIC_REALM=https://idp.example/realms/default
export AGENT_CLIENT_ID=<3 で控えたクライアント ID>
export AGENT_PRIVATE_JWK=agent-private.jwk.json

bun run agent.ts                                # ツールの一覧。削除は含まない
bun run agent.ts read_document handbook         # 許可
bun run agent.ts delete_document handbook       # スコープの不足。403 と insufficient_scope
bun run agent.ts write_document handbook        # 条件の拒否。403
bun run agent.ts publish_document handbook      # 承認が必要な操作。403
```

削除の 403 は `scope="docs.delete"` を示す。
SDK はそのスコープを足してトークンを取り直すが、IdMagic が割当に絞るので、取り直したトークンにも載らない。

### 5. 撤回と停止

接続先の画面で割り当てを `docs.read` だけに変え、`agent.ts` を実行し直す。
新しいトークンでは `read_document` は通り、`write_document` はスコープ不足で 403 になる。
割当をすべて外すと、新しいクライアントの発行要求は `invalid_scope` で拒否される。
割当を戻すと、新しいクライアントは再びトークンを取得して実行できる。

エージェントの操作メニューで「無効化」を選ぶと、それ以後の発行は拒否される。
一方、トークンを保持しているクライアントは、その有効期限まで呼び出せる。
即時停止の保証はなく、停止の反映を待てる時間に合わせて、接続先のトークンの有効期間を設定する。
期限切れのトークンは Gateway が 401 と `invalid_token` で拒否する。

発行、割当の変更と Agent の停止は、管理画面の監査イベントで確認する。
個々のツールの許可と拒否は Gateway のログと MCP サーバーの実行記録で確認する。
通常の操作ごとに IdMagic の `ResourceAccessEvaluated` が残る構成ではない。

## 自動の再現

```sh
mise run test-mcp-client-walkthrough
```

タスクは IdMagic とゲートウェイを現在のソースからビルドし、使い捨ての PostgreSQL を起動する。IdMagic はそのデータベースに開発用のシードを投入して起動する。
管理者として認可コードフローでログインし、管理画面と同じ管理 API で手順 2 から 5 を行い、各操作の結果と MCP サーバーへの到達を確かめる。
接続先の公開設定でトークンの有効期間を 60 秒にし、発行された JWT の `exp` まで実際に待って期限切れを検査する。
時計やトークンの署名は書き換えず、期限前に使えた同じトークンを Gateway へ直接再送する。
人が使うエージェントの流れは、期限を待つ間に、認可コードを使う別の Agent で確かめる。
Agent が有効なまま期限の前後を比較し、期限後も新しいトークンなら通ることを確かめてから、停止の検査を行う。
トークンはメモリ内にだけ保持し、出力しない。
localhost で待ち受けるので、サンドボックスのある実行環境では外で実行する。

## 確認した範囲

使用するバージョンは次の設定で固定し、依存の更新のときにこの試験で確かめ直す。
確認する MCP のプロトコル版は 2026-07-28 である。

| 対象 | バージョンの定義 |
| --- | --- |
| MCP SDK とその依存ライブラリ | [`package.json`](package.json) と [`bun.lock`](bun.lock) |
| Bun | [`mise.toml`](../../mise.toml) |

次は確かめていない。

| 範囲 | 理由または担当 |
| --- | --- |
| 承認を経た操作の実行 | SDK のクライアントは CIBA で承認付きのトークンを得ない。ゲートウェイでの転送は `idmagic/shared/http/server_http/mcp_gateway_approval_e2e_test.go` が確かめる |
| 公開クライアントの Agent | 登録に、公開された HTTPS のクライアント ID メタデータ文書が要る。`idmagic/shared/http/server_http/agent_public_client_e2e_test.go` が確かめる |
| DPoP で束縛したトークン | この手順は Bearer のトークンだけを使う |
| Envoy の背後のゲートウェイ | `mise run test-envoy-mcp-gateway` が Go SDK で確かめる |
| MCP クライアントの製品 | Claude Code は[デモ](../../docs/development/ai-agents/demo.md)の手順で人が確かめる。ほかの製品の結果は[AI クライアントの対応表](../../docs/development/ai-agents/clients.md)に示す |
| ほかの言語の SDK | 未確認 |

## 期待する結果にならない場合

| 症状 | 確認すること |
| --- | --- |
| トークンの要求が `invalid_client` になる | `client_id` を省いたクライアントアサーションを受け入れない古い IdMagic である。REQ-OAUTH2-028 に対応した版を使う。Agent の公開鍵とクライアント ID の組も確かめる |
| クライアントが保護リソースのメタデータを拒否する | `MCP_URL` と、接続先の URI とゲートウェイの `resource` が末尾まで一致するか |
| ゲートウェイが起動しない | `resource` と `realm_url` が `https://` か。設定の誤りでは起動せず、理由を標準エラーに書く |
| 割り当てたツールが 403 になる | 手順 4 の割当と、手順 3 の条件 |
