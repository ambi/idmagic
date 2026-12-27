import { adminRequest, request } from './core'

export type WagClaimMatch = { name: string; value: string }
// WagAgentLink は発行元の外部主体と Agent の対応付けである。subject があれば個別、なければ claims の条件で、
// 空の claims は発行元のすべての個体を指す。対応先の Agent を削除すると agent_id がなくなる。
export type WagAgentLink = {
  id: string
  provider_id: string
  agent_id?: string
  subject?: string
  claims?: WagClaimMatch[]
  enabled: boolean
}
export type WagAgentLinkTarget = { subject: string } | { claims: WagClaimMatch[] }
export type WagProvider = {
  id: string
  name: string
  issuer: string
  profile: 'wag' | 'claude_managed_agents'
  issuer_partition?: WagClaimMatch
  audience_tenant?: string
  jwks_uri?: string
  identity_claim: string
  enabled: boolean
}
export type WagSettings = { enabled: boolean }
export type WagProviderCreate = Omit<WagProvider, 'id' | 'enabled' | 'identity_claim'> & {
  identity_claim?: string
  jwks?: Record<string, unknown>
  discover_jwks?: true
}
export type WagProviderUpdate = Partial<Pick<WagProvider, 'name' | 'enabled' | 'jwks_uri'>> & {
  jwks?: Record<string, unknown>
  discover_jwks?: true
}
const providersPath = '/api/admin/v1/workload-identity/wag-providers'
const settingsPath = '/api/admin/v1/workload-identity/wag-settings'
const providerPath = (id: string) => `${providersPath}/${encodeURIComponent(id)}`

export async function listWagProviders(): Promise<WagProvider[]> {
  const result = await request<{ providers: WagProvider[] | null }>(providersPath)
  return result.providers ?? []
}
export function getWagProvider(id: string): Promise<WagProvider> {
  return request(providerPath(id))
}
export function createWagProvider(
  csrfToken: string,
  input: WagProviderCreate,
): Promise<WagProvider> {
  return request(providersPath, adminRequest(csrfToken, 'POST', input))
}
export function updateWagProvider(
  csrfToken: string,
  id: string,
  input: WagProviderUpdate,
): Promise<WagProvider> {
  return request(providerPath(id), adminRequest(csrfToken, 'PATCH', input))
}
export function getWagSettings(): Promise<WagSettings> {
  return request(settingsPath)
}
export function putWagSettings(csrfToken: string, settings: WagSettings): Promise<WagSettings> {
  return request(settingsPath, adminRequest(csrfToken, 'PUT', settings))
}

const linksPath = '/api/admin/v1/workload-identity/wag-agent-links'
const linkPath = (id: string) => `${linksPath}/${encodeURIComponent(id)}`

export async function listWagAgentLinks(filter: {
  provider_id?: string
  agent_id?: string
}): Promise<WagAgentLink[]> {
  const result = await request<{ agent_links: WagAgentLink[] | null }>(
    `${linksPath}?${new URLSearchParams(filter)}`,
  )
  return result.agent_links ?? []
}
export function createWagAgentLink(
  csrfToken: string,
  input: { provider_id: string; agent_id: string } & WagAgentLinkTarget,
): Promise<WagAgentLink> {
  return request(linksPath, adminRequest(csrfToken, 'POST', input))
}
export function updateWagAgentLink(
  csrfToken: string,
  id: string,
  input: { agent_id?: string; enabled?: boolean },
): Promise<WagAgentLink> {
  return request(linkPath(id), adminRequest(csrfToken, 'PATCH', input))
}
export async function deleteWagAgentLink(csrfToken: string, id: string): Promise<void> {
  await request(linkPath(id), adminRequest(csrfToken, 'DELETE'))
}
