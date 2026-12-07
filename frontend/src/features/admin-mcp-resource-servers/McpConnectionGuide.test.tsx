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
    hosting: {
      upstream_url: 'https://upstream.example/mcp',
      authentication: 'token_vault',
      connector_id: 'documents-connector',
    },
  }
  await renderWithRouter(<McpConnectionGuide server={server} />)
  expect(screen.getByRole('link', { name: t.connectionServices }).getAttribute('href')).toMatch(
    /\/account\/connections$/,
  )
  expect(screen.getByText(`${t.connectorID}: documents-connector`)).toBeInTheDocument()
  expect(screen.getByText(server.resource)).toBeInTheDocument()
  expect(screen.queryByText(server.hosting!.upstream_url)).toBeNull()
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
    /\/admin\/mcp-resource-servers\/s%203\/access$/,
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
