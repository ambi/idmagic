# リソースアクセスの評価

## 概要

この文書は、登録したリソースサーバーが、提示されたアクセストークンで自身の資源への操作を実行してよいかを、業務処理の直前に評価する仕様である。

| 項目 | 内容 |
| --- | --- |
| 責務 | リソースサーバーの認証と登録の解決、規則の照合、トークンの検証、送信者制約の確認、関係の判定との合成 |
| 行為者 | 登録したリソースサーバー |
| 扱わないもの | 関係の判定は [AccessControl](../../authorization/features/check.md) が、Agent の発行の上限とポリシーは[ガードレール](guardrail.md)が、業務処理の成功と原子性はリソースサーバーが扱う |

## モデル

許可は次の論理積である。

1. 呼び出し元のクライアントを認証でき、そのクライアントに束縛した `Active` の `McpResourceServer` がある。
2. 要求した `resource_type` と `relation` の組が、登録の `access_rules` にある。
3. 提示されたトークンが有効で、失効しておらず、要求先のテナントのものであり、`aud` が登録の `resource` を含む。
4. 送信者制約付きのトークンなら、提示の証明が一致する。
5. 規則が `authorization_detail_type` を指定するなら、トークンの `authorization_details` に一致するものがある。規則が `requires_approved_operation` を持つなら、この一致は 8 で判定する。
6. トークンから導いた主体と行為者について、AccessControl が規則の `scopes` を含めて許可する。
7. 規則が `condition` を持つなら、[条件の評価](#条件の評価)が拒否せず、評価でき、承認を求めるなら 8 へ進む。
8. 規則が `requires_approved_operation` を持つか、条件が承認を求めるなら、[承認した操作の評価](#承認した操作の評価)が許可する。
9. 規則が `limits` を持つなら、[実行回数の上限](#実行回数の上限)を超えない。

主体と行為者は、提示されたトークンだけから導く。

| トークン | 主体 | 行為者 |
| --- | --- | --- |
| `principal_type` が `agent` | `agent:<agent_id>` | `agent_chain` のうち主体を除く Agent |
| `principal_type` が `external_workload` | `wag_policy:<発行元 ID>/<発行ポリシー ID>` | なし |
| サブジェクトが登録されたクライアントでない | `user:<sub>` | `agent_id` と `agent_chain` の Agent |
| 上のどれでもない | 評価しない | 評価しない |

## 操作

### リソースサーバーによる登録済みツールの評価

#### REQ-OAUTH2-083 ツールの実行には、ツールの変更度を覆う段階の接続先の割当を要求する

- `idmagic_mcp_operation/invoke` とツール名の評価を受けたとき、OAuth2 は、認証した接続先の `tool.name` が一致する規則だけを選び、次の表でツールの変更度から選んだ関係について、その接続先への現在の割当を判定する。

| ツールの変更度（`tool.impact.changes`） | 判定する関係 | その関係を満たす割当の段階 |
| --- | --- | --- |
| `none` | `use_read` | 読み取りだけ、取り消せる変更まで、すべて |
| `reversible` | `use_reversible` | 取り消せる変更まで、すべて |
| `irreversible`、または変更度を登録していない | `use_all` | すべて |

- 組み込みの型 `idmagic_mcp_operation` のツールを評価したとき、OAuth2 は、`resource_id_argument` を読まず、対象によって判定を変えない。
- 対象別の型と関係を持つツールを評価したとき、OAuth2 は、`operation_parameters` の宣言した引数から文字列の対象 ID を解決し、接続先の割当と従来の対象別関係の双方を要求する。
- 対象別の型と関係を持つツールで宣言した対象を解決できない場合、OAuth2 は、`decision=false` と `operation_not_registered` を返し、操作を許可しない。
- **判断**：割当の単位を、ツールごとと対象ごとから、接続先の全体とツールの分類の段階へ変える。Gateway がなくても効く範囲に割当を限り、ツールと対象の単位の規則は Gateway に置くためである（[ADR-ARCH の二層の分担](../../../design/architecture/decisions.md#ai-エージェントの統制をidmagic-の登録と割当と取り外せる-mcp-gateway-の規則の二層に分ける)）。変更度を登録していないツールを最も広い段階にだけ含めるのは、分類のないツールを読み取りとして扱うと、管理者が確かめていない変更を許すためである。
- 登録したツールを評価したとき、OAuth2 は、REQ-OAUTH2-062 のトークン、宛先、送信者制約、主体、スコープ、条件、承認、上限の検査を適用する。
- ツールに対応した規則を従来の型と関係で直接評価された場合、OAuth2 は、`operation_not_registered` で拒否し、操作割当の検査を省略しない。
- `idmagic_mcp_method/access` で `server/discover`、`initialize`、`notifications/initialized`、`ping`、`tools/list` の評価を受けたとき、OAuth2 は、現在の割当と必要スコープを満たす登録済みツールが一つ以上ある主体だけに接続の準備を許可する。
- 接続の準備に利用できる操作割当がない場合、OAuth2 は、`decision=false` と `operation_assignment_required` を返し、接続の準備を許可しない。
- 操作割当か必要な対象関係が不許可である場合、OAuth2 は、承認の有無によらず実行を拒否し、承認の使用権と実行回数を消費しない。
- 管理者が操作割当を取り消したとき、OAuth2 は、既発行トークンによる次の操作評価にも現在の割当を適用する。

#### REQ-OAUTH2-115 外部ワークロードの評価は記録した発行ポリシーへの操作割当で判定する

- [WAG から発行した](workload-authorization-grant.md)トークンを評価するとき、OAuth2 は、トークンに記録した発行ポリシーを主体、行為者を空として、REQ-OAUTH2-083 と REQ-OAUTH2-099 の操作割当、対象別の制約、スコープ、条件と上限を適用する。
- 外部ワークロードのトークンが `act` を持つか、発行ポリシーを記録していない場合、OAuth2 は、200 と `decision=false`、理由 `principal_unresolved` を返す。
- 外部ワークロードの評価で上限を数えるとき、OAuth2 は、`by` の `agent` の値に外部主体の不透明な `sub` を使い、`user` の上限を適用しない。
- 外部ワークロードの評価で人の承認が必要になった場合、OAuth2 は、承認を起票せず、200 と `decision=false`、理由 `approval_required` を返す。
- 外部ワークロードの評価で `token_exchange_resource` を受けた場合、OAuth2 は、ほかの論理積を満たす評価に 200 と `decision=false`、理由 `token_exchange_not_permitted` を返し、交換の許可を発行しない。
- 外部ワークロードの評価を記録するとき、OAuth2 は、`ResourceAccessEvaluated` に外部主体の不透明な `sub`、発行元 ID と発行ポリシー ID を含め、`userId` と `agentId` を含めない。
- **判断**：主体を個々の外部主体ではなく発行ポリシーにする。ポリシーは署名済みクレームの完全一致で外部ワークロードの集合を決めるので、初回の利用より前に割り当てられ、`workspace` や `agent_id` の違いで区別できる。Google Cloud IAM の principalSet と OpenBao の JWT 認証のロールも、発行元とクレームの条件で権限を与える。
- **判断**：交換の許可を出さない。外部ワークロードを subject にした Token Exchange は定めていないので、`downstream` を使う Gateway とマネージド型の `token_exchange` は外部ワークロードを転送しない。
- **判断**：承認を起票しない。外部ワークロードには承認を判断する本人がいない。

### リソースサーバーによる表示可能なツールの取得

#### REQ-OAUTH2-099 ツール一覧の評価は現在の操作割当とスコープを満たす名前を返す

- `idmagic_mcp_method/access` の `tools/list` を評価するとき、OAuth2 は、REQ-OAUTH2-083 と同じ主体と行為者とスコープで、公開済みの各ツールの操作割当を確認する。
- 一つ以上の操作割当を満たすとき、OAuth2 は、評価を許可し、その名前を重複なく辞書順の `allowed_tools` として返す。
- 一つも操作割当を満たさない場合、OAuth2 は、既存どおり評価を不許可にし、ツール名を返さない。
- 割当の確認を完了できない場合、OAuth2 は、部分的な一覧を返さず評価不能にする。
- 一覧を評価するとき、OAuth2 は、実行引数や対象を必要とする条件と承認を評価せず、承認、規則の実行回数、各ツールの交換許可を消費しない。
- 一覧以外の評価か不許可の評価では、OAuth2 は、`allowed_tools` を返さない。
- 現在割当とスコープを満たすツールが一つ以上ある接続準備の評価で上流宛の交換を求められたとき、OAuth2 は、REQ-OAUTH2-079 の登録の交換先だけに既存の単回使用の交換許可を発行する。
- **判断**：一覧は操作の候補を示す。具体的な引数、対象関係、条件、承認、上限による最終的な実行可否は呼び出しごとに評価する。

### リソースサーバーによるツールカタログの送信

#### REQ-OAUTH2-086 リソースサーバーはツールのカタログを送信でき、カタログは公開設定を変えない

- 紐付けた `Active` の登録を持つクライアントが `POST /resource-access/tools` に `tools` と `complete` を送ったとき、OAuth2 は、204 と `Cache-Control: no-store` を返し、その登録の最新のカタログとして一覧、`complete`、受信の時刻を保存する。
- カタログが `downstream_resource` を伴うとき、OAuth2 は、その値をカタログとともに保存する。
- カタログが `downstream_resource` を伴わないとき、OAuth2 は、値のないカタログとして保存する。
- `downstream_resource` が 2048 文字を超える場合、OAuth2 は、400 と `invalid_request` で拒否し、前回のカタログを保持する。
- カタログを保存したとき、OAuth2 は、前回のカタログを置き換え、登録の `access_rules`、操作の識別子、操作割当、`updated_at` を変えない。
- ツールの集合と、各ツールの `title`、`description`、`arguments` の集合が直前のカタログと異なるカタログを保存したとき、OAuth2 は、直前のカタログの一覧と `complete` を変更前の一覧として、受信の時刻を変更の時刻として保つ。
- 内容が直前のカタログと同じカタログを保存したとき、OAuth2 は、変更前の一覧と変更の時刻を変えない。
- `tools` が JSON の配列でないか、101件以上であるか、`name` が空か128文字を超えるか `:` か `#` を含むか、`name` が重複するか、`title` が256文字を超えるか、`description` が2048文字を超えるか、`arguments` が33件以上か128文字を超える要素を含むか、`complete` が `true` と `false` 以外である場合、OAuth2 は、400 と `invalid_request` で拒否し、前回のカタログを保持する。
- クライアントに紐付けた `Active` の登録がない場合、OAuth2 は、403 と `access_denied` で拒否し、カタログを保存しない。
- カタログの入口の流量が上限を超えた場合、OAuth2 は、評価と同じ上限の規則で拒否し、カタログを保存しない。
- **判断**：閉域の MCP サーバーのカタログは、この入口への報告で受ける。IdMagic は閉域へ到達できないためである。公開された MCP サーバーのカタログは、管理者の操作による直接の取得（[REQ-OAUTH2-095](admin-access.md#req-oauth2-095-公開された-mcp-サーバーからの取得は-prm-が-idmagic-を信頼すると宣言した宛先へだけ一覧取得用のトークンを送る)）でも得る。カタログは評価用のクライアントで認証し、報告の入口は登録の外の宛先へ何も送らない。
- **判断**：カタログを公開の候補として保存し、公開には使わない。ツール名と説明は MCP サーバーの申告であり、権限と承認の要否を決める根拠にしないためである。
- **判断**：ツールと `arguments` の並びは比べない。上流の並びの違いだけで変更として示さないためである。

### リソースサーバーによる操作の評価

#### REQ-OAUTH2-062 登録したリソースサーバーは自身の規則の操作だけを提示トークンで評価できる

- 束縛した `Active` の登録を持つクライアントが、モデルの論理積を満たす操作を評価したとき、OAuth2 は、200 と `Cache-Control: no-store`、`decision=true`、スコープ、`delegation_mode`、`authorization_details` を返し、`ResourceAccessEvaluated` を発行する。
- 要求の本文が `subject`、`actor`、`tenant_id` を含むとき、OAuth2 は、その値を判定に使わない。
- 提示されたトークンが無効、失効、期限切れ、別のテナントのものであるか、`aud` が登録の `resource` を含まない場合、OAuth2 は、200 と `decision=false`、理由 `token_rejected` だけを返し、関係の判定を要求しない。
- 組が `access_rules` にない場合、OAuth2 は、200 と `decision=false`、理由 `operation_not_registered` を返す。
- `requires_approved_operation` を持たない規則の `authorization_detail_type` と同じ `type` で、`locations` が登録の `resource` を含み、`actions` が `relation` を含み、`identifier` が空か `resource_id` と等しい詳細がトークンにない場合、OAuth2 は、200 と `decision=false`、理由 `authorization_detail_mismatch` を返す。
- 主体か行為者をトークンから導けない場合、OAuth2 は、200 と `decision=false`、理由 `principal_unresolved` を返す。
- AccessControl が許可しない場合、OAuth2 は、200 と `decision=false`、その理由を返す。
- 不許可を返すとき、OAuth2 は、トークンのクレームを返さない。
- クライアントを認証できない場合、OAuth2 は、401 と `invalid_client` で拒否する。
- 認証したクライアントに束縛した `Active` の登録がない場合、OAuth2 は、403 と `access_denied` で拒否する。
- 組が `access_rules` にない評価を受けたとき、OAuth2 は、トークンと提示の証明を確かめ、拒否の理由を `operation_not_registered` のままにする。
- トークンが有効で提示の証明が成り立ち、主体を導けた評価を記録するとき、OAuth2 は、`ResourceAccessEvaluated` に、利用者である主体の `userId`、主体か先頭の行為者である Agent の `agentId`、行為者の Agent の `actorChain` を含める。
- 評価を記録するとき、OAuth2 は、`ResourceAccessEvaluated` に応答の `X-Request-ID` と同じ `requestId` を含める。
- トークンが無効か提示の証明が成り立たない評価を記録するとき、OAuth2 は、`ResourceAccessEvaluated` に主体と Agent を含めない。
- 規則が `condition` を持つ操作で、ほかの論理積を満たし、`deny_when` と `require_approval_when` のどちらも偽であるとき、OAuth2 は、人の承認を求めずに許可する。
- `deny_when` が真である場合、OAuth2 は、`require_approval_when` の値によらず、200 と `decision=false`、理由 `condition_denied` を返す。
- `deny_when` が偽で `require_approval_when` が真である場合、OAuth2 は、REQ-OAUTH2-065 の判定へ進む。
- 式の参照する属性がないか、属性の型が演算に合わないか、`attributes` が JSON のオブジェクトでないか、キーが重複するか、絶対値が 2 の 53 乗以上の数か有効桁が 15 桁を超える数を含むか、実行の費用が上限を超えるか、保存済みの式をコンパイルできない場合、OAuth2 は、200 と `decision=false`、理由 `condition_indeterminate` を返す。
- 規則が `condition` を持たないとき、OAuth2 は、`attributes` を読まない。
- `attributes` が 16 KiB を超える場合、OAuth2 は、400 と `invalid_request` で拒否する。
- トークンの拒否、送信者の証明の不正、明細の不一致、主体の未解決、関係の不許可で不許可を返すとき、OAuth2 は、条件を評価しない。
- 条件を評価した評価を記録するとき、OAuth2 は、`ResourceAccessEvaluated` に `conditionVersion`、`conditionOutcome`、`declaredAttributesDigest` を含め、属性の平文を含めない。
- 管理者が条件を差し替えたとき、OAuth2 は、次の評価から新しい条件を適用し、そのバージョンを記録する。
- REQ-OAUTH2-065 の操作でないものを許可したとき、OAuth2 は、応答と `ResourceAccessEvaluated` に承認の相関を含めない。
- `token`、`resource_type`、`resource_id`、`relation` のどれかがない場合、OAuth2 は、400 と `invalid_request` で拒否する。
- 規則が `limits` を持つ操作で、ほかの論理積を満たす評価を受けたとき、OAuth2 は、適用する上限ごとに固定窓の回数を数える。
- 適用するどの上限の回数も `max_requests` 以内である評価を受けたとき、OAuth2 は、上限を理由に拒否しない。
- 同じ窓の回数が `max_requests` を超えた場合、OAuth2 は、200 と `decision=false`、理由 `limit_exceeded` を返し、超えた上限と再試行の時刻を応答に含めない。
- トークンの拒否、送信者の証明の不正、規則にない操作、明細の不一致、主体の未解決、関係の不許可、条件の拒否か評価不能、承認の不足か不一致で不許可を返すとき、OAuth2 は、上限の回数を数えない。
- 規則が `limits` を持たないとき、OAuth2 は、上限の回数を読み書きしない。
- 上限の `by` の単位の値を評価から導けない場合、OAuth2 は、その上限を適用しない。
- 回数を超えて不許可を記録するとき、OAuth2 は、`ResourceAccessEvaluated` に超えた上限の `exceededLimitBy` と `exceededLimitWindowSeconds` を含める。
- 上限の回数を読み書きできないか、レートリミッターが配線されていない場合、OAuth2 は、503 と `temporarily_unavailable` を返し、許可しない。
- 管理者が `max_requests` を変えたとき、OAuth2 は、次の評価から新しい値で今の窓の回数を判定する。
- 管理者が `by` か `window_seconds` を変えたとき、OAuth2 は、その上限を新しい回数から数える。
- クライアントの認証と入力の検査を通る評価を受けたとき、OAuth2 は、テナントと認証したクライアント ID の組ごとに、`resource_access` ポリシーの固定窓の回数を数え、上限までは評価を続ける。
- 同じ窓の上限を超えた場合、OAuth2 は、評価せずに 429 と `rate_limited`、`Cache-Control: no-store`、窓の残り秒数を切り上げた同じ値の `Retry-After` と `retry_after_seconds` を返す。
- 要求元の IP、提示トークン、資源、操作が変わっても認証したクライアントが同じ場合、OAuth2 は、同じ予算を使い、許可と不許可の両方を数える。
- 制限の設定が省略されているとき、OAuth2 は、一クライアント当たり 1 秒の固定窓で 100 回を上限にし、運用者が API プロセスの `RATE_LIMIT_RESOURCE_ACCESS_MAX_REQUESTS` と `RATE_LIMIT_RESOURCE_ACCESS_WINDOW_SECONDS` で正の整数へ変更できるようにする。
- 共有カウンターを読み書きできない場合、OAuth2 は、評価せずに 429 と `rate_limited`、`Cache-Control: no-store`、30 秒の `Retry-After` と `retry_after_seconds` を返す。
- レートリミッターが配線されていない場合、OAuth2 は、503 と `temporarily_unavailable` を返し、評価しない。
- 流量制限で評価しない場合、OAuth2 は、`ResourceAccessEvaluated` を発行せず、DPoP の証明と承認の使用権を消費しない。
- トークンの状態、失効、関係のストア、提示の証明のリプレイ記録を読めない場合、OAuth2 は、503 と `temporarily_unavailable` を返し、許可しない。
- **判断**：トークンの拒否の理由を語り分けない。リソースサーバーは拒否の種類で動作を変える必要がなく、語り分けると別の資源宛てのトークンの有効性を知らせることになる。
- **判断**：応答を再利用させない。停止の保証を「次の評価から不許可」とするためであり、評価の後に確定した業務操作は取り消さない。
- **判断**：主体を応答ではなく監査イベントへ残す。不許可の試行も記録でき、リソースサーバーへ渡す情報を増やさない。提示の証明が成り立たないトークンの持ち主を記録すると、盗んだトークンの試行が本人の操作に見えるので記録しない。
- **判断**：上限の超過を 429 にしない。429 はリソースサーバー自身の過負荷を表し、超過は操作を許さないという判定なので、他の不許可と同じ形で返す。
- **判断**：超えた上限を応答で語らない。Agent が応答から上限を探れないようにし、管理者には監査で示す。

#### REQ-OAUTH2-063 送信者制約付きのトークンの評価は IdMagic が提示の証明を確かめる

- DPoP に束縛したトークンの評価で、`dpop_proof` の鍵が束縛と一致し、`htm`、`htu`、`ath`、`iat` が正しく、`htu` が登録の `resource` の配下であるとき、OAuth2 は、証明の `jti` を記録して評価を続ける。
- mTLS に束縛したトークンの評価で、`client_certificate_thumbprint` が束縛と一致するとき、OAuth2 は、評価を続ける。
- 証明か拇印がない、一致しない、または再利用された場合、OAuth2 は、200 と `decision=false`、理由 `sender_proof_invalid` を返す。
- 送信者制約のないトークンの評価で証明を受けたとき、OAuth2 は、証明を検証せず、`jti` を記録しない。
- **判断**：検証を IdMagic に置く。リソースサーバーの実装漏れが許可へ倒れないようにするためである。mTLS の接続はリソースサーバーが終端するので、拇印は認証済みのリソースサーバーの申告として受ける。

#### REQ-OAUTH2-079 評価は登録の上流の宛先への一回限りの交換の許可を発行できる

登録の交換先は、配置方法ごとに一つに決まる。

| 登録 | 交換先 |
| --- | --- |
| セルフホスト型で、上流の宛先（REQ-OAUTH2-117）を持つ | 宛先の `resource` |
| マネージド型で、認証の方式が `token_exchange` | `hosting.upstream_url` |
| それ以外 | なし |

- `token_exchange_resource` を持つ評価が REQ-OAUTH2-062 の論理積を満たし、値が登録の交換先と一致するとき、OAuth2 は、`decision=true` と、有効期間が 60 秒で一回だけ使える `token_exchange_grant` を返す。
- `token_exchange_resource` がない評価を許可したとき、OAuth2 は、`token_exchange_grant` を返さない。
- `token_exchange_resource` が登録の交換先と一致しないか、登録に交換先がないか、人の承認を求める操作の場合、OAuth2 は、ほかの論理積を満たす評価に 200 と `decision=false`、理由 `token_exchange_not_permitted` を返し、承認の使用権を記録しない。
- ほかの理由で不許可を返すとき、OAuth2 は、`token_exchange_grant` を返さない。
- 許可を保存できない場合、OAuth2 は、503 と `temporarily_unavailable` を返し、許可しない。
- `token_exchange_grant` を伴う Token Exchange を受けたとき、OAuth2 は、許可を発行した評価のクライアント、`subject_token`、宛先のすべてが要求と一致し、期限内で未使用であることを確かめる。
- 許可を確かめられないか、使用済みか、期限切れか、一致しない場合、OAuth2 は、400 と `invalid_grant` で拒否し、トークンを発行せず、`TokenExchangeRejected` を発行する。
- 別のクライアント、`subject_token`、宛先の要求を拒否するとき、OAuth2 は、許可を消費しない。
- 同じ許可の Token Exchange が並行した場合、OAuth2 は、ちょうど一方だけにトークンを発行する。
- `token_exchange_grant` を `actor_token` か外部ワークロードの `subject_token` とともに受けた場合、OAuth2 は、400 と `invalid_request` で拒否する。
- 許可を伴う交換で発行したとき、OAuth2 は、`TokenExchanged` の `senderConstraintRebound` を真にする。
- 許可を伴う Token Exchange の `resource` が、要求したクライアントに束縛した `Active` の登録の上流の宛先と一致するとき、OAuth2 は、`aud` を宛先の `resource`、スコープを宛先の `scopes` にしたトークンを発行し、リフレッシュトークンを返さない。
- 上流の宛先への交換が宛先の `scopes` の部分集合の `scope` を含むとき、OAuth2 は、そのスコープで発行する。
- 上流の宛先への交換が宛先の `scopes` を超える `scope` を含む場合、OAuth2 は、400 と `invalid_scope` で拒否する。
- 上流の宛先への交換では、OAuth2 は、`subject_token` のスコープの部分集合の検査（REQ-OAUTH2-048）を適用せず、Agent の付与（REQ-OAUTH2-060）を `subject_token` のスコープで確かめる。
- 上流の宛先への交換では、OAuth2 は、クライアントが Token Exchange のグラントと宛先のスコープを登録していなくても、それらを登録したものとして発行の条件を判定する。
- 主体が Agent の `subject_token` を許可とともに交換したとき、OAuth2 は、発行するトークンの主体を同じ Agent のままにする。
- 主体が Agent で、`act` が `Active` の登録に束縛したクライアントだけであるトークンを評価するとき、OAuth2 は、そのクライアントを行為者に数えず、主体を導く。
- `subject_token` の Agent か利用者を失効させた後の評価と交換では、OAuth2 は、許可を発行せず、発行済みの許可でも交換を拒否する。
- **判断**：許可を評価に載せる。評価は元の鍵の証明を確かめる唯一の場所であり、登録だけを根拠にすると盗んだトークンをゲートウェイへ持ち込める。
- **判断**：宛先を登録で一つだけ宣言する。ゲートウェイの上流は一つなので、ツールごとに同じ宛先を繰り返させると、入れ忘れたツールだけが上流で失敗する。ツールごとの宣言と登録のデフォルト値を併せ持つ案は、一つの上流に二つの指定方法を作るので採らない。
- **判断**：承認の操作へ許可を出さない。交換の派生は承認を引き継がないので、下流で承認の照合が成り立たない。
- **判断**：有効期間を短くする。許可は呼び出しごとに得るので、再利用する理由がなく、ゲートウェイの鍵の漏洩の影響を抑える。
- **判断**：上流の宛先への交換は、宛先のスコープを発行する。ゲートウェイのスコープと上流のスコープは別の名前空間で、元のトークンの部分集合に限ると、上流にゲートウェイのスコープ名を受け入れさせるか、ゲートウェイのトークンに上流のスコープを要求させることになる。広げる根拠は、管理者が登録した宛先と、呼び出しごとに評価が出す一回限りの許可である。Microsoft Entra ID の On-Behalf-Of も、管理者の同意をもとに下流の API のスコープを発行する。
- **判断**：評価用のクライアントのグラントとスコープを宛先から導く。管理者が宛先を登録すれば、クライアントの設定を別の画面で合わせる必要がない。許可を伴わない交換には導かないので、クライアントの権限はゲートウェイの宛先の外へ広がらない。

### 条件の評価

規則の `condition` は、[CEL](https://cel.dev/) の真偽式で操作ごとの結果を分ける。

| 変数 | 内容 | 出どころ |
| --- | --- | --- |
| `token` | 検証済みのトークンの `sub`、`client_id`、`scope`（文字列のリスト）、`aud`、`iat`、`exp`、`principal_type`、`agent_id`、`agent_chain`、`delegation_mode`。値のないクレームはキーを持たない | IdMagic が検証する |
| `now` | 評価の時刻の `timestamp` | IdMagic が決める |
| `operation` | `resource_type`、`resource_id`、`relation` | リソースサーバーの要求。論理積の他の段と同じ値である |
| `attributes` | 要求の `attributes` の JSON オブジェクト。数は `double` になる | リソースサーバーの申告 |

| `deny_when` | `require_approval_when` | 結果 |
| --- | --- | --- |
| 真 | 問わない | 拒否 |
| 評価不能 | 問わない | 評価不能 |
| 偽か省略 | 真 | 承認要求 |
| 偽か省略 | 評価不能 | 評価不能 |
| 偽か省略 | 偽か省略 | 許可 |

条件の `version` は、`deny_when`、`require_approval_when`、`approval_detail_type` の内容から導く。
同じ内容は同じバージョンになるので、監査イベントのバージョンを管理の記録と突き合わせられる。

MCP ゲートウェイは、ツールの対応の `attribute_arguments` で名指した引数だけを `attributes` として送る。
名指していない操作では、`attributes` のキーを読む式は評価不能になる。
ツール名は `operation.resource_id` で判定できる。

### 実行回数の上限

規則の `limits` は、その規則の操作を許可する回数を固定窓で抑える。
数えるのは評価で許可した数であり、業務が実行した数ではない。
評価の後に業務が実行しなかった操作も、再送も、一回に数える。

| `by` の単位 | 分ける値 | 値がない評価 |
| --- | --- | --- |
| `agent` | 主体か先頭の行為者である Agent | Agent のいない利用者のトークン |
| `user` | 利用者である主体 | 主体が Agent のトークン |
| `resource` | 要求の `resource_id` | なし |

`by` を省いた上限は、規則の操作の全体で一つの回数を持つ。
流量と総回数は窓の長さの違いであり、たとえば 1 秒の窓で 10 回と 1 日の窓で 1000 回を併せて宣言できる。

上限は宣言の順序によらず、`by` の単位の多いものから、同じなら窓の短いものから順に数え、超えた上限で止める。
超えた要求は、止めるまでに数えた上限の回数を減らす。
狭い単位と短い窓を先に数えるので、暴走した Agent が共有の回数と長い窓の回数を使い切りにくい。

ゲートウェイの `mapping.tools` は、ツールを `resource_type` と `relation` の組へ写すので、一つの組へ写したツールは規則の上限を共有する。
宣言のないツールは同じ組へ集まり、ツール名が `resource_id` に入るので、`by` の `resource` でツールごとに数えられる。
`resource_id_argument` で写した操作の `resource_id` は呼び出す側が選ぶので、`by` に `resource` を含めると値を変えて上限を避けられる。

### 承認した操作の評価

規則の `requires_approved_operation` が真の操作と、規則の `condition` が承認を求めた操作は、人が承認した一回の操作として評価する。
対象は、承認リクエストの `authorization_details` のうち、`type` が規則の `authorization_detail_type`（条件が求めた場合は `approval_detail_type`）、`locations` が登録の `resource` を含み、`actions` が `relation` を含み、`identifier` が `resource_id` と等しい明細である。
引数は明細の `fields` と比べる。
承認の使用権はリソースサーバーと `operation_key` の組が得る。
承認リクエストは、Agent が CIBA で起票してトークンへ引き換えるか、執行点の求めで評価が起票してトークンを変えずに識別子で参照する（REQ-OAUTH2-093）。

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

- 規則が `requires_approved_operation` を持つか条件が承認を求めた操作で、REQ-OAUTH2-062 の論理積を満たし、トークンの承認リクエストの明細が操作と一致し、`operation_parameters` が明細の `fields` と等しく、使用権が未使用か同じ組のものであるとき、OAuth2 は、200 と `decision=true`、`approved_operation` の `approval_request_id`、`operation_digest`、`replayed` を返し、それらを載せた `ResourceAccessEvaluated` を発行する。
- `operation_parameters` と `fields` を比べるとき、OAuth2 は、キーの順序と空白を無視し、文字列を正規化せず、どちらもないものを等しいものとして扱う。
- 明細が一致しないか、引数が等しくない場合、OAuth2 は、200 と `decision=false`、理由 `approved_operation_mismatch` を返し、使用権を記録しない。
- `operation_parameters` が JSON のオブジェクトでないか、キーが重複するか、絶対値が 2 の 53 乗以上の数か有効桁が 15 桁を超える数を含む場合、OAuth2 は、200 と `decision=false`、理由 `approved_operation_mismatch` を返す。
- 規則が `requires_approved_operation` を持つ操作で、REQ-OAUTH2-093 の参照も起票も伴わず、トークンが規則の明細を持たないか、CIBA の承認から発行されたものでないか、トークン交換で派生したものである場合、OAuth2 は、REQ-OAUTH2-062 の関係の判定の後に、200 と `decision=false`、理由 `approval_required` を返す。
- 条件が承認を求めた操作で、REQ-OAUTH2-093 の参照も起票も伴わず、トークンが CIBA の承認から発行されたものでないか、`approval_detail_type` の一致する明細を持たない場合、OAuth2 は、200 と `decision=false`、理由 `approval_required` を返す。
- 条件が承認を求めなかった操作を許可するとき、OAuth2 は、トークンが持つ承認の使用権を記録しない。
- 承認リクエストの `expires_at` を過ぎたか、承認リクエストが残っていないか、トークンの主体とクライアントが承認リクエストと異なる場合、OAuth2 は、200 と `decision=false`、理由 `approval_expired` を返す。
- 別の `operation_key` で使用権が記録済みの場合、OAuth2 は、200 と `decision=false`、理由 `approval_already_used` を返す。
- 別の `operation_key` の要求が並行した場合、OAuth2 は、ちょうど一方だけを許可する。
- トークンの拒否、送信者の証明の不正、関係の不許可で不許可を返すとき、OAuth2 は、使用権を記録しない。
- 規則の `limits` の超過で不許可を返すとき、OAuth2 は、使用権を記録しない。
- 別の `operation_key` の要求が並行して使用権を得られなかった場合、OAuth2 は、その要求が数えた上限の回数を戻さない。
- `requires_approved_operation` を持つ規則で `operation_key` がないか、`operation_key` が 256 文字を超えるか制御文字を含むか、`operation_parameters` が 64 KiB を超える場合、OAuth2 は、400 と `invalid_request` で拒否する。
- 条件が承認を求め、トークンが一致する明細の承認を持つ操作で `operation_key` がない場合、OAuth2 は、400 と `invalid_request` で拒否する。
- 使用権の記録を読み書きできない場合、OAuth2 は、503 と `temporarily_unavailable` を返し、許可しない。
- 理由 `approval_required`、`approval_expired`、`approved_operation_mismatch` で不許可を返すとき、OAuth2 は、`authorization_remediation` の `authorization_details` に、`type` が承認の明細の種類、`locations` が登録の `resource` だけ、`actions` が `relation` だけ、`identifier` が `resource_id`、`fields` が `operation_parameters` の明細を返す。
- 条件が承認を求め、規則が `authorization_detail_type` を持つ操作でその応答を返すとき、OAuth2 は、規則の種類の明細を `fields` なしで加える。
- `operation_parameters` がない操作でその応答を返すとき、OAuth2 は、明細に `fields` を含めない。
- `operation_parameters` が JSON のオブジェクトとして読めないか、理由が `approval_already_used` である場合、OAuth2 は、`authorization_remediation` を返さない。
- **判断**：使用済みの承認には明細を示さない。結果を確かめずに新しい承認で再実行させないためである。
- **判断**：明細は要求と登録の写しに限る。トークンのクレームと承認リクエストの内容を返さず、REQ-OAUTH2-062 の不許可の応答の制約と両立させる。
- **判断**：明細のないトークンを、関係の判定の後に `approval_required` とする。Agent が承認の不足と権限の不足を区別でき、権限のない呼び出し元には承認の要否を知らせない。
- **判断**：短い予約と確定を採らない。予約の期限が切れた後の再試行は、結果の不明な一回目と二重に実行され得る。同じ鍵の再送だけを許し、呼び出し側が同じ実行の重複を排除するか、MCP ゲートウェイのようにその許可を再送へ使わない。
- **判断**：条件の承認の明細の種類を規則の `authorization_detail_type` と分ける。後者は常にトークンへ求めるので、流用すると閾値以下の自動許可が成り立たない。
- **判断**：使用の期限をトークンの期限で延ばさない。人が判断した有効期間を超えて操作を実行させないためである。

#### REQ-OAUTH2-093 評価は承認を起票でき、起票した承認を参照する評価をトークンを差し替えずに一度だけ許可する

- **上位の要件**：[REQ-OAUTH2-065](#req-oauth2-065-承認が必要な操作は承認と同じ対象と引数で一度だけ許可する)
- 承認が必要な操作で、`approval_start` が `true` の評価がほかの論理積を満たし、トークンの主体が利用者で、トークンが CIBA の承認から発行されたものでなく、`approval_request_id` を伴わないとき、OAuth2 は、明細を組み立てた `Pending` の承認リクエストを有効期間 600 秒で作り、本人のメールアドレスへ承認の依頼を通知し、200 と `decision=false`、理由 `approval_pending`、`approval_request` の `id`、`status`、`expires_at`、`approval_uri` を返す。
- 承認リクエストを起票するとき、OAuth2 は、`type` が承認の明細の種類、`locations` が登録の `resource` だけ、`actions` が `relation` だけ、`identifier` が `resource_id`、`fields` が `operation_parameters` の明細を一つだけ置き、`operation_parameters` がない操作では `fields` を置かない。
- 承認リクエストを起票するとき、OAuth2 は、トークンの `sub` を判断する利用者、トークンのクライアントと Agent を起票の相手、評価した登録を起票したリソースサーバーとして記録し、スコープと `binding_message` を記録しない。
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
- トークンの拒否、送信者の証明の不正、規則にない操作、明細の不一致、主体の未解決、関係の不許可、条件の拒否か評価不能、交換の不許可で不許可を返すとき、OAuth2 は、起票せず、承認リクエストを参照しない。
- 承認が必要でない操作で `approval_start` か `approval_request_id` を受けたとき、OAuth2 は、それらを読まずに評価する。
- 起票か保留中の参照で不許可を返すとき、OAuth2 は、`ResourceAccessEvaluated` にその承認リクエストの `approvalRequestId` を含める。
- `approval_start` が `true` と `false` のどちらでもないか、`approval_request_id` が UUID でない場合、OAuth2 は、400 と `invalid_request` で拒否する。
- 承認ストアを読み書きできない場合、OAuth2 は、503 と `temporarily_unavailable` を返し、許可も起票もしない。
- **判断**：起票を評価に統合する。DPoP の証明は一回しか使えず、執行点は一つの要求で評価と起票を別々に呼べない。評価と起票の間で状態が変わることもない。
- **判断**：承認をトークンではなく承認リクエストに置く。汎用の MCP クライアントはトークンを差し替えず、承認それ自体は許可を与えず、再評価で判定する。
- **判断**：参照できる承認を、同じ登録が同じ利用者、クライアント、Agent の評価で起票したものに限る。CIBA の承認と他人の承認を、識別子を知るだけで使わせない。
- **判断**：起票を関係の判定などの後に置く。権限のない呼び出し元に本人へのメールを送らせない。
- **判断**：同じ操作の起票を重ねず、保留中の件数を限る。評価の流量制限はクライアント単位で、本人へのメールの濫用を抑えられない。
- **判断**：主体が Agent のトークンでは起票しない。承認する本人が MCP クライアントの前にいないので、承認者を解決する規則が別に要る。

## 品質

評価の応答時間は [SLO-RESOURCE-ACCESS-LATENCY](../../../requirements/quality.md#サービス目標) に従う。
処理量の局所測定は [CAP-RESOURCE-ACCESS-THROUGHPUT](../../../requirements/quality.md#リソースアクセス評価の局所測定) に従い、本番のキャパシティ受入れとは区別する。

## セキュリティ上の考慮

`attributes` はリソースサーバーの申告であり、IdMagic は業務の事実を保証しない。
申告を偽るリソースサーバーは自身の資源についての条件を回避できるので、条件はリソースサーバーの実装の誤りと Agent の行動を抑えるものであり、リソースサーバー自身を抑えない。
シークレットの値は `attributes` に入れない。

上限の回数の鍵は利用者と Agent の識別子を含み、PostgreSQL にはハッシュだけを保存する。
応答とログに鍵を出さない。
メモリのアダプターは単一プロセスの中でだけ上限を守るので、複数のプロセスで動かす構成は PostgreSQL を使う。

`fields` は承認の画面に表示し、トークンにも載る。
シークレットの値は `fields` に入れず、必要なら資源と取り決めた鍵付きハッシュを置く。
監査イベントは `operation_digest` だけを持ち、`operation_key` の平文と引数を持たない。

評価による起票は、関係の判定を通った呼び出し元に本人へのメールを送らせる。
同じ操作の重複を除き、保留中の件数を一人当たり 10 件に限るが、上限までの通知は防がない。
`approval_uri` は承認リクエストの UUID だけを含み、開いた者がアカウントポータルで本人として認証されなければ内容も判断も得られない。
承認リクエストの識別子は秘密ではなく、参照する評価は利用者、クライアント、Agent、登録の一致を IdMagic で確かめる。

この入口は、管理 API の診断の経路とは別である。
リソースサーバーは、提示されたトークンの主体についてだけ、自身が登録した種類の資源を尋ねられる。
任意の主体の権限を探索する経路はない。

`token_exchange_grant` は送信者制約の保証を弱める値で、ログと監査イベントへ出さず、PostgreSQL にはハッシュだけを保存する。

`Disabled` にした登録、登録の削除、クライアントの削除は、次の評価から効く。

ツールカタログは、評価用のクライアントの資格情報を持つ者が書ける申告である。
カタログは管理者が公開するツールを選ぶ候補にだけ使い、評価、トークンの発行、操作割当はカタログを読まない。
`title` と `description` は管理画面で文字列として表示し、HTML として解釈しない。

## 実現方式

### アーキテクチャ

OAuth2 が入口と編成を持ち、関係の判定は公開ポート `RelationChecker` を通して AccessControl へ委ねる。
失効の判定は `/introspect` と同じ検査を通す。
条件はドメインの計算で、式は評価ごとにコンパイルする。
解析には CEL の Pratt パーサーと標準マクロを使い、公開 API で AST を変換して、登録と評価で共通の CEL 環境の型検査と AST 検証器へ渡す。
両パーサーで再帰の数え方が異なるため、再帰を生み得る構文文字が 249 個以上の式と、Pratt が構文を拒否した式は、従来のパーサーへ渡して受理範囲を維持する。
構文文字は文字列とコメント内も数え、独自の字句解析を加えない。
環境とパーサーの初期化だけを共有し、式ごとの AST、プログラム、要求値と評価結果は保持しない。
最適化と評価費用の上限を維持し、解析や型検査に失敗した式を許可へ倒さない。
採用の比較と局所測定は[条件式のコンパイル費用](../../../design/performance/scaling.md#条件式のコンパイル費用)にある。
リソースサーバーとは公開の HTTP 契約だけで結ぶ。参照の実装は `examples/resource-server-pep` にある。
