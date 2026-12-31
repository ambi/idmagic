import type {
  AdminAgentDelegationListResponse,
  AdminAgentDelegationResponse,
  AdminApplicationCategoryListResponse,
  AdminApplicationCategoryRequest,
  AdminApplicationCategoryResponse,
  AdminApplicationCreateRequest,
  AdminApplicationCreateResponse,
  AdminApplicationDetailResponse,
  AdminApplicationListResponse,
  AdminApplicationResponse,
  AdminApplicationUpdateRequest,
  AdminAuditEventListResponse,
  AdminAuditEventResponse,
  AdminConsentListResponse,
  AdminConsentResponse,
  AdminIntegrationEndpointCatalog,
  AdminJobResponse,
  AdminKeyListResponse,
  AdminKeyResponse,
  AdminOAuth2ClientCreateResponse,
  AdminOAuth2ClientResponse,
  AdminRotateKeyResponse,
  AdminSettingsResponse,
  AdminSettingsUpdateRequest,
  AdminUserCreateRequest,
  AdminUserListResponse,
  AdminUserResponse,
  AdminUserUpdateRequest,
  AgentAccessSummary,
  AgentGuardrailPolicySet,
  AgentInventoryFinding,
  AgentInventoryResponse,
  AgentListResponse,
  AgentObservationDecision,
  AgentObservationEntry,
  AgentObservationListResponse,
  AgentRegisterRequest,
  AgentSignInPolicyResponse,
  AgentSummaryResponse,
  AgentUpdateRequest,
  AgentWorkloadBindingCreateRequest,
  AgentWorkloadBindingListResponse,
  AgentWorkloadBindingPreviewRequest,
  AgentWorkloadBindingPreviewResponse,
  AgentWorkloadBindingResponse,
  ApiTokenMetadata,
  AppSignInPolicyResponse,
  ApplicationAssignmentListResponse,
  ApplicationAssignmentRequest,
  ApplicationAssignmentResponse,
  ApplicationFromTemplateRequest,
  ApplicationFromTemplateResponse,
  ApplicationIconUploadResponse,
  ApplicationSamlConfigUpdateRequest,
  ApplicationTemplate,
  ApplicationTemplateListResponse,
  ApplicationWsFedConfigUpdateRequest,
  AuditEventSearchOptionsResponse,
  AuditExport,
  AuthenticatorResetResponse,
  AuthenticatorResetTarget,
  CheckMcpAssignmentHttpResponse,
  ConfigureEntraFederationHttpRequest,
  ConfigureEntraFederationHttpResponse,
  CreateApplicationCategoryHttpResponse,
  CrossAppAccessIssuePolicy,
  CrossAppAccessIssuePolicyListResponse,
  CrossAppAccessIssuePolicyRequest,
  CrossAppAccessRedeemPolicy,
  CrossAppAccessRedeemPolicyListResponse,
  CrossAppAccessRedeemPolicyRequest,
  DataExportJob,
  DataExportRequest,
  DirectoryConnector,
  DirectoryConnectorEnrollmentGrant,
  DirectoryPasswordResponse,
  EntraFederationDomainHttpResponse,
  ExecutionLane,
  ExternalIdentityClaimsPreview,
  GetGroupHttpResponse,
  GitHubRepositoryResponse,
  GroupAttributeDef,
  GroupCreateRequest,
  GroupImportJob,
  GroupImportJobRef,
  GroupListResponse,
  GroupMembershipImportJob,
  GroupMembershipImportJobRef,
  GroupRoleDelegationRequest,
  GroupSummaryResponse,
  GroupUpdateRequest,
  IPDataSource,
  IPDataSourceListResponse,
  IdentityProviderConnection,
  IdentityProviderConnectionRequest,
  IdentityProviderConnectionTestResult,
  IdentityProviderMetadataPreview,
  IngestionRunDetail,
  IngestionRunSummary,
  IssueApiTokenHttpRequest,
  IssueApiTokenHttpResponse,
  IssueApplicationClientSecretResponse,
  JobStatus,
  ListApiTokensHttpResponse,
  ListDirectoryConnectorsHttpResponse,
  ListDirectoryIngestionRunsHttpResponse,
  ListEntraFederationDomainsHttpResponse,
  ListGroupMemberExportsHttpResponse,
  ListIdentityProviderConnectionsHttpResponse,
  ListMcpAssignmentsHttpResponse,
  ListProvisioningTasksHttpResponse,
  ListSamlIdentityProviderProfilesHttpResponse,
  ListSamlServiceProvidersHttpResponse,
  ListTenantDataKeyHealthHttpResponse,
  ListTenantKeyHealthHttpResponse,
  ListTenantProvisioningConnectionsHttpResponse,
  ListWsFedRelyingPartiesHttpResponse,
  McpAssignment,
  McpAssignmentCheckRequest,
  McpAssignmentCheckResult,
  McpAssignmentWriteRequest,
  McpResourceServerListResponse,
  McpResourceServerRequest,
  McpResourceServerResponse,
  McpServerMetadataResponse,
  MfaEnrollmentBypass,
  MfaEnrollmentBypassResponse,
  Microsoft365ApplicationResponse,
  NotificationTemplateDetail,
  NotificationTemplateListResponse,
  NotificationTemplatePreviewResponse,
  NotificationTemplateTestSendResponse,
  NotificationTemplateUpdateRequest,
  OidcApplicationSettingsUpdateRequest,
  PreviewDynamicGroupRuleHttpResponse,
  PreviewIdentityProviderMappingHttpResponse,
  ProvisioningConnection,
  ProvisioningSourceType,
  ProvisioningTask,
  ProvisioningTaskStatus,
  RecordEntraFederationObservationHttpResponse,
  RegisterProvisioningConnectionHttpRequest,
  RelationTupleFilters,
  RemoveEntraFederationDomainResponse,
  RevokeApplicationClientSecretResponse,
  RiskySignIn,
  RiskySignInListResponse,
  RiskySignInState,
  RoleDefinition,
  RoleDefinitionCreateRequest,
  RoleDefinitionListResponse,
  RotateApplicationClientSecretResponse,
  SamlIdentityProviderProfileAdminResponse,
  SamlIdentityProviderProfileRequest,
  SamlServiceProvider,
  SessionRecord,
  SessionRecordListResponse,
  SignInRule,
  StartFullResyncHttpResponse,
  TenantCreateRequest,
  TenantDataKeyHealth,
  TenantDefaultSignInPolicyResponse,
  TenantGroupAttributeSchemaResponse,
  TenantListResponse,
  TenantQuota,
  TenantQuotaUpdateRequest,
  TenantSigningKey,
  TenantSummaryResponse,
  TenantUpdateRequest,
  TenantUserAttributeSchemaResponse,
  TestIdentityProviderConnectionHttpResponse,
  TestProvisioningConnectionHttpResponse,
  UpdateApplicationCategoryHttpResponse,
  UpdateProvisioningConnectionHttpRequest,
  UserAttributeDef,
  UserGroupsResponse,
  UserImportJob,
  UserImportJobRef,
  UserProvisioning,
  UserRisk,
  WorkloadIssuerMetadataResponse,
  WorkloadTrustBundleListResponse,
  WorkloadTrustBundleRefreshResponse,
  WorkloadTrustBundleRegisterRequest,
  WorkloadTrustBundleResponse,
  WorkloadTrustBundleUpdateRequest,
  WriteMcpAssignmentsHttpResponse,
  WsFedRelyingParty,
} from '../types'
import {
  AuthenticationAPIError,
  adminRequest,
  conditionalAdminRequest,
  readSnapshotIfNeeded,
  replaceResource,
  request,
  requestCursorPage,
  requestPage,
  tenantURL,
} from './core'

// 一覧 API は大規模テナントでのコスト削減のため既定 50 件・最大 200 件の keyset
// pagination になっている。PICKER_LIST_LIMIT はプライマリの一覧画面ではなく
// picker/lookup 用途 (グループ追加候補、割り当て対象選択、id→name 解決など) の呼び出し元が
// 既定値 (50件) に事故で切り詰められないよう明示する上限。200 件を超えるテナントでは
// picker が一部の候補を表示できなくなるが、これは Design が許容する「capped query」の範囲
// (全件を検索可能にする UI は issue #30 の対象)。
const PICKER_LIST_LIMIT = 200

function pageQueryString(params?: {
  cursor?: string
  limit?: number
  query?: string
  status?: string
  includeEffectiveRoles?: boolean
}): string {
  if (!params) return ''
  const query = new URLSearchParams()
  if (params.cursor) query.set('cursor', params.cursor)
  if (params.limit) query.set('limit', String(params.limit))
  if (params.query) query.set('query', params.query)
  if (params.status) query.set('status', params.status)
  if (params.includeEffectiveRoles) query.set('include_effective_roles', 'true')
  const qs = query.toString()
  return qs ? `?${qs}` : ''
}

type PaginationPageMetadata = {
  hasFirst: boolean
  previousCursor: string | null
  nextCursor: string | null
  lastCursor: string | null
  totalItems: number
  totalPages: number
  currentPage: number
  pageSize: number
}

export type AdminUserPage = PaginationPageMetadata & {
  users: AdminUserResponse[]
  totalUsers: number
}

export async function listAdminUsers({ all = false } = {}): Promise<AdminUserResponse[]> {
  if (!all)
    return (await request<AdminUserListResponse>(`/api/admin/v1/users?limit=${PICKER_LIST_LIMIT}`))
      .users
  const users: AdminUserResponse[] = []
  let cursor: string | undefined
  do {
    const page = await listAdminUsersPage({ limit: PICKER_LIST_LIMIT, cursor })
    users.push(...page.users)
    cursor = page.nextCursor ?? undefined
  } while (cursor)
  return users
}

// searchAdminUserOptions は、選択部品の候補を語でテナント全体から検索する (REQ-FRONTEND-007)。
export async function searchAdminUserOptions(
  query: string,
  limit: number,
  { activeOnly = false }: { activeOnly?: boolean } = {},
): Promise<{ value: string; label: string }[]> {
  const status = activeOnly ? 'active' : undefined
  const body = await request<AdminUserListResponse>(
    `/api/admin/v1/users${pageQueryString({ query, limit, status })}`,
  )
  return body.users.map((user) => ({ value: user.id, label: user.preferred_username }))
}

// searchAdminGroupOptions は、選択部品の候補を語でテナント全体から検索する (REQ-FRONTEND-007)。
// manualOnly は、メンバーを直接変える操作のために動的グループを候補から除く。
// localOnly は、上流のディレクトリーが所属を管理するグループを候補から除く。
export async function searchAdminGroupOptions(
  query: string,
  limit: number,
  { manualOnly = false, localOnly = false }: { manualOnly?: boolean; localOnly?: boolean } = {},
): Promise<{ value: string; label: string }[]> {
  const body = await request<GroupListResponse>(
    `/api/admin/v1/groups${pageQueryString({ query, limit })}`,
  )
  return body.groups
    .filter((group) => !manualOnly || group.membership_type !== 'dynamic')
    .filter((group) => !localOnly || !group.upstream_managed)
    .map((group) => ({ value: group.id, label: group.name }))
}

// searchAdminGroups は、選択部品の候補の Group を語でテナント全体から検索し、種別を含めて返す。
export async function searchAdminGroups(
  query: string,
  limit: number,
): Promise<GroupSummaryResponse[]> {
  return (
    await request<GroupListResponse>(`/api/admin/v1/groups${pageQueryString({ query, limit })}`)
  ).groups
}

// ロールの付与人数は、選択肢向けの先頭 200 件ではなく全ページから数える。
export async function listAdminRoleUsers(): Promise<AdminUserResponse[]> {
  return listAdminUsers({ all: true })
}

// listAdminUsersPage はユーザー一覧画面専用の addressable cursor pagination 専用の関数である。
export async function listAdminUsersPage(params?: {
  cursor?: string
  limit?: number
  query?: string
  status?: string
  includeEffectiveRoles?: boolean
}): Promise<AdminUserPage> {
  const page = await requestPage<AdminUserListResponse>(
    `/api/admin/v1/users${pageQueryString(params)}`,
  )
  return {
    users: page.body.users,
    totalUsers: page.body.total_users ?? page.totalItems,
    hasFirst: page.hasFirst,
    previousCursor: page.previousCursor,
    nextCursor: page.nextCursor,
    lastCursor: page.lastCursor,
    totalItems: page.totalItems,
    totalPages: page.totalPages,
    currentPage: page.currentPage,
    pageSize: page.pageSize,
  }
}

