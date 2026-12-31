// Code generated from spec/idmagic/main.tsp by mise run generate-contract; DO NOT EDIT.

export type IssueApiTokenHttpRequest = {
  description: string
  scopes: Array<ApiTokenScope>
  expiry_days: number
  dpop_jkt?: string
}

export type IssueApiTokenHttpResponse = {
  token: string
  meta: ApiTokenMetadata
}

export type IssuePersonalApiTokenHttpRequest = {
  description: string
  scopes: Array<PersonalApiTokenScope>
  expiry_days: number
  dpop_jkt?: string
}

export type ListApiTokensHttpResponse = {
  tokens: Array<ApiTokenMetadata>
}

export type CreateApplicationCategoryHttpResponse = {
  category: AdminApplicationCategoryResponse
}

export type Microsoft365ApplicationRequest = {
  entra_tenant_id: string
  assignments?: Array<ApplicationAssignmentRequest>
}

export type Microsoft365ApplicationResponse = {
  application_id: string
}

export type UpdateApplicationCategoryHttpResponse = {
  category: AdminApplicationCategoryResponse
}

export type DiscoverIdentityProvidersHttpResponse = {
  providers: Array<ExternalIdentityProviderSummary>
}

export type ListIdentityProviderConnectionsHttpResponse = {
  connections: Array<IdentityProviderConnection>
}

export type ListLinkedExternalIdentitiesHttpResponse = {
  identities: Array<LinkedExternalIdentity>
}

export type NegotiateAvailability = {
  enabled: boolean
  automatic: boolean
}

export type NegotiateRequest = {
  return_to?: string
}

export type NegotiateResult = {
  redirect_to?: string
}

export type PreviewIdentityProviderMappingHttpRequest = {
  claims: Record<string, unknown>
}

export type PreviewIdentityProviderMappingHttpResponse = {
  preview: ExternalIdentityClaimsPreview
}

export type ResetPasswordWithTokenHttpResponse = {
  status: string
}

export type SubmitBrowserLoginHttpRequest = {
  username: string
  password: string
  return_to?: string
}

export type TestIdentityProviderConnectionHttpResponse = {
  result: IdentityProviderConnectionTestResult
}

export type CheckMcpAssignmentHttpResponse = {
  result: McpAssignmentCheckResult
}

export type ListMcpAssignmentsHttpResponse = {
  tuples: Array<McpAssignment>
  consistency: string
}

export type WriteMcpAssignmentsHttpResponse = {
  written_count: number
  deleted_count: number
  consistency: string
}

export type AccessCondition = {
  network_allow_cidrs?: Array<string>
  reauth_max_age_seconds?: number
  min_sign_in_risk?: SignInRiskLevelCondition
  min_user_risk?: SignInRiskLevelCondition
}

export type AccountAgentDelegationListResponse = {
  delegations: Array<AccountAgentDelegationResponse>
}

export type AccountAgentDelegationResponse = {
  agent_id: string
  agent_name: string
  owner_name?: string
  scopes: Array<string>
  state: ConsentState
  granted_at: string
  expires_at: string
  last_used_at?: string
}

export type AccountApprovalDecisionRequest = {
  decision: string
}

export type AccountApprovalRequest = {
  tool_name?: string
  id: string
  client_id: string
  client_name: string
  agent_name?: string
  resource_server_name?: string
  scopes: Array<string>
  authorization_details?: Array<AuthorizationDetail>
  binding_message?: string
  requested_at: string
  expires_at: string
}

export type AccountApprovalRequestListResponse = {
  approval_requests: Array<AccountApprovalRequest>
}

export type AccountConsentListResponse = {
  consents: Array<AccountConsentResponse>
}

export type AccountConsentResponse = {
  client_id: string
  client_name: string
  scopes: Array<string>
  state: ConsentState
  granted_at: string
  expires_at: string
}

export type AccountContextResponse = {
  csrf_token: string
  id: string
  preferred_username?: string
  tenant_id?: string
  realm?: string
  tenant_display_name?: string
  roles?: Array<string>
}

export type AccountDataExport = {
  exported_at: string
  profile: AccountProfileResponse
  consents: Array<AccountDataExportConsent>
}

export type AccountDataExportConsent = {
  client_id: string
  scopes: Array<string>
  state: ConsentState
  granted_at: string
  expires_at: string
}

export type AccountEmailChangeConfirm = {
  token: string
}

export type AccountEmailChangeRequest = {
  new_email: string
}

export type AccountLinkingPolicy = 'none' | 'verified_email'

export type AccountMfaFactor = {
  type: MfaFactorType
  label?: string
  created_at: string
  last_used_at?: string
}

export type AccountNotificationCategoryPreference = {
  category: SecurityNotificationCategory
  mandatory: boolean
  enabled: boolean
}

export type AccountNotificationPreferences = {
  categories: Array<AccountNotificationCategoryPreference>
}

export type AccountProfileResponse = {
  id: string
  preferred_username: string
  name?: string
  given_name?: string
  family_name?: string
  email?: string
  email_verified: boolean
  mfa_enrolled: boolean
  status: UserStatus
  attributes: Record<string, AttributeValue>
  readable_attributes: Array<UserAttributeDef>
  editable_attributes: Array<UserAttributeDef>
}

export type AccountProfileUpdateRequest = {
  name?: string
  given_name?: string
  family_name?: string
  attributes?: Record<string, AttributeValue>
}

export type AccountSecurityResponse = {
  password_changed_at?: string
  totp_enrolled: boolean
  factors: Array<AccountMfaFactor>
  webauthn_credentials: Array<WebAuthnCredentialSummary>
  recovery_codes: RecoveryCodeStatus
  mfa_enforcement_start_at?: string
}

export type AccountSession = {
  id: string
  current: boolean
  amr: Array<string>
  acr: string
  started_at: string
  expires_at: string
}

export type AccountSessionListResponse = {
  sessions: Array<AccountSession>
}

export type AccountSummary = {
  id: string
  preferred_username: string
  name?: string
  email?: string
  email_verified: boolean
  mfa_enrolled: boolean
  status: UserStatus
  last_login_at?: string
  password_changed_at?: string
  required_actions: Array<RequiredAction>
}

export type AccountTrustedDevice = {
  id: string
  current: boolean
  label?: string
  created_at: string
  last_used_at: string
  expires_at: string
}

export type AccountTrustedDeviceListResponse = {
  devices: Array<AccountTrustedDevice>
  max_age_seconds: number
}

export type AdminAgentDelegationListResponse = {
  delegations: Array<AdminAgentDelegationResponse>
}

export type AdminAgentDelegationResponse = {
  user_id: string
  preferred_username?: string
  agent_id: string
  agent_name: string
  scopes: Array<string>
  state: ConsentState
  granted_at: string
  expires_at: string
  revoked_at?: string
  last_used_at?: string
}

export type AdminApiEndpointSet = {
  management_api_base_url: string
  scim_base_url: string
  account_api_base_url: string
}

export type AdminApplicationCategoryListResponse = {
  categories: Array<AdminApplicationCategoryResponse>
}

export type AdminApplicationCategoryRequest = {
  name: string
  position?: number
}

export type AdminApplicationCategoryResponse = {
  id: string
  name: string
  position: number
  created_at: string
  updated_at: string
}

export type AdminApplicationCreateRequest = {
  name: string
  type: ApplicationProvisionType
  launch_url?: string
  redirect_uris?: Array<string>
  client_id_metadata_document?: string
  scope?: string
  client_type?: ClientType
  token_endpoint_auth_method?: TokenEndpointAuthMethod
  jwks_uri?: string
  tls_client_auth_subject_dn?: string
  wtrealm?: string
  reply_urls?: Array<string>
  name_id_format?: string
  name_id_source?: string
  entity_id?: string
  acs_urls?: Array<string>
  slo_url?: string
  sign_response?: boolean
  want_authn_requests_signed?: boolean
  authn_request_signing_certificate_pem?: string
  idp_profile_id?: string
}

export type AdminApplicationCreateResponse = {
  application: AdminApplicationResponse
  client_id?: string
  client_secret?: string
}

export type AdminApplicationDetailResponse = {
  application: AdminApplicationResponse
  oidc?: ApplicationOidcConfig
  wsfed?: ApplicationWsFedConfig
  saml?: ApplicationSamlConfig
  sign_in_policy: AppSignInPolicyResponse
}

export type AdminApplicationListResponse = {
  applications: Array<AdminApplicationResponse>
}

export type AdminApplicationResponse = {
  id: string
  deletion_protected?: boolean
  name: string
  kind: ApplicationKind
  status: ApplicationStatus
  icon_url?: string
  icon_object_key?: string
  launch_url?: string
  protocol?: ApplicationProtocol
  category_ids: Array<string>
  category_names: Array<string>
  protocol_summary?: string
  assigned_subject_count: number
  sign_in_policy_summary: string
  created_at: string
  updated_at: string
}

export type AdminApplicationUpdateRequest = {
  name?: string
  status?: ApplicationStatus
  launch_url?: string
}

export type AdminAuditEventListResponse = {
  events: Array<AdminAuditEventResponse>
}

export type AdminAuditEventResponse = {
  id: string
  tenant_id: string
  type: string
  occurred_at: string
  payload: Record<string, unknown>
}

export type AdminConsentListResponse = {
  consents: Array<AdminConsentResponse>
}

export type AdminConsentResponse = {
  user_id: string
  preferred_username?: string
  client_id: string
  client_name: string
  scopes: Array<string>
  state: ConsentState
  granted_at: string
  expires_at: string
  revoked_at?: string
}

export type AdminFederationCertificate = {
  download_url: string
  fingerprint_sha256: string
  not_before: string
  not_after: string
}

export type AdminIntegrationEndpointCatalog = {
  issuer: string
  oauth: AdminOAuthEndpointSet
  saml: AdminSamlIdentityProviderEndpointSet
  ws_federation: AdminWsFederationEndpointSet
  apis: AdminApiEndpointSet
}

export type AdminJobListResponse = {
  jobs: Array<AdminJobResponse>
}

