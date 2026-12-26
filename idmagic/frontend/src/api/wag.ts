import { adminRequest, request } from './core'

export type WagClaimMatch = { name: string; value: string }
export type WagPolicy = {
  // 保存済みのポリシーの ID。更新で送り返すと同じポリシーとして保たれる。
  id?: string
  resource: string
  claims?: WagClaimMatch[]
  scopes: string[]
  default_scopes?: string[]
}
export type WagProvider = {
  id: string
  name: string
  issuer: string
  profile: 'wag' | 'claude_managed_agents'
  issuer_partition?: WagClaimMatch
  audience_tenant?: string
  jwks_uri?: string
  policies: WagPolicy[]
  enabled: boolean
}
export type WagSettings = { enabled: boolean }
export type WagProviderCreate = Omit<WagProvider, 'id' | 'enabled'> & {
  jwks?: Record<string, unknown>
  discover_jwks?: true
}
export type WagProviderUpdate = Partial<
  Pick<WagProvider, 'name' | 'policies' | 'enabled' | 'jwks_uri'>
> & { jwks?: Record<string, unknown>; discover_jwks?: true }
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