export async function getAdminUser(id: string): Promise<AdminUserResponse> {
  return request<AdminUserResponse>(`/api/admin/v1/users/${encodeURIComponent(id)}`)
}

// listRoleDefinitions は組み込みの定義とテナントの定義を名前の昇順で返す (REQ-IDMANAGEMENT-112)。
export async function listRoleDefinitions(): Promise<RoleDefinition[]> {
  return (await request<RoleDefinitionListResponse>('/api/admin/v1/roles')).roles
}

export async function createRoleDefinition(
  csrfToken: string,
  input: RoleDefinitionCreateRequest,
): Promise<RoleDefinition> {
  return request('/api/admin/v1/roles', adminRequest(csrfToken, 'POST', input))
}

export async function updateRoleDefinition(
  csrfToken: string,
  id: string,
  description: string,
): Promise<RoleDefinition> {
  return request(
    `/api/admin/v1/roles/${encodeURIComponent(id)}`,
    adminRequest(csrfToken, 'PATCH', { description }),
  )
}

export async function deleteRoleDefinition(csrfToken: string, id: string): Promise<void> {
  await request(`/api/admin/v1/roles/${encodeURIComponent(id)}`, adminRequest(csrfToken, 'DELETE'))
}

export async function createAdminUser(
  csrfToken: string,
  input: AdminUserCreateRequest,
): Promise<AdminUserResponse> {
  return request('/api/admin/v1/users', adminRequest(csrfToken, 'POST', input))
}

export async function updateAdminUser(
  csrfToken: string,
  id: string,
  input: AdminUserUpdateRequest,
  snapshot?: object,
): Promise<AdminUserResponse> {
  return request(
    `/api/admin/v1/users/${encodeURIComponent(id)}`,
    conditionalAdminRequest(csrfToken, 'PATCH', input, snapshot),
  )
}

export async function setAdminUserRequiredAction(
  csrfToken: string,
  id: string,
  action: string,
): Promise<AdminUserResponse> {
  return request(
    `/api/admin/v1/users/${encodeURIComponent(id)}/required-actions`,
    adminRequest(csrfToken, 'POST', { action }),
  )
}

export async function clearAdminUserRequiredAction(
  csrfToken: string,
  id: string,
  action: string,
): Promise<AdminUserResponse> {
  return request(
    `/api/admin/v1/users/${encodeURIComponent(id)}/required-actions/${encodeURIComponent(action)}`,
    adminRequest(csrfToken, 'DELETE'),
  )
}

export async function updateAdminTenantQuota(
  csrfToken: string,
  realm: string,
  input: TenantQuotaUpdateRequest,
): Promise<TenantQuota> {
  return request(
    `/api/admin/v1/tenants/${encodeURIComponent(realm)}/quota`,
    adminRequest(csrfToken, 'PUT', input),
  )
}

export async function setAdminUserDisabled(
  csrfToken: string,
  id: string,
  disabled: boolean,
): Promise<void> {
  await request(
    `/api/admin/v1/users/${encodeURIComponent(id)}/${disabled ? 'disable' : 'enable'}`,
    adminRequest(csrfToken, 'POST'),
  )
}

// deleteAdminUser は既定で soft-delete (削除予約) する。purge=true のとき
// ?purge=true を付けて完全削除 (匿名化) に切り替える。
export async function deleteAdminUser(
  csrfToken: string,
  id: string,
  options?: { purge?: boolean },
  snapshot?: object,
): Promise<void> {
  snapshot = await readSnapshotIfNeeded(`/api/admin/v1/users/${encodeURIComponent(id)}`, snapshot)
  const query = options?.purge ? '?purge=true' : ''
  await request(
    `/api/admin/v1/users/${encodeURIComponent(id)}${query}`,
    conditionalAdminRequest(csrfToken, 'DELETE', undefined, snapshot),
  )
}

// restoreAdminUser は削除予約中 (pending_deletion) のユーザーを復元する。
export async function restoreAdminUser(csrfToken: string, id: string): Promise<AdminUserResponse> {
  return request(
    `/api/admin/v1/users/${encodeURIComponent(id)}/restore`,
    adminRequest(csrfToken, 'POST'),
  )
}

// preview へ CSV を一度だけ送信し、apply は成功した preview ID だけを参照する。
export async function previewAdminUsers(csrfToken: string, file: File): Promise<UserImportJobRef> {
  return request('/api/admin/v1/users/imports', {
    method: 'POST',
    headers: { 'Content-Type': file.type || 'text/csv', 'X-CSRF-Token': csrfToken },
    body: file,
  })
}

export async function applyAdminUserImport(
  csrfToken: string,
  previewJobId: string,
): Promise<UserImportJobRef> {
  return request(
    `/api/admin/v1/users/imports/${encodeURIComponent(previewJobId)}/apply`,
    adminRequest(csrfToken, 'POST'),
  )
}

export async function getAdminUserImport(jobId: string, cursor?: string) {
  const query = new URLSearchParams({ limit: '100' })
  if (cursor) query.set('cursor', cursor)
  return requestPage<UserImportJob>(
    `/api/admin/v1/users/imports/${encodeURIComponent(jobId)}?${query.toString()}`,
  )
}

// Group CSV も User と同じ形: preview へ CSV を一度だけ送信し、apply は成功した
// preview ID だけを参照する。
export async function previewAdminGroups(
  csrfToken: string,
  file: File,
): Promise<GroupImportJobRef> {
  return request('/api/admin/v1/groups/imports', {
    method: 'POST',
    headers: { 'Content-Type': file.type || 'text/csv', 'X-CSRF-Token': csrfToken },
    body: file,
  })
}

export async function applyAdminGroupImport(
  csrfToken: string,
  previewJobId: string,
): Promise<GroupImportJobRef> {
  return request(
    `/api/admin/v1/groups/imports/${encodeURIComponent(previewJobId)}/apply`,
    adminRequest(csrfToken, 'POST'),
  )
}

export async function getAdminGroupImport(jobId: string, cursor?: string) {
  const query = new URLSearchParams({ limit: '100' })
  if (cursor) query.set('cursor', cursor)
  return requestPage<GroupImportJob>(
    `/api/admin/v1/groups/imports/${encodeURIComponent(jobId)}?${query.toString()}`,
  )
}

// メンバーシップ CSV は 1 つの Group に固定した経路である。対象を決めるのはパスの
// group_id だけで、preview も apply も同じ group の下でしか結び付かない。
export async function previewAdminGroupMembers(
  csrfToken: string,
  groupId: string,
  file: File,
): Promise<GroupMembershipImportJobRef> {
  return request(`/api/admin/v1/groups/${encodeURIComponent(groupId)}/members/imports`, {
    method: 'POST',
    headers: { 'Content-Type': file.type || 'text/csv', 'X-CSRF-Token': csrfToken },
    body: file,
  })
}

export async function applyAdminGroupMemberImport(
  csrfToken: string,
  groupId: string,
  previewJobId: string,
): Promise<GroupMembershipImportJobRef> {
  return request(
    `/api/admin/v1/groups/${encodeURIComponent(groupId)}/members/imports/${encodeURIComponent(previewJobId)}/apply`,
    adminRequest(csrfToken, 'POST'),
  )
}

export async function getAdminGroupMemberImport(groupId: string, jobId: string, cursor?: string) {
  const query = new URLSearchParams({ limit: '100' })
  if (cursor) query.set('cursor', cursor)
  return requestPage<GroupMembershipImportJob>(
    `/api/admin/v1/groups/${encodeURIComponent(groupId)}/members/imports/${encodeURIComponent(jobId)}?${query.toString()}`,
  )
}

export type ExportCollection = {
  start: (csrfToken: string, input: DataExportRequest) => Promise<DataExportJob>
  list: () => Promise<DataExportJob[]>
  get: (exportId: string) => Promise<DataExportJob>
  cancel: (csrfToken: string, exportId: string) => Promise<DataExportJob>
  // fileURL は <a href> / window ダウンロード用の tenant 絶対パス。
  fileURL: (exportId: string) => string
}

function exportCollection(basePath: string): ExportCollection {
  return {
    start: (csrfToken, input) => request(basePath, adminRequest(csrfToken, 'POST', input)),
    list: async () => (await request<ListGroupMemberExportsHttpResponse>(basePath)).exports,
    get: (exportId) => request(`${basePath}/${encodeURIComponent(exportId)}`),
    cancel: (csrfToken, exportId) =>
      request(
        `${basePath}/${encodeURIComponent(exportId)}/cancel`,
        adminRequest(csrfToken, 'POST'),
      ),
    fileURL: (exportId) => tenantURL(`${basePath}/${encodeURIComponent(exportId)}/file`),
  }
}

export const userExports = exportCollection('/api/admin/v1/users/exports')
export const groupExports = exportCollection('/api/admin/v1/groups/exports')

// メンバーエクスポートは特定グループ配下 (per-group)。group_id を束ねた ExportCollection を返す。
export function groupMemberExports(groupId: string): ExportCollection {
  return exportCollection(`/api/admin/v1/groups/${encodeURIComponent(groupId)}/members/exports`)
}

export async function listMcpResourceServers(): Promise<McpResourceServerResponse[]> {
  return (await request<McpResourceServerListResponse>('/api/admin/v1/mcp-resource-servers'))
    .resource_servers
}

export async function createMcpResourceServer(
  csrfToken: string,
  input: McpResourceServerRequest,
): Promise<McpResourceServerResponse> {
  return request('/api/admin/v1/mcp-resource-servers', adminRequest(csrfToken, 'POST', input))
}

export async function getMcpResourceServer(
  resourceServerID: string,
): Promise<McpResourceServerResponse> {
  return request(`/api/admin/v1/mcp-resource-servers/${encodeURIComponent(resourceServerID)}`)
}

// discoverMcpServerScopes は、MCP サーバーが公開するスコープを読む。登録は変えない (REQ-OAUTH2-144)。
export async function discoverMcpServerScopes(
  csrfToken: string,
  resource: string,
): Promise<string[]> {
  return (
    await request<McpServerMetadataResponse>(
      '/api/admin/v1/mcp-resource-servers/metadata',
      adminRequest(csrfToken, 'POST', { resource }),
    )
  ).scopes
}

export async function updateMcpResourceServer(
  csrfToken: string,
  resourceServerID: string,
  // 省いた項目は保存済みの値を保つ。
  input: Partial<Omit<McpResourceServerRequest, 'resource'>>,
): Promise<McpResourceServerResponse> {
  return request(
    `/api/admin/v1/mcp-resource-servers/${encodeURIComponent(resourceServerID)}`,
    adminRequest(csrfToken, 'PATCH', input),
  )
}

export async function deleteMcpResourceServer(
  csrfToken: string,
  resourceServerID: string,
): Promise<void> {
  await request(
    `/api/admin/v1/mcp-resource-servers/${encodeURIComponent(resourceServerID)}`,
    adminRequest(csrfToken, 'DELETE'),
  )
}

export async function discoverWorkloadIssuerMetadata(
  csrfToken: string,
  issuer: string,
): Promise<WorkloadIssuerMetadataResponse> {
  return request(
    '/api/admin/v1/workload-identity/issuer-metadata',
    adminRequest(csrfToken, 'POST', { issuer }),
  )
}

// findGitHubRepository は、公開リポジトリの ID を GitHub の表記の名前とともに返す (REQ-WORKLOADIDENTITY-027)。
export async function findGitHubRepository(
  csrfToken: string,
  repository: string,
): Promise<GitHubRepositoryResponse> {
  return request(
    '/api/admin/v1/workload-identity/github-repository',
    adminRequest(csrfToken, 'POST', { repository }),
  )
}

