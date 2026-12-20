# リソースアクセスの評価

## 概要

登録した Gateway は、トークンの検証、段階のスコープ、Gateway の規則から操作の可否を決める。
人の承認を求めた操作では、IdMagic の承認の API を呼ぶ。
上流宛のトークンはトークンエンドポイントで交換する。

## モデル

承認の API は、認証した機密クライアントに束縛した Gateway の有効な接続先と、提示されたトークンを照合する。
トークンから主体と行為者を導き、提示の証明、現在の割当、承認の明細を確かめる。

| トークン | 主体 | 行為者 |
| --- | --- | --- |
| `principal_type` が `agent` | `agent:<agent_id>` | `agent_chain` のうち主体を除く Agent |
| `principal_type` が `external_workload` | `wag_policy:<発行元 ID>/<発行ポリシー ID>` | なし |
| サブジェクトが登録されたクライアントでない | `user:<sub>` | `agent_id` と `agent_chain` の Agent |
| 上のどれでもない | 拒否する | 拒否する |

## 操作

### リソースサーバーによる登録済みツールの評価

#### REQ-OAUTH2-083 ツールの実行には、ツールの変更度が求める段階のスコープと、その段階の現在の割当を要求する

- 承認の API でツールの操作を受けたとき、OAuth2 は、Gateway が申告した `tool_impact` から次の表で段階を選び、トークンの段階のスコープと現在の割当の両方を確かめる。

| 申告した変更度（`tool_impact`） | 求める段階のスコープ | 判定する関係 |
| --- | --- | --- |
| `none` | `mcp.read` | `use_read` |
| `reversible` | `mcp.write` | `use_reversible` |
| `irreversible`、または申告がない | `mcp.destructive` | `use_all` |

- トークンが求める段階のスコープを持たない場合、OAuth2 は、200 と `decision=false`、理由 `insufficient_scope` を返す。
- `tool_impact` が三つの値のどれでもない場合、OAuth2 は、400 と `invalid_request` で拒否する。
- 通常のマネージド型の操作では、OAuth2 は、トークンの段階のスコープで判定する。
- マネージド型の集約の操作では、OAuth2 は、上流の現在の割当も確かめる（REQ-OAUTH2-131）。

#### REQ-OAUTH2-115 外部ワークロードの評価は記録した発行ポリシーへの操作割当で判定する

- 外部ワークロードの承認の API と集約の上流の割当を判定するとき、OAuth2 は、トークンに記録した発行ポリシーを主体として使う。
- 外部ワークロードのトークンで承認の起票か上流宛の交換を求められたとき、OAuth2 は、拒否する。

### リソースサーバーによる表示可能なツールの取得

#### REQ-OAUTH2-099 ツール一覧の評価は、現在の割当が満たす段階のスコープを返す

- マネージド型の集約のツール一覧を作るとき、OAuth2 は、上流の現在の割当が満たす段階のスコープとトークンの段階のスコープの両方を満たすツールを含める（REQ-OAUTH2-130）。
- マネージド型の直接の接続先のツール一覧を作るとき、OAuth2 は、トークンの段階のスコープで絞る（REQ-MCPGATEWAY-015）。

### リソースサーバーによるツールカタログの送信

#### REQ-OAUTH2-086 リソースサーバーはツールのカタログを送信でき、カタログは公開設定を変えない (superseded by REQ-OAUTH2-123)

ツールの集合と変更度は Gateway の規則に置く。

### リソースサーバーによる操作の評価

#### REQ-OAUTH2-062 登録した Gateway は提示トークンの主体の承認だけを扱える