export type AdminJobResponse = {
  id: string
  tenant_id: string
  kind: JobKind
  lane: ExecutionLane
  status: JobStatus
  attempts: number
  max_attempts: number
  error?: string
  progress?: JobProgress
  lease_owner?: string
  lease_expires_at?: string
  run_at: string
  created_at: string
  updated_at: string
}

export type AdminKeyListResponse = {
  keys: Array<AdminKeyResponse>
}

export type AdminKeyResponse = {
  usage: KeyUsage
  scope_id: string
  prepared: boolean
  signing_certificate?: string
  certificate_fingerprint_sha256?: string
  expires_at?: string
  kid: string
  alg: SignatureAlgorithm | 'RS256'
  active: boolean
  created_at: string
  public_jwk: JWK
}

export type AdminOAuth2ClientCreateRequest = {
  client_id_metadata_document?: string
  redirect_uris?: Array<string>
  client_name?: string
  client_type?: ClientType
  grant_types?: Array<GrantType>
  response_types?: Array<ResponseType>
  token_endpoint_auth_method?: TokenEndpointAuthMethod
  scope?: string
  jwks_uri?: string
  jwks?: JWKS
  tls_client_auth_subject_dn?: string
  id_token_signed_response_alg?: IDTokenSigningAlgorithm
  fapi_profile?: FapiProfile
  require_pkce?: boolean
  require_pushed_authorization_requests?: boolean
  dpop_bound_access_tokens?: boolean
  backchannel_logout_uri?: string
  backchannel_logout_session_required?: boolean
  frontchannel_logout_uri?: string
  frontchannel_logout_session_required?: boolean
}

export type AdminOAuth2ClientCreateResponse = {
  client: AdminOAuth2ClientResponse
  client_secret?: string
}

export type AdminOAuth2ClientListResponse = {
  clients: Array<AdminOAuth2ClientResponse>
}

export type AdminOAuth2ClientResponse = {
  tenant_id: string
  client_id: string
  client_name?: string
  client_type: ClientType
  redirect_uris: Array<string>
  grant_types: Array<GrantType>
  response_types: Array<ResponseType>
  token_endpoint_auth_method: TokenEndpointAuthMethod
  scope: string
  require_pkce: boolean
  jwks_uri?: string
  jwks?: JWKS
  tls_client_auth_subject_dn?: string
  id_token_signed_response_alg: IDTokenSigningAlgorithm
  require_pushed_authorization_requests: boolean
  dpop_bound_access_tokens: boolean
  fapi_profile: FapiProfile
  backchannel_logout_uri?: string
  backchannel_logout_session_required: boolean
  frontchannel_logout_uri?: string
  frontchannel_logout_session_required: boolean
  created_at: string
  updated_at: string
}

export type AdminOAuth2ClientUpdateRequest = {
  client_name?: string
  redirect_uris?: Array<string>
  grant_types?: Array<GrantType>
  response_types?: Array<ResponseType>
  scope?: string
  require_pkce?: boolean
  require_pushed_authorization_requests?: boolean
  dpop_bound_access_tokens?: boolean
  backchannel_logout_uri?: string
  backchannel_logout_session_required?: boolean
  frontchannel_logout_uri?: string
  frontchannel_logout_session_required?: boolean
}