export async function previewAgentWorkloadBindings(
  csrfToken: string,
  trustBundleID: string,
  input: AgentWorkloadBindingPreviewRequest,
): Promise<AgentWorkloadBindingPreviewResponse> {
  return request(
    trustBundlePath(trustBundleID, '/bindings/preview'),
    adminRequest(csrfToken, 'POST', input),
  )
}

export async function updateAgentWorkloadBinding(
  csrfToken: string,
  bindingID: string,
  input: Partial<AgentWorkloadBindingCreateRequest>,
): Promise<AgentWorkloadBindingResponse> {
  return request(bindingPath(bindingID), adminRequest(csrfToken, 'PATCH', input))
}

const WORKLOAD_TRUST_BUNDLES = '/api/admin/v1/workload-identity/trust-bundles'
const WORKLOAD_BINDINGS = '/api/admin/v1/workload-identity/bindings'

function trustBundlePath(trustBundleID: string, suffix = ''): string {
  return `${WORKLOAD_TRUST_BUNDLES}/${encodeURIComponent(trustBundleID)}${suffix}`
}

function bindingPath(bindingID: string, suffix = ''): string {
  return `${WORKLOAD_BINDINGS}/${encodeURIComponent(bindingID)}${suffix}`
}

export async function listWorkloadTrustBundles(): Promise<WorkloadTrustBundleResponse[]> {
  const response = await request<WorkloadTrustBundleListResponse>(WORKLOAD_TRUST_BUNDLES)
  return response.trust_bundles ?? []
}

export async function getWorkloadTrustBundle(
  trustBundleID: string,
): Promise<WorkloadTrustBundleResponse> {
  return request<WorkloadTrustBundleResponse>(trustBundlePath(trustBundleID))
}

export async function registerWorkloadTrustBundle(
  csrfToken: string,
  input: WorkloadTrustBundleRegisterRequest,
): Promise<WorkloadTrustBundleResponse> {
  return request(WORKLOAD_TRUST_BUNDLES, adminRequest(csrfToken, 'POST', input))
}

export async function updateWorkloadTrustBundle(
  csrfToken: string,
  trustBundleID: string,
  input: WorkloadTrustBundleUpdateRequest,
): Promise<WorkloadTrustBundleResponse> {
  return request(trustBundlePath(trustBundleID), adminRequest(csrfToken, 'PATCH', input))
}

export async function disableWorkloadTrustBundle(
  csrfToken: string,
  trustBundleID: string,
): Promise<void> {
  await request(trustBundlePath(trustBundleID, '/disable'), adminRequest(csrfToken, 'POST'))
}

export async function enableWorkloadTrustBundle(
  csrfToken: string,
  trustBundleID: string,
): Promise<void> {
  await request(trustBundlePath(trustBundleID, '/enable'), adminRequest(csrfToken, 'POST'))
}

export async function deleteWorkloadTrustBundle(
  csrfToken: string,
  trustBundleID: string,
): Promise<void> {
  await request(trustBundlePath(trustBundleID), adminRequest(csrfToken, 'DELETE'))
}

export async function refreshWorkloadTrustBundleJWKS(
  csrfToken: string,
  trustBundleID: string,
): Promise<WorkloadTrustBundleRefreshResponse> {
  return request(trustBundlePath(trustBundleID, '/refresh'), adminRequest(csrfToken, 'POST'))
}

export async function listAgentWorkloadBindings(
  trustBundleID: string,
): Promise<AgentWorkloadBindingResponse[]> {
  const response = await request<AgentWorkloadBindingListResponse>(
    trustBundlePath(trustBundleID, '/bindings'),
  )
  return response.bindings ?? []
}

export async function createAgentWorkloadBinding(
  csrfToken: string,
  trustBundleID: string,
  input: AgentWorkloadBindingCreateRequest,
): Promise<AgentWorkloadBindingResponse> {
  return request(
    trustBundlePath(trustBundleID, '/bindings'),
    adminRequest(csrfToken, 'POST', input),
  )
}

export async function disableAgentWorkloadBinding(
  csrfToken: string,
  bindingID: string,
): Promise<void> {
  await request(bindingPath(bindingID, '/disable'), adminRequest(csrfToken, 'POST'))
}

export async function enableAgentWorkloadBinding(
  csrfToken: string,
  bindingID: string,
): Promise<void> {
  await request(bindingPath(bindingID, '/enable'), adminRequest(csrfToken, 'POST'))
}

export async function deleteAgentWorkloadBinding(
  csrfToken: string,
  bindingID: string,
): Promise<void> {
  await request(bindingPath(bindingID), adminRequest(csrfToken, 'DELETE'))
}

export async function listWsFedRelyingParties(): Promise<WsFedRelyingParty[]> {
  const response = await request<ListWsFedRelyingPartiesHttpResponse>(
    '/api/admin/v1/wsfed/relying-parties',
  )
  return response.relying_parties ?? []
}

export async function deleteWsFedRelyingParty(csrfToken: string, wtrealm: string): Promise<void> {
  await request(
    `/api/admin/v1/wsfed/relying-parties?wtrealm=${encodeURIComponent(wtrealm)}`,
    adminRequest(csrfToken, 'DELETE'),
  )
}

// configureEntraFederation は、Microsoft Entra ID のアプリの連携にドメインを追加するか置き換える。
export async function configureEntraFederation(
  csrfToken: string,
  applicationID: string,
  input: ConfigureEntraFederationHttpRequest,
): Promise<ConfigureEntraFederationHttpResponse> {
  return request(entraDomainsPath(applicationID), adminRequest(csrfToken, 'POST', input))
}

// Consents 一覧画面はまだ「さらに読み込む」UI に移行しておらず (T007 follow-up)、当面は
// PICKER_LIST_LIMIT で切り詰めた1ページのみを表示する。
export async function listAdminConsents(): Promise<AdminConsentResponse[]> {
  return (
    await request<AdminConsentListResponse>(`/api/admin/v1/consents?limit=${PICKER_LIST_LIMIT}`)
  ).consents
}

export async function listAdminAgentDelegations(): Promise<AdminAgentDelegationResponse[]> {
  return (
    await request<AdminAgentDelegationListResponse>(
      `/api/admin/v1/agent-delegations?limit=${PICKER_LIST_LIMIT}`,
    )
  ).delegations
}

export async function revokeAdminConsent(
  csrfToken: string,
  userID: string,
  clientID: string,
): Promise<void> {
  await request(
    `/api/admin/v1/consents/${encodeURIComponent(userID)}/${encodeURIComponent(clientID)}`,
    adminRequest(csrfToken, 'DELETE'),
  )
}

// イベントカテゴリ。認証サブ分類 + 管理操作カテゴリ。
export type AdminAuditEventCategory =
  | 'authentication'
  | 'success'
  | 'fail'
  | 'aggregated'
  | 'user'
  | 'group'
  | 'client'
  | 'consent'
  | 'token'
  | 'tenant'
  | 'key'

export type AdminAuditEventQuery = {
  // type 完全一致 (機械向け低レベルフィルタ)。UI には出さない。
  type?: string
  category?: AdminAuditEventCategory
  sub?: string
  // username: 実アカウントが常に確定するイベントの検索用。サーバ側で user_id に
  // 解決してから絞り込む (該当なしは 0 件)。
  username?: string
  after?: string
  before?: string
  limit?: number
  // cursor: Link の prev/next cursor を渡して隣接ページを取得する。フィルタ変更時は
  // 呼び出し側で cursor を落として先頭ページに戻す。
  cursor?: string
  filter?: string[]
}

// 監査イベント検索フォームが URL query string と同期する部分。type と cursor は
// 検索フォームの入力ではないため除く (cursor はページ位置を表す URL 状態)。
export type AdminAuditEventsSearchParams = Omit<AdminAuditEventQuery, 'type'>

function auditEventParams(query: AdminAuditEventQuery): URLSearchParams {
  const params = new URLSearchParams()
  if (query.type) params.set('type', query.type)
  if (query.category) params.set('category', query.category)
  if (query.sub) params.set('user_id', query.sub)
  if (query.username) params.set('username', query.username)
  if (query.after) params.set('after', query.after)
  if (query.before) params.set('before', query.before)
  if (query.limit !== undefined) params.set('limit', String(query.limit))
  if (query.cursor) params.set('cursor', query.cursor)
  for (const filter of query.filter ?? []) {
    if (filter) params.append('filter', filter)
  }
  return params
}

export type AdminAuditEventPage = PaginationPageMetadata & {
  events: AdminAuditEventResponse[]
}

// テナントの範囲は経路が決める。監査イベントの検索は 2 本あり、
// /api/admin/v1/audit-events が要求先テナントに閉じ、/api/admin/v1/system/audit-events が
// 制御面主体だけに全テナントを返す。範囲を切り替えるクエリは持たない。
async function fetchAuditEventPage(
  base: string,
  query: AdminAuditEventQuery,
): Promise<AdminAuditEventPage> {
  const params = auditEventParams(query)
  const url = params.size > 0 ? `${base}?${params.toString()}` : base
  const page = await requestPage<AdminAuditEventListResponse>(url)
  return {
    events: page.body.events,
    hasFirst: page.hasFirst,
    previousCursor: page.previousCursor,
    nextCursor: page.nextCursor,
    lastCursor: page.lastCursor,
    totalItems: page.totalItems,
    totalPages: page.totalPages,
    currentPage: page.currentPage,
    pageSize: page.pageSize,
  }
}

export async function listAdminAuditEvents(
  query: AdminAuditEventQuery,
): Promise<AdminAuditEventPage> {
  return fetchAuditEventPage('/api/admin/v1/audit-events', query)
}

export async function listSystemAuditEvents(
  query: AdminAuditEventQuery,
): Promise<AdminAuditEventPage> {
  return fetchAuditEventPage('/api/admin/v1/system/audit-events', query)
}

// 監査イベントのエクスポート URL (認証イベント含む)。新規タブで開いてダウンロードする。
export function adminAuditEventsExportURL(query: AdminAuditEventQuery): string {
  const params = auditEventParams(query)
  return tenantURL(`/api/admin/v1/audit-events/export?${params.toString()}`)
}

export function systemAuditEventsExportURL(query: AdminAuditEventQuery): string {
  const params = auditEventParams(query)
  return tenantURL(`/api/admin/v1/system/audit-events/export?${params.toString()}`)
}

function auditExportClient(base: string) {
  return {
    start: (csrfToken: string, query: AdminAuditEventQuery): Promise<AuditExport> => {
      const { cursor: _cursor, limit: _limit, ...filters } = query
      return request(`${base}?${auditEventParams(filters)}`, adminRequest(csrfToken, 'POST'))
    },
    list: (): Promise<{ exports: AuditExport[] }> => request(base),
    cancel: (csrfToken: string, id: string): Promise<AuditExport> =>
      request(`${base}/${encodeURIComponent(id)}/cancel`, adminRequest(csrfToken, 'POST')),
    downloadURL: (id: string) => tenantURL(`${base}/${encodeURIComponent(id)}/download`),
  }
}

export type AuditExportClient = ReturnType<typeof auditExportClient>
export const adminAuditExports = auditExportClient('/api/admin/v1/audit-events/exports')
export const systemAuditExports = auditExportClient('/api/admin/v1/system/audit-events/exports')

export async function listAdminAuditEventSearchOptions(): Promise<AuditEventSearchOptionsResponse> {
  return request<AuditEventSearchOptionsResponse>('/api/admin/v1/audit-events/search-options')
}

export type AdminJobQuery = {
  status?: JobStatus[]
  kind?: string[]
  lane?: ExecutionLane
  limit?: number
  cursor?: string
}

export type AdminJobPage = {
  jobs: AdminJobResponse[]
  previousCursor: string | null
  nextCursor: string | null
}

function adminJobParams(query: AdminJobQuery): URLSearchParams {
  const params = new URLSearchParams()
  for (const status of query.status ?? []) params.append('status', status)
  for (const kind of query.kind ?? []) params.append('kind', kind)
  if (query.lane) params.set('lane', query.lane)
  if (query.limit !== undefined) params.set('limit', String(query.limit))
  if (query.cursor) params.set('cursor', query.cursor)
  return params
}