- `POST /resource-access/approval` では、OAuth2 は、`idmagic_mcp_operation/invoke` の承認の起票と参照と消費を行う。
- クライアントを認証できない場合、OAuth2 は、401 と `invalid_client` で拒否する。
- 認証したクライアントに束縛した Gateway がないか、要求の `resource` がその Gateway の上流の接続先でないか、その接続先が有効でない場合、OAuth2 は、403 と `access_denied` で拒否する。
- 提示されたトークンが無効、失効、期限切れ、別のテナントのものか、`aud` が登録の `resource` を含まない場合、OAuth2 は、200 と `decision=false`、理由 `token_rejected` を返す。
- OAuth2 は、主体と行為者をトークンから導く。
- 要求の主体と行為者とテナントの申告を受けたとき、OAuth2 は、その値を使わない。
- 主体か行為者をトークンから導けない場合、OAuth2 は、200 と `decision=false`、理由 `principal_unresolved` を返す。
- トークンの段階のスコープと現在の割当が許可する場合、OAuth2 は、REQ-OAUTH2-065 と REQ-OAUTH2-093 に従って承認を起票、参照、消費する。
- 承認の API の応答では、OAuth2 は、`Cache-Control: no-store` と承認の結果を返す。
- `token`、`resource_type`、`resource_id`、`relation`、`operation_key` のどれかがない場合、OAuth2 は、400 と `invalid_request` で拒否する。
- `gateway_rule` か `token_exchange_resource` を伴う要求を受けたとき、OAuth2 は、400 と `invalid_request` で拒否する。
- クライアントの認証と入力の検査を通る要求を受けたとき、OAuth2 は、テナントとクライアント ID ごとに `resource_access` の固定窓の回数を数える。
- 固定窓の上限を超えた場合、OAuth2 は、429 と `rate_limited` と残り秒数の `Retry-After` を返し、承認や提示の証明を消費しない。
- 流量制限の設定が省略されているとき、OAuth2 は、一秒に 100 回の固定窓を適用する。
- 流量制限の設定を変更するとき、OAuth2 は、正の整数の `RATE_LIMIT_RESOURCE_ACCESS_MAX_REQUESTS` と `RATE_LIMIT_RESOURCE_ACCESS_WINDOW_SECONDS` を受け付ける。
- 共有カウンターの障害では、OAuth2 は、429 と `rate_limited`、30 秒の `Retry-After` を返す。
- レートリミッターが未配線か必要なストアを読み書きできない場合、OAuth2 は、503 と `temporarily_unavailable` で拒否する。
- OAuth2 は、承認の結果を `ResourceAccessEvaluated` に記録する。
- トークンと提示の証明を検証して主体を導けたとき、OAuth2 は、主体と行為者と要求の相関をイベントに含める。
- 提示の証明が成り立たない場合、OAuth2 は、主体をイベントに含めない。

#### REQ-OAUTH2-063 承認の API は送信者制約付きトークンの提示の証明を確かめる

- DPoP に束縛したトークンで、`dpop_proof` の鍵、`htm`、`htu`、`ath`、`iat` が正しく、`htu` が登録の `resource` の配下であるとき、OAuth2 は、証明の `jti` を共有の保存先に記録する。
- mTLS に束縛したトークンでは、OAuth2 は、Gateway が終端した接続の証明書の拇印が束縛と一致することを確かめる。
- 証明がないか、不一致か、再利用された場合、OAuth2 は、200 と `decision=false`、理由 `sender_proof_invalid` を返す。
- 送信者制約のないトークンでは、OAuth2 は、証明の `jti` を記録しない。

#### REQ-OAUTH2-079 Gateway は登録の上流の宛先へトークンを交換できる

Gateway の登録で定めた上流宛に RFC 8693 のトークン交換を行う。

| Gateway の上流 | 交換先 |
| --- | --- |
| セルフホスト型で上流の宛先を持つ | 宛先の `resource` |
| マネージド型で認証の方式が `token_exchange` | 上流の `upstream_url` |
| それ以外 | なし |

- 認証した機密クライアントに束縛された Gateway が、登録の上流の宛先を `resource` として交換するとき、OAuth2 は、元トークンの `aud` がその上流か上流を含む集約の有効な接続先に一致し、元トークンが段階のスコープを持つことを確かめる。
- 登録済み Gateway の上流宛の交換では、OAuth2 は、Gateway が証明した DPoP か mTLS の鍵へ交換後のトークンを束縛する。
- 登録済み Gateway の上流宛の交換では、OAuth2 は、トークンの失効、委任の付与、委任の深さの検査を適用する。
- 登録済み Gateway の上流宛の交換では、OAuth2 は、発行するトークンの宛先を登録の交換先にし、スコープを登録の宛先のスコープか要求された部分集合に限る。
- OAuth2 は、Gateway の登録から交換グラントと宛先のスコープを導き、交換後のトークンの寿命を 60 秒と元のトークンの残り時間の短い方に限る。
- Gateway が `actor_token` または外部ワークロードを主体にして交換を求めた場合、OAuth2 は、拒否する。
- マネージド型の Gateway が人の承認を要する操作と上流交換を併用する場合、OAuth2 は、承認の使用を確定せずに拒否する。
- OAuth2 は、上流への交換で `TokenExchanged` の `senderConstraintRebound` を真にする。
- **判断**：Gateway の認証と登録された宛先の照合を交換の根拠とする。元トークンの証明の検証は Gateway を信頼する。この信頼は、管理者がクライアントと上流を束縛する登録の範囲に限る。

