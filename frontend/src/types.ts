import type { DomainLabelsDictionary } from './lib/i18n/domainLabels.i18n'

// ToolChanges はツールや権限が業務の状態を変えるかの度合いである。
export type ToolChanges = 'none' | 'reversible' | 'irreversible'

// PermissionImpact の personal_data が null なら、個人データの扱いは不明である。段階のスコープと
// Gateway が申告したツールの変更度は、個人データの扱いを持たない (REQ-OAUTH2-098)。
export type PermissionImpact = {
  changes: ToolChanges
  personal_data: boolean | null
}

export type ScopeHints = Record<string, PermissionImpact>

export type ConsentDetailView = {
  impact?: PermissionImpact
  type: string
  description?: string
  summary: string
  lines?: string[]
}

export type AdminUser = {
  id: string
  preferred_username: string
  name?: string
  given_name?: string
  family_name?: string
  email?: string
  email_verified: boolean
  mfa_enrolled: boolean
  roles: string[]
  effective_roles?: string[]
  status?: string
  attributes?: Record<string, AttributeValue>
  required_actions?: string[]
  last_login_at?: string
  password_changed_at?: string
  disabled_at?: string
  // status === 'pending_deletion' のとき、soft-delete 時刻と自動 purge 予定時刻。
  pending_deletion_at?: string
  purge_after?: string
  created_at: string
  updated_at: string
  scim_source?: string
}

export type UserImportMode = 'preview' | 'apply'

export type UserImportJobStatus = 'queued' | 'running' | 'succeeded' | 'failed' | 'canceled'

// value なしで row/column/code のみを返す (パスワード等の秘密情報を含めないため)。
export type UserImportRowError = {
  row: number
  column?: string
  code: string
}

export type UserImportResult = {
  total_rows: number
  created_rows: number
  updated_rows: number
  unchanged_rows: number
  rejected_rows: number
  error_total: number
}

// POST /api/admin/v1/users/imports の応答。ジョブはまだ処理されておらず result は含まない。
export type UserImportJobSummary = {
  id: string
  status: UserImportJobStatus
  mode: UserImportMode
}

// GET /api/admin/v1/users/imports/{id} の応答。result はジョブが終端状態になるまで未設定。
export type UserImportJob = {
  id: string
  status: UserImportJobStatus
  mode: UserImportMode
  result?: UserImportResult
  errors: UserImportRowError[]
}

export type GroupImportMode = 'preview' | 'apply'

export type GroupImportRowError = {
  row: number
  column?: string
  code: string
}

// 削除は不可逆で membership へ cascade するため、件数を他の操作と分けて返す。
export type GroupImportResult = {
  total_rows: number
  created_rows: number
  updated_rows: number
  unchanged_rows: number
  deleted_rows: number
  deleted_memberships: number
  rejected_rows: number
  error_total: number
}

// POST /api/admin/v1/groups/imports の応答。ジョブはまだ処理されておらず result は含まない。
export type GroupImportJobSummary = {
  id: string
  status: UserImportJobStatus
  mode: GroupImportMode
}

// GET /api/admin/v1/groups/imports/{id} の応答。result はジョブが終端状態になるまで未設定。
export type GroupImportJob = {
  id: string
  status: UserImportJobStatus
  mode: GroupImportMode
  result?: GroupImportResult
  errors: GroupImportRowError[]
}

export type GroupMembershipImportMode = 'preview' | 'apply'

export type GroupMembershipImportRowError = {
  row: number
  column?: string
  code: string
}

// 解除は所属していた User の実効ロールを変えるため、件数を他の操作と分けて返す。
export type GroupMembershipImportResult = {
  group_id: string
  total_rows: number
  added_rows: number
  removed_rows: number
  unchanged_rows: number
  rejected_rows: number
  error_total: number
}

// POST /api/admin/v1/groups/{id}/members/imports の応答。ジョブはまだ処理されておらず
// result は含まない。
export type GroupMembershipImportJobSummary = {
  id: string
  status: UserImportJobStatus
  mode: GroupMembershipImportMode
}

// GET /api/admin/v1/groups/{id}/members/imports/{job} の応答。result はジョブが終端
// 状態になるまで未設定。
export type GroupMembershipImportJob = {
  id: string
  status: UserImportJobStatus
  mode: GroupMembershipImportMode
  result?: GroupMembershipImportResult
  errors: GroupMembershipImportRowError[]
}

// 管理者向け CSV データエクスポート (per-type)。
export type DataExportStatus =
  'queued' | 'running' | 'succeeded' | 'failed' | 'canceled' | 'expired'

// GET/POST .../exports の公開ビュー。CSV 本体や PII 値は含まない。
export type DataExportJob = {
  id: string
  status: DataExportStatus
  target: string
  format: string
  requested_columns: string[]
  filename?: string
  total_rows?: number
  byte_size?: number
  error_code?: string
  requested_by: string
  created_at: string
  completed_at?: string
  expires_at?: string
  downloadable: boolean
}

export const REQUIRED_ACTIONS = [
  'update_password',
  'verify_email',
  'configure_totp',
  'update_profile',
  'terms_and_conditions',
] as const

export type RequiredActionValue = (typeof REQUIRED_ACTIONS)[number]

export type LifecycleWorkflowStatus = 'draft' | 'enabled' | 'disabled' | 'archived'
export type WorkflowActionKind =
  | 'add_group_member'
  | 'remove_group_member'
  | 'assign_application'
  | 'unassign_application'
  | 'set_required_action'
  | 'clear_required_action'
  | 'enable_user'
  | 'disable_user'
  | 'send_email'
export type WorkflowTrigger = {
  kind: 'user_created' | 'user_attributes_changed' | 'user_status_changed'
  watched_attributes?: string[]
  from_status?: string
  to_status?: string
  filters?: unknown[]
}
export type WorkflowAction = {
  kind: WorkflowActionKind
  group_id?: string
  application_id?: string
  visibility?: string
  required_action?: string
  reason?: string
  template_key?: string
}
export type AdminLifecycleWorkflow = {
  id: string
  name: string
  description?: string
  status: LifecycleWorkflowStatus
  current_revision: number
  enabled_revision?: number
  trigger: WorkflowTrigger
  actions: WorkflowAction[]
  created_at: string
  updated_at: string
}
export type WorkflowRun = {
  id: string
  workflow_id: string
  revision: number
  target_user_id: string
  status: string
  triggered_at: string
  steps: { step_index: number; action_kind: string; outcome: string; error_code?: string }[]
}

