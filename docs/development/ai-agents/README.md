# AI エージェントのガイド

この文書は、AI エージェントに社内の MCP サーバーや API を使わせるための設定、確認、停止の手順を示す。
契約の詳細は、各節がリンクする仕様が定める。

## 考え方

IdMagic は、次の三つを別々に管理する。

| もの | 表すもの | 設定する画面 |
| --- | --- | --- |
| エージェント | 動く AI。Claude Code のように人が使うものも、夜間のバッチのように自分で動くものも登録する | 管理コンソールの「エージェント」 |
| MCP サーバー | エージェントの接続先と、そのサーバーが使うスコープ | 管理コンソールの「MCP サーバー」 |
| 割り当て | どのユーザーとどのエージェントが、その MCP サーバーのどのスコープを使えるか | MCP サーバーの詳細 |

人が使うエージェントのトークンには、要求したスコープのうち、ユーザーとエージェントの両方に割り当てたものだけが載る。
自分で動くエージェントのトークンには、エージェントに割り当てたものだけが載る。
割り当てがなければ、トークンは発行されない。

```mermaid
flowchart LR
  U[ユーザー] -->|ログインと同意| I[IdMagic]
  A[エージェント] -->|トークンの要求| I
  A -->|トークン| G[MCP サーバー<br>または MCP Gateway]
```

## 使い方

