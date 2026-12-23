import "@typespec/http";

using TypeSpec.Http;

namespace IdMagic.Contract {

@doc("総件数を返さないキーセットページングのレスポンスヘッダー。")
model PageLinksHeaders {
  @doc("ページ送りの URL を RFC 8288 の Link 形式で返す。前後のページがなければ省く。総件数を返す操作では、先頭と末尾へのリンクも含む。")
  @header("Link") link?: string;
}

@doc("総件数を返すキーセットページングのレスポンスヘッダー。空の結果でも Pagination-* を返す。")
model PaginationHeaders extends PageLinksHeaders {
  @doc("検索条件に一致する総件数。インポートの取得では行エラーの総件数。")
  @header("Pagination-Total-Items") paginationTotalItems: int64;
  @doc("ページの総数。結果が空なら0。")
  @header("Pagination-Total-Pages") paginationTotalPages: integer;
  @doc("1から始まる現在のページ番号。結果が空なら0。")
  @header("Pagination-Current-Page") paginationCurrentPage: integer;
  @doc("要求の limit にデフォルト値と最大値を適用したページサイズ。")
  @header("Pagination-Page-Size") paginationPageSize: integer;
}

enum FeatureMaturity {
  experimental,
  preview,
  supported,
  deprecated,
}

enum FeatureUpdatePolicy {
  rolling,
  recreate_on_version_change,
  recreate_always,
}

@doc("このプロセスで有効になっている、実行時に選択できる機能の一つ。これらのフィールドは、設定や永続化ではなく、レジストリが管理する。")
model RuntimeFeatureMetadata {
  id: string;
  version: string;
  maturity: FeatureMaturity;
  update_policy: FeatureUpdatePolicy;
}

@doc("このプロセスで有効になっている、実行時に選択できる機能の、バージョン付きの運用メタデータ。")
model FeatureRuntimeMetadata {
  schema_version: "1";
  enabled: RuntimeFeatureMetadata[];
}

@doc("RFC 9457 の Problem Details。汎用の API のデフォルトのエラーボディである。`support_http.WriteProblem` が `Content-Type: application/problem+json` で出力する。形を標準が定める接点、すなわち OAuth 2.0 と OpenID Connect、Dynamic Client Registration（RFC 7591）、SCIM（RFC 7644）、SharedSignals の受信エンドポイント（RFC 8935）は、代わりにその標準のエラーボディを返す。ルートの仕様の HTTP エラーレスポンスの節を参照する。`is ProblemDetails` として宣言したすべての `*Error` モデルはこのボディを共有し、`type` の URN の接尾辞で区別する。")
model ProblemDetails {
  @doc("問題の種類を表す URI。IdMagic の問題の種類は `urn:idmagic:error:<code>` であり、`<code>` はサーバーが報告する安定したエラーコードである。この URI は参照解決できない。クライアントは URI を取得せず、URN の接尾辞で分岐する。")
  type: string;
  @doc("エラーコードから導く、人が読む短い要約。たとえば `invalid_role` は `Invalid role` になる。同じ `type` では変わらない。")
  title: string;
  @doc("レスポンスの HTTP ステータスコード。ボディにも繰り返す（RFC 9457 の 3.1 節）。")
  status: int32;
  @doc("この発生に固有の説明。常に英語で、ローカライズしない。ローカライズする UI は、代わりに `type` の URN の接尾辞を自身のメッセージへ対応付ける。")
  detail?: string;
  @doc("リクエストの相関 ID。レスポンスの `X-Request-ID` ヘッダーと同じ値である。リクエストに相関 ID がなかったときは省く。")
  instance?: string;
}


@doc("リクエストに必須のパラメーターがないか不正な値を含む、または対象が他のテナントに属しており存在しないものとして扱う。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:invalid_request` である。OAuth 2.0 のエンドポイントは、同じ条件を代わりに OAuthInvalidRequestError として報告する。")
model InvalidRequestError is ProblemDetails;

@doc("実装の詳細を公開できない内部障害。型は urn:idmagic:error:internal_server_error。")
model InternalServerError is ProblemDetails;

model InternalServerErrorResponse {
  @statusCode statusCode: 500;
  @header contentType: "application/problem+json";
  @body body: InternalServerError;
}

@doc("現在の表現の強い ETag と一致しない If-Match。type は urn:idmagic:error:precondition_failed。")
model PreconditionFailedError is ProblemDetails;

model IfMatchHeaders {
  @header("If-Match") ifMatch?: string;
}

model ETagHeaders {
  @header("ETag") etag: string;
}

model PreconditionFailedResponse {
  @statusCode statusCode: 412;
  @header contentType: "application/problem+json";
  @body body: PreconditionFailedError;
}

@doc("任意の冪等キー。IETF draft-09 の Structured Field の文字列形式で指定する。受付から 24 時間は同じテナントと主体の要求を識別する。")
model IdempotencyHeaders {
  @header("Idempotency-Key") idempotencyKey?: string;
}

@doc("冪等キーの形式、長さまたは個数が不正である。")
model IdempotencyInvalidRequestResponse {
  @statusCode statusCode: 400;
  @header contentType: "application/problem+json";
  @body body: InvalidRequestError;
}

@doc("同じキーの要求が実行中か、停止または保存失敗により結果が不明である。type は urn:idmagic:error:idempotency_key_in_progress。自動では再実行しない。")
model IdempotencyInProgressError is ProblemDetails;

@doc("同じテナントと主体のキーを、異なる要求に再利用した。type は urn:idmagic:error:idempotency_key_reused。")
model IdempotencyReusedError is ProblemDetails;

model IdempotencyInProgressResponse {
  @statusCode statusCode: 409;
  @header contentType: "application/problem+json";
  @body body: IdempotencyInProgressError;
}

model IdempotencyReusedResponse {
  @statusCode statusCode: 422;
  @header contentType: "application/problem+json";
  @body body: IdempotencyReusedError;
}


@doc("ブラウザーのリクエストの Origin が製品のオリジンと一致しない。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:invalid_origin` である。")
model InvalidOriginError is ProblemDetails;


@doc("ブラウザーのリクエストが、一致する二重送信の CSRF の Cookie とヘッダーを含んでいない。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:csrf_failed` である。")
model CsrfFailedError is ProblemDetails;


union AuthenticationRequiredResponseBody {
  AuthenticationRequiredError,
  InvalidAccessTokenError,
}


@doc("操作の前段のガードが、認証済みの主体を確立できなかったときに返す 401。使える資格情報のないリクエストには AuthenticationRequiredError を、提示したアクセストークンが検証に失敗したリクエストには InvalidAccessTokenError を返す。どちらも操作ごとの認可より前の認証の失敗なので、一つの共有のレスポンスとする。ルートの仕様の、宣言したステータスコードの節を参照する。")
model AuthenticationRequiredResponse {
  @statusCode statusCode: 401;
  @header contentType: "application/problem+json";
  @body body: AuthenticationRequiredResponseBody;
}


union StepUpAuthenticationRequiredResponseBody {
  AuthenticationRequiredError,
  InvalidAccessTokenError,
  InsufficientUserAuthenticationError,
}


@doc("ステップアップ認証を求める操作の 401。共有の AuthenticationRequiredResponse の二つの失敗に加え、アクセストークンが示す認証が古いときに InsufficientUserAuthenticationError を返す（RFC 9470）。")
model StepUpAuthenticationRequiredResponse {
  @statusCode statusCode: 401;
  @header contentType: "application/problem+json";
  @doc("RFC 6750 と RFC 9470 のチャレンジ。`insufficient_user_authentication` のときは `max_age` を含む。")
  @header("WWW-Authenticate") wwwAuthenticate?: string;
  @body body: StepUpAuthenticationRequiredResponseBody;
}


@doc("設定した一つの依存先への到達性。`verbose` を指定したとき readiness プローブが報告する。")
model DependencyStatus {
  @doc("依存先が応答したときは `healthy`、応答しなかったときは `unavailable`。")
  status: string;
  @doc("依存先を利用できない理由。健全なときは省く。")
  message?: string;
}


@doc("""
すべてのドメインイベントがとる送受信の形。`spec.MarshalDomainEvent` が作り、監査ストアが記録し、アカウントの
セキュリティ通知のディスパッチャーが購読し、`AdminAuditEventResponse` が管理者へ公開する。それ自体は HTTP の
リクエストやレスポンスのボディではない。これを受け付けたり返したりする操作はなく、呼び出し元へは監査の読み取りモデルを
通じてだけ届く。
""")
model DomainEventEnvelope {
  @doc("イベントの種類の名前。発行するモジュールの `EventType()` が返す値であり、`AuditEventQuery.type` が絞り込みに使う語彙である。")
  type: string;

  @doc("イベントが起きた時刻。UTC、ナノ秒精度の RFC 3339 で表す。記録を追記した時刻ではなく、発行するモジュールの時計による。")
  occurredAt: utcDateTime;

  @doc("イベントの本体。契約は下の公開フィールドだけで、それ以外は発行するモジュールに属する。")
  payload: DomainEventPayload;
}


@doc("""
ドメインイベントのペイロードの公開契約。別のモジュールが名前で読むフィールドである。監査の検索属性の抽出器は
これらを検索軸へ射影し、アカウントのセキュリティ通知のディスパッチャーはこれらから受信者とガードを解決する。そのため
一つを改名すると、発行するモジュールはコンパイルできたまま、監査の絞り込みが黙って何も返さなくなる。すべてのイベントが
すべてのフィールドを含むわけではないので、どのフィールドも任意であり、フィールドを省いたイベントはその軸の下に現れない。
ペイロードは発行するモジュールに固有のフィールドも含むが、それらは契約ではなく、ここでは宣言しない。
`mise run check-rule -- event-contract` が、この宣言と読み取り箇所を同じ集合に保つ。
""")
model DomainEventPayload {
  @doc("トークン交換の監査結果。WAG の発行と拒否を監査の outcome 軸で区別する。")
  outcome?: string;

  @doc("イベントが属するテナント。これがないイベントは、テナントに限定した監査の検索から外れる。")
  tenantId?: string;

  @doc("イベントの対象となるサブジェクト。`actorUserId` がなく、エージェントが行うイベントでもないときは、操作した主体を表す。")
  userId?: string;

  @doc("管理操作を行った管理者。操作の対象のユーザーとは区別する。")
  actorUserId?: string;

  @doc("管理操作の対象のユーザー。`actor.id` と `target.id` は別の問いに答えるので、一つにまとめない。")
  targetUserId?: string;

  @doc("エージェント。エージェントが行うトークン交換と承認のイベントでは操作した主体を表し、それ以外ではエージェントが対象である。")
  agentId?: string;

  @doc("OAuth 2.0 のクライアント。")
  clientId?: string;

  @doc("ログインセッション。")
  sessionId?: string;

  @doc("認可のトランザクション。")
  transactionId?: string;

  @doc("一つの論理的な操作の記録に共通する相関 ID。")
  correlationId?: string;

  @doc("リクエストの相関 ID。レスポンスの `X-Request-ID` と同じ値である。")
  requestId?: string;

  @doc("送信されたままのアカウント名。平文で保持し、認証の失敗に限って使う。存在しなかったアカウントであっても追跡できる必要があるためである。")
  username?: string;

  @doc("クライアントの IP。平文で照合し、切り詰めもハッシュ化もしない。")
  ip?: string;

  @doc("クライアントの IP から解決した国。アカウントのセキュリティ通知の本文に書き出す。")
  countryCode?: string;

  @doc("クライアントのユーザーエージェント。通知のディスパッチャーは、ここからデバイスのラベルと、テナントごとのソルトを加えたデバイスのハッシュを導く。")
  userAgent?: string;

  @doc("遷移が起きた理由。セッションの失効をアカウントの保有者へ通知するのは、`self_revoke` と `admin_revoke` のときだけである。")
  reason?: string;

  @doc("ライフサイクルのワークフロー。")
  workflowId?: string;

  @doc("ライフサイクルのワークフローの実行。")
  runId?: string;

  @doc("ライフサイクルのワークフローの実行の中での、ステップの 0 から数えた位置。")
  stepIndex?: int32;

  @doc("委任の連鎖に現れる主体。両端だけでなく、どの参加者からもイベントにたどり着けるようにする。")
  actorChain?: string[];

  @doc("トークン交換が運んだ委任の段数。")
  delegationDepth?: int32;

  @doc("認可の判断が記録するときの名前で表した、同じ深さ。どちらも一つの検索軸へ射影する。")
  actorChainDepth?: int32;

  @doc("委任のモード。REQ-OAUTH2-049 が導く値であり、イントロスペクションと監査の記録が同じモードを示す。")
  delegationMode?: string;

  ...Record<unknown>;
}


}