### 承認した操作の評価

承認の API へ送る操作は、人が承認した一回の操作として評価する。
対象は、承認リクエストの `authorization_details` のうち、`type` が組み込みの `idmagic_approved_operation`、`locations` が登録の `resource` を含み、`actions` が `relation` を含み、`identifier` が `resource_id` と等しい明細である。
引数は明細の `fields` と比べる。
承認の使用権はリソースサーバーと `operation_key` の組が得る。
承認リクエストは、Agent が CIBA で起票してトークンへ引き換えるか、執行点の求めで承認の API が起票してトークンを変えずに識別子で参照する（REQ-OAUTH2-093）。

| 状況 | 結果 |
| --- | --- |
| 未使用の承認への一致する要求 | 許可。使用権を記録する |
| 使用権を持つ組の再送 | 許可。`replayed` が真 |
| 別の `operation_key` | 不許可。`approval_already_used` |

実行側が同じ `operation_key` の許可を再利用するときは、その鍵ごとに業務作用を一回に保ち、結果を応答の `approval_request_id` と `operation_digest` とともに記録する。
この方式では、結果の不明な要求を同じ `operation_key` で再送できる。
MCP ゲートウェイは、要求ごとに異なる鍵を作り、同じ鍵の再送の許可も転送には使わない方式を採る。
この方式は承認ごとの転送を最大一回にし、MCP サーバーに重複排除を要求しないが、承認の消費後に未実行で終わるか、結果が不明になる可能性を持つ。
IdMagic は業務の実行結果を持たず、認可の使用記録だけで処理の成功や実行先の内部の一回性を保証しない。

#### REQ-OAUTH2-065 承認が必要な操作は承認と同じ対象と引数で一度だけ許可する

- 承認の API へ送る操作で、REQ-OAUTH2-062 の論理積を満たし、トークンの承認リクエストの明細が操作と一致し、`operation_parameters` が明細の `fields` と等しく、使用権が未使用か同じ組のものであるとき、OAuth2 は、200 と `decision=true`、`approved_operation` の `approval_request_id`、`operation_digest`、`replayed` を返し、それらを載せた `ResourceAccessEvaluated` を発行する。
- `operation_parameters` と `fields` を比べるとき、OAuth2 は、キーの順序と空白を無視し、文字列を正規化せず、どちらもないものを等しいものとして扱う。
- 明細が一致しないか、引数が等しくない場合、OAuth2 は、200 と `decision=false`、理由 `approved_operation_mismatch` を返し、使用権を記録しない。
- `operation_parameters` が JSON のオブジェクトでないか、キーが重複するか、絶対値が 2 の 53 乗以上の数か有効桁が 15 桁を超える数を含む場合、OAuth2 は、200 と `decision=false`、理由 `approved_operation_mismatch` を返す。
- 承認要求の操作で、REQ-OAUTH2-093 の参照も起票も伴わず、トークンが CIBA の承認から発行されたものでないか、`idmagic_approved_operation` の一致する明細を持たないか、トークン交換で派生したものである場合、OAuth2 は、REQ-OAUTH2-062 の割当の判定の後に、200 と `decision=false`、理由 `approval_required` を返す。
- マネージド型の Gateway が承認を求めない操作を許可するとき、OAuth2 は、トークンが持つ承認の使用権を記録しない。
- 承認リクエストの `expires_at` を過ぎたか、承認リクエストが残っていないか、トークンの主体とクライアントが承認リクエストと異なる場合、OAuth2 は、200 と `decision=false`、理由 `approval_expired` を返す。
- 別の `operation_key` で使用権が記録済みの場合、OAuth2 は、200 と `decision=false`、理由 `approval_already_used` を返す。
- 別の `operation_key` の要求が並行した場合、OAuth2 は、ちょうど一方だけを許可する。
- トークンの拒否、送信者の証明の不正、割当の不許可で不許可を返すとき、OAuth2 は、使用権を記録しない。
- マネージド型の Gateway の上限の超過で不許可を返すとき、OAuth2 は、使用権を記録しない（REQ-OAUTH2-092）。
- マネージド型の Gateway の評価で、別の `operation_key` の要求が並行して使用権を得られなかった場合、OAuth2 は、その要求が数えた上限の回数を戻さない。
- 承認要求の操作で `operation_key` がないか、`operation_key` が 256 文字を超えるか制御文字を含むか、`operation_parameters` が 64 KiB を超える場合、OAuth2 は、400 と `invalid_request` で拒否する。
- 使用権の記録を読み書きできない場合、OAuth2 は、503 と `temporarily_unavailable` を返し、許可しない。
- 理由 `approval_required`、`approval_expired`、`approved_operation_mismatch` で不許可を返すとき、OAuth2 は、`authorization_remediation` の `authorization_details` に、`type` が `idmagic_approved_operation`、`locations` が登録の `resource` だけ、`actions` が `relation` だけ、`identifier` が `resource_id`、`fields` が `operation_parameters` の明細を返す。
- `operation_parameters` がない操作でその応答を返すとき、OAuth2 は、明細に `fields` を含めない。
- `operation_parameters` が JSON のオブジェクトとして読めないか、理由が `approval_already_used` である場合、OAuth2 は、`authorization_remediation` を返さない。
- **判断**：使用済みの承認には明細を示さない。結果を確かめずに新しい承認で再実行させないためである。
- **判断**：明細は要求と登録の写しに限る。トークンのクレームと承認リクエストの内容を返さず、REQ-OAUTH2-062 の不許可の応答の制約と両立させる。
- **判断**：明細のないトークンを、割当の判定の後に `approval_required` とする。Agent が承認の不足と権限の不足を区別でき、権限のない呼び出し元には承認の要否を知らせない。
- **判断**：短い予約と確定を採らない。予約の期限が切れた後の再試行は、結果の不明な一回目と二重に実行され得る。同じ鍵の再送だけを許し、呼び出し側が同じ実行の重複を排除するか、MCP ゲートウェイのようにその許可を再送へ使わない。
- **判断**：承認の明細を組み込みの一つの型にする。承認を求めるかどうかを決めるのは Gateway の規則であり、明細の型ごとの検証と表示を管理者に定義させる必要がない。
- **判断**：使用の期限をトークンの期限で延ばさない。人が判断した有効期間を超えて操作を実行させないためである。

