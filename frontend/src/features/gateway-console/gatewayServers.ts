import { AuthenticationAPIError, tenantURL } from '../../api'
import type {
  McpGateway,
  McpGatewayAggregation,
  McpGatewayUpstream,
  McpResourceServer,
  UpstreamOAuthConnector,
} from '../../types'
import type { Dictionary } from './relayForm'

// RelayedServer は中継する MCP サーバー、つまり接続先とマネージド型の Gateway の上流の組である。
export type RelayedServer = {
  id: string
  name: string
  // scopes は接続先の登録のスコープである。
  scopes: string[]
  gateway: McpGateway
  upstream: McpGateway['upstreams'][number]
  // aggregations は、この MCP サーバーを載せる集約の公開パスである。
  aggregations: string[]
}

export function relayedServers(
  gateways: McpGateway[],
  servers: McpResourceServer[],
): RelayedServer[] {
  const registered = new Map(servers.map((server) => [server.id, server]))
  return managedGateways(gateways).flatMap((gateway) =>
    gateway.upstreams.map((upstream) => ({
      id: upstream.resource_server_id,
      name: registered.get(upstream.resource_server_id)?.name ?? upstream.path,
      scopes: registered.get(upstream.resource_server_id)?.scopes ?? [],
      gateway,
      upstream,
      aggregations: gateway.aggregations
        .filter((item) => item.members.some((member) => member.upstream_path === upstream.path))
        .map((item) => item.path),
    })),
  )
}

export function managedGateways(gateways: McpGateway[]): McpGateway[] {
  return gateways.filter((gateway) => gateway.hosting === 'managed')
}

/** 中継する MCP サーバーを消すと、どの上流からも使われなくなる外部サービスを返す (REQ-UPSTREAMOAUTH-019)。 */
export function unusedConnector(
  target: RelayedServer,
  gateways: McpGateway[],
  connectors: UpstreamOAuthConnector[],
): UpstreamOAuthConnector | undefined {
  const id = target.upstream.connector_id
  if (!id) return undefined
  const uses = gateways
    .flatMap((gateway) => gateway.upstreams)
    .filter((upstream) => upstream.connector_id === id)
  return uses.length === 1 ? connectors.find((item) => item.id === id) : undefined
}

// 応答だけが持つ resource を除き、保存の入力へ戻す。
export function upstreamsInput(gateway: McpGateway): McpGatewayUpstream[] {
  return gateway.upstreams.map(({ resource: _resource, ...upstream }) => upstream)
}

export function aggregationsInput(gateway: McpGateway): McpGatewayAggregation[] {
  return gateway.aggregations.map(({ resource: _resource, ...aggregation }) => aggregation)
}

/** 外部サービスの OAuth クライアントに登録する戻り先。外部サービスごとに異なる (REQ-UPSTREAMOAUTH-005)。 */
export function redirectURL(connectorID: string): string {
  const path = tenantURL(`/api/upstream-oauth/v1/callback/${encodeURIComponent(connectorID)}`)
  return new URL(path, window.location.origin).toString()
}

export function serverErrorMessage(cause: unknown, t: Dictionary, fallback: string): string {
  if (!(cause instanceof AuthenticationAPIError)) return fallback
  const messages: Record<string, string> = {
    connector_conflict: t.serviceConflict,
    authorization_server_changed: t.authorizationServerChanged,
    client_registration_failed: t.clientRegistrationFailed,
  }
  return messages[cause.code ?? ''] ?? cause.message
}
