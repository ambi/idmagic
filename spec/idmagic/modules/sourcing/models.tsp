namespace IdMagic.Contract {

@doc("RFC 7644 の 3.12 節の SCIM のプロトコルエラーのレスポンス。SCIM は形を標準が定める接点なので Problem Details を返さず、ボディは `application/json` である。")
model ScimProtocolError {
  @doc("常に `urn:ietf:params:scim:api:messages:2.0:Error` の一要素だけである。")
  schemas: string[];
  @doc("HTTP のステータスコード。10 進数の文字列で表す。")
  status: string;
  @doc("発生した事象の、人が読む説明。常に英語で、ローカライズしない。")
  detail?: string;
  @doc("RFC 7644 の 3.12 節の表 9 にある SCIM の詳細エラーのキーワード。`invalidFilter`、`invalidValue`、`uniqueness` など。当てはまるキーワードがないときは省く。")
  scimType?: string;
}


@doc("SCIM 2.0 の id を、それが表す内部の User（`sub`）に対応付ける。")
model ScimUserRef {
  tenant_id: string;
  scim_id: string;
  user_id: string;
  source_token_id?: string;
  source_anchor?: string;
  delegation_connector_id?: string;
  delegation_external_id?: string;
}


@doc("SCIM 2.0 の id を、それが表す内部の Group（グループの id）に対応付ける。")
model ScimGroupRef {
  tenant_id: string;
  scim_id: string;
  group_id: string;
}


@doc("/Users と /Groups のエンドポイントへ送り、そこから返る SCIM のリソース（RFC 7643）。含まれる属性はリソースが `schemas` で宣言するスキーマによって決まるので、契約は一つの属性の集合に固定せず、開いた JSON オブジェクトとして記録する。サーバーが従う属性の定義は GetScimSchemas が報告する。IdMagic は User と Group のコアスキーマと、User の enterprise 拡張、信頼する SCIM 取り込み元向けの AD 連携拡張（urn:ietf:params:scim:schemas:extension:idmagic:2.0:User）に対応する。AD 連携拡張は onPremisesImmutableId と onPremisesUserPrincipalName を扱う。User の作成と置換では、文字列の name.formatted（空文字列を含む）を優先し、省略または null のときは displayName を正規の名前に使う。両方が未割当なら空にする。二つの名前は文字列または null とし、型の不正な値は invalidValue で拒否する。読み戻しの name.formatted は正規の名前を示し、空でなければ displayName も同じ値を示す。")
model ScimResource is Record<unknown>;


@doc("RFC 7644 の 3.4.2 節の SCIM の検索結果のエンベロープ。")
model ScimListResponse {
  @doc("常に `urn:ietf:params:scim:api:messages:2.0:ListResponse` の一要素だけである。")
  schemas: string[];
  @doc("このページに含まれる数ではなく、検索に一致したリソースの総数。")
  totalResults: int32;
  @doc("このページの最初のリソースの、1 から数えた位置。")
  startIndex: int32;
  @doc("このページに含まれるリソースの数。")
  itemsPerPage: int32;
  @doc("一致したリソースのページ。RFC 7644 の 3.4.2 節の綴りに合わせて大文字で始める。")
  Resources: ScimResource[];
}


@doc("SCIM の任意の機能の一つに対応しているかどうか（RFC 7643 の 5 節）。")
model ScimFeatureSupport {
  supported: boolean;
}


@doc("ServiceProviderConfig が宣言する、一括操作への対応（RFC 7643 の 5 節）。")
model ScimBulkConfig {
  supported: boolean;
  maxOperations: int32;
  maxPayloadSize: int32;
}


@doc("ServiceProviderConfig が宣言する、絞り込みへの対応（RFC 7643 の 5 節）。")
model ScimFilterConfig {
  supported: boolean;
  @doc("検索の `count` にかかわらず、サーバーが返すページの最大の大きさ。")
  maxResults: int32;
}


@doc("サービスプロバイダーが受け付ける認証方式の一つ（RFC 7643 の 5 節）。")
model ScimAuthenticationScheme {
  name: string;
  @doc("方式の説明。常に英語で、ローカライズしない。")
  description: string;
  @doc("方式を定める仕様の場所。")
  specUri?: string;
  @doc("方式の種類。`oauthbearertoken` など。")
  type: string;
}


@doc("RFC 7643 の 5 節の SCIM のサービスプロバイダーの設定。このデプロイメントが対応する任意の機能を報告する。")
model ScimServiceProviderConfig {
  @doc("常に `urn:ietf:params:scim:schemas:core:2.0:ServiceProviderConfig` の一要素だけである。")
  schemas: string[];
  documentationUri?: string;
  patch: ScimFeatureSupport;
  bulk: ScimBulkConfig;
  filter: ScimFilterConfig;
  changePassword: ScimFeatureSupport;
  sort: ScimFeatureSupport;
  etag: ScimFeatureSupport;
  authenticationSchemes: ScimAuthenticationScheme[];
}


@doc("リソースタイプがコアスキーマの外に拡張するスキーマ（RFC 7643 の 6 節）。User の enterprise 拡張など。")
model ScimSchemaExtension {
  @doc("拡張するスキーマの URN。")
  schema: string;
  @doc("このリソースタイプのリソースがこの拡張を含まなければならないかどうか。")
  required: boolean;
}


@doc("サービスプロバイダーが公開するリソースタイプの一つ（RFC 7643 の 6 節）。")
model ScimResourceType {
  @doc("常に `urn:ietf:params:scim:schemas:core:2.0:ResourceType` の一要素だけである。")
  schemas: string[];
  id: string;
  name: string;
  @doc("リソースタイプを提供するパス。SCIM のベース URL からの相対パスである。")
  endpoint: string;
  @doc("リソースタイプの説明。常に英語で、ローカライズしない。")
  description?: string;
  @doc("このリソースタイプのコアスキーマの URN。")
  schema: string;
  schemaExtensions?: ScimSchemaExtension[];
}


@doc("SCIM のスキーマの中の属性の定義の一つ（RFC 7643 の 7 節）。")
model ScimSchemaAttribute {
  name: string;
  @doc("属性の型。`string`、`boolean`、`reference`、`complex` など。")
  type: string;
  multiValued: boolean;
  @doc("属性が保持するものの説明。常に英語で、ローカライズしない。")
  description?: string;
  required: boolean;
  caseExact: boolean;
  @doc("`readOnly`、`readWrite`、`immutable`、`writeOnly` のいずれか。")
  mutability: string;
  @doc("`always`、`never`、`default`、`request` のいずれか。")
  returned: string;
  @doc("`none`、`server`、`global` のいずれか。")
  uniqueness: string;
  @doc("`reference` の属性で、参照が指してよいリソースタイプ。")
  referenceTypes?: string[];
  @doc("`complex` の属性で、副属性の定義。")
  subAttributes?: ScimSchemaAttribute[];
}


@doc("サービスプロバイダーが従うスキーマの一つ（RFC 7643 の 7 節）。IdMagic は User のコアスキーマ、User の enterprise 拡張、Group のコアスキーマを報告する。")
model ScimSchema {
  @doc("常に `urn:ietf:params:scim:schemas:core:2.0:Schema` の一要素だけである。")
  schemas: string[];
  @doc("この文書が定義するスキーマの URN。")
  id: string;
  name: string;
  @doc("スキーマの用途の説明。常に英語で、ローカライズしない。")
  description?: string;
  attributes: ScimSchemaAttribute[];
}


@doc("/ResourceTypes が返す ListResponse（RFC 7644 の 4 節）。ページングを行わないので、`totalResults` と `itemsPerPage` は常に `Resources` の件数で、`startIndex` は常に 1 である。")
model ScimResourceTypeListResponse {
  @doc("常に `urn:ietf:params:scim:api:messages:2.0:ListResponse` の一要素だけである。")
  schemas: string[];
  totalResults: int32;
  startIndex: int32;
  itemsPerPage: int32;
  @doc("対応するすべてのリソースタイプ。RFC 7644 の 3.4.2 節の綴りに合わせて大文字で始める。")
  Resources: ScimResourceType[];
}


@doc("/Schemas が返す ListResponse（RFC 7644 の 4 節）。ページングを行わないので、`totalResults` と `itemsPerPage` は常に `Resources` の件数で、`startIndex` は常に 1 である。")
model ScimSchemaListResponse {
  @doc("常に `urn:ietf:params:scim:api:messages:2.0:ListResponse` の一要素だけである。")
  schemas: string[];
  totalResults: int32;
  startIndex: int32;
  itemsPerPage: int32;
  @doc("対応するすべてのスキーマ。RFC 7644 の 3.4.2 節の綴りに合わせて大文字で始める。")
  Resources: ScimSchema[];
}


@doc("Directory Connector の状態。`awaiting_enrollment` は公開鍵の登録を待ち、`active` は登録した鍵で呼び出せ、`disabled` は管理者が無効化した終端である。")
enum DirectoryConnectorStatus {
  awaiting_enrollment,
  active,
  disabled,
}


@doc("閉域の AD または LDAP から取り込む Directory Connector の登録。登録トークンもそのハッシュも含まない。")
model DirectoryConnector {
  @doc("IdMagic が採番する ID。Connector の JWT の `iss` と `sub` になる。")
  id: string;
  @doc("管理者が付けた名前。")
  display_name: string;
  status: DirectoryConnectorStatus;
  created_at: utcDateTime;
  @doc("`awaiting_enrollment` の間だけ、未使用の登録トークンの有効期限を返す。")
  enrollment_expires_at?: utcDateTime;
  @doc("公開鍵を登録した時刻。")
  enrolled_at?: utcDateTime;
  @doc("登録した公開鍵の RFC 7638 のサムプリント。`active` の間だけ返す。")
  key_id?: string;
  @doc("Connector が最後に認証された呼び出しを行った時刻。")
  last_seen_at?: utcDateTime;
  disabled_at?: utcDateTime;
  @doc("この取り込み元のパスワード照合を Connector に委譲するか。停止してもローカル照合へ退避しない。")
  delegated_authentication_enabled: boolean;
  @doc("現在の登録に束縛された暗号化用公開鍵の ID。能力の登録がない間は返さない。")
  encryption_key_id?: string;
  @doc("認証専用 Connector が信頼する SCIM の API トークンの ID。")
  scim_source_token_id?: string;
  @doc("SCIM が渡す元の AD UPN の保存先カスタム属性キー。")
  scim_upn_attribute?: string;
  @minValue(0)
  @maxValue(2147483647)
  accidental_deletion_count_threshold: int64;
  @minValue(1)
  @maxValue(100)
  accidental_deletion_percent_threshold: int64;
}

@doc("Connector ごとの完全再同期の無効化のしきい値。")
model DirectoryConnectorThresholds {
  @minValue(0)
  @maxValue(2147483647)
  accidental_deletion_count_threshold: int64;
  @minValue(1)
  @maxValue(100)
  accidental_deletion_percent_threshold: int64;
}


@doc("Directory Connector を作成するリクエスト。")
model CreateDirectoryConnectorRequest {
  @doc("前後の空白を除いて保存する。空白だけの値は拒否する。")
  @maxLength(200)
  display_name: string;
  scim_source_token_id?: string;
  scim_upn_attribute?: string;
}


@doc("登録トークンを一度だけ返す応答。トークンは再表示できない。")
model DirectoryConnectorEnrollmentGrant {
  connector: DirectoryConnector;
  @doc("`idmagic_dce_` で始まる、一回だけ使える登録トークン。発行の 1 時間後に期限が切れる。")
  enrollment_token: string;
}


@doc("Connector が公開鍵を登録するリクエスト。")
model EnrollDirectoryConnectorRequest {
  @doc("管理者から受け取った登録トークン。")
  enrollment_token: string;
  @doc("Connector が手元で作った鍵対の公開鍵の JWK（RFC 7517）。P-256 の EC 鍵か 2048 ビット以上の RSA 鍵であり、秘密鍵の成分を含まない。")
  jwk: Record<unknown>;
}


@doc("登録が済んだ Connector が、以後の JWT に使う値。")
model DirectoryConnectorEnrollment {
  @doc("JWT の `iss` と `sub` に使う Connector の ID。")
  connector_id: string;
  @doc("JWT のヘッダーの `kid` に使える、登録した公開鍵の RFC 7638 のサムプリント。")
  key_id: string;
  @doc("JWT の `aud` に使う値。テナントの発行者識別子に `/directory-connector/v1` を続けたものである。")
  audience: string;
}


@doc("Directory Connector が見つからない。存在しないか、別のテナントのものである。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:directory_connector_not_found` である。")
model DirectoryConnectorNotFoundError is ProblemDetails;


@doc("無効化した Directory Connector には登録トークンを再発行できない。新しい Connector を作る。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:directory_connector_disabled` である。")
model DirectoryConnectorDisabledError is ProblemDetails;


@doc("登録トークンまたは Connector の JWT を認証できない。トークンの不一致、期限切れ、使用済み、`jti` の再利用、署名、`aud`、無効化した Connector を区別しない。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:invalid_token` である。")
model DirectoryConnectorInvalidTokenError is ProblemDetails;

@doc("委譲の設定または要求の状態が操作を許さない。RFC 9457 の Problem Details で type は urn:idmagic:error:delegation_unavailable。")
model DelegationUnavailableError is ProblemDetails;

@doc("委譲診断の試行がレート制限に達した。型は urn:idmagic:error:rate_limited。")
model DirectoryDelegationRateLimitedError is ProblemDetails;

@doc("Connector が登録する暗号化用 P-256 公開鍵。署名鍵とは異なり、秘密鍵の成分を含まない。")
model DirectoryEncryptionCapability {
  jwk: Record<unknown>;
}

@doc("暗号化能力の登録結果。")
model DirectoryEncryptionRegistration {
  key_id: string;
}

@doc("管理者が設定する委譲認証の有効性。")
model ConfigureDirectoryDelegationRequest {
  enabled: boolean;
}

@doc("一回だけ配信する暗号化したパスワード照合の要求。")
model DirectoryPasswordChallenge {
  id: string;
  tenant_id: string;
  connector_id: string;
  key_id: string;
  expires_at: utcDateTime;
  @doc("JWE compact 表記。復号後の束縛と期限も検証する。ログと永続的な診断へ出さない。")
  encrypted_request: string;
}

@doc("JWE の復号後に検査するパスワード照合の契約。外側の配送情報と全ての束縛が一致し、期限内であることを検証する。")
model DirectoryPasswordPayload {
  id: string;
  tenant_id: string;
  connector_id: string;
  key_id: string;
  expires_at: utcDateTime;
  operation: "verify_password" | "verify_password_for_identifier" | "verify_source_anchor";
  external_id: string;
  password: string;
  @doc("verify_password_for_identifier のときに必須のカスタム属性キー。Connector 側で LDAP 属性を対応付ける。")
  identifier_attribute?: string;
  @doc("verify_password_for_identifier のときに必須のクライアントが提示した識別子。")
  identifier?: string;
  @doc("verify_source_anchor のときに照合する AD の sourceAnchor。")
  source_anchor?: string;
}

@doc("SCIM User に関連付ける AD の objectGUID。標準 base64 表記で指定する。")
model LinkScimDirectoryUserRequest {
  external_id: string;
}

@doc("秘密と LDAP の診断原文を含まない照合結果。")
enum DirectoryPasswordResult {
  accepted,
  invalid_credentials,
  account_locked,
  account_disabled,
  account_expired,
  password_expired,
  password_change_required,
  connector_unavailable,
  directory_unavailable,
}

@doc("Connector が返す最初の照合結果。同じ結果の再送だけを期限内に受け付ける。")
model DirectoryPasswordResponse {
  result: DirectoryPasswordResult;
}

@doc("管理者の診断用の試験入力。資格情報を記録せず、セッションを発行しない。")
model TestDirectoryDelegationRequest {
  user_id: string;
  @maxLength(4096)
  password: string;
}


@doc("テナントの管理者が Directory Connector を作成した。登録トークンを含まない。")
model DirectoryConnectorCreated {
  occurredAt: utcDateTime;
  tenantId: string;
  connectorId: string;
}


@doc("Directory Connector が公開鍵を登録し、呼び出せるようになった。")
model DirectoryConnectorEnrolled {
  occurredAt: utcDateTime;
  tenantId: string;
  connectorId: string;
  @doc("登録した公開鍵の RFC 7638 のサムプリント。")
  keyId: string;
}


@doc("テナントの管理者が登録トークンを再発行し、登録済みの公開鍵を破棄した。登録トークンを含まない。")
model DirectoryConnectorEnrollmentReissued {
  occurredAt: utcDateTime;
  tenantId: string;
  connectorId: string;
}


@doc("テナントの管理者が Directory Connector を無効化した。")
model DirectoryConnectorDisabled {
  occurredAt: utcDateTime;
  tenantId: string;
  connectorId: string;
}


@doc("取り込みの実行の種類。`full` は取り込み元の全件を送る完全な再同期、`incremental` は前回からの差分である。")
enum IngestionRunMode {
  full,
  incremental,
}


@doc("取り込みの実行の状態。`running` はバッチを受け付け、`completed` は Connector が完了を報告し、`superseded` は同じ Connector の新しい実行に打ち切られた。")
enum IngestionRunStatus {
  running,
  awaiting_approval,
  applying,
  discarded,
  completed,
  superseded,
}


@doc("Directory Connector が取り込みの実行を始めるリクエスト。")
model StartIngestionRunRequest {
  mode: IngestionRunMode;
}


@doc("取り込みの実行。")
model IngestionRun {
  id: string;
  mode: IngestionRunMode;
  status: IngestionRunStatus;
  started_at: utcDateTime;
  completed_at?: utcDateTime;
  protection?: DirectoryIngestionProtection;
}

@doc("保留時に保存した候補の判定値と管理者の判断。")
model DirectoryIngestionProtection {
  @doc("無効化の候補の User の数。")
  candidate_count: int64;
  @doc("判定時の同じ Connector の対応を持つ `active` の User の数。")
  active_count: int64;
  @doc("削除の候補の Group の数。")
  group_candidate_count: int64;
  @doc("判定時の同じ Connector の対応を持つ Group の数。")
  group_count: int64;
  accidental_deletion_count_threshold: int64;
  accidental_deletion_percent_threshold: int64;
  held_at: utcDateTime;
  approved_at?: utcDateTime;
  approved_by?: string;
  discarded_at?: utcDateTime;
}

@doc("保留時に保存した User か Group の候補。")
model DirectoryIngestionCandidate {
  kind: DirectoryItemKind;
  @doc("`kind` が `user` のときだけ返す。")
  user_id?: string;
  @doc("`kind` が `group` のときだけ返す。")
  group_id?: string;
  external_id: string;
}

@doc("項目の種類。")
enum DirectoryItemKind {
  user,
  group,
}

@doc("Connector の操作が競合している。Problem Details の type は urn:idmagic:error:ingestion_run_busy。")
model IngestionRunBusyError is ProblemDetails;

@doc("完全再同期の無効化を保留した。")
model DirectoryIngestionRunHeld {
  tenantId: string;
  connectorId: string;
  runId: string;
  candidateCount: int64;
  activeCount: int64;
  groupCandidateCount: int64;
  groupCount: int64;
  countThreshold: int64;
  percentThreshold: int64;
}

@doc("管理者が保留の適用を承認した。")
model DirectoryIngestionRunApproved {
  tenantId: string;
  connectorId: string;
  runId: string;
  actorUserId: string;
}

@doc("管理者が保留の適用を破棄した。")
model DirectoryIngestionRunDiscarded {
  tenantId: string;
  connectorId: string;
  runId: string;
  actorUserId: string;
}

@doc("管理者が Connector の無効化のしきい値を更新した。")
model DirectoryConnectorThresholdsUpdated {
  tenantId: string;
  connectorId: string;
  countThreshold: int64;
  percentThreshold: int64;
}


@doc("Directory Connector が送る User の項目。属性は Connector が正規化済みである。")
model DirectoryUserItem {
  @doc("`objectGUID` や `entryUUID` のような、名前の変更で変わらない ID。バッチの中で重複できない。")
  @minLength(1)
  @maxLength(256)
  external_id: string;
  @doc("`true` なら User の削除を予約する。ほかの属性を読まない。")
  deleted?: boolean = false;
  @doc("`false` なら User を `disabled` にする。")
  enabled?: boolean = true;
  @doc("削除でない項目では必須である。")
  preferred_username?: string;
  name?: string;
  given_name?: string;
  family_name?: string;
  email?: string;
  employee_number?: string;
  department?: string;
  @doc("Entra のドメインフェデレーションの sourceAnchor にする値。User の組み込みの属性 `on_premises_immutable_id` に保存する。AD の Connector は `objectGUID` のバイト列を標準の base64 にして送る。")
  on_premises_immutable_id?: string;
  @doc("AD の objectSid の正規の文字列表現。Kerberos の利用者対応に使い、Connector の対応に保存する。OpenLDAP では省略する。")
  ad_object_sid?: string;
  @doc("Connector の設定で対応付けた単一値のカスタム属性。対応付けた属性に単一の値がなければ空文字列を送り、対応付けていない属性のキーは省く。")
  custom_attributes?: Record<string>;
}


@doc("User の項目のバッチ。")
model DirectoryUserBatchRequest {
  @doc("Connector が付けるバッチの ID。同じ実行で同じ ID と同じ項目の再送は、最初の結果を返す。")
  @minLength(1)
  @maxLength(128)
  batch_id: string;
  @minItems(1)
  @maxItems(100)
  items: DirectoryUserItem[];
}


@doc("項目の適用の結果。")
enum DirectoryItemOutcome {
  created,
  updated,
  unchanged,
  deleted,
  failed,
}


@doc("`failed` の項目のエラー。")
enum DirectoryItemError {
  username_conflict,
  email_conflict,
  @doc("`unique` の属性の値が、同じテナントのほかの User と衝突する。")
  attribute_conflict,
  invalid_attribute,
  quota_exceeded,
  user_deleted,
  @doc("同じテナントの、対応のないか別の対応の Group と名前が衝突する。")
  group_name_conflict,
}


@doc("一つの項目の結果。")
model DirectoryItemResult {
  external_id: string;
  outcome: DirectoryItemOutcome;
  @doc("`outcome` が `failed` のときだけ返す。")
  error?: DirectoryItemError;
}


@doc("バッチの項目ごとの結果。項目を送られた順に並ぶ。")
model DirectoryUserBatchResult {
  batch_id: string;
  results: DirectoryItemResult[];
}


@doc("Directory Connector が送る Group の一件。メンバーの多い Group は、同じ `external_id` の項目を複数のバッチに分けて送り、同じ実行で送った `members` の和を直接のメンバーとする。")
model DirectoryGroupItem {
  @doc("`objectGUID` や `entryUUID` のような、名前の変更で変わらない ID。バッチの中で重複できない。")
  @minLength(1)
  @maxLength(256)
  external_id: string;
  @doc("`true` なら Group を削除する。ほかの属性を読まない。")
  deleted?: boolean = false;
  @doc("Group の名前。削除でない項目では必須であり、前後の空白を除いて 1 から 100 文字である。")
  @maxLength(100)
  name?: string;
  @doc("直接のメンバーの User の外部の不変 ID。項目の中で重複できず、バッチ全体で 1,000 件までである。同じ Connector の対応を持たない ID は無視する。")
  @maxItems(1000)
  members?: string[] = #[];
}


@doc("Group の項目のバッチ。")
model DirectoryGroupBatchRequest {
  @doc("Connector が付けるバッチの ID。同じ実行で同じ ID と同じ項目の再送は、最初の結果を返す。User のバッチと同じ ID は使えない。")
  @minLength(1)
  @maxLength(128)
  batch_id: string;
  @minItems(1)
  @maxItems(100)
  items: DirectoryGroupItem[];
}


@doc("Group のバッチの項目ごとの結果。項目を送られた順に並ぶ。")
model DirectoryGroupBatchResult {
  batch_id: string;
  results: DirectoryItemResult[];
}


@doc("Directory Connector が取り込みの実行の完了を報告するリクエスト。")
model CompleteIngestionRunRequest {
  @doc("この実行で送った User と Group のバッチの項目の数の和。記録した数と一致しなければ完了を拒否する。")
  @minValue(0)
  item_count: int32;
}


@doc("取り込みの実行の結果ごとの項目の数。")
model IngestionRunCounts {
  batches: int32;
  items: int32;
  created: int32;
  updated: int32;
  unchanged: int32;
  deleted: int32;
  failed: int32;
  @doc("完全な再同期の完了で無効にした User の数。")
  disabled: int32;
  @doc("完全な再同期の完了か承認で削除した Group の数。")
  deleted_groups: int32;
}


@doc("管理者が読む取り込みの実行の要約。")
model IngestionRunSummary {
  ...IngestionRun;
  counts: IngestionRunCounts;
}


@doc("`failed` の項目。")
model IngestionRunFailure {
  kind: DirectoryItemKind;
  batch_id: string;
  external_id: string;
  error: DirectoryItemError;
}


@doc("管理者が読む取り込みの実行の詳細。")
model IngestionRunDetail {
  ...IngestionRunSummary;
  @doc("バッチを記録した順に最大 100 件。")
  failures: IngestionRunFailure[];
}


@doc("取り込みの実行が見つからない。存在しないか、別の Connector か別のテナントのものである。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:ingestion_run_not_found` である。")
model IngestionRunNotFoundError is ProblemDetails;


@doc("取り込みの実行は `completed` か `superseded` であり、記録していないバッチと `superseded` の完了を受け付けない。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:ingestion_run_closed` である。")
model IngestionRunClosedError is ProblemDetails;


@doc("報告した項目の数が、記録したバッチの項目の数の和と一致しない。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:ingestion_run_incomplete` である。")
model IngestionRunIncompleteError is ProblemDetails;


@doc("同じ ID で記録したバッチと項目が異なる。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:batch_conflict` である。")
model BatchConflictError is ProblemDetails;

}
