import type {
  WagAgentLinkCreateRequest,
  WagAgentLinkListResponse,
  WagAgentLinkResponse,
  WagAgentLinkUpdateRequest,
  WagClaimMatch,
  WagProviderCreateRequest,
  WagProviderListResponse,
  WagProviderResponse,
  WagProviderUpdateRequest,
  WagSettings,
} from '../types'
import { adminRequest, request } from './core'

export type WagAgentLinkTarget = { subject: string } | { claims: WagClaimMatch[] }
const providersPath = '/api/admin/v1/workload-identity/wag-providers'
const settingsPath = '/api/admin/v1/workload-identity/wag-settings'
const providerPath = (id: string) => `${providersPath}/${encodeURIComponent(id)}`

export async function listWagProviders(): Promise<WagProviderResponse[]> {
  const result = await request<WagProviderListResponse>(providersPath)
  return result.providers ?? []
}
export function getWagProvider(id: string): Promise<WagProviderResponse> {
  return request(providerPath(id))
}
export function createWagProvider(
  csrfToken: string,
  input: WagProviderCreateRequest,
): Promise<WagProviderResponse> {
  return request(providersPath, adminRequest(csrfToken, 'POST', input))
}
export function updateWagProvider(
  csrfToken: string,
  id: string,
  input: WagProviderUpdateRequest,
): Promise<WagProviderResponse> {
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
}): Promise<WagAgentLinkResponse[]> {
  const result = await request<WagAgentLinkListResponse>(
    `${linksPath}?${new URLSearchParams(filter)}`,
  )
  return result.agent_links ?? []
}
export function createWagAgentLink(
  csrfToken: string,
  input: WagAgentLinkCreateRequest & WagAgentLinkTarget,
): Promise<WagAgentLinkResponse> {
  return request(linksPath, adminRequest(csrfToken, 'POST', input))
}
export function updateWagAgentLink(
  csrfToken: string,
  id: string,
  input: WagAgentLinkUpdateRequest,
): Promise<WagAgentLinkResponse> {
  return request(linkPath(id), adminRequest(csrfToken, 'PATCH', input))
}
export async function deleteWagAgentLink(csrfToken: string, id: string): Promise<void> {
  await request(linkPath(id), adminRequest(csrfToken, 'DELETE'))
}