// requiredActionLabel は内部値を利用者向けの表示名(現在locale)へ変換する。未知の値でも
// 内部表現をそのまま見せず、一般的な文言にフォールバックする。t は呼び出し側が
// useDictionary(domainLabelsDictionary) で取得したものを渡す。
export function requiredActionLabel(action: string, t: DomainLabelsDictionary): string {
  const labels: Record<string, string> = {
    update_password: t.requiredActionUpdatePassword,
    verify_email: t.requiredActionVerifyEmail,
    configure_totp: t.requiredActionConfigureTotp,
    update_profile: t.requiredActionUpdateProfile,
    terms_and_conditions: t.requiredActionTermsAndConditions,
  }
  return labels[action] ?? t.requiredActionOther
}

export type AdminOAuth2Client = {
  tenant_id: string
  client_id: string
  client_name?: string
  client_type: 'public' | 'confidential'
  redirect_uris: string[]
  grant_types: string[]
  response_types: string[]
  token_endpoint_auth_method:
    | 'client_secret_basic'
    | 'client_secret_post'
    | 'private_key_jwt'
    | 'tls_client_auth'
    | 'spiffe_jwt'
    | 'federated_jwt'
    | 'none'
  scope: string
  jwks_uri?: string
  jwks?: Record<string, unknown>
  tls_client_auth_subject_dn?: string
  id_token_signed_response_alg: string
  require_pushed_authorization_requests: boolean
  dpop_bound_access_tokens: boolean
  fapi_profile: string
  created_at: string
}

export type ApplicationKind = 'federated' | 'weblink' | 'service'
export type ApplicationStatus = 'active' | 'disabled'
export type ApplicationProtocolType = 'oidc' | 'saml' | 'wsfed'

export type ApplicationProtocol = {
  type: ApplicationProtocolType
  client_id?: string
  entity_id?: string
  wtrealm?: string
}

export type AdminApplication = {
  id: string
  deletion_protected?: boolean
  name: string
  kind: ApplicationKind
  status: ApplicationStatus
  icon_url?: string
  icon_object_key?: string
  launch_url?: string
  protocol?: ApplicationProtocol
  category_ids: string[]
  category_names: string[]
  protocol_summary?: string
  assigned_subject_count: number
  sign_in_policy_summary: string
  created_at: string
  updated_at: string
}

export type ApplicationCategory = {
  id: string
  name: string
  position: number
  created_at: string
  updated_at: string
}

export type ApplicationAssignment = {
  subject_type: 'user' | 'group'
  subject_id: string
  visibility: 'visible' | 'hidden'
  created_at: string
  updated_at: string
}

export type RequiredAuthnStrength = 'password' | 'mfa'

export type RequiredAuthnLevel = {
  strength: RequiredAuthnStrength
}

// サインインのリスクの水準のうち、規則の条件に使えるもの (REQ-APPLICATION-009)。
export type SignInRiskLevelCondition = 'low' | 'medium' | 'high'

export type AccessCondition = {
  network_allow_cidrs?: string[]
  reauth_max_age_seconds?: number
  // 指定すると、サインインのリスクがこの水準以上のときだけ規則を評価する。
  min_sign_in_risk?: SignInRiskLevelCondition
}

export type MfaEnrollmentPolicy = {
  enforcement_start_at?: string
  grace_period_seconds?: number
  allow_admin_bypass: boolean
}

export type SignInRule = {
  rule_id: string
  name: string
  enabled: boolean
  required_authn: RequiredAuthnLevel
  condition: AccessCondition
  mfa_enrollment?: MfaEnrollmentPolicy
  allow_trusted_device?: boolean
  // 規則を適用したら追加の認証の機会なしに拒否する。min_sign_in_risk を持つ規則だけに指定できる。
  block_access?: boolean
}

export type AppSignInPolicy = {
  tenant_id: string
  application_id: string
  rules: SignInRule[]
  created_at: string
  updated_at: string
}

// テナントデフォルトサインインポリシー。例外設定のない全アプリに floor として適用される。
export type TenantDefaultSignInPolicy = {
  tenant_id: string
  rules: SignInRule[]
  created_at: string
  updated_at: string
}

export type TenantDefaultSignInPolicyView = {
  policy: TenantDefaultSignInPolicy
  unenrolled_user_count: number
}

// アプリ詳細で「このアプリの上書き」「テナントデフォルト」「最終的に適用されるポリシー」を区別する。
// weaker_than_default はアプリ個別ポリシーがデフォルトより弱いときの警告フラグ。
export type AppSignInPolicyView = {
  policy: AppSignInPolicy
  tenant_default: TenantDefaultSignInPolicy
  effective_rules: SignInRule[]
  weaker_than_default: boolean
}

// AgentSignInPolicyView は、Agent の上書き、テナントのデフォルト、実効の規則を分けて持つ (REQ-OAUTH2-142)。
export type AgentSignInPolicyView = Omit<AppSignInPolicyView, 'policy'> & {
  policy: { agent_id: string; rules: SignInRule[] }
}

// プロトコル設定はアプリ詳細で解決される。OAuth2 client / WS-Fed RP の実設定を映す。
// advanced 項目を含め、低レベル client 画面を廃してアプリ編集画面に集約する。
// client_type / token_endpoint_auth_method / fapi_profile は更新契約上の不変項目で表示専用。
export type ApplicationOidcConfig = {
  mcp_entitlement_resource_ids?: string[]
  client_id: string
  client_id_metadata_document?: string
  client_type: 'public' | 'confidential'
  redirect_uris: string[]
  grant_types: string[]
  response_types: string[]
  token_endpoint_auth_method: string
  scope: string
  require_pushed_authorization_requests: boolean
  dpop_bound_access_tokens: boolean
  fapi_profile: string
  client_secret_rotatable: boolean
  secret_credentials: ClientSecretCredentialMetadata[]
  // sub_source_attribute / rules は claim release 上書き。
  sub_source_attribute: string
  rules: WsFedClaimMappingRule[]
}

export type ClientSecretCredentialMetadata = {
  credential_id: string
  created_at: string
  expires_at?: string
  revoked_at?: string
  status: 'active' | 'expired' | 'revoked'
}