export type AdminOAuthEndpointSet = {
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

export type AdminRequiredActionRequest = {
  action: RequiredAction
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
  interfaces: Array<AdminRoleInterface>
}

export type AdminRolePolicy = {
  name: string
  description: string
  aliases: Array<string>
  permissions: Array<AdminRolePermission>
}

export type AdminRotateKeyRequest = {
  action?: 'rotate' | 'prepare' | 'activate'
  kid?: string
  trust_updated?: boolean
  scope_id?: string
  usage?: KeyUsage
}

export type AdminRotateKeyResponse = {
  next: AdminKeyResponse
  previous?: AdminKeyResponse
}

export type AdminSamlIdentityProviderEndpointSet = {
  entity_id: string
  metadata_url: string
  sso_url: string
  slo_url: string
  signing_certificate: AdminFederationCertificate
}

export type AdminSettingsResponse = {
  tenant_id: string
  realm: string
  display_name: string
  password_policy_override?: PasswordPolicyOverride
  password_policy_defaults: PasswordPolicyDefaults
  max_delegation_depth?: number
  max_delegation_depth_default: number
  trusted_device_max_age_seconds?: number
  trusted_device_max_age_seconds_ceiling: number
  default_locale?: string
  supported_locales: Array<string>
  quota?: TenantQuota
  usage?: TenantUsage
}

export type AdminSettingsUpdateRequest = {
  display_name?: string
  password_policy_override?: PasswordPolicyOverride
  max_delegation_depth?: number
  trusted_device_max_age_seconds?: number
  default_locale?: string
}

export type AdminUserCreateRequest = {
  preferred_username: string
  password: string
  name?: string
  email?: string
  email_verified?: boolean
  roles?: Array<string>
}

export type AdminUserListResponse = {
  users: Array<AdminUserResponse>
  total_users?: number
}

export type AdminUserResponse = {
  id: string
  preferred_username: string
  name?: string
  given_name?: string
  family_name?: string
  email?: string
  email_verified: boolean
  mfa_enrolled: boolean
  roles: Array<string> | null
  effective_roles?: Array<string>
  status: UserStatus
  attributes?: Record<string, AttributeValue>
  required_actions?: Array<RequiredAction>
  last_login_at?: string
  password_changed_at?: string
  disabled_at?: string
  pending_deletion_at?: string
  purge_after?: string
  created_at: string
  updated_at: string
  scim_source?: string
}

export type AdminUserUpdateRequest = {
  preferred_username?: string
  name?: string
  given_name?: string
  family_name?: string
  email?: string
  email_verified?: boolean
  roles?: Array<string>
  attributes?: Record<string, AttributeValue>
}

export type AdminWsFederationEndpointSet = {
  realm: string
  metadata_url: string
  passive_logon_url: string
  active_logon_url: string
  metadata_exchange_url: string
}

export type AgentAccessClient = {
  client_id: string
  name?: string
  scopes: Array<string>
  missing: boolean
  last_token_issued_at?: string
}

export type AgentAccessDelegation = {
  user_id: string
  scopes: Array<string>
  state: ConsentState
  granted_at: string
  expires_at: string
  revoked_at?: string
  active: boolean
}

export type AgentAccessSummary = {
  as_of: string
  last_token_issued_at?: string
  clients: Array<AgentAccessClient>
  delegations: Array<AgentAccessDelegation>
}

export type AgentConfirmedObservation = {
  id: string
  issuer: string
  subject: string
  observed_at: string
  stale: boolean
}

export type AgentCredentialBindRequest = {
  client_id: string
}

export type AgentDelegationGrantRequest = {
  agent_id: string
  scopes: Array<string>
  expires_at?: string
}

export type AgentGuardrailIssuanceRate = {
  max_issuances: number
  window_seconds: number
}

export type AgentGuardrailOnViolation = {
  allowed_resources?: AgentGuardrailViolationAction
  allowed_authorization_detail_types?: AgentGuardrailViolationAction
  issuance_rate?: AgentGuardrailViolationAction
  expires_at?: AgentGuardrailViolationAction
}

export type AgentGuardrailPolicy = {
  allowed_resources?: Array<string>
  allowed_authorization_detail_types?: Array<BuiltinAuthorizationDetailType>
  issuance_rate?: AgentGuardrailIssuanceRate
  max_token_ttl_seconds?: number
  expires_at?: string
  max_delegation_depth?: number
  require_approval?: boolean
  on_violation?: AgentGuardrailOnViolation
  agent_id?: string
  version: string
  updated_at: string
}

export type AgentGuardrailPolicyRequest = {
  allowed_resources?: Array<string>
  allowed_authorization_detail_types?: Array<BuiltinAuthorizationDetailType>
  issuance_rate?: AgentGuardrailIssuanceRate
  max_token_ttl_seconds?: number
  expires_at?: string
  max_delegation_depth?: number
  require_approval?: boolean
  on_violation?: AgentGuardrailOnViolation
  expected_version: string
}

export type AgentGuardrailPolicySet = {
  agent?: AgentGuardrailPolicy
  tenant_default?: AgentGuardrailPolicy
}

export type AgentGuardrailViolationAction = 'deny' | 'require_approval'

export type AgentInventoryEntry = {
  agent: AgentSummaryResponse
  owner_status: AgentOwnerStatus
  last_token_issued_at?: string
  missing_client_ids: Array<string>
  findings: Array<AgentInventoryFinding>
  confirmed_observations: Array<AgentConfirmedObservation>
}

export type AgentInventoryFinding = 'owner_missing' | 'dormant' | 'unbound'

export type AgentInventoryResponse = {
  dormant_days: number
  agents: Array<AgentInventoryEntry>
}

export type AgentKind = 'autonomous' | 'supervised'

export type AgentListResponse = {
  agents: Array<AgentSummaryResponse>
}

export type AgentObservationCandidate = {
  agent_id: string
  agent_name: string
  reasons: Array<AgentObservationMatchReason>
}

export type AgentObservationEntry = {
  id: string
  issuer: string
  subject: string
  external_registration_id?: string
  display_name?: string
  resources: Array<string>
  responsible_candidate?: string
  observed_at: string
  source_token_id: string
  state: AgentObservationState
  stale: boolean
  candidates: Array<AgentObservationCandidate>
  confirmed_agent_id?: string
}

export type AgentObservationInput = {
  issuer: string
  subject: string
  external_registration_id?: string
  display_name?: string
  resources?: Array<string>
  responsible_candidate?: string
  observed_at: string
}

export type AgentObservationListResponse = {
  observations: Array<AgentObservationEntry>
}

export type AgentObservationMatchReason = 'workload_binding' | 'client_binding'

export type AgentObservationState = 'unregistered' | 'candidate' | 'confirmed' | 'excluded'

export type AgentOwnerStatus = 'active' | 'disabled' | 'pending_deletion' | 'missing'

export type AgentRegisterRequest = {
  name: string
  description?: string
  kind: AgentKind
  owner_user_id?: string
  owner_group_id?: string
}

export type AgentSignInPolicy = {
  agent_id: string
  rules: Array<SignInRule>
  created_at: string
  updated_at: string
}

export type AgentSignInPolicyRequest = {
  rules: Array<SignInRule>
}

export type AgentSignInPolicyResponse = {
  policy: AgentSignInPolicy
  tenant_default: TenantDefaultSignInPolicy
  effective_rules: Array<SignInRule>
  weaker_than_default: boolean
}

export type AgentStatus = 'active' | 'disabled' | 'killed'

export type AgentSummaryResponse = {
  id: string
  tenant_id: string
  name: string
  description?: string
  kind: AgentKind
  owner_user_id?: string
  owner_group_id?: string
  status: AgentStatus
  client_ids: Array<string>
  created_at: string
  updated_at?: string
  disabled_at?: string
  killed_at?: string
}

export type AgentUpdateRequest = {
  name?: string
  description?: string
  kind?: AgentKind
  owner_user_id?: string
  owner_group_id?: string
}

export type AgentWorkloadBindingCreateRequest = {
  subject_pattern: string
  agent_id: string
}

export type AgentWorkloadBindingListResponse = {
  bindings: Array<AgentWorkloadBindingResponse>
}

export type AgentWorkloadBindingPreviewRequest = {
  subject?: string
  subject_pattern?: string
  exclude_binding_id?: string
}

export type AgentWorkloadBindingPreviewResponse = {
  matches: Array<AgentWorkloadBindingResponse>
  possible_overlaps: Array<AgentWorkloadBindingResponse>
  candidate_matches?: boolean
}

export type AgentWorkloadBindingResponse = {
  id: string
  tenant_id: string
  trust_bundle_id: string
  subject_pattern: string
  agent_id: string
  status: AgentWorkloadBindingStatus
  created_at: string
  updated_at?: string
  disabled_at?: string
}

export type AgentWorkloadBindingStatus = 'enabled' | 'disabled'

export type AgentWorkloadBindingUpdateRequest = {
  subject_pattern?: string
  agent_id?: string
}

export type ApiTokenMetadata = {
  id: string
  jti: string
  description: string
  scopes: Array<ApiTokenScope>
  user_id: string
  audience: string
  dpop_jkt?: string
  created_at: string
  expires_at?: string
  revoked_at?: string
}

export type ApiTokenScope = 'users:read' | 'users:write' | 'groups:read' | 'groups:write' | 'agents:read' | 'agents:write' | 'agent-observations:import' | 'sessions:read' | 'sessions:write' | 'consents:read' | 'consents:write' | 'tenants:read' | 'tenants:write' | 'settings:read' | 'settings:write' | 'signing-keys:read' | 'signing-keys:write' | 'audit:read' | 'jobs:read' | 'jobs:cancel' | 'applications:read' | 'applications:write' | 'oauth-clients:read' | 'oauth-clients:write' | 'mcp-resource-servers:read' | 'mcp-resource-servers:write' | 'saml:read' | 'saml:write' | 'wsfed:read' | 'wsfed:write' | 'provisioning:read' | 'provisioning:write' | 'workload-identity:read' | 'workload-identity:write' | 'shared-signals:read' | 'shared-signals:write' | 'scim:users:read' | 'scim:users:write' | 'scim:groups:read' | 'scim:groups:write' | 'account:read' | 'account:write' | 'account:mfa:write' | 'account:sessions:write' | 'account:consents:write' | 'account:password:write'

export type AppSignInPolicy = {
  application_id: string
  rules: Array<SignInRule>
  created_at: string
  updated_at: string
}

export type AppSignInPolicyRequest = {
  rules: Array<SignInRule>
}

export type AppSignInPolicyResponse = {
  policy: AppSignInPolicy
  tenant_default: TenantDefaultSignInPolicy
  effective_rules: Array<SignInRule>
  weaker_than_default: boolean
}

export type ApplicationAssignmentListResponse = {
  assignments: Array<ApplicationAssignmentResponse>
}

export type ApplicationAssignmentRequest = {
  subject_type: AssignmentSubjectType
  subject_id: string
  visibility?: AssignmentVisibility
}

export type ApplicationAssignmentResponse = {
  subject_type: AssignmentSubjectType
  subject_id: string
  visibility: AssignmentVisibility
  created_at: string
  updated_at: string
}

export type ApplicationCategoriesRequest = {
  category_ids: Array<string>
}

export type ApplicationClientSecretCredentialMetadata = {
  credential_id: string
  created_at: string
  expires_at?: string
  revoked_at?: string
  status: ClientSecretCredentialStatus
}

export type ApplicationFromTemplateRequest = {
  template_id: string
  name?: string
  inputs: Record<string, string>
}

export type ApplicationFromTemplateResponse = {
  application: AdminApplicationResponse
}

export type ApplicationIconUploadResponse = {
  application: AdminApplicationResponse
}

export type ApplicationKind = 'federated' | 'weblink' | 'service'

export type ApplicationOidcConfig = {
  client_id: string
  client_id_metadata_document?: string
  client_type: ClientType
  redirect_uris: Array<string>
  grant_types: Array<GrantType>
  response_types: Array<ResponseType>
  token_endpoint_auth_method: TokenEndpointAuthMethod
  scope: string
  require_pushed_authorization_requests: boolean
  dpop_bound_access_tokens: boolean
  fapi_profile: FapiProfile
  client_secret_rotatable: boolean
  secret_credentials: Array<ApplicationClientSecretCredentialMetadata>
  sub_source_attribute?: string
  rules: Array<ClaimMappingRule>
  mcp_entitlement_resource_ids: Array<string>
}

export type ApplicationOidcConfigUpdateRequest = {
  mcp_entitlement_resource_ids?: Array<string>
  redirect_uris?: Array<string>
  grant_types?: Array<GrantType>
  response_types?: Array<ResponseType>
  scope?: string
  require_pushed_authorization_requests?: boolean
  dpop_bound_access_tokens?: boolean
  sub_source_attribute?: string
  rules?: Array<ClaimMappingRule>
}

export type ApplicationProtocol = {
  type: ApplicationProtocolType
  client_id?: string
  entity_id?: string
  wtrealm?: string
}

export type ApplicationProtocolType = 'oidc' | 'saml' | 'wsfed'

export type ApplicationProvisionType = 'oidc' | 'saml' | 'wsfed' | 'weblink' | 'service'

export type ApplicationSamlConfig = {
  idp_profile_id: string
  entity_id: string
  acs_urls: Array<string>
  slo_url?: string
  audience?: string
  name_id_format: string
  name_id_source: string
  sign_assertion: boolean
  sign_response: boolean
  want_authn_requests_signed: boolean
  authn_request_signing_certificate_pem?: string
  rules: Array<ClaimMappingRule>
}

export type ApplicationSamlConfigUpdateRequest = {
  idp_profile_id?: string
  acs_urls?: Array<string>
  slo_url?: string
  audience?: string
  name_id_format?: string
  name_id_source?: string
  sign_assertion?: boolean
  sign_response?: boolean
  want_authn_requests_signed?: boolean
  authn_request_signing_certificate_pem?: string
  rules?: Array<ClaimMappingRule>
}

export type ApplicationStatus = 'active' | 'disabled'

export type ApplicationTemplate = {
  id: string
  kind: ApplicationTemplateKind
  name: string
  publisher: string
  description: ApplicationTemplateText
  protocol?: 'saml'
  inputs: Array<ApplicationTemplateInput>
  saml?: ApplicationTemplateSaml
  verified_at: string
  verification: ApplicationTemplateVerification
  sources: Array<string>
}

export type ApplicationTemplateInput = {
  key: string
  label: ApplicationTemplateText
  help: ApplicationTemplateText
  format: ApplicationTemplateInputFormat
  example: string
}

export type ApplicationTemplateInputFormat = 'dns_label' | 'https_url'

export type ApplicationTemplateKind = 'template' | 'dedicated_registration'

export type ApplicationTemplateListResponse = {
  templates: Array<ApplicationTemplate>
}

export type ApplicationTemplateSaml = {
  entity_id: string
  acs_url: string
  launch_url?: string
  name_id_format: string
  name_id_source: string
  sign_response: boolean
  rules: Array<ClaimMappingRule>
}

export type ApplicationTemplateText = {
  ja: string
  en: string
}

export type ApplicationTemplateVerification = 'documentation' | 'live'

export type ApplicationWsFedConfig = {
  wtrealm: string
  reply_urls: Array<string>
  audience: string
  token_type: WsFedTokenType
  name_id_format: string
  name_id_source: string
  rules: Array<ClaimMappingRule>
  username_token_identifier?: UsernameTokenIdentifier
}

export type ApplicationWsFedConfigUpdateRequest = {
  reply_urls?: Array<string>
  audience?: string
  token_type?: WsFedTokenType
  name_id_format?: string
  name_id_source?: string
  rules?: Array<ClaimMappingRule>
  username_token_identifier?: UsernameTokenIdentifier | null
}

export type AssignmentSubjectType = 'user' | 'group'

export type AssignmentVisibility = 'visible' | 'hidden'

export type AttrVisibility = 'private' | 'self_readable' | 'admin_readable' | 'claim_exposed'

export type AttributeApplyOn = 'create_and_update' | 'create_only'

export type AttributeMappingRule = {
  target_path: string
  source_kind: AttributeSourceKind
  source_key?: string
  constant_value?: unknown
  apply_on?: AttributeApplyOn
  required?: boolean
  default_value?: unknown
}

export type AttributeSourceKind = 'attribute' | 'constant'

export type AttributeType = 'string' | 'number' | 'boolean' | 'date' | 'string_array'

export type AttributeValue = {
  type: AttributeType
  string?: string
  number?: number
  boolean?: boolean
  date?: string
  string_array?: Array<string>
}

export type AuditEventSearchOptionsResponse = {
  event_types: Array<string>
  outcomes: Array<string>
  actor_types: Array<string>
  delegation_modes: Array<string>
}

export type AuditExport = {
  id: string
  status: 'queued' | 'running' | 'succeeded' | 'failed' | 'canceled' | 'expired'
  scope: 'tenant' | 'system'
  format: 'json'
  requested_by: string
  created_at: string
  expires_at?: string
  events?: number
  byte_size?: number
  error_code?: string
  downloadable: boolean
}

export type AuthenticationEventBucket = {
  kind: string
  key_hash: string
  window_start: string
  count: number
  created_at: string
  updated_at: string
  first_seen: string
  last_seen: string
}

export type AuthenticationEventBucketListResponse = {
  buckets: Array<AuthenticationEventBucket>
}

export type AuthenticatorResetRequest = {
  targets: Array<AuthenticatorResetTarget>
}

export type AuthenticatorResetResponse = {
  mfa_enrolled: boolean
  reenrollment_required: boolean
  bypass?: MfaEnrollmentBypass
}

export type AuthenticatorResetTarget = 'totp' | 'webauthn' | 'recovery_code'

export type AuthorizationDetail = {
  type: string
  locations?: Array<string>
  actions?: Array<string>
  datatypes?: Array<string>
  identifier?: string
  privileges?: Array<string>
  fields?: Record<string, unknown>
}

export type BrowserChangePasswordRequest = {
  current_password: string
  new_password: string
}

export type BrowserConsentRequest = {
  action: string
}

export type BrowserCsrfContext = {
  csrf_token: string
}

export type BrowserDeviceContextResponse = {
  kind: string
  user_code?: string
  csrf_token: string
}

export type BrowserDeviceRequest = {
  user_code: string
  action: string
}

export type BrowserFlowResponse = {
  next?: string
  redirect_to?: string
}

export type BrowserForgotPasswordRequest = {
  email: string
}

export type BrowserMfaEnrollmentConfirmRequest = {
  secret: string
  code: string
  return_to?: string
}

export type BrowserRecoveryCodeRequest = {
  code: string
  return_to?: string
}

export type BrowserRequiredPasswordChangeRequest = {
  current_password: string
  new_password: string
  return_to?: string
}

export type BrowserResetPasswordRequest = {
  token: string
  new_password: string
}

export type BrowserTotpRequest = {
  code: string
  return_to?: string
  remember_device?: boolean
}

export type BrowserTransactionResponse = {
  scope_descriptions?: Record<string, ScopeDescription>
  authorization_details?: Array<ConsentDetailView>
  kind: string
  csrf_token: string
  second_factor_methods?: Array<'totp' | 'webauthn' | 'recovery_code'>
  can_remember_device?: true
  client_name?: string
  scopes?: Array<string>
}

export type BrowserWebAuthnRequest = {
  assertion: Record<string, unknown>
  return_to?: string
  remember_device?: boolean
}

export type BuiltinAuthorizationDetailType = 'idmagic_approved_operation'

export type CaepEventType = 'session-revoked' | 'token-claims-change' | 'credential-change' | 'assurance-level-change' | 'account-disabled' | 'account-enabled' | 'account-purged'

export type ClaimMapping = {
  subject: string
  username: string
  email?: string
  email_verified?: string
  name?: string
}

export type ClaimMappingPolicy = {
  name_id: NameIdConfiguration
  rules?: Array<ClaimMappingRule>
}

export type ClaimMappingRule = {
  claim_type: string
  source: ClaimMappingSource
  source_key?: string
  fixed_value?: string
  required?: boolean
}

export type ClaimMappingSource = 'user_attribute' | 'fixed' | 'nameid'

export type ClientSecretCredentialStatus = 'active' | 'expired' | 'revoked'

export type ClientType = 'public' | 'confidential'

export type ConfigureDirectoryDelegationRequest = {
  enabled: boolean
}

export type ConfirmAgentObservationRequest = {
  agent_id: string
}

export type ConsentDetailView = {
  type: string
  description?: string
  summary: string
  lines?: Array<string>
}

export type ConsentState = 'granted' | 'revoked' | 'expired'

export type CreateDirectoryConnectorRequest = {
  display_name: string
  scim_source_token_id?: string
  scim_upn_attribute?: string
}

export type CrossAppAccessIssuePolicy = {
  tenant_id: string
  id: string
  client_id: string
  audience: string
  relying_party_client_id: string
  target_client_id: string
  resources: Array<string>
  scopes: Array<string>
  authorization_detail_types: Array<BuiltinAuthorizationDetailType>
  release_email: boolean
  created_at: string
}

export type CrossAppAccessIssuePolicyListResponse = {
  policies: Array<CrossAppAccessIssuePolicy>
}

export type CrossAppAccessIssuePolicyRequest = {
  client_id: string
  audience: string
  relying_party_client_id: string
  target_client_id: string
  resources: Array<string>
  scopes: Array<string>
  authorization_detail_types?: Array<BuiltinAuthorizationDetailType>
  release_email?: boolean
}

export type CrossAppAccessRedeemPolicy = {
  tenant_id: string
  id: string
  provider_id: string
  client_id: string
  scopes: Array<string>
  created_at: string
}

export type CrossAppAccessRedeemPolicyListResponse = {
  policies: Array<CrossAppAccessRedeemPolicy>
}

export type CrossAppAccessRedeemPolicyRequest = {
  provider_id: string
  client_id: string
  scopes: Array<string>
}

export type DataExportFormat = 'csv'

export type DataExportJob = {
  id: string
  status: DataExportStatus
  target: DataExportTargetKind
  format: DataExportFormat
  requested_columns: Array<string>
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

export type DataExportRequest = {
  format?: DataExportFormat
  columns: Array<string>
  filter?: Record<string, string>
}

export type DataExportStatus = 'queued' | 'running' | 'succeeded' | 'failed' | 'canceled' | 'expired'

export type DataExportTargetKind = 'user' | 'group' | 'group_membership'

export type DataKeyStatus = 'active' | 'retiring' | 'disabled' | 'destroyed'

export type DelegableAgentListResponse = {
  agents: Array<DelegableAgentResponse>
}

export type DelegableAgentResponse = {
  agent_id: string
  name: string
  owner_name?: string
}

export type DeprovisionPolicy = {
  on_unassign?: ProvisioningDeprovisionAction
  on_delete?: ProvisioningDeprovisionAction
  on_group_deleted_or_unassigned?: ProvisioningDeprovisionAction
  grace_period_days?: number
  accidental_deletion_count_threshold?: number
  accidental_deletion_percent_threshold?: number
}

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
  delegated_authentication_enabled: boolean
  encryption_key_id?: string
  scim_source_token_id?: string
  scim_upn_attribute?: string
  accidental_deletion_count_threshold: number
  accidental_deletion_percent_threshold: number
}

export type DirectoryConnectorEnrollmentGrant = {
  connector: DirectoryConnector
  enrollment_token: string
}

export type DirectoryConnectorStatus = 'awaiting_enrollment' | 'active' | 'disabled'

export type DirectoryConnectorThresholds = {
  accidental_deletion_count_threshold: number
  accidental_deletion_percent_threshold: number
}

export type DirectoryIngestionCandidate = {
  kind: DirectoryItemKind
  user_id?: string
  group_id?: string
  external_id: string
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

export type DirectoryItemError = 'username_conflict' | 'email_conflict' | 'attribute_conflict' | 'invalid_attribute' | 'quota_exceeded' | 'user_deleted' | 'group_name_conflict'

export type DirectoryItemKind = 'user' | 'group'

export type DirectoryPasswordResponse = {
  result: DirectoryPasswordResult
}

export type DirectoryPasswordResult = 'accepted' | 'invalid_credentials' | 'account_locked' | 'account_disabled' | 'account_expired' | 'password_expired' | 'password_change_required' | 'connector_unavailable' | 'directory_unavailable'

export type DynamicGroupPreviewRequest = {
  expression: string
  user_ids: Array<string>
}

export type DynamicGroupPreviewResult = {
  user_id: string
  matched: boolean
  change: string
  error_code?: string
}

export type DynamicGroupRule = {
  group_id: string
  tenant_id: string
  expression: string
  enabled: boolean
  version: number
  referenced_attributes: Array<string>
  created_at: string
  updated_at: string
}

export type DynamicGroupRuleRequest = {
  expression: string
}

export type EntraCertificateSummary = {
  sha256_thumbprint: string
  not_after: string
}

export type EntraDomainFederation = {
  domain: string
  issuer_uri: string
  entra_tenant_id?: string
}

export type EntraFederationObservation = {
  format: 'idmagic.entra-federation-observation.v1'
  entra_tenant_id: string
  domain: string
  authentication_type: string
  retrieved_at: string
  federation_configurations: Array<EntraObservedFederationConfiguration>
}

export type EntraFederationProfile = {
  entra_tenant_id: string
  domains: Array<EntraDomainFederation>
  source_anchor_attribute: string
  immutable_id_attribute: string
  passive_logon_uri: string
  active_logon_uri: string
  metadata_exchange_uri: string
}

export type EntraFederationVerification = {
  status: EntraVerificationStatus
  retrieved_at?: string
  checked_at?: string
  observed_entra_tenant_id?: string
  signing_certificate_thumbprint?: string
  next_signing_certificate_thumbprint?: string
  differences?: Array<EntraSettingDifference>
}

export type EntraObservedFederationConfiguration = {
  issuer_uri: string
  passive_sign_in_uri: string
  active_sign_in_uri: string
  metadata_exchange_uri: string
  sign_out_uri: string
  signing_certificate: string
  next_signing_certificate: string
  preferred_authentication_protocol: string
  federated_idp_mfa_behavior: string
}

export type EntraReleaseEvidence = 'realm_discovery' | 'observation'

export type EntraSettingDifference = {
  field: string
  expected: string
  observed: string
}

export type EntraVerificationStatus = 'unverified' | 'matched' | 'mismatched' | 'stale'

export type ExecutionLane = 'latency_sensitive' | 'default' | 'bulk'

export type ExternalIdentityClaimsPreview = {
  subject: string
  username: string
  email?: string
  email_verified: boolean
  name?: string
}

export type ExternalIdentityProviderSummary = {
  id: string
  display_name: string
  protocol: IdentityProviderProtocol
}

export type FapiProfile = 'none' | 'fapi_2_security_profile'

export type GitHubRepositoryRequest = {
  repository: string
}

export type GitHubRepositoryResponse = {
  repository: string
  repository_id: number
  owner_id: number
}

export type GrantType = 'authorization_code' | 'refresh_token' | 'client_credentials' | 'urn:ietf:params:oauth:grant-type:device_code' | 'urn:ietf:params:oauth:grant-type:token-exchange' | 'urn:openid:params:grant-type:ciba' | 'urn:ietf:params:oauth:grant-type:jwt-bearer' | 'urn:ietf:params:oauth:grant-type:jwt-dpop'

export type GroupAgentMemberResponse = {
  agent_id: string
  name: string
  status: string
  created_at: string
}

export type GroupAttributeDef = {
  key: string
  label?: string
  type: AttributeType
  multi_valued?: boolean
  required?: boolean
}

export type GroupCreateRequest = {
  name: string
  description?: string
  email?: string
  attributes?: Record<string, AttributeValue>
  roles?: Array<string>
  member_type?: GroupMemberType
  membership_type?: GroupMembershipType
  dynamic_rule?: DynamicGroupRuleRequest
}

export type GroupImportJob = {
  id: string
  status: string
  mode: GroupImportMode
  result?: GroupImportResult
  errors?: Array<GroupImportRowError>
}

export type GroupImportJobRef = {
  id: string
  status: string
  mode: GroupImportMode
}

export type GroupImportMode = 'preview' | 'apply'

export type GroupImportResult = {
  source_sha256: string
  preview_job_id?: string
  total_rows: number
  created_rows: number
  updated_rows: number
  unchanged_rows: number
  deleted_rows: number
  deleted_memberships: number
  rejected_rows: number
  error_artifact_ref?: string
  error_artifact_sha256?: string
  error_total: number
}

export type GroupImportRowError = {
  row: number
  column?: string
  code: string
}

export type GroupListResponse = {
  groups: Array<GroupSummaryResponse>
}

export type GroupMemberResponse = {
  user_id: string
  preferred_username: string
  source: GroupMembershipSource
  rule_version?: number
  created_at: string
}

export type GroupMemberType = 'user' | 'agent'

export type GroupMembershipImportJob = {
  id: string
  status: string
  mode: GroupMembershipImportMode
  result?: GroupMembershipImportResult
  errors?: Array<GroupMembershipImportRowError>
}

export type GroupMembershipImportJobRef = {
  id: string
  status: string
  mode: GroupMembershipImportMode
}

export type GroupMembershipImportMode = 'preview' | 'apply'

export type GroupMembershipImportResult = {
  source_sha256: string
  preview_job_id?: string
  group_id: string
  total_rows: number
  added_rows: number
  removed_rows: number
  unchanged_rows: number
  rejected_rows: number
  error_artifact_ref?: string
  error_artifact_sha256?: string
  error_total: number
}

export type GroupMembershipImportRowError = {
  row: number
  column?: string
  code: string
}

export type GroupMembershipSource = 'manual' | 'dynamic_rule'

export type GroupMembershipType = 'manual' | 'dynamic'

export type GroupPushConfig = {
  selection?: ProvisioningGroupSelection
  explicit_group_ids?: Array<string>
  display_name_source?: ProvisioningGroupDisplayNameSource
}

export type GroupRoleDelegation = {
  roles: Array<string>
  expression: string
  approved_by: string
  approved_at: string
}

export type GroupRoleDelegationRequest = {
  roles: Array<string>
  expression: string
}

export type GroupSummaryResponse = {
  id: string
  tenant_id: string
  name: string
  description?: string
  email?: string
  attributes?: Record<string, AttributeValue>
  roles: Array<string> | null
  member_count: number
  member_type: GroupMemberType
  membership_type: GroupMembershipType
  dynamic_rule?: DynamicGroupRule
  upstream_managed?: boolean
  scim_source?: string
  role_delegation?: GroupRoleDelegation
  created_at: string
  updated_at?: string
}

export type GroupUpdateRequest = {
  name?: string
  description?: string
  email?: string
  attributes?: Record<string, AttributeValue>
  roles?: Array<string>
}

export type IDTokenSigningAlgorithm = 'RS256' | 'PS256'

export type IPDataSource = {
  name: string
  url: string
}

export type IPDataSourceListResponse = {
  ip_data_sources: Array<IPDataSource>
}

export type IdentityProviderConnection = {
  id: string
  tenant_id: string
  display_name: string
  protocol: IdentityProviderProtocol
  status: IdentityProviderConnectionStatus
  issuer: string
  client_id?: string
  client_secret_configured: boolean
  authorization_endpoint?: string
  token_endpoint?: string
  token_endpoint_auth_method?: IdentityProviderTokenEndpointAuthMethod
  jwks_uri?: string
  saml_sso_url?: string
  saml_entity_id?: string
  saml_signing_certificates?: Array<string>
  claim_mapping: ClaimMapping
  linking_policy: AccountLinkingPolicy
  jit_provisioning: boolean
  allowed_email_domains?: Array<string>
  metadata_refreshed_at?: string
  created_at: string
  updated_at: string
}

export type IdentityProviderConnectionRequest = {
  display_name: string
  protocol: IdentityProviderProtocol
  issuer?: string
  client_id?: string
  secret_reference?: string
  authorization_endpoint?: string
  token_endpoint?: string
  token_endpoint_auth_method?: IdentityProviderTokenEndpointAuthMethod
  jwks_uri?: string
  saml_sso_url?: string
  saml_entity_id?: string
  saml_signing_certificates?: Array<string>
  claim_mapping: ClaimMapping
  linking_policy: AccountLinkingPolicy
  jit_provisioning: boolean
  allowed_email_domains?: Array<string>
}

export type IdentityProviderConnectionStatus = 'active' | 'disabled'

export type IdentityProviderConnectionTestResult = {
  success: boolean
  failures: Array<string>
}

export type IdentityProviderMetadataPreview = {
  issuer: string
  authorization_endpoint: string
  token_endpoint: string
  jwks_uri: string
  token_endpoint_auth_method?: IdentityProviderTokenEndpointAuthMethod
}

export type IdentityProviderMetadataPreviewRequest = {
  issuer: string
}

export type IdentityProviderProtocol = 'oidc' | 'saml'

export type IdentityProviderTokenEndpointAuthMethod = 'client_secret_basic' | 'client_secret_post'

export type ImportAgentObservationsRequest = {
  observations: Array<AgentObservationInput>
}

export type ImportAgentObservationsResponse = {
  created: number
  updated: number
  unchanged: number
}

export type IngestionRun = {
  id: string
  mode: IngestionRunMode
  status: IngestionRunStatus
  started_at: string
  completed_at?: string
  protection?: DirectoryIngestionProtection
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

export type IngestionRunDetail = {
  id: string
  mode: IngestionRunMode
  status: IngestionRunStatus
  started_at: string
  completed_at?: string
  protection?: DirectoryIngestionProtection
  counts: IngestionRunCounts
  failures: Array<IngestionRunFailure>
}

export type IngestionRunFailure = {
  kind: DirectoryItemKind
  batch_id: string
  external_id: string
  error: DirectoryItemError
}

export type IngestionRunMode = 'full' | 'incremental'

export type IngestionRunStatus = 'running' | 'awaiting_approval' | 'applying' | 'discarded' | 'completed' | 'superseded'

export type IngestionRunSummary = {
  id: string
  mode: IngestionRunMode
  status: IngestionRunStatus
  started_at: string
  completed_at?: string
  protection?: DirectoryIngestionProtection
  counts: IngestionRunCounts
}

export type IssueApplicationClientSecretRequest = {
  expires_in_days?: number
}

export type IssueApplicationClientSecretResponse = {
  client_secret: string
  credential: ApplicationClientSecretCredentialMetadata
  credentials: Array<ApplicationClientSecretCredentialMetadata>
}

export type JWK = {
  kty: string
  use?: string
  kid: string
  alg?: string
  extra?: Record<string, unknown>
}

export type JWKS = {
  keys: Array<JWK>
}

export type JobKind = 'audit_export' | 'noop_echo' | 'user_import_preview' | 'user_import_apply' | 'group_import_preview' | 'group_import_apply' | 'dynamic_group_reconcile' | 'backchannel_logout_delivery' | 'provisioning_task' | 'data_key_reencryption'

export type JobProgress = {
  percent?: number
  message?: string
  updated_at: string
}

export type JobStatus = 'queued' | 'running' | 'succeeded' | 'failed' | 'canceled'

export type KeyProvider = 'local' | 'database' | 'vault_transit'

export type KeyUsage = 'ssf_signing' | 'signing' | 'xml_federation_signing' | 'id_jag_signing' | 'oidc_signing'

export type LinkScimDirectoryUserRequest = {
  external_id: string
}

export type LinkedExternalIdentity = {
  tenant_id: string
  provider_id: string
  local_user_id: string
  linked_at: string
  last_login_at?: string
}

export type MatchingRule = {
  conflict_match_attribute?: string
}

export type McpAssignment = {
  resource_type: 'idmagic_mcp_operation'
  resource_id: string
  relation: 'use'
  subject_type: McpAssignmentSubject
  subject_id: string
  subject_relation?: 'member'
  scopes?: Array<string>
}

export type McpAssignmentActor = {
  type: 'agent'
  id: string
}

export type McpAssignmentCheckRequest = {
  resource_type: 'idmagic_mcp_operation'
  resource_id: string
  relation: 'use'
  subject_type: 'agent' | 'user'
  subject_id: string
  actor_chain?: Array<McpAssignmentActor>
  scope?: string
}

export type McpAssignmentCheckResult = {
  permitted: boolean
  reasons: Array<string>
}

export type McpAssignmentSubject = 'agent' | 'user' | 'group'

export type McpAssignmentWriteRequest = {
  writes?: Array<McpAssignment>
  deletes?: Array<McpAssignment>
}

export type McpDownstreamDestination = {
  resource: string
  scopes: Array<string>
}

export type McpResourceServerListResponse = {
  resource_servers: Array<McpResourceServerResponse>
}

export type McpResourceServerRequest = {
  resource?: string
  name: string
  scopes?: Array<string>
  scope_descriptions?: Record<string, ScopeDescription>
  access_token_ttl_seconds?: number
  dpop_bound_access_tokens_required?: boolean
  client_id?: string
  downstream?: McpDownstreamDestination | null
  state?: McpResourceServerState
}

export type McpResourceServerResponse = {
  tenant_id: string
  id: string
  resource: string
  name: string
  scopes: Array<string>
  scope_descriptions?: Record<string, ScopeDescription>
  access_token_ttl_seconds: number
  dpop_bound_access_tokens_required: boolean
  client_id?: string
  downstream?: McpDownstreamDestination
  state: McpResourceServerState
  created_at: string
  updated_at: string
}

export type McpResourceServerState = 'active' | 'disabled'

export type McpServerMetadataRequest = {
  resource: string
}

export type McpServerMetadataResponse = {
  scopes: Array<string>
}

export type MfaEnrollmentBypass = {
  id: string
  tenant_id: string
  user_id: string
  issued_by: string
  issued_at: string
  expires_at: string
  consumed_at?: string
  revoked_at?: string
  expired_at?: string
}

export type MfaEnrollmentBypassIssueRequest = {
  expires_in_seconds?: number
}

export type MfaEnrollmentBypassResponse = {
  bypass: MfaEnrollmentBypass
}

export type MfaEnrollmentPolicy = {
  enforcement_start_at?: string
  grace_period_seconds?: number
  allow_admin_bypass?: boolean
}

export type MfaFactorRemoveRequest = {
  code: string
}

export type MfaFactorType = 'totp' | 'webauthn' | 'hwk' | 'swk'

export type MyApplication = {
  id: string
  name: string
  kind: ApplicationKind
  icon_url?: string
  launch_url?: string
  category_ids: Array<string>
}

export type MyApplicationListResponse = {
  applications: Array<MyApplication>
  categories: Array<PortalApplicationCategory>
}

export type MyApplicationOrderResponse = {
  application_ids: Array<string>
}

export type NameIdConfiguration = {
  format: string
  source_attribute: string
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
  placeholders: Array<string>
  updated_at?: string
}

export type NotificationTemplateKey = 'password_reset' | 'email_verification' | 'email_change_confirmation' | 'account_security_alert' | 'agent_action_approval_request' | 'provisioning_connection_quarantined'

export type NotificationTemplateListResponse = {
  templates: Array<NotificationTemplateSummary>
  supported_locales: Array<string>
}

export type NotificationTemplatePreviewRequest = {
  subject?: string
  body_text?: string
  body_html?: string
  from_display_name?: string
}

export type NotificationTemplatePreviewResponse = {
  subject: string
  body_text: string
  body_html: string
  from_display_name?: string
}

export type NotificationTemplateSummary = {
  template_key: NotificationTemplateKey
  locale: string
  customized: boolean
  subject: string
  updated_at?: string
}

export type NotificationTemplateTestSendResponse = {
  delivered: boolean
  to: string
}

export type NotificationTemplateUpdateRequest = {
  subject: string
  body_text: string
  body_html: string
  from_display_name?: string
}

export type OidcApplicationSettingsUpdateRequest = {
  application?: AdminApplicationUpdateRequest
  oidc?: ApplicationOidcConfigUpdateRequest
}

export type PasswordPolicyDefaults = {
  min_length: number
  max_length: number
  history_depth: number
  max_age_days?: number
}

export type PasswordPolicyOverride = {
  min_length?: number
  max_length?: number
  history_depth?: number
  max_age_days?: number
}

export type PersonalApiTokenScope = 'account:read' | 'account:write' | 'account:mfa:write' | 'account:sessions:write' | 'account:consents:write' | 'account:password:write'

export type PortalApplicationCategory = {
  id: string
  name: string
}

export type ProvisioningAuthMethod = 'bearer_token' | 'oauth2_client_credentials'

export type ProvisioningCapabilities = {
  supports_patch: boolean
  supports_bulk: boolean
  supports_filter: boolean
  supports_etag: boolean
  supports_sort: boolean
  discovered_at: string
}

export type ProvisioningConnection = {
  application_id: string
  tenant_id: string
  status: ProvisioningConnectionStatus
  base_url: string
  credential: ProvisioningConnectionCredentialMetadata
  capabilities?: ProvisioningCapabilities
  feature_flags: ProvisioningFeatureFlags
  scope: ProvisioningScope
  group_push?: GroupPushConfig
  attribute_mappings: Array<AttributeMappingRule>
  matching: MatchingRule
  deprovision_policy: DeprovisionPolicy
  rate_limit_per_minute: number
  max_attempts: number
  notification_email?: string
  quarantine_after_consecutive_failures: number
  health: ProvisioningHealth
  consecutive_failure_count: number
  last_full_sync_at?: string
  quarantined_at?: string
  quarantine_reason?: string
  created_at: string
  updated_at: string
}

export type ProvisioningConnectionCredentialMetadata = {
  credential_id: string
  auth_method: ProvisioningAuthMethod
  oauth2_token_url?: string
  oauth2_client_id?: string
  oauth2_scope?: string
  created_at: string
  rotated_at?: string
}

export type ProvisioningConnectionStatus = 'active' | 'disabled'

export type ProvisioningCredentialInput = {
  auth_method: ProvisioningAuthMethod
  bearer_token?: string
  oauth2_token_url?: string
  oauth2_client_id?: string
  oauth2_client_secret?: string
  oauth2_scope?: string
}

export type ProvisioningDeprovisionAction = 'deactivate' | 'delete' | 'none'

export type ProvisioningFeatureFlags = {
  create_users?: boolean
  update_users?: boolean
  deactivate_users?: boolean
  delete_users?: boolean
  push_groups?: boolean
}

export type ProvisioningGroupDisplayNameSource = 'name' | 'description' | 'email'

export type ProvisioningGroupSelection = 'assigned_groups' | 'explicit'

export type ProvisioningHealth = 'ok' | 'degraded' | 'quarantined'

export type ProvisioningOperation = 'create' | 'update' | 'deactivate' | 'delete' | 'membership_add' | 'membership_remove'

export type ProvisioningScope = 'assigned_only' | 'all_users'

export type ProvisioningSourceType = 'user' | 'group'

export type ProvisioningTask = {
  id: string
  tenant_id: string
  connection_id: string
  source_type: ProvisioningSourceType
  source_id: string
  source_version: number
  operation: ProvisioningOperation
  status: ProvisioningTaskStatus
  job_id?: string
  last_error?: string
  created_at: string
  updated_at: string
  completed_at?: string
}

export type ProvisioningTaskStatus = 'pending' | 'in_flight' | 'succeeded' | 'dead_letter'

export type RecoveryCodeStatus = {
  generated_at?: string
  total: number
  remaining: number
}

export type RecoveryCodesResponse = {
  codes: Array<string>
  generated_at: string
}

export type RemoveEntraFederationDomainResponse = {
  domain: string
  remaining_domains: Array<string>
  confirmed_by: EntraReleaseEvidence
}

export type ReorderMyApplicationsRequest = {
  application_ids: Array<string>
}

export type RequiredAction = 'update_password' | 'verify_email' | 'configure_totp' | 'update_profile' | 'terms_and_conditions'

export type RequiredAuthnLevel = {
  strength?: RequiredAuthnStrength
}

export type RequiredAuthnStrength = 'password' | 'mfa'

export type ResponseType = 'code'

export type RevokeApplicationClientSecretResponse = {
  credentials: Array<ApplicationClientSecretCredentialMetadata>
}

export type RiskySignIn = {
  id: string
  user_id: string
  preferred_username?: string
  detected_at: string
  risk_level: SignInRiskLevel
  risk_signals: Array<SignInRiskSignal>
  ip?: string
  country_code?: string
  user_agent?: string
  state: RiskySignInState
  reviewed_by_user_id?: string
  reviewed_at?: string
}

export type RiskySignInListResponse = {
  risky_sign_ins: Array<RiskySignIn>
}

export type RiskySignInState = 'unreviewed' | 'confirmed_safe' | 'confirmed_compromised'

export type RoleAssignmentSource = {
  role: string
  direct: boolean
  groups: Array<RoleSourceGroup>
  additional_group_count: number
}

export type RoleDefinition = {
  id: string
  name: string
  description: string
  built_in: boolean
  created_at: string
  updated_at: string
}

export type RoleDefinitionCreateRequest = {
  name: string
  description?: string
}

export type RoleDefinitionListResponse = {
  roles: Array<RoleDefinition>
}

export type RoleDefinitionUpdateRequest = {
  description: string
}

export type RoleSourceGroup = {
  id: string
  name: string
}

export type RotateApplicationClientSecretRequest = {
  grace_days?: number
}

export type RotateApplicationClientSecretResponse = {
  client_secret: string
  grace_until?: string
  credentials: Array<ApplicationClientSecretCredentialMetadata>
}

export type SamlIdentityProviderProfile = {
  tenant_id: string
  profile_id: string
  name: string
  mode: SamlIdentityProviderProfileMode
  is_default: boolean
  created_at: string
  updated_at: string
}

export type SamlIdentityProviderProfileAdminResponse = {
  profile: SamlIdentityProviderProfile
  entity_id: string
  metadata_url: string
  sso_url: string
  slo_url: string
  signing_certificate_url: string
  signing_certificate_fingerprint_sha256: string
  service_provider_count: number
}

export type SamlIdentityProviderProfileMode = 'shared' | 'dedicated'

export type SamlIdentityProviderProfileRequest = {
  name: string
  mode: SamlIdentityProviderProfileMode
}

export type SamlServiceProvider = {
  tenant_id: string
  idp_profile_id: string
  entity_id: string
  application_id?: string
  display_name?: string
  acs_urls: Array<string>
  slo_url?: string
  audience?: string
  claim_policy: ClaimMappingPolicy
  sign_assertion: boolean
  sign_response: boolean
  want_authn_requests_signed?: boolean
  authn_request_signing_certificate_pem?: string
  created_at: string
  updated_at: string
}

export type SamlServiceProviderRequest = {
  entity_id: string
  display_name: string
  idp_profile_id?: string
  acs_urls: Array<string>
  slo_url?: string
  audience?: string
  claim_policy: ClaimMappingPolicy
  sign_assertion?: boolean
  sign_response?: boolean
  want_authn_requests_signed?: boolean
  authn_request_signing_certificate_pem?: string
}

export type ScopeDescription = {
  ja?: string
  en?: string
}

export type SecurityEventDelivery = {
  id: string
  tenant_id: string
  stream_id: string
  set_jti: string
  status: SecurityEventDeliveryStatus
  attempt_count: number
  next_attempt_at?: string
  last_error?: string
  created_at: string
  delivered_at?: string
}

export type SecurityEventDeliveryStatus = 'pending' | 'delivered' | 'failed' | 'dead_letter'

export type SecurityNotificationCategory = 'new_device_sign_in' | 'credential_change' | 'mfa_change' | 'contact_change' | 'session_revoked' | 'impersonation'

export type SessionRecord = {
  id: string
  user_id: string
  amr: Array<string>
  acr: string
  started_at: string
  last_seen_at: string
  expires_at: string
}

export type SessionRecordListResponse = {
  sessions: Array<SessionRecord>
}

export type SignInRiskLevel = 'none' | 'low' | 'medium' | 'high'

export type SignInRiskLevelCondition = 'low' | 'medium' | 'high'

export type SignInRiskSignal = 'unfamiliar_device' | 'unfamiliar_network' | 'account_failure_burst' | 'ip_failure_burst' | 'unfamiliar_country' | 'unfamiliar_asn' | 'impossible_travel' | 'anonymous_ip'

export type SignInRule = {
  rule_id: string
  name: string
  enabled: boolean
  required_authn: RequiredAuthnLevel
  condition: AccessCondition
  mfa_enrollment?: MfaEnrollmentPolicy
  allow_trusted_device?: boolean
  block_access?: boolean
  require_password_change?: boolean
}

export type SignatureAlgorithm = 'PS256' | 'ES256'

export type SigningKeyState = 'prepared' | 'active' | 'verifying' | 'retired' | 'archived'

export type SsfReceiverStreamRegisterRequest = {
  event_types: Array<CaepEventType>
  trusted_issuer: string
  jwks_uri?: string
  jwks?: JWKS
  accepted_audiences: Array<string>
}

export type SsfStream = {
  id: string
  tenant_id: string
  direction: SsfStreamDirection
  event_types: Array<CaepEventType>
  audit_event_types: Array<string>
  status: SsfStreamStatus
  status_changed_by?: SsfStreamStatusActor
  status_reason?: string
  client_id?: string
  description?: string
  created_at: string
  updated_at?: string
}

export type SsfStreamDirection = 'transmit' | 'receive'

export type SsfStreamStatus = 'enabled' | 'paused' | 'disabled'

export type SsfStreamStatusActor = 'admin' | 'receiver' | 'system'

export type SsfStreamUpdateRequest = {
  event_types?: Array<CaepEventType>
  audit_event_types?: Array<string>
}

export type SsfTransmitterStreamRegisterRequest = {
  event_types?: Array<CaepEventType>
  audit_event_types?: Array<string>
  delivery_endpoint: string
  audience: string
  delivery_authorization?: string
  max_delivery_attempts?: number
}

export type StepUpCompleteRequest = {
  method: StepUpMethod
  password?: string
  code?: string
  assertion?: Record<string, unknown>
}

export type StepUpMethod = 'password' | 'totp' | 'webauthn' | 'recovery_code'

export type StepUpStartResponse = {
  methods: Array<StepUpMethod>
}

export type TOTPEnrollmentConfirmRequest = {
  secret: string
  code: string
}

export type TOTPEnrollmentStart = {
  secret: string
  otpauth_uri: string
  account_name: string
  issuer: string
}

export type TenantBrandingResponse = {
  product_name?: string
  logo_url?: string
  favicon_url?: string
  primary_color?: string
  accent_color?: string
  footer_link_1?: TenantFooterLink
  footer_link_2?: TenantFooterLink
  footer_text?: string
  sign_in_aside?: TenantSignInAside
  updated_at?: string
}

export type TenantBrandingUpdateRequest = {
  product_name?: string
  primary_color?: string
  accent_color?: string
  footer_link_1?: TenantFooterLink
  footer_link_2?: TenantFooterLink
  footer_text?: string
  sign_in_aside?: TenantSignInAside
}

export type TenantBrandingUploadResponse = {
  branding: TenantBrandingResponse
}

export type TenantCreateRequest = {
  realm: string
  display_name: string
}

export type TenantDataKeyHealth = {
  tenant_id: string
  active_version: number
  status: DataKeyStatus
  provider: string
  provider_reachable: boolean
  rotated_at?: string
}

export type TenantDefaultSignInPolicy = {
  tenant_id: string
  rules: Array<SignInRule>
  created_at: string
  updated_at: string
}

export type TenantDefaultSignInPolicyRequest = {
  rules: Array<SignInRule>
}

export type TenantDefaultSignInPolicyResponse = {
  policy: TenantDefaultSignInPolicy
  unenrolled_user_count: number
}

export type TenantEndpointStyle = 'path' | 'subdomain'

export type TenantFooterLink = {
  label: string
  url: string
}

export type TenantGroupAttributeSchemaResponse = {
  tenant_id: string
  attributes: Array<GroupAttributeDef>
  created_at: string
  updated_at: string
}

export type TenantGroupAttributeSchemaUpdateRequest = {
  attributes: Array<GroupAttributeDef>
}

export type TenantListResponse = {
  tenants: Array<TenantSummaryResponse>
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

export type TenantQuotaUpdateRequest = {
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

export type TenantSignInAside = {
  mode: TenantSignInAsideMode
  title?: string
  text?: string
}

export type TenantSignInAsideMode = 'default' | 'custom' | 'hidden'

export type TenantSigningKey = {
  tenant_id: string
  provider: KeyProvider
  usage: KeyUsage
  active_kid?: string
  active_state?: SigningKeyState
  jwks_key_count: number
  provider_healthy: boolean
}

export type TenantStatus = 'active' | 'disabled'

export type TenantSummaryResponse = {
  id: string
  realm: string
  display_name: string
  status: TenantStatus
  password_policy_override?: PasswordPolicyOverride
  password_policy_updated_at?: string
  max_delegation_depth?: number
  trusted_device_max_age_seconds?: number
  default_locale?: string
  endpoint_style?: TenantEndpointStyle
  quota?: TenantQuota
  usage?: TenantUsage
  created_at: string
  updated_at?: string
  disabled_at?: string
}

export type TenantUpdateRequest = {
  display_name?: string
  password_policy_override?: PasswordPolicyOverride
  max_delegation_depth?: number
  trusted_device_max_age_seconds?: number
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

export type TenantUserAttributeSchemaResponse = {
  tenant_id: string
  attributes: Array<UserAttributeDef>
  builtin: Array<UserAttributeDef>
  created_at: string
  updated_at: string
}

export type TenantUserAttributeSchemaUpdateRequest = {
  attributes: Array<UserAttributeDef>
}

export type TestDirectoryDelegationRequest = {
  user_id: string
  password: string
}

export type TokenEndpointAuthMethod = 'client_secret_basic' | 'client_secret_post' | 'private_key_jwt' | 'tls_client_auth' | 'spiffe_jwt' | 'federated_jwt' | 'none'

export type UpdateNotificationPreferencesRequest = {
  disabled_categories: Array<SecurityNotificationCategory>
}

export type UserAttributeDef = {
  key: string
  label?: string
  type: AttributeType
  multi_valued?: boolean
  required?: boolean
  editable_by_user?: boolean
  write_authority?: 'upstream' | 'local'
  unique?: boolean
  case_insensitive?: boolean
  claim_name?: string
  oidc_scope?: string
  visibility: AttrVisibility
  pii?: boolean
}

export type UserDeprovisioningState = 'not_stopped' | 'no_record' | 'pending' | 'in_flight' | 'succeeded' | 'failed'

export type UserDisableEffect = 'deactivate' | 'paused' | 'none'

export type UserDownstreamState = 'absent' | 'active' | 'inactive'

export type UserGroupsResponse = {
  groups: Array<GroupSummaryResponse>
  direct_roles: Array<string>
  group_roles: Array<string>
  effective_roles: Array<string>
  role_sources: Array<RoleAssignmentSource>
}

export type UserImportJob = {
  id: string
  status: string
  mode: UserImportMode
  result?: UserImportResult
  errors?: Array<UserImportRowError>
}

export type UserImportJobRef = {
  id: string
  status: string
  mode: UserImportMode
}

export type UserImportMode = 'dry_run' | 'preview' | 'apply'

export type UserImportResult = {
  source_sha256: string
  preview_job_id?: string
  total_rows: number
  created_rows: number
  updated_rows: number
  unchanged_rows: number
  accepted_rows?: number
  rejected_rows: number
  error_artifact_ref?: string
  error_artifact_sha256?: string
  error_total: number
}

export type UserImportRowError = {
  row: number
  column?: string
  code: string
}

export type UserProvisioning = {
  connections: Array<UserProvisioningConnection>
}

export type UserProvisioningConnection = {
  application_id: string
  application_name: string
  disable_effect: UserDisableEffect
  downstream: UserDownstreamState
  deprovisioning: UserDeprovisioningState
  task?: ProvisioningTask
}

export type UserRisk = {
  level: SignInRiskLevel
  reasons: Array<UserRiskReason>
  updated_at?: string
}

export type UserRiskReason = 'leaked_credentials' | 'admin_confirmed_compromised'

export type UserSignInActivity = {
  occurred_at: string
  amr: Array<string>
}

export type UserSignInActivityResponse = {
  activities: Array<UserSignInActivity>
}

export type UserStatus = 'active' | 'disabled' | 'pending_deletion' | 'deleted'

export type UsernameTokenIdentifier = {
  attribute_key: string
  connector_id: string
}

export type WagAgentLinkCreateRequest = {
  provider_id: string
  agent_id: string
  subject?: string
  claims?: Array<WagClaimMatch>
}

export type WagAgentLinkListResponse = {
  agent_links: Array<WagAgentLinkResponse>
}

export type WagAgentLinkResponse = {
  id: string
  provider_id: string
  agent_id?: string
  subject?: string
  claims?: Array<WagClaimMatch>
  enabled: boolean
  created_at: string
  updated_at?: string
}

export type WagAgentLinkUpdateRequest = {
  agent_id?: string
  enabled?: boolean
}

export type WagClaimMatch = {
  name: string
  value: string
}

export type WagProviderCreateRequest = {
  name: string
  issuer: string
  profile?: WagProviderProfile
  issuer_partition?: WagClaimMatch
  audience_tenant?: string
  jwks?: JWKS
  jwks_uri?: string
  discover_jwks?: true
  identity_claim?: string
}

export type WagProviderListResponse = {
  providers: Array<WagProviderResponse>
}

export type WagProviderProfile = 'wag' | 'claude_managed_agents'

export type WagProviderResponse = {
  id: string
  name: string
  issuer: string
  profile: WagProviderProfile
  jwks_uri?: string
  issuer_partition?: WagClaimMatch
  audience_tenant?: string
  identity_claim: string
  enabled: boolean
}

export type WagProviderUpdateRequest = {
  name?: string
  jwks?: JWKS
  jwks_uri?: string
  discover_jwks?: true
  enabled?: boolean
}

export type WagSettings = {
  enabled: boolean
}

export type WebAuthnAssertionOptions = {
  public_key: Record<string, unknown>
}

export type WebAuthnCredentialRemoveRequest = {
  credential_id: string
}

export type WebAuthnCredentialSummary = {
  credential_id: string
  label?: string
  transports: Array<string>
  created_at: string
  last_used_at?: string
}

export type WebAuthnRegistrationOptions = {
  public_key: Record<string, unknown>
}

export type WebAuthnRegistrationRequest = {
  attestation: Record<string, unknown>
  label?: string
}

export type WorkloadIssuerMetadataRequest = {
  issuer: string
}

export type WorkloadIssuerMetadataResponse = {
  issuer: string
  jwks_uri: string
}

export type WorkloadTrustBundleListResponse = {
  trust_bundles: Array<WorkloadTrustBundleResponse>
}

export type WorkloadTrustBundleProfile = 'oidc' | 'spiffe'

export type WorkloadTrustBundleRefreshResponse = {
  reachable: boolean
  key_count?: number
  jwks_cached_at?: string
}

export type WorkloadTrustBundleRegisterRequest = {
  name: string
  profile?: WorkloadTrustBundleProfile
  trust_domain: string
  issuer?: string
  jwks_uri?: string
  jwks?: JWKS
  accepted_audiences: Array<string>
  max_subject_token_ttl_seconds?: number
  include_subject_in_tokens?: boolean
}

export type WorkloadTrustBundleResponse = {
  id: string
  tenant_id: string
  name: string
  profile: WorkloadTrustBundleProfile
  trust_domain: string
  issuer?: string
  jwks_uri?: string
  has_inline_jwks: boolean
  accepted_audiences: Array<string>
  max_subject_token_ttl_seconds: number
  include_subject_in_tokens: boolean
  status: WorkloadTrustBundleStatus
  created_at: string
  updated_at?: string
  jwks_cached_at?: string
}

export type WorkloadTrustBundleStatus = 'enabled' | 'disabled'

export type WorkloadTrustBundleUpdateRequest = {
  name?: string
  jwks_uri?: string
  jwks?: JWKS
  accepted_audiences?: Array<string>
  max_subject_token_ttl_seconds?: number
  include_subject_in_tokens?: boolean
}

export type WsFedRelyingParty = {
  tenant_id: string
  wtrealm: string
  application_id?: string
  display_name?: string
  reply_urls: Array<string>
  audience?: string
  token_type?: WsFedTokenType
  claim_policy: ClaimMappingPolicy
  username_token_identifier?: UsernameTokenIdentifier
  entra_profile?: EntraFederationProfile
  created_at: string
  updated_at: string
}

export type WsFedRelyingPartyRequest = {
  wtrealm: string
  display_name?: string
  reply_urls: Array<string>
  audience?: string
  claim_policy: ClaimMappingPolicy
  username_token_identifier?: UsernameTokenIdentifier
}

export type WsFedTokenType = 'urn:oasis:names:tc:SAML:1.0:assertion' | 'urn:oasis:names:tc:SAML:2.0:assertion'

export type ListTenantDataKeyHealthHttpResponse = {
  tenants: Array<TenantDataKeyHealth>
}

export type RotateTenantDataKeyHttpResponse = {
  tenant_id: string
  active_version: number
  previous_version: number
}

export type ConfirmEmailChangeHttpResponse = {
  status: string
}

export type DeleteAdminUserHttpRequest = {
  force?: boolean
  reason?: string
}

export type GetEmailVerificationContextHttpResponse = {
  csrf_token: string
}

export type GetGroupHttpResponse = {
  group: GroupSummaryResponse
  members: Array<GroupMemberResponse>
  agent_members: Array<GroupAgentMemberResponse>
}

export type ListGroupExportsHttpResponse = {
  exports: Array<DataExportJob>
}

export type ListGroupMemberExportsHttpResponse = {
  exports: Array<DataExportJob>
}

export type ListUserExportsHttpResponse = {
  exports: Array<DataExportJob>
}

export type PreviewDynamicGroupRuleHttpResponse = {
  results: Array<DynamicGroupPreviewResult>
}

export type ListAdminRolePoliciesHttpResponse = {
  roles: Array<AdminRolePolicy>
}

export type ListProvisioningTasksHttpResponse = {
  tasks: Array<ProvisioningTask>
}

export type ListTenantProvisioningConnectionsHttpResponse = {
  connections: Array<ProvisioningConnection>
}

export type ProvisionOnDemandHttpRequest = {
  subject_type: ProvisioningSourceType
  subject_id: string
}

export type RegisterProvisioningConnectionHttpRequest = {
  base_url: string
  credential: ProvisioningCredentialInput
}

export type StartFullResyncHttpResponse = {
  enqueued_count: number
}

export type TestProvisioningConnectionHttpResponse = {
  reachable: boolean
  capabilities?: ProvisioningCapabilities
  error?: string
}

export type UpdateProvisioningConnectionHttpRequest = {
  base_url?: string
  status?: ProvisioningConnectionStatus
  credential?: ProvisioningCredentialInput
  feature_flags?: ProvisioningFeatureFlags
  scope?: ProvisioningScope
  group_push?: GroupPushConfig
  attribute_mappings?: Array<AttributeMappingRule>
  matching?: MatchingRule
  deprovision_policy?: DeprovisionPolicy
  rate_limit_per_minute?: number
  max_attempts?: number
  notification_email?: string
  quarantine_after_consecutive_failures?: number
}

export type ListSamlIdentityProviderProfilesHttpResponse = {
  profiles: Array<SamlIdentityProviderProfileAdminResponse>
}

export type ListSamlServiceProvidersHttpResponse = {
  service_providers: Array<SamlServiceProvider>
}

export type ListSecurityEventDeliveriesHttpResponse = {
  deliveries: Array<SecurityEventDelivery>
}

export type ListSsfStreamsHttpResponse = {
  streams: Array<SsfStream>
}

export type RedeliverDeadLetteredDeliveriesHttpResponse = {
  redelivered_count: number
}

export type ListTenantKeyHealthHttpResponse = {
  tenants: Array<TenantSigningKey>
}

export type DirectoryIngestionCandidatesResponse = {
  candidates: Array<DirectoryIngestionCandidate>
  total: number
}

export type ListDirectoryConnectorsHttpResponse = {
  connectors: Array<DirectoryConnector>
}

export type ListDirectoryIngestionRunsHttpResponse = {
  runs: Array<IngestionRunSummary>
}

export type SetTenantEndpointStyleHttpRequest = {
  endpoint_style: TenantEndpointStyle
}

export type ConfigureEntraFederationHttpRequest = {
  domain: string
  issuer_uri?: string
  source_anchor_attribute: string
  reply_url?: string
}

export type ConfigureEntraFederationHttpResponse = {
  profile: EntraFederationProfile
  relying_party: WsFedRelyingParty
  powershell: Record<string, string>
  commands: {
    create: string
    update: string
  }
  known_limitations: Array<{
    code: 'hybrid_join_not_supported'
  }>
  unfederated_source_users?: {
    user_count: number
    sample_usernames: Array<string>
  }
}

export type EntraFederationDomainHttpResponse = {
  domain: EntraDomainFederation
  profile: EntraFederationProfile
  reply_url: string
  powershell: Record<string, string>
  commands: {
    create: string
    update: string
  }
  procedure: {
    connect: string
    connect_read_only: string
    backup: string
    compare: string
    apply: string
    read_back: string
  }
  scripts: {
    apply: string
    verify: string
  }
  certificates: {
    signing: EntraCertificateSummary
    next?: EntraCertificateSummary
  }
  verification: EntraFederationVerification
  known_limitations: Array<{
    code: 'hybrid_join_not_supported'
  }>
  unfederated_source_users?: {
    user_count: number
    sample_usernames: Array<string>
  }
}

export type EntraFederationDomainSummary = {
  domain: string
  issuer_uri: string
  entra_tenant_id?: string
  verification: EntraFederationVerification
}

export type ListEntraFederationDomainsHttpResponse = {
  entra_tenant_id: string
  domains: Array<EntraFederationDomainSummary>
}

export type ListWsFedRelyingPartiesHttpResponse = {
  relying_parties: Array<WsFedRelyingParty>
}

export type RecordEntraFederationObservationHttpResponse = {
  verification: EntraFederationVerification
}

/** 操作ごとの、経路と検索の値、要求の本文、成功の応答の本文。paged は総件数つきのページ分割、conditional は If-Match を受けることを表す。 */
export type Operations = {
  'GET /api/admin/v1/applications': {
    query?: { cursor?: string; limit?: number }
    response: AdminApplicationListResponse
    paged: true
  }
  'GET /api/admin/v1/applications/{id}': {
    params: { id: string }
    response: AdminApplicationDetailResponse
  }
  'PATCH /api/admin/v1/applications/{id}': {
    params: { id: string }
    body: AdminApplicationUpdateRequest
    response: AdminApplicationResponse
    conditional: true
  }
}
