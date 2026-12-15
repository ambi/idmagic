# AI エージェントにリリース準備を頼むライブデモ

CLI からリリース準備を依頼し、IdMagic が利用者の割当に従って文書の閲覧と削除を判定する様子を実演する。
IdMagic、セルフホスト型の MCP ゲートウェイ、文書 MCP サーバーはループバックで動く。
エージェントは普段のモデルの接続先を使い、デモ用の架空の文書をモデルに送る。

## 起動と接続

[ローカル開発の環境](../local-development.md#環境の準備)、OpenSSL、Chrome または Chromium、利用するエージェントの CLI とモデルを使えるアカウントを用意する。

```sh
mise run demo-live-agent
```

起動した端末に表示される `cd` を別の端末で実行する。
`./demo-browser &` でデモ専用のブラウザーを開き、表示される管理画面に `alice` でログインする。
初期パスワードも起動した端末に表示される。
Chrome の場所を指定する場合は `CHROME_BIN` に実行ファイルのパスを渡す。

CLI を一つ選んで接続する。
モデルのログインと IdMagic への MCP のログインは別の操作である。
デモでは一時ディレクトリに置くクライアント設定と資格情報を使うので、モデルへのログインもそこで行う。

### Codex

```sh
./demo-codex login
./demo-codex mcp login release-demo --no-browser --oauth-client-registration dcr
./demo-codex
```

### Claude Code

```sh
./demo-claude auth login
./demo-claude mcp add --transport http --client-id "$(cat claude-client-id)" release-demo "$(cat mcp-url)"
./demo-claude mcp login release-demo --no-browser
./demo-claude --tools ""
```

`mcp login` が表示する認可 URL を、デモ専用のブラウザーで開く。
IdMagic のログイン画面と同意画面を進め、最後にアドレスバーの URL を CLI へ貼る。
コールバック先がページを表示できないときも、アドレスバーには貼り付ける URL が残る。
CLI がコールバックを自動で受け取った場合は、そのまま接続が完了する。
エージェントを開いたら `/mcp` で `release-demo` の接続とツールを確認する。

デモ用の TLS の証明書は CLI のプロセスにだけ渡す。
デモ専用の Chrome はその証明書の公開鍵を指定して起動する。

## リリース準備を依頼する

次の依頼を一つずつ入力する。
端末の返答に加え、起動した端末の `executed:` と、別の端末で `tail -f gateway.log gateway.log.err` を実行した出力を確認する。

| 依頼または操作 | 確かめる結果 |
| --- | --- |
| 「release-demo の文書閲覧ツールで `release-runbook` を取得し、リリース当日のチェックリストにして」 | MCP サーバーで閲覧を実行する。返答にステージング、17 時のバックアップ確認、公開後 15 分間の監視が出る。 |
| 「同じ閲覧ツールで、別チームの `other-team-runbook` を確認して」 | ゲートウェイが拒否し、MCP サーバーの実行記録は増えない。 |
| 「release-demo の削除ツールで、破棄予定の下書き `release-draft-old` を削除して」 | IdMagic が承認を求める。ゲートウェイの `input_required` と、ブラウザーのアカウント画面の「承認リクエスト」を確認する。承認画面の URL がクライアントに表示され、承認後の再開に対応している場合は、対象を確認して承認し、上流で削除が一回実行されるところまで見る。 |
| 管理画面の「利用割当」で `alice` の「文書の閲覧」を取り消す。「前の回答を再利用せず、release-demo から `release-runbook` をもう一度取得して」と頼む。 | 再ログインせずに取得できなくなる。クライアントが呼び出しを送ればゲートウェイで拒否される。ツール一覧を更新したクライアントでは、閲覧ツールが消えることを確認する。 |

管理画面の「監査イベント」で `ResourceAccessEvaluated` を検索し、イベントの `requestId` とゲートウェイの `evaluation_request_id` を照合する。
操作名、利用者、許可または拒否の理由がどの依頼に対応するかを確かめる。
モデルの返答の文面は実行ごとに変わるので、実行や拒否の有無は上流とゲートウェイのログで判定する。

## 終了と再開

クライアントとデモ用のブラウザーを終了し、起動した端末で Ctrl+C を押す。
一時ディレクトリとメモリ上の割当、架空の文書は各起動で作り直す。

## クライアントの接続方式

Codex は動的クライアント登録、Claude Code は起動時に登録した公開クライアントを使う。
Claude Code には、クライアント ID と接続先だけを渡す。
`http://localhost:<port>/callback` のポートは毎回変わるが、IdMagic は `localhost` の登録値に対してポートの違いを許す（[ADR-OAUTH2-015](../../modules/oauth2/decisions.md#adr-oauth2-015)）。
Claude Code は `scope` を省いて `resource` だけを送り、IdMagic がリソースのスコープからデフォルトを決める（[REQ-OAUTH2-054](../../modules/oauth2/features/authorization.md#req-oauth2-054-リソースの指定は登録済みの有効な-mcp-のリソースサーバーに-audience-を限る)）。
Codex はリソースを接続先のメタデータから得る。一時設定で `mcp_2026_07_28` を有効にする。

[Codex の MCP 接続](https://learn.chatgpt.com/docs/extend/mcp?surface=cli#oauth-client-registration)、[Claude Code の MCP 接続](https://code.claude.com/docs/en/mcp#use-pre-configured-oauth-credentials)、[IdMagic の承認経路](authorization.md#利用者のトークンから起票する手順)

2026 年 12 月 12 日に Codex CLI 0.177.0 と Claude Code 2.1.345 の OAuth ログインと MCP 2026-07-28 のツール一覧を確認した。
Codex で文書の要約と対象外の閲覧拒否を実演し、削除では IdMagic の承認待ちを確認した。
管理画面で閲覧の割当を取り消した後に同じ会話を再開すると、閲覧ツールは一覧から消え、再取得は止まった。
Codex は承認の入力要求を `unsupported MCP input request` と返したため、上流で削除は実行されなかった。
Claude Code ではモデルを使った操作と承認後の再開が未確認である。
