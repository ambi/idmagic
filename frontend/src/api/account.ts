import type {
  AccountAgentDelegation,
  AccountConsent,
  AccountProfile,
  AccountSecurity,
  AccountSession,
  AccountSignInActivity,
  AccountSummary,
  DelegableAgent,
  MyApplication,
  PortalCategory,
  ScopeHints,
  ToolChanges,
  UpstreamOAuthMyConnection,
  TotpEnrollmentStart,
} from '../types'
import { adminRequest, request, responseAPIError, StepUpRequiredError, tenantURL } from './core'
import { createPasskey } from './webauthn'

export type UpdateAccountProfileInput = {
  name?: string
  given_name?: string
  family_name?: string
  attributes?: AccountProfile['attributes']
}

export async function getAccountProfile(): Promise<AccountProfile> {
  return request<AccountProfile>('/api/account/v1/profile')
}

export async function updateAccountProfile(
  csrfToken: string,
  input: UpdateAccountProfileInput,
): Promise<AccountProfile> {
  return request('/api/account/v1/profile', adminRequest(csrfToken, 'PATCH', input))
}

export async function getAccountSummary(): Promise<AccountSummary> {
  return request<AccountSummary>('/api/account/v1/summary')
}

export async function requestEmailChange(csrfToken: string, newEmail: string): Promise<void> {
  await request(
    '/api/account/v1/email/change-request',
    adminRequest(csrfToken, 'POST', { new_email: newEmail }),
  )
}

export async function exportAccountData(): Promise<unknown> {
  return request<unknown>('/api/account/v1/data-export')
}

export async function listAccountConsents(): Promise<AccountConsent[]> {
  return (await request<{ consents: AccountConsent[] }>('/api/account/v1/consents')).consents
}

export type AccountApprovalRequest = {
  scope_hints?: ScopeHints
  detail_impacts?: ScopeHints
  tool_name?: string
  // declared_tool_changes は承認を求めた Gateway が申告したツールの変更度で、IdMagic は確かめない (REQ-OAUTH2-098)。
  declared_tool_changes?: ToolChanges
  id: string
  client_id: string
  client_name: string
  agent_name?: string
  resource_server_name?: string
  scopes: string[]
  authorization_details?: Array<Record<string, unknown> & { type: string }>
  binding_message?: string
  requested_at: string
  expires_at: string
}

export async function listMyApprovalRequests(): Promise<AccountApprovalRequest[]> {
  const body = await request<{ approval_requests: AccountApprovalRequest[] }>(
    '/api/account/v1/approval-requests',
  )
  return body.approval_requests ?? []
}

export async function decideMyApprovalRequest(
  csrfToken: string,
  id: string,
  decision: 'approve' | 'deny',
): Promise<void> {
  await request(
    `/api/account/v1/approval-requests/${encodeURIComponent(id)}/decision`,
    adminRequest(csrfToken, 'POST', { decision }),
  )
}

export async function revokeAccountConsent(csrfToken: string, clientId: string): Promise<void> {
  await request(
    `/api/account/v1/consents/${encodeURIComponent(clientId)}/revoke`,
    adminRequest(csrfToken, 'POST'),
  )
}

export async function getAccountSecurity(): Promise<AccountSecurity> {
  return request<AccountSecurity>('/api/account/v1/security')
}

export type LinkedIdentity = {
  provider_id: string
  local_user_id: string
  linked_at: string
  last_login_at?: string
}

export async function listLinkedIdentities(): Promise<LinkedIdentity[]> {
  const response = await request<{ identities: LinkedIdentity[] }>(
    '/api/account/v1/linked-identities',
  )
  return response.identities ?? []
}

export async function unlinkIdentity(csrfToken: string, providerId: string): Promise<void> {
  await request(
    `/api/account/v1/linked-identities/${encodeURIComponent(providerId)}`,
    adminRequest(csrfToken, 'DELETE'),
  )
}

export async function getSignInActivity(): Promise<AccountSignInActivity[]> {
  return (await request<{ activities: AccountSignInActivity[] }>('/api/account/v1/signin-activity'))
    .activities
}

export async function listAccountSessions(): Promise<AccountSession[]> {
  // session-cookie: 一覧の current と失効操作が同じブラウザーのセッションを参照する。
  const response = await fetch(tenantURL('/api/account/v1/sessions'), {
    credentials: 'same-origin',
    cache: 'no-store',
  })
  if (!response.ok) throw await responseAPIError(response)
  return ((await response.json()) as { sessions: AccountSession[] }).sessions
}

