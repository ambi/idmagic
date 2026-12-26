namespace IdMagic.Contract {

@doc("主体が操作のポリシーを満たさない。Authentication モジュールが定める共有のエラーを、公開契約として写したもの。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:access_denied` である。OAuth 2.0 のエンドポイントは、OAuth のエラーボディで答える箇所では同じ条件を OAuthAccessDeniedError として報告する。`/authorize` は、ブラウザーへ直接書くサインインのポリシーの拒否にこの形を使う。")
model AccessDeniedError is ProblemDetails;


@doc("テナントがリソースの作成の上限（Quota）に達した。Tenancy モジュールが定める共有のエラーを、公開契約として写したもの。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:quota_exceeded` であり、Dynamic Client Registration のエンドポイントを含むすべての経路で共有のエラーハンドラーが書く。")
model QuotaExceededError is ProblemDetails;


@doc("受信した SET の検証がフェイルクローズで失敗した。未登録の発行者、不正な署名、期限切れのトークン、オーディエンスの不一致、`jti` の重複、解決できないサブジェクト、またはこのテナントの受信用のストリームを指さない `stream_id` のいずれかである。受信エンドポイントは形を RFC 8935 の 2.3 節が定める接点なので、Problem Details を返さず、ボディは `err` と `description` を含む `application/json` である。ストリームが存在するかをレスポンスで明かさないように、どの原因でもこの一つのコードを報告する。")
model SecurityEventRejectedError {
  @doc("常に `security_event_rejected` である。")
  err: string;
  @doc("拒否の、人が読む説明。常に英語で、ローカライズしない。")
  description: string;
}


@doc("`event_types` が空である。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:ssf_stream_event_types_required` である。")
model SsfStreamEventTypesRequiredError is ProblemDetails;


@doc("`event_types` に、サーバーが知らない CAEP のイベントの種類が含まれる。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:ssf_stream_event_type_invalid` である。")
model SsfStreamEventTypeInvalidError is ProblemDetails;


@doc("`delivery_endpoint` がないか、https の URL でない。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:ssf_transmitter_delivery_endpoint_invalid` である。")
model SsfTransmitterDeliveryEndpointInvalidError is ProblemDetails;


@doc("パスの `stream_id` が、このテナントの SsfStream を指さない。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:ssf_stream_not_found` である。")
model SsfStreamNotFoundError is ProblemDetails;


@doc("SsfStream が `disabled` なので、配送をやり直せない。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:ssf_stream_disabled` である。")
model SsfStreamDisabledError is ProblemDetails;


@doc("`audience` がない。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:ssf_transmitter_audience_required` である。")
model SsfTransmitterAudienceRequiredError is ProblemDetails;


@doc("`trusted_issuer` がないか、https の URL でない。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:ssf_receiver_trusted_issuer_invalid` である。")
model SsfReceiverTrustedIssuerInvalidError is ProblemDetails;


@doc("`jwks_uri` も `jwks` も与えられていない。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:ssf_receiver_jwks_required` である。")
model SsfReceiverJwksRequiredError is ProblemDetails;


@doc("`accepted_audiences` が空である。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:ssf_receiver_accepted_audiences_required` である。")
model SsfReceiverAcceptedAudiencesRequiredError is ProblemDetails;


@doc("IdMagic から見たストリームの向き。`Transmit` は IdMagic が外部の受信者へ CAEP のイベントをプッシュし、`Receive` は IdMagic が外部の送信者からイベントを受け付ける。")
enum SsfStreamDirection {
  Transmit: "transmit",
  Receive: "receive",
}


@doc("ストリームの状態。`paused` は送信側のストリームだけが取り、配送を保持して再有効化で送る。`disabled` は配送を保持しない。")
enum SsfStreamStatus {
  enabled: "enabled",
  paused: "paused",
  disabled: "disabled",
}


@doc("ストリームの状態を最後に変えた者。`admin` は管理者、`receiver` はストリームを作った受信側、`system` は配送の結果による自動の停止である。")
enum SsfStreamStatusActor {
  admin: "admin",
  receiver: "receiver",
  system: "system",
}


@doc("実装済みの CAEP と RISC のイベントの種類。")
enum CaepEventType {
  session_revoked: "session-revoked",
  token_claims_change: "token-claims-change",
  credential_change: "credential-change",
  assurance_level_change: "assurance-level-change",
  account_disabled: "account-disabled",
  account_enabled: "account-enabled",
  account_purged: "account-purged",
}


@doc("失効のエポックを進めたもの。")
enum RevocationReason {
  AgentKilled: "agent_killed",
  AgentDisabled: "agent_disabled",
  AgentCredentialUnbound: "agent_credential_unbound",
  AgentDeleted: "agent_deleted",
  OwnerDisabled: "owner_disabled",
  OwnerDeleted: "owner_deleted",
  ManualAdmin: "manual_admin",
  UserDisabled: "user_disabled",
  UserSoftDeleted: "user_soft_deleted",
  UserDeleted: "user_deleted",
  SessionRevoked: "session_revoked",
  PasswordChanged: "password_changed",
  AuthenticatorChanged: "authenticator_changed",
  RefreshTokenReuse: "refresh_token_reuse",
  InboundSecurityEvent: "inbound_security_event",
}


@doc("送信する SET の配送状態。")
enum SecurityEventDeliveryStatus {
  pending: "pending",
  delivered: "delivered",
  failed: "failed",
  dead_letter: "dead_letter",
}


@doc("受信した SET の検証の結果。")
enum SecurityEventVerificationResult {
  accepted: "accepted",
  rejected_signature: "rejected_signature",
  rejected_unknown_issuer: "rejected_unknown_issuer",
  rejected_replay: "rejected_replay",
  rejected_audience: "rejected_audience",
  rejected_subject_unresolved: "rejected_subject_unresolved",
}


@doc("CAEP のイベントの対象。IdMagic 自身が発行するアクセストークンのサブジェクトの表現（tenant_id と principal_id）と一対一に対応するので、WorkloadIdentity が保持するような別のサブジェクトの対応表はない。")
model SsfSubject {
  @doc("`Agent` または `User` のどちらか。")
  subject_type: string;
  tenant_id: string;
  principal_id: string;
}


@doc("管理者が `direction=Transmit` の SsfStream を登録するために送る JSON のリクエスト。")
model SsfTransmitterStreamRegisterRequest {
  event_types?: CaepEventType[];
  @doc("配送する監査イベントの種類。`[\"*\"]` は全種別である。`event_types` と少なくとも一方が必要である。")
  audit_event_types?: string[];
  delivery_endpoint: url;
  audience: string;
  delivery_authorization?: string;
  max_delivery_attempts?: int64;
}


@doc("管理者が `direction=Receive` の SsfStream を登録するために送る JSON のリクエスト。")
model SsfReceiverStreamRegisterRequest {
  event_types: CaepEventType[];
  trusted_issuer: url;
  jwks_uri?: url;
  jwks?: JWKS;
  accepted_audiences: string[];
}


@doc("管理者が SsfStream の `event_types` を更新するために送る JSON のリクエスト。省いたフィールドは現在の値を保つ。")
model SsfStreamUpdateRequest {
  event_types?: CaepEventType[];
  audit_event_types?: string[];
}


model RevocationEpochResponse {
  @doc("すでに進めたエポック。一度も失効したことのない Agent では省く。")
  epoch?: utcDateTime;
}


@doc("Agent の失効のエポックを保持する、一対一に付随する記録。`issued_at` がエポックより前のアクセストークンまたはセッションは無効として扱う（フェイルクローズ）。エポックは、KillAgent、DisableAgent、UnbindAgentCredential、所有者（`owner_user_id`）の Disable または Delete、受け付けた受信の SecurityEvent で進む。行のない Agent は一度も失効していない。")
model AgentRevocationEpoch {
  agent_id: string;
  tenant_id: string;
  epoch: utcDateTime;
  reason: RevocationReason;
  advanced_at: utcDateTime;
  @doc("エポックを進めたものを追跡するための参照。ドメインイベント、または受信した SET の `jti` である。")
  source_event_id?: string;
}


@doc("User ごとの失効エポック。行のない User は未失効を表す。")
model UserRevocationEpoch {
  user_id: string;
  tenant_id: string;
  epoch: utcDateTime;
  reason: RevocationReason;
  advanced_at: utcDateTime;
  source_event_id?: string;
}


@doc("テナントが登録するすべての SSF のストリームに共通するメタデータ。向きに応じて、SsfTransmitterConfig か SsfReceiverConfig のちょうど一つが付随する。")
model SsfStream {
  id: string;
  tenant_id: string;
  direction: SsfStreamDirection;
  @doc("このストリームが送る、または受け付けるイベントの種類の部分集合。")
  event_types: CaepEventType[];
  @doc("送信側のストリームが配送する監査イベントの種類。`[\"*\"]` は全種別、空は配送しないことを表す。受信側のストリームでは常に空である。")
  audit_event_types: string[];
  status: SsfStreamStatus = SsfStreamStatus.enabled;
  @doc("状態を最後に変えた者。登録の後に一度も変えていなければ省く。")
  status_changed_by?: SsfStreamStatusActor;
  @doc("状態の最後の変更で受け取った、または System が付けた理由。")
  status_reason?: string;
  @doc("ストリームを作ったクライアントの `client_id`。管理者が登録したストリームでは省く。")
  client_id?: string;
  @doc("受信側がストリームに付けた説明。")
  description?: string;
  created_at: utcDateTime;
  updated_at?: utcDateTime;
}


@doc("`direction=Transmit` の SsfStream に付随する配送の設定。ストリームごとに一つである。")
model SsfTransmitterConfig {
  stream_id: string;
  @doc("プッシュを受け付ける外部の受信者のエンドポイント。https でなければならない。")
  delivery_endpoint: url;
  @doc("このストリームで発行する SET の `aud` のクレーム。")
  audience: string;
  @doc("受信者へプッシュするときに Authorization ヘッダーで提示する、任意の bearer のシークレット。")
  delivery_authorization?: string;
  max_delivery_attempts: int64 = 8;
}


@doc("`direction=Receive` の SsfStream に付随する、外部の送信者に対する信頼の設定。ストリームごとに一つである。WorkloadTrustBundle と同じ、登録済みの発行者による検証を再利用する。`jwks_uri` とインラインの `jwks` の少なくとも一方が必要である。")
model SsfReceiverConfig {
  stream_id: string;
  @doc("外部の送信者の SET の `iss` のクレームが一致しなければならない発行者の URL。")
  trusted_issuer: url;
  jwks_uri?: url;
  jwks?: JWKS;
  accepted_audiences: string[];
}


@doc("送信する SET の配送状態。配送と再試行は少なくとも一回である。SET は試行のたびに同じ `jti` と内容で署名し、応答には含めない。")
model SecurityEventDelivery {
  id: string;
  tenant_id: string;
  stream_id: string;
  set_jti: string;
  status: SecurityEventDeliveryStatus = SecurityEventDeliveryStatus.pending;
  attempt_count: int64 = 0;
  next_attempt_at?: utcDateTime;
  last_error?: string;
  created_at: utcDateTime;
  delivered_at?: utcDateTime;
}


@doc("受け付けた受信の SET の記録。`set_jti` はストリームの中で一意なので、リプレイを検出して拒否する。")
model ReceivedSecurityEvent {
  id: string;
  tenant_id: string;
  stream_id: string;
  set_jti: string;
  event_type: CaepEventType;
  subject: SsfSubject;
  verification_result: SecurityEventVerificationResult;
  received_at: utcDateTime;
  @doc("SET が検証を通り、ローカルの失効のエポックに適用された時刻。")
  reflected_at?: utcDateTime;
}


@doc("Agent の失効のエポックが進み、ローカルの失効が確定した。送信のプロジェクターはこのイベントを起点に、SecurityEventDelivery を作る。")
model RevocationEpochAdvanced {
  occurredAt: utcDateTime;
  tenantId: string;
  agentId: string;
  reason: RevocationReason;
  epoch: utcDateTime;
}


@doc("User のアクセスを即座に失効させたことを記録する、監査とガバナンスのための要約のイベント。")
model UserAccessRevoked {
  occurredAt: utcDateTime;
  tenantId: string;
  userId: string;
  reason: RevocationReason;
  @doc("`policy`、`admin`、`user` のいずれか。")
  initiatingEntity: string;
}


@doc("キルスイッチまたは所有者のオフボーディングにより、Agent のアクセスを即座に失効させたことを記録する、監査とガバナンスのための要約のイベント。")
model AgentAccessRevoked {
  occurredAt: utcDateTime;
  tenantId: string;
  agentId: string;
  reason: RevocationReason;
}


@doc("管理者または受信側が新しい SsfStream を登録した。")
model SsfStreamRegistered {
  occurredAt: utcDateTime;
  tenantId: string;
  streamId: string;
  direction: SsfStreamDirection;
}


@doc("管理者または受信側が SsfStream のメタデータを更新した。")
model SsfStreamUpdated {
  occurredAt: utcDateTime;
  tenantId: string;
  streamId: string;
}


@doc("管理者または受信側が SsfStream を無効にした。以降は何も受け付けず、イベントを配送も保持もしない。")
model SsfStreamDisabled {
  occurredAt: utcDateTime;
  tenantId: string;
  streamId: string;
}


@doc("管理者または受信側が、止まっている SsfStream を再び有効にした。")
model SsfStreamEnabled {
  occurredAt: utcDateTime;
  tenantId: string;
  streamId: string;
}


@doc("管理者または受信側が SsfStream を削除した。それに結び付く TransmitterConfig または ReceiverConfig も一緒に削除した。")
model SsfStreamDeleted {
  occurredAt: utcDateTime;
  tenantId: string;
  streamId: string;
}


@doc("SecurityEventDelivery の配送に成功した。")
model SecurityEventTransmitted {
  occurredAt: utcDateTime;
  tenantId: string;
  streamId: string;
  setJti: string;
}


@doc("SecurityEventDelivery の試行が失敗した。失敗した試行ごとにこのイベントを発行し、再試行を予定するか、`max_delivery_attempts` を使い切ったときは SecurityEventDeliveryDeadLettered が続く。")
model SecurityEventDeliveryFailed {
  occurredAt: utcDateTime;
  tenantId: string;
  streamId: string;
  setJti: string;
  attemptCount: int64;
}


@doc("失敗した SecurityEventDelivery を、次の試行のために pending へ戻した。")
model SecurityEventDeliveryRetried {
  occurredAt: utcDateTime;
  tenantId: string;
  streamId: string;
  setJti: string;
  attemptCount: int64;
}


@doc("SecurityEventDelivery が `max_delivery_attempts` を使い切り、dead_letter へ移った。")
model SecurityEventDeliveryDeadLettered {
  occurredAt: utcDateTime;
  tenantId: string;
  streamId: string;
  setJti: string;
}


@doc("管理者のやり直しで、dead_letter の SecurityEventDelivery を pending へ戻した。")
model SecurityEventDeliveryRedeliveryRequested {
  occurredAt: utcDateTime;
  tenantId: string;
  streamId: string;
  setJti: string;
}


@doc("受信した SET を検証し、ローカルの失効として適用した。")
model SecurityEventReceived {
  occurredAt: utcDateTime;
  tenantId: string;
  streamId: string;
  setJti: string;
  eventType: CaepEventType;
}


@doc("受信した SET の検証がフェイルクローズで失敗し、何も適用しなかった。")
model SecurityEventRejected {
  occurredAt: utcDateTime;
  tenantId: string;
  @doc("発行者を解決する前に拒否したときは、ストリームを特定できないことがある。")
  streamId?: string;
  verificationResult: SecurityEventVerificationResult;
}


@doc("リクエストボディの Security Event Token が、受信エンドポイントの受け付ける大きさを超えている。受信エンドポイントは形を RFC 8935 の 2.3 節が定める接点なので、ボディは Problem Details ではなく、`err` と `description` を含む `application/json` である。")
model SecurityEventTokenTooLargeError {
  @doc("常に `security_event_token_too_large` である。")
  err: string;
  @doc("人が読む説明。常に英語で、ローカライズしない。")
  description: string;
}


@doc("パスの `stream_id` が、このテナントの SsfStream を指さない。受信エンドポイントが返すので、ボディは Problem Details ではなく、その接点の `application/json` の形であり、RFC 8935 の 2.3 節に従って `err` と `description` を含む。管理 API は、同じ条件を `type` が `urn:idmagic:error:ssf_stream_not_found` の Problem Details として報告する。")
model SecurityEventStreamNotFoundError {
  @doc("常に `ssf_stream_not_found` である。")
  err: string;
  @doc("人が読む説明。常に英語で、ローカライズしない。")
  description: string;
}

}

