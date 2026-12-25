import type {
  RoleDefinition,
  AdminOAuth2Client,
  AgentAccessSummary,
  AdminAgent,
  AgentGuardrailLimits,
  AgentGuardrailPolicy,
  AgentGuardrailPolicySet,
  AgentInventory,
  AgentInventoryFinding,
  AgentObservation,
  AgentObservationDecision,
  AdminApplication,
  AdminApplicationDetail,
  AdminAuditEvent,
  SamlServiceProviderSummary,
  ApplicationCategory,
  AdminAgentDelegation,
  AdminConsent,
  AdminGroup,
  AdminGroupAgentMember,
  AdminGroupMember,
  AdminKey,
  AdminSessionRecord,
  AdminSettings,
  AdminIntegrationEndpointCatalog,
  AdminSamlIDPProfile,
  ApiToken,
  ApiTokenScope,
  TenantKeyHealth,
  TenantDataKeyHealth,
  AdminTenant,
  TenantQuota,
  AdminUser,
  AdminUserGroups,
  ApplicationAssignment,
  ApplicationStatus,
  AgentSignInPolicyView,
  AppSignInPolicyView,
  TenantDefaultSignInPolicyView,
  SignInRule,
  SamlIDPProfileMode,
  CrossAppAccessIssuePolicy,
  CrossAppAccessRedeemPolicy,
  McpResourceServer,
  McpGateway,
  McpGatewayUpstream,
  McpGatewayAggregation,
  McpToolDiscoveryResult,
  TenantUserAttributeSchema,
  GroupAttributeDef,
  TenantGroupAttributeSchema,
  AttributeValue,
  NotificationTemplateDetail,
  NotificationTemplateInput,
  NotificationTemplateList,
  NotificationTemplatePreview,
  NotificationTemplateTestResult,
  UserAttributeDef,
  EntraDomainFederation,
  EntraFederationProfile,
  EntraFederationVerification,
  DataExportJob,
  UserImportJob,
  UserImportJobSummary,
  GroupImportJob,
  GroupImportJobSummary,
  GroupMembershipImportJob,
  GroupMembershipImportJobSummary,
  WsFedClaimMappingRule,
  WsFedRelyingParty,
  WsFedTokenType,
  AdminLifecycleWorkflow,
  WorkflowAction,
  WorkflowTrigger,
  WorkflowRun,
  AttributeMappingRule,
  DeprovisionPolicy,
  GroupPushConfig,
  MatchingRule,
  ProvisioningAuthMethod,
  ProvisioningConnection,
  ProvisioningConnectionStatus,
  ProvisioningTask,
  ProvisioningTaskStatus,
  ProvisioningFeatureFlags,
  ProvisioningScope,
  ProvisioningSourceType,
  ProvisioningTestConnectionResult,
  ClientSecretCredentialMetadata,
  DirectoryConnector,
  DirectoryPasswordResult,
  DirectoryConnectorEnrollmentGrant,
  IngestionRunDetail,
  IngestionRunSummary,
  WorkloadTrustBundle,
  WorkloadTrustBundleProfile,
  WorkloadTrustBundleRefreshResult,
  AgentWorkloadBinding,
  UpstreamOAuthConnector,
  UpstreamOAuthConnectorCreateInput,
  UpstreamOAuthConnectorStatus,
  UpstreamOAuthDiscoveredConnectorInput,
  UpstreamOAuthDiscovery,
  CheckAccessInput,
  FgaCheckResult,
  RelationTuple,
  RelationTupleFilters,
  RelationTupleWriteInput,
  RelationTupleWriteResult,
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

type AdminUserListResponse = { users: AdminUser[]; total_users: number }
type AdminConsentListResponse = { consents: AdminConsent[] }
type AdminAuditEventListResponse = { events: AdminAuditEvent[] }
type AdminKeyListResponse = { keys: AdminKey[] }
type TenantKeyHealthListResponse = { tenants: TenantKeyHealth[] }
type TenantDataKeyHealthListResponse = { tenants: TenantDataKeyHealth[] }
export type AdminRotateKeyResponse = { next: AdminKey; previous?: AdminKey }
type AdminTenantListResponse = { tenants: AdminTenant[] }

export type CreateAdminUserInput = {
  preferred_username: string
  password: string
  name?: string
  email?: string
  email_verified: boolean
  roles: string[]
}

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
  users: AdminUser[]
  totalUsers: number
}

export async function listAdminUsers({ all = false } = {}): Promise<AdminUser[]> {
  if (!all)
    return (await request<AdminUserListResponse>(`/api/admin/v1/users?limit=${PICKER_LIST_LIMIT}`))
      .users
  const users: AdminUser[] = []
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
  const body = await request<{ groups: AdminGroup[] }>(
    `/api/admin/v1/groups${pageQueryString({ query, limit })}`,
  )
  return body.groups
    .filter((group) => !manualOnly || group.membership_type !== 'dynamic')
    .filter((group) => !localOnly || !group.upstream_managed)
    .map((group) => ({ value: group.id, label: group.name }))
}

// searchAdminGroups は、選択部品の候補の Group を語でテナント全体から検索し、種別を含めて返す。
export async function searchAdminGroups(query: string, limit: number): Promise<AdminGroup[]> {
  return (
    await request<{ groups: AdminGroup[] }>(
      `/api/admin/v1/groups${pageQueryString({ query, limit })}`,
    )
  ).groups
}

