# AI エージェントにファイルストレージの操作を頼むライブデモ

Claude Code から、Box のようなファイル共有サービスの文書取得を依頼し、IdMagic が利用者の割り当てに従って共有ストレージの文書へのアクセスを判定する様子を実演する。
IdMagic、セルフホスト型の MCP ゲートウェイ、文書 MCP サーバーはループバックで動く。
ゲートウェイは許可した呼び出しごとにトークンを交換し、共有ストレージはゲートウェイの鍵に束縛されたトークンで閲覧を受け付ける。
Claude Code は普段のモデルの接続先を使い、デモ用の架空の文書をモデルに送る。

## 起動と接続

[ローカル開発の環境](../local-development.md#環境の準備)、OpenSSL、Chrome または Chromium、利用するエージェントの CLI とモデルを使えるアカウントを用意する。

```sh
mise run demo-live-agent
```

起動した端末に表示される `cd` を別の端末で実行する。
`./demo-browser &` でデモ専用のブラウザーを開き、表示される管理画面に `alice` でログインする。
初期パスワードも起動した端末に表示される。
Chrome の場所を指定する場合は `CHROME_BIN` に実行ファイルのパスを渡す。

起動時に作る設定は管理画面で確認できる。

1. 「アプリケーション」の「MCP リソースサーバー」に、ゲートウェイの公開 URL（起動した端末の「接続先」）を接続先「ファイルストレージ MCP」として登録する。
2. 「アプリケーション」の「MCP Gateway」に、セルフホスト型のゲートウェイ「ファイルストレージ MCP」を登録する。評価用クライアントは、アプリケーション「ファイルストレージ MCP Gateway」である。上流は公開パス `mcp` で 1 の接続先を指し、下流の宛先として `resource` に `https://storage.example/mcp`、スコープに `files.read` を持つ。
3. ゲートウェイの実行設定は、`cd` で移るディレクトリの `gateway.yaml` にあり、管理画面からは開けない。上流の `downstream` に 2 と同じ宛先と P-256 の秘密鍵のファイル `gateway-dpop.pem` を指定し、`rules.tools` に「文書の閲覧」（`read_document`）を変更度 `none` で持つ。IdMagic でツールを登録する手順はない。管理画面のゲートウェイの詳細に出る設定ファイルは配置用の例であり、デモが使う設定ではない。
4. 「MCP リソースサーバー」で開く接続先の画面の「使ってよい AI アプリ」に Claude Code を追加する。Claude Code のアプリケーションは、CIMD の URL `https://claude.ai/oauth/claude-code-client-metadata` で作られる。アプリケーションの割り当ては要らない。
5. 「グループ」で `storage-readers` を作って `alice` を入れ、接続先の画面の「割り当てを追加」で、その Group に「読み取りだけ」を割り当てる。

Claude Code を接続する。
モデルのログインと IdMagic への MCP のログインは別の操作である。
デモでは一時ディレクトリに置くクライアント設定と資格情報を使うので、モデルへのログインもそこで行う。

```sh
./demo-claude auth login
./demo-claude mcp add --transport http storage-demo "$(cat mcp-url)"
./demo-claude mcp login storage-demo --no-browser
./demo-claude --tools ""
```

`mcp login` が表示する認可 URL を、デモ専用のブラウザーで開く。
IdMagic のログイン画面と同意画面を進め、最後にアドレスバーの URL を CLI へ貼る。
コールバック先がページを表示できないときも、アドレスバーには貼り付ける URL が残る。
CLI がコールバックを自動で受け取った場合は、そのまま接続が完了する。
エージェントを開いたら `/mcp` で `storage-demo` の接続とツールを確認する。

デモ用の TLS の証明書は CLI のプロセスにだけ渡す。
デモ専用の Chrome はその証明書の公開鍵を指定して起動する。

## ファイルの取得を依頼する

次の依頼を一つずつ入力する。
端末の返答に加え、起動した端末の `storage:` と、別の端末で `tail -f gateway.log gateway.log.err` を実行した出力を確認する。

| 依頼または操作 | 確かめる結果 |
| --- | --- |
| 「storage-demo の文書閲覧ツールで `project-plan` を取得し、要点をまとめて」 | 共有ストレージのログに鍵の束縛を検証した結果とトークンの残り時間が出る。`storage: read_document project-plan` の行が増える。 |
| Agent が自分で取得した共有ストレージ宛てのトークンで、ストレージを直接呼ぶ。 | 共有ストレージが HTTP 401 を返す。自動の再現で確かめられる。 |
| 管理画面で Claude Code のアプリケーションを無効にするか、接続先の画面で `storage-readers` の割り当てを取り消し、`project-plan` をもう一度取得するよう頼む。 | 次の呼び出しをゲートウェイが拒否する。既存のトークンを使った結果を自動の再現でも確かめられる。 |

管理画面の「監査イベント」で `ResourceAccessEvaluated` を検索し、イベントの `requestId` とゲートウェイの `evaluation_request_id` を照合する。
操作名、利用者、許可または拒否の理由がどの依頼に対応するかを確かめる。
モデルの返答の文面は実行ごとに変わるので、実行や拒否の有無は上流とゲートウェイのログで判定する。

承認を経た削除を試す場合は、交換を使わない構成で[利用者のトークンから承認を起票する手順](authorization.md#利用者のトークンから起票する手順)を使う。

## 自動の再現

```sh
mise run test-mcp-client-walkthrough -- --verify-cimd
```

自動の再現は、Claude Code が公開している CIMD の URL で認可コードとトークンを取得し、公式 MCP TypeScript SDK で四つの結果を確かめる。
2026 年 12 月 16 日に、Claude Code 2.1.346 が CIMD を使ってログインし、`claude mcp get storage-demo` が `Connected` を返すことを確認した。

## 終了と再開

クライアントとデモ用のブラウザーを終了し、起動した端末で Ctrl+C を押す。
一時ディレクトリとメモリ上の割当、架空の文書は各起動で作り直す。

## クライアントの接続方式

Claude Code は、IdMagic が CIMD に対応していることを検出すると、自身が公開する CIMD の URL をクライアント ID に使う。
`http://localhost:<port>/callback` のポートは毎回変わるが、IdMagic は CIMD にポートを省いて載せたループバックの URL に対してポートの違いを許す（[ADR-OAUTH2-015](../../modules/oauth2/decisions.md#adr-oauth2-015)）。
Claude Code は `scope` を省いて `resource` だけを送り、IdMagic がリソースのスコープからデフォルトを決める（[REQ-OAUTH2-054](../../modules/oauth2/features/authorization.md#req-oauth2-054-リソースの指定は登録済みの有効な-mcp-のリソースサーバーに-audience-を限る)）。

[Claude Code の MCP 接続](https://code.claude.com/docs/en/mcp#use-pre-configured-oauth-credentials)
