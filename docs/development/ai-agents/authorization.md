# 操作の認可と人の承認

この文書は、MCP 接続先の利用割当、実行条件、回数制限、発行ガードレール、権限の影響表示、人の承認の設定と確認を説明する。
[ID と認証](identity.md)で Agent を、[接続](connections.md#配置の選択)で接続先を準備し、利用者の権限を使う場合は[本人の委任](delegation.md)も先に行う。
[ガイドの入口](README.md)に使い方の一覧がある。

## 判定の流れ

トークンを持つだけで業務操作が許されるわけではない。
Gateway または業務 API は、操作の直前に IdMagic の `/resource-access/evaluate` へ照会する。
評価用クライアントで認証し、実行者のトークンをフォームの `token` に入れる。
Agent 自身のクライアントで、他のリソースサーバーの判定を代行しない。

| 段階 | 検査するもの |
| --- | --- |
| 発行 | クライアント認証、Agent と所有者の状態、グラント、対象、スコープ、本人の委任、ガードレール |
| 操作の直前 | 評価元と接続先の対応、登録した操作、トークンの有効性と対象、送信者の証明、スコープ、主体と操作者のアクセス権 |
| 追加の制約 | Gateway の規則による引数の条件、承認要求、実行回数の上限 |
| 業務の実行 | 許可された要求だけを上流へ渡す。業務の成功と重複排除は実行側が管理する |

判定はすべてを満たす必要がある。
人が承認しても、操作割当の不足や条件による拒否を上書きしない。
HTTP 200 の応答にも `decision=false` があるため、呼び出す側は `decision=true` を確認してから処理する。

## MCP の接続先への段階の割り当て

画面から試す完成例は[社内文書アシスタントのデモ](demo.md)である。
自分の MCP サーバーでも次の順に設定する。

1. MCP リソースサーバーを登録する。
2. Gateway の規則にツールと変更度（`impact`）を書く。セルフホスト型では Gateway の設定の `rules.tools`、マネージド型では接続先の編集画面の「Gateway の規則」に書く。公開された MCP サーバーから取得すると、注釈から提案した変更度を候補にできる。
3. 接続先の画面で、利用者、Group、Agent に段階を割り当てる。

段階は累積であり、変更度がそのツールを含む段階と、呼び出しに要る段階のスコープを決める。
トークンは、割り当てた段階の段階のスコープを持つ。
変更度のないツールは「すべて」にだけ含まれる。

| 段階 | 段階のスコープ | 含むツールの変更度 |
| --- | --- | --- |
| 読み取りだけ | `mcp.read` | 変更なし（`none`） |
| 取り消せる変更まで | `mcp.read mcp.write` | 変更なし、取り消せる変更（`reversible`） |
| すべて | `mcp.read mcp.write mcp.destructive` | すべて。取り消せない変更（`irreversible`）と変更度のないツールも含む |

本人の代理で動く Agent には、本人（直接か Group 経由）と Agent の両方の割り当てが要る。
接続先に許可した AI アプリ（Claude Code など）から利用者がつなぐ場合は、本人の割り当てだけでよい。
次の組み合わせを同じトークンで試す。

| ツール | 割り当て | 期待結果 |
| --- | --- | --- |
| `read_document`（変更なし） | 読み取りだけ | 実行される |
| `delete_document`（取り消せない変更） | 読み取りだけ | トークンが `mcp.destructive` を持たないので、Gateway が `insufficient_scope` で拒否する |
| `delete_document` | すべてに広げてトークンを取り直した後 | Gateway の規則も許可した場合に実行される |
| `read_document` | 割り当てを取り消した後 | 既発行トークンでも次の呼び出しから拒否される |

規則と割り当ては別の設定である。
規則に書いただけでは割り当ては行われず、割り当てても規則にないツールは実行されない。
段階を広げると次に発行するトークンから効き、狭めるか取り消すと既発行トークンでも次の呼び出しから効く。
割り当ては対象（文書など）を区別しない。
`tools/list` にはトークンの段階のスコープと割当の両方が覆うツールだけが残る。引数、承認、実行回数は呼び出し時に確かめる。

## 条件と実行回数

条件、承認と回数の上限はツール名ごとに設定する。マネージド型では接続先の編集画面の「Gateway の規則」で、ツールの「条件、承認と上限」を開いて保存する。API で設定する場合は `hosting.gateway_rules.tools` にツール名と規則を送る。

セルフホスト型では、次のように Gateway の YAML に `rules.tools` を書き、設定を読み込ませる。

```yaml
rules:
  tools:
    send_payment:
      deny_when: 'arguments.amount > 100000.0'
      require_approval_when: 'arguments.amount > 10000.0'
      limits:
        - {by: [agent], max_requests: 10, window_seconds: 60}
        - {max_requests: 1000, window_seconds: 86400}
    delete_document:
      require_approval: true
```

CEL の式はツール名 `tool`、呼び出しの引数 `arguments`、評価時刻 `now` を読み、真偽値を返す。金額の比較値には `.0` を付ける。Gateway は拒否の式を先に評価し、拒否が真でなければ承認の条件を評価する。常に承認を求めるツールには `require_approval: true` を指定する。

| 送金の引数 | 期待結果 |
| --- | --- |
| `amount=5000` | 割当や上限などを満たせば承認なしで許可 |
| `amount=20000` | 承認が必要 |
| `amount=200000` | 拒否 |
| `amount` がない、または数値でない | 評価不能として拒否 |

上の送金の規則は Agent ごとに 1 分 10 回、ツール全体で 1 日 1000 回まで許可する。上限は `agent`、`user` またはその組み合わせで回数を分けられる。単位を省くとツール全体で数え、指定した単位の主体がトークンから分からない場合はその上限を適用しない。

回数は Gateway が数え、Gateway の配置ごとに持つ。マネージド型は IdMagic の DB で接続先ごとに数え、セルフホスト型は各ゲートウェイのメモリーで台ごとに数える。マネージド型とセルフホスト型の間でも、セルフホスト型の複数台の間でも回数は共有しないので、複数台で動かすときは全体の回数を台数で割って設定する（[MCP ゲートウェイの導入と運用](../../runbooks/mcp-gateway.md)）。許可した時点で回数を使うため、上流への転送に失敗しても回数は戻らない。上限を超えた呼び出しも回数に含む。`max_requests` を変更すると次の呼び出しから新しい上限を使い、単位や窓の長さの変更では新しい回数を数える。

セルフホスト型では、人の承認を使った呼び出しが上限を超えると、承認は消費されたまま呼び出しは実行されない。マネージド型では承認を消費する前に数えるので、承認は残る。

マネージド型の規則のバージョンは接続先の画面で確認できる。許可された割当に規則を適用した評価の記録では、`gatewayRuleVersion` と `gatewayRuleOutcome` で使われた規則とその結果を確認できる。

## 発行ガードレール

発行ガードレールは、Agent が取得できるトークンを制限する。
実行回数の制限や、既発行トークンの停止には使わない。
テナントのデフォルトと Agent 個別の二層をそれぞれ検査し、個別設定でデフォルトの拒否を緩めることはできない。

1. Agent の詳細からガードレールの編集を開く。
2. 許可するリソースと組み込みの認可詳細の型、発行回数、期限、委任の深さ、トークン有効期間など必要な上限を設定する。
3. 超過時に拒否する項目と、所有者の承認を求める項目を選んで保存する。
4. 範囲内と範囲外の発行を試し、応答の有効期間と `AgentGuardrailEvaluated` を確認する。

API ではまず `GET /api/admin/v1/agents/{agent_id}/guardrail-policy` で二層を読み、同じパスへ PUT する。
たとえば初めて個別ポリシーを作る要求は次の形になる。
更新時には `expected_version` に読み取った `agent.version` を使う。

```json
{
  "expected_version": "",
  "allowed_resources": ["https://mcp.example.com/"],
  "issuance_rate": {"max_issuances": 10, "window_seconds": 60},
  "max_token_ttl_seconds": 300,
  "max_delegation_depth": 1
}
```

テナントのデフォルトは `/api/admin/v1/agent-guardrail-default` で管理する。
デフォルト用の設定画面はないため、この API を使う。
未設定の項目は制限せず、許可リストの空配列は何も許さない。
`max_token_ttl_seconds` は有効期間を短縮し、ほかの上限は拒否または承認を求める。
`on_violation` の省略時は拒否であり、委任の深さの超過は承認で上書きできない。
バージョン競合の 409 では再取得してから変更を適用する。

超過を `require_approval` にした項目を超えられるのは、Agent の現在の有効な所有者が承認した CIBA 発行だけである。
別の利用者の承認や、`deny` にした項目の超過は許されない。
停止したいときはポリシーを書き換えるだけで済ませず、[Agent の無効化](operations.md)を行う。

## 権限の影響の説明

同意、Agent への本人の付与、承認の画面には、権限が何を変更し、個人情報を扱うかを判断前に表示する。
管理者は MCP リソースサーバーのスコープに `scope_hints` を登録する。
段階のスコープ（`mcp.read` など）は、段階が覆う変更度を示し、個人情報の扱いは不明として示す。
影響の値は次の形である。

```json
{
  "changes": "irreversible",
  "personal_data": true
}
```

| 値 | 表示の意味 |
| --- | --- |
| `changes=none` | 変更なし |
| `changes=reversible` | 取り消せる変更 |
| `changes=irreversible` | 元に戻せない変更 |
| `personal_data=true` / `false` | 個人情報を扱う / 扱わないという登録者の申告 |
| 未登録、未知の値、取得不能 | 影響と個人情報の扱いが不明。元に戻せない変更と同じ注意を促す |

`personal_data` は省略して「扱わない」と推定させず、登録時に明示する。
同名スコープが複数の有効な接続先にある場合、対象指定がなければ最も強い変更の影響と個人情報の論理和を表示する。
一つでも未登録なら不明として扱い、認可要求に `resource` があればその登録に絞る。
操作承認は、Gateway が申告したツールの変更度を「Gateway の申告」として示し、個人情報の扱いは不明とする。
申告のない操作承認は、種類が未登録の明細として扱う。

表示は登録者の申告であり、IdMagic が業務の事実を保証するものではない。
影響の値だけでは許可、拒否、認証水準、発行する権限は変わらないため、禁止と承認条件は前の節で設定する。
登録と変更は `PermissionImpactChanged`、判断前の画面は `permission-impact.spec.ts` で確認できる。

## 発行前の人の承認

CIBA は、ブラウザーを操作していない Agent などが本人に承認を求め、承認後にトークンを取得するフローである。
「監督下」Agent は通常の発行を拒否し、この承認を経た発行に限定する。
自律 Agent も必要な場面で CIBA を使える。

1. 認証用クライアントで CIBA のグラントと `openid` を含む必要なスコープを有効にする。Agent の登録画面では「人の承認を依頼できるようにする」を選ぶ。
2. `<issuer>/bc-authorize` にクライアント認証を付け、`login_hint` または `id_token_hint` のどちらか一つ、`openid` を含む `scope`、本人が依頼を識別できる `binding_message` をフォームで送る。明細が必要なら `authorization_details` の JSON 文字列も送る。
3. 応答の `auth_req_id`、`expires_in`、`interval` を保持する。
4. 本人がアカウント画面の承認依頼を開き、必要なステップアップ認証の後に承認または拒否する。
5. クライアントは `interval` を守り、トークンエンドポイントへ `grant_type=urn:openid:params:grant-type:ciba` と `auth_req_id` を送り、クライアント認証してポーリングする。

`authorization_pending` は待機を続け、`slow_down` では間隔を延ばす。
拒否や期限切れでは処理を終え、成功後は同じ `auth_req_id` を再利用しない。
監督下 Agent に発行するトークンには refresh token がなく、Token Exchange で承認を引き継ぐこともできない。

汎用 CIBA クライアントの対話例は、`mise run dev-memory` を起動した別の端末で `mise run demo-ciba` を実行できる。
これはローカルの共有シークレットを持つデモ用クライアントであり、Agent に紐付ける公開鍵認証の例とは異なる。
トークン発行の確認だけで業務操作一回の実行を検証したことにはならない。
Agent が CIBA で操作の明細を承認してもらい、ゲートウェイ越しに一回だけ実行する例は、[デモの一回の操作の承認](demo.md#5-一回の操作の承認)で画面から試せる。
承認対象のリソース向けに発行する場合は、`authorization_details.locations` に登録済みの対象を含める。
契約の詳細は [CIBA と承認](../../modules/oauth2/features/approval.md)を参照する。

## 一回の操作の承認

削除や送金のように、人が確認したツールと引数の組を一回だけ実行したい場合に使う。Gateway の規則に `require_approval: true` または `require_approval_when` を設定する。

承認に使う明細の種類は `idmagic_approved_operation` である。`locations` は接続先の URL、`actions` は `["invoke"]`、`identifier` はツール名、`fields` は実行する引数に対応する。クライアントは Gateway が応答に載せた明細を承認の要求に使う。

### 利用者のトークンから起票する手順

1. Gateway が、実行する操作に新しい `operation_key` を作り、`operation_parameters` に引数の JSON 文字列を入れて評価する。
2. 利用者を主体とするトークンで `approval_start=true` を添えると、承認が必要な場合に `decision=false`、`reason=approval_pending` と `approval_request` が返る。
3. クライアントは応答の `approval_uri` を本人へ示し、本人はログインとステップアップ認証を経て、対象と引数を確認して承認する。
4. 元のトークン、同じツールと引数、新しい `operation_key` に `approval_request_id` を添えて再評価する。
5. `decision=true` の場合だけ一回実行し、返された承認 ID と `operation_digest` を実行記録に結び付ける。

この経路ではトークンを取り直す必要はない。
承認依頼は 600 秒で期限切れになり、同じ利用者、クライアント、Agent、接続先の要求でだけ利用できる。
主体が利用者ではない M2M トークンからは承認者を自動選択せず、`approval_required` のままになる。

セルフホスト型 Gateway の `proxy` モードでは、URL の elicitation に対応した MCP クライアントからこの流れを利用できる。
クライアントは `elicitation.url` の能力を宣言し、返された `input_required` の URL で本人に判断してもらい、同じ引数と `requestState`、`inputResponses.idmagic_approval.action=accept` を返して再開する。
Gateway は状態と引数を検証してから再評価し、Gateway 用の状態を上流へ渡さない。
この能力を宣言しないクライアントや Envoy の `ext_authz` では、この起票を自動で行わず、403 の認可修復情報を使う経路になる。

### CIBA の明細を使う手順

Agent から本人を指定して依頼する場合は、評価応答の `authorization_remediation.authorization_details` を使い、同じ操作の明細を CIBA で本人に承認してもらう。
承認後に取得したトークンを、その操作の評価に提示する。
引数を変えると `approved_operation_mismatch`、別の実行への再利用は `approval_already_used` で拒否される。
単なるスコープへの同意や、明細の一致しない CIBA トークンでは、この操作は許されない。
承認を経たトークンは承認した本人を主体にし、Agent を行為者にする。
人の承認は操作割当の不足を上書きしないので、本人にもその操作の割当が要る。
主体が Agent のトークンでは Gateway が起票しないため、自律 Agent はこの手順を使う。
MCP Gateway は明細を JSON-RPC のエラーの `data.authorization_remediation` にも載せるので、HTTP のヘッダーを読めないクライアントもこの値を使える。

MCP Gateway は許可された要求の転送を最大一回に限定し、タイムアウト時に自動再送しない。
IdMagic の許可の消費だけでは、業務の成功やちょうど一回の完了は保証されない。

## 自動の確認

| 対象 | コマンド |
| --- | --- |
| 同じスコープの操作を個別に割り当てる | `mise run test-ui-e2e-file -- tests/e2e/agent-demo-operations.spec.ts` |
| 同意、委任、承認の前に影響を表示する | `mise run test-ui-e2e-file -- tests/e2e/permission-impact.spec.ts` |
| 発行ガードレール | `mise run test-go-one -- ./backend/shared/http/server_http TestAgentGuardrailLimitsIssuanceThroughToken` |
| 利用者の操作から承認を起票し、実行する | `mise run test-go-one -- ./backend/shared/http/server_http TestMcpGatewayLeadsAGenericClientThroughHumanApproval` |
| 承認による転送を一回に限る | `mise run test-go-one -- ./backend/shared/http/server_http TestMcpGatewayForwardsAnApprovalAtMostOnce` |
| 自律 Agent が CIBA の明細で承認を得て、ゲートウェイ越しに一回だけ削除する | `mise run test-ui-e2e-file -- tests/e2e/agent-demo-preconfigured.spec.ts` |

これらの統合テストはテスト用の鍵、通知先、MCP サーバーを使う。
実際の業務の完了を確認する際は、上流の更新結果と重複排除の記録まで照合する。
契約の詳細は[リソースアクセス](../../modules/oauth2/features/resource-access.md)、[ガードレール](../../modules/oauth2/features/guardrail.md)、[同意と影響表示](../../modules/oauth2/features/consent.md)を参照する。