// ロールの付与人数は、選択肢向けの先頭 200 件ではなく全ページから数える。
export async function listAdminRoleUsers(): Promise<AdminUser[]> {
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
    totalUsers: page.body.total_users,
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

export async function getAdminUser(id: string): Promise<AdminUser> {
  return request<AdminUser>(`/api/admin/v1/users/${encodeURIComponent(id)}`)
}

// listRoleDefinitions は組み込みの定義とテナントの定義を名前の昇順で返す (REQ-IDMANAGEMENT-112)。
export async function listRoleDefinitions(): Promise<RoleDefinition[]> {
  return (await request<{ roles: RoleDefinition[] }>('/api/admin/v1/roles')).roles
}

export async function createRoleDefinition(
  csrfToken: string,
  input: { name: string; description: string },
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
  input: CreateAdminUserInput,
): Promise<AdminUser> {
  return request('/api/admin/v1/users', adminRequest(csrfToken, 'POST', input))
}

export type UpdateAdminUserInput = {
  preferred_username?: string
  name?: string
  given_name?: string
  family_name?: string
  email?: string
  email_verified?: boolean
  roles?: string[]
  attributes?: AdminUser['attributes']
}

export async function updateAdminUser(
  csrfToken: string,
  id: string,
  input: UpdateAdminUserInput,
  snapshot?: object,
): Promise<AdminUser> {
  return request(
    `/api/admin/v1/users/${encodeURIComponent(id)}`,
    conditionalAdminRequest(csrfToken, 'PATCH', input, snapshot),
  )
}

export async function setAdminUserRequiredAction(
  csrfToken: string,
  id: string,
  action: string,
): Promise<AdminUser> {
  return request(
    `/api/admin/v1/users/${encodeURIComponent(id)}/required-actions`,
    adminRequest(csrfToken, 'POST', { action }),
  )
}

export async function clearAdminUserRequiredAction(
  csrfToken: string,
  id: string,
  action: string,
): Promise<AdminUser> {
  return request(
    `/api/admin/v1/users/${encodeURIComponent(id)}/required-actions/${encodeURIComponent(action)}`,
    adminRequest(csrfToken, 'DELETE'),
  )
}

export async function updateAdminTenantQuota(
  csrfToken: string,
  realm: string,
  input: TenantQuota,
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
export async function restoreAdminUser(csrfToken: string, id: string): Promise<AdminUser> {
  return request(
    `/api/admin/v1/users/${encodeURIComponent(id)}/restore`,
    adminRequest(csrfToken, 'POST'),
  )
}

// preview へ CSV を一度だけ送信し、apply は成功した preview ID だけを参照する。
export async function previewAdminUsers(
  csrfToken: string,
  file: File,
): Promise<UserImportJobSummary> {
  return request('/api/admin/v1/users/imports', {
    method: 'POST',
    headers: { 'Content-Type': file.type || 'text/csv', 'X-CSRF-Token': csrfToken },
    body: file,
  })
}

export async function applyAdminUserImport(
  csrfToken: string,
  previewJobId: string,
): Promise<UserImportJobSummary> {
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
): Promise<GroupImportJobSummary> {
  return request('/api/admin/v1/groups/imports', {
    method: 'POST',
    headers: { 'Content-Type': file.type || 'text/csv', 'X-CSRF-Token': csrfToken },
    body: file,
  })
}

export async function applyAdminGroupImport(
  csrfToken: string,
  previewJobId: string,
): Promise<GroupImportJobSummary> {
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
): Promise<GroupMembershipImportJobSummary> {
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
): Promise<GroupMembershipImportJobSummary> {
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

// 管理者向け CSV データエクスポート (per-type)。各リソース種別ごとに同じ形の
// start / list / get / file を持つため、base path でパラメタ化した ExportCollection にする。
export type StartExportInput = { columns: string[]; filter?: Record<string, string> }
type DataExportListResponse = { exports: DataExportJob[] }

export type ExportCollection = {
  start: (csrfToken: string, input: StartExportInput) => Promise<DataExportJob>
  list: () => Promise<DataExportJob[]>
  get: (exportId: string) => Promise<DataExportJob>
  cancel: (csrfToken: string, exportId: string) => Promise<DataExportJob>
  // fileURL は <a href> / window ダウンロード用の tenant 絶対パス。
  fileURL: (exportId: string) => string
}

function exportCollection(basePath: string): ExportCollection {
  return {
    start: (csrfToken, input) => request(basePath, adminRequest(csrfToken, 'POST', input)),
    list: async () => (await request<DataExportListResponse>(basePath)).exports,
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

export type LifecycleWorkflowInput = {
  expected_revision?: number
  name: string
  description?: string
  trigger: WorkflowTrigger
  actions: WorkflowAction[]
}
export async function listLifecycleWorkflows(): Promise<AdminLifecycleWorkflow[]> {
  return (
    await request<{ workflows: AdminLifecycleWorkflow[] }>('/api/admin/v1/lifecycle-workflows')
  ).workflows
}
export async function getLifecycleWorkflow(id: string): Promise<AdminLifecycleWorkflow> {
  return request(`/api/admin/v1/lifecycle-workflows/${encodeURIComponent(id)}`)
}
export async function createLifecycleWorkflow(
  csrfToken: string,
  input: LifecycleWorkflowInput,
): Promise<AdminLifecycleWorkflow> {
  return request('/api/admin/v1/lifecycle-workflows', adminRequest(csrfToken, 'POST', input))
}
export async function updateLifecycleWorkflow(
  csrfToken: string,
  id: string,
  input: LifecycleWorkflowInput,
): Promise<AdminLifecycleWorkflow> {
  return request(
    `/api/admin/v1/lifecycle-workflows/${encodeURIComponent(id)}`,
    adminRequest(csrfToken, 'PUT', input),
  )
}
export async function setLifecycleWorkflowState(
  csrfToken: string,
  id: string,
  state: 'enable' | 'disable',
  expected_revision: number,
): Promise<AdminLifecycleWorkflow> {
  return request(
    `/api/admin/v1/lifecycle-workflows/${encodeURIComponent(id)}/${state}`,
    adminRequest(csrfToken, 'POST', { expected_revision }),
  )
}
export async function deleteLifecycleWorkflow(
  csrfToken: string,
  id: string,
  expected_revision: number,
): Promise<void> {
  await request(
    `/api/admin/v1/lifecycle-workflows/${encodeURIComponent(id)}`,
    adminRequest(csrfToken, 'DELETE', { expected_revision }),
  )
}
export async function dryRunLifecycleWorkflow(
  csrfToken: string,
  id: string,
  targetUserID: string,
): Promise<{ steps: { action_kind: string; would_change: string; reason?: string }[] }> {
  return request(
    `/api/admin/v1/lifecycle-workflows/${encodeURIComponent(id)}/dry-run`,
    adminRequest(csrfToken, 'POST', { target_user_id: targetUserID }),
  )
}
export async function listLifecycleWorkflowRuns(id: string): Promise<WorkflowRun[]> {
  return (
    await request<{ runs: WorkflowRun[] }>(
      `/api/admin/v1/lifecycle-workflows/${encodeURIComponent(id)}/runs`,
    )
  ).runs
}
export async function retryLifecycleWorkflowRun(
  csrfToken: string,
  id: string,
): Promise<WorkflowRun> {
  return request(
    `/api/admin/v1/lifecycle-workflow-runs/${encodeURIComponent(id)}/retry`,
    adminRequest(csrfToken, 'POST'),
  )
}

// MCP resource server (RFC 9728 / RFC 8707) の管理 API クライアント。
export type McpResourceServerInput = {
  dpop_bound_access_tokens_required?: boolean
  access_token_ttl_seconds?: number
  scope_hints?: McpResourceServer['scope_hints']
  resource?: string
  name: string
  scopes: string[]
  state?: McpResourceServer['state']
  // relay は接続先と同時に登録する中継で、作成の要求だけが受け付ける (REQ-OAUTH2-140)。
  relay?: Omit<McpGatewayUpstream, 'resource_server_id' | 'downstream'> & {
    // connector は中継と同時に登録する外部サービスで、connector_id とは排他である。
    connector?: UpstreamOAuthConnectorCreateInput
    // discovered_connector は検出した認可サーバーへの登録で、ほかの二つとは排他である。
    discovered_connector?: UpstreamOAuthDiscoveredConnectorInput
  }
}

export type McpGatewayInput = {
  name?: string
  hosting?: McpGateway['hosting']
  client_id?: string
  upstreams?: McpGatewayUpstream[]
  aggregations?: McpGatewayAggregation[]
}

export async function listMcpGateways(): Promise<McpGateway[]> {
  return (await request<{ gateways: McpGateway[] }>('/api/admin/v1/mcp-gateways')).gateways
}

export async function createMcpGateway(
  csrfToken: string,
  input: McpGatewayInput,
): Promise<McpGateway> {
  return request('/api/admin/v1/mcp-gateways', adminRequest(csrfToken, 'POST', input))
}

export async function updateMcpGateway(
  csrfToken: string,
  id: string,
  input: McpGatewayInput,
): Promise<McpGateway> {
  return request(
    `/api/admin/v1/mcp-gateways/${encodeURIComponent(id)}`,
    adminRequest(csrfToken, 'PATCH', input),
  )
}

export async function deleteMcpGateway(csrfToken: string, id: string): Promise<void> {
  await request(
    `/api/admin/v1/mcp-gateways/${encodeURIComponent(id)}`,
    adminRequest(csrfToken, 'DELETE'),
  )
}

export async function listMcpResourceServers(): Promise<McpResourceServer[]> {
  return (
    await request<{ resource_servers: McpResourceServer[] }>('/api/admin/v1/mcp-resource-servers')
  ).resource_servers
}

// 接続先の画面で使う規則と Gateway へのリンクを、別の登録から解決する。
export function withMcpGateway(
  server: McpResourceServer,
  gateways: McpGateway[],
): McpResourceServer {
  for (const gateway of gateways) {
    const upstream = gateway.upstreams.find((item) => item.resource_server_id === server.id)
    const aggregation = gateway.aggregations.find((item) => item.resource_server_id === server.id)
    if (upstream || aggregation) {
      return {
        ...server,
        gateway_id: gateway.id,
        gateway_hosting: gateway.hosting,
        gateway_path: upstream?.path ?? aggregation?.path,
        ...(aggregation ? { gateway_aggregation: true } : {}),
        ...(upstream?.upstream_url && upstream.authentication
          ? {
              hosting: {
                upstream_url: upstream.upstream_url,
                authentication: upstream.authentication,
                connector_id: upstream.connector_id,
                allowed_origins: upstream.allowed_origins,
                gateway_rules: upstream.gateway_rules,
              },
            }
          : {}),
      }
    }
  }
  return server
}

export async function listMcpResourceServersWithGateways(): Promise<McpResourceServer[]> {
  const [servers, gateways] = await Promise.all([listMcpResourceServers(), listMcpGateways()])
  return servers.map((server) => withMcpGateway(server, gateways))
}

export async function createMcpResourceServer(
  csrfToken: string,
  input: McpResourceServerInput,
): Promise<McpResourceServer> {
  return request('/api/admin/v1/mcp-resource-servers', adminRequest(csrfToken, 'POST', input))
}

export async function getMcpResourceServer(resourceServerID: string): Promise<McpResourceServer> {
  return request(`/api/admin/v1/mcp-resource-servers/${encodeURIComponent(resourceServerID)}`)
}

export async function discoverMcpTools(
  csrfToken: string,
  gatewayID: string,
  path: string,
): Promise<McpToolDiscoveryResult> {
  return request(
    `/api/admin/v1/mcp-gateways/${encodeURIComponent(gatewayID)}/upstreams/${encodeURIComponent(path)}/tool-discovery`,
    adminRequest(csrfToken, 'POST'),
  )
}

export async function updateMcpResourceServer(
  csrfToken: string,
  resourceServerID: string,
  // 省いた項目は保存済みの値を保つ。
  input: Partial<Omit<McpResourceServerInput, 'resource' | 'relay'>>,
): Promise<McpResourceServer> {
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

// WorkloadIdentity (REQ-WORKLOADIDENTITY-008 / -009) の管理 API クライアント。
// 信頼バンドルはテナント配下の平坦な集合、バインディングは信頼バンドル配下の子で、
// 状態変更と削除だけは binding_id をトップレベルに取る (仕様のルート定義どおり)。
export type WorkloadTrustBundleRegisterInput = {
  name: string
  profile: WorkloadTrustBundleProfile
  trust_domain: string
  issuer?: string
  jwks_uri?: string
  jwks?: Record<string, unknown>
  accepted_audiences: string[]
  max_subject_token_ttl_seconds?: number
}

// profile、issuer、trust_domain は不変のため更新入力に持たせない (登録し直しでのみ変えられる)。
export type WorkloadTrustBundleUpdateInput = {
  name?: string
  jwks_uri?: string
  jwks?: Record<string, unknown>
  accepted_audiences?: string[]
  max_subject_token_ttl_seconds?: number
}

export type AgentWorkloadBindingCreateInput = {
  subject_pattern: string
  agent_id: string
}

export type AgentWorkloadBindingPreview = {
  matches: AgentWorkloadBinding[]
  possible_overlaps: AgentWorkloadBinding[]
  candidate_matches?: boolean
}

export async function discoverWorkloadIssuerMetadata(
  csrfToken: string,
  issuer: string,
): Promise<{ issuer: string; jwks_uri: string }> {
  return request(
    '/api/admin/v1/workload-identity/issuer-metadata',
    adminRequest(csrfToken, 'POST', { issuer }),
  )
}

export async function previewAgentWorkloadBindings(
  csrfToken: string,
  trustBundleID: string,
  input: { subject?: string; subject_pattern?: string; exclude_binding_id?: string },
): Promise<AgentWorkloadBindingPreview> {
  return request(
    trustBundlePath(trustBundleID, '/bindings/preview'),
    adminRequest(csrfToken, 'POST', input),
  )
}

export async function updateAgentWorkloadBinding(
  csrfToken: string,
  bindingID: string,
  input: Partial<AgentWorkloadBindingCreateInput>,
): Promise<AgentWorkloadBinding> {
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

export async function listWorkloadTrustBundles(): Promise<WorkloadTrustBundle[]> {
  const response = await request<{ trust_bundles: WorkloadTrustBundle[] | null }>(
    WORKLOAD_TRUST_BUNDLES,
  )
  return response.trust_bundles ?? []
}

export async function getWorkloadTrustBundle(trustBundleID: string): Promise<WorkloadTrustBundle> {
  return request<WorkloadTrustBundle>(trustBundlePath(trustBundleID))
}

export async function registerWorkloadTrustBundle(
  csrfToken: string,
  input: WorkloadTrustBundleRegisterInput,
): Promise<WorkloadTrustBundle> {
  return request(WORKLOAD_TRUST_BUNDLES, adminRequest(csrfToken, 'POST', input))
}

export async function updateWorkloadTrustBundle(
  csrfToken: string,
  trustBundleID: string,
  input: WorkloadTrustBundleUpdateInput,
): Promise<WorkloadTrustBundle> {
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
): Promise<WorkloadTrustBundleRefreshResult> {
  return request(trustBundlePath(trustBundleID, '/refresh'), adminRequest(csrfToken, 'POST'))
}

export async function listAgentWorkloadBindings(
  trustBundleID: string,
): Promise<AgentWorkloadBinding[]> {
  const response = await request<{ bindings: AgentWorkloadBinding[] | null }>(
    trustBundlePath(trustBundleID, '/bindings'),
  )
  return response.bindings ?? []
}

export async function createAgentWorkloadBinding(
  csrfToken: string,
  trustBundleID: string,
  input: AgentWorkloadBindingCreateInput,
): Promise<AgentWorkloadBinding> {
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

type WsFedRelyingPartyListResponse = { relying_parties: WsFedRelyingParty[] | null }

export async function listWsFedRelyingParties(): Promise<WsFedRelyingParty[]> {
  const response = await request<WsFedRelyingPartyListResponse>(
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

export type ConfigureEntraFederationInput = {
  domain: string
  issuer_uri?: string
  source_anchor_attribute: string
  reply_url?: string
}

export type ConfigureEntraFederationResponse = {
  profile: EntraFederationProfile
  relying_party: WsFedRelyingParty
  powershell: Record<string, string>
  commands: { create: string; update: string }
  known_limitations: { code: 'hybrid_join_not_supported' }[]
  unfederated_source_users?: { user_count: number; sample_usernames: string[] }
}

// configureEntraFederation は、Microsoft Entra ID のアプリの連携にドメインを追加するか置き換える。
export async function configureEntraFederation(
  csrfToken: string,
  applicationID: string,
  input: ConfigureEntraFederationInput,
): Promise<ConfigureEntraFederationResponse> {
  return request(entraDomainsPath(applicationID), adminRequest(csrfToken, 'POST', input))
}

// Consents 一覧画面はまだ「さらに読み込む」UI に移行しておらず (T007 follow-up)、当面は
// PICKER_LIST_LIMIT で切り詰めた1ページのみを表示する。
export async function listAdminConsents(): Promise<AdminConsent[]> {
  return (
    await request<AdminConsentListResponse>(`/api/admin/v1/consents?limit=${PICKER_LIST_LIMIT}`)
  ).consents
}

export async function listAdminAgentDelegations(): Promise<AdminAgentDelegation[]> {
  return (
    await request<{ delegations: AdminAgentDelegation[] }>(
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
  events: AdminAuditEvent[]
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

// event.type / outcome / actor.type / delegation.mode を選択式にするための選択肢一覧。
// UI 側でハードコードせず、Go 側の単一の正 (auditEventCategoryTypes /
// eventOutcome / DelegationMode) から機械的に取得する。
export type AdminAuditEventSearchOptions = {
  event_types: string[]
  outcomes: string[]
  actor_types?: string[]
  delegation_modes?: string[]
}

export async function listAdminAuditEventSearchOptions(): Promise<AdminAuditEventSearchOptions> {
  return request<AdminAuditEventSearchOptions>('/api/admin/v1/audit-events/search-options')
}

// 非同期ジョブの管理 API。参照と取り消しだけで、投入も再試行も持たない。
export type AdminJobStatus = 'queued' | 'running' | 'succeeded' | 'failed' | 'canceled'
export type AdminJobLane = 'latency_sensitive' | 'default' | 'bulk'

// params / result / dedup_key はサーバー側が返さない。投入した文脈が意味を決める
// 不透明な値であり、個人情報が混ざっていないことを保証できないためである。
export type AdminJob = {
  id: string
  tenant_id: string
  kind: string
  lane: AdminJobLane
  status: AdminJobStatus
  attempts: number
  max_attempts: number
  error?: string
  progress?: { percent?: number; message?: string; updated_at: string }
  lease_owner?: string
  lease_expires_at?: string
  run_at: string
  created_at: string
  updated_at: string
}

export type AdminJobQuery = {
  status?: AdminJobStatus[]
  kind?: string[]
  lane?: AdminJobLane
  limit?: number
  cursor?: string
}

export type AdminJobPage = {
  jobs: AdminJob[]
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
  const page = await requestCursorPage<{ jobs: AdminJob[] }>(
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

export async function getAdminJob(jobID: string): Promise<AdminJob> {
  return request<AdminJob>(`/api/admin/v1/jobs/${encodeURIComponent(jobID)}`)
}

export async function cancelAdminJob(csrfToken: string, jobID: string): Promise<AdminJob> {
  return request<AdminJob>(
    `/api/admin/v1/jobs/${encodeURIComponent(jobID)}/cancel`,
    adminRequest(csrfToken, 'POST'),
  )
}

export async function cancelSystemJob(csrfToken: string, jobID: string): Promise<AdminJob> {
  return request<AdminJob>(
    `/api/admin/v1/system/jobs/${encodeURIComponent(jobID)}/cancel`,
    adminRequest(csrfToken, 'POST'),
  )
}

export async function listAdminKeys(): Promise<AdminKey[]> {
  return (await request<AdminKeyListResponse>('/api/admin/v1/keys')).keys
}

export async function rotateTenantSigningKey(csrfToken: string): Promise<AdminRotateKeyResponse> {
  return request<AdminRotateKeyResponse>(
    '/api/admin/v1/keys/rotate',
    adminRequest(csrfToken, 'POST'),
  )
}

export async function disableTenantKey(csrfToken: string, kid: string): Promise<AdminKey> {
  return request<AdminKey>(
    `/api/admin/v1/keys/${encodeURIComponent(kid)}/disable`,
    adminRequest(csrfToken, 'POST'),
  )
}

// 共有 XML 鍵は、WS-* とデフォルトの SAML IdP プロファイルが使う XmlFederationSigning の default スコープである。
const XML_FEDERATION_KEY_QUERY = '?usage=xml_federation_signing&scope_id=default'

export async function listXmlFederationKeys(): Promise<AdminKey[]> {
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
): Promise<AdminKey> {
  return request<AdminKey>(
    `/api/admin/v1/keys/${encodeURIComponent(kid)}/disable${XML_FEDERATION_KEY_QUERY}`,
    adminRequest(csrfToken, 'POST'),
  )
}

export async function listSamlServiceProviders(): Promise<SamlServiceProviderSummary[]> {
  return (
    (
      await request<{ service_providers: SamlServiceProviderSummary[] | null }>(
        '/api/admin/v1/saml/service-providers',
      )
    ).service_providers ?? []
  )
}

export async function listTenantKeyHealth(): Promise<TenantKeyHealth[]> {
  return (await request<TenantKeyHealthListResponse>('/api/admin/v1/keys/health')).tenants
}

export async function listTenantDataKeyHealth(): Promise<TenantDataKeyHealth[]> {
  return (await request<TenantDataKeyHealthListResponse>('/api/admin/v1/data-keys/health')).tenants
}

export type UpdateAdminSettingsInput = {
  display_name?: string
  password_policy_override?: AdminSettings['password_policy_override']
  // 0 でシステム既定へ戻す (省略は現状維持)。
  max_delegation_depth?: number
  // 0 で信頼済みデバイスを無効へ戻す (省略は現状維持)。
  trusted_device_max_age_seconds?: number
  // 空文字列でシステム既定へ戻す (省略は現状維持)。
  default_locale?: string
}

export async function getAdminSettings(): Promise<AdminSettings> {
  return request<AdminSettings>('/api/admin/v1/settings')
}

export async function getAdminIntegrationEndpoints(): Promise<AdminIntegrationEndpointCatalog> {
  return request<AdminIntegrationEndpointCatalog>('/api/admin/v1/integration-endpoints')
}

export async function updateAdminSettings(
  csrfToken: string,
  input: UpdateAdminSettingsInput,
  snapshot?: object,
): Promise<AdminSettings> {
  return request(
    '/api/admin/v1/settings',
    conditionalAdminRequest(csrfToken, 'PATCH', input, snapshot),
  )
}

export type IdentityProviderTokenEndpointAuthMethod = 'client_secret_basic' | 'client_secret_post'

export type IdentityProviderConnection = {
  id: string
  tenant_id: string
  display_name: string
  protocol: 'oidc' | 'saml'
  status: 'active' | 'disabled'
  issuer: string
  client_id?: string
  client_secret_configured: boolean
  authorization_endpoint?: string
  token_endpoint?: string
  token_endpoint_auth_method?: IdentityProviderTokenEndpointAuthMethod
  jwks_uri?: string
  saml_sso_url?: string
  saml_entity_id?: string
  saml_signing_certificates?: string[]
  claim_mapping: {
    subject: string
    username: string
    email?: string
    email_verified?: string
    name?: string
  }
  linking_policy: 'none' | 'verified_email'
  jit_provisioning: boolean
  allowed_email_domains?: string[]
  metadata_refreshed_at?: string
  created_at: string
  updated_at: string
}

// secret_reference は書き込み専用でクライアントシークレットの実値を受け取る。
// 未入力なら既存の値を維持する。レスポンス側の型には含まれない
// (API レスポンスには実値もciphertextも含まれないため IdentityProviderConnection
// 自体に secret_reference フィールドはない)。
export type IdentityProviderConnectionInput = Omit<
  IdentityProviderConnection,
  | 'id'
  | 'tenant_id'
  | 'status'
  | 'client_secret_configured'
  | 'metadata_refreshed_at'
  | 'created_at'
  | 'updated_at'
> & { secret_reference?: string }

export type IdentityProviderConnectionTestResult = {
  success: boolean
  failures: string[]
}

export async function listIdentityProviderConnections(): Promise<IdentityProviderConnection[]> {
  const response = await request<{ connections: IdentityProviderConnection[] }>(
    '/api/admin/v1/identity-providers',
  )
  return response.connections ?? []
}

export async function createIdentityProviderConnection(
  csrfToken: string,
  input: IdentityProviderConnectionInput,
): Promise<IdentityProviderConnection> {
  return request('/api/admin/v1/identity-providers', adminRequest(csrfToken, 'POST', input))
}

export async function updateIdentityProviderConnection(
  csrfToken: string,
  providerID: string,
  input: IdentityProviderConnectionInput,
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

export type IdentityProviderMetadataPreview = {
  issuer: string
  authorization_endpoint: string
  token_endpoint: string
  jwks_uri: string
  /** Discovery から選べなかったときは省かれる。 */
  token_endpoint_auth_method?: IdentityProviderTokenEndpointAuthMethod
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
  const response = await request<{ result: IdentityProviderConnectionTestResult }>(
    `/api/admin/v1/identity-providers/${encodeURIComponent(providerID)}/test`,
    adminRequest(csrfToken, 'POST'),
  )
  return response.result
}

export async function previewIdentityProviderMapping(
  csrfToken: string,
  providerID: string,
  claims: Record<string, unknown>,
): Promise<{
  subject: string
  username: string
  email?: string
  email_verified: boolean
  name?: string
}> {
  const response = await request<{
    preview: {
      subject: string
      username: string
      email?: string
      email_verified: boolean
      name?: string
    }
  }>(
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

export async function listNotificationTemplates(): Promise<NotificationTemplateList> {
  return request<NotificationTemplateList>('/api/admin/v1/tenant/notification-templates')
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
  input: NotificationTemplateInput,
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
  input: Partial<NotificationTemplateInput>,
): Promise<NotificationTemplatePreview> {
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
): Promise<NotificationTemplateTestResult> {
  return request(
    `${notificationTemplatePath(templateKey, locale)}/test`,
    adminRequest(csrfToken, 'POST'),
  )
}

export async function getTenantUserAttributeSchema(): Promise<TenantUserAttributeSchema> {
  return request<TenantUserAttributeSchema>('/api/admin/v1/tenant/user-attribute-schema')
}

export async function updateTenantUserAttributeSchema(
  csrfToken: string,
  attributes: UserAttributeDef[],
  snapshot?: object,
): Promise<TenantUserAttributeSchema> {
  return replaceResource(
    '/api/admin/v1/tenant/user-attribute-schema',
    csrfToken,
    { attributes },
    snapshot,
  )
}

export async function getTenantGroupAttributeSchema(): Promise<TenantGroupAttributeSchema> {
  return request<TenantGroupAttributeSchema>('/api/admin/v1/tenant/group-attribute-schema')
}

export async function updateTenantGroupAttributeSchema(
  csrfToken: string,
  attributes: GroupAttributeDef[],
  snapshot?: object,
): Promise<TenantGroupAttributeSchema> {
  return replaceResource(
    '/api/admin/v1/tenant/group-attribute-schema',
    csrfToken,
    { attributes },
    snapshot,
  )
}

export async function listAdminTenants(): Promise<AdminTenant[]> {
  const tenants: AdminTenant[] = []
  let cursor: string | undefined
  do {
    const page = await requestCursorPage<AdminTenantListResponse>(
      cursor
        ? `/api/admin/v1/tenants?cursor=${encodeURIComponent(cursor)}`
        : '/api/admin/v1/tenants',
    )
    tenants.push(...page.body.tenants)
    cursor = page.nextCursor ?? undefined
  } while (cursor)
  return tenants
}

export async function getAdminTenant(realm: string): Promise<AdminTenant> {
  return request<AdminTenant>(`/api/admin/v1/tenants/${encodeURIComponent(realm)}`)
}

export type CreateAdminTenantInput = {
  realm: string
  display_name: string
}

export type UpdateAdminTenantInput = {
  display_name?: string
  password_policy_override?: AdminTenant['password_policy_override']
}

export async function createAdminTenant(
  csrfToken: string,
  input: CreateAdminTenantInput,
): Promise<AdminTenant> {
  return request('/api/admin/v1/tenants', adminRequest(csrfToken, 'POST', input))
}

export async function updateAdminTenant(
  csrfToken: string,
  tenantID: string,
  input: UpdateAdminTenantInput,
): Promise<AdminTenant> {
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
  endpointStyle: NonNullable<AdminTenant['endpoint_style']>,
): Promise<void> {
  await request(
    `/api/admin/v1/tenants/${encodeURIComponent(tenantID)}/endpoint-style`,
    adminRequest(csrfToken, 'PUT', { endpoint_style: endpointStyle }),
  )
}

export async function listAdminGroups({ all = false } = {}): Promise<AdminGroup[]> {
  if (all) {
    const groups: AdminGroup[] = []
    let cursor: string | undefined
    do {
      const page = await listAdminGroupsPage({ limit: PICKER_LIST_LIMIT, cursor })
      groups.push(...page.groups)
      cursor = page.nextCursor ?? undefined
    } while (cursor)
    return groups
  }
  return (
    await request<{ groups: AdminGroup[] }>(`/api/admin/v1/groups?limit=${PICKER_LIST_LIMIT}`)
  ).groups
}

export type AdminGroupPage = PaginationPageMetadata & {
  groups: AdminGroup[]
}

// listAdminGroupsPage はグループ一覧画面専用の addressable cursor pagination 専用の関数である。
export async function listAdminGroupsPage(params?: {
  cursor?: string
  limit?: number
}): Promise<AdminGroupPage> {
  const page = await requestPage<{ groups: AdminGroup[] }>(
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

export async function getAdminGroup(id: string): Promise<{
  group: AdminGroup
  members: AdminGroupMember[]
  agent_members?: AdminGroupAgentMember[]
}> {
  return request(`/api/admin/v1/groups/${encodeURIComponent(id)}`)
}

export type CreateAdminGroupInput = {
  name: string
  description?: string
  email?: string
  attributes?: Record<string, AttributeValue>
  roles?: string[]
  member_type?: AdminGroup['member_type']
  membership_type?: AdminGroup['membership_type']
  dynamic_rule?: { expression: string }
}

export async function updateDynamicGroupRule(csrfToken: string, id: string, expression: string) {
  return request<NonNullable<AdminGroup['dynamic_rule']>>(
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
  return request<{ results: import('../types').DynamicGroupPreview[] }>(
    `/api/admin/v1/groups/${encodeURIComponent(id)}/dynamic-rule/preview`,
    adminRequest(csrfToken, 'POST', { expression, user_ids: userIDs }),
  )
}

export async function setDynamicGroupRuleEnabled(csrfToken: string, id: string, enabled: boolean) {
  return request<NonNullable<AdminGroup['dynamic_rule']>>(
    `/api/admin/v1/groups/${encodeURIComponent(id)}/dynamic-rule/${enabled ? 'enable' : 'disable'}`,
    adminRequest(csrfToken, 'POST'),
  )
}

export type UpdateAdminGroupInput = {
  name?: string
  description?: string
  email?: string
  attributes?: Record<string, AttributeValue>
  roles?: string[]
}

export async function createAdminGroup(
  csrfToken: string,
  input: CreateAdminGroupInput,
): Promise<AdminGroup> {
  return request('/api/admin/v1/groups', adminRequest(csrfToken, 'POST', input))
}

export async function updateAdminGroup(
  csrfToken: string,
  id: string,
  input: UpdateAdminGroupInput,
  snapshot?: object,
): Promise<AdminGroup> {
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
  input: { roles: string[]; expression: string },
): Promise<AdminGroup> {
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

export async function getAdminUserGroups(id: string): Promise<AdminUserGroups> {
  const base = `/api/admin/v1/users/${encodeURIComponent(id)}/groups`
  const groups: AdminGroup[] = []
  let summary: Omit<AdminUserGroups, 'groups'> | undefined
  let cursor: string | undefined
  do {
    const page = await requestCursorPage<AdminUserGroups>(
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

export async function listAdminAgents(): Promise<AdminAgent[]> {
  return (
    await request<{ agents: AdminAgent[] }>(`/api/admin/v1/agents?limit=${PICKER_LIST_LIMIT}`)
  ).agents
}

export type AdminAgentPage = PaginationPageMetadata & {
  agents: AdminAgent[]
}

// listAdminAgentsPage はエージェント一覧画面専用の addressable cursor pagination 専用の関数である。
export async function listAdminAgentsPage(params?: {
  cursor?: string
  limit?: number
}): Promise<AdminAgentPage> {
  const page = await requestPage<{ agents: AdminAgent[] }>(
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

export async function getAdminAgent(id: string): Promise<AdminAgent> {
  return request<AdminAgent>(`/api/admin/v1/agents/${encodeURIComponent(id)}`)
}

// getAgentInventory は所有者不在、休眠、未束縛の所見を付けた Agent の棚卸しを返す
// (REQ-IDMANAGEMENT-094)。finding を省くと全件、dormantDays を省くとサーバーの既定 (90 日) を使う。
export async function getAgentInventory(params?: {
  finding?: AgentInventoryFinding
  dormantDays?: number
}): Promise<AgentInventory> {
  const search = new URLSearchParams()
  if (params?.finding) search.set('finding', params.finding)
  if (params?.dormantDays !== undefined) search.set('dormant_days', String(params.dormantDays))
  const query = search.toString()
  return request<AgentInventory>(`/api/admin/v1/agent-inventory${query ? `?${query}` : ''}`)
}

// listAgentObservations は未確認の観測を候補とともに返す (REQ-IDMANAGEMENT-098)。
export async function listAgentObservations(params?: {
  decision?: AgentObservationDecision
}): Promise<AgentObservation[]> {
  const search = new URLSearchParams({ limit: '100' })
  if (params?.decision) search.set('decision', params.decision)
  const body = await request<{ observations: AgentObservation[] }>(
    `/api/admin/v1/agent-observations?${search.toString()}`,
  )
  return body.observations
}

export async function confirmAgentObservation(
  csrfToken: string,
  id: string,
  agentID: string,
): Promise<AgentObservation> {
  return request<AgentObservation>(
    `/api/admin/v1/agent-observations/${encodeURIComponent(id)}/confirm`,
    adminRequest(csrfToken, 'POST', { agent_id: agentID }),
  )
}

export async function excludeAgentObservation(
  csrfToken: string,
  id: string,
): Promise<AgentObservation> {
  return request<AgentObservation>(
    `/api/admin/v1/agent-observations/${encodeURIComponent(id)}/exclude`,
    adminRequest(csrfToken, 'POST'),
  )
}

export async function reopenAgentObservation(
  csrfToken: string,
  id: string,
): Promise<AgentObservation> {
  return request<AgentObservation>(
    `/api/admin/v1/agent-observations/${encodeURIComponent(id)}/reopen`,
    adminRequest(csrfToken, 'POST'),
  )
}

export type RegisterAdminAgentInput = {
  name: string
  description?: string
  kind?: AdminAgent['kind']
  // 所有者は一方だけを送る。登録で両方を省くと、操作した管理者が所有者になる (REQ-IDMANAGEMENT-073)。
  owner_user_id?: string
  owner_group_id?: string
}

export type UpdateAdminAgentInput = {
  name?: string
  description?: string
  kind?: AdminAgent['kind']
  // 所有者は一方だけを送る。登録で両方を省くと、操作した管理者が所有者になる (REQ-IDMANAGEMENT-073)。
  owner_user_id?: string
  owner_group_id?: string
}

export async function registerAdminAgent(
  csrfToken: string,
  input: RegisterAdminAgentInput,
): Promise<AdminAgent> {
  return request('/api/admin/v1/agents', adminRequest(csrfToken, 'POST', input))
}

export async function updateAdminAgent(
  csrfToken: string,
  id: string,
  input: UpdateAdminAgentInput,
): Promise<AdminAgent> {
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
  const result = await request<{ client: { client_id: string } }>(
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
  const result = await request<{ client: { client_id: string } }>(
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

// Application カタログ。種別を選びプロトコル設定もまとめて入力する一括作成 API。
// backend が OAuth2 client / WS-Fed RP を作成し、Application と binding を一括で作る。
export type CreateAdminApplicationInput = {
  name: string
  type: 'oidc' | 'wsfed' | 'saml' | 'weblink' | 'service'
  launch_url?: string
  // OIDC
  redirect_uris?: string[]
  client_id_metadata_document?: string
  // OIDC / service の生成 client 設定。認証方式は作成時に確定し以後不変。
  scope?: string
  client_type?: 'public' | 'confidential'
  token_endpoint_auth_method?: string
  jwks_uri?: string
  tls_client_auth_subject_dn?: string
  // WS-Federation
  wtrealm?: string
  reply_urls?: string[]
  name_id_format?: string
  name_id_source?: string
  // SAML 2.0
  entity_id?: string
  acs_urls?: string[]
  slo_url?: string
  sign_response?: boolean
  want_authn_requests_signed?: boolean
  authn_request_signing_certificate_pem?: string
}

// OIDC を一括作成すると client_secret が一度だけ返る (再表示不可)。
export type CreateAdminApplicationResult = {
  application: AdminApplication
  client_id?: string
  client_secret?: string
}

export type UpdateAdminApplicationInput = {
  name?: string
  status?: ApplicationStatus
  launch_url?: string
}

export type UpdateApplicationOidcInput = {
  mcp_entitlement_resource_ids?: string[]
  redirect_uris?: string[]
  grant_types?: string[]
  response_types?: string[]
  scope?: string
  require_pushed_authorization_requests?: boolean
  dpop_bound_access_tokens?: boolean
  sub_source_attribute?: string
  rules?: WsFedClaimMappingRule[]
}

export type UpdateApplicationWsFedInput = {
  reply_urls?: string[]
  audience?: string
  token_type?: WsFedTokenType
  name_id_format?: string
  name_id_source?: string
  rules?: WsFedClaimMappingRule[]
  username_token_identifier?: import('../types').UsernameTokenIdentifier | null
}

export type UpdateApplicationSamlInput = {
  idp_profile_id?: string
  acs_urls?: string[]
  slo_url?: string
  audience?: string
  name_id_format?: string
  name_id_source?: string
  sign_assertion?: boolean
  sign_response?: boolean
  want_authn_requests_signed?: boolean
  authn_request_signing_certificate_pem?: string
  rules?: WsFedClaimMappingRule[]
}

export async function listSamlIDPProfiles(): Promise<AdminSamlIDPProfile[]> {
  return (await request<{ profiles: AdminSamlIDPProfile[] }>('/api/admin/v1/saml/idp-profiles'))
    .profiles
}

export async function createSamlIDPProfile(
  csrfToken: string,
  input: { name: string; mode: SamlIDPProfileMode },
): Promise<AdminSamlIDPProfile> {
  return request('/api/admin/v1/saml/idp-profiles', adminRequest(csrfToken, 'POST', input))
}

export async function updateSamlIDPProfile(
  csrfToken: string,
  profileID: string,
  input: { name: string; mode: SamlIDPProfileMode },
): Promise<AdminSamlIDPProfile> {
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

export async function listAdminApplications(): Promise<AdminApplication[]> {
  return (
    await request<{ applications: AdminApplication[] }>(
      `/api/admin/v1/applications?limit=${PICKER_LIST_LIMIT}`,
    )
  ).applications
}

export type AdminApplicationPage = PaginationPageMetadata & {
  applications: AdminApplication[]
}

// listAdminApplicationsPage はアプリケーション一覧画面専用の addressable cursor pagination 専用の関数である。
export async function listAdminApplicationsPage(params?: {
  cursor?: string
  limit?: number
}): Promise<AdminApplicationPage> {
  const page = await requestPage<{ applications: AdminApplication[] }>(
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

export async function getAdminApplication(id: string): Promise<AdminApplicationDetail> {
  return request<AdminApplicationDetail>(`/api/admin/v1/applications/${encodeURIComponent(id)}`)
}

// 統合テンプレートのカタログ（REQ-APPLICATION-020）。文言は UI の対応言語の組で返る。
export type ApplicationTemplateText = { ja: string; en: string }

export type ApplicationTemplateInput = {
  key: string
  label: ApplicationTemplateText
  help: ApplicationTemplateText
  format: 'dns_label' | 'https_url'
  example: string
}

export type ApplicationTemplate = {
  id: string
  kind: 'template' | 'dedicated_registration'
  name: string
  publisher: string
  description: ApplicationTemplateText
  protocol?: 'saml'
  inputs: ApplicationTemplateInput[]
  saml?: {
    entity_id: string
    acs_url: string
    launch_url?: string
    name_id_format: string
    name_id_source: string
    sign_response: boolean
    rules: WsFedClaimMappingRule[]
  }
  verified_at: string
  verification: 'documentation' | 'live'
  sources: string[]
}

export async function listApplicationTemplates(): Promise<ApplicationTemplate[]> {
  return (
    await request<{ templates: ApplicationTemplate[] }>('/api/admin/v1/application-templates')
  ).templates
}

export async function createApplicationFromTemplate(
  csrfToken: string,
  input: { template_id: string; name?: string; inputs: Record<string, string> },
): Promise<CreateAdminApplicationResult> {
  return request('/api/admin/v1/applications/from-template', adminRequest(csrfToken, 'POST', input))
}

export async function createAdminApplication(
  csrfToken: string,
  input: CreateAdminApplicationInput,
): Promise<CreateAdminApplicationResult> {
  return request('/api/admin/v1/applications', adminRequest(csrfToken, 'POST', input))
}

export async function updateApplicationOidcConfig(
  csrfToken: string,
  id: string,
  input: UpdateApplicationOidcInput,
): Promise<void> {
  await request(
    `/api/admin/v1/applications/${encodeURIComponent(id)}/oidc`,
    adminRequest(csrfToken, 'PATCH', input),
  )
}

export async function rotateApplicationClientSecret(
  csrfToken: string,
  id: string,
  graceDays: number,
): Promise<{ client_secret: string; grace_until?: string }> {
  return request(
    `/api/admin/v1/applications/${encodeURIComponent(id)}/oidc/rotate-secret`,
    adminRequest(csrfToken, 'POST', { grace_days: graceDays }),
  )
}

export type IssueApplicationClientSecretResult = {
  client_secret: string
  credential: ClientSecretCredentialMetadata
  credentials: ClientSecretCredentialMetadata[]
}

export async function issueApplicationClientSecret(
  csrfToken: string,
  id: string,
  expiresInDays: number,
): Promise<IssueApplicationClientSecretResult> {
  return request(
    `/api/admin/v1/applications/${encodeURIComponent(id)}/oidc/client-secrets`,
    adminRequest(csrfToken, 'POST', { expires_in_days: expiresInDays }),
  )
}

export async function revokeApplicationClientSecret(
  csrfToken: string,
  id: string,
  credentialID: string,
): Promise<{ credentials: ClientSecretCredentialMetadata[] }> {
  return request(
    `/api/admin/v1/applications/${encodeURIComponent(id)}/oidc/client-secrets/${encodeURIComponent(credentialID)}`,
    adminRequest(csrfToken, 'DELETE'),
  )
}

export async function updateApplicationWsFedConfig(
  csrfToken: string,
  id: string,
  input: UpdateApplicationWsFedInput,
): Promise<void> {
  await request(
    `/api/admin/v1/applications/${encodeURIComponent(id)}/wsfed`,
    adminRequest(csrfToken, 'PATCH', input),
  )
}

export async function updateApplicationSamlConfig(
  csrfToken: string,
  id: string,
  input: UpdateApplicationSamlInput,
): Promise<void> {
  await request(
    `/api/admin/v1/applications/${encodeURIComponent(id)}/saml`,
    adminRequest(csrfToken, 'PATCH', input),
  )
}

export async function updateAdminApplication(
  csrfToken: string,
  id: string,
  input: UpdateAdminApplicationInput,
  snapshot?: object,
): Promise<AdminApplication> {
  return request(
    `/api/admin/v1/applications/${encodeURIComponent(id)}`,
    conditionalAdminRequest(csrfToken, 'PATCH', input, snapshot),
  )
}

export async function uploadApplicationIcon(
  csrfToken: string,
  id: string,
  file: File,
): Promise<AdminApplication> {
  const form = new FormData()
  form.set('file', file)
  // 本文は multipart なので Content-Type をブラウザーに任せ、Bearer は共通の処理が付ける。
  const body = await request<{ application?: AdminApplication }>(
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
): Promise<AdminApplication> {
  return (
    await request<{ application: AdminApplication }>(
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
export async function listApplicationAssignments(id: string): Promise<ApplicationAssignment[]> {
  return (
    await request<{ assignments: ApplicationAssignment[] }>(
      `/api/admin/v1/applications/${encodeURIComponent(id)}/assignments?limit=${PICKER_LIST_LIMIT}`,
    )
  ).assignments
}

export type AssignApplicationInput = {
  subject_type: 'user' | 'group'
  subject_id: string
  visibility?: 'visible' | 'hidden'
}

export async function assignApplication(
  csrfToken: string,
  id: string,
  input: AssignApplicationInput,
): Promise<ApplicationAssignment> {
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

export async function getAppSignInPolicy(id: string): Promise<AppSignInPolicyView> {
  return await request<AppSignInPolicyView>(
    `/api/admin/v1/applications/${encodeURIComponent(id)}/sign-in-policy`,
  )
}

export async function updateAppSignInPolicy(
  csrfToken: string,
  id: string,
  rules: SignInRule[],
  snapshot?: object,
): Promise<AppSignInPolicyView> {
  return replaceResource<AppSignInPolicyView>(
    `/api/admin/v1/applications/${encodeURIComponent(id)}/sign-in-policy`,
    csrfToken,
    { rules },
    snapshot,
  )
}

export async function getAgentSignInPolicy(id: string): Promise<AgentSignInPolicyView> {
  return request<AgentSignInPolicyView>(
    `/api/admin/v1/agents/${encodeURIComponent(id)}/sign-in-policy`,
  )
}

// updateAgentSignInPolicy は Agent の上書きを置き換える。空の規則はテナントのデフォルトに戻す (REQ-OAUTH2-142)。
export async function updateAgentSignInPolicy(
  csrfToken: string,
  id: string,
  rules: SignInRule[],
  snapshot?: object,
): Promise<AgentSignInPolicyView> {
  return replaceResource<AgentSignInPolicyView>(
    `/api/admin/v1/agents/${encodeURIComponent(id)}/sign-in-policy`,
    csrfToken,
    { rules },
    snapshot,
  )
}

// テナントデフォルトサインインポリシー。
export async function getTenantDefaultSignInPolicy(): Promise<TenantDefaultSignInPolicyView> {
  return request<TenantDefaultSignInPolicyView>('/api/admin/v1/default-sign-in-policy')
}

export async function updateTenantDefaultSignInPolicy(
  csrfToken: string,
  rules: SignInRule[],
  snapshot?: object,
): Promise<TenantDefaultSignInPolicyView> {
  return replaceResource<TenantDefaultSignInPolicyView>(
    '/api/admin/v1/default-sign-in-policy',
    csrfToken,
    { rules },
    snapshot,
  )
}

export type MfaEnrollmentBypass = {
  id: string
  tenant_id: string
  user_id: string
  issued_at: string
  expires_at: string
}

export async function issueMfaEnrollmentBypass(
  csrfToken: string,
  userID: string,
): Promise<MfaEnrollmentBypass> {
  return (
    await request<{ bypass: MfaEnrollmentBypass }>(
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

// 第2層: 管理者による認証器の緊急リセット。削除のみを行い、
// 代わりの factor は登録しない。TOTP / WebAuthn が両方無くなった場合だけ
// reenrollment_required=true になり、単発の enrollment bypass が自動発行される。
export type AuthenticatorResetTarget = 'totp' | 'webauthn' | 'recovery_code'

export type AuthenticatorResetResult = {
  mfa_enrolled: boolean
  reenrollment_required: boolean
  bypass?: MfaEnrollmentBypass
}

export async function resetUserAuthenticators(
  csrfToken: string,
  userID: string,
  targets: AuthenticatorResetTarget[],
): Promise<AuthenticatorResetResult> {
  return await request<AuthenticatorResetResult>(
    `/api/admin/v1/users/${encodeURIComponent(userID)}/authenticator-reset`,
    adminRequest(csrfToken, 'POST', { targets }),
  )
}

// Admin session management: view and revoke a
// target user's sessions. Unlike self-service /api/account/v1/sessions, these
// have no `current` marker and session revoke also cascades to that
// session's refresh tokens server-side (RevokeTokensBySid).
export async function listAdminUserSessions(userID: string): Promise<AdminSessionRecord[]> {
  return (
    await request<{ sessions: AdminSessionRecord[] }>(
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

// ApplicationCategory の管理。tenant 単位で定義し Application に付与する。
export async function listApplicationCategories(): Promise<ApplicationCategory[]> {
  return (
    await request<{ categories: ApplicationCategory[] }>('/api/admin/v1/application-categories')
  ).categories
}

export type ApplicationCategoryInput = {
  name: string
  position?: number
}

export async function createApplicationCategory(
  csrfToken: string,
  input: ApplicationCategoryInput,
): Promise<ApplicationCategory> {
  return (
    await request<{ category: ApplicationCategory }>(
      '/api/admin/v1/application-categories',
      adminRequest(csrfToken, 'POST', input),
    )
  ).category
}

export async function updateApplicationCategory(
  csrfToken: string,
  categoryID: string,
  input: ApplicationCategoryInput,
): Promise<ApplicationCategory> {
  return (
    await request<{ category: ApplicationCategory }>(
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
): Promise<AdminApplication> {
  return request(
    `/api/admin/v1/applications/${encodeURIComponent(id)}/categories`,
    adminRequest(csrfToken, 'PUT', { category_ids: categoryIDs }),
  )
}

export async function listApiTokens(): Promise<ApiToken[]> {
  return (await request<{ tokens: ApiToken[] }>('/api/admin/v1/api-tokens')).tokens
}

export async function createApiToken(
  csrfToken: string,
  input: { description: string; scopes: ApiTokenScope[]; expiry_days: number },
): Promise<{ token: string; meta: ApiToken }> {
  return request('/api/admin/v1/api-tokens', adminRequest(csrfToken, 'POST', input))
}

export async function revokeApiToken(csrfToken: string, id: string): Promise<void> {
  await request(
    `/api/admin/v1/api-tokens/${encodeURIComponent(id)}`,
    adminRequest(csrfToken, 'DELETE'),
  )
}

// Provisioning (outbound SCIM): Application 詳細ページの「プロビジョニング」サブルート
// と、テナント全体の読み取り専用集約ビューが使う管理 API クライアント。
export type ProvisioningCredentialInput = {
  auth_method: ProvisioningAuthMethod
  bearer_token?: string
  oauth2_token_url?: string
  oauth2_client_id?: string
  oauth2_client_secret?: string
  oauth2_scope?: string
}

export type RegisterAdminApplicationProvisioningInput = {
  base_url: string
  credential: ProvisioningCredentialInput
}

export async function registerAdminApplicationProvisioning(
  csrfToken: string,
  applicationID: string,
  input: RegisterAdminApplicationProvisioningInput,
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

export type UpdateAdminApplicationProvisioningInput = {
  base_url?: string
  status?: ProvisioningConnectionStatus
  credential?: ProvisioningCredentialInput
  feature_flags?: ProvisioningFeatureFlags
  scope?: ProvisioningScope
  group_push?: GroupPushConfig | null
  attribute_mappings?: AttributeMappingRule[]
  matching?: MatchingRule
  deprovision_policy?: DeprovisionPolicy
  rate_limit_per_minute?: number
  max_attempts?: number
  notification_email?: string | null
  quarantine_after_consecutive_failures?: number
}

export async function updateAdminApplicationProvisioning(
  csrfToken: string,
  applicationID: string,
  input: UpdateAdminApplicationProvisioningInput,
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
): Promise<ProvisioningTestConnectionResult> {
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
): Promise<{ enqueued_count: number }> {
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
    await request<{ tasks: ProvisioningTask[] }>(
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
    await request<{ connections: ProvisioningConnection[] }>(
      '/api/admin/v1/provisioning/connections',
    )
  ).connections
}

export async function listUpstreamOAuthConnectors(): Promise<UpstreamOAuthConnector[]> {
  return (
    await request<{ items: UpstreamOAuthConnector[] }>('/api/admin/v1/upstream-oauth/connectors')
  ).items
}

// discoverUpstreamOAuth は中継先の URL から認証と認可サーバーを検出する。何も保存しない (REQ-UPSTREAMOAUTH-020)。
export async function discoverUpstreamOAuth(
  csrfToken: string,
  url: string,
): Promise<UpstreamOAuthDiscovery> {
  return request(
    '/api/admin/v1/upstream-oauth/discoveries',
    adminRequest(csrfToken, 'POST', { url }),
  )
}

// updateUpstreamOAuthConnector は渡した項目だけを変える。シークレットを省くと保存済みの値を保つ。
export async function updateUpstreamOAuthConnector(
  csrfToken: string,
  id: string,
  input: Partial<UpstreamOAuthConnectorCreateInput> & { status?: UpstreamOAuthConnectorStatus },
): Promise<UpstreamOAuthConnector> {
  return request(
    `/api/admin/v1/upstream-oauth/connectors/${encodeURIComponent(id)}`,
    adminRequest(csrfToken, 'PATCH', input),
  )
}

export async function deleteUpstreamOAuthConnector(csrfToken: string, id: string): Promise<void> {
  await request(
    `/api/admin/v1/upstream-oauth/connectors/${encodeURIComponent(id)}`,
    adminRequest(csrfToken, 'DELETE'),
  )
}

// Cross App Access の許可 (REQ-OAUTH2-072) の管理 API クライアント。
export type CrossAppAccessIssuePolicyInput = {
  client_id: string
  audience: string
  relying_party_client_id: string
  target_client_id: string
  resources: string[]
  scopes: string[]
  authorization_detail_types?: string[]
  release_email?: boolean
}

export type CrossAppAccessRedeemPolicyInput = {
  provider_id: string
  client_id: string
  scopes: string[]
}

const crossAppAccessIssuePoliciesPath = '/api/admin/v1/cross-app-access/issue-policies'
const crossAppAccessRedeemPoliciesPath = '/api/admin/v1/cross-app-access/redeem-policies'

export async function listCrossAppAccessIssuePolicies(): Promise<CrossAppAccessIssuePolicy[]> {
  return (await request<{ policies: CrossAppAccessIssuePolicy[] }>(crossAppAccessIssuePoliciesPath))
    .policies
}

export async function createCrossAppAccessIssuePolicy(
  csrfToken: string,
  input: CrossAppAccessIssuePolicyInput,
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
  return (
    await request<{ policies: CrossAppAccessRedeemPolicy[] }>(crossAppAccessRedeemPoliciesPath)
  ).policies
}

export async function createCrossAppAccessRedeemPolicy(
  csrfToken: string,
  input: CrossAppAccessRedeemPolicyInput,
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
): Promise<{ tuples: RelationTuple[]; consistency: string }> {
  const query = new URLSearchParams({ limit: String(RELATION_TUPLE_PAGE_LIMIT) })
  for (const [key, value] of Object.entries(filters)) {
    if (value) query.set(key, value)
  }
  const tuples: RelationTuple[] = []
  let consistency = ''
  let cursor: string | undefined
  do {
    const params = new URLSearchParams(query)
    if (cursor) params.set('cursor', cursor)
    const page = await requestCursorPage<{ tuples: RelationTuple[]; consistency: string }>(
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
  input: RelationTupleWriteInput,
): Promise<RelationTupleWriteResult> {
  return request(mcpAssignmentsPath, adminRequest(csrfToken, 'POST', input))
}

export async function checkAccess(
  csrfToken: string,
  input: CheckAccessInput,
): Promise<FgaCheckResult> {
  return (
    await request<{ result: FgaCheckResult }>(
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
  const response = await request<{ connectors: DirectoryConnector[] | null }>(DIRECTORY_CONNECTORS)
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
): Promise<{ result: DirectoryPasswordResult }> {
  return request(
    `${directoryConnectorPath(connectorID)}/delegated-authentication/test`,
    adminRequest(csrfToken, 'POST', { user_id: userID, password }),
  )
}

export async function listDirectoryIngestionRuns(
  connectorID: string,
): Promise<IngestionRunSummary[]> {
  const response = await request<{ runs: IngestionRunSummary[] | null }>(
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

export async function getAdminOAuth2Client(clientID: string): Promise<AdminOAuth2Client> {
  return request<AdminOAuth2Client>(`/api/admin/v1/clients/${encodeURIComponent(clientID)}`)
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

export async function listAllAdminOAuth2Clients(): Promise<AdminOAuth2Client[]> {
  return allPages<{ clients: AdminOAuth2Client[] }, AdminOAuth2Client>(
    '/api/admin/v1/clients',
    (body) => body.clients,
  )
}

export async function listAllAdminApplications(): Promise<AdminApplication[]> {
  return allPages<{ applications: AdminApplication[] }, AdminApplication>(
    '/api/admin/v1/applications',
    (body) => body.applications,
  )
}

export async function getAgentAccessSummary(agentID: string): Promise<AgentAccessSummary> {
  return request<AgentAccessSummary>(
    `/api/admin/v1/agents/${encodeURIComponent(agentID)}/access-summary`,
  )
}

export async function putAgentGuardrailPolicy(
  csrfToken: string,
  agentID: string,
  limits: AgentGuardrailLimits,
  expectedVersion: string,
): Promise<AgentGuardrailPolicy> {
  return request(
    `/api/admin/v1/agents/${encodeURIComponent(agentID)}/guardrail-policy`,
    adminRequest(csrfToken, 'PUT', { ...limits, expected_version: expectedVersion }),
  )
}

export async function deleteAgentGuardrailPolicy(
  csrfToken: string,
  agentID: string,
): Promise<void> {
  await request(
    `/api/admin/v1/agents/${encodeURIComponent(agentID)}/guardrail-policy`,
    adminRequest(csrfToken, 'DELETE'),
  )
}

export type EntraFederationDomainSummary = EntraDomainFederation & {
  verification: EntraFederationVerification
}

export type EntraFederationDomains = {
  entra_tenant_id: string
  domains: EntraFederationDomainSummary[]
}

// listEntraFederationDomains は、Microsoft Entra ID のアプリの Entra のテナント ID と、連携したドメインを返す。
export async function listEntraFederationDomains(
  applicationID: string,
): Promise<EntraFederationDomains> {
  const body = await request<{
    entra_tenant_id: string
    domains: EntraFederationDomainSummary[] | null
  }>(entraDomainsPath(applicationID))
  return { entra_tenant_id: body.entra_tenant_id, domains: body.domains ?? [] }
}

export type EntraCertificateSummary = { sha256_thumbprint: string; not_after: string }

export type EntraPowerShellProcedure = {
  connect: string
  connect_read_only: string
  backup: string
  compare: string
  apply: string
  read_back: string
}

export type EntraFederationDomainDetail = {
  domain: EntraDomainFederation
  profile: EntraFederationProfile
  reply_url: string
  powershell: Record<string, string>
  commands: { create: string; update: string }
  procedure: EntraPowerShellProcedure
  scripts: { apply: string; verify: string }
  certificates: { signing: EntraCertificateSummary; next?: EntraCertificateSummary }
  verification: EntraFederationVerification
  known_limitations: { code: 'hybrid_join_not_supported' }[]
  unfederated_source_users?: { user_count: number; sample_usernames: string[] }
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
): Promise<EntraFederationDomainDetail> {
  return request(entraDomainPath(applicationID, domain))
}

export async function registerMicrosoft365Application(
  csrfToken: string,
  entraTenantID: string,
): Promise<{ application_id: string }> {
  return request(
    '/api/admin/v1/applications/microsoft-365',
    adminRequest(csrfToken, 'POST', { entra_tenant_id: entraTenantID }),
  )
}

export type RemoveEntraFederationDomainResponse = {
  domain: string
  remaining_domains: string[]
  confirmed_by: 'realm_discovery' | 'observation'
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
): Promise<{ verification: EntraFederationVerification }> {
  return request(
    entraDomainPath(applicationID, domain, '/observations'),
    adminRequest(csrfToken, 'POST', observation),
  )
}