// session-cookie: どれが現在のセッションかを Cookie で決める。
export async function revokeAccountSession(csrfToken: string, id: string): Promise<void> {
  const response = await fetch(
    tenantURL(`/api/account/v1/sessions/${encodeURIComponent(id)}/revoke`),
    {
      method: 'POST',
      headers: { 'X-CSRF-Token': csrfToken },
      credentials: 'same-origin',
      cache: 'no-store',
    },
  )
  if (response.status === 204) return
  throw await responseAPIError(response)
}

// session-cookie: 現在のセッションを残すため、どれが現在のセッションかを Cookie で決める。
export async function revokeOtherAccountSessions(csrfToken: string): Promise<void> {
  const response = await fetch(tenantURL('/api/account/v1/sessions/revoke-others'), {
    method: 'POST',
    headers: { 'X-CSRF-Token': csrfToken },
    credentials: 'same-origin',
    cache: 'no-store',
  })
  if (response.status === 204) return
  throw await responseAPIError(response)
}

// isStepUpRequired は、操作が直近の再認証を求めて拒否されたかを返す。Bearer の 401
// insufficient_user_authentication (RFC 9470) と、Cookie の経路の 403 step_up_required の両方を含む。
export function isStepUpRequired(cause: unknown): cause is StepUpRequiredError {
  return cause instanceof StepUpRequiredError
}

export async function startTotpEnrollment(csrfToken: string): Promise<TotpEnrollmentStart> {
  return request('/api/account/v1/mfa/totp/enroll/start', adminRequest(csrfToken, 'POST'))
}

export async function confirmTotpEnrollment(
  csrfToken: string,
  secret: string,
  code: string,
): Promise<void> {
  await request(
    '/api/account/v1/mfa/totp/enroll/confirm',
    adminRequest(csrfToken, 'POST', { secret, code }),
  )
}

export async function removeTotpFactor(csrfToken: string, code: string): Promise<void> {
  await request('/api/account/v1/mfa/totp/remove', adminRequest(csrfToken, 'POST', { code }))
}

// registerPasskey は登録 challenge を取得し、navigator.credentials.create で作成した
// パスキーを attestation としてサーバーに登録する。
export async function registerPasskey(csrfToken: string, label?: string): Promise<void> {
  const options = await request<{ publicKey: never }>(
    '/api/account/v1/mfa/webauthn/register/start',
    adminRequest(csrfToken, 'POST'),
  )
  const attestation = await createPasskey(options)
  await request(
    '/api/account/v1/mfa/webauthn/register/finish',
    adminRequest(csrfToken, 'POST', {
      attestation,
      label: label?.trim() ? label.trim() : undefined,
    }),
  )
}

export async function removePasskey(csrfToken: string, credentialId: string): Promise<void> {
  await request(
    '/api/account/v1/mfa/webauthn/remove',
    adminRequest(csrfToken, 'POST', { credential_id: credentialId }),
  )
}

export type RecoveryCodesResult = {
  codes: string[]
  generated_at: string
}

export async function generateRecoveryCodes(csrfToken: string): Promise<RecoveryCodesResult> {
  return request('/api/account/v1/mfa/recovery-codes/generate', adminRequest(csrfToken, 'POST'))
}

export async function revokeRecoveryCodes(csrfToken: string): Promise<void> {
  await request('/api/account/v1/mfa/recovery-codes/revoke', adminRequest(csrfToken, 'POST'))
}

// session-cookie: メールアドレスの確認は、サーバーが対話セッション限定とする操作である。
export async function confirmEmailChange(csrfToken: string, token: string): Promise<void> {
  const response = await fetch(tenantURL('/api/account/v1/email/verify'), {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': csrfToken },
    body: JSON.stringify({ token }),
    credentials: 'same-origin',
    cache: 'no-store',
  })
  if (response.ok) return
  throw await responseAPIError(response)
}

// 利用者ポータルの割当済みアプリ一覧とカテゴリ定義。visible 割当のみ返り、
// categories は管理者定義のセクション見出しを position 昇順で含む。
export type MyPortal = {
  applications: MyApplication[]
  categories: PortalCategory[]
}

export async function listMyApplications(): Promise<MyPortal> {
  const body = await request<{ applications: MyApplication[]; categories: PortalCategory[] }>(
    '/api/account/v1/applications',
  )
  return { applications: body.applications, categories: body.categories ?? [] }
}

// 利用者ごとの手動並び順。未保存なら空配列が返る。
export async function getMyApplicationOrder(): Promise<string[]> {
  return (await request<{ application_ids: string[] }>('/api/account/v1/applications/order'))
    .application_ids
}

