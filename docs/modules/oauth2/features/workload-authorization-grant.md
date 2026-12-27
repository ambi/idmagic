# WAG によるアクセストークンの発行

## 概要

OAuth2 は、外部の基盤で動くエージェントが MCP リソースを使うために提示した Workload Authorization Grant（WAG）を、対応先の Agent を表すアクセストークンに交換する。
発行元の管理、WAG の検証と Agent への対応付けは [WorkloadIdentity](../../workloadidentity/features/workload-authorization-grant.md) が扱う。

## モデル

発行したトークンの主体は、対応先の Agent である。
トークンには `principal_type=agent`、`agent_id` と、その Agent だけを要素に持つ `agent_chain` を載せる。

`sub` と `client_id` には、発行元の登録 ID と、署名で検証した識別クレームの値から導く、安定した不透明な識別子を載せる。
条件の対応付けでは複数の個体が同じ `agent_id` を持つので、個体はこの識別子で見分ける。
この識別子は OAuth クライアントの登録や認証用の資格情報を作らず、User の識別子でもない。

`wag` クレームには、発行の根拠として、発行元の ID、対応付けの ID と発行元の設定バージョンを記録する。

## 操作

### トークンエンドポイントでの WAG の交換

#### REQ-OAUTH2-109 WAG の交換と ID-JAG の償還はそれぞれの認証条件を満たす要求だけを受け入れる