| 使い方 | 進む節 |
| --- | --- |
| 社員が、Claude Code などから社内の MCP サーバーを使う | [人が使うエージェント](#人が使うエージェント) |
| CI やバッチが、エージェント自身の権限で MCP サーバーを使う | [自分で動くエージェント](#自分で動くエージェント) |
| Claude Managed Agents など、外部の基盤で動くエージェントが、基盤の発行する WAG（Workload Authorization Grant）で MCP サーバーを使う | [外部の基盤で動くエージェント](#外部の基盤で動くエージェント) |
| MCP サーバーに手を入れずに、ツールごとの制限や人の承認を加える | [MCP Gateway](#mcp-gateway) |
| サーバー側のエージェントが、受け取ったユーザーのトークンで代理実行する | [トークンの交換](../../modules/oauth2/features/token.md)と[本人の付与](../../modules/oauth2/features/consent.md) |
| 別の認可サーバーのアプリへ、ユーザーの権限で接続する | [トークン](../../modules/oauth2/features/token.md)の ID-JAG |

割り当てによって Claude Code にできることが変わる様子を見るには、[Claude Code で見せるデモ](demo.md)を使う。

設定を手元で試すときは、`mise run dev-memory` で起動し、<http://localhost:5173/realms/default/admin> に `alice`、パスワード `demo-password-1234` でログインする。
MCP Gateway は、IdMagic を起動したまま別の端末で `mise run dev-mcp-gateway` を実行すると、管理画面が <http://localhost:8090/t/default/admin> に開く。
実在の MCP クライアントを含む一通りの流れは `mise run test-mcp-client-walkthrough` が、TLS を含めて起動して確かめる。

### 人が使うエージェント

1. 「MCP サーバー」で、名前、公開 URL、そのサーバーが使うスコープを登録する。スコープは MCP サーバーのメタデータから取得でき、スコープを使わないサーバーでは空のままにする。
2. 「エージェント」で AI クライアントを登録する。Claude Code、Codex、VS Code は URL をボタンで入力でき、それぞれ、使う人数によらずテナントに一件でよい。
   所有者は使う人ではなく管理の責任者である。大勢が使うエージェントではグループを所有者にすると、一人の退職で止まらない。
3. MCP サーバーの割り当ての画面で、使えるユーザー（またはグループ）と使えるエージェントに、登録したスコープを選んで割り当てる。
4. ユーザーに MCP サーバーの公開 URL を伝える。ユーザーは AI クライアントにその URL を加え、ログインして同意する。

製品ごとの確認結果と設定は[AI クライアントの対応表](clients.md)に示す。

MCP サーバーは、IdMagic の署名、発行者、有効期限、自分の URL と一致する `aud`、操作に必要なスコープを検証する。

### 自分で動くエージェント

1. MCP サーバーを登録する。
2. 「エージェント」で、名前、所有者、認証方法を決めて登録する。
   実行環境が ID を発行するなら（GitHub Actions、GitLab CI、Kubernetes、SPIFFE）、先に「ワークロード ID 発行元」を登録し、鍵を配らずに認証する。
   発行しないなら、エージェント側で鍵の組を作り、公開鍵だけを登録する。
3. MCP サーバーの割り当ての画面で、エージェントに割り当てる。
4. エージェントは、token エンドポイントに `grant_type=client_credentials` と、`resource` に MCP サーバーの公開 URL を指定してトークンを得る。
   `scope` を省くと、割り当てたスコープがすべて載る。

クライアントの実装は、[公式 MCP SDK の例](../../../examples/mcp-client-walkthrough/README.md)を参考にできる。
発行元の設定と照合は[ワークロードの信頼設定](../../modules/workloadidentity/features/trust-configuration.md)、認証方式は[クライアント](../../modules/oauth2/features/client.md)が定める。

種別を「監督下」にしたエージェントは、所有者の承認を毎回得てからトークンを受け取る（[承認](../../modules/oauth2/features/approval.md)）。

### 外部の基盤で動くエージェント

1. 「ワークロード ID 発行元」で、種類に「Claude Managed Agents」か「汎用 WAG」を選んで基盤を登録し、同じ一覧の画面でテナント全体の WAG の受け入れを有効にする。
2. 「エージェント」で、名前と所有者を決めて登録する。基盤が認証を担うので、認証方法は設定しない。種別を「監督下」にすると、承認を待つ経路がないので発行を受けられない。
3. 発行元の詳細かエージェントの認証の画面で、基盤のエージェントを登録したエージェントに対応付ける。

   | 選び方 | 選ぶ場合 |
   | --- | --- |
   | 個別 | 一つずつ所有者や停止を分けたい |
   | 条件 | 基盤で増えるエージェントも、一つのエージェントとしてまとめて受け入れたい。条件を空にすると、発行元のすべてが対象になる |

   両方に当たるエージェントには、個別の対応付けを使う。
4. MCP サーバーの割り当ての画面で、エージェントに割り当てる。

対応付けのないエージェントからの要求は拒否し、発行元の詳細の「対応先のない個体」に示す。そこから個別の対応付けを始められる。
まとめて受け入れた中の一つだけを止めるときは、そのエージェントに個別の対応付けを作って無効にする。個別の対応付けを消すと、条件の対応付けで再び発行を受けられる。

発行元の設定と対応付けの規則は[WAG の発行元の信頼とエージェントへの対応付け](../../modules/workloadidentity/features/workload-authorization-grant.md)、発行の条件は[WAG によるアクセストークンの発行](../../modules/oauth2/features/workload-authorization-grant.md)が定める。

## MCP Gateway

MCP サーバーの手前に置き、ツールごとに必要なスコープ、引数の条件、回数の上限、人の承認を決める。
規則は Gateway だけが持ち、IdMagic のユーザーとエージェントの割り当てには影響しない。

| 配置 | 選ぶ場合 | 手順 |
| --- | --- | --- |
| マネージド型 | IdMagic の運用者がテナントへ Gateway を提供している | Gateway の管理画面で MCP サーバーを登録する（[提供する手順](../../runbooks/mcp-gateway.md#マネージド型としてテナントへ提供する)） |
| セルフホスト型 | 中継先が閉じたネットワークにあるか、資格情報を手元に置きたい | [MCP ゲートウェイの導入と運用](../../runbooks/mcp-gateway.md) |
| 別製品の Gateway | すでに agentgateway か、Cloudflare などの SASE/SSE の製品を使っている | [トークンで判定する製品](../../../examples/mcp-client-walkthrough/external-gateways.md)、[ログインで判定する製品](../../runbooks/login-connected-mcp-gateway.md) |

どの配置でも、IdMagic には Gateway の公開 URL を MCP サーバーとして登録し、使えるユーザーとエージェントに割り当てる。

次は `docs.read` と `docs.write` を登録した MCP サーバーでの規則の例である。

```yaml
upstreams:
  - resource: https://mcp.example.com/docs
    upstream: http://127.0.0.1:3001/
    scopes: [docs.read, docs.write]
    rules:
      tools:
        read_document: { scopes: [docs.read] }
        write_document: { scopes: [docs.write] }
        delete_document: { scopes: [docs.write], require_approval: true }
```

`docs.read` だけを持つエージェントが `write_document` を呼ぶと、Gateway は中継先へ送らずに `insufficient_scope` で拒否し、必要な `docs.write` を示す。
必要なスコープを書いていないツールは、登録したすべてのスコープを持つトークンでだけ呼び出せる。
規則の書き方は [MCP Gateway の実行環境](../../modules/mcp-gateway/features/runtime.md#gateway-の規則)が定める。

中継先は Gateway からだけ届くようにする。
エージェントが中継先へ直接届く構成では、Gateway の規則を保証できない。

外部の SaaS を中継するときは、ユーザーが自分のアカウントで一度接続し、Gateway がその資格情報を保管する。
エージェントには渡さない（[UpstreamOAuth](../../modules/upstream-oauth/README.md)）。

## 停止と変更の反映

| 操作 | 反映 |
| --- | --- |
| 割り当てを変える、取り消す | 次に発行または更新するトークンから。発行済みのトークンは有効期限まで使える |
| Gateway の規則を変える | 次の呼び出しから |
| エージェントを無効にする | 発行はすぐに止まる。発行済みのトークンは、イントロスペクションか承認の API を呼ぶ接続先ではすぐに、署名と期限だけを検証する接続先では有効期限で止まる |
| エージェントを緊急停止（kill）する | 無効と同じ。元に戻せない |
| WAG の発行元か対応付けを変える | エージェントの無効化と同じ。その発行元から発行したすべてのトークンに及ぶ |
| 所有者のユーザーを無効にする | 所有するエージェントも無効になる。ユーザーを戻しても、エージェントは自動では戻らない |

発行済みのトークンで動き続ける時間の上限は、トークンの有効期間である。
デフォルトは 600 秒で、管理 API の `access_token_ttl_seconds` で MCP サーバーごとに 60 秒まで短くできる。
退職者の無効化の前には「エージェント」の「棚卸し」で所有するエージェントを確かめ、所有者を引き継ぐ。
発行、割り当ての変更、停止は「監査イベント」に残る。
Gateway が判定したツールの呼び出しは、Gateway のログに残る。
停止、棚卸し、外部で見つけたエージェントの照合は、[エージェント](../../modules/identity-management/features/agent.md)と[外部観測](../../modules/identity-management/features/agent-observation.md)が定める。

## 期待する結果にならない場合

| 症状 | 確認すること |
| --- | --- |
| ログインの後に `access_denied` になる | AI クライアントを、エージェントかアプリケーションとして登録したか。ユーザーとエージェントの両方に、その MCP サーバーを割り当てたか |
| `invalid_scope` | 要求したスコープに、割り当てたものが一つでもあるか |
| `invalid_target` | `resource` が登録した URL と末尾の `/` まで一致するか。MCP サーバーが有効か |
| `invalid_client` | エージェントの ID ではなくクライアント ID を送っているか。登録した公開鍵と署名の鍵が一致するか |
| `unauthorized_client` | 種別が「監督下」のエージェントで、承認を経ずに要求していないか |
| ツールが `tools/list` に出ない、`insufficient_scope` になる | Gateway の規則にツールがあるか。必要なスコープをユーザーとエージェントの両方に割り当て、その後にトークンを取り直したか |
| 停止したのに動く | 中継先へ直接届いていないか。トークンの有効期限が過ぎたか |