namespace IdMagic.Contract {

@doc("ストリームを作ったクライアントが許可を失ったので、ストリームを自動的に無効にした。")
model SsfStreamAutoDisabled {
  occurredAt: utcDateTime;
  tenantId: string;
  streamId: string;
}


@doc("連続の失敗でストリームを自動的に一時停止した。配送は保持し、再有効化で送る。")
model SsfStreamAutoPaused {
  occurredAt: utcDateTime;
  tenantId: string;
  streamId: string;
}


@doc("受信側が自身の SsfStream を一時停止した。配送は保持し、再有効化で送る。")
model SsfStreamPaused {
  occurredAt: utcDateTime;
  tenantId: string;
  streamId: string;
}


@doc("クライアントがすでにストリームを持つので、二つ目を作れない。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:ssf_stream_already_exists` である。")
model SsfStreamAlreadyExistsError is ProblemDetails;


@doc("管理者がストリームを無効にしたので、受信側は状態の変更も削除もできない。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:ssf_stream_held_by_administrator` である。")
model SsfStreamHeldByAdministratorError is ProblemDetails;


@doc("前の検証の要求から `min_verification_interval` 秒が過ぎていない。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:rate_limited` である。")
model SsfVerificationRateLimitedError is ProblemDetails;


@doc("SSF 1.0 の 7.1 節の送信側の設定メタデータ。")
model SsfTransmitterConfiguration {
  @doc("SSF の仕様の版。常に `1_0` である。")
  spec_version: string;
  @doc("テナントの発行者。このテナントの SET の `iss` と一致する。")
  issuer: url;
  jwks_uri: url;
  @doc("対応する配送方法の URI。Push の `urn:ietf:rfc:8935` だけである。")
  delivery_methods_supported: string[];
  configuration_endpoint: url;
  status_endpoint: url;
  verification_endpoint: url;
  @doc("対応する認可の方式。OAuth 2.0 の `urn:ietf:rfc:6749` だけである。")
  authorization_schemes: SsfAuthorizationScheme[];
  @doc("常に `ALL` である。主体を追加しなくても、すべての主体のイベントを送る。")
  default_subjects: string;
}


model SsfAuthorizationScheme {
  spec_urn: string;
}


@doc("SSF 1.0 の 6.1.1 節の Push の配送の設定。")
model SsfStreamDeliveryRequest {
  @doc("`urn:ietf:rfc:8935` だけを受け付ける。")
  method: string;
  @doc("SET を受け取る公開の HTTPS の URL。")
  endpoint_url?: url;
  @doc("SET をプッシュするときに `Authorization` ヘッダーの値としてそのまま送る。応答では返さない。")
  authorization_header?: string;
}


@doc("ストリームの設定が返す配送の設定。`authorization_header` は秘密なので含めない。")
model SsfStreamDelivery {
  method: string;
  endpoint_url: url;
}


@doc("受信側がストリームを作るための JSON のリクエスト。")
model SsfStreamCreateRequest {
  @doc("受け取るイベントの種類の URI。IdMagic が送る種類を一つ以上含めなければならず、知らない種類は無視する。")
  events_requested?: string[];
  @doc("省略は Poll の要求とみなすので 400 になる。")
  delivery?: SsfStreamDeliveryRequest;
  description?: string;
}


@doc("受信側がストリームを更新または置換するための JSON のリクエスト。送信側の項目を含めるときは、現在の値と一致しなければならない。")
model SsfStreamChangeRequest {
  stream_id: string;
  events_requested?: string[];
  delivery?: SsfStreamDeliveryRequest;
  description?: string;
  iss?: string;
  @doc("文字列または文字列の配列。")
  aud?: unknown;
  events_supported?: string[];
  events_delivered?: string[];
  min_verification_interval?: int64;
}


@doc("SSF 1.0 の 8.1.1 節のストリームの設定。")
model SsfStreamConfiguration {
  stream_id: string;
  iss: url;
  @doc("ストリームを作ったクライアントの `client_id`。")
  aud: string;
  @doc("IdMagic が送るイベントの種類の URI。")
  events_supported: string[];
  @doc("受信側が要求した値。知らない種類も含む。")
  events_requested: string[];
  @doc("このストリームで送る種類。")
  events_delivered: string[];
  delivery: SsfStreamDelivery;
  @doc("検証を続けて要求するときに空ける秒数。")
  min_verification_interval: int64;
  description?: string;
}


@doc("SSF 1.0 の 8.1.2 節のストリームの状態。")
model SsfStreamStatusBody {
  stream_id: string;
  status: SsfStreamStatus;
  reason?: string;
}


@doc("受信側が検証イベントを要求するための JSON のリクエスト。")
model SsfVerificationRequest {
  stream_id: string;
  @doc("検証イベントでそのまま返す値。1024 文字まで。")
  state?: string;
}

}
