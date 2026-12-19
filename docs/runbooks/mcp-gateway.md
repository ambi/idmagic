# MCP ゲートウェイの導入と運用

## 概要

この手順書は、改修していない MCP サーバーの手前に `idmagic-mcp-gateway` を配置し、IdMagic の評価が許可した要求だけを転送させるための運用作業を扱う。
ゲートウェイの設定と振る舞いは [MCP Gateway の実行環境](../modules/mcp-gateway/features/runtime.md)が定め、この手順書は設定の項目を複製しない。

対象はセルフホスト型（MCP サーバーの近くか専用ホストにゲートウェイを置く構成）だけである。
ゲートウェイを配置しないマネージド型を含め、どの運用場所を選ぶかは[運用場所の設計判断](../modules/mcp-gateway/decisions.md#運用場所を段階的に増やす)に従う。
マネージド型は [マネージド型 MCP Gateway](../modules/oauth2/features/hosted-mcp.md) が扱う。

## 構成の選び方

| 構成 | 選ぶ条件 | 追加の手順 |
| --- | --- | --- |
| `proxy`、MCP サーバーの近く | MCP サーバーと同じホストか同じ閉じたネットワークにゲートウェイを置ける | なし。この手順書の基本の手順 |
| `proxy`、専用ホスト | MCP サーバーのネットワークを制限できないが、上流が IdMagic の発行した DPoP のトークンを検査できる | [下流のトークンへの差し替え](#下流のトークンへの差し替え) |
| `envoy_ext_authz` | 既存の Envoy を執行の位置にする | [Envoy の背後に置く](#envoy-の背後に置く) |

`envoy_ext_authz` では、ゲートウェイがツールの一覧を現在の割当で絞らず、URL の elicitation で人の承認へ導かない（REQ-OAUTH2-102 の案内と同じ）。
この二つが要るなら `proxy` を選ぶ。

## 配置

| 項目 | 要件 |
| --- | --- |
| 内向きの通信 | TLS を終端する前段から `listen` への HTTP。ゲートウェイは TLS を終端しない |
| 外向きの通信 | IdMagic の realm の URL への HTTPS と、`upstream` への HTTP か HTTPS |
| 上流への到達 | ゲートウェイからだけ。[上流へ直接届かないことの確認](#上流へ直接届かないことの確認)で確かめる |
| 指標の待ち受け | `metrics_listen` は認証を持たないので、監視の収集元だけが届くアドレスに置く。不要なら書かない |
| 実行のアカウント | ゲートウェイだけに使う非 root のアカウント。シークレットと鍵のファイルを、このアカウントだけが読めるようにする |
| 配置の数 | ゲートウェイは状態を持たないので、同じ設定とシークレットで複数台を並べられる。承認を待つ要求の `requestState` はクライアントシークレットから導いた鍵で封じるため、どの台が再送を受けても読める |

前段の TLS の終端は、公開 URL（`resource`）の経路を変えずにゲートウェイへ渡す。
ゲートウェイは `resource` の経路だけを MCP の入口とし、ほかの経路には 404 を返すためである。
保護リソースのメタデータの位置（`/.well-known/oauth-protected-resource` と、その後に `resource` の経路を続けた位置）も、同じ前段からゲートウェイへ渡す。

## 成果物を作る

リポジトリの根で、配置先の OS とアーキテクチャを指定して実行ファイルを作る。

```sh
GOOS=linux GOARCH=amd64 mise run build-mcp-gateway -- "$HOME/idmagic-mcp-gateway"
```

実行ファイルは静的にリンクされ、設定ファイルと、そこから参照するファイルだけを読む。
環境変数は読まない。

コンテナで動かす場合は、この実行ファイルを `gcr.io/distroless/static-debian13:nonroot` などの基底イメージへ複製する。
設定、クライアントシークレット、鍵のファイルは読み取り専用で載せ、イメージへ焼き込まない。
コンテナの中では `listen` をコンテナのネットワークのアドレス（例 `0.0.0.0:8090`）にし、公開するポートは前段からだけ届くようにする。

## IdMagic 側の準備

1. 管理画面の「アプリケーション」の「MCP リソースサーバー」で、ゲートウェイの公開 URL を接続先として登録し、評価用のクライアントを同時に作る。
2. 登録の完了画面は、クライアント ID、一度だけ表示するクライアントシークレット、`resource`、realm の URL、`catalog: true` を含む設定の例を示す（REQ-OAUTH2-088）。画面を閉じる前に、設定の例とシークレットを控える。
3. 評価用のクライアントの資格情報は MCP クライアントへ配らない。MCP クライアントには `resource` だけを接続 URL として渡す。

ツールの公開、Agent と本人への利用割当、条件と承認の規則は、ゲートウェイを起動してツールが報告された後に行う。

## 導入

1. 実行ファイルを `/opt/idmagic-mcp-gateway/` へ置く。
2. 設定のディレクトリ（例 `/etc/idmagic-mcp-gateway`）を作る。
3. 控えたクライアントシークレットを 1 行でファイルに置き、実行のアカウントだけが読める権限（`0600`）にする。末尾の改行は除いて読まれる。
4. 登録の完了画面の例を元に設定ファイルを作り、`listen`、`upstream`、`idmagic.client_secret_file` を環境に合わせる。

```yaml
listen: 127.0.0.1:8090
metrics_listen: 127.0.0.1:9090
resource: https://mcp.example.com/mcp
upstream: http://127.0.0.1:3001/
idmagic:
  realm_url: https://idp.example.com/realms/acme
  client_id: "<評価用のクライアント ID>"
  client_secret_file: /etc/idmagic-mcp-gateway/client-secret
catalog: true
rules:
  tools:
    send_payment:
      require_approval_when: 'arguments.amount > 10000.0'
      limits:
        - { by: [user], max_requests: 10, window_seconds: 3600 }
```

IdMagic のサーバーの証明書を OS の信頼する CA で検証できないときは `idmagic.ca_file` を、ブラウザーから接続する MCP クライアントがあるときは `allowed_origins` を足す。
各項目の意味とデフォルト値は[設定](../modules/mcp-gateway/features/runtime.md#設定)にある。

## 起動

```sh
/opt/idmagic-mcp-gateway/idmagic-mcp-gateway --config /etc/idmagic-mcp-gateway/config.yaml
```

Linux では systemd のユニットとして実行のアカウントで動かし、`SIGTERM` で止める。
止めるとき、処理中の要求を最大 10 秒待つ。
設定の誤りでは起動せず、理由を標準エラーへ 1 行で書く。
監査ログは標準出力へ JSON Lines で出るので、サービスマネージャーのログか収集基盤へ集める。

起動を確かめる。

| 確認 | 操作 | 期待する結果 |
| --- | --- | --- |
| 待ち受けている | `curl -s https://mcp.example.com/.well-known/oauth-protected-resource/mcp` | 200 と、`resource` が公開 URL、`authorization_servers` が realm の URL の JSON。評価を呼ばないので、生存の確認にも使える |
| トークンがなければ通さない | `curl -i -X POST https://mcp.example.com/mcp -H 'Content-Type: application/json' -d '{}'` | 401 と、`resource_metadata` を持つ `WWW-Authenticate` |
| ツールが報告された | 管理画面で接続先の編集を開く | 上流のツールが公開の候補に並ぶ。`catalog` が有効な `proxy` だけが報告する |

ツールが報告されたら、接続先の編集でツールを公開し、エージェントの「利用する接続先」で割り当てる。
引数による拒否、承認、回数の上限は、設定ファイルの `rules` に書き、ゲートウェイを再起動して反映する。
規則の書き方は [Gateway の規則](../modules/mcp-gateway/features/runtime.md#gateway-の規則)にある。
同じ接続先に複数のゲートウェイを置くときは、すべてに同じ `rules` を置く。上限の回数は IdMagic が数えるので、ゲートウェイの間で共有される。

## 上流へ直接届かないことの確認

上流がゲートウェイを通らない要求を受け付けると、すべての執行を迂回できる（[セキュリティ上の考慮](../modules/mcp-gateway/features/runtime.md#セキュリティ上の考慮)）。
配置とネットワークの設定を変えるたびに、次を確かめる。

| 構成 | 確認 | 期待する結果 |
| --- | --- | --- |
| MCP サーバーの近く | ゲートウェイの外のホストか Agent の動くネットワークから、`upstream` のホストとポートへ接続する | 接続できない。上流がループバックで待ち受けるなら、`ss -ltn`（Windows では `netstat -an`）で待ち受けのアドレスが `127.0.0.1` か `::1` だけであることも確かめる |
| 専用ホスト | ゲートウェイを通さずに、Agent が自分で得た `downstream.resource` 宛てのトークンで上流を呼ぶ | 上流が拒否する |
| どちらでも | 割り当てていないツールを、有効なトークンでゲートウェイ経由で呼ぶ | 403。MCP サーバーのログにその呼び出しが現れない |
| どちらでも | 割り当てたツールを、有効なトークンでゲートウェイ経由で呼ぶ | MCP サーバーで実行され、監査ログの結果が `forwarded` になる |

有効なトークンを得て呼び出す手順は、[実在の MCP クライアントで確かめる手順](../../examples/mcp-client-walkthrough/README.md#5-クライアントで呼ぶ)の Agent のクライアントを使える。

## 下流のトークンへの差し替え

専用ホストでは、上流をネットワークで隔てる代わりに、ゲートウェイの鍵に束縛したトークンだけを上流に受け付けさせる（REQ-MCPGATEWAY-008）。

1. 管理コンソールでゲートウェイの接続先を開き、詳細設定「Gateway が上流へ別のトークンで転送する構成」に、上流の宛先の `resource` とスコープを入力して保存する（REQ-OAUTH2-117）。この `resource` が `downstream.resource` になる。上流を別の接続先として登録する必要はなく、評価用のクライアントのトークン交換のグラントと宛先のスコープは IdMagic が導く。
2. P-256 の秘密鍵を作り、実行のアカウントだけが読める権限（`0600`）で置く。

```sh
openssl genpkey -algorithm EC -pkeyopt ec_paramgen_curve:P-256 -out /etc/idmagic-mcp-gateway/downstream-dpop.pem
```

3. 設定ファイルに `downstream.resource` と `downstream.dpop_key_file` を足して再起動する。`downstream.resource` は 1 で登録した宛先と同じ値にする。異なると、ゲートウェイがカタログを送った後に、編集画面が警告を示す。
4. 上流で、`aud` が宛先の `resource` であり、`cnf.jkt` がこの鍵の公開部分の JWK サムプリント（RFC 7638、SHA-256 の base64url）であるトークンだけを受け付ける。上流は DPoP の証明もこの鍵で検証する。

上流が API キーや独自の OAuth を求める場合、ゲートウェイは資格情報を注入しないので、この構成を使えない。
その上流は MCP サーバーの近くに置くか、マネージド型を使う。

鍵を更新するときは、新しい鍵のサムプリントを上流に追加してからゲートウェイの鍵を差し替え、古いサムプリントを上流から外す。

## Envoy の背後に置く

`envoy_ext_authz` では、Envoy が上流へ転送し、ゲートウェイは判定だけを返す（REQ-MCPGATEWAY-007）。
設定例と手順は [Envoy の背後の MCP ゲートウェイ](../../examples/envoy-mcp-gateway/README.md)にあり、ここでは基本の手順との違いだけを示す。

- 設定ファイルに `mode: envoy_ext_authz` を書き、`upstream` と `downstream` を書かない。`resource` は Envoy の公開 URL にする。
- ゲートウェイの `listen` へは Envoy からだけ届くようにする。直接届いても上流へは転送されないが、評価の流量の予算を消費する。
- ゲートウェイはツールのカタログを IdMagic へ送らない（REQ-MCPGATEWAY-011）。接続先の編集にツールは報告されない。
- 配置の後と設定の変更のたびに、設定例の[迂回の検査](../../examples/envoy-mcp-gateway/README.md#迂回の検査)を行う。
- 上流へ接続できないときの応答は Envoy の 503 になり、監査ログの結果は `forwarded` ではなく `permitted` になる。

## カタログの参照

`catalog: true` の `proxy` は、起動後と上流の変更通知のたびに、上流のツールの一覧を IdMagic へ送る（REQ-MCPGATEWAY-011、012）。
ツールの呼び出しは、ツールの名前を操作として評価する。`catalog` は評価の対象を変えず、IdMagic に公開の候補を示すだけである（REQ-MCPGATEWAY-003）。

- 上流が変更通知の受信確認に `toolsListChanged` を含めないか 4xx を返すと、ゲートウェイは待ち受けをやめ、起動時の一覧だけを送る。上流が 5xx を返す間は、最長 5 分の間隔で待ち受けを開き直し、標準エラーに `tool change listener reconnecting` が繰り返し出る。どちらの場合も、上流のツールを変えたらゲートウェイを再起動する。
- 一覧の取得か送信の失敗は、標準エラーの `tool catalog failed` の行に理由が残り、要求の執行は続く。前回送った一覧のまま評価される。
- ツールが 100 件か 10 ページを超えると、一覧は途中までになる。

`catalog` を書かないか偽にしても、接続先に公開したツールは評価で転送される。カタログを送らないので、新しいツールは公開の候補に出ない。

## 監査ログと評価の記録の突き合わせ

ゲートウェイは要求ごとに、`kind` が `mcp_gateway_request` の 1 行を標準出力へ書く（REQ-MCPGATEWAY-006）。
ゲートウェイの記録は主体と Agent を持たないので、誰の呼び出しかは IdMagic の `ResourceAccessEvaluated` で確かめる。

1. ゲートウェイの行の `evaluation_request_id` を控える。行の `correlation_id` は、MCP クライアントへの応答と上流への要求の `X-Request-ID` と同じ値である。
2. 管理画面の「監査イベント」で `ResourceAccessEvaluated` を開き、`requestId` が控えた値と一致する記録を探す。
3. 記録の `userId`、`agentId`、`actorChain` が呼び出した主体である。

`evaluation_request_id` が空の行は、評価まで届かなかったか評価できなかった要求で、IdMagic に対応する記録はない。

ゲートウェイの結果と、MCP サーバー側で調べることは次のとおりである。

| 結果 | 意味 | MCP サーバーへの到達 |
| --- | --- | --- |
| `forwarded` | 許可され、上流が応答した | 届いた |
| `permitted` | `envoy_ext_authz` で許可を返した | Envoy が転送した。上流の結果は Envoy のログで確かめる |
| `denied`、`unauthenticated`、`invalid`、`input_required` | 拒否、トークンの不備、解釈できない要求、人の承認待ち | 届いていない |
| `unavailable` | 評価か下流のトークンの交換ができなかった | 届いていない |
| `upstream_failed` | 許可した要求の上流との通信が失敗し、502 を返した | 接続の前に失敗したなら届いていない。途中で切れた場合は届いた可能性があるので、MCP サーバーのログで確かめる |
| `approval_outcome_unknown` | 承認した操作の転送の後で通信が失敗した | 不明。MCP サーバーで実行の有無を確かめ、確かめる前に新たな承認で再実行しない |

指標は `metrics_listen` の `GET /metrics` で、`mcp_gateway_requests_total` と `mcp_gateway_evaluation_duration_seconds` を公開する。

## 障害時の対応

| 症状 | 原因の候補 | 対応 |
| --- | --- | --- |
| ゲートウェイが起動しない | 設定の誤り。標準エラーに項目名を含む理由が出る | 理由の項目を[設定](../modules/mcp-gateway/features/runtime.md#設定)に合わせて直す。`resource`、`idmagic.realm_url`、`downstream.resource` は `https://` だけを受け付ける |
| すべての呼び出しが 503 になり、結果が `unavailable` で理由が `evaluation_failed` | IdMagic へ届かない、IdMagic の CA を検証できない、評価用のクライアントの資格情報が無効、評価の流量制限 | 同じ相関 ID の `evaluation failed` の行の `error` に、接続の失敗か IdMagic の状態コード（資格情報の無効なら 401、流量制限なら 429）が出る。realm の URL への HTTPS の到達、`idmagic.ca_file`、シークレットのファイルとクライアントの状態を確かめる。上流へは届かないので、復旧後に MCP クライアントが再送する |
| 理由が `token_exchange_failed` | 接続先の登録に上流の宛先がない、`downstream.resource` が登録の宛先と異なる、評価用のクライアントが登録に結び付いていない、操作が人の承認を求める | 編集画面の警告と、[下流のトークンへの差し替え](#下流のトークンへの差し替え)の 1 と 3 を確かめる。承認を求める操作は交換で転送できない |
| 結果が `upstream_failed` で 502 | 上流が止まっている、`upstream` の誤り | 上流を復旧する。ゲートウェイは再送しない |
| MCP クライアントが保護リソースのメタデータを拒否する | 接続先の URI、設定の `resource`、MCP クライアントの接続 URL が末尾まで一致しない | 三つを同じ値に揃える。前段で経路を書き換えていないかも確かめる |
| 公開 URL へ 404 が返る | 前段がゲートウェイへ渡す経路が `resource` の経路と違う、`envoy_ext_authz` でクエリを付けた | 前段の転送の設定を直す |
| ブラウザーのクライアントだけ 403 になる | `Origin` が `allowed_origins` にない | 値を足して再起動する |
| ツールが公開の候補に出ない | `catalog` が無効、`envoy_ext_authz` の構成、上流へ届かない | 標準エラーのカタログの送信の失敗を確かめる。接続先の編集で報告の時刻を確かめる |
| 承認の後の再送が拒否され、理由が `request_state_invalid` | クライアントシークレットを更新した、台ごとにシークレットが違う | 承認を待つ要求は最初から呼び直させる。複数台は同じシークレットで同時に再起動する |
| 割り当てたツールが 403 になる | 割当、条件、ツールの公開 | `ResourceAccessEvaluated` の記録の理由を確かめる |

クライアントシークレットを更新するときは、新しいシークレットのファイルを置いてから全台を再起動する。
古いシークレットで動く台が残る間、その台の評価は `evaluation_failed` で 503 になる。