export type ApplicationWsFedConfig = {
  wtrealm: string
  reply_urls: string[]
  audience: string
  token_type: WsFedTokenType
  name_id_format: string
  name_id_source: string
  rules: WsFedClaimMappingRule[]
  username_token_identifier?: UsernameTokenIdentifier
}

export type UsernameTokenIdentifier = {
  attribute_key: string
  connector_id: string
}

export type ApplicationSamlConfig = {
  idp_profile_id: string
  entity_id: string
  acs_urls: string[]
  slo_url: string
  audience: string
  name_id_format: string
  name_id_source: string
  sign_assertion: boolean
  sign_response: boolean
  want_authn_requests_signed: boolean
  authn_request_signing_certificate_pem: string
  rules: WsFedClaimMappingRule[]
}

export type SamlIDPProfileMode = 'shared' | 'dedicated'

export type SamlIDPProfile = {
  tenant_id: string
  profile_id: string
  name: string
  mode: SamlIDPProfileMode
  is_default: boolean
  created_at: string
  updated_at: string
}

export type AdminSamlIDPProfile = {
  profile: SamlIDPProfile
  entity_id: string
  metadata_url: string
  sso_url: string
  slo_url: string
  signing_certificate_url: string
  signing_certificate_fingerprint_sha256: string
  service_provider_count: number
}

export type AdminApplicationDetail = {
  application: AdminApplication
  oidc?: ApplicationOidcConfig | null
  wsfed?: ApplicationWsFedConfig | null
  saml?: ApplicationSamlConfig | null
  sign_in_policy?: AppSignInPolicyView | null
}

// Provisioning (outbound SCIM): 下流 SaaS への自動プロビジョニング接続。
export type ProvisioningAuthMethod = 'bearer_token' | 'oauth2_client_credentials'
export type ProvisioningScope = 'assigned_only' | 'all_users'
export type ProvisioningConnectionStatus = 'active' | 'disabled'
export type ProvisioningHealth = 'ok' | 'degraded' | 'quarantined'
export type ProvisioningGroupSelection = 'assigned_groups' | 'explicit'

export type ProvisioningGroupDisplayNameSource = 'name' | 'description' | 'email'
export type ProvisioningDeprovisionAction = 'deactivate' | 'delete' | 'none'
export type ProvisioningSourceType = 'user' | 'group'
export type ProvisioningOperation =
  'create' | 'update' | 'deactivate' | 'delete' | 'membership_add' | 'membership_remove'
export type ProvisioningTaskStatus = 'pending' | 'in_flight' | 'succeeded' | 'dead_letter'

export type ProvisioningFeatureFlags = {
  create_users: boolean
  update_users: boolean
  deactivate_users: boolean
  delete_users: boolean
  push_groups: boolean
}

export type ProvisioningCapabilities = {
  supports_patch: boolean
  supports_bulk: boolean
  supports_filter: boolean
  supports_etag: boolean
  supports_sort: boolean
  discovered_at: string
}

export type ProvisioningConnectionCredentialMetadata = {
  credential_id: string
  auth_method: ProvisioningAuthMethod
  created_at: string
  rotated_at?: string | null
}

export type GroupPushConfig = {
  selection: ProvisioningGroupSelection
  explicit_group_ids?: string[]
  display_name_source?: ProvisioningGroupDisplayNameSource
}

export type AttributeMappingRule = {
  target_path: string
  source_kind: 'attribute' | 'constant'
  source_key?: string
  constant_value?: unknown
  apply_on: 'create_and_update' | 'create_only'
  required: boolean
  default_value?: unknown
}

export type MatchingRule = {
  conflict_match_attribute: string
}

export type DeprovisionPolicy = {
  on_unassign: ProvisioningDeprovisionAction
  on_delete: ProvisioningDeprovisionAction
  on_group_deleted_or_unassigned?: ProvisioningDeprovisionAction | ''
  grace_period_days: number
  accidental_deletion_count_threshold?: number | null
  accidental_deletion_percent_threshold?: number | null
}

export type ProvisioningConnection = {
  application_id: string
  tenant_id: string
  status: ProvisioningConnectionStatus
  base_url: string
  credential: ProvisioningConnectionCredentialMetadata
  capabilities?: ProvisioningCapabilities | null
  feature_flags: ProvisioningFeatureFlags
  scope: ProvisioningScope
  group_push?: GroupPushConfig | null
  attribute_mappings: AttributeMappingRule[]
  matching: MatchingRule
  deprovision_policy: DeprovisionPolicy
  rate_limit_per_minute: number
  max_attempts: number
  notification_email?: string | null
  quarantine_after_consecutive_failures: number
  health: ProvisioningHealth
  consecutive_failure_count: number
  last_full_sync_at?: string | null
  quarantined_at?: string | null
  quarantine_reason?: string | null
  created_at: string
  updated_at: string
}

export type ProvisioningTask = {
  id: string
  tenant_id: string
  connection_id: string
  source_type: ProvisioningSourceType
  source_id: string
  source_version: number
  operation: ProvisioningOperation
  status: ProvisioningTaskStatus
  job_id?: string | null
  last_error?: string | null
  created_at: string
  updated_at: string
  completed_at?: string | null
}

export type ProvisioningTestConnectionResult = {
  reachable: boolean
  capabilities?: ProvisioningCapabilities | null
  error?: string
}

// GatewayToolRule はマネージド型の Gateway の規則のツールごとの項目である。impact がツールを含む段階を決め、
// 空なら「すべて」にだけ含む (REQ-OAUTH2-123)。
export type GatewayToolRule = {
  impact?: ToolChanges
  deny_when?: string
  require_approval_when?: string
  require_approval?: boolean
  limits?: ResourceAccessLimit[]
}

export type ResourceAccessLimit = {
  by?: Array<'agent' | 'user'>
  max_requests: number
  window_seconds: number
}

export type HostedMcpConfiguration = {
  upstream_url: string
  authentication: 'token_exchange' | 'upstream_oauth'
  connector_id?: string
  allowed_origins?: string[]
  gateway_rules?: { tools?: Record<string, GatewayToolRule>; version?: string }
}

export type McpDownstreamDestination = {
  resource: string
  scopes: string[]
}

