import type {
  AccountAgentDelegationListResponse,
  AccountAgentDelegationResponse,
  AccountApprovalRequest,
  AccountApprovalRequestListResponse,
  AccountConsentListResponse,
  AccountConsentResponse,
  AccountNotificationPreferences,
  AccountProfileResponse,
  AccountProfileUpdateRequest,
  AccountSecurityResponse,
  AccountSession,
  AccountSummary,
  AccountTrustedDeviceListResponse,
  DelegableAgentListResponse,
  DelegableAgentResponse,
  LinkedExternalIdentity,
  ListLinkedExternalIdentitiesHttpResponse,
  MyApplicationListResponse,
  MyApplicationOrderResponse,
  RecoveryCodesResponse,
  SecurityNotificationCategory,
  TOTPEnrollmentStart,
  UserSignInActivity,
  UserSignInActivityResponse,
} from '../types'
import { adminRequest, request, responseAPIError, StepUpRequiredError, tenantURL } from './core'
import { createPasskey } from './webauthn'

export async function getAccountProfile(): Promise<AccountProfileResponse> {
  return request<AccountProfileResponse>('/api/account/v1/profile')
}

export async function updateAccountProfile(
  csrfToken: string,
  input: AccountProfileUpdateRequest,
): Promise<AccountProfileResponse> {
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

export async function listAccountConsents(): Promise<AccountConsentResponse[]> {
  return (await request<AccountConsentListResponse>('/api/account/v1/consents')).consents
}

export async function listMyApprovalRequests(): Promise<AccountApprovalRequest[]> {
  const body = await request<AccountApprovalRequestListResponse>(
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

export async function getAccountSecurity(): Promise<AccountSecurityResponse> {
  return request<AccountSecurityResponse>('/api/account/v1/security')
}

export async function listLinkedIdentities(): Promise<LinkedExternalIdentity[]> {
  const response = await request<ListLinkedExternalIdentitiesHttpResponse>(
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

export async function getSignInActivity(): Promise<UserSignInActivity[]> {
  return (await request<UserSignInActivityResponse>('/api/account/v1/signin-activity')).activities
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

export async function startTotpEnrollment(csrfToken: string): Promise<TOTPEnrollmentStart> {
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

export async function generateRecoveryCodes(csrfToken: string): Promise<RecoveryCodesResponse> {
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

export async function listMyApplications(): Promise<MyApplicationListResponse> {
  const body = await request<MyApplicationListResponse>('/api/account/v1/applications')
  return { applications: body.applications, categories: body.categories ?? [] }
}

// 利用者ごとの手動並び順。未保存なら空配列が返る。
export async function getMyApplicationOrder(): Promise<string[]> {
  return (await request<MyApplicationOrderResponse>('/api/account/v1/applications/order'))
    .application_ids
}

export async function reorderMyApplications(
  csrfToken: string,
  applicationIds: string[],
): Promise<string[]> {
  return (
    await request<MyApplicationOrderResponse>(
      '/api/account/v1/applications/order',
      adminRequest(csrfToken, 'PUT', { application_ids: applicationIds }),
    )
  ).application_ids
}

export async function listTrustedDevices(): Promise<AccountTrustedDeviceListResponse> {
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

export async function listAccountAgentDelegations(): Promise<AccountAgentDelegationListResponse> {
  return request('/api/account/v1/agent-delegations')
}

export async function listDelegableAgents(): Promise<DelegableAgentResponse[]> {
  return (await request<DelegableAgentListResponse>('/api/account/v1/delegable-agents')).agents
}

export async function grantAccountAgentDelegation(
  csrfToken: string,
  agentId: string,
  scopes: string[],
): Promise<AccountAgentDelegationResponse> {
  return request<AccountAgentDelegationResponse>(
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
