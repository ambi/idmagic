import { afterEach, beforeEach, expect, it } from 'bun:test'
import { restoreGlobals, stubGlobal } from '../test/globals'
import { pageTitle } from '../routes/-page'
import { gatewayNavItems, gatewayNavPageLabels, gatewayURLOf, issuerURL } from './gatewayNav'
import type { McpResourceServer } from '../types'

const originalLocation = window.location

beforeEach(() => {
  stubGlobal('location', {
    ...originalLocation,
    origin: 'https://idmagic.example',
    pathname: '/realms/test/gateway/servers',
  })
})
afterEach(() => restoreGlobals())

//spec:covers REQ-FRONTEND-011: ゲートウェイ コンソールは、MCP サーバー、集約、自分で運用するゲートウェイの三つの項目を持つ。
it('has three areas', () => {
  expect(gatewayNavItems('servers').map((item) => [item.label, item.href, item.active])).toEqual([
    ['MCP サーバー', '/realms/test/gateway/servers', true],
    ['集約', '/realms/test/gateway/aggregations', false],
    ['自分で運用するゲートウェイ', '/realms/test/gateway/self-hosted', false],
  ])
  for (const locale of ['ja', 'en'] as const) {
    for (const [kind, label] of Object.entries(gatewayNavPageLabels(locale))) {
      expect(pageTitle(kind, locale).split(' | ')[0]).toBe(label)
    }
  }
})

it('finds the page that owns a server', () => {
  const server = { id: 'rs' } as McpResourceServer
  const relayed: McpResourceServer = { ...server, gateway_id: 'gw', gateway_hosting: 'managed' }
  expect(gatewayURLOf(server)).toBeUndefined()
  expect(gatewayURLOf(relayed)).toBe('/realms/test/gateway/servers/rs')
  expect(gatewayURLOf({ ...relayed, gateway_aggregation: true })).toBe(
    '/realms/test/gateway/aggregations/rs',
  )
  expect(gatewayURLOf({ ...relayed, gateway_hosting: 'self_hosted' })).toBe(
    '/realms/test/gateway/self-hosted/gw',
  )
  expect(issuerURL()).toBe('https://idmagic.example/realms/test')
})