export type McpGatewayUpstream = {
  path: string
  resource_server_id: string
  upstream_url?: string
  authentication?: 'token_exchange' | 'upstream_oauth'
  connector_id?: string
  rest?: {
    openapi: string
    tools: { operation_id: string; name: string; description: string }[]
  }
  allowed_origins?: string[]
  gateway_rules?: HostedMcpConfiguration['gateway_rules']
  downstream?: McpDownstreamDestination
}

export type McpGatewayAggregation = {
  path: string
  resource_server_id: string
  members: { upstream_path: string; tools?: string[] }[]
}

export type McpGateway = {
  id: string
  name: string
  hosting: 'managed' | 'self_hosted'
  client_id: string
  upstreams: (McpGatewayUpstream & { resource: string })[]
  aggregations: (McpGatewayAggregation & { resource: string })[]
  gateway_dpop_jwk?: Record<string, unknown>
  created_at: string
  updated_at: string
}

export type McpResourceServer = {
  dpop_bound_access_tokens_required?: boolean
  access_token_ttl_seconds?: number
  scope_hints?: ScopeHints
  tenant_id: string
  id: string
  resource: string
  name: string
  scopes: string[]
  // 管理画面の表示用に、Gateway の別の登録から解決する値。
  gateway_id?: string
  gateway_path?: string
  gateway_hosting?: McpGateway['hosting']
  // gateway_aggregation は、接続先が上流ではなく集約に対応することを表す。
  gateway_aggregation?: boolean
  client_id?: string
  hosting?: HostedMcpConfiguration
  gateway_dpop_jwk?: Record<string, unknown>
  // downstream はセルフホスト型のゲートウェイが交換で得るトークンの宛先である (REQ-OAUTH2-117)。
  downstream?: McpDownstreamDestination
  state: 'active' | 'disabled'
  created_at: string
  updated_at: string
}

// DiscoveredTool は取得したツールと、注釈から提案した変更度である。注釈は上流の自己申告であり、
// IdMagic は保存しない。Gateway の規則へ加える候補にだけ使う (REQ-OAUTH2-095、REQ-OAUTH2-123)。
export type DiscoveredTool = {
  name: string
  title?: string
  read_only_hint?: boolean
  destructive_hint?: boolean
  suggested_impact: ToolChanges
}

// McpToolDiscoveryResult は公開された MCP サーバーからの取得の結果 (REQ-OAUTH2-095)。
export type McpToolDiscoveryResult = {
  client_id: string
  metadata: {
    status: 'found' | 'not_found' | 'invalid' | 'resource_mismatch' | 'unreachable'
    url?: string
    authorization_servers?: string[]
    scopes_supported?: string[]
    issuer_trusted?: boolean
  }
  tools: {
    status:
      | 'fetched'
      | 'skipped'
      | 'unauthorized'
      | 'forbidden'
      | 'unreachable'
      | 'invalid_response'
    complete?: boolean
    items?: DiscoveredTool[]
  }
}

// WorkloadTrustBundleProfile は信頼設定が掛ける検証の種別。登録の後は変わらない。
export type WorkloadTrustBundleProfile = 'oidc' | 'spiffe'

// WorkloadTrustBundle はテナントが登録する外部アテステーション発行者の信頼設定。
// inline JWKS の本体は API が返さないため、設定済みかどうかだけを has_inline_jwks で受け取る。
export type WorkloadTrustBundle = {
  id: string
  tenant_id: string
  name: string
  profile: WorkloadTrustBundleProfile
  trust_domain: string
  // spiffe の信頼設定は発行者を省ける。
  issuer?: string
  jwks_uri?: string
  has_inline_jwks: boolean
  accepted_audiences: string[]
  max_subject_token_ttl_seconds: number
  status: 'enabled' | 'disabled'
  created_at: string
  updated_at?: string
  jwks_cached_at?: string
}

// AgentWorkloadBinding は信頼バンドル配下で外部主体の glob パターンを同一テナントの Agent へ写す。
export type AgentWorkloadBinding = {
  id: string
  tenant_id: string
  trust_bundle_id: string
  subject_pattern: string
  agent_id: string
  status: 'enabled' | 'disabled'
  created_at: string
  updated_at?: string
  disabled_at?: string
}

// WorkloadTrustBundleRefreshResult は JWKS 到達性の即時確認の結果。
export type WorkloadTrustBundleRefreshResult = {
  reachable: boolean
  key_count?: number
  jwks_cached_at?: string
}

export type WsFedClaimMappingRule = {
  claim_type: string
  source: 'user_attribute' | 'fixed' | 'nameid'
  source_key?: string
  fixed_value?: string
  required?: boolean
}

export type WsFedNameIdConfiguration = {
  format: string
  source_attribute: string
}

export type WsFedClaimMappingPolicy = {
  name_id: WsFedNameIdConfiguration
  rules?: WsFedClaimMappingRule[]
}

export type EntraDomainFederation = {
  domain: string
  issuer_uri: string
  entra_tenant_id?: string
}

export type EntraVerificationStatus = 'unverified' | 'matched' | 'mismatched' | 'stale'

export type EntraSettingDifference = {
  field: string
  expected: string
  observed: string
}

// EntraFederationVerification は、管理者が取り込んだ Graph の登録値と期待値の照合である。
// 継続監視ではなく、取り込んだ時点の事実を表す。
export type EntraFederationVerification = {
  status: EntraVerificationStatus
  retrieved_at?: string
  checked_at?: string
  observed_entra_tenant_id?: string
  signing_certificate_thumbprint?: string
  next_signing_certificate_thumbprint?: string
  differences?: EntraSettingDifference[]
}

export type EntraFederationProfile = {
  entra_tenant_id: string
  domains: EntraDomainFederation[]
  source_anchor_attribute: string
  immutable_id_attribute: string
  passive_logon_uri?: string
  active_logon_uri?: string
  metadata_exchange_uri?: string
}

export type WsFedTokenType =
  'urn:oasis:names:tc:SAML:1.0:assertion' | 'urn:oasis:names:tc:SAML:2.0:assertion'

export type WsFedRelyingParty = {
  tenant_id: string
  wtrealm: string
  // application_id は、Application に属する RP のアプリである。Entra の連携では Microsoft Entra ID のアプリである。
  application_id?: string
  display_name?: string
  reply_urls: string[]
  audience?: string
  token_type?: WsFedTokenType
  claim_policy: WsFedClaimMappingPolicy
  entra_profile?: EntraFederationProfile
  created_at: string
  updated_at?: string
}

