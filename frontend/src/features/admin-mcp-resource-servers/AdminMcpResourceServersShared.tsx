import { tenantURL } from '../../api'
import { useDictionary } from '../../lib/i18n'
import type { McpResourceServer } from '../../types'
import { adminMcpResourceServersDictionary } from './AdminMcpResourceServersPage.i18n'

export function listURL(): string {
  return tenantURL('/admin/mcp-resource-servers')
}

// detailURL は接続先の画面で、割当と実行の確認を行う (REQ-OAUTH2-119)。
export function detailURL(resourceServerID: string): string {
  return tenantURL(`/admin/mcp-resource-servers/${encodeURIComponent(resourceServerID)}`)
}

export function editURL(resourceServerID: string): string {
  return tenantURL(`/admin/mcp-resource-servers/${encodeURIComponent(resourceServerID)}/edit`)
}

export function newURL(): string {
  return tenantURL('/admin/mcp-resource-servers/new')
}

export function gatewayListURL(): string {
  return tenantURL('/admin/mcp-gateways')
}

export function gatewayDetailURL(gatewayID: string): string {
  return tenantURL(`/admin/mcp-gateways/${encodeURIComponent(gatewayID)}`)
}

/** 発行者の URL。マネージド型の公開 URL は `{issuer}/mcp/{公開パス}` である。 */
export function issuerURL(): string {
  return new URL(tenantURL(''), window.location.origin).toString().replace(/\/$/, '')
}

export function McpResourceServerStatus({ state }: { state: McpResourceServer['state'] }) {
  const t = useDictionary(adminMcpResourceServersDictionary)
  return (
    <span
      className={
        state === 'active'
          ? 'rounded-full bg-emerald-50 px-2 py-0.5 text-[0.68rem] font-bold text-emerald-700'
          : 'rounded-full bg-slate-100 px-2 py-0.5 text-[0.68rem] font-bold text-slate-500'
      }
    >
      {state === 'active' ? t.statusActive : t.statusDisabled}
    </span>
  )
}