// ジョブも監査と同じく、テナントの範囲は呼ぶ経路が決める。
// /api/admin/v1/jobs は要求先テナントに閉じ、/api/admin/v1/system/jobs は制御面主体だけに
// 全テナントを扱わせる。
async function fetchJobPage(base: string, query: AdminJobQuery): Promise<AdminJobPage> {
  const params = adminJobParams(query)
  const page = await requestCursorPage<{ jobs: AdminJobResponse[] }>(
    params.size > 0 ? `${base}?${params.toString()}` : base,
  )
  return { jobs: page.body.jobs, previousCursor: page.previousCursor, nextCursor: page.nextCursor }
}

export async function listAdminJobs(query: AdminJobQuery = {}): Promise<AdminJobPage> {
  return fetchJobPage('/api/admin/v1/jobs', query)
}

export async function listSystemJobs(query: AdminJobQuery = {}): Promise<AdminJobPage> {
  return fetchJobPage('/api/admin/v1/system/jobs', query)
}

export async function getAdminJob(jobID: string): Promise<AdminJobResponse> {
  return request<AdminJobResponse>(`/api/admin/v1/jobs/${encodeURIComponent(jobID)}`)
}

export async function cancelAdminJob(csrfToken: string, jobID: string): Promise<AdminJobResponse> {
  return request<AdminJobResponse>(
    `/api/admin/v1/jobs/${encodeURIComponent(jobID)}/cancel`,
    adminRequest(csrfToken, 'POST'),
  )
}

export async function cancelSystemJob(csrfToken: string, jobID: string): Promise<AdminJobResponse> {
  return request<AdminJobResponse>(
    `/api/admin/v1/system/jobs/${encodeURIComponent(jobID)}/cancel`,
    adminRequest(csrfToken, 'POST'),
  )
}

export async function listAdminKeys(): Promise<AdminKeyResponse[]> {
  return (await request<AdminKeyListResponse>('/api/admin/v1/keys')).keys
}

export async function rotateTenantSigningKey(csrfToken: string): Promise<AdminRotateKeyResponse> {
  return request<AdminRotateKeyResponse>(
    '/api/admin/v1/keys/rotate',
    adminRequest(csrfToken, 'POST'),
  )
}

export async function disableTenantKey(csrfToken: string, kid: string): Promise<AdminKeyResponse> {
  return request<AdminKeyResponse>(
    `/api/admin/v1/keys/${encodeURIComponent(kid)}/disable`,
    adminRequest(csrfToken, 'POST'),
  )
}

// 共有 XML 鍵は、WS-* とデフォルトの SAML IdP プロファイルが使う XmlFederationSigning の default スコープである。
const XML_FEDERATION_KEY_QUERY = '?usage=xml_federation_signing&scope_id=default'

export async function listXmlFederationKeys(): Promise<AdminKeyResponse[]> {
  return (await request<AdminKeyListResponse>(`/api/admin/v1/keys${XML_FEDERATION_KEY_QUERY}`)).keys
}

// prepareXmlFederationKey は次の鍵を公開するだけで、署名に使う鍵を変えない。準備済みがあれば同じ鍵を返す。
export async function prepareXmlFederationKey(csrfToken: string): Promise<AdminRotateKeyResponse> {
  return request<AdminRotateKeyResponse>(
    '/api/admin/v1/keys/rotate',
    adminRequest(csrfToken, 'POST', { usage: 'xml_federation_signing', action: 'prepare' }),
  )
}

// activateXmlFederationKey は、管理者が全信頼先の更新を確認した準備済みの kid だけを有効にする。
export async function activateXmlFederationKey(
  csrfToken: string,
  kid: string,
): Promise<AdminRotateKeyResponse> {
  return request<AdminRotateKeyResponse>(
    '/api/admin/v1/keys/rotate',
    adminRequest(csrfToken, 'POST', {
      usage: 'xml_federation_signing',
      action: 'activate',
      kid,
      trust_updated: true,
    }),
  )
}

export async function cancelPreparedXmlFederationKey(
  csrfToken: string,
  kid: string,
): Promise<AdminKeyResponse> {
  return request<AdminKeyResponse>(
    `/api/admin/v1/keys/${encodeURIComponent(kid)}/disable${XML_FEDERATION_KEY_QUERY}`,
    adminRequest(csrfToken, 'POST'),
  )
}

export async function listSamlServiceProviders(): Promise<SamlServiceProvider[]> {
  return (
    (await request<ListSamlServiceProvidersHttpResponse>('/api/admin/v1/saml/service-providers'))
      .service_providers ?? []
  )
}

export async function listTenantKeyHealth(): Promise<TenantSigningKey[]> {
  return (await request<ListTenantKeyHealthHttpResponse>('/api/admin/v1/keys/health')).tenants
}

export async function listTenantDataKeyHealth(): Promise<TenantDataKeyHealth[]> {
  return (await request<ListTenantDataKeyHealthHttpResponse>('/api/admin/v1/data-keys/health'))
    .tenants
}

export async function getAdminSettings(): Promise<AdminSettingsResponse> {
  return request<AdminSettingsResponse>('/api/admin/v1/settings')
}

export async function getAdminIntegrationEndpoints(): Promise<AdminIntegrationEndpointCatalog> {
  return request<AdminIntegrationEndpointCatalog>('/api/admin/v1/integration-endpoints')
}

export async function updateAdminSettings(
  csrfToken: string,
  input: AdminSettingsUpdateRequest,
  snapshot?: object,
): Promise<AdminSettingsResponse> {
  return request(
    '/api/admin/v1/settings',
    conditionalAdminRequest(csrfToken, 'PATCH', input, snapshot),
  )
}

export async function listIdentityProviderConnections(): Promise<IdentityProviderConnection[]> {
  const response = await request<ListIdentityProviderConnectionsHttpResponse>(
    '/api/admin/v1/identity-providers',
  )
  return response.connections ?? []
}

export async function createIdentityProviderConnection(
  csrfToken: string,
  input: IdentityProviderConnectionRequest,
): Promise<IdentityProviderConnection> {
  return request('/api/admin/v1/identity-providers', adminRequest(csrfToken, 'POST', input))
}

export async function updateIdentityProviderConnection(
  csrfToken: string,
  providerID: string,
  input: IdentityProviderConnectionRequest,
): Promise<IdentityProviderConnection> {
  return request(
    `/api/admin/v1/identity-providers/${encodeURIComponent(providerID)}`,
    adminRequest(csrfToken, 'PUT', input),
  )
}

export async function runIdentityProviderAction(
  csrfToken: string,
  providerID: string,
  action: 'activate' | 'disable',
): Promise<void> {
  await request(
    `/api/admin/v1/identity-providers/${encodeURIComponent(providerID)}/${action}`,
    adminRequest(csrfToken, 'POST'),
  )
}

export async function previewIdentityProviderMetadata(
  csrfToken: string,
  issuer: string,
): Promise<IdentityProviderMetadataPreview> {
  return request(
    '/api/admin/v1/identity-providers/metadata-preview',
    adminRequest(csrfToken, 'POST', { issuer }),
  )
}

export async function testIdentityProviderConnection(
  csrfToken: string,
  providerID: string,
): Promise<IdentityProviderConnectionTestResult> {
  const response = await request<TestIdentityProviderConnectionHttpResponse>(
    `/api/admin/v1/identity-providers/${encodeURIComponent(providerID)}/test`,
    adminRequest(csrfToken, 'POST'),
  )
  return response.result
}

export async function previewIdentityProviderMapping(
  csrfToken: string,
  providerID: string,
  claims: Record<string, unknown>,
): Promise<ExternalIdentityClaimsPreview> {
  const response = await request<PreviewIdentityProviderMappingHttpResponse>(
    `/api/admin/v1/identity-providers/${encodeURIComponent(providerID)}/mapping-preview`,
    adminRequest(csrfToken, 'POST', { claims }),
  )
  return response.preview
}

export async function deleteIdentityProviderConnection(
  csrfToken: string,
  providerID: string,
): Promise<void> {
  await request(
    `/api/admin/v1/identity-providers/${encodeURIComponent(providerID)}`,
    adminRequest(csrfToken, 'DELETE'),
  )
}
// 通知テンプレート。文面は組込み既定カタログとテナント上書きの
// 2 段で解決され、DELETE (reset) は上書きを消して組込み既定へ戻す。
function notificationTemplatePath(templateKey: string, locale: string): string {
  return `/api/admin/v1/tenant/notification-templates/${encodeURIComponent(templateKey)}/${encodeURIComponent(locale)}`
}

export async function listNotificationTemplates(): Promise<NotificationTemplateListResponse> {
  return request<NotificationTemplateListResponse>('/api/admin/v1/tenant/notification-templates')
}

export async function getNotificationTemplate(
  templateKey: string,
  locale: string,
): Promise<NotificationTemplateDetail> {
  return request<NotificationTemplateDetail>(notificationTemplatePath(templateKey, locale))
}

export async function updateNotificationTemplate(
  csrfToken: string,
  templateKey: string,
  locale: string,
  input: NotificationTemplateUpdateRequest,
  snapshot?: object,
): Promise<NotificationTemplateDetail> {
  return replaceResource(notificationTemplatePath(templateKey, locale), csrfToken, input, snapshot)
}

export async function resetNotificationTemplate(
  csrfToken: string,
  templateKey: string,
  locale: string,
  snapshot?: object,
): Promise<NotificationTemplateDetail> {
  return request(
    notificationTemplatePath(templateKey, locale),
    conditionalAdminRequest(csrfToken, 'DELETE', undefined, snapshot),
  )
}

export async function previewNotificationTemplate(
  csrfToken: string,
  templateKey: string,
  locale: string,
  input: Partial<NotificationTemplateUpdateRequest>,
): Promise<NotificationTemplatePreviewResponse> {
  return request(
    `${notificationTemplatePath(templateKey, locale)}/preview`,
    adminRequest(csrfToken, 'POST', input),
  )
}

// 宛先は指定できない。サーバが操作者本人の検証済みアドレスに固定する。
export async function sendTestNotification(
  csrfToken: string,
  templateKey: string,
  locale: string,
): Promise<NotificationTemplateTestSendResponse> {
  return request(
    `${notificationTemplatePath(templateKey, locale)}/test`,
    adminRequest(csrfToken, 'POST'),
  )
}

export async function getTenantUserAttributeSchema(): Promise<TenantUserAttributeSchemaResponse> {
  return request<TenantUserAttributeSchemaResponse>('/api/admin/v1/tenant/user-attribute-schema')
}

export async function updateTenantUserAttributeSchema(
  csrfToken: string,
  attributes: UserAttributeDef[],
  snapshot?: object,
): Promise<TenantUserAttributeSchemaResponse> {
  return replaceResource(
    '/api/admin/v1/tenant/user-attribute-schema',
    csrfToken,
    { attributes },
    snapshot,
  )
}

export async function getTenantGroupAttributeSchema(): Promise<TenantGroupAttributeSchemaResponse> {
  return request<TenantGroupAttributeSchemaResponse>('/api/admin/v1/tenant/group-attribute-schema')
}

export async function updateTenantGroupAttributeSchema(
  csrfToken: string,
  attributes: GroupAttributeDef[],
  snapshot?: object,
): Promise<TenantGroupAttributeSchemaResponse> {
  return replaceResource(
    '/api/admin/v1/tenant/group-attribute-schema',
    csrfToken,
    { attributes },
    snapshot,
  )
}

export async function listAdminTenants(): Promise<TenantSummaryResponse[]> {
  const tenants: TenantSummaryResponse[] = []
  let cursor: string | undefined
  do {
    const page = await requestCursorPage<TenantListResponse>(
      cursor
        ? `/api/admin/v1/tenants?cursor=${encodeURIComponent(cursor)}`
        : '/api/admin/v1/tenants',
    )
    tenants.push(...page.body.tenants)
    cursor = page.nextCursor ?? undefined
  } while (cursor)
  return tenants
}

export async function getAdminTenant(realm: string): Promise<TenantSummaryResponse> {
  return request<TenantSummaryResponse>(`/api/admin/v1/tenants/${encodeURIComponent(realm)}`)
}