export type AdminConsent = {
  user_id: string
  preferred_username?: string
  client_id: string
  client_name: string
  scopes: string[]
  state: 'granted' | 'revoked' | 'expired'
  granted_at: string
  expires_at: string
  revoked_at?: string
}

export type AdminAuditEvent = {
  id: string
  tenant_id: string
  type: string
  occurred_at: string
  payload: Record<string, unknown>
}

export type AdminKey = {
  kid: string
  alg: string
  active: boolean
  created_at: string
  public_jwk: Record<string, unknown>
  usage?: string
  scope_id?: string
  prepared?: boolean
  // XML 署名証明書の公開部分の base64。JWT 用の鍵では省く。
  signing_certificate?: string
  certificate_fingerprint_sha256?: string
  // Verifying の鍵を公開から外す時刻。
  expires_at?: string
}

// SamlServiceProviderSummary は、署名鍵の影響範囲の表示に使う SP の識別だけを持つ。
export type SamlServiceProviderSummary = {
  entity_id: string
  idp_profile_id: string
  display_name?: string
  application_id?: string
}

export type TenantKeyHealth = {
  tenant_id: string
  provider: string
  usage: string
  active_kid: string
  jwks_key_count: number
  provider_healthy: boolean
}

export type TenantDataKeyHealth = {
  tenant_id: string
  active_version: number
  status: string
  provider: string
  provider_reachable: boolean
  rotated_at?: string
}

export type AdminGroup = {
  id: string
  tenant_id: string
  name: string
  description?: string
  email?: string
  attributes?: Record<string, AttributeValue>
  roles: string[]
  member_count: number
  created_at: string
  updated_at?: string
  scim_source?: string
  // member_type は成員の種類で、作成のときにだけ選べる。省略は人の Group である (REQ-IDMANAGEMENT-117)。
  member_type?: 'user' | 'agent'
  membership_type?: 'manual' | 'dynamic'
  dynamic_rule?: DynamicGroupRule
  upstream_managed?: boolean
  role_delegation?: GroupRoleDelegation
}

export type GroupRoleDelegation = {
  roles: string[]
  expression: string
  approved_by: string
  approved_at: string
}

export type DynamicGroupRule = {
  group_id: string
  tenant_id: string
  expression: string
  enabled: boolean
  version: number
  referenced_attributes: string[]
  created_at: string
  updated_at: string
}

export type DynamicGroupPreview = {
  user_id: string
  matched: boolean
  change: 'add' | 'remove' | 'unchanged'
  error_code?: string
}

export type AdminGroupMember = {
  user_id: string
  preferred_username: string
  source?: 'manual' | 'dynamic_rule'
  rule_version?: number
  created_at: string
}

// AdminGroupAgentMember はエージェントの Group の成員である (REQ-IDMANAGEMENT-117)。
export type AdminGroupAgentMember = {
  agent_id: string
  name: string
  status: string
  created_at: string
}

export type AdminUserGroups = {
  groups: AdminGroup[]
  direct_roles: string[]
  group_roles: string[]
  effective_roles: string[]
  role_sources: {
    role: string
    direct: boolean
    groups: { id: string; name: string }[]
    additional_group_count: number
  }[]
}

export type AdminAgent = {
  id: string
  tenant_id: string
  name: string
  description?: string
  kind: 'autonomous' | 'supervised'
  // 所有者は User か Group のどちらか一つである (REQ-IDMANAGEMENT-073)。
  owner_user_id?: string
  owner_group_id?: string
  status: 'active' | 'disabled' | 'killed'
  client_ids: string[]
  created_at: string
  updated_at?: string
  disabled_at?: string
  killed_at?: string
}

export type AgentInventoryFinding = 'owner_missing' | 'dormant' | 'unbound'

export type AgentConfirmedObservation = {
  id: string
  issuer: string
  subject: string
  observed_at: string
  stale: boolean
}

export type AgentInventoryEntry = {
  agent: AdminAgent
  owner_status: 'active' | 'disabled' | 'pending_deletion' | 'missing'
  last_token_issued_at?: string
  missing_client_ids: string[]
  findings: AgentInventoryFinding[]
  confirmed_observations: AgentConfirmedObservation[]
}

export type AgentInventory = {
  dormant_days: number
  agents: AgentInventoryEntry[]
}

export type AgentObservationDecision = 'pending' | 'confirmed' | 'excluded'

export type AgentObservationState = 'unregistered' | 'candidate' | 'confirmed' | 'excluded'

export type AgentObservationMatchReason = 'workload_binding' | 'client_binding'

export type AgentObservation = {
  id: string
  issuer: string
  subject: string
  external_registration_id?: string
  display_name?: string
  resources: string[]
  responsible_candidate?: string
  observed_at: string
  source_token_id: string
  state: AgentObservationState
  stale: boolean
  candidates: { agent_id: string; agent_name: string; reasons: AgentObservationMatchReason[] }[]
  confirmed_agent_id?: string
}

export type AdminTenant = {
  id: string
  realm: string
  display_name: string
  status: 'active' | 'disabled'
  endpoint_style?: 'path' | 'subdomain'
  password_policy_override?: {
    min_length?: number
    max_length?: number
    history_depth?: number
    max_age_days?: number
  }
  max_delegation_depth?: number
  created_at: string
  updated_at?: string
  disabled_at?: string
  quota?: TenantQuota
  usage?: TenantUsage
}

export type TenantQuota = {
  users?: number
  groups?: number
  agents?: number
  applications?: number
  oauth2_clients?: number
  active_sessions?: number
  consents?: number
  active_jobs?: number
  ssf_streams?: number
  audit_events_retained?: number
  export_artifacts_bytes?: number
}

export type TenantUsage = {
  users: number
  groups: number
  agents: number
  applications: number
  oauth2_clients: number
  active_sessions: number
  consents: number
  active_jobs: number
  ssf_streams: number
  audit_events_retained: number
  export_artifacts_bytes: number
}

export type AdminRoleInterface = {
  name: string
  method: string
  path: string
}

export type AdminRolePermission = {
  name: string
  action: string
  description: string
  interfaces: AdminRoleInterface[]
}

// RoleDefinition はテナントで割り当てられるロールの定義である。built_in の admin と system_admin は
// 変更も削除もできない (REQ-IDMANAGEMENT-112)。
export type RoleDefinition = {
  id: string
  name: string
  description: string
  built_in: boolean
  created_at: string
  updated_at: string
}

