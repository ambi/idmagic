namespace IdMagic.Contract {

@doc("ジョブの保存先が構成されていないため、エクスポートの操作を実行できなかった。RFC 9457 の Problem Details で、type は urn:idmagic:error:jobs_unavailable である。構成を修正した後に再試行できるため503を返す。")
model JobsUnavailableError is ProblemDetails;

@doc("属性値の直和型の判別子。Tenancy モジュールが所有する定義を、公開契約として写したもの。")
enum AttributeType {
  String: "string",
  Number: "number",
  Boolean: "boolean",
  Date: "date",
  StringArray: "string_array",
}


@doc("User の運用上の状態。")
enum UserStatus {
  Active: "active",
  Disabled: "disabled",
  PendingDeletion: "pending_deletion",
  Deleted: "deleted",
}


@doc("次のサインインでユーザーに強制するアクション。")
enum RequiredAction {
  UpdatePassword: "update_password",
  VerifyEmail: "verify_email",
  ConfigureTotp: "configure_totp",
  UpdateProfile: "update_profile",
  TermsAndConditions: "terms_and_conditions",
}


@doc("Group のメンバーシップの管理の方法。作成後は変えられない。")
enum GroupMembershipType {
  manual: "manual",
  dynamic: "dynamic",
}


@doc("Group の成員の種類。`user` は人の Group、`agent` はエージェントの Group で、作成時にだけ選べる（REQ-IDMANAGEMENT-117）。")
enum GroupMemberType {
  user: "user",
  agent: "agent",
}


@doc("GroupMember を作った唯一の経路。CSV では読み取り専用である。メンバーシップの行は `membership_state` で望むメンバーシップを示し、既存のものを変換することはないので、`dynamic_rule` のメンバーシップは、ローカルのファイルが解除したり所有者を付け替えたりせず、拒否する。")
enum GroupMembershipSource {
  manual: "manual",
  dynamic_rule: "dynamic_rule",
}

@doc("テナントに属するロールの束の集約。`roles` をすべてのメンバーの User に一度に与える。`id` は生成した変わらない識別子、`name` はテナントの中で一意な編集できるラベルである。CSV の行はまず `id` で対象を解決し、なければ `name` を使うので、既知の `id` と別の Group が保持する `name` の両方を含む行は、解決せずに拒否する。`email` は連絡先のアドレスで認証には使わず、`attributes` はテナントの TenantGroupAttributeSchema に照らして検証するカスタム属性のまばらな集まりである。どちらも CSV で往復し、`attributes` は `custom:<key>` の列になる。削除は即時で取り消せない。Group には予約の状態がないので、CSV の行は目標の状態の列ではなく、明示的な `lifecycle_action` の列で削除を求める。")
model Group {
  @minLength(1)
  @maxLength(64)
  id: string;
  tenant_id: string = "default";
  @minLength(1)
  @maxLength(100)
  name: string;
  @maxLength(500)
  description?: string;
  @doc("グループの連絡先のメールアドレス。`User.email` と違い、認証や確認のフローはない。")
  @maxLength(254)
  email?: string;
  @doc("テナントの TenantGroupAttributeSchema に照らして検証するカスタム属性。")
  attributes?: Record<AttributeValue>;
  roles: string[];
  @doc("上流が所属を同期する Group。通常の更新で解除できない。")
  upstream_managed?: boolean;
  role_delegation?: GroupRoleDelegation;
  membership_type: GroupMembershipType = GroupMembershipType.manual;
  created_at: utcDateTime;
  updated_at?: utcDateTime;
}


@doc("Group の一つのカスタム属性の定義。User の UserAttributeDef と違い、Group には組み込みの OIDC や SCIM の一覧も、セルフサービスの編集も、クレームとしての公開もないので、型と必須かどうかだけを含む縮めた形である。")
model GroupAttributeDef {
  @minLength(1)
  key: string;
  @maxLength(100)
  label?: string;
  type: AttributeType;
  multi_valued: boolean = false;
  required: boolean = false;
}


@doc("一つの規則のバージョンに対する全体の再評価の状態。")
enum DynamicMembershipEvaluationStatus {
  queued: "queued",
  running: "running",
  succeeded: "succeeded",
  failed: "failed",
}


@doc("Agent の運用上の状態。`active` は通常どおり動き、`disabled` は元に戻せる一時停止、`killed` は一方向の終端の緊急停止である。`active` 以外では、フェイルクローズで新しいトークンを発行しない。")
enum AgentStatus {
  Active: "active",
  Disabled: "disabled",
  Killed: "killed",
}


@doc("Agent の自律性。`autonomous` は自ら動き、`supervised` は人の監督の下で動いて、人の承認を記録する発行の経路でだけトークンを得る（REQ-OAUTH2-050）。要否は `supervised` があることではなく `autonomous` がないことで決めるので、サーバーが認識しない値も承認を求める。")
enum AgentKind {
  Autonomous: "autonomous",
  Supervised: "supervised",
}


@doc("ロールの書き込みまたは業務ロールの委任を受け付けられない。空のロール名、テナントに定義のないロールの新しい割り当て（REQ-IDMANAGEMENT-116）、委任する定義のないロール、対象に新しく割り当てられない system_admin、自動所属への admin または system_admin の設定、現在のロールと式に一致しない委任が該当する。system_admin を追加できるのは制御面テナントの User とローカルの手動 Group だけである。既存の値は明示的な roles 更新で除ける。拒否した書き込みは同じリクエストのほかのフィールドも保存しない。RFC 9457 の Problem Details で type は urn:idmagic:error:invalid_role である。")
model InvalidRoleError is ProblemDetails;


@doc("求めた `preferred_username` は、テナントの別の User がすでに使っている。名前は前後の空白を除き Unicode の大文字と小文字の畳み込みをしてから比べるので、大文字と小文字だけが違う名前も衝突する。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:username_conflict` である。")
model UsernameConflictError is ProblemDetails;


@doc("求めた `email` は、テナントの削除されていない別の User がすでに使っている。アドレスは前後の空白を除き Unicode の大文字と小文字の畳み込みをしてから比べる。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:email_taken` である。")
model EmailTakenError is ProblemDetails;

@doc("`unique` と定義した属性に求めた値は、テナントの削除されていない別の User がすでに持っている。値は属性定義の比較規則で比べる。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:attribute_value_conflict` である。")
model AttributeValueConflictError is ProblemDetails;

@doc("メールアドレス変更の確認トークンが、存在しない、期限切れ、使用済み、または別の用途のものである。HTTP 410 の Problem Details として返し、`type` は `urn:idmagic:error:invalid_email_change_token` である。")
model InvalidEmailChangeTokenError is ProblemDetails;


@doc("求めた Group の `name` は、テナントの別の Group がすでに使っている。名前は前後の空白を除き Unicode の大文字と小文字の畳み込みをしてから比べる。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:group_name_conflict` である。")
model GroupNameConflictError is ProblemDetails;


@doc("求めた Agent の `name` は、テナントの別の Agent がすでに使っている。名前は前後の空白を除き Unicode の大文字と小文字の畳み込みをしてから比べる。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:agent_name_conflict` である。")
model AgentNameConflictError is ProblemDetails;


@doc("操作者が自身の User を削除しようとした。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:self_delete_forbidden` である。")
model SelfDeleteForbiddenError is ProblemDetails;


@doc("操作者が自身の User を無効にしようとした。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:self_disable_forbidden` である。")
model SelfDisableForbiddenError is ProblemDetails;


@doc("RestoreAdminUser の対象の User が `pending_deletion` の状態にない。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:not_pending_deletion` である。")
model UserNotPendingDeletionError is ProblemDetails;


@doc("DisableAdminUser または EnableAdminUser の対象の User が `pending_deletion` の状態にある。予定した削除を取り消せるのは RestoreAdminUser だけである。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:user_pending_deletion` である。")
model UserPendingDeletionError is ProblemDetails;


@doc("削除の猶予期間を過ぎてから RestoreAdminUser を呼んだ。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:restore_grace_expired` である。")
model RestoreGracePeriodExpiredError is ProblemDetails;


@doc("カスタム属性の値がテナントの属性のスキーマを満たさない。RFC 9457 の Problem Details で、`type` はグループの属性の拒否と同じコードの `urn:idmagic:error:invalid_attribute` であり、両者はエンドポイントで区別する。")
model InvalidUserAttributeError is ProblemDetails;


@doc("Group のカスタム属性の値が、テナントの Group の属性のスキーマ（TenantGroupAttributeSchema）を満たさない。RFC 9457 の Problem Details で、`type` はユーザーの属性の拒否と同じコードの `urn:idmagic:error:invalid_attribute` であり、両者はエンドポイントで区別する。")
model InvalidGroupAttributeError is ProblemDetails;


@doc("SetUserRequiredAction に、サーバーが知らない RequiredAction の値を与えた。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:invalid_required_action` である。")
model InvalidRequiredActionError is ProblemDetails;


@doc("Group の `name` が空である。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:group_name_required` である。")
model GroupNameRequiredError is ProblemDetails;


@doc("動的グループの規則（CEL の式）のコンパイルまたは検証に失敗した。未知の属性、真偽値でない結果、構文の誤りなどである。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:invalid_dynamic_group_rule` である。")
model InvalidDynamicGroupRuleError is ProblemDetails;


@doc("Agent の `name` が空である。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:agent_name_required` である。")
model AgentNameRequiredError is ProblemDetails;


@doc("所有者の指定が空か、`owner_user_id` と `owner_group_id` の両方を指定した。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:agent_owner_required` である。")
model AgentOwnerRequiredError is ProblemDetails;


@doc("指定した所有者が、テナントの `Active` な User にも、`Active` なメンバーのいる人の Group にも解決しない。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:agent_owner_not_found` である。")
model AgentOwnerNotFoundError is ProblemDetails;


@doc("リクエストの対象の Agent がこのテナントに存在しない。他のテナントの Agent は存在しないものとして扱い、同じように答える。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:agent_not_found` である。")
model AgentNotFoundError is ProblemDetails;


@doc("Agent は一方向の終端の操作で強制停止されているので、更新、無効化、有効化、再度の強制停止、削除、資格情報の付与のどれもできない。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:agent_killed` である。")
model AgentKilledError is ProblemDetails;


@doc("EnableAgent の対象の Agent の所有者が有効でない。User なら `Active` でなく、Group なら `Active` なメンバーがいない。先に所有者を稼働に戻すか、Agent を有効な所有者へ引き渡す。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:agent_owner_inactive` である。")
model AgentOwnerInactiveError is ProblemDetails;


@doc("指定した OAuth2Client は、テナントの別の Agent にすでに結び付いている。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:agent_client_already_bound` である。")
model AgentClientAlreadyBoundError is ProblemDetails;


@doc("指定した OAuth2Client の `token_endpoint_auth_method` が `private_key_jwt` でも `tls_client_auth` でもない。Agent の資格情報は、要求ごとに鍵の所有を証明できる方式に限り、共有シークレットと `none` のクライアントを結び付けない。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:agent_client_auth_method_not_allowed` である。")
model AgentClientAuthMethodNotAllowedError is ProblemDetails;


@doc("Agent の登録に `kind` がない。種類は、Agent が人の承認なしにトークンを得られるかを実行時に決めるので、デフォルト値で代えない。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:agent_kind_required` である。")
model AgentKindRequiredError is ProblemDetails;


@doc("`kind` が AgentKind の宣言する値でない。既知の値へ丸めると承認の要否を呼び出し元に代わって決めることになるので、丸めずに拒否する。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:invalid_agent_kind` である。")
model InvalidAgentKindError is ProblemDetails;


@doc("指定したメールアドレスの形式が正しくない。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:invalid_email` である。")
model InvalidEmailError is ProblemDetails;

@doc("利用者名が空である。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:invalid_username` である。")
model InvalidUsernameError is ProblemDetails;


@doc("指定した新しいメールアドレスが現在のものと同じである。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:email_unchanged` である。")
model EmailUnchangedError is ProblemDetails;

@doc("メールアドレス変更の確認メールを送信できなかった。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:email_delivery_unavailable` である。")
model EmailDeliveryUnavailableError is ProblemDetails;


@doc("リクエストが指定したエクスポートの列が、対象の許可リストにない。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:invalid_columns` である。")
model InvalidExportColumnsError is ProblemDetails;


@doc("指定した状態の絞り込み条件は、エクスポートの対象に許されていない。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:invalid_filter` である。")
model InvalidExportFilterError is ProblemDetails;


@doc("User の運用上のライフサイクルの属性。`status` が唯一の情報源で、状態の節の UserLifecycle の状態機械に一致する。以前の `disabled_at` と `deleted_at` は、`status` と `status_changed_at` に統合した。墓標は `status == deleted` である。")
model UserLifecycle {
  status: UserStatus = UserStatus.Active;
  @doc("現在の状態に達した時刻。詳細な遷移の履歴は監査イベントにある。")
  status_changed_at?: utcDateTime;
  last_login_at?: utcDateTime;
  password_changed_at?: utcDateTime;
  required_actions?: RequiredAction[];
}


@doc("一つの属性の値の直和型。`type` が示すフィールドだけを設定する。組み込みの OIDC の属性とテナント定義のカスタム属性が共有する。")
model AttributeValue {
  type: AttributeType;
  string?: string;
  number?: float64;
  boolean?: boolean;
  date?: plainDate;
  string_array?: string[];
}

@doc("IdP の正規のユーザーの集約。プロトコルのサブジェクトはこの id から射影し、プロフィールの拡張はまばらな `attributes` に保持する。")
model User {
  @minLength(1)
  id: string;
  tenant_id: string = "default";
  @minLength(1)
  @maxLength(100)
  preferred_username: string;
  password_hash?: string;
  @maxLength(200)
  name?: string;
  @maxLength(100)
  given_name?: string;
  @maxLength(100)
  family_name?: string;
  @maxLength(254)
  email?: string;
  email_verified: boolean = false;
  mfa_enrolled: boolean = false;
  roles: string[] = #[];
  lifecycle: UserLifecycle;
  attributes?: Record<AttributeValue>;
  created_at: utcDateTime;
  updated_at: utcDateTime;
}


@doc("管理者がユーザーを作成する JSON のリクエスト。初期パスワードには Authentication モジュールの PasswordPolicy を適用する。")
model AdminUserCreateRequest {
  @minLength(1)
  @maxLength(100)
  preferred_username: string;
  password: string;
  @maxLength(200)
  name?: string;
  @maxLength(254)
  email?: string;
  email_verified: boolean = false;
  roles: string[] = #[];
}


@doc("管理者がユーザーの変更可能なプロフィールとロールを更新する JSON のリクエスト。`id` と `password_hash` は変えない。")
model AdminUserUpdateRequest {
  @minLength(1)
  @maxLength(100)
  preferred_username?: string;
  @maxLength(200)
  name?: string;
  @maxLength(200)
  given_name?: string;
  @maxLength(200)
  family_name?: string;
  @maxLength(254)
  email?: string;
  email_verified?: boolean;
  roles?: string[];
  @doc("あれば属性の集まり全体を置き換え、テナントの TenantUserAttributeSchema に照らして検証する。セルフサービスの UpdateUserProfile と違い、管理者はエンドユーザーが編集できない属性も設定できる。")
  attributes?: Record<AttributeValue>;
}


@doc("管理 API のユーザーの一覧。削除したものを除き、`query` と `status` に左右されない、テナントのユーザーの正確な総数とともに返す。")
model AdminUserListResponse {
  users: AdminUserResponse[];
  @doc("ライフサイクルの状態が `deleted` でない、テナントの User の正確な数。`query` と `status` に左右されない。")
  total_users?: int64;
}


@doc("管理 API でのユーザーの表現。`password_hash` は意図して契約に含めない。")
model AdminUserResponse {
  id: string;
  preferred_username: string;
  name?: string;
  given_name?: string;
  family_name?: string;
  email?: string;
  email_verified: boolean;
  mfa_enrolled: boolean;
  roles: string[] | null;
  @doc("一覧取得で `include_effective_roles=true` を指定した場合に返す、認可で用いる実効ロール。")
  effective_roles?: string[];
  status: UserStatus;
  attributes?: Record<AttributeValue>;
  @doc("次のサインインで強制するアクション。")
  required_actions?: RequiredAction[];
  @doc("認証が最後に完了した時刻。")
  last_login_at?: utcDateTime;
  @doc("パスワードを最後に変更した時刻。")
  password_changed_at?: utcDateTime;
  @doc("ユーザーを無効にした時刻を保持する旧世代のフィールド。`User.lifecycle.status` と `status_changed_at` が唯一の情報源で、このフィールドは現在のレスポンスの後方互換のためだけに残る。この移行の範囲外の、個別の整理が必要な既存の隙間である。")
  disabled_at?: utcDateTime;
  @doc("削除猶予に入った時刻。")
  pending_deletion_at?: utcDateTime;
  @doc("削除猶予が終わり、完全削除の対象となる時刻。")
  purge_after?: utcDateTime;
  created_at: utcDateTime;
  @doc("作成時は `created_at` と等しく、以降は管理操作のたびに更新する。")
  updated_at: utcDateTime;
  @doc("SCIM で取り込んだときのソース。")
  scim_source?: string;
}


@doc("SetUserRequiredAction の JSON のリクエスト。`action` は RequiredAction の列挙の送受信の値である。")
model AdminRequiredActionRequest {
  action: RequiredAction;
}


@doc("`/api/account/profile` が返すもの（セルフサービス）で、呼び出したユーザー自身の表示用の射影である。`attributes` は自身について読んでよいもの（`self_readable` または `claim_exposed`）だけを含み、`editable_attributes` は `editable_by_user=true` の定義を並べ、UI はそれでフォームを描画する。")
model AccountProfileResponse {
  id: string;
  preferred_username: string;
  name?: string;
  given_name?: string;
  family_name?: string;
  email?: string;
  email_verified: boolean;
  mfa_enrolled: boolean;
  status: UserStatus;
  attributes: Record<AttributeValue>;
  @doc("本人が参照できる属性の定義。")
  readable_attributes: UserAttributeDef[];
  editable_attributes: UserAttributeDef[];
}


@doc("セルフサービスのプロフィールの更新のリクエスト。表示名と、`editable_by_user=true` の印を付けた属性だけを受け付ける。`attributes` はキーごとにマージし、指定したキーは作成または更新して、それ以外は変えない。管理者が管理する属性（状態、ロール、組織）には届かない。")
model AccountProfileUpdateRequest {
  name?: string;
  given_name?: string;
  family_name?: string;
  attributes?: Record<AttributeValue>;
}


@doc("CSV のユーザーのインポートのエンドポイントが、プレビューまたは適用を受け付けたときに返すもの。ジョブは非同期に動くので、進捗と結果は `id` で GetAdminUserImport を問い合わせる。")
model UserImportJobRef {
  @doc("ジョブの id。GetAdminUserImport の問い合わせと、プレビューからの適用の開始に使う。")
  id: string;
  @doc("Jobs モジュールのライフサイクルによるジョブの状態。")
  status: string;
  mode: UserImportMode;
}


@doc("CSV のユーザーのインポートのジョブの公開の表示。プレビューは副作用がなく、適用は同じテナントの成功したプレビューに `source_sha256` で結び付く。行のエラーは列と安定したコードを示し、値は示さない。パスワードもハッシュも読まず、保存しない。")
model UserImportJob {
  @doc("ジョブの id。")
  id: string;
  @doc("Jobs モジュールのライフサイクルによるジョブの状態。")
  status: string;
  mode: UserImportMode;
  @doc("ジョブが生成した件数とダイジェスト。ジョブが実行されるまでは省く。")
  result?: UserImportResult;
  @doc("行のエラーの一ページ。標準のカーソルのヘッダーでページングする。ジョブの実行中は空である。")
  errors?: UserImportRowError[];
}


@doc("完了した CSV のユーザーのインポートのジョブが生成した件数とダイジェスト。")
model UserImportResult {
  @doc("アップロードした CSV の SHA-256。適用は、同じダイジェストのプレビューを指定しなければならない。")
  source_sha256: string;
  @doc("適用の場合、開始の元になったプレビューのジョブ。")
  preview_job_id?: string;
  total_rows: int64;
  created_rows: int64;
  updated_rows: int64;
  unchanged_rows: int64;
  @doc("古いクライアントのための互換のフィールドで、created_rows + updated_rows + unchanged_rows である。新しいクライアントは操作ごとの件数を使う。")
  accepted_rows?: int64;
  rejected_rows: int64;
  @doc("ジョブがエラーの成果物を生成したときの、保存したその成果物への参照。")
  error_artifact_ref?: string;
  @doc("保存したエラーの成果物の SHA-256。")
  error_artifact_sha256?: string;
  @doc("このページに含まれる数ではなく、ジョブが生成した行のエラーの総数。")
  error_total: int64;
}


@doc("一つの CSV の行に対する、安全な検証または適用のエラー。値は返さず、列の名前と安定したコードだけを返す。制御面テナントの外で `roles` の列が予約済みのロール `system_admin` を新たに加える行は、プレビューでも適用時の再計画でも、その列の `invalid_roles` で拒否する。対象がすでに保持する値を送り直すだけの行は `unchanged` のままである。")
model UserImportRowError {
  row: int64;
  column?: string;
  code: string;
}


@doc("CSV のユーザーのインポートのジョブの段階。プレビューは読み取り専用の計画で、適用は成功したプレビューのペイロードを現在の状態に対して計画し直して適用する。")
enum UserImportMode {
  dry_run: "dry_run",
  preview: "preview",
  apply: "apply",
}


@doc("User と Group を問わず、すべての CSV のエクスポートとインポートが共有する設定可能な安全のポリシー。デフォルトは、データ行 100,000 行、ファイルあたり 64 MiB、フィールドあたり 64 KiB である。成功したエクスポートは常に同じポリシーの内に収まるので、そのままプレビューできる。上限はテナントの容量を表すものではなく、一つの非同期の成果物に対する運用上の境界である。")
model CsvTransferPolicy {
  max_rows: int64;
  max_bytes: int64;
  max_field_bytes: int64;
}


@doc("Group の CSV が作成または更新のほかに求める行の操作。書き込み専用の列で、Group のエクスポートは常に空で書き出すので、編集していないエクスポートを再び適用すると、すべての行を変更なしとして計画する。語彙は閉じており、Group には予約の状態がないので値は `delete` だけで、未知の値は既知の値へ丸めずに行を拒否する。")
enum GroupCsvLifecycleAction {
  delete: "delete",
}


@doc("CSV のグループのインポートのエンドポイントが、プレビューまたは適用を受け付けたときに返すもの。ジョブは非同期に動くので、進捗と結果は `id` で GetAdminGroupImport を問い合わせる。")
model GroupImportJobRef {
  @doc("ジョブの id。GetAdminGroupImport の問い合わせと、プレビューからの適用の開始に使う。")
  id: string;
  @doc("Jobs モジュールのライフサイクルによるジョブの状態。")
  status: string;
  mode: GroupImportMode;
}


@doc("CSV のグループのインポートのジョブの公開の表示。プレビューは副作用がなく、適用は同じテナントの成功したプレビューに `source_sha256` で結び付く。行のエラーは列と安定したコードを示し、値は示さない。")
model GroupImportJob {
  @doc("ジョブの id。")
  id: string;
  @doc("Jobs モジュールのライフサイクルによるジョブの状態。")
  status: string;
  mode: GroupImportMode;
  @doc("ジョブが生成した件数とダイジェスト。ジョブが実行されるまでは省く。")
  result?: GroupImportResult;
  @doc("行のエラーの一ページ。標準のカーソルのヘッダーでページングする。ジョブの実行中は空である。")
  errors?: GroupImportRowError[];
}


@doc("完了した CSV のグループのインポートのジョブが生成した件数とダイジェスト。削除は取り消せず、Group のすべてのメンバーシップへ連鎖するので、`deleted_rows` と `deleted_memberships` はほかの操作とは別に報告する。")
model GroupImportResult {
  @doc("アップロードした CSV の SHA-256。適用は、同じダイジェストのプレビューを指定しなければならない。")
  source_sha256: string;
  @doc("適用の場合、開始の元になったプレビューのジョブ。")
  preview_job_id?: string;
  total_rows: int64;
  created_rows: int64;
  updated_rows: int64;
  unchanged_rows: int64;
  @doc("Group の削除を求める行、または削除した行の数。")
  deleted_rows: int64;
  @doc("それらの削除が解除するメンバーシップの数。CSV の行ではなく、削除にともなう連鎖を数える。")
  deleted_memberships: int64;
  rejected_rows: int64;
  @doc("ジョブがエラーの成果物を生成したときの、保存したその成果物への参照。")
  error_artifact_ref?: string;
  @doc("保存したエラーの成果物の SHA-256。")
  error_artifact_sha256?: string;
  @doc("このページに含まれる数ではなく、ジョブが生成した行のエラーの総数。")
  error_total: int64;
}


@doc("一つの CSV のグループの行に対する、安全な検証または適用のエラー。値は返さず、列の名前と安定したコードだけを返す。制御面テナントの外で `roles` の列が予約済みのロール `system_admin` を新たに加える行は、プレビューでも適用時の再計画でも、その列の `invalid_roles` で拒否する。対象がすでに保持する値を送り直すだけの行は `unchanged` のままである。")
model GroupImportRowError {
  row: int64;
  column?: string;
  code: string;
}


@doc("CSV のグループのインポートのジョブの段階。プレビューは読み取り専用の計画で、適用は成功したプレビューのペイロードを現在の状態に対して計画し直して適用する。")
enum GroupImportMode {
  preview: "preview",
  apply: "apply",
}


@doc("Group の CSV の行が、一つの User についてグループに保持させたいメンバーシップ。メンバーシップの書式の唯一の変更の意図であり、語彙は閉じている。`present` はグループがまだ User を保持していなければ加え、`absent` はグループが保持している手動のメンバーシップを解除し、グループがすでに一致していればどちらも何もしない。空のセルと未知の値は、既知の値へ丸めずにそれぞれ行を拒否する。どちらへ丸めても、ファイルが下していない追加か削除かの判断をすることになるためである。メンバーシップのエクスポートはすべての行に `present` を書き出すので、編集していないエクスポートを再び適用すると、すべての行を変更なしとして計画する。ファイルが指定しない User には触れない。これは完全な権威のある同期ではないので、エクスポートを複数のファイルに分けても一括の削除にはならない。")
enum GroupMembershipCsvState {
  present: "present",
  absent: "absent",
}


@doc("CSV のグループのメンバーシップのインポートのエンドポイントが、プレビューまたは適用を受け付けたときに返すもの。ジョブは非同期に動くので、進捗と結果は `id` で GetAdminGroupMemberImport を問い合わせる。ジョブはパスで指定した一つのグループに結び付き、どちらのエンドポイントも別のグループに属するジョブを拒否する。")
model GroupMembershipImportJobRef {
  @doc("ジョブの id。GetAdminGroupMemberImport の問い合わせと、プレビューからの適用の開始に使う。")
  id: string;
  @doc("Jobs モジュールのライフサイクルによるジョブの状態。")
  status: string;
  mode: GroupMembershipImportMode;
}


@doc("CSV のグループのメンバーシップのインポートのジョブの公開の表示。プレビューは副作用がなく、適用は同じテナントと同じグループの成功したプレビューに `source_sha256` で結び付く。行のエラーは列と安定したコードを示し、値は示さない。")
model GroupMembershipImportJob {
  @doc("ジョブの id。")
  id: string;
  @doc("Jobs モジュールのライフサイクルによるジョブの状態。")
  status: string;
  mode: GroupMembershipImportMode;
  @doc("ジョブが生成した件数とダイジェスト。ジョブが実行されるまでは省く。")
  result?: GroupMembershipImportResult;
  @doc("行のエラーの一ページ。標準のカーソルのヘッダーでページングする。ジョブの実行中は空である。")
  errors?: GroupMembershipImportRowError[];
}


@doc("完了した CSV のグループのメンバーシップのインポートのジョブが生成した件数とダイジェスト。メンバーシップの解除はその User の有効ロールから Group のロールを外すので、`removed_rows` はほかの操作とは別に報告する。")
model GroupMembershipImportResult {
  @doc("アップロードした CSV の SHA-256。適用は、同じダイジェストのプレビューを指定しなければならない。")
  source_sha256: string;
  @doc("適用の場合、開始の元になったプレビューのジョブ。")
  preview_job_id?: string;
  @doc("このジョブのすべての行が限られる Group。リクエストのパスから得る。")
  group_id: string;
  total_rows: int64;
  @doc("グループが保持していないメンバーシップの追加を求める行、または追加した行の数。")
  added_rows: int64;
  @doc("グループが保持している手動のメンバーシップの解除を求める行、または解除した行の数。")
  removed_rows: int64;
  @doc("求めるメンバーシップにすでに一致している行の数。編集していないエクスポートはすべてこれになる。")
  unchanged_rows: int64;
  rejected_rows: int64;
  @doc("ジョブがエラーの成果物を生成したときの、保存したその成果物への参照。")
  error_artifact_ref?: string;
  @doc("保存したエラーの成果物の SHA-256。")
  error_artifact_sha256?: string;
  @doc("このページに含まれる数ではなく、ジョブが生成した行のエラーの総数。")
  error_total: int64;
}


@doc("一つの CSV のグループのメンバーシップの行に対する、安全な検証または適用のエラー。値は返さず、列の名前と安定したコードだけを返す。動的な対象の Group のような、ファイル全体に当てはまる拒否は、行のない一つのエラーとして報告する。")
model GroupMembershipImportRowError {
  row: int64;
  column?: string;
  code: string;
}


@doc("CSV のグループのメンバーシップのインポートのジョブの段階。プレビューは読み取り専用の計画で、適用は成功したプレビューのペイロードを現在のメンバーシップに対して計画し直して適用する。")
enum GroupMembershipImportMode {
  preview: "preview",
  apply: "apply",
}


@doc("CSV のエクスポートの対象のリソースの種類。列の定義は種類ごとの許可リストの中で閉じているので、レビューしていない属性が勝手に出ていくことはない。")
enum DataExportTargetKind {
  user: "user",
  group: "group",
  group_membership: "group_membership",
}


@doc("エクスポートの出力の形式。最初は CSV（RFC 4180）だけである。")
enum DataExportFormat {
  csv: "csv",
}


@doc("DataExportLifecycle に一致する、リソースのエクスポートのジョブの状態。`succeeded` は保持期限内であることを、`expired` は保持期限を過ぎてダウンロードできないことを意味する。`expired` は参照時に導く状態であり、ファイル本体の削除完了を意味しない。")
enum DataExportStatus {
  queued: "queued",
  running: "running",
  succeeded: "succeeded",
  failed: "failed",
  canceled: "canceled",
  expired: "expired",
}


@doc("エクスポートの種類ごとの許可リストの一つの列。`key` は安定した機械名で、CSV のヘッダーでもある。`label` は表示のためだけのもので、`pii` は個人情報を含むかどうかを示す。User の許可リストは、13 の組み込みのコアの列と、`attr:<key>`（OIDC の profile、phone、address のクレームと SCIM の enterprise の組織の属性から取った、すべてのテナントが共有する 27 の組み込みの拡張属性）と、`custom:<key>`（有効な TenantUserAttributeSchema からテナントごとに解決するテナント定義の属性）からなる。Group の許可リストは、インポートと互換の列（`id`、`name`、`description`、`email`、`membership_type`、`roles`、`dynamic_rule_expression`、`dynamic_rule_enabled`、`lifecycle_action`、`created_at`、`updated_at`）と、`custom:<key>`（TenantGroupAttributeSchema からテナントごとに解決するテナント定義の属性）からなる。Group には合わせる組み込みの属性の一覧がないので、`attr:<key>` に当たるものはない。編集していない Group のエクスポートは、そのままプレビューできる。`password_hash`、シークレット、トークン、リカバリーコード、MFA のシークレットのような機微な値は、どの許可リストにもない。")
model DataExportColumn {
  key: string;
  label: string;
  pii: boolean = false;
}


@doc("エクスポートを開始する入力。対象の種類はエンドポイントのパスから決まるので、ボディには含まない。出力の形式、列の選択（許可リストの部分集合）、一覧の画面から引き継いだ絞り込み条件を含む。許可リストの外の列のキーは拒否する。")
model DataExportRequest {
  format: DataExportFormat = DataExportFormat.csv;
  columns: string[];
  filter?: Record<string>;
}


@doc("リソースのエクスポートのジョブの公開の表示で、監査できる記録を兼ねる。CSV そのものも個人情報の値も含まず、対象の種類、選んだ列のキー、件数、バイト数、状態、有効期限、依頼者だけを含む。")
model DataExportJob {
  id: string;
  status: DataExportStatus;
  target: DataExportTargetKind;
  format: DataExportFormat;
  requested_columns: string[];
  filename?: string;
  total_rows?: int64;
  byte_size?: int64;
  error_code?: string;
  requested_by: string;
  created_at: utcDateTime;
  completed_at?: utcDateTime;
  expires_at?: utcDateTime;
  downloadable: boolean = false;
}


@doc("ダウンロードで返す完成したエクスポートのファイル。`content` は CSV そのもので個人情報を含みうるので、認可された管理者にだけ、成功してまだ期限切れでないジョブについてだけ、`Content-Disposition: attachment` で返す。")
model DataExportFile {
  filename: string;
  content_type: string;
  byte_size: int64;
  content: string;
}


@doc("エクスポートが失敗した理由。値は返さず、安定したコードだけを返す。")
model DataExportError {
  code: string;
}

@doc("指定した種類、Group、テナントにエクスポートが見つからない。HTTP 404 の Problem Details で、`type` は `urn:idmagic:error:data_export_not_found` である。")
model DataExportNotFoundError is ProblemDetails;

@doc("エクスポートが成功していない、保持期限を過ぎた、または成果物の整合性が失われた。HTTP 409 の Problem Details で、`type` は `urn:idmagic:error:data_export_not_downloadable` である。")
model DataExportNotDownloadableError is ProblemDetails;

@doc("エクスポートがすでに終了しており、取り消せない。HTTP 409 の Problem Details で、`type` は `urn:idmagic:error:data_export_not_cancelable` である。")
model DataExportNotCancelableError is ProblemDetails;


@doc("管理者がリソースのエクスポートを求め、ジョブを受け付けた。CSV の値は含まず、対象の種類、選んだ列のキー、依頼者だけを含む。")
model DataExportRequested {
  occurredAt: utcDateTime;
  tenantId: string;
  actorUserId: string;
  exportId: string;
  target: DataExportTargetKind;
  requestedColumns: string[];
}


@doc("ワーカーがリソースのエクスポートの生成を始めた。")
model DataExportStarted {
  occurredAt: utcDateTime;
  tenantId: string;
  exportId: string;
  target: DataExportTargetKind;
}


@doc("リソースのエクスポートの生成が終わり、ファイルをダウンロードできるようになった。記録するのは行数とバイト数だけで、値は記録しない。")
model DataExportSucceeded {
  occurredAt: utcDateTime;
  tenantId: string;
  exportId: string;
  target: DataExportTargetKind;
  totalRows: int64;
  byteSize: int64;
}


@doc("リソースのエクスポートの生成が失敗し、不完全なファイルはダウンロードできないまま終わった。")
model DataExportFailed {
  occurredAt: utcDateTime;
  tenantId: string;
  exportId: string;
  target: DataExportTargetKind;
  errorCode: string;
}


@doc("管理者が、終わる前のリソースのエクスポートを取り消した。")
model DataExportCanceled {
  occurredAt: utcDateTime;
  tenantId: string;
  actorUserId: string;
  exportId: string;
}


@doc("管理者が、完成したエクスポートのファイルをダウンロードした。個人情報を一括で取り出す高リスクの操作として監査証跡に残す。")
model DataExportDownloaded {
  occurredAt: utcDateTime;
  tenantId: string;
  actorUserId: string;
  exportId: string;
  target: DataExportTargetKind;
}


@doc("エンドユーザーのアカウントポータルのホームである `/api/account/summary` が返すもの。呼び出したユーザー自身のアカウントの概要で、管理シェルの AccountContext（`/api/auth/account`）とは別の契約である。ロールは含まず、ポータルのホームの概要カードのために、最後のサインイン、パスワードの変更時刻、MFA の状態、未処理の必須のアクションを返す。")
model AccountSummary {
  id: string;
  preferred_username: string;
  name?: string;
  email?: string;
  email_verified: boolean;
  mfa_enrolled: boolean;
  status: UserStatus;
  last_login_at?: utcDateTime;
  password_changed_at?: utcDateTime;
  required_actions: RequiredAction[];
}


@doc("主たるメールアドレスの変更を申し出るリクエスト（セルフサービス）。新しいアドレスへ確認のリンクを送るだけで、ConfirmEmailChange が完了するまで `User.email` は変わらない。")
model AccountEmailChangeRequest {
  new_email: string;
}


@doc("新しいアドレスへ送った一回限りのリンクを確認するリクエスト（セルフサービス）。トークンそのものが新しいアドレスの所有の証明なので、パスワードリセットと同じ考え方で、認証済みのセッションは不要である。")
model AccountEmailChangeConfirm {
  @minLength(1)
  token: string;
}


@doc("エンドユーザーによる自身の個人データのエクスポート（GDPR 第 15 条、アクセス権）。現段階では同期的に生成し、現在の API から得られるプロフィールと接続済みのアプリケーション（同意）を集める。")
model AccountDataExport {
  exported_at: utcDateTime;
  profile: AccountProfileResponse;
  consents: AccountDataExportConsent[];
}

@doc("本人のデータエクスポートに含む同意の記録。表示用のクライアント名を解決する同意一覧とは異なり、保存された同意のクライアント ID、スコープ、状態と時刻を返す。")
model AccountDataExportConsent {
  client_id: string;
  scopes: string[];
  state: ConsentState;
  granted_at: utcDateTime;
  expires_at: utcDateTime;
}


@doc("User と Group のメンバーシップの関係。`group_id` と `user_id` で一意である。CSV のメンバーシップの行はまず `user_id` で User を解決し、なければ `preferred_username` を使うので、既知の `user_id` と別の User が保持するユーザー名の両方を含む行は、解決せずに拒否する。そこでは `source` と `created_at` は読み取り専用である。")
model GroupMember {
  group_id: string;
  user_id: string;
  source: GroupMembershipSource = GroupMembershipSource.manual;
  @doc("`dynamic_rule` のとき、評価した `DynamicGroupRule.version`。")
  rule_version?: int64;
  created_at: utcDateTime;
}


@doc("動的な Group と一対一に組になる制限付きの CEL の規則。式は真偽値を返し、未知の属性、許可する集合の外の関数、大きすぎる式は、いずれも保存できない。")
model DynamicGroupRule {
  group_id: string;
  tenant_id: string;
  @minLength(1)
  @maxLength(4096)
  expression: string;
  enabled: boolean = false;
  version: int64;
  referenced_attributes: string[];
  created_at: utcDateTime;
  updated_at: utcDateTime;
}


@doc("規則のバージョンの全体の再評価と、それが変えたメンバーシップの、監査できる結果。")
model DynamicMembershipEvaluation {
  id: string;
  tenant_id: string;
  group_id: string;
  rule_version: int64;
  job_id?: string;
  status: DynamicMembershipEvaluationStatus;
  added_count: int64 = 0;
  removed_count: int64 = 0;
  unchanged_count: int64 = 0;
  error_count: int64 = 0;
  created_at: utcDateTime;
  completed_at?: utcDateTime;
}


@doc("CEL の規則を作成または更新する入力。")
model DynamicGroupRuleRequest {
  @minLength(1)
  @maxLength(4096)
  expression: string;
}


@doc("保存していない CEL を最大 100 のユーザーに対して読み取り専用でプレビューするための入力。")
model DynamicGroupPreviewRequest {
  expression: string;
  user_ids: string[];
}


@doc("User ごとに、規則が一致したかどうかと、それが現在のメンバーシップとどう違うか。属性値は含まない。")
model DynamicGroupPreviewResult {
  user_id: string;
  matched: boolean;
  change: string;
  error_code?: string;
}


@doc("管理者がグループを作成する JSON のリクエスト。")
model GroupCreateRequest {
  @minLength(1)
  @maxLength(100)
  name: string;
  @maxLength(500)
  description?: string;
  @maxLength(254)
  email?: string;
  attributes?: Record<AttributeValue>;
  roles?: string[];
  @doc("省くと `user`。`agent` の Group はロール、動的な規則を持てない。")
  member_type?: GroupMemberType;
  membership_type?: GroupMembershipType;
  dynamic_rule?: DynamicGroupRuleRequest;
}


@doc("管理者がグループの名前、説明、メールアドレス、属性、またはロールを更新する JSON のリクエスト。省いたフィールドは現在の値を保つ。")
model GroupUpdateRequest {
  @minLength(1)
  @maxLength(100)
  name?: string;
  @maxLength(500)
  description?: string;
  @maxLength(254)
  email?: string;
  attributes?: Record<AttributeValue>;
  roles?: string[];
}


@doc("グループの表現。管理 UI の一覧と詳細の表示は同じ表現を返す。")
model GroupSummaryResponse {
  id: string;
  tenant_id: string;
  name: string;
  description?: string;
  email?: string;
  attributes?: Record<AttributeValue>;
  roles: string[] | null;
  member_count: int64;
  member_type: GroupMemberType;
  membership_type: GroupMembershipType;
  dynamic_rule?: DynamicGroupRule;
  upstream_managed?: boolean;
  @doc("SCIM で取り込んだときのソース。")
  scim_source?: string;
  role_delegation?: GroupRoleDelegation;
  created_at: utcDateTime;
  updated_at?: utcDateTime;
}

@doc("本人が編集できない属性を指定した。型は urn:idmagic:error:attribute_not_editable。")
model AttributeNotEditableError is ProblemDetails;

@doc("動的な Group の所属を手動で変更しようとした。型は urn:idmagic:error:dynamic_membership_managed_by_rule。")
model DynamicMembershipManagedByRuleError is ProblemDetails;


@doc("管理 API のグループの一覧。")
model GroupListResponse {
  groups: GroupSummaryResponse[];
}


@doc("グループのメンバーの表現。")
model GroupMemberResponse {
  user_id: string;
  preferred_username: string;

  @doc("メンバーになった経路。手で加えたか、動的グループの規則による。")
  source: GroupMembershipSource;

  @doc("規則によるメンバーのとき、そのメンバーを決めた規則のバージョン。手で加えたメンバーでは省く。")
  rule_version?: int64;

  created_at: utcDateTime;
}


@doc("エージェントの Group の成員である Agent の表現。")
model GroupAgentMemberResponse {
  agent_id: string;
  name: string;
  status: string;
  created_at: utcDateTime;
}


@doc("Group の成員の種類が合わない。人の Group へ Agent を、エージェントの Group へ User を追加しようとしたか、エージェントの Group にロール、動的な規則、上流の管理を指定した。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:group_member_type_mismatch` である。")
model GroupMemberTypeMismatchError is ProblemDetails;


@doc("ユーザーの詳細の表示のような画面からメンバーシップを作るときに、`group_id` を指定する任意のリクエストボディ。")
model GroupAddMemberRequest {
  group_id: string;
}


@doc("指定した User が属するグループと、認可で用いる実効ロールの付与元。")
model UserGroupsResponse {
  groups: GroupSummaryResponse[];
  @doc("`user.roles`。")
  direct_roles: string[];
  @doc("属するグループから継承したロールの和集合。")
  group_roles: string[];
  @doc("`direct_roles` と `group_roles` の和集合。")
  effective_roles: string[];
  @doc("実効ロールごとの付与元。ロール名の昇順に並ぶ。")
  role_sources: RoleAssignmentSource[];
}

model RoleAssignmentSource {
  role: string;
  direct: boolean;
  @doc("ロールを付与するグループを名前と ID の昇順に並べた先頭の三つ。")
  groups: RoleSourceGroup[];
  @doc("`groups` に収まらなかったグループの件数。")
  additional_group_count: int64;
}

model RoleSourceGroup {
  id: string;
  name: string;
}

@doc("テナントが User と Group に割り当てられるロールの定義（REQ-IDMANAGEMENT-112）。`built_in` の定義（`admin` と `system_admin`）は製品が持ち、更新と削除はできない。名前は作成後に変わらない。")
model RoleDefinition {
  @doc("定義の識別子。組み込みの定義では `builtin:` に名前を続けた固定の値である。")
  id: string;
  @doc("User と Group の `roles` に保存し、`roles` クレームに載る名前。")
  name: string;
  @doc("ロールの意味。説明のない定義では空文字列である。")
  description: string;
  built_in: boolean;
  created_at: utcDateTime;
  updated_at: utcDateTime;
}

model RoleDefinitionListResponse {
  @doc("組み込みの定義とテナントの定義を名前の昇順に並べたもの。")
  roles: RoleDefinition[];
}

@doc("ロールの定義の作成。`name` は前後の空白を除いた後、英字、数字と記号 ``:!#$%&'()*+,-./;<=>?@[]^_`{|}~`` だけからなり、`.` で始まらない 1 文字以上 120 文字以下でなければならない。")
model RoleDefinitionCreateRequest {
  @minLength(1)
  @maxLength(120)
  name: string;
  @maxLength(500)
  description?: string;
}

@doc("ロールの定義の説明の更新。名前は変えられない。")
model RoleDefinitionUpdateRequest {
  @maxLength(500)
  description: string;
}

@doc("ロールの定義の名前が規則に合わないか、説明が 500 文字を超える。RFC 9457 の Problem Details で type は urn:idmagic:error:invalid_role_definition である。")
model InvalidRoleDefinitionError is ProblemDetails;

@doc("大文字と小文字を区別せずに比べて同じ名前のロールの定義がすでにある。RFC 9457 の Problem Details で type は urn:idmagic:error:role_definition_conflict である。")
model RoleDefinitionConflictError is ProblemDetails;

@doc("テナントのロールの定義が、組み込みの二つを含めて上限の 1000 件に達している。RFC 9457 の Problem Details で type は urn:idmagic:error:role_definition_limit_exceeded である。")
model RoleDefinitionLimitExceededError is ProblemDetails;

@doc("組み込みのロールの定義は更新も削除もできない。RFC 9457 の Problem Details で type は urn:idmagic:error:role_definition_built_in である。")
model RoleDefinitionBuiltInError is ProblemDetails;

@doc("削除されていない User または Group がそのロールを持つので、定義を削除できない。先に割り当てを外す。RFC 9457 の Problem Details で type は urn:idmagic:error:role_definition_in_use である。")
model RoleDefinitionInUseError is ProblemDetails;

@doc("指定したロールの定義がテナントにない。RFC 9457 の Problem Details で type は urn:idmagic:error:role_definition_not_found である。")
model RoleDefinitionNotFoundError is ProblemDetails;

@doc("管理者がロールの定義を作成した。")
model RoleDefinitionCreated {
  occurredAt: utcDateTime;
  tenantId: string;
  actorUserId: string;
  roleDefinitionId: string;
  name: string;
}

@doc("管理者がロールの定義の説明を更新した。")
model RoleDefinitionUpdated {
  occurredAt: utcDateTime;
  tenantId: string;
  actorUserId: string;
  roleDefinitionId: string;
  name: string;
  changedFields: string[];
}

@doc("管理者がロールの定義を削除した。")
model RoleDefinitionDeleted {
  occurredAt: utcDateTime;
  tenantId: string;
  actorUserId: string;
  roleDefinitionId: string;
  name: string;
}


@doc("テナントに属する、人でない ID の主体。Agent は自身の資格情報を保持せず、AgentCredentialBinding が結び付ける OAuth2Client を通じてトークンを得る。`owner_user_id` か `owner_group_id` のどちらか一つが責任を負う User か Group を指し、発行は結果を `status` に固定せず、リクエストのたびにその所有者を解決する（REQ-OAUTH2-046）。`status` は運用の面で、`kind` は監督の面で発行を制限する。`active` 以外は新しいトークンを発行せず、`autonomous` 以外は人の承認を記録する経路でだけ発行する（REQ-OAUTH2-050）。どちらの制限もフェイルクローズで互いに独立しており、`active` で `supervised` の Agent にも承認が必要である。")
model Agent {
  @minLength(1)
  @maxLength(64)
  id: string;
  tenant_id: string = "default";
  @minLength(1)
  @maxLength(100)
  name: string;
  @maxLength(500)
  description?: string;
  kind: AgentKind;
  @doc("Agent に責任を負う User。その User をオフボーディングすると新たな発行が止まる。所有者が Group なら省く。")
  owner_user_id?: string;
  @doc("Agent に責任を負う Group。`Active` なメンバーが一人もいなくなると、`status` を変えずに新たな発行が止まる。所有者が User なら省く。")
  owner_group_id?: string;
  status: AgentStatus = AgentStatus.Active;
  created_at: utcDateTime;
  updated_at: utcDateTime;
  @doc("元に戻せる一時停止が有効になった時刻。`status` が `disabled` でなければ省く。")
  disabled_at?: utcDateTime;
  @doc("緊急停止が有効になった時刻。`status` が `killed` でなければ省く。一度設定すると消えない。")
  killed_at?: utcDateTime;
}


@doc("Agent と同じテナントの OAuth2Client の結び付きで、`agent_id` と `client_id` で一意である。Agent は結び付いた Client の資格情報でトークンを得る。`client_id` は、`tenant_id` が Agent のものと一致する OAuth2Client を指さなければならない（AgentReferencesStayTenantLocal）。一つの `client_id` を複数の Agent に結び付けることはできず、BindAgentCredential が事前条件で確かめる。")
model AgentCredentialBinding {
  agent_id: string;
  client_id: string;
  created_at: utcDateTime;
}


@doc("管理者が Agent を登録する JSON のリクエスト。`owner_user_id` と `owner_group_id` を両方省くと呼び出し元が所有者になる。`kind` は必須でデフォルトはない。Agent がトークンを得るのに人の承認が必要かを決めるもので、どちらのデフォルト値も誤りになる。`supervised` では黙ってトークンを得られない Agent を登録してしまい、`autonomous` では省略によって監督なしの発行を許してしまう。")
model AgentRegisterRequest {
  @minLength(1)
  @maxLength(100)
  name: string;
  @maxLength(500)
  description?: string;
  @doc("必須である。省くと AgentKindRequiredError、未知の値は InvalidAgentKindError になり、どちらもデフォルトへは戻さない。")
  kind: AgentKind;
  @doc("所有者にする User。`owner_group_id` と同時に指定できない。")
  owner_user_id?: string;
  @doc("所有者にする人の Group。`owner_user_id` と同時に指定できない。")
  owner_group_id?: string;
}


@doc("管理者が Agent の名前、説明、種類、または所有者を更新する JSON のリクエスト。省いたフィールドは現在の値を保つ。所有者の変更は所有権の移転である。")
model AgentUpdateRequest {
  @minLength(1)
  @maxLength(100)
  name?: string;
  @maxLength(500)
  description?: string;
  @doc("省くと現在の種類を保つ。未知の値は InvalidAgentKindError になる。")
  kind?: AgentKind;
  @doc("User へ所有権を移転する（AgentOwnerChanged）。`owner_group_id` と同時に指定できない。")
  owner_user_id?: string;
  @doc("Group へ所有権を移転する（AgentOwnerChanged）。`owner_user_id` と同時に指定できない。")
  owner_group_id?: string;
}


@doc("OAuth2Client を Agent に結び付ける JSON のリクエスト。")
model AgentCredentialBindRequest {
  @minLength(1)
  client_id: string;
}


@doc("Agent の表現。管理 UI の一覧と詳細の表示は同じ表現を返す。")
model AgentSummaryResponse {
  id: string;
  tenant_id: string;
  name: string;
  description?: string;
  kind: AgentKind;
  @doc("所有者が User のときだけ持つ。")
  owner_user_id?: string;
  @doc("所有者が Group のときだけ持つ。")
  owner_group_id?: string;
  status: AgentStatus;
  @doc("結び付いた OAuth2Client の id。")
  client_ids: string[];
  created_at: utcDateTime;
  updated_at?: utcDateTime;
  disabled_at?: utcDateTime;
  killed_at?: utcDateTime;
}


@doc("管理 API の Agent の一覧。")
model AgentListResponse {
  agents: AgentSummaryResponse[];
}


@doc("Agent の棚卸しの所見（REQ-IDMANAGEMENT-094）。")
enum AgentInventoryFinding {
  @doc("所有者が同じテナントに存在しないか、User なら `Active` でなく、Group なら `Active` なメンバーがいない。")
  OwnerMissing: "owner_missing",
  @doc("`Active` の Agent で、登録と最終のトークン発行のうち新しい方から `dormant_days` 日を過ぎている。")
  Dormant: "dormant",
  @doc("束縛した OAuth2Client が一つもないか、束縛先のクライアントが存在しない。")
  Unbound: "unbound",
}


@doc("棚卸しが読んだ所有者の状態。`missing` は同じテナントに所有者が存在しない。Group に `Active` なメンバーがいなければ `disabled` とする。")
enum AgentOwnerStatus {
  Active: "active",
  Disabled: "disabled",
  PendingDeletion: "pending_deletion",
  Missing: "missing",
}


@doc("棚卸しの Agent 一件。")
model AgentInventoryEntry {
  agent: AgentSummaryResponse;
  owner_status: AgentOwnerStatus;
  @doc("その Agent を `agentId` に持つ `AccessTokenIssued` と `TokenExchanged` の監査の記録のうち、最新の発生時刻。記録がなければ省く。")
  last_token_issued_at?: utcDateTime;
  @doc("束縛しているが、存在しないクライアントの id。")
  missing_client_ids: string[];
  findings: AgentInventoryFinding[];
  @doc("管理者がこの Agent との一致を確認した外部の観測。未確認の観測は含めない。")
  confirmed_observations: AgentConfirmedObservation[];
}

@doc("Agent の権限を説明する材料。評価の結果を表さない（REQ-IDMANAGEMENT-106）。")
model AgentAccessSummary {
  as_of: utcDateTime;
  last_token_issued_at?: utcDateTime;
  clients: AgentAccessClient[];
  delegations: AgentAccessDelegation[];
}

@doc("束縛先のスコープ。欠落したクライアントは missing を真にして返す。")
model AgentAccessClient {
  client_id: string;
  name?: string;
  scopes: string[];
  missing: boolean;
  @doc("このクライアントが最後にトークンを得た時刻。監査の保持期間に発行の記録がなければ省く。")
  last_token_issued_at?: utcDateTime;
}

@doc("全状態の代行付与。active は as_of における状態と期限だけから決まり、操作の許可を保証しない。")
model AgentAccessDelegation {
  user_id: string;
  scopes: string[];
  state: ConsentState;
  granted_at: utcDateTime;
  expires_at: utcDateTime;
  revoked_at?: utcDateTime;
  active: boolean;
}


@doc("棚卸しの Agent に結ばれた、確認済みの外部の観測。")
model AgentConfirmedObservation {
  id: string;
  issuer: string;
  subject: string;
  observed_at: utcDateTime;
  stale: boolean;
}


@doc("取り込む観測の一件。すべて未確認の報告として扱う。")
model AgentObservationInput {
  @doc("外部の発行者。前後の空白を除いて 1 から 512 文字。")
  issuer: string;
  @doc("外部の主体。前後の空白を除いて 1 から 512 文字。")
  subject: string;
  @doc("外部の登録 ID。256 文字以内。")
  external_registration_id?: string;
  @doc("表示名。256 文字以内。主体の照合には使わない。")
  display_name?: string;
  @doc("利用する資源の名前。20 件以内で、各 256 文字以内。")
  resources?: string[];
  @doc("責任者の候補。256 文字以内。所有者には反映しない。")
  responsible_candidate?: string;
  @doc("観測した時刻。受信の時刻より 5 分を超えて未来の値は拒否する。")
  observed_at: utcDateTime;
}


@doc("観測のバッチの取り込み要求。")
model ImportAgentObservationsRequest {
  @doc("1 から 100 件の観測。")
  observations: AgentObservationInput[];
}


@doc("観測のバッチの取り込み結果。")
model ImportAgentObservationsResponse {
  created: int32;
  updated: int32;
  unchanged: int32;
}


@doc("管理者による観測の決定。")
enum AgentObservationDecision {
  Pending: "pending",
  Confirmed: "confirmed",
  Excluded: "excluded",
}


@doc("決定と候補から導いた観測の状態。")
enum AgentObservationState {
  @doc("未決定で、候補がない。")
  Unregistered: "unregistered",
  @doc("未決定で、候補が一つ以上ある。")
  Candidate: "candidate",
  @doc("管理者が一致を確認した。")
  Confirmed: "confirmed",
  @doc("管理者が除外した。")
  Excluded: "excluded",
}


@doc("候補の根拠。")
enum AgentObservationMatchReason {
  @doc("`Enabled` の Workload binding が `issuer` と `subject` に一致する。")
  WorkloadBinding: "workload_binding",
  @doc("`external_registration_id` と同じ `client_id` のクライアントが Agent に束縛されている。")
  ClientBinding: "client_binding",
}


@doc("観測の一致の候補。")
model AgentObservationCandidate {
  agent_id: string;
  agent_name: string;
  reasons: AgentObservationMatchReason[];
}


@doc("観測の一件と、その状態、候補、発見元、鮮度。")
model AgentObservationEntry {
  id: string;
  issuer: string;
  subject: string;
  external_registration_id?: string;
  display_name?: string;
  resources: string[];
  responsible_candidate?: string;
  observed_at: utcDateTime;
  @doc("最新の属性を報告した API アクセストークンの ID。")
  source_token_id: string;
  state: AgentObservationState;
  @doc("最終の観測時刻から 30 日を過ぎている。")
  stale: boolean;
  candidates: AgentObservationCandidate[];
  @doc("確認した Agent。確認していなければ省く。")
  confirmed_agent_id?: string;
}


@doc("観測の一覧。")
model AgentObservationListResponse {
  observations: AgentObservationEntry[];
}


@doc("観測を Agent に結ぶ要求。")
model ConfirmAgentObservationRequest {
  agent_id: string;
}


@doc("観測のバッチの件数が 1 から 100 の範囲にない。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:agent_observation_batch_invalid` である。")
model AgentObservationBatchInvalidError is ProblemDetails;


@doc("観測の項目が必須の値を欠くか、長さや時刻の上限の外にある。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:agent_observation_invalid` である。")
model AgentObservationInvalidError is ProblemDetails;


@doc("保存するとテナントの観測が上限を超える。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:agent_observation_limit_exceeded` である。")
model AgentObservationLimitExceededError is ProblemDetails;


@doc("指定した観測は要求先のテナントに存在しない。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:agent_observation_not_found` である。")
model AgentObservationNotFoundError is ProblemDetails;


@doc("観測にはすでに別の決定がある。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:agent_observation_already_decided` である。")
model AgentObservationAlreadyDecidedError is ProblemDetails;


@doc("外部の発見器のバッチが観測を作るか更新した。属性の値は載せない。")
model AgentObservationsImported {
  occurredAt: utcDateTime;
  @doc("観測が属するテナント。")
  tenantId: string;
  actorUserId: string;
  @doc("バッチを送った API アクセストークン。")
  sourceTokenId: string;
  created: int32;
  updated: int32;
  unchanged: int32;
}


@doc("管理者が観測と Agent の一致を確認した。権限は変えない。")
model AgentObservationConfirmed {
  occurredAt: utcDateTime;
  @doc("観測が属するテナント。")
  tenantId: string;
  actorUserId: string;
  observationId: string;
  agentId: string;
  @doc("確認の時点の候補の根拠。空なら候補でない Agent を指定した。")
  reasons: string[];
}


@doc("管理者が観測を除外した。")
model AgentObservationExcluded {
  occurredAt: utcDateTime;
  @doc("観測が属するテナント。")
  tenantId: string;
  actorUserId: string;
  observationId: string;
}


@doc("管理者が確認または除外した観測を未決定へ戻した。権限は変えない。")
model AgentObservationReopened {
  occurredAt: utcDateTime;
  @doc("観測が属するテナント。")
  tenantId: string;
  actorUserId: string;
  observationId: string;
  @doc("戻す前に確認していた Agent。除外していたなら省く。")
  previousAgentId?: string;
}


@doc("管理 API の Agent の棚卸し。Agent は名前の昇順（同じなら id の順）に並ぶ。")
model AgentInventoryResponse {
  @doc("休眠の判定に使った日数。")
  dormant_days: int32;
  agents: AgentInventoryEntry[];
}


@doc("エンドユーザーが主たるメールアドレスの変更を申し出て、新しいアドレスへ確認のリンクを送った（セルフサービス）。ConfirmEmailChange までメールアドレスそのものは変わらない。`newEmailHash` は SHA-256 なので、平文が監査ログに届くことはない。")
model EmailChangeRequested {
  occurredAt: utcDateTime;
  @doc("対象のユーザーが属するテナント。")
  tenantId: string;
  userId: string;
  @doc("新しいメールアドレスの SHA-256 の 16 進数。")
  newEmailHash: string;
}


@doc("新しいアドレスへ送った一回限りのリンクを確認し、主たるメールアドレスを確定した（セルフサービス）。`email_verified` が true になり、`verify_email` の必須のアクションがあれば自動で解除する。")
model EmailChanged {
  occurredAt: utcDateTime;
  @doc("対象のユーザーが属するテナント。")
  tenantId: string;
  userId: string;
}


@doc("管理者がユーザーを作成した。初期パスワードも `password_hash` も監査イベントには含めない。")
model UserCreated {
  occurredAt: utcDateTime;
  @doc("操作が行われたテナント。操作した主体と対象の両方に一致する。")
  tenantId: string;
  actorUserId: string;
  targetUserId: string;
}


@doc("管理者がユーザーのプロフィールまたはロールを更新した。")
model UserUpdated {
  occurredAt: utcDateTime;
  @doc("操作が行われたテナント。操作した主体と対象の両方に一致する。")
  tenantId: string;
  actorUserId: string;
  targetUserId: string;
  changedFields: string[];
}


@doc("管理者がユーザーを無効にし、そのユーザーの新しいサインインと既存のセッションの利用の両方を拒否した。")
model UserDisabled {
  occurredAt: utcDateTime;
  @doc("操作が行われたテナント。操作した主体と対象の両方に一致する。")
  tenantId: string;
  actorUserId: string;
  targetUserId: string;
}


@doc("管理者が、無効にしたユーザーを再び有効にした。")
model UserEnabled {
  occurredAt: utcDateTime;
  @doc("操作が行われたテナント。操作した主体と対象の両方に一致する。")
  tenantId: string;
  actorUserId: string;
  targetUserId: string;
}


@doc("管理者がユーザーを論理削除した。状態は `pending_deletion` へ移り、個人情報、Consent、RefreshToken、Session は残った。`reason` は管理者が残せる自由入力のメモである。")
model UserSoftDeleted {
  occurredAt: utcDateTime;
  @doc("操作が行われたテナント。操作した主体と対象の両方に一致する。")
  tenantId: string;
  actorUserId: string;
  targetUserId: string;
  reason?: string;
}


@doc("管理者が `pending_deletion` のユーザーを復元した。状態は `active` に戻り、個人情報と資格情報を保ったまま再びサインインできる。")
model UserRestored {
  occurredAt: utcDateTime;
  @doc("操作が行われたテナント。操作した主体と対象の両方に一致する。")
  tenantId: string;
  actorUserId: string;
  targetUserId: string;
}


@doc("管理者による、または猶予期間を過ぎた後の自動の完全削除によって、ユーザーを完全削除した。個人情報は匿名化し、関連する集約は連鎖して削除した。`reason` は管理者が残せる自由入力のメモで、自動のときは `auto_purge` である。")
model UserDeleted {
  occurredAt: utcDateTime;
  @doc("操作が行われたテナント。操作した主体と対象の両方に一致する。")
  tenantId: string;
  actorUserId: string;
  targetUserId: string;
  reason?: string;
}


@doc("管理者が、ユーザーに次のサインインで強制するアクション（RequiredAction）を与えた。`action` は列挙値なので、平文で監査証跡に残して安全である。")
model UserRequiredActionSet {
  occurredAt: utcDateTime;
  @doc("操作が行われたテナント。操作した主体と対象の両方に一致する。")
  tenantId: string;
  actorUserId: string;
  targetUserId: string;
}


@doc("強制するアクションを解除した。管理者が明示的に解除したときのほか、ユーザーが自身のパスワードを変更して `update_password` が自動で解除されたときにも発行し、その場合の操作した主体の id は対象自身のものである。")
model UserRequiredActionCleared {
  occurredAt: utcDateTime;
  @doc("操作が行われたテナント。操作した主体と対象の両方に一致する。")
  tenantId: string;
  @doc("解除した主体。自動の解除では対象自身である。")
  actorUserId: string;
  targetUserId: string;
}


@doc("管理者がグループを作成した。")
model GroupCreated {
  occurredAt: utcDateTime;
  @doc("グループが属するテナント。")
  tenantId: string;
  actorUserId: string;
  groupId: string;
}


@doc("管理者がグループの名前、説明、またはロールを更新した。")
model GroupUpdated {
  occurredAt: utcDateTime;
  @doc("グループが属するテナント。")
  tenantId: string;
  actorUserId: string;
  groupId: string;
  changedFields: string[];
  @doc("委任の設定時のロール一覧。解除時は空であり、通常の Group の編集では省略する。")
  delegatedRoles?: string[];
  @doc("委任対象の動的規則の式の SHA-256。式と属性値の平文を監査へ複製しない。")
  delegationRuleSha256?: string;
}

@doc("管理者が自動所属へ委任した業務ロール。現在のロール一覧と式が一致する間だけ有効で、管理権限は含められない。")
model GroupRoleDelegation {
  roles: string[];
  expression: string;
  approved_by: string;
  approved_at: utcDateTime;
}

@doc("対話セッションの管理者が確認した現在のロールと動的規則。空の roles は解除であり、上流管理の手動 Group では expression は空である。")
model GroupRoleDelegationRequest {
  roles: string[];
  expression: string;
}

@doc("Group が存在しないか、要求先とは異なるテナントに属する。type は urn:idmagic:error:group_not_found である。")
model GroupNotFoundError is ProblemDetails;


@doc("管理者がグループを削除した。メンバーシップは連鎖して解除し、それぞれ個別の GroupMemberRemoved を発行した。")
model GroupDeleted {
  occurredAt: utcDateTime;
  @doc("グループが属するテナント。")
  tenantId: string;
  actorUserId: string;
  groupId: string;
}


@doc("管理者が User をグループのメンバーにした。すでにメンバーだったときは発行しないので、操作は冪等である。")
model GroupMemberAdded {
  occurredAt: utcDateTime;
  @doc("グループが属するテナント。")
  tenantId: string;
  actorUserId: string;
  groupId: string;
  userId: string;
}


@doc("管理者が User をグループから外したか、グループの削除によってメンバーシップが解除された。メンバーでなかったときは発行しないので、操作は冪等である。")
model GroupMemberRemoved {
  occurredAt: utcDateTime;
  @doc("グループが属するテナント。")
  tenantId: string;
  actorUserId: string;
  groupId: string;
  userId: string;
}


@doc("管理者が Agent をエージェントの Group のメンバーにした。すでにメンバーだったときは発行しない（REQ-IDMANAGEMENT-117）。")
model GroupAgentMemberAdded {
  occurredAt: utcDateTime;
  @doc("グループが属するテナント。")
  tenantId: string;
  actorUserId: string;
  groupId: string;
  agentId: string;
}


@doc("管理者が Agent をエージェントの Group から外したか、Group か Agent の削除によってメンバーシップが解除された。メンバーでなかったときは発行しない（REQ-IDMANAGEMENT-117）。")
model GroupAgentMemberRemoved {
  occurredAt: utcDateTime;
  @doc("グループが属するテナント。")
  tenantId: string;
  actorUserId: string;
  groupId: string;
  agentId: string;
}


@doc("管理者が、動的グループの CEL の規則を新しいバージョンへ更新した。")
model DynamicGroupRuleUpdated {
  occurredAt: utcDateTime;
  tenantId: string;
  actorUserId: string;
  groupId: string;
  ruleVersion: int64;
}


@doc("管理者が検証済みの規則を有効にし、全体の再評価を予定した。")
model DynamicGroupRuleEnabled {
  occurredAt: utcDateTime;
  tenantId: string;
  actorUserId: string;
  groupId: string;
  ruleVersion: int64;
}


@doc("管理者が規則を無効にし、古い動的なメンバーシップを即座に無効にした。")
model DynamicGroupRuleDisabled {
  occurredAt: utcDateTime;
  tenantId: string;
  actorUserId: string;
  groupId: string;
  ruleVersion: int64;
}


@doc("規則のバージョンの全体の再評価が終わった。属性値は含まず、変わったメンバーシップの数だけを含む。")
model DynamicMembershipEvaluated {
  occurredAt: utcDateTime;
  tenantId: string;
  groupId: string;
  ruleVersion: int64;
  addedCount: int64;
  removedCount: int64;
  unchangedCount: int64;
  errorCount: int64;
}


@doc("管理者が Agent を登録した。")
model AgentRegistered {
  occurredAt: utcDateTime;
  @doc("Agent が属するテナント。")
  tenantId: string;
  actorUserId: string;
  agentId: string;
}


@doc("管理者が Agent の名前、説明、または種類を更新した。")
model AgentUpdated {
  occurredAt: utcDateTime;
  @doc("Agent が属するテナント。")
  tenantId: string;
  actorUserId: string;
  agentId: string;
  changedFields: string[];
}


@doc("管理者が Agent を元に戻せる形で一時停止した。")
model AgentDisabled {
  occurredAt: utcDateTime;
  @doc("Agent が属するテナント。")
  tenantId: string;
  actorUserId: string;
  agentId: string;
}


@doc("管理者が一時停止した Agent を稼働に戻した。")
model AgentEnabled {
  occurredAt: utcDateTime;
  @doc("Agent が属するテナント。")
  tenantId: string;
  actorUserId: string;
  agentId: string;
}


@doc("管理者が Agent を強制停止した。一方向の終端の操作で、元には戻せない。")
model AgentKilled {
  occurredAt: utcDateTime;
  @doc("Agent が属するテナント。")
  tenantId: string;
  actorUserId: string;
  agentId: string;
}


@doc("管理者が Agent を削除した。そのバインディングは連鎖して解除した。")
model AgentDeleted {
  occurredAt: utcDateTime;
  @doc("Agent が属するテナント。")
  tenantId: string;
  actorUserId: string;
  agentId: string;
}


@doc("管理者が Agent の所有者を移転した。変更前と変更後のそれぞれで、User か Group のどちらか一つを持つ。")
model AgentOwnerChanged {
  occurredAt: utcDateTime;
  @doc("Agent が属するテナント。")
  tenantId: string;
  actorUserId: string;
  agentId: string;
  previousOwnerUserId?: string;
  newOwnerUserId?: string;
  previousOwnerGroupId?: string;
  newOwnerGroupId?: string;
}


@doc("管理者が OAuth2Client を Agent に結び付けた。")
model AgentCredentialBound {
  occurredAt: utcDateTime;
  @doc("Agent が属するテナント。")
  tenantId: string;
  actorUserId: string;
  agentId: string;
  clientId: string;
}


@doc("管理者が OAuth2Client と Agent の結び付きを外した。")
model AgentCredentialUnbound {
  occurredAt: utcDateTime;
  @doc("Agent が属するテナント。")
  tenantId: string;
  actorUserId: string;
  agentId: string;
  clientId: string;
}


@doc("リクエストの対象の User がこのテナントに存在しない。他のテナントの User は存在しないものとして扱う。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:user_not_found` である。")
model UserNotFoundError is ProblemDetails;


@doc("テナントはすでに同時に実行してよい数のエクスポートのジョブを実行しているので、もう一つは開始できない。実行中のジョブが終わった後に再試行すれば成功するので、レスポンスは QuotaExceededError の 422 ではなく 429 である。RFC 9457 の Problem Details で、`type` は固有のコードの `urn:idmagic:error:active_job_quota_exceeded` である。同時実行の上限とテナントのリソースのクォータは別の概念であり、`quota_exceeded` しか見ないクライアントは再試行がいつか成功するかを判断できないためである。")
model ActiveJobQuotaExceededError is ProblemDetails;


@doc("リクエストが指定したユーザーのインポートのジョブが、このテナントに存在しない。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:user_import_not_found` である。")
model UserImportNotFoundError is ProblemDetails;


@doc("リクエストが指定したグループのインポートのジョブが、このテナントに存在しない。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:group_import_not_found` である。")
model GroupImportNotFoundError is ProblemDetails;


@doc("リクエストが指定したグループのメンバーシップのインポートのジョブが、このテナントに存在しないか、パスの Group とは別の Group に属している。一つのグループが別のグループのジョブの id を漏らさないように、二つを一つの答えにまとめる。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:group_membership_import_not_found` である。")
model GroupMembershipImportNotFoundError is ProblemDetails;


@doc("適用に指定したプレビューのジョブが、まだ成功していない（`queued`、`running`、`failed` などである）。プレビューが成功した後に再試行できるので、要求の形の誤りの 400 ではなく、対象の状態との衝突の 409 である。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:preview_not_ready` である。")
model PreviewNotReadyError is ProblemDetails;


@doc("適用に指定したプレビューのジョブについて、保存したペイロードを読めないか、その SHA-256 または大きさが、プレビューのジョブが記録した値と一致しない。プレビューが判定した CSV と別のものを適用しないように拒否し、同じプレビューを再試行しても成功しない。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:preview_digest_mismatch` である。")
model PreviewDigestMismatchError is ProblemDetails;


}