export async function createAdminTenant(
  csrfToken: string,
  input: TenantCreateRequest,
): Promise<TenantSummaryResponse> {
  return request('/api/admin/v1/tenants', adminRequest(csrfToken, 'POST', input))
}

export async function updateAdminTenant(
  csrfToken: string,
  tenantID: string,
  input: TenantUpdateRequest,
): Promise<TenantSummaryResponse> {
  return request(
    `/api/admin/v1/tenants/${encodeURIComponent(tenantID)}`,
    adminRequest(csrfToken, 'PATCH', input),
  )
}

export async function setAdminTenantDisabled(
  csrfToken: string,
  tenantID: string,
  disabled: boolean,
): Promise<void> {
  await request(
    `/api/admin/v1/tenants/${encodeURIComponent(tenantID)}/${disabled ? 'disable' : 'enable'}`,
    adminRequest(csrfToken, 'POST'),
  )
}

export async function setAdminTenantEndpointStyle(
  csrfToken: string,
  tenantID: string,
  endpointStyle: NonNullable<TenantSummaryResponse['endpoint_style']>,
): Promise<void> {
  await request(
    `/api/admin/v1/tenants/${encodeURIComponent(tenantID)}/endpoint-style`,
    adminRequest(csrfToken, 'PUT', { endpoint_style: endpointStyle }),
  )
}

export async function listAdminGroups({ all = false } = {}): Promise<GroupSummaryResponse[]> {
  if (all) {
    const groups: GroupSummaryResponse[] = []
    let cursor: string | undefined
    do {
      const page = await listAdminGroupsPage({ limit: PICKER_LIST_LIMIT, cursor })
      groups.push(...page.groups)
      cursor = page.nextCursor ?? undefined
    } while (cursor)
    return groups
  }
  return (await request<GroupListResponse>(`/api/admin/v1/groups?limit=${PICKER_LIST_LIMIT}`))
    .groups
}

export type AdminGroupPage = PaginationPageMetadata & {
  groups: GroupSummaryResponse[]
}

// listAdminGroupsPage はグループ一覧画面専用の addressable cursor pagination 専用の関数である。
export async function listAdminGroupsPage(params?: {
  cursor?: string
  limit?: number
}): Promise<AdminGroupPage> {
  const page = await requestPage<GroupListResponse>(
    `/api/admin/v1/groups${pageQueryString(params)}`,
  )
  return {
    groups: page.body.groups,
    hasFirst: page.hasFirst,
    previousCursor: page.previousCursor,
    nextCursor: page.nextCursor,
    lastCursor: page.lastCursor,
    totalItems: page.totalItems,
    totalPages: page.totalPages,
    currentPage: page.currentPage,
    pageSize: page.pageSize,
  }
}

export async function getAdminGroup(id: string): Promise<GetGroupHttpResponse> {
  return request(`/api/admin/v1/groups/${encodeURIComponent(id)}`)
}

export async function updateDynamicGroupRule(csrfToken: string, id: string, expression: string) {
  return request<NonNullable<GroupSummaryResponse['dynamic_rule']>>(
    `/api/admin/v1/groups/${encodeURIComponent(id)}/dynamic-rule`,
    adminRequest(csrfToken, 'PUT', { expression }),
  )
}

export async function previewDynamicGroupRule(
  csrfToken: string,
  id: string,
  expression: string,
  userIDs: string[],
) {
  return request<PreviewDynamicGroupRuleHttpResponse>(
    `/api/admin/v1/groups/${encodeURIComponent(id)}/dynamic-rule/preview`,
    adminRequest(csrfToken, 'POST', { expression, user_ids: userIDs }),
  )
}

export async function setDynamicGroupRuleEnabled(csrfToken: string, id: string, enabled: boolean) {
  return request<NonNullable<GroupSummaryResponse['dynamic_rule']>>(
    `/api/admin/v1/groups/${encodeURIComponent(id)}/dynamic-rule/${enabled ? 'enable' : 'disable'}`,
    adminRequest(csrfToken, 'POST'),
  )
}

export async function createAdminGroup(
  csrfToken: string,
  input: GroupCreateRequest,
): Promise<GroupSummaryResponse> {
  return request('/api/admin/v1/groups', adminRequest(csrfToken, 'POST', input))
}

export async function updateAdminGroup(
  csrfToken: string,
  id: string,
  input: GroupUpdateRequest,
  snapshot?: object,
): Promise<GroupSummaryResponse> {
  return request(
    `/api/admin/v1/groups/${encodeURIComponent(id)}`,
    conditionalAdminRequest(csrfToken, 'PATCH', input, snapshot),
  )
}

export async function deleteAdminGroup(
  csrfToken: string,
  id: string,
  snapshot?: object,
): Promise<void> {
  snapshot = await readSnapshotIfNeeded(`/api/admin/v1/groups/${encodeURIComponent(id)}`, snapshot)
  await request(
    `/api/admin/v1/groups/${encodeURIComponent(id)}`,
    conditionalAdminRequest(csrfToken, 'DELETE', undefined, snapshot),
  )
}

export async function setAdminGroupRoleDelegation(
  csrfToken: string,
  id: string,
  input: GroupRoleDelegationRequest,
): Promise<GroupSummaryResponse> {
  return request(
    `/api/admin/v1/groups/${encodeURIComponent(id)}/role-delegation`,
    adminRequest(csrfToken, 'PUT', input),
  )
}

// addAdminGroupAgentMember は Agent をエージェントの Group へ加える (REQ-IDMANAGEMENT-117)。
export async function addAdminGroupAgentMember(
  csrfToken: string,
  groupID: string,
  agentID: string,
): Promise<void> {
  await request(
    `/api/admin/v1/groups/${encodeURIComponent(groupID)}/agent-members/${encodeURIComponent(agentID)}`,
    adminRequest(csrfToken, 'POST'),
  )
}

export async function removeAdminGroupAgentMember(
  csrfToken: string,
  groupID: string,
  agentID: string,
): Promise<void> {
  await request(
    `/api/admin/v1/groups/${encodeURIComponent(groupID)}/agent-members/${encodeURIComponent(agentID)}`,
    adminRequest(csrfToken, 'DELETE'),
  )
}

export async function addAdminGroupMember(
  csrfToken: string,
  groupID: string,
  userID: string,
): Promise<void> {
  await request(
    `/api/admin/v1/groups/${encodeURIComponent(groupID)}/members/${encodeURIComponent(userID)}`,
    adminRequest(csrfToken, 'POST'),
  )
}

export async function removeAdminGroupMember(
  csrfToken: string,
  groupID: string,
  userID: string,
): Promise<void> {
  await request(
    `/api/admin/v1/groups/${encodeURIComponent(groupID)}/members/${encodeURIComponent(userID)}`,
    adminRequest(csrfToken, 'DELETE'),
  )
}

export async function getAdminUserGroups(id: string): Promise<UserGroupsResponse> {
  const base = `/api/admin/v1/users/${encodeURIComponent(id)}/groups`
  const groups: GroupSummaryResponse[] = []
  let summary: Omit<UserGroupsResponse, 'groups'> | undefined
  let cursor: string | undefined
  do {
    const page = await requestCursorPage<UserGroupsResponse>(
      cursor ? `${base}?cursor=${encodeURIComponent(cursor)}` : base,
    )
    const { groups: pageGroups, ...rest } = page.body
    groups.push(...pageGroups)
    summary ??= rest
    cursor = page.nextCursor ?? undefined
  } while (cursor)
  return {
    groups,
    direct_roles: summary?.direct_roles ?? [],
    group_roles: summary?.group_roles ?? [],
    effective_roles: summary?.effective_roles ?? [],
    role_sources: summary?.role_sources ?? [],
  }
}

export async function listAdminAgents(): Promise<AgentSummaryResponse[]> {
  return (await request<AgentListResponse>(`/api/admin/v1/agents?limit=${PICKER_LIST_LIMIT}`))
    .agents
}

export type AdminAgentPage = PaginationPageMetadata & {
  agents: AgentSummaryResponse[]
}

// listAdminAgentsPage はエージェント一覧画面専用の addressable cursor pagination 専用の関数である。
export async function listAdminAgentsPage(params?: {
  cursor?: string
  limit?: number
}): Promise<AdminAgentPage> {
  const page = await requestPage<AgentListResponse>(
    `/api/admin/v1/agents${pageQueryString(params)}`,
  )
  return {
    agents: page.body.agents,
    hasFirst: page.hasFirst,
    previousCursor: page.previousCursor,
    nextCursor: page.nextCursor,
    lastCursor: page.lastCursor,
    totalItems: page.totalItems,
    totalPages: page.totalPages,
    currentPage: page.currentPage,
    pageSize: page.pageSize,
  }
}

export async function getAdminAgent(id: string): Promise<AgentSummaryResponse> {
  return request<AgentSummaryResponse>(`/api/admin/v1/agents/${encodeURIComponent(id)}`)
}

// getAgentInventory は所有者不在、休眠、未束縛の所見を付けた Agent の棚卸しを返す
// (REQ-IDMANAGEMENT-094)。finding を省くと全件、dormantDays を省くとサーバーの既定 (90 日) を使う。
export async function getAgentInventory(params?: {
  finding?: AgentInventoryFinding
  dormantDays?: number
}): Promise<AgentInventoryResponse> {
  const search = new URLSearchParams()
  if (params?.finding) search.set('finding', params.finding)
  if (params?.dormantDays !== undefined) search.set('dormant_days', String(params.dormantDays))
  const query = search.toString()
  return request<AgentInventoryResponse>(`/api/admin/v1/agent-inventory${query ? `?${query}` : ''}`)
}

// listAgentObservations は未確認の観測を候補とともに返す (REQ-IDMANAGEMENT-098)。
export async function listAgentObservations(params?: {
  decision?: AgentObservationDecision
}): Promise<AgentObservationEntry[]> {
  const search = new URLSearchParams({ limit: '100' })
  if (params?.decision) search.set('decision', params.decision)
  const body = await request<AgentObservationListResponse>(
    `/api/admin/v1/agent-observations?${search.toString()}`,
  )
  return body.observations
}

export async function confirmAgentObservation(
  csrfToken: string,
  id: string,
  agentID: string,
): Promise<AgentObservationEntry> {
  return request<AgentObservationEntry>(
    `/api/admin/v1/agent-observations/${encodeURIComponent(id)}/confirm`,
    adminRequest(csrfToken, 'POST', { agent_id: agentID }),
  )
}

export async function excludeAgentObservation(
  csrfToken: string,
  id: string,
): Promise<AgentObservationEntry> {
  return request<AgentObservationEntry>(
    `/api/admin/v1/agent-observations/${encodeURIComponent(id)}/exclude`,
    adminRequest(csrfToken, 'POST'),
  )
}

export async function reopenAgentObservation(
  csrfToken: string,
  id: string,
): Promise<AgentObservationEntry> {
  return request<AgentObservationEntry>(
    `/api/admin/v1/agent-observations/${encodeURIComponent(id)}/reopen`,
    adminRequest(csrfToken, 'POST'),
  )
}

export async function registerAdminAgent(
  csrfToken: string,
  input: AgentRegisterRequest,
): Promise<AgentSummaryResponse> {
  return request('/api/admin/v1/agents', adminRequest(csrfToken, 'POST', input))
}

export async function updateAdminAgent(
  csrfToken: string,
  id: string,
  input: AgentUpdateRequest,
): Promise<AgentSummaryResponse> {
  return request(
    `/api/admin/v1/agents/${encodeURIComponent(id)}`,
    adminRequest(csrfToken, 'PATCH', input),
  )
}

export async function disableAdminAgent(csrfToken: string, id: string): Promise<void> {
  await request(
    `/api/admin/v1/agents/${encodeURIComponent(id)}/disable`,
    adminRequest(csrfToken, 'POST'),
  )
}

export async function enableAdminAgent(csrfToken: string, id: string): Promise<void> {
  await request(
    `/api/admin/v1/agents/${encodeURIComponent(id)}/enable`,
    adminRequest(csrfToken, 'POST'),
  )
}