export type AdminRole = {
  name: string
  description: string
  aliases: string[]
  permissions: AdminRolePermission[]
}

export type AdminSettings = {
  tenant_id: string
  realm: string
  display_name: string
  password_policy_override?: {
    min_length?: number
    max_length?: number
    history_depth?: number
    max_age_days?: number
  }
  password_policy_defaults: {
    min_length: number
    max_length: number
    history_depth: number
    // 0 は有効期限なし。このフィールドを知らない旧サーバでは undefined になる。
    max_age_days?: number
  }
  // Token Exchange の act チェーンに許す深さ。上書きはシステム既定以下に限る。
  max_delegation_depth?: number
  max_delegation_depth_default: number
  // 信頼済みデバイス (remember this device) の有効期間 (秒)。0 と未設定はどちらも
  // 機能無効を意味し、上書きの解除ではない。ceiling は設定できる上限。
  trusted_device_max_age_seconds?: number
  trusted_device_max_age_seconds_ceiling: number
  // 通知メールの locale 解決の第 2 段。未設定ならシステム既定を使う。
  default_locale?: string
  // カタログが同梱翻訳を持つ locale。既定 locale とテンプレート編集の選択肢になる。
  supported_locales: string[]
  quota?: TenantQuota
  usage?: TenantUsage
}

export type AdminIntegrationEndpointCatalog = {
  issuer: string
  oauth: {
    openid_configuration: string
    oauth_authorization_server: string
    authorization_endpoint: string
    token_endpoint: string
    userinfo_endpoint: string
    jwks_uri: string
    revocation_endpoint: string
    introspection_endpoint: string
    end_session_endpoint: string
    registration_endpoint: string
    pushed_authorization_request_endpoint: string
    device_authorization_endpoint: string
  }
  saml: {
    entity_id: string
    metadata_url: string
    sso_url: string
    slo_url: string
    signing_certificate: {
      download_url: string
      fingerprint_sha256: string
      not_before: string
      not_after: string
    }
  }
  ws_federation: {
    realm: string
    metadata_url: string
    passive_logon_url: string
    active_logon_url: string
    metadata_exchange_url: string
  }
  apis: {
    management_api_base_url: string
    scim_base_url: string
    account_api_base_url: string
  }
}

// NotificationTemplateKey は通知の用途を表す固定識別子。テナントは key を追加できない。
export type NotificationTemplateKey =
  | 'password_reset'
  | 'email_verification'
  | 'email_change_confirmation'
  | 'account_security_alert'
  | 'agent_action_approval_request'
  | 'lifecycle_workflow_notification'
  | 'access_review_request'
  | 'provisioning_connection_quarantined'

export type NotificationTemplateSummary = {
  template_key: NotificationTemplateKey
  locale: string
  customized: boolean
  subject: string
  updated_at?: string
}

export type NotificationTemplateList = {
  templates: NotificationTemplateSummary[]
  supported_locales: string[]
}

export type NotificationTemplateDetail = {
  template_key: NotificationTemplateKey
  locale: string
  customized: boolean
  subject: string
  body_text: string
  body_html: string
  from_display_name?: string
  default_subject: string
  default_body_text: string
  default_body_html: string
  // この template_key で使える差し込み変数の許可集合。許可外を含む保存は 400 になる。
  placeholders: string[]
  updated_at?: string
}

export type NotificationTemplateInput = {
  subject: string
  body_text: string
  body_html: string
  from_display_name?: string
}

export type NotificationTemplatePreview = {
  subject: string
  body_text: string
  body_html: string
  from_display_name?: string
}

// テスト送信の宛先は操作者本人に固定されるため、リクエストに宛先は無い。
export type NotificationTemplateTestResult = {
  delivered: boolean
  to: string
}

export type Branding = {
  product_name?: string
  logo_url?: string
  favicon_url?: string
  primary_color?: string
  accent_color?: string
  footer_link_1?: FooterLink
  footer_link_2?: FooterLink
  footer_text?: string
  sign_in_aside?: SignInAside
  updated_at?: string
}

export type SignInAside = {
  mode: 'default' | 'custom' | 'hidden'
  title?: string
  text?: string
}

export type FooterLink = {
  label: string
  url: string
}

export type BrandingUpdateInput = {
  product_name?: string
  primary_color?: string
  accent_color?: string
  footer_link_1?: FooterLink
  footer_link_2?: FooterLink
  footer_text?: string
  sign_in_aside?: SignInAside
}

export type TenantBrandingAssetKind = 'logo' | 'favicon'

export type AttributeType = 'string' | 'number' | 'boolean' | 'date' | 'string_array'

export type AttrVisibility = 'private' | 'self_readable' | 'admin_readable' | 'claim_exposed'

export type UserAttributeDef = {
  write_authority?: 'upstream' | 'local'
  key: string
  label?: string
  type: AttributeType
  multi_valued: boolean
  required: boolean
  editable_by_user: boolean
  unique?: boolean
  case_insensitive?: boolean
  claim_name?: string
  oidc_scope?: string
  visibility: AttrVisibility
  pii: boolean
}

export type AttributeValue = {
  type: AttributeType
  string?: string
  number?: number
  boolean?: boolean
  date?: string
  string_array?: string[]
}

export type TenantUserAttributeSchema = {
  tenant_id: string
  attributes: UserAttributeDef[]
  builtin: UserAttributeDef[]
  created_at: string
  updated_at: string
}

// GroupAttributeDef is intentionally smaller than UserAttributeDef: Group has no
// self-service editor, OIDC claim exposure, or builtin catalog to union against.
export type GroupAttributeDef = {
  key: string
  label?: string
  type: AttributeType
  multi_valued: boolean
  required: boolean
}

export type TenantGroupAttributeSchema = {
  tenant_id: string
  attributes: GroupAttributeDef[]
  created_at: string
  updated_at: string
}

export type AccountProfile = {
  sub: string
  preferred_username: string
  name?: string
  given_name?: string
  family_name?: string
  email?: string
  email_verified: boolean
  mfa_enrolled: boolean
  status: string
  attributes: Record<string, AttributeValue>
  readable_attributes: UserAttributeDef[]
  editable_attributes: UserAttributeDef[]
}

