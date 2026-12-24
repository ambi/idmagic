import { screen } from '@testing-library/react'
import { expect, test } from 'bun:test'
import { renderWithRouter } from '../../test/renderWithRouter'
import type { McpResourceServer } from '../../types'
import { adminMcpResourceServersDictionary } from './AdminMcpResourceServersPage.i18n'
import { McpConnectionGuide } from './McpConnectionGuide'

//spec:covers REQ-OAUTH2-100: 本人の連携が必要な構成だけに、本人向けの入口とコネクタを示す。
test('managed vault guide points users to their own connections', async () => {
  const t = adminMcpResourceServersDictionary.en
  const server: McpResourceServer = {
    id: 's1',
    tenant_id: 'example',
    name: 'Documents',
    resource: 'https://idmagic.example/realms/example/mcp/s1',
    scopes: ['read'],
    state: 'active',
    created_at: '2026-11-29T00:00:00Z',
    updated_at: '2026-11-29T00:00:00Z',
    gateway_id: 'gw',
    gateway_hosting: 'managed',
    hosting: {
      upstream_url: 'https://upstream.example/mcp',
      authentication: 'upstream_oauth',
      connector_id: 'documents-connector',
    },
  }
  await renderWithRouter(<McpConnectionGuide server={server} />)
  expect(screen.getByRole('link', { name: t.connectionServices }).getAttribute('href')).toMatch(
    /\/account\/connections$/,
  )
  expect(screen.getByText(`${t.connectorLabel}: documents-connector`)).toBeInTheDocument()
  expect(screen.getByText(server.resource)).toBeInTheDocument()
  expect(screen.queryByText(server.hosting!.upstream_url)).toBeNull()
  for (const text of [
    t.connectionTools,
    t.connectionProtocol,
    t.connectionUnsupported,
    t.connectionCredentials,
  ]) {
    expect(screen.getByText(text)).toBeInTheDocument()
  }
  expect(screen.getByRole('link', { name: t.openInGateway })).toHaveAttribute(
    'href',
    '/gateway/servers/s1',
  )
})

//spec:covers REQ-OAUTH2-100: 割当の手順から、Agent と本人や Group へ割り当てる接続先の利用割当の画面へ案内する。
test('links the assignment step to the connection assignments page', async () => {
  const t = adminMcpResourceServersDictionary.en
  const server: McpResourceServer = {
    id: 's 3',
    tenant_id: 'example',
    name: 'Documents',
    resource: 'https://idmagic.example/realms/example/mcp/s3',
    scopes: ['read'],
    state: 'active',
    created_at: '2026-12-07T00:00:00Z',
    updated_at: '2026-12-07T00:00:00Z',
    hosting: { upstream_url: 'https://upstream.example/mcp', authentication: 'token_exchange' },
  }
  await renderWithRouter(<McpConnectionGuide server={server} />)
  expect(screen.getByRole('link', { name: t.accessTitle }).getAttribute('href')).toMatch(
    /\/admin\/mcp-resource-servers\/s%203$/,
  )
})

//spec:covers REQ-OAUTH2-102: セルフホスト型でも、Gateway の公開 URL と proxy のモードでだけ働く条件を配る値として示す。
test('guides self-hosted connections with the gateway URL and proxy conditions', async () => {
  const t = adminMcpResourceServersDictionary.en
  const server: McpResourceServer = {
    id: 's2',
    tenant_id: 'example',
    name: 'Documents',
    resource: 'https://docs-mcp.example/',
    scopes: ['mcp'],
    client_id: 'gateway-evaluator',
    gateway_id: 'gw',
    gateway_hosting: 'self_hosted',
    state: 'active',
    created_at: '2026-11-30T00:00:00Z',
    updated_at: '2026-11-30T00:00:00Z',
  }
  await renderWithRouter(<McpConnectionGuide server={server} />)
  expect(screen.getByRole('region', { name: t.connectionGuide })).toBeInTheDocument()
  expect(screen.getByText(server.resource)).toBeInTheDocument()
  expect(screen.getByText(t.selfHostedConnectionURL)).toBeInTheDocument()
  expect(screen.getByText(t.selfHostedConnectionModes)).toBeInTheDocument()
  expect(screen.getByText(t.connectionCredentials)).toBeInTheDocument()
  expect(screen.queryByText('gateway-evaluator')).toBeNull()
})

//spec:covers REQ-OAUTH2-100: 集約では、集約と、載せた MCP サーバーの両方に割当が要ることを示す。
test('tells that an aggregation and its servers both need assignments', async () => {
  const t = adminMcpResourceServersDictionary.en
  const server: McpResourceServer = {
    id: 'all',
    tenant_id: 'example',
    name: 'All',
    resource: 'https://idmagic.example/realms/example/mcp/all',
    scopes: [],
    state: 'active',
    created_at: '',
    updated_at: '',
    gateway_id: 'gw',
    gateway_hosting: 'managed',
    gateway_aggregation: true,
  }
  await renderWithRouter(<McpConnectionGuide server={server} inGatewayConsole />)
  expect(screen.getByText(t.connectionAggregation, { exact: false })).toBeInTheDocument()
  expect(screen.queryByRole('link', { name: t.openInGateway })).toBeNull()
})