export async function killAdminAgent(csrfToken: string, id: string): Promise<void> {
  await request(
    `/api/admin/v1/agents/${encodeURIComponent(id)}/kill`,
    adminRequest(csrfToken, 'POST'),
  )
}

export async function deleteAdminAgent(csrfToken: string, id: string): Promise<void> {
  await request(`/api/admin/v1/agents/${encodeURIComponent(id)}`, adminRequest(csrfToken, 'DELETE'))
}

export async function createAdminAgentKeyClient(
  csrfToken: string,
  input: { name: string; scope: string } & (
    | { jwks: { keys: Record<string, unknown>[] } }
    | { jwks_uri: string }
  ),
): Promise<string> {
  // JWKS の URL を使えば、鍵の更新に管理画面の操作が要らない (REQ-IDMANAGEMENT-105)。
  const keys = 'jwks' in input ? { jwks: input.jwks } : { jwks_uri: input.jwks_uri }
  return createAdminAgentClient(csrfToken, input.name, input.scope, {
    token_endpoint_auth_method: 'private_key_jwt',
    ...keys,
  })
}

// createAdminAgentMetadataClient は、クライアント ID メタデータ文書の URL を client_id に使う公開クライアントを
// 許可する。名前、リダイレクト URI、グラントは文書から得るので、上限のスコープだけを送る (REQ-OAUTH2-118)。
export async function createAdminAgentMetadataClient(
  csrfToken: string,
  input: { metadataURL: string; scope: string },
): Promise<string> {
  const result = await request<AdminOAuth2ClientCreateResponse>(
    '/api/admin/v1/clients',
    adminRequest(csrfToken, 'POST', {
      client_id_metadata_document: input.metadataURL,
      scope: input.scope,
    }),
  )
  return result.client.client_id
}

// ワークロードのトークンで認証するクライアント（SPIFFE の JWT-SVID は spiffe_jwt）は鍵を
// 持たない。ワークロードとの対応付けは Workload Identity の関連付けで登録する (REQ-OAUTH2-089)。
export async function createAdminAgentWorkloadClient(
  csrfToken: string,
  input: { name: string; scope: string; method: 'spiffe_jwt' | 'federated_jwt' },
): Promise<string> {
  return createAdminAgentClient(csrfToken, input.name, input.scope, {
    token_endpoint_auth_method: input.method,
  })
}

async function createAdminAgentClient(
  csrfToken: string,
  name: string,
  scope: string,
  authentication: Record<string, unknown>,
): Promise<string> {
  const result = await request<AdminOAuth2ClientCreateResponse>(
    '/api/admin/v1/clients',
    adminRequest(csrfToken, 'POST', {
      client_name: name,
      client_type: 'confidential',
      redirect_uris: [],
      grant_types: ['client_credentials', 'urn:openid:params:grant-type:ciba'],
      scope,
      ...authentication,
      fapi_profile: 'none',
    }),
  )
  return result.client.client_id
}

export async function bindAdminAgentCredential(
  csrfToken: string,
  agentID: string,
  clientID: string,
): Promise<void> {
  await request(
    `/api/admin/v1/agents/${encodeURIComponent(agentID)}/credentials`,
    adminRequest(csrfToken, 'POST', { client_id: clientID }),
  )
}

export async function unbindAdminAgentCredential(
  csrfToken: string,
  agentID: string,
  clientID: string,
): Promise<void> {
  await request(
    `/api/admin/v1/agents/${encodeURIComponent(agentID)}/credentials/${encodeURIComponent(clientID)}`,
    adminRequest(csrfToken, 'DELETE'),
  )
}

export async function listSamlIDPProfiles(): Promise<SamlIdentityProviderProfileAdminResponse[]> {
  return (
    await request<ListSamlIdentityProviderProfilesHttpResponse>('/api/admin/v1/saml/idp-profiles')
  ).profiles
}

export async function createSamlIDPProfile(
  csrfToken: string,
  input: SamlIdentityProviderProfileRequest,
): Promise<SamlIdentityProviderProfileAdminResponse> {
  return request('/api/admin/v1/saml/idp-profiles', adminRequest(csrfToken, 'POST', input))
}

export async function updateSamlIDPProfile(
  csrfToken: string,
  profileID: string,
  input: SamlIdentityProviderProfileRequest,
): Promise<SamlIdentityProviderProfileAdminResponse> {
  return request(
    `/api/admin/v1/saml/idp-profiles/${encodeURIComponent(profileID)}`,
    adminRequest(csrfToken, 'PUT', input),
  )
}

export async function deleteSamlIDPProfile(csrfToken: string, profileID: string): Promise<void> {
  await request(
    `/api/admin/v1/saml/idp-profiles/${encodeURIComponent(profileID)}`,
    adminRequest(csrfToken, 'DELETE'),
  )
}

export async function listAdminApplications(): Promise<AdminApplicationResponse[]> {
  return (
    await request<AdminApplicationListResponse>(
      `/api/admin/v1/applications?limit=${PICKER_LIST_LIMIT}`,
    )
  ).applications
}

export type AdminApplicationPage = PaginationPageMetadata & {
  applications: AdminApplicationResponse[]
}

// listAdminApplicationsPage はアプリケーション一覧画面専用の addressable cursor pagination 専用の関数である。
export async function listAdminApplicationsPage(params?: {
  cursor?: string
  limit?: number
}): Promise<AdminApplicationPage> {
  const page = await requestPage<AdminApplicationListResponse>(
    `/api/admin/v1/applications${pageQueryString(params)}`,
  )
  return {
    applications: page.body.applications,
    hasFirst: page.hasFirst,
    previousCursor: page.previousCursor,
    nextCursor: page.nextCursor,
    lastCursor: page.lastCursor,
    totalItems: page.totalItems,
    totalPages: page.totalPages,
    currentPage: page.currentPage,
    pageSize: page.pageSize,
  }
}

export async function getAdminApplication(id: string): Promise<AdminApplicationDetailResponse> {
  return request<AdminApplicationDetailResponse>(
    `/api/admin/v1/applications/${encodeURIComponent(id)}`,
  )
}

export async function listApplicationTemplates(): Promise<ApplicationTemplate[]> {
  return (await request<ApplicationTemplateListResponse>('/api/admin/v1/application-templates'))
    .templates
}

export async function createApplicationFromTemplate(
  csrfToken: string,
  input: ApplicationFromTemplateRequest,
): Promise<ApplicationFromTemplateResponse> {
  return request('/api/admin/v1/applications/from-template', adminRequest(csrfToken, 'POST', input))
}

export async function createAdminApplication(
  csrfToken: string,
  input: AdminApplicationCreateRequest,
): Promise<AdminApplicationCreateResponse> {
  return request('/api/admin/v1/applications', adminRequest(csrfToken, 'POST', input))
}

// updateOidcApplicationSettings は、基本情報と OIDC 設定を一つの確定で更新する。どちらかが拒否されれば、どちらも変わらない。
export async function updateOidcApplicationSettings(
  csrfToken: string,
  id: string,
  input: OidcApplicationSettingsUpdateRequest,
  snapshot?: object,
): Promise<AdminApplicationDetailResponse> {
  return request(
    `/api/admin/v1/applications/${encodeURIComponent(id)}/oidc-settings`,
    conditionalAdminRequest(csrfToken, 'PATCH', input, snapshot),
  )
}

export async function rotateApplicationClientSecret(
  csrfToken: string,
  id: string,
  graceDays: number,
): Promise<RotateApplicationClientSecretResponse> {
  return request(
    `/api/admin/v1/applications/${encodeURIComponent(id)}/oidc/rotate-secret`,
    adminRequest(csrfToken, 'POST', { grace_days: graceDays }),
  )
}

export async function issueApplicationClientSecret(
  csrfToken: string,
  id: string,
  expiresInDays: number,
): Promise<IssueApplicationClientSecretResponse> {
  return request(
    `/api/admin/v1/applications/${encodeURIComponent(id)}/oidc/client-secrets`,
    adminRequest(csrfToken, 'POST', { expires_in_days: expiresInDays }),
  )
}

export async function revokeApplicationClientSecret(
  csrfToken: string,
  id: string,
  credentialID: string,
): Promise<RevokeApplicationClientSecretResponse> {
  return request(
    `/api/admin/v1/applications/${encodeURIComponent(id)}/oidc/client-secrets/${encodeURIComponent(credentialID)}`,
    adminRequest(csrfToken, 'DELETE'),
  )
}

export async function updateApplicationWsFedConfig(
  csrfToken: string,
  id: string,
  input: ApplicationWsFedConfigUpdateRequest,
): Promise<void> {
  await request(
    `/api/admin/v1/applications/${encodeURIComponent(id)}/wsfed`,
    adminRequest(csrfToken, 'PATCH', input),
  )
}

export async function updateApplicationSamlConfig(
  csrfToken: string,
  id: string,
  input: ApplicationSamlConfigUpdateRequest,
): Promise<void> {
  await request(
    `/api/admin/v1/applications/${encodeURIComponent(id)}/saml`,
    adminRequest(csrfToken, 'PATCH', input),
  )
}

export async function updateAdminApplication(
  csrfToken: string,
  id: string,
  input: AdminApplicationUpdateRequest,
  snapshot?: object,
): Promise<AdminApplicationResponse> {
  return request(
    `/api/admin/v1/applications/${encodeURIComponent(id)}`,
    conditionalAdminRequest(csrfToken, 'PATCH', input, snapshot),
  )
}

export async function uploadApplicationIcon(
  csrfToken: string,
  id: string,
  file: File,
): Promise<AdminApplicationResponse> {
  const form = new FormData()
  form.set('file', file)
  // 本文は multipart なので Content-Type をブラウザーに任せ、Bearer は共通の処理が付ける。
  const body = await request<ApplicationIconUploadResponse>(
    `/api/admin/v1/applications/${encodeURIComponent(id)}/icon`,
    { method: 'POST', headers: { 'X-CSRF-Token': csrfToken }, body: form },
  )
  if (!body?.application) {
    throw new AuthenticationAPIError('Could not upload the icon.')
  }
  return body.application
}

export async function deleteApplicationIcon(
  csrfToken: string,
  id: string,
): Promise<AdminApplicationResponse> {
  return (
    await request<ApplicationIconUploadResponse>(
      `/api/admin/v1/applications/${encodeURIComponent(id)}/icon`,
      adminRequest(csrfToken, 'DELETE'),
    )
  ).application
}

export async function deleteAdminApplication(
  csrfToken: string,
  id: string,
  snapshot?: object,
): Promise<void> {
  snapshot = await readSnapshotIfNeeded(
    `/api/admin/v1/applications/${encodeURIComponent(id)}`,
    snapshot,
  )
  await request(
    `/api/admin/v1/applications/${encodeURIComponent(id)}`,
    conditionalAdminRequest(csrfToken, 'DELETE', undefined, snapshot),
  )
}

// Assignments 一覧はまだ「さらに読み込む」UI に移行しておらず (T007 follow-up)、当面は
// PICKER_LIST_LIMIT で切り詰めた1ページのみを表示する。
export async function listApplicationAssignments(
  id: string,
): Promise<ApplicationAssignmentResponse[]> {
  return (
    await request<ApplicationAssignmentListResponse>(
      `/api/admin/v1/applications/${encodeURIComponent(id)}/assignments?limit=${PICKER_LIST_LIMIT}`,
    )
  ).assignments
}

export async function assignApplication(
  csrfToken: string,
  id: string,
  input: ApplicationAssignmentRequest,
): Promise<ApplicationAssignmentResponse> {
  return request(
    `/api/admin/v1/applications/${encodeURIComponent(id)}/assignments`,
    adminRequest(csrfToken, 'POST', input),
  )
}

export async function unassignApplication(
  csrfToken: string,
  id: string,
  subjectType: 'user' | 'group',
  subjectID: string,
): Promise<void> {
  await request(
    `/api/admin/v1/applications/${encodeURIComponent(id)}/assignments/${encodeURIComponent(subjectType)}/${encodeURIComponent(subjectID)}`,
    adminRequest(csrfToken, 'DELETE'),
  )
}

