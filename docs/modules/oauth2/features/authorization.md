# 認可

## 概要

この文書は、認可エンドポイントでの認可の判断と、認可コードと PAR の仕様である。

| 項目 | 内容 |
| --- | --- |
| 責務 | 認可コードフロー、PKCE、Pushed Authorization Requests、認可コードの単回の交換、`nonce` の伝播 |
| 行為者 | 登録済みのクライアント、ResourceOwner |
| 扱わないもの | 同意の判定は[同意](consent.md)が、トークンの発行は[トークン](token.md)が、利用者の認証は `Authentication` が扱う |

## モデル

`AuthorizationRequest`、`AuthorizationCodeRecord`、`PARRecord` のライフサイクルは、条件分岐ではなく宣言的な遷移表で表す。

PKCE は public、クライアント認証が `none`、または FAPI 2.0 のクライアントで必須とし、そのほかの confidential クライアントでは `require_pkce` で定め、デフォルトは任意とする。
PKCE を使う場合、`code_challenge_method` は `S256` だけを許す。

認可コードは、PKCE の有無によらず一度だけ使える短命な値（60 秒以下）とする。
`request_uri` は一度だけ使え、TTL は 600 秒以下とする。

- **判断**：PKCE を一律に強制しない理由は、[PKCE の必須化を公開クライアントと FAPI のクライアントに限る](../decisions.md#pkce-の必須化を公開クライアントと-fapi-のクライアントに限る)。
- **判断**：Pushed Authorization Requests は FAPI 2.0 のクライアントで必須、そのほかでは任意とし、最も強い保証の要るクライアントの `/authorize` で、URL の改ざんと未認証の要求の偽造を防ぐ。
- **判断**：遷移表で表す理由は、[認可とデバイスのライフサイクルを宣言的な遷移表で表す](../decisions.md#認可とデバイスのライフサイクルを宣言的な遷移表で表す)。

## 状態遷移

### AuthorizationCodeFlow

`/authorize` から `/token` に至る認可リクエストのライフサイクル。ログインの完了は、`Received` の要求を一つの処理の中で `AuthenticationPending`、`Authenticated`、`CodeIssued` へ進める。

<!-- spec:state-machine idmagic/oauth2/testdata/AuthorizationCodeFlow.statemachine.json -->

| State | Kind | Meaning |
| --- | --- | --- |
| Received | initial | `/authorize` が要求を受け取った。まだ検証していない |
| AuthenticationPending | — | 要求は妥当で、主体を決めるログインを待っている |
| Rejected | terminal | 検証、認証、同意のいずれかで拒否した |
| Authenticated | — | 主体が決まった。同意の要否をこれから判定する |
| Expired | terminal | 有効期間内に次の段へ進まなかった |
| ConsentPending | — | 要求スコープが既存の同意で覆えず、同意画面のレスポンスを待っている |
| CodeIssued | — | 認可コードを発行し、`/token` での引き換えを待っている |
| Consented | — | 要求スコープを覆う同意が揃った |
| Exchanged | terminal | 認可コードを引き換えた |

| From | Event | Guard | To | Effects |
| --- | --- | --- | --- | --- |
| Received | Validate | — | AuthenticationPending |  |
| Received | Reject | — | Rejected |  |
| Received | Expire | — | Expired |  |
| AuthenticationPending | AuthenticateUser | — | Authenticated |  |
| AuthenticationPending | Reject | — | Rejected |  |
| AuthenticationPending | Expire | — | Expired |  |
| Authenticated | RequestConsent | — | ConsentPending |  |
| Authenticated | IssueCode | — | CodeIssued |  |
| ConsentPending | GrantConsent | — | Consented |  |
| ConsentPending | Reject | — | Rejected |  |
| ConsentPending | Expire | — | Expired |  |
| Consented | IssueCode | — | CodeIssued |  |
| CodeIssued | RedeemCode | — | Exchanged |  |
| CodeIssued | Expire | — | Expired |  |

| State | 認証の開始 | 利用者の認証 | 同意の要求 | 同意の付与 | 認可コードの発行 | 認可コードの交換 | 認可の拒否 | 有効期間の経過 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| Received | → AuthenticationPending | 拒否：400 invalid_request | 拒否：400 invalid_request | 拒否：400 invalid_request | 拒否：400 invalid_request | 拒否：400 invalid_grant | → Rejected | → Expired |
| AuthenticationPending | 拒否：400 invalid_request | → Authenticated | 拒否：400 invalid_request | 拒否：400 invalid_request | 拒否：400 invalid_request | 拒否：400 invalid_grant | → Rejected | → Expired |
| Authenticated | 拒否：400 invalid_request | 拒否：400 invalid_request | → ConsentPending | 拒否：400 invalid_request | → CodeIssued | 拒否：400 invalid_grant | 拒否：400 invalid_request | 何もしない |
| ConsentPending | 拒否：400 invalid_request | 拒否：400 invalid_request | 拒否：400 invalid_request | → Consented | 拒否：400 invalid_request | 拒否：400 invalid_grant | → Rejected | → Expired |
| Consented | 拒否：400 invalid_request | 拒否：400 invalid_request | 拒否：400 invalid_request | 拒否：400 invalid_request | → CodeIssued | 拒否：400 invalid_grant | 拒否：400 invalid_request | 何もしない |
| CodeIssued | 拒否：400 invalid_request | 拒否：400 invalid_request | 拒否：400 invalid_request | 拒否：400 invalid_request | 拒否：400 invalid_request | → Exchanged | 拒否：400 invalid_request | → Expired |
| Rejected | 拒否：400 invalid_request | 拒否：400 invalid_request | 拒否：400 invalid_request | 拒否：400 invalid_request | 拒否：400 invalid_request | 拒否：400 invalid_grant | 何もしない | 何もしない |
| Expired | 拒否：400 invalid_request | 拒否：400 invalid_request | 拒否：400 invalid_request | 拒否：400 invalid_request | 拒否：400 invalid_request | 拒否：400 invalid_grant | 何もしない | 何もしない |
| Exchanged | 拒否：400 invalid_request | 拒否：400 invalid_request | 拒否：400 invalid_request | 拒否：400 invalid_request | 拒否：400 invalid_request | 拒否：400 invalid_grant | 何もしない | 何もしない |

<!-- /spec:state-machine -->

### AuthorizationCodeRecordLifecycle

発行された AuthorizationCode 本体のライフサイクル。AuthorizationCodeFlow（AuthorizationRequest 側）の Exchanged に対応するのが Redeemed。期限を過ぎて一度も提示されなかったコードは `Issued` のまま残り、提示された時点で `Expired` になる。

<!-- spec:state-machine idmagic/oauth2/testdata/AuthorizationCodeRecordLifecycle.statemachine.json -->

| State | Kind | Meaning |
| --- | --- | --- |
| Issued | initial | 発行済み。1 回だけ引き換えられる |
| Redeemed | terminal | 引き換え済み。再提示は再利用として拒否する |
| Expired | terminal | 有効期間 (60 秒以下) を過ぎた |

| From | Event | Guard | To | Effects |
| --- | --- | --- | --- | --- |
| Issued | RedeemCode | now() < expires_at | Redeemed |  |
| Issued | Expire | — | Expired |  |

| State | 認可コードの交換 |
| --- | --- |
| Issued | → Redeemed（期限内）<br>→ Expired（期限切れ。400 invalid_grant を返す） |
| Redeemed | 拒否：400 invalid_grant |
| Expired | 拒否：400 invalid_grant |

<!-- /spec:state-machine -->

### PARRecordLifecycle

PAR で発行した `request_uri` のライフサイクル。`/authorize` から一度だけ参照できる（RFC 9126）。`Expired` は保存した状態ではなく、`expires_at` を過ぎたことの判定である。

<!-- spec:state-machine idmagic/oauth2/testdata/PARRecordLifecycle.statemachine.json -->

| State | Kind | Meaning |
| --- | --- | --- |
| Stored | initial | `request_uri` を発行した。`/authorize` から 1 回だけ参照できる |
| Used | terminal | `/authorize` が参照した |
| Expired | terminal | 有効期間 (600 秒以下) を過ぎた |

| From | Event | Guard | To | Effects |
| --- | --- | --- | --- | --- |
| Stored | Use | now() < expires_at | Used |  |
| Stored | Expire | — | Expired |  |

| State | request_uri による認可の要求 | 有効期間の経過 |
| --- | --- | --- |
| Stored | → Used | → Expired |
| Used | 拒否：400 invalid_request_uri | 何もしない |
| Expired | 拒否：400 invalid_request_uri | 何もしない |

<!-- /spec:state-machine -->

## 操作

### クライアントと利用者による認可コードフロー

#### REQ-OAUTH2-005 認可コードフローでアクセストークンと ID トークンを取得できる

- クライアントが `response_type=code`、登録済みの `redirect_uri`、クライアントに登録したスコープと、クライアントの PKCE の要件を満たして `/authorize` を要求したとき、OAuth2 は、10 分の有効期間の `Received` の認可リクエストを保存し、ログインか同意へ進ませる。
- public、クライアント認証が `none`、FAPI 2.0、または `require_pkce=true` のクライアントが認可を要求したとき、OAuth2 は、`S256` の `code_challenge` を必須の入力として検証する。
- CIMD から解決した confidential クライアントが認可を要求したとき、OAuth2 は、文書の `require_pkce` の申告によらず S256 の PKCE を必須の入力として検証する。
- そのほかの confidential クライアントが `code_challenge` と `code_challenge_method` を両方省いたとき、OAuth2 は、PKCE なしの認可リクエストとして保存する。
- `resource` も `scope` もない認可の要求を受けたとき、OAuth2 は、`openid` を要求したものとして扱う。
- 登録した `redirect_uri` が一件のクライアントが `openid` を含まない要求で `redirect_uri` を省いたとき、OAuth2 は、登録値を `redirect_uri` として認可リクエストを保存する。
- 認証済みの利用者が Application の割り当てと実効のサインインポリシーを満たし、要求したスコープを同意が覆うとき、OAuth2 は、60 秒以下の有効期間の認可コードを発行し、`state` と発行者の識別子とともに `redirect_uri` へ返し、`AuthorizationCodeIssued` を発行する。
- `/authorize` への要求を画面での操作なしに終えるとき、OAuth2 は、同じブラウザーが別のタブで進めている認可のトランザクションの Cookie を変えない。
- 認可のトランザクションの参照またはフェデレーション後の再開で、保存したクライアントが存在しない場合、OAuth2 は、400 と `invalid_transaction` で拒否する。
- クライアントが期限内の認可コードを、同じクライアント、同じ `redirect_uri` と、PKCE を使ったコードでは一致する `code_verifier`、使わなかったコードでは `code_verifier` を省いて交換したとき、OAuth2 は、コードを `Redeemed` にし、アクセストークンと、`openid` のスコープには ID トークンを返し、`refresh_token` のグラントを許可したクライアントの `offline_access` のスコープにはリフレッシュトークンを返し、`AuthorizationCodeRedeemed`、`AccessTokenIssued` を発行する。
- `redirect_uri` を省いた認可リクエストのコードを、クライアントが `redirect_uri` を省いて交換したとき、OAuth2 は、登録値と同じ `redirect_uri` で交換したものとして扱う。
- `acr_values` が MFA の水準だけを受け入れる要求を受けたとき、OAuth2 は、既存のセッションでもログインの後でも、実効のサインインポリシーによらず、認証が MFA の水準を満たすまで認可コードを発行しない。
- `acr_values` が MFA の水準を求め、既存のセッションが MFA の水準を満たさないとき、OAuth2 は、ログインからやり直させずに、TOTP、WebAuthn、未使用の復旧コードのうち利用者が登録したいずれかの第二要素の画面へ進ませる。
- `acr_values` が MFA の水準を求め、利用者が第二要素を一つも登録していない場合、OAuth2 は、認可コードを発行せずに、`state` と発行者の識別子を含む `unmet_authentication_requirements` を登録済みの `redirect_uri` へ返す。
- `prompt=none` でセッションがない場合、OAuth2 は、画面もログインへのリダイレクトも出さずに、`state` と発行者の識別子を含む `login_required` を登録済みの `redirect_uri` へ返す。
- `prompt` が `login` を含む要求を既存のセッションで受けたとき、OAuth2 は、ほかのトークンと組み合わせていても、ログインからやり直させる。
- `max_age` を過ぎた `auth_time` のセッションで認可の要求を受けたとき、OAuth2 は、ログインからやり直させ、`prompt=none` の要求には認可コードを発行せずに `login_required` を `redirect_uri` へ返す。
- 未登録の `redirect_uri` か `client_id` のない要求を受けた場合、OAuth2 は、リダイレクトせずに `invalid_request` のエラーの画面を返す。
- `openid` を含む要求か、登録した `redirect_uri` が一件でないクライアントの要求で `redirect_uri` を省いた場合、OAuth2 は、リダイレクトせずに `invalid_request` のエラーの画面を返し、認可リクエストを保存しない。
- `client_id`、`redirect_uri`、`state` のいずれかが重複した要求を受けた場合、OAuth2 は、認可コードを発行せずに、リダイレクトしないで `invalid_request` のエラーの画面を返す。
- ほかの単一値の認可のパラメーターが重複するか、`prompt` に重複か未対応のトークンがあるか、`none` がほかの `prompt` のトークンと併用された要求を受けた場合、OAuth2 は、`invalid_request` で拒否する。
- `response_type` のない要求を受けた場合、OAuth2 は、`invalid_request` で拒否する。
- `client_id` が既知のクライアントを指し、`redirect_uri` が登録値に決まり、`state` が一つ以下の要求を拒否する場合、OAuth2 は、認可コードを発行せずに、`state` と発行者の識別子を含むエラーを `redirect_uri` へ返す。
- PAR の `request_uri` から組み直した要求を拒否する場合、OAuth2 は、PAR に保存した `client_id`、`redirect_uri`、`state` で、`redirect_uri` へ返すかを決める。
- `redirect_uri` を決める前に認可の要求を拒否する場合、OAuth2 は、リダイレクトせずにエラーの画面を返す。
- **判断**：重複した `state` は、どちらの値を返してもクライアントの照合を誤らせ得るので、`redirect_uri` が決まってもリダイレクトしない。
- PKCE が必須なのに `code_challenge` がない要求、または `code_challenge` と `code_challenge_method` の一方でも指定したのに challenge が空か method が `S256` でない要求を受けたとき、OAuth2 は、認可リクエストを保存せずに `invalid_request` で拒否する。
- PKCE を使ったコードの交換で `code_verifier` がない場合、OAuth2 は、400 と `invalid_request` で拒否し、コードを消費せず、トークンを発行しない。
- PKCE を使わなかったコードの交換で `code_verifier` が指定された場合、OAuth2 は、400 と `invalid_grant` で拒否し、コードを消費せず、トークンを発行しない。
- `response_type` が `code` でない要求を受けた場合、OAuth2 は、`unsupported_response_type` で拒否する。
- 未知の `client_id` を受けた場合、OAuth2 は、`invalid_client` で拒否する。
- 認可コードのグラントを登録していないクライアントの要求を受けた場合、OAuth2 は、`unauthorized_client` で拒否する。
- クライアントに登録していないスコープの要求を受けた場合、OAuth2 は、`invalid_scope` で拒否する。
- 一致しない `code_verifier`、異なるクライアントか `redirect_uri`、未知の認可コードの交換を受けた場合、OAuth2 は、400 と `invalid_grant` で拒否し、トークンを発行しない。
- 認可リクエストで示した `redirect_uri` を省いた交換を受けた場合、OAuth2 は、400 と `invalid_request` で拒否し、トークンを発行せず、コードを `Issued` のまま残す。
- 期限内の引き換え済みの認可コードを、同じクライアント、同じ `redirect_uri` と PKCE の照合を通る要求で交換された場合、OAuth2 は、400 と `invalid_grant` で拒否し、最初の交換で発行したアクセストークンとリフレッシュトークンのファミリーを失効させ、`RefreshTokenReuseDetected` と `TokenRevoked` を発行する。
- 照合に失敗した要求か、期限の後の要求で引き換え済みの認可コードを交換された場合、OAuth2 は、400 と `invalid_grant` で拒否し、トークンを失効させない。
- **判断**：再提示による失効は、コードの有効期間の中で照合を通った要求に限る。使用済みのコードを拾っただけの第三者に、正当な利用者のトークンを失効させないためである。
- 発行から 60 秒を超えた認可コードの交換を受けた場合、OAuth2 は、コードを `Expired` にし、400 と `invalid_grant` で拒否する。
- 交換の時点で利用者が `Active` でない場合、OAuth2 は、400 と `invalid_grant` で拒否する。
- **例**：EX-OAUTH2-005-01、EX-OAUTH2-005-02、EX-OAUTH2-005-03、EX-OAUTH2-005-05、EX-OAUTH2-005-06、EX-OAUTH2-005-07、EX-OAUTH2-005-08、EX-OAUTH2-005-09、EX-OAUTH2-005-10、EX-OAUTH2-005-11

#### REQ-OAUTH2-103 認可の応答は要求した応答方式で redirect_uri へ返す

- `response_mode` を省いた要求か `response_mode=query` の要求を受けたとき、OAuth2 は、認可コードと、`redirect_uri` を確定した後のエラーを、`redirect_uri` のクエリで返す。
- クライアントが `response_mode=form_post` で認可を要求したとき、OAuth2 は、認可コードと、`redirect_uri` を確定した後のエラーを、`state` と発行者の識別子とともに、`redirect_uri` へ POST する自動送信の HTML フォームとして 200 で返す。
- フォームの応答を返すとき、OAuth2 は、`Cache-Control: no-store` を付け、CSP の `form-action` に `redirect_uri` のオリジンだけを、`script-src` に固定の自動送信のスクリプトのハッシュだけを許す。
- ログイン、第二要素、同意の API の続きでフォームの応答を返すとき、OAuth2 は、応答を認可リクエストに保存して `redirect_to` に `/authorize/response` を返し、そのトランザクションの最初の `/authorize/response` の取得だけにフォームを返す。
- `request` か、PAR が発行していない `request_uri` を含む要求を拒否するとき、OAuth2 は、request object の中を読まず、外側のパラメーターの `response_mode` で拒否を返す。
- `query` と `form_post` 以外の `response_mode` か、重複した `response_mode` を受けた場合、OAuth2 は、認可コードを発行せずに、`state` と発行者の識別子を含む `invalid_request` を `redirect_uri` のクエリで返す。
- 保存した応答のないトランザクションで `/authorize/response` を受けた場合、OAuth2 は、401 と `transaction_unavailable` で拒否する。
- **判断**：エラーのフォームも 200 で返す。HTML は応答をブラウザーに送らせる手段であり、OAuth のエラーはフォームのフィールドが運ぶためである。
- **判断**：拒否する request object の `response_mode` は読まない。OIDC Core §6 が payload の値を使うのは request object を処理する場合であり、`request_uri` の payload は外部の取得なしには読めないためである。node-oidc-provider も、request object を無効にした設定では payload を読まずに外側の値で拒否を返す。

#### REQ-OAUTH2-022 認可リクエストの nonce は ID トークンに伝播する

- `nonce` を含む認可リクエストから発行した認可コードを交換したとき、OAuth2 は、同じ値の `nonce` のクレームを ID トークンに載せる。
- **例**：EX-OAUTH2-022-01

#### REQ-OAUTH2-015 認可コードの並行交換はちょうど一方だけ成功する

- 同じ認可コードを並行に交換されたとき、OAuth2 は、ストアの単位でちょうど一方の交換だけを成立させ、`AuthorizationCodeRedeemed` を発行する。
- 並行の交換で後れた側の場合、OAuth2 は、400 と `invalid_grant` で拒否し、そのコードのファミリーのトークンをすべて失効させ、`RefreshTokenReuseDetected` と `TokenRevoked` を発行する。
- **例**：EX-OAUTH2-015-01

### クライアントによる Pushed Authorization Requests

#### REQ-OAUTH2-009 PAR で送信した認可リクエストを request_uri 経由で実行する

- 認証したクライアントが認可のパラメーターを PAR のエンドポイントへ送ったとき、OAuth2 は、パラメーターを保存し、201 と一度だけ使える `request_uri` と 600 以下の `expires_in` を返し、`PARStored` を発行する。
- クライアントが期限内の `request_uri` と任意の `client_id` で `/authorize` を要求したとき、OAuth2 は、PAR の記録を `Used` にし、クエリに重ねたほかの認可のパラメーターを使わずに、保存したパラメーターで認可を進める。
- 使用済みか期限切れか別のテナントの `request_uri` を受けた場合、OAuth2 は、`invalid_request_uri` で拒否する。
- `client_id` が PAR と一致しない要求を受けた場合、OAuth2 は、認可コードを発行せずに `invalid_request` で拒否する。
- PAR を必須とする FAPI のクライアントが PAR なしで `/authorize` を要求した場合、OAuth2 は、`invalid_request` で拒否する。
- `request_uri` を含む PAR の要求を受けた場合、OAuth2 は、400 と `invalid_request` で拒否し、パラメーターを保存しない。
- **例**：EX-OAUTH2-009-01、EX-OAUTH2-009-02、EX-OAUTH2-009-03

### クライアントと利用者による構造化された権限の要求

#### REQ-OAUTH2-053 認可詳細の要求は登録済みの種類だけを受け付け、明示の同意を求める

- クライアントがテナントに登録した種類の `authorization_details` を含む認可を要求したとき、OAuth2 は、種類の規則で検証した要求を保存し、要求した種類を載せた `AuthorizationDetailsRequested` を発行する。
- `authorization_details` を含む認可を受けたとき、OAuth2 は、過去のスコープの同意で同意の画面を省かずに、明示の同意を求める。
- 利用者が `authorization_details` を含む要求に同意したとき、OAuth2 は、同意した内容を認可コードとアクセストークンへ引き継ぎ、`AuthorizationDetailsConsented` を発行する。
- `type` のない要素、登録していない種類、種類の規則を満たさない要素を含む `authorization_details` を PAR の要求で受けた場合、OAuth2 は、400 と `invalid_authorization_details` で拒否する。
- `type` のない要素、登録していない種類、種類の規則を満たさない要素を含む `authorization_details` を認可の要求で受けた場合、OAuth2 は、`state` と発行者の識別子を含む `invalid_authorization_details` を `redirect_uri` へ返す。
- 登録済みのクライアントからの認可か PAR の要求の `authorization_details` を拒否したとき、OAuth2 は、理由 `invalid_authorization_details` の `AuthorizationDetailsRejected` を発行する。

### クライアントによるリソースの指定

#### REQ-OAUTH2-054 リソースの指定は登録済みの有効な MCP のリソースサーバーに audience を限る

- クライアントがテナントに登録した `Active` な MCP のリソースサーバーを `resource` に一つだけ指定して認可、PAR、トークンを要求したとき、OAuth2 は、アクセストークンの audience をその `resource` だけにし、`ResourceScopedTokenIssued` を発行する。
- リフレッシュトークンをローテーションするとき、OAuth2 は、初回の発行で結び付けた `resource` を引き継ぐ。
- 二つ以上の `resource`、登録していないか無効な `resource` を PAR かトークンの要求で受けた場合、OAuth2 は、400 と `invalid_target` で拒否し、`ResourceAudienceRejected` を発行する。
- 二つ以上の `resource`、登録していないか無効な `resource` を認可の要求で受けた場合、OAuth2 は、`state` と発行者の識別子を含む `invalid_target` を `redirect_uri` へ返し、`ResourceAudienceRejected` を発行する。
- トークンの要求の `resource` が認可の要求で結び付けた `resource` と異なる場合、OAuth2 は、400 と `invalid_target` で拒否し、`ResourceAudienceRejected` を発行する。
- リソースサーバーが許可するスコープを超える PAR かトークンの要求を受けた場合、OAuth2 は、400 と `invalid_scope` で拒否する。
- リソースサーバーが許可するスコープを超える認可の要求を受けた場合、OAuth2 は、`state` と発行者の識別子を含む `invalid_scope` を `redirect_uri` へ返す。
- リソースサーバーが許可するスコープを超えるかを判定するとき、OAuth2 は、`offline_access` を判定から除き、登録のスコープを許可する。
- 登録のスコープのうち割当が許さないものを要求したとき、OAuth2 は、許可するスコープを超えたとして拒否せず、[REQ-OAUTH2-124](token.md#req-oauth2-124-接続先宛てのトークンは要求したスコープを主体と行為者の現在の割当に絞って発行する) で割当に絞る。
- `scope` を省き、`Active` な MCP のリソースサーバーを `resource` に一つだけ指定した認可の要求を受けたとき、OAuth2 は、リソースサーバーに登録したすべてのスコープを要求したものとして扱う。
- `scope` を省いて `resource` を指定した認可の要求を、`offline_access` を登録し `refresh_token` のグラントを許可したクライアントから受けたとき、OAuth2 は、デフォルトのスコープに `offline_access` を加える。
- `scope` を省き、`resource` が二つ以上か、登録していないか無効な認可の要求を受けた場合、OAuth2 は、スコープを補わずに、この要件の `invalid_target` を返す。
- **判断**：RFC 6749 §3.3 は、`scope` を省いた要求の扱いを認可サーバーに任せる。[MCP の認可仕様](https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization)のクライアントは、ゲートウェイが `scopes_supported` を示さなければ `scope` を省き、`resource` は必ず送る。そのため、`resource` からデフォルトを決めれば、ゲートウェイがスコープを広告しなくても、MCP のクライアントは登録だけで認可を受けられる。クライアントに登録したスコープ全体をデフォルトにする案は、`openid` を登録した既存のクライアントで結果が変わるので採らない。
- **判断**：`offline_access` はリソースへの権限ではなく、リフレッシュトークンの発行の指定である。発行の可否はクライアントの登録とグラント（REQ-OAUTH2-021）で決める。MCP の認可仕様は、`offline_access` を保護リソースのメタデータに載せないよう求めているので、リソースサーバーのスコープへ登録させない。

#### REQ-OAUTH2-122 Agent がユーザーの代理で得るトークンは、ユーザーと Agent の両方に割当のある MCP サーバーにだけ発行する

- Agent に束縛したクライアントの認可の要求を受けたとき、OAuth2 は、アプリケーションの割り当て（REQ-APPLICATION-011）の代わりに、`resource` が `Active` な MCP サーバーを一つだけ指し、ユーザーと Agent のそれぞれがその MCP サーバーに割当（REQ-AUTHORIZATION-016）を持つことを確かめ、サインインポリシーの評価（[REQ-OAUTH2-142](#req-oauth2-142-agent-を使うユーザーのサインインにはagent-の規則かテナントのデフォルトを適用する)）へ進む。
- Agent に束縛したクライアントの認可の要求が `resource` を持たない場合、OAuth2 は、`state` と発行者の識別子を含む `invalid_target` を `redirect_uri` へ返し、認可コードを発行しない。
- ユーザーと Agent のどちらかが `resource` の MCP サーバーに割当を持たない場合、OAuth2 は、`state` と発行者の識別子を含む `access_denied` を `redirect_uri` へ返し、認可コードを発行しない。
- Agent が `Active` でないか、所有者が発行の条件（[REQ-OAUTH2-046](token.md#req-oauth2-046-停止した-agent-または所有者のクライアントはどのグラントでも新しいトークンを取得できない)）を満たさない場合、OAuth2 は、`state` と発行者の識別子を含む `access_denied` を `redirect_uri` へ返し、認可コードを発行しない。
- Agent がユーザーの代理で動く認可を拒否するとき、OAuth2 は、Agent、クライアント、ユーザー、理由を載せた `AgentDelegationDenied` を発行する。
- Agent に束縛したクライアントへアクセストークンを発行するとき、OAuth2 は、グラントの種類によらず、`AccessTokenIssued` にユーザーと Agent の両方を載せる。
- Agent に束縛したクライアントへ、クライアントを主体とするアクセストークンを発行するとき、OAuth2 は、`AccessTokenIssued` に Agent だけを載せ、`userId` を空にする。
- Agent、MCP サーバーの登録、割当のどれかを読めない場合、OAuth2 は、認可コードを発行せず、許可へ退避しない。
- Agent に束縛したクライアントにアプリケーションが関連付いている間、OAuth2 は、アプリケーションが有効であることも確かめる。
- ユーザーが Agent に束縛したクライアントの `user_code` を承認するとき、OAuth2 は、割当を確かめずに、Agent と所有者の状態とサインインポリシーを評価する。
- Agent に束縛したクライアントがデバイスコードをトークンへ交換するとき、OAuth2 は、トークン要求の `resource` について同じ確認を行い、`resource` のない要求を `invalid_target` で、確認を満たさない要求を `access_denied` で拒否する。
- ユーザーが認可の要求に同意したとき、OAuth2 は、その同意を Agent への委任として扱い、代行の付与（REQ-OAUTH2-057）を重ねて求めない。
- **判断**：ユーザーの割当は「誰が使えるか」を、Agent の割当は「どのエージェントに任せられるか」を決め、両方の重なる範囲だけを許す。アプリケーションの割り当てを重ねて求めると、同じ許可を二か所で管理することになる。
- **判断**：公開クライアントの `client_id` は誰でも名乗れるので、Agent の割当はどのソフトウェアが動いているかの証明ではなく、許可の上限である。ユーザーの割当とサインインがなければ、`client_id` を名乗ってもトークンを得られない。
- **判断**：デバイスフローの確認をトークン要求で行う。デバイス認可の要求は `resource` を受けず、MCP サーバーはトークン要求で決まる（[REQ-OAUTH2-054](#req-oauth2-054-リソースの指定は登録済みの有効な-mcp-のリソースサーバーに-audience-を限る)）ためである。
- **判断**：`resource` を省いた要求を拒否する。MCP の認可仕様はクライアントに `resource` の送信を求めており、省いた要求を通すと、どの MCP サーバーの割当も確かめずにトークンを出すことになるためである。

#### REQ-OAUTH2-147 Agent にもアプリケーションにも結び付かないクライアントには、MCP サーバー宛てのトークンを発行しない

- Agent にもアプリケーションにも結び付かないクライアントから、`Active` な MCP サーバーを `resource` に指定した認可の要求を受け、ユーザーが認証した場合、OAuth2 は、`state` と発行者の識別子を含む `access_denied` を `redirect_uri` へ返し、同意を求めず、認可コードを発行しない。
- Agent にもアプリケーションにも結び付かないクライアントから、ユーザーを主体とする MCP サーバー宛てのトークンを、認可コード、デバイスコード、トークン交換、ID-JAG のどれかで要求された場合、OAuth2 は、400 と `invalid_target` で拒否し、トークンを発行せず、認可コードとデバイスコードを使用済みにしない。
- Agent にもアプリケーションにも結び付かないクライアントから、MCP サーバーに束縛したリフレッシュトークンで更新を要求された場合、OAuth2 は、400 と `invalid_grant` で拒否し、リフレッシュトークンをローテーションも失効もさせない。
- Agent にもアプリケーションにも結び付かないクライアントの、ユーザーを主体とする MCP サーバー宛てのアクセストークンかリフレッシュトークンをイントロスペクトされたとき、OAuth2 は、`active=false` だけを返す。
- 結び付きがないために認可の要求か、認可コードかデバイスコードの交換を拒否するとき、OAuth2 は、クライアントと理由 `client_not_bound` を載せた `ResourceAudienceRejected` を発行する。
- 結び付きを読めない場合、OAuth2 は、認可コードもトークンも発行せず、許可へ退避しない。
- MCP サーバーを指さない要求を受けたとき、OAuth2 は、この結び付きを確かめない。
- **判断**：動的登録は認証なしで受け付けるので、登録しただけのクライアントを通すと、Agent の割当、停止、サインインポリシーのどれも働かず、使える AI クライアントを管理者が選べない。Client ID Metadata Document の URL（[REQ-OAUTH2-118](client.md#req-oauth2-118-client-id-metadata-document-は管理者が許可した-url-だけを解決する)）と同じく、管理者による結び付けを使用の条件にする。
- **判断**：動的登録そのものは拒否しない。MCP サーバーを使わない OpenID Connect のクライアントには影響を与えず、Client ID Metadata Document を使わない製品には、管理者がアプリケーションとして登録したクライアントの `client_id` を設定できる。

#### REQ-OAUTH2-142 Agent を使うユーザーのサインインには、Agent の規則かテナントのデフォルトを適用する

- 有効な規則を一つ以上持つ Agent に束縛したクライアントへユーザーがサインインするとき、OAuth2 は、その Agent の規則だけを評価し、テナントのデフォルトを合成しない。
- 有効な規則を持たない Agent に束縛したクライアントへユーザーがサインインするとき、OAuth2 は、テナントのデフォルトの規則を評価する。
- Agent に束縛したクライアントにアプリケーションが関連付いている間、OAuth2 は、アプリケーションのサインインポリシーを使わない。
- 規則を満たさない場合、OAuth2 は、アプリケーションへのサインイン（REQ-APPLICATION-009）と同じ基準で、ステップアップ認証を求めるか拒否する。
- 管理者が Agent のサインインポリシーを保存したとき、OAuth2 は、REQ-APPLICATION-009 と同じ規則で検証して保存し、`AgentSignInPolicyUpdated` を発行する。
- 規則の検証に失敗した場合、OAuth2 は、400 と `invalid_sign_in_policy` で拒否し、保存済みのポリシーを変えない。
- 所属テナントに存在しない Agent のポリシーを要求された場合、OAuth2 は、404 と `agent_not_found` で拒否する。
- 管理者がポリシーを読んだとき、OAuth2 は、Agent の規則、テナントのデフォルト、実効の規則を分けて返す。
- Agent を削除したとき、OAuth2 は、その Agent のポリシーを残さない。
- Agent が自分の ID で動くとき、OAuth2 は、サインインポリシーを評価しない。
- ポリシーを読めない場合、OAuth2 は、認可コードを発行しない。
- **判断**：通常はデフォルトだけで足り、強い認証が要る Agent だけを上書きできるようにする。アプリケーションと同じ上書きの規則にすれば、管理者は一つの規則を覚えるだけで済む。

## セキュリティ上の考慮

`/authorize` は、ブラウザーのログインセッションで主体を決め、Application の割り当てと実効のサインインポリシーを満たしたうえで、`(subject, client_id)` の同意が要求したスコープを覆う場合にだけ、認可コードを発行する。

## 実現方式

### アーキテクチャ

#### 認可とデバイスのライフサイクルを表す宣言的状態機械

`AuthorizationRequest` とデバイスコードのライフサイクルは、`if` / `switch` のロジックへ分散させず、機能仕様の状態遷移の節が規定する宣言的な遷移表（状態、イベント、遷移）で表す。アダプター層を再生成しても、クライアントに許可する遷移の集合が暗黙にずれないようにするためである。

リフレッシュトークンファミリーは意図的に対象外とする。その状態空間は実質的に `{active, revoked, rotated}` だけであり、遷移の適否より親子関係のローテーショングラフが重要なため、レコードのフィールドと失効規則で表す（[トークンの設計](token.md#実現方式)のリフレッシュトークンのローテーションを参照）。`authorization/usecase` と `device/usecase` は遷移ロジックを再実装せず、これらの表を直接使う。

### セキュリティ

#### PKCE と Pushed Authorization Requests

PKCE は public と FAPI 2.0 のクライアントでは設定によらず必須とし、そのほかの confidential クライアントでは `require_pkce` のデフォルトを false とする。
PKCE 非対応の confidential クライアントとの互換性を保ち、必要な連携では管理者が必須にできるようにするためである。
任意のクライアントも PKCE を利用でき、利用した認可コードの交換では verifier の照合を省かない。

`code_challenge_method` は `S256` だけを許可し、認可要求から verifier を復元できる `plain` は拒否する。
PKCE を省く confidential OIDC クライアントには、RFC 9700 の 4.5.3.2 節に従った nonce 検証などのコード注入対策が必要である。

認可コードは PKCE の有無にかかわらず、一度だけ使用できる 60 秒以下の値とする。

Pushed Authorization Requests（`/par`）により、クライアントは認証済みのバックチャネルで認可パラメーターを送り、`request_uri` を介して `/authorize` から参照できる。これにより、`/authorize` における URL の改ざん、オープンリダイレクトの悪用、未認証リクエストの偽造を防ぐ。

FAPI 2.0 クライアント（`require_pushed_authorization_requests`）には PAR を必須とし、それ以外のクライアントはどちらの経路も利用できる。`request_uri` は一度だけ使用でき、TTL は 600 秒以下とする。

`/authorize` が `request_uri` を解決した後は、攻撃者が正当なプッシュ済みリクエストへパラメーターを追加できないよう、同じリクエストに追加されたクエリパラメーターを無視し、送信済みの値を優先する（RFC 9126 §4）。