export async function reorderMyApplications(
  csrfToken: string,
  applicationIds: string[],
): Promise<string[]> {
  return (
    await request<{ application_ids: string[] }>(
      '/api/account/v1/applications/order',
      adminRequest(csrfToken, 'PUT', { application_ids: applicationIds }),
    )
  ).application_ids
}

// 信頼済みデバイス (remember this device) の self-service 管理。
// selector も verifier も返らず、識別と表示に必要な属性だけを扱う。
export type AccountTrustedDevice = {
  id: string
  current: boolean
  label?: string
  created_at: string
  last_used_at: string
  expires_at: string
}

export type AccountTrustedDevices = {
  devices: AccountTrustedDevice[]
  // max_age_seconds が 0 ならテナントが機能を無効にしており、UI は記憶の導線を出さない。
  max_age_seconds: number
}

export async function listTrustedDevices(): Promise<AccountTrustedDevices> {
  return request('/api/account/v1/trusted-devices')
}

export async function revokeTrustedDevice(csrfToken: string, id: string): Promise<void> {
  await request(
    `/api/account/v1/trusted-devices/${encodeURIComponent(id)}/revoke`,
    adminRequest(csrfToken, 'POST'),
  )
}

export async function revokeAllTrustedDevices(csrfToken: string): Promise<void> {
  await request('/api/account/v1/trusted-devices/revoke-all', adminRequest(csrfToken, 'POST'))
}

// セキュリティ通知の種別。バックエンドのカタログと同じ並びで返るので、
// UI 側で並べ替えない。
export type SecurityNotificationCategory =
  | 'new_device_sign_in'
  | 'credential_change'
  | 'mfa_change'
  | 'contact_change'
  | 'session_revoked'
  | 'impersonation'

export type AccountNotificationCategoryPreference = {
  category: SecurityNotificationCategory
  // mandatory な種別は本人が止められない。UI はトグルを操作不能にして理由を示す。
  mandatory: boolean
  enabled: boolean
}

export type AccountNotificationPreferences = {
  categories: AccountNotificationCategoryPreference[]
}

export async function getNotificationPreferences(): Promise<AccountNotificationPreferences> {
  return request('/api/account/v1/notification-preferences')
}

// 更新は「止める種別」を丸ごと置き換える。必須の種別を含めるとサーバーが 400 で拒否し、
// 一部だけが適用されることはない。
export async function updateNotificationPreferences(
  csrfToken: string,
  disabledCategories: SecurityNotificationCategory[],
): Promise<AccountNotificationPreferences> {
  return request(
    '/api/account/v1/notification-preferences',
    adminRequest(csrfToken, 'PUT', { disabled_categories: disabledCategories }),
  )
}

export async function listAccountAgentDelegations(): Promise<{
  delegations: AccountAgentDelegation[]
  scope_hints: ScopeHints
}> {
  return request('/api/account/v1/agent-delegations')
}

export async function listDelegableAgents(): Promise<DelegableAgent[]> {
  return (await request<{ agents: DelegableAgent[] }>('/api/account/v1/delegable-agents')).agents
}

export async function grantAccountAgentDelegation(
  csrfToken: string,
  agentId: string,
  scopes: string[],
): Promise<AccountAgentDelegation> {
  return request<AccountAgentDelegation>(
    '/api/account/v1/agent-delegations',
    adminRequest(csrfToken, 'POST', { agent_id: agentId, scopes }),
  )
}

export async function revokeAccountAgentDelegation(
  csrfToken: string,
  agentId: string,
): Promise<void> {
  await request(
    `/api/account/v1/agent-delegations/${encodeURIComponent(agentId)}/revoke`,
    adminRequest(csrfToken, 'POST'),
  )
}

export async function listMyUpstreamOAuthConnections(): Promise<UpstreamOAuthMyConnection[]> {
  return (
    await request<{ items: UpstreamOAuthMyConnection[] }>(
      '/api/account/v1/upstream-oauth/connections',
    )
  ).items
}

export async function authorizeMyUpstreamOAuthConnection(
  csrfToken: string,
  connectorId: string,
): Promise<string> {
  const response = await request<{ authorization_url: string }>(
    `/api/account/v1/upstream-oauth/connections/${encodeURIComponent(connectorId)}/authorize`,
    adminRequest(csrfToken, 'POST', {}),
  )
  return response.authorization_url
}

export async function unlinkMyUpstreamOAuthConnection(
  csrfToken: string,
  connectorId: string,
): Promise<void> {
  await request(
    `/api/account/v1/upstream-oauth/connections/${encodeURIComponent(connectorId)}`,
    adminRequest(csrfToken, 'DELETE'),
  )
}