export async function getAppSignInPolicy(id: string): Promise<AppSignInPolicyResponse> {
  return await request<AppSignInPolicyResponse>(
    `/api/admin/v1/applications/${encodeURIComponent(id)}/sign-in-policy`,
  )
}

export async function updateAppSignInPolicy(
  csrfToken: string,
  id: string,
  rules: SignInRule[],
  snapshot?: object,
): Promise<AppSignInPolicyResponse> {
  return replaceResource<AppSignInPolicyResponse>(
    `/api/admin/v1/applications/${encodeURIComponent(id)}/sign-in-policy`,
    csrfToken,
    { rules },
    snapshot,
  )
}

export async function getAgentSignInPolicy(id: string): Promise<AgentSignInPolicyResponse> {
  return request<AgentSignInPolicyResponse>(
    `/api/admin/v1/agents/${encodeURIComponent(id)}/sign-in-policy`,
  )
}

// updateAgentSignInPolicy は Agent の上書きを置き換える。空の規則はテナントのデフォルトに戻す (REQ-OAUTH2-142)。
export async function updateAgentSignInPolicy(
  csrfToken: string,
  id: string,
  rules: SignInRule[],
  snapshot?: object,
): Promise<AgentSignInPolicyResponse> {
  return replaceResource<AgentSignInPolicyResponse>(
    `/api/admin/v1/agents/${encodeURIComponent(id)}/sign-in-policy`,
    csrfToken,
    { rules },
    snapshot,
  )
}

// テナントデフォルトサインインポリシー。
export async function getTenantDefaultSignInPolicy(): Promise<TenantDefaultSignInPolicyResponse> {
  return request<TenantDefaultSignInPolicyResponse>('/api/admin/v1/default-sign-in-policy')
}

export async function updateTenantDefaultSignInPolicy(
  csrfToken: string,
  rules: SignInRule[],
  snapshot?: object,
): Promise<TenantDefaultSignInPolicyResponse> {
  return replaceResource<TenantDefaultSignInPolicyResponse>(
    '/api/admin/v1/default-sign-in-policy',
    csrfToken,
    { rules },
    snapshot,
  )
}

export async function issueMfaEnrollmentBypass(
  csrfToken: string,
  userID: string,
): Promise<MfaEnrollmentBypass> {
  return (
    await request<MfaEnrollmentBypassResponse>(
      `/api/admin/v1/users/${encodeURIComponent(userID)}/mfa-enrollment-bypass`,
      adminRequest(csrfToken, 'POST', { expires_in_seconds: 900 }),
    )
  ).bypass
}

export async function revokeMfaEnrollmentBypass(csrfToken: string, userID: string): Promise<void> {
  await request(
    `/api/admin/v1/users/${encodeURIComponent(userID)}/mfa-enrollment-bypass`,
    adminRequest(csrfToken, 'DELETE'),
  )
}

export async function resetUserAuthenticators(
  csrfToken: string,
  userID: string,
  targets: AuthenticatorResetTarget[],
): Promise<AuthenticatorResetResponse> {
  return await request<AuthenticatorResetResponse>(
    `/api/admin/v1/users/${encodeURIComponent(userID)}/authenticator-reset`,
    adminRequest(csrfToken, 'POST', { targets }),
  )
}

// Admin session management: view and revoke a
// target user's sessions. Unlike self-service /api/account/v1/sessions, these
// have no `current` marker and session revoke also cascades to that
// session's refresh tokens server-side (RevokeTokensBySid).
export async function listAdminUserSessions(userID: string): Promise<SessionRecord[]> {
  return (
    await request<SessionRecordListResponse>(
      `/api/admin/v1/users/${encodeURIComponent(userID)}/sessions`,
    )
  ).sessions
}

export async function revokeAdminUserSession(
  csrfToken: string,
  userID: string,
  sessionID: string,
): Promise<void> {
  await request(
    `/api/admin/v1/users/${encodeURIComponent(userID)}/sessions/${encodeURIComponent(sessionID)}/revoke`,
    adminRequest(csrfToken, 'POST'),
  )
}

export async function revokeAllAdminUserSessions(csrfToken: string, userID: string): Promise<void> {
  await request(
    `/api/admin/v1/users/${encodeURIComponent(userID)}/sessions/revoke-all`,
    adminRequest(csrfToken, 'POST'),
  )
}

const RISKY_SIGN_IN_STATES = ['unreviewed', 'confirmed_safe', 'confirmed_compromised'] as const
export function isRiskySignInState(value: unknown): value is RiskySignInState {
  return RISKY_SIGN_IN_STATES.some((state) => state === value)
}

export type RiskySignInPage = PaginationPageMetadata & { signIns: RiskySignIn[] }

export async function listRiskySignInsPage(params: {
  state?: RiskySignInState
  cursor?: string
}): Promise<RiskySignInPage> {
  const query = new URLSearchParams()
  if (params.state) query.set('state', params.state)
  if (params.cursor) query.set('cursor', params.cursor)
  const { body, ...page } = await requestPage<RiskySignInListResponse>(
    `/api/admin/v1/risky-sign-ins${query.size > 0 ? `?${query}` : ''}`,
  )
  return { ...page, signIns: body.risky_sign_ins }
}

export async function confirmRiskySignIn(
  csrfToken: string,
  id: string,
  verdict: 'safe' | 'compromised',
): Promise<RiskySignIn> {
  return request(
    `/api/admin/v1/risky-sign-ins/${encodeURIComponent(id)}/confirm-${verdict}`,
    adminRequest(csrfToken, 'POST'),
  )
}

export async function listIPDataSources(): Promise<IPDataSource[]> {
  return (await request<IPDataSourceListResponse>('/api/admin/v1/ip-data-sources')).ip_data_sources
}

// ApplicationCategory の管理。tenant 単位で定義し Application に付与する。
export async function listApplicationCategories(): Promise<AdminApplicationCategoryResponse[]> {
  return (
    await request<AdminApplicationCategoryListResponse>('/api/admin/v1/application-categories')
  ).categories
}

export async function createApplicationCategory(
  csrfToken: string,
  input: AdminApplicationCategoryRequest,
): Promise<AdminApplicationCategoryResponse> {
  return (
    await request<CreateApplicationCategoryHttpResponse>(
      '/api/admin/v1/application-categories',
      adminRequest(csrfToken, 'POST', input),
    )
  ).category
}

export async function updateApplicationCategory(
  csrfToken: string,
  categoryID: string,
  input: AdminApplicationCategoryRequest,
): Promise<AdminApplicationCategoryResponse> {
  return (
    await request<UpdateApplicationCategoryHttpResponse>(
      `/api/admin/v1/application-categories/${encodeURIComponent(categoryID)}`,
      adminRequest(csrfToken, 'PATCH', input),
    )
  ).category
}

export async function deleteApplicationCategory(
  csrfToken: string,
  categoryID: string,
): Promise<void> {
  await request(
    `/api/admin/v1/application-categories/${encodeURIComponent(categoryID)}`,
    adminRequest(csrfToken, 'DELETE'),
  )
}

export async function setApplicationCategories(
  csrfToken: string,
  id: string,
  categoryIDs: string[],
): Promise<AdminApplicationResponse> {
  return request(
    `/api/admin/v1/applications/${encodeURIComponent(id)}/categories`,
    adminRequest(csrfToken, 'PUT', { category_ids: categoryIDs }),
  )
}

export async function listApiTokens(): Promise<ApiTokenMetadata[]> {
  return (await request<ListApiTokensHttpResponse>('/api/admin/v1/api-tokens')).tokens
}

export async function createApiToken(
  csrfToken: string,
  input: IssueApiTokenHttpRequest,
): Promise<IssueApiTokenHttpResponse> {
  return request('/api/admin/v1/api-tokens', adminRequest(csrfToken, 'POST', input))
}

export async function revokeApiToken(csrfToken: string, id: string): Promise<void> {
  await request(
    `/api/admin/v1/api-tokens/${encodeURIComponent(id)}`,
    adminRequest(csrfToken, 'DELETE'),
  )
}

export async function registerAdminApplicationProvisioning(
  csrfToken: string,
  applicationID: string,
  input: RegisterProvisioningConnectionHttpRequest,
): Promise<ProvisioningConnection> {
  return request(
    `/api/admin/v1/applications/${encodeURIComponent(applicationID)}/provisioning`,
    adminRequest(csrfToken, 'POST', input),
  )
}

export async function getAdminApplicationProvisioning(
  applicationID: string,
): Promise<ProvisioningConnection> {
  return request(`/api/admin/v1/applications/${encodeURIComponent(applicationID)}/provisioning`)
}

export async function updateAdminApplicationProvisioning(
  csrfToken: string,
  applicationID: string,
  input: UpdateProvisioningConnectionHttpRequest,
): Promise<ProvisioningConnection> {
  return request(
    `/api/admin/v1/applications/${encodeURIComponent(applicationID)}/provisioning`,
    adminRequest(csrfToken, 'PATCH', input),
  )
}

export async function deleteAdminApplicationProvisioning(
  csrfToken: string,
  applicationID: string,
): Promise<void> {
  await request(
    `/api/admin/v1/applications/${encodeURIComponent(applicationID)}/provisioning`,
    adminRequest(csrfToken, 'DELETE'),
  )
}

export async function testAdminApplicationProvisioning(
  csrfToken: string,
  applicationID: string,
): Promise<TestProvisioningConnectionHttpResponse> {
  return request(
    `/api/admin/v1/applications/${encodeURIComponent(applicationID)}/provisioning/test`,
    adminRequest(csrfToken, 'POST'),
  )
}

export async function provisionOnDemand(
  csrfToken: string,
  applicationID: string,
  subjectType: ProvisioningSourceType,
  subjectID: string,
): Promise<ProvisioningTask> {
  return request(
    `/api/admin/v1/applications/${encodeURIComponent(applicationID)}/provisioning/on-demand`,
    adminRequest(csrfToken, 'POST', { subject_type: subjectType, subject_id: subjectID }),
  )
}

export async function startAdminApplicationProvisioningFullResync(
  csrfToken: string,
  applicationID: string,
): Promise<StartFullResyncHttpResponse> {
  return request(
    `/api/admin/v1/applications/${encodeURIComponent(applicationID)}/provisioning/full-resync`,
    adminRequest(csrfToken, 'POST'),
  )
}

export async function resumeAdminApplicationProvisioning(
  csrfToken: string,
  applicationID: string,
): Promise<ProvisioningConnection> {
  return request(
    `/api/admin/v1/applications/${encodeURIComponent(applicationID)}/provisioning/resume`,
    adminRequest(csrfToken, 'POST'),
  )
}

// タスクの一覧はまだ「さらに読み込む」UI に移行しておらず (T007 follow-up)、当面は
// PICKER_LIST_LIMIT で切り詰めた1ページのみを表示する。
export async function listAdminApplicationProvisioningTasks(
  applicationID: string,
  status?: ProvisioningTaskStatus,
): Promise<ProvisioningTask[]> {
  const params = new URLSearchParams({ limit: String(PICKER_LIST_LIMIT) })
  if (status) params.set('status', status)
  return (
    await request<ListProvisioningTasksHttpResponse>(
      `/api/admin/v1/applications/${encodeURIComponent(applicationID)}/provisioning/tasks?${params.toString()}`,
    )
  ).tasks
}

export async function getAdminApplicationProvisioningTask(
  applicationID: string,
  taskID: string,
): Promise<ProvisioningTask> {
  return request(
    `/api/admin/v1/applications/${encodeURIComponent(applicationID)}/provisioning/tasks/${encodeURIComponent(taskID)}`,
  )
}

export async function retryAdminApplicationProvisioningTask(
  csrfToken: string,
  applicationID: string,
  taskID: string,
): Promise<ProvisioningTask> {
  return request(
    `/api/admin/v1/applications/${encodeURIComponent(applicationID)}/provisioning/tasks/${encodeURIComponent(taskID)}/retry`,
    adminRequest(csrfToken, 'POST'),
  )
}

export async function listAdminTenantProvisioningConnections(): Promise<ProvisioningConnection[]> {
  return (
    await request<ListTenantProvisioningConnectionsHttpResponse>(
      '/api/admin/v1/provisioning/connections',
    )
  ).connections
}