export type AccountSummary = {
  sub: string
  preferred_username: string
  name?: string
  email?: string
  email_verified: boolean
  mfa_enrolled: boolean
  status: string
  last_login_at?: string
  password_changed_at?: string
  required_actions: string[]
}

export type AccountConsent = {
  client_id: string
  client_name: string
  scopes: string[]
  state: string
  granted_at: string
  expires_at: string
}

export type MyApplication = {
  id: string
  name: string
  kind: ApplicationKind
  icon_url?: string
  launch_url?: string
  category_ids: string[]
}

export type PortalCategory = {
  id: string
  name: string
}

export type AccountMfaFactor = {
  type: string
  label?: string
  created_at: string
  last_used_at?: string
}

export type WebAuthnCredentialSummary = {
  credential_id: string
  label?: string
  transports: string[]
  created_at: string
  last_used_at?: string
}

export type RecoveryCodeStatus = {
  generated_at?: string
  total: number
  remaining: number
}

export type AccountSecurity = {
  password_changed_at?: string
  totp_enrolled: boolean
  factors: AccountMfaFactor[]
  webauthn_credentials: WebAuthnCredentialSummary[]
  recovery_codes: RecoveryCodeStatus
  mfa_enforcement_start_at?: string
}

export type TotpEnrollmentStart = {
  secret: string
  otpauth_uri: string
  account_name: string
  issuer: string
}

export type AccountSignInActivity = {
  occurred_at: string
  amr: string[]
}

export type AccountSession = {
  id: string
  current: boolean
  amr: string[]
  acr: string
  started_at: string
  expires_at: string
}

// AdminSessionRecord is the admin projection of a LoginSession.
// Unlike AccountSession it has no `current` marker (the operator and the
// target user are different people) and includes user_id/last_seen_at.
export type AdminSessionRecord = {
  id: string
  user_id: string
  amr: string[]
  acr: string
  started_at: string
  last_seen_at: string
  expires_at: string
}

export type BrowserFlowResponse = {
  next?: string
  redirect_to?: string
}

export type ApiTokenScope =
  | 'users:read'
  | 'users:write'
  | 'groups:read'
  | 'groups:write'
  | 'agents:read'
  | 'agents:write'
  | 'agent-observations:import'
  | 'sessions:read'
  | 'sessions:write'
  | 'consents:read'
  | 'consents:write'
  | 'lifecycle-workflows:read'
  | 'lifecycle-workflows:write'
  | 'access-reviews:read'
  | 'access-reviews:write'
  | 'tenants:read'
  | 'tenants:write'
  | 'settings:read'
  | 'settings:write'
  | 'signing-keys:read'
  | 'signing-keys:write'
  | 'audit:read'
  | 'applications:read'
  | 'applications:write'
  | 'oauth-clients:read'
  | 'oauth-clients:write'
  | 'mcp-resource-servers:read'
  | 'mcp-resource-servers:write'
  | 'saml:read'
  | 'saml:write'
  | 'wsfed:read'
  | 'wsfed:write'
  | 'provisioning:read'
  | 'provisioning:write'
  | 'connectors:read'
  | 'connectors:write'
  | 'scim:users:read'
  | 'scim:users:write'
  | 'scim:groups:read'
  | 'scim:groups:write'
  | 'account:read'
  | 'account:write'
  | 'account:mfa:write'
  | 'account:sessions:write'
  | 'account:consents:write'
  | 'account:password:write'

export type ApiToken = {
  id: string
  jti: string
  user_id: string
  client_id: string
  description?: string
  scopes: ApiTokenScope[]
  audience: string
  dpop_jkt?: string
  created_at: string
  expires_at?: string
  revoked_at?: string
}

export type DelegableAgent = {
  agent_id: string
  name: string
  owner_name?: string
}

export type AccountAgentDelegation = {
  agent_id: string
  agent_name: string
  owner_name?: string
  scopes: string[]
  state: string
  granted_at: string
  expires_at: string
  last_used_at?: string
}

export type AdminAgentDelegation = {
  user_id: string
  preferred_username?: string
  agent_id: string
  agent_name: string
  scopes: string[]
  state: 'granted' | 'revoked' | 'expired'
  granted_at: string
  expires_at: string
  revoked_at?: string
  last_used_at?: string
}

export type UpstreamOAuthConnectorStatus = 'active' | 'disabled'
export type UpstreamOAuthConnectionStatus = 'active' | 'reauthorization_required'

export type UpstreamOAuthConnector = {
  id: string
  tenant_id: string
  name: string
  status: UpstreamOAuthConnectorStatus
  authorization_endpoint: string
  token_endpoint: string
  revocation_endpoint?: string
  client_id: string
  // none は自動で登録した公開クライアントだけが持つ。
  token_endpoint_auth_method: 'client_secret_basic' | 'client_secret_post' | 'none'
  client_secret_configured: boolean
  registration_method: UpstreamOAuthRegistrationMethod
  // issuer と resource は、検出で登録した外部サービスだけが持つ。
  issuer?: string
  resource?: string
  allowed_scopes: string[]
  created_at: string
  updated_at: string
}

export type UpstreamOAuthRegistrationMethod = 'manual' | 'client_id_metadata_document' | 'dynamic'

// UpstreamOAuthDiscoveredServer は、中継先の URL から検出した認可サーバーである (REQ-UPSTREAMOAUTH-020)。
export type UpstreamOAuthDiscoveredServer = {
  issuer: string
  resource: string
  authorization_endpoint: string
  token_endpoint: string
  revocation_endpoint?: string
  scopes: string[]
  registration_method: UpstreamOAuthRegistrationMethod
}

export type UpstreamOAuthDiscoveryFailure =
  | 'authentication_not_required'
  | 'metadata_not_found'
  | 'metadata_invalid'
  | 'resource_mismatch'
  | 'authorization_server_metadata_not_found'
  | 'authorization_server_metadata_invalid'
  | 'issuer_mismatch'
  | 'pkce_not_supported'
  | 'unreachable'

export type UpstreamOAuthDiscovery = {
  authentication: 'idmagic_token' | 'upstream_oauth' | 'unknown'
  authorization_server?: UpstreamOAuthDiscoveredServer
  failure?: UpstreamOAuthDiscoveryFailure
}