#### REQ-OAUTH2-093 承認の API は起票と参照と単回使用を扱う

- **上位の要件**：[REQ-OAUTH2-065](#req-oauth2-065-承認が必要な操作は承認と同じ対象と引数で一度だけ許可する)
- 承認が必要な操作で、`approval_start` が `true` の評価がほかの論理積を満たし、トークンの主体が利用者で、トークンが CIBA の承認から発行されたものでなく、`approval_request_id` を伴わないとき、OAuth2 は、明細を組み立てた `Pending` の承認リクエストを有効期間 600 秒で作り、本人のメールアドレスへ承認の依頼を通知し、200 と `decision=false`、理由 `approval_pending`、`approval_request` の `id`、`status`、`expires_at`、`approval_uri` を返す。
- 承認リクエストを起票するとき、OAuth2 は、`type` が `idmagic_approved_operation`、`locations` が登録の `resource` だけ、`actions` が `relation` だけ、`identifier` が `resource_id`、`fields` が `operation_parameters` の明細を一つだけ置き、`operation_parameters` がない操作では `fields` を置かない。
- 承認リクエストを起票するとき、OAuth2 は、トークンの `sub` を判断する利用者、トークンのクライアントと Agent を起票の相手、評価した登録を起票したリソースサーバーとして記録し、スコープと `binding_message` を記録しない。
- `tool_impact` を伴う評価で承認リクエストを起票するとき、OAuth2 は、その値を Gateway が申告したツールの変更度として承認リクエストに記録する。
- `tool_impact` を伴わない評価で承認リクエストを起票するとき、OAuth2 は、申告した変更度を記録しない。
- `approval_uri` を返すとき、OAuth2 は、アカウントポータルの承認リクエストの画面の URL に承認リクエストの `id` だけを付ける。
- テナント、利用者、クライアント、Agent、登録、承認の明細、正規化した引数が同じで期限内の `Pending` の承認リクエストがある場合、OAuth2 は、新たに起票せず、その承認リクエストを `approval_request` に返し、通知を送らない。
- リソースサーバーが起票した期限内の `Pending` の承認リクエストを、同じ利用者が 10 件持つ場合、OAuth2 は、起票せず、200 と `decision=false`、理由 `approval_request_limit_exceeded` を返し、通知を送らない。
- 同じ利用者への起票が並行した場合、OAuth2 は、重複の判定と件数の上限を直列に適用する。
- `approval_request_id` を伴う評価が、REQ-OAUTH2-062 の論理積を満たし、参照した承認リクエストが評価した登録の起票した `Approved` で期限内であり、利用者、クライアント、Agent がトークンと一致し、明細と引数が REQ-OAUTH2-065 の照合で一致し、使用権が未使用か同じ組のものであるとき、OAuth2 は、トークンが承認の明細を持たなくても、REQ-OAUTH2-065 と同じ許可の応答とイベントを返し、承認リクエストを `Consumed` にする。
- 参照した承認リクエストが `Pending` で、明細と引数が一致する場合、OAuth2 は、200 と `decision=false`、理由 `approval_pending`、同じ承認リクエストの `approval_request` を返す。
- 参照した承認リクエストが `Denied` である場合、OAuth2 は、200 と `decision=false`、理由 `approval_denied` を返し、起票しない。
- 参照した承認リクエストが期限を過ぎたか、残っていないか、評価した登録が起票したものでないか、利用者、クライアント、Agent がトークンと異なり、`approval_start` が `true` である場合、OAuth2 は、残っていない承認として扱い、新たに起票する。
- 参照した承認リクエストが同じ理由で使えず、`approval_start` が `true` でない場合、OAuth2 は、200 と `decision=false`、理由 `approval_expired` を返す。
- 参照した承認リクエストの明細か引数が一致しない場合、OAuth2 は、200 と `decision=false`、理由 `approved_operation_mismatch` を返し、起票しない。
- 参照した承認リクエストの使用権が別の `operation_key` で記録済みの場合、OAuth2 は、200 と `decision=false`、理由 `approval_already_used` を返す。
- トークンの主体が Agent である場合、OAuth2 は、起票せず、REQ-OAUTH2-065 の `approval_required` の応答を返す。
- トークンの拒否、送信者の証明の不正、主体の未解決、割当かスコープの不許可で不許可を返すとき、OAuth2 は、起票せず、承認リクエストを参照しない。
- 起票か保留中の参照で不許可を返すとき、OAuth2 は、`ResourceAccessEvaluated` にその承認リクエストの `approvalRequestId` を含める。
- `approval_start` が `true` と `false` のどちらでもないか、`approval_request_id` が UUID でない場合、OAuth2 は、400 と `invalid_request` で拒否する。
- 承認ストアを読み書きできない場合、OAuth2 は、503 と `temporarily_unavailable` を返し、許可も起票もしない。
- **判断**：起票、参照、消費を一つの入口に置く。DPoP の証明は一回しか使えず、Gateway は一回の操作でこの API を一回だけ呼ぶ。
- **判断**：承認をトークンではなく承認リクエストに置く。汎用の MCP クライアントはトークンを差し替えず、承認それ自体は許可を与えず、再評価で判定する。
- **判断**：参照できる承認を、同じ登録が同じ利用者、クライアント、Agent の評価で起票したものに限る。CIBA の承認と他人の承認を、識別子を知るだけで使わせない。
- **判断**：起票を割当の判定などの後に置く。権限のない呼び出し元に本人へのメールを送らせない。
- **判断**：同じ操作の起票を重ねず、保留中の件数を限る。評価の流量制限はクライアント単位で、本人へのメールの濫用を抑えられない。
- **判断**：主体が Agent のトークンでは起票しない。承認する本人が MCP クライアントの前にいないので、承認者を解決する規則が別に要る。

## 品質

承認の応答時間は [SLO-RESOURCE-ACCESS-LATENCY](../../../requirements/quality.md#サービス目標) に従う。

## セキュリティ上の考慮

承認の明細と主体は提示されたトークンに束縛する。
保留中の承認を本人だけが開けるようにし、同じ利用者、クライアント、Agent、接続先、操作の承認だけを消費する。
Gateway の資格情報を守る責任は Gateway の管理者が持つ。

## 実現方式

### アーキテクチャ

OAuth2 は承認の起票と参照と使用を編成し、現在の割当は `RelationChecker` へ委ねる。
Gateway は通常の操作をトークンと規則で判定し、承認を要する操作だけ承認の API を呼ぶ。