- アサーションの `typ` が `oauth-wag+jwt` で、テナントで WAG を有効にしている間、クライアント認証情報を持たない JWT Bearer 要求を受けたとき、OAuth2 は、WAG の検証へ進む。
- ID-JAG を償還する要求を受けたとき、OAuth2 は、[クライアントによる ID-JAG の償還](token.md#クライアントによる-id-jag-の償還)が定めるクライアント認証を適用する。
- WAG またはテナントの有効化を検証できなかったとき、OAuth2 は、アクセストークンを発行せず拒否する。
- WAG の要求でクライアント認証情報、DPoP の証明、`authorization_details` または `audience` を受けた場合、OAuth2 は、`invalid_request` で拒否する。

#### REQ-OAUTH2-110 WAG の交換で発行したアクセストークンは対応先の Agent を表し、一つの MCP リソースに限られる

- アサーションが検証済みで、同じテナントの有効な外部 MCP リソースを `resource` に一つ指定したとき、OAuth2 は、検証済みの外部主体の対応先の Agent（[REQ-WORKLOADIDENTITY-029](../../workloadidentity/features/workload-authorization-grant.md#req-workloadidentity-029-検証済みの外部主体は個別を条件より優先して一つの対応付けに決まる)）を主体にして発行を判定する。
- `resource` を解決するとき、OAuth2 は、クエリ、フラグメントと利用者情報を持たない HTTPS の絶対 URL を使う。
- 宛先が指定されないか、複数指定されたか、同じテナントの有効な MCP リソースでない場合、OAuth2 は、`invalid_target` で拒否する。
- 対応先の Agent が決まらない場合、OAuth2 は、`invalid_grant` で拒否する。
- スコープを決めるとき、OAuth2 は、要求したスコープを、対応先の Agent の現在の割当に絞る（[REQ-OAUTH2-124](token.md#req-oauth2-124-接続先宛てのトークンは要求したスコープを主体と行為者の現在の割当に絞って発行する)）。
- アサーションが署名済みの `scope` を持つとき、OAuth2 は、付与するスコープをその範囲にも絞る。
- 接続先に登録のないスコープを要求したか、絞った結果にスコープが残らない場合、OAuth2 は、`invalid_scope` で拒否する。
- 接続先がスコープを登録していない場合、OAuth2 は、署名済みの `scope` を持つアサーションを `invalid_scope` で拒否する。
- 接続先が DPoP の束縛を必須とするとき、OAuth2 は、WAG の要求を `invalid_target` で拒否し、アクセストークンを発行せず、WAG を消費しない。
- 発行が許可されたとき、OAuth2 は、単一の `resource` を audience とし、付与したスコープと対応先の Agent を載せた、有効期間が最長 60 秒の Bearer アクセストークンを返す。
- WAG の交換に成功したとき、OAuth2 は、`expires_in` と付与した `scope` を返し、リフレッシュトークンを発行しない。
- 発行が許可されたとき、OAuth2 は、トークンに発行元の ID、対応付けの ID と発行元の設定バージョンを記録する。
- **判断**：応答で、対応先がないことと対応先が重なることを区別しない。発行元の署名を持つ提示者に、テナントの対応付けの構成を知らせないためである。理由は監査に残す。

#### REQ-OAUTH2-146 WAG の交換は、対応先の Agent の状態、所有者、区分とガードレールを、ほかのグラントと同じに適用する

- 対応先の Agent が `Active` でないか、所有者が REQ-OAUTH2-046 の条件を満たさない場合、OAuth2 は、`invalid_grant` で拒否し、アクセストークンを発行せず、WAG を消費しない。
- 対応先の Agent の状態か所有者を読めない場合、OAuth2 は、アクセストークンを発行しない。
- 対応先の Agent の区分が人の承認を要する場合、OAuth2 は、`unauthorized_client` で拒否し、アクセストークンを発行しない。
- 発行を評価するとき、OAuth2 は、対応先の Agent のガードレールを [REQ-OAUTH2-073](guardrail.md#req-oauth2-073-agent-が関わるトークンの発行はグラントによらず関わるすべての-agent-のポリシーで評価される) に従って評価し、`AgentGuardrailEvaluated` を残す。
- ガードレールが拒否する場合、OAuth2 は、`access_denied` で拒否し、アクセストークンを発行せず、WAG を消費しない。
- ガードレールが承認を求める場合、OAuth2 は、`unauthorized_client` で拒否し、アクセストークンを発行せず、WAG を消費しない。
- 接続先かガードレールの有効期間の上限が 60 秒より短いとき、OAuth2 は、最も短い期限をトークンの `exp` と応答の `expires_in` に使う。
- **判断**：承認を求める Agent は発行を保留せずに拒否する。WAG の要求には、承認の結果を受け取る登録済みのクライアントがない。

#### REQ-OAUTH2-111 WAG の交換は一度だけ確定し無効化した登録からの発行を拒否する

- 発行を確定するとき、OAuth2 は、登録が現在も有効で評価時の設定バージョンと一致することを確認し、テナントと発行元で区切った `jti` の未使用を、失効時刻まで一度だけ記録する。
- 登録が無効化されたか、設定バージョンが変わったか、同じ `jti` をすでに受理した場合、OAuth2 は、アクセストークンを返さず拒否する。
- アサーションの検証、発行の判定または署名処理が失敗した場合、OAuth2 は、`jti` の再生記録を作らない。

#### REQ-OAUTH2-112 WAG の交換の監査は、対応先の Agent と検証済みの外部主体と発行の判定を辿れる

- WAG の交換を許可または拒否したとき、OAuth2 は、テナント、特定済みの登録、対応付け、対応先の Agent、検証済みの外部主体、要求の宛先とスコープ、結果と拒否理由を `WorkloadAuthorizationGrantExchanged` で監査へ渡す。
- 対応先の Agent が決まらずに拒否したとき、OAuth2 は、検証済みの登録と外部主体を監査に残す。
- WAG の交換を許可したとき、OAuth2 は、対応先の Agent を載せた `AccessTokenIssued` も発行する。
- アサーションの署名検証が成立しなかった場合、OAuth2 は、申告された主体を監査上の主体として扱わず、アサーションの原文を記録しない。

### 認可サーバーメタデータの公開

#### REQ-OAUTH2-113 WAG が有効なテナントのメタデータは WAG grant profile を示す

- WAG を有効にしたテナントの認可サーバーメタデータを返すとき、OAuth2 は、`authorization_grant_profiles_supported` に `urn:ietf:params:oauth:grant-profile:wag`、`grant_types_supported` に `urn:ietf:params:oauth:grant-type:jwt-bearer` を含める。

### WAG から発行したトークンのイントロスペクション

#### REQ-OAUTH2-114 有効な WAG アクセストークンのイントロスペクションは対応先の Agent を示す

- WAG から発行した有効なアクセストークンをイントロスペクションしたとき、OAuth2 は、`principal_type=agent`、対応先の `agent_id` と、外部主体を表す不透明な `sub` を返す。
- トークンの宛先に登録したクライアント以外が WAG から発行したアクセストークンをイントロスペクションした場合、OAuth2 は、`active: false` を返す。
- テナントの WAG の受け入れが無効か、トークンに記録した発行元が無効か、設定バージョンが変わった場合、OAuth2 は、そのトークンを失効したものとして扱い、`active: false` を返す。
- 対応先の Agent か所有者が止まった場合、OAuth2 は、ほかの Agent のトークンと同じ規則（[REQ-OAUTH2-012](token.md#req-oauth2-012-停止した-agent-が発行に関わったトークンはイントロスペクションで-activefalse-になる)）で `active: false` を返す。
- 発行の根拠のクレームの形が正しくない場合、OAuth2 は、`active: false` を返す。
- 発行元か Agent の状態を読めない場合、OAuth2 は、トークンを有効とせず、ほかの失効の状態の読み取りの失敗と同じ失敗を返す。
- WAG から発行したトークンの失効を判定するとき、OAuth2 は、`sub` を User の識別子として扱わない。
- **判断**：発行元の設定バージョンが変わると、名前だけの変更でも発行済みのトークンを無効にする。トークンは最長 60 秒であり、新しい WAG で取り直せるので、変更内容ごとに影響を判定しない。対応付けの変更も設定バージョンを進めるので、同じ比較で反映される。

## セキュリティ上の考慮

MCP リソースサーバーは、IdMagic の署名、有効期限、自身に一致する audience と、操作に必要なスコープを検証する。
Agent か所有者を止めるか、対応付けか発行元の信頼を無効化すると、新たな発行が止まる。
イントロスペクションは、その停止と設定の変更を次の照会から反映する。
Gateway は手元で検証するトークンの有効期間（最長 60 秒）まで既発行トークンを受け付ける。
自己完結型のアクセストークンを直接検証するサーバーでは、発行済みのトークンは有効期限まで有効である。

トークンは Agent を表すが、発行の根拠が WAG であることを `wag` クレームで区別し、トークン交換と承認の起票には使わせない（[REQ-OAUTH2-115](resource-access.md#req-oauth2-115-wag-から発行したトークンは承認の起票とトークン交換に使えない)）。