// UpstreamOAuthDiscoveredConnectorInput は、検出した認可サーバーへの登録である。資格情報を省くと自動で登録する。
export type UpstreamOAuthDiscoveredConnectorInput = {
  name: string
  issuer: string
  allowed_scopes: string[]
  client_id?: string
  client_secret?: string
}

export type UpstreamOAuthConnectorCreateInput = {
  name: string
  authorization_endpoint: string
  token_endpoint: string
  revocation_endpoint?: string
  client_id: string
  token_endpoint_auth_method?: UpstreamOAuthConnector['token_endpoint_auth_method']
  client_secret: string
  allowed_scopes: string[]
}

export type UpstreamOAuthMyConnection = {
  connector_id: string
  connector_name: string
  connector_status: UpstreamOAuthConnectorStatus
  status?: UpstreamOAuthConnectionStatus
  granted_scopes: string[]
  last_used_at?: string
}

// Cross App Access の許可 (REQ-OAUTH2-072)。
export type CrossAppAccessIssuePolicy = {
  tenant_id: string
  id: string
  client_id: string
  audience: string
  relying_party_client_id: string
  target_client_id: string
  resources: string[]
  scopes: string[]
  authorization_detail_types: string[]
  release_email: boolean
  created_at: string
}

export type CrossAppAccessRedeemPolicy = {
  tenant_id: string
  id: string
  provider_id: string
  client_id: string
  scopes: string[]
  created_at: string
}

export type RelationRewriteKind = 'direct' | 'computed_userset' | 'tuple_to_userset'

export type RelationRewrite = {
  kind: RelationRewriteKind
  computed_relation?: string
  tupleset_relation?: string
  direct_subject_types?: string[]
}

export type RelationDefinition = {
  name: string
  rewrites: RelationRewrite[]
}

export type ResourceTypeDefinition = {
  name: string
  relations: RelationDefinition[]
}

export type AuthorizationModel = {
  id: string
  tenant_id: string
  version: number
  resource_types: ResourceTypeDefinition[]
  created_at: string
}

export type PublishedAuthorizationModel = {
  authorization_model: AuthorizationModel
  consistency: string
}

export type RelationTuple = {
  resource_type: string
  resource_id: string
  relation: string
  subject_type: string
  subject_id: string
  subject_relation?: string
}

export type RelationTupleFilters = {
  resource_type?: string
  resource_id?: string
  relation?: string
  subject_type?: string
  subject_id?: string
}

export type RelationTupleWriteInput = {
  writes?: RelationTuple[]
  deletes?: RelationTuple[]
}

export type RelationTupleWriteResult = {
  written_count: number
  deleted_count: number
  consistency: string
}

export type FgaActor = {
  type: string
  id: string
}

export type CheckAccessInput = {
  resource_type: string
  resource_id: string
  relation: string
  subject_type: string
  subject_id: string
  actor_chain?: FgaActor[]
}

export type FgaCheckResult = {
  permitted: boolean
  reasons: string[]
}

export type DirectoryConnectorStatus = 'awaiting_enrollment' | 'active' | 'disabled'

// DirectoryConnector は登録トークンもそのハッシュも含まない。トークンは DirectoryConnectorEnrollmentGrant だけが運ぶ。
export type DirectoryConnector = {
  id: string
  display_name: string
  status: DirectoryConnectorStatus
  created_at: string
  enrollment_expires_at?: string
  enrolled_at?: string
  key_id?: string
  last_seen_at?: string
  disabled_at?: string
  delegated_authentication_enabled?: boolean
  encryption_key_id?: string
  scim_source_token_id?: string
  scim_upn_attribute?: string
  accidental_deletion_count_threshold: number
  accidental_deletion_percent_threshold: number
}

export type DirectoryPasswordResult =
  | 'accepted'
  | 'invalid_credentials'
  | 'account_locked'
  | 'account_disabled'
  | 'account_expired'
  | 'password_expired'
  | 'password_change_required'
  | 'connector_unavailable'
  | 'directory_unavailable'

export type DirectoryConnectorEnrollmentGrant = {
  connector: DirectoryConnector
  enrollment_token: string
}

export type IngestionRunCounts = {
  batches: number
  items: number
  created: number
  updated: number
  unchanged: number
  deleted: number
  failed: number
  disabled: number
  deleted_groups: number
}

export type DirectoryIngestionProtection = {
  candidate_count: number
  active_count: number
  group_candidate_count: number
  group_count: number
  accidental_deletion_count_threshold: number
  accidental_deletion_percent_threshold: number
  held_at: string
  approved_at?: string
  approved_by?: string
  discarded_at?: string
}

export type IngestionRunSummary = {
  id: string
  mode: 'full' | 'incremental'
  status: 'running' | 'awaiting_approval' | 'applying' | 'discarded' | 'completed' | 'superseded'
  started_at: string
  completed_at?: string
  protection?: DirectoryIngestionProtection
  counts: IngestionRunCounts
}

export type IngestionRunFailure = {
  kind: 'user' | 'group'
  batch_id: string
  external_id: string
  error: string
}

export type IngestionRunDetail = IngestionRunSummary & {
  failures: IngestionRunFailure[] | null
}

export type AgentGuardrailAction = 'deny' | 'require_approval'

export type AgentAccessSummary = {
  as_of: string
  last_token_issued_at?: string
  clients: Array<{
    client_id: string
    name?: string
    scopes: string[]
    missing: boolean
    last_token_issued_at?: string
  }>
  delegations: Array<{
    user_id: string
    scopes: string[]
    state: 'granted' | 'revoked'
    granted_at: string
    expires_at: string
    revoked_at?: string
    active: boolean
  }>
}

export type AgentGuardrailLimits = {
  allowed_resources?: string[]
  allowed_authorization_detail_types?: string[]
  issuance_rate?: { max_issuances: number; window_seconds: number }
  max_token_ttl_seconds?: number
  expires_at?: string
  max_delegation_depth?: number
  require_approval?: boolean
  on_violation?: {
    allowed_resources?: AgentGuardrailAction
    allowed_authorization_detail_types?: AgentGuardrailAction
    issuance_rate?: AgentGuardrailAction
    expires_at?: AgentGuardrailAction
  }
}

export type AgentGuardrailPolicy = AgentGuardrailLimits & {
  agent_id?: string
  version: string
  updated_at: string
}

export type AgentGuardrailPolicySet = {
  agent?: AgentGuardrailPolicy
  tenant_default?: AgentGuardrailPolicy
}