const crossAppAccessIssuePoliciesPath = '/api/admin/v1/cross-app-access/issue-policies'
const crossAppAccessRedeemPoliciesPath = '/api/admin/v1/cross-app-access/redeem-policies'

export async function listCrossAppAccessIssuePolicies(): Promise<CrossAppAccessIssuePolicy[]> {
  return (await request<CrossAppAccessIssuePolicyListResponse>(crossAppAccessIssuePoliciesPath))
    .policies
}

export async function createCrossAppAccessIssuePolicy(
  csrfToken: string,
  input: CrossAppAccessIssuePolicyRequest,
): Promise<CrossAppAccessIssuePolicy> {
  return request(crossAppAccessIssuePoliciesPath, adminRequest(csrfToken, 'POST', input))
}

export async function deleteCrossAppAccessIssuePolicy(
  csrfToken: string,
  policyID: string,
): Promise<void> {
  await request(
    `${crossAppAccessIssuePoliciesPath}/${encodeURIComponent(policyID)}`,
    adminRequest(csrfToken, 'DELETE'),
  )
}

export async function listCrossAppAccessRedeemPolicies(): Promise<CrossAppAccessRedeemPolicy[]> {
  return (await request<CrossAppAccessRedeemPolicyListResponse>(crossAppAccessRedeemPoliciesPath))
    .policies
}

export async function createCrossAppAccessRedeemPolicy(
  csrfToken: string,
  input: CrossAppAccessRedeemPolicyRequest,
): Promise<CrossAppAccessRedeemPolicy> {
  return request(crossAppAccessRedeemPoliciesPath, adminRequest(csrfToken, 'POST', input))
}

export async function deleteCrossAppAccessRedeemPolicy(
  csrfToken: string,
  policyID: string,
): Promise<void> {
  await request(
    `${crossAppAccessRedeemPoliciesPath}/${encodeURIComponent(policyID)}`,
    adminRequest(csrfToken, 'DELETE'),
  )
}

const mcpAssignmentsPath = '/api/admin/v1/mcp-assignments'

// 接続先の画面はキーセットページを追い、この件数に達した場合は一覧の続きがあり得ることを示す。
export const RELATION_TUPLE_LIST_LIMIT = 1000
const RELATION_TUPLE_PAGE_LIMIT = 200

export async function listRelationTuples(
  filters: RelationTupleFilters,
): Promise<ListMcpAssignmentsHttpResponse> {
  const query = new URLSearchParams({ limit: String(RELATION_TUPLE_PAGE_LIMIT) })
  for (const [key, value] of Object.entries(filters)) {
    if (value) query.set(key, value)
  }
  const tuples: McpAssignment[] = []
  let consistency = ''
  let cursor: string | undefined
  do {
    const params = new URLSearchParams(query)
    if (cursor) params.set('cursor', cursor)
    const page = await requestCursorPage<{ tuples: McpAssignment[]; consistency: string }>(
      `${mcpAssignmentsPath}?${params}`,
    )
    tuples.push(...page.body.tuples)
    consistency ||= page.body.consistency
    cursor = page.nextCursor ?? undefined
  } while (cursor && tuples.length < RELATION_TUPLE_LIST_LIMIT)
  return { tuples, consistency }
}

export async function writeRelationTuples(
  csrfToken: string,
  input: McpAssignmentWriteRequest,
): Promise<WriteMcpAssignmentsHttpResponse> {
  return request(mcpAssignmentsPath, adminRequest(csrfToken, 'POST', input))
}

export async function checkAccess(
  csrfToken: string,
  input: McpAssignmentCheckRequest,
): Promise<McpAssignmentCheckResult> {
  return (
    await request<CheckMcpAssignmentHttpResponse>(
      `${mcpAssignmentsPath}/check`,
      adminRequest(csrfToken, 'POST', input),
    )
  ).result
}

const DIRECTORY_CONNECTORS = '/api/admin/v1/directory-connectors'

function directoryConnectorPath(connectorID: string): string {
  return `${DIRECTORY_CONNECTORS}/${encodeURIComponent(connectorID)}`
}

export async function listDirectoryConnectors(): Promise<DirectoryConnector[]> {
  const response = await request<ListDirectoryConnectorsHttpResponse>(DIRECTORY_CONNECTORS)
  return response.connectors ?? []
}

export function getDirectoryConnector(connectorID: string): Promise<DirectoryConnector> {
  return request<DirectoryConnector>(directoryConnectorPath(connectorID))
}

export function createDirectoryConnector(
  csrfToken: string,
  displayName: string,
  scimSource?: { scim_source_token_id: string; scim_upn_attribute?: string },
): Promise<DirectoryConnectorEnrollmentGrant> {
  return request(
    DIRECTORY_CONNECTORS,
    adminRequest(csrfToken, 'POST', { display_name: displayName, ...scimSource }),
  )
}

export function linkScimDirectoryUser(
  csrfToken: string,
  connectorID: string,
  userID: string,
  externalID: string,
): Promise<void> {
  return request(
    `${directoryConnectorPath(connectorID)}/delegated-authentication/users/${encodeURIComponent(userID)}`,
    adminRequest(csrfToken, 'PUT', { external_id: externalID }),
  )
}

export function unlinkScimDirectoryUser(
  csrfToken: string,
  connectorID: string,
  userID: string,
): Promise<void> {
  return request(
    `${directoryConnectorPath(connectorID)}/delegated-authentication/users/${encodeURIComponent(userID)}`,
    adminRequest(csrfToken, 'DELETE'),
  )
}

export function reissueDirectoryConnectorEnrollment(
  csrfToken: string,
  connectorID: string,
): Promise<DirectoryConnectorEnrollmentGrant> {
  return request(
    `${directoryConnectorPath(connectorID)}/enrollment-tokens`,
    adminRequest(csrfToken, 'POST'),
  )
}

export function disableDirectoryConnector(
  csrfToken: string,
  connectorID: string,
): Promise<DirectoryConnector> {
  return request(`${directoryConnectorPath(connectorID)}/disable`, adminRequest(csrfToken, 'POST'))
}

export function configureDirectoryDelegation(
  csrfToken: string,
  connectorID: string,
  enabled: boolean,
): Promise<DirectoryConnector> {
  return request(
    `${directoryConnectorPath(connectorID)}/delegated-authentication`,
    adminRequest(csrfToken, 'PUT', { enabled }),
  )
}

export function testDirectoryDelegation(
  csrfToken: string,
  connectorID: string,
  userID: string,
  password: string,
): Promise<DirectoryPasswordResponse> {
  return request(
    `${directoryConnectorPath(connectorID)}/delegated-authentication/test`,
    adminRequest(csrfToken, 'POST', { user_id: userID, password }),
  )
}

export async function listDirectoryIngestionRuns(
  connectorID: string,
): Promise<IngestionRunSummary[]> {
  const response = await request<ListDirectoryIngestionRunsHttpResponse>(
    `${directoryConnectorPath(connectorID)}/ingestion-runs`,
  )
  return response.runs ?? []
}

export function getDirectoryIngestionRun(
  connectorID: string,
  runID: string,
): Promise<IngestionRunDetail> {
  return request<IngestionRunDetail>(
    `${directoryConnectorPath(connectorID)}/ingestion-runs/${encodeURIComponent(runID)}`,
  )
}

export async function getAgentGuardrailPolicy(agentID: string): Promise<AgentGuardrailPolicySet> {
  return request(`/api/admin/v1/agents/${encodeURIComponent(agentID)}/guardrail-policy`)
}

export async function getAdminOAuth2Client(clientID: string): Promise<AdminOAuth2ClientResponse> {
  return request<AdminOAuth2ClientResponse>(`/api/admin/v1/clients/${encodeURIComponent(clientID)}`)
}

// allPages はカーソルを最後まで辿る。選択肢を一覧から選ばせる欄では、先頭のページだけを示すと
// 登録済みの対象を選べなくなる。
// 総件数は使わない。クライアントの一覧のように Pagination-* を返さない契約もあるので、カーソルだけを読む。
async function allPages<T, Item>(path: string, items: (body: T) => Item[] | null) {
  const all: Item[] = []
  let cursor: string | undefined
  do {
    const page = await requestCursorPage<T>(
      `${path}${pageQueryString({ cursor, limit: PICKER_LIST_LIMIT })}`,
    )
    all.push(...(items(page.body) ?? []))
    cursor = page.nextCursor ?? undefined
  } while (cursor)
  return all
}

export async function listAllAdminOAuth2Clients(): Promise<AdminOAuth2ClientResponse[]> {
  return allPages<{ clients: AdminOAuth2ClientResponse[] }, AdminOAuth2ClientResponse>(
    '/api/admin/v1/clients',
    (body) => body.clients,
  )
}

export async function listAllAdminApplications(): Promise<AdminApplicationResponse[]> {
  return allPages<{ applications: AdminApplicationResponse[] }, AdminApplicationResponse>(
    '/api/admin/v1/applications',
    (body) => body.applications,
  )
}

export async function getAgentAccessSummary(agentID: string): Promise<AgentAccessSummary> {
  return request<AgentAccessSummary>(
    `/api/admin/v1/agents/${encodeURIComponent(agentID)}/access-summary`,
  )
}

// listEntraFederationDomains は、Microsoft Entra ID のアプリの Entra のテナント ID と、連携したドメインを返す。
export async function listEntraFederationDomains(
  applicationID: string,
): Promise<ListEntraFederationDomainsHttpResponse> {
  const body = await request<ListEntraFederationDomainsHttpResponse>(
    entraDomainsPath(applicationID),
  )
  return { entra_tenant_id: body.entra_tenant_id, domains: body.domains ?? [] }
}

function entraDomainsPath(applicationID: string): string {
  return `/api/admin/v1/wsfed/entra-federations/${encodeURIComponent(applicationID)}/domains`
}

function entraDomainPath(applicationID: string, domain: string, suffix = ''): string {
  return `${entraDomainsPath(applicationID)}/${encodeURIComponent(domain)}${suffix}`
}

export async function getEntraFederationDomain(
  applicationID: string,
  domain: string,
): Promise<EntraFederationDomainHttpResponse> {
  return request(entraDomainPath(applicationID, domain))
}

export async function registerMicrosoft365Application(
  csrfToken: string,
  entraTenantID: string,
): Promise<Microsoft365ApplicationResponse> {
  return request(
    '/api/admin/v1/applications/microsoft-365',
    adminRequest(csrfToken, 'POST', { entra_tenant_id: entraTenantID }),
  )
}

// removeEntraFederationDomain は一つのドメインを解除する。サーバーが Microsoft のレルム探索で、Entra が
// もうそのドメインを IdMagic へ送らないことを確かめてから外す。最後のドメインを外してもアプリと連携は残る。
export async function removeEntraFederationDomain(
  csrfToken: string,
  applicationID: string,
  domain: string,
): Promise<RemoveEntraFederationDomainResponse> {
  return request(entraDomainPath(applicationID, domain), adminRequest(csrfToken, 'DELETE'))
}

// recordEntraFederationObservation は、読み戻しの手順が書き出した観測文書をそのまま送る。
export async function recordEntraFederationObservation(
  csrfToken: string,
  applicationID: string,
  domain: string,
  observation: unknown,
): Promise<RecordEntraFederationObservationHttpResponse> {
  return request(
    entraDomainPath(applicationID, domain, '/observations'),
    adminRequest(csrfToken, 'POST', observation),
  )
}

export async function getUserRisk(userID: string): Promise<UserRisk> {
  return request(`/api/admin/v1/users/${encodeURIComponent(userID)}/risk`)
}

export async function clearUserRisk(csrfToken: string, userID: string): Promise<UserRisk> {
  return request(
    `/api/admin/v1/users/${encodeURIComponent(userID)}/risk/clear`,
    adminRequest(csrfToken, 'POST'),
  )
}

// getUserProvisioning は、ユーザーの停止が連携先ごとにどこまで反映されたかを読む (REQ-PROVISIONING-023)。
export async function getUserProvisioning(userID: string): Promise<UserProvisioning> {
  return request(`/api/admin/v1/users/${encodeURIComponent(userID)}/provisioning`)
}
