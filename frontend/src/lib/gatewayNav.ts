import { IconPlugConnected, IconServer, IconStack2 } from '@tabler/icons-react'
import { tenantURL } from '../api'
import { shellDictionary } from '../components/shell.i18n'
import type { McpResourceServer } from '../types'
import type { Locale } from './i18n'

// ゲートウェイ コンソールは、IdMagic の Gateway を使う管理者だけが開く、管理コンソールと別の管理領域である
// (REQ-FRONTEND-011)。
export type GatewayNavKey = 'servers' | 'aggregations' | 'self-hosted'

type ShellText = (typeof shellDictionary)[Locale]

const entries: readonly {
  key: GatewayNavKey
  label: (t: ShellText) => string
  icon: typeof IconServer
}[] = [
  { key: 'servers', label: (t) => t.mcpServers, icon: IconPlugConnected },
  { key: 'aggregations', label: (t) => t.gatewayAggregations, icon: IconStack2 },
  { key: 'self-hosted', label: (t) => t.selfHostedGateways, icon: IconServer },
]

export function gatewayNavItems(active: GatewayNavKey, locale: Locale = 'ja') {
  const t = shellDictionary[locale]
  return entries.map((entry) => ({
    key: entry.key,
    label: entry.label(t),
    icon: entry.icon,
    href: gatewayURL(entry.key),
    active: entry.key === active,
  }))
}

// gatewayNavPageLabels はメニューの各項目が移る画面の kind と、その項目名の対応である。
export function gatewayNavPageLabels(locale: Locale): Record<string, string> {
  const t = shellDictionary[locale]
  return Object.fromEntries(entries.map((entry) => [`gateway-${entry.key}`, entry.label(t)]))
}

/** ゲートウェイ コンソールの一覧か、その一件の URL。 */
export function gatewayURL(section: GatewayNavKey, id?: string): string {
  return tenantURL(`/gateway/${section}${id === undefined ? '' : `/${encodeURIComponent(id)}`}`)
}

/** 接続先を中継する Gateway の画面の URL。Gateway を使わない接続先では undefined を返す。 */
export function gatewayURLOf(server: McpResourceServer): string | undefined {
  if (!server.gateway_id) return undefined
  if (server.gateway_hosting === 'self_hosted') return gatewayURL('self-hosted', server.gateway_id)
  return gatewayURL(server.gateway_aggregation ? 'aggregations' : 'servers', server.id)
}

/** テナントの正規 issuer の URL。マネージド型の公開 URL は `{issuer}/mcp/{公開パス}` である。 */
export function issuerURL(): string {
  return new URL(tenantURL(''), window.location.origin).toString().replace(/\/$/, '')
}
