import { screen } from '@testing-library/react'
import { expect, test } from 'bun:test'
import { renderWithRouter } from '../../test/renderWithRouter'
import type { McpResourceServer } from '../../types'
import { adminMcpResourceServersDictionary } from './AdminMcpResourceServersPage.i18n'
import { McpConnectionGuide } from './McpConnectionGuide'

//spec:covers REQ-OAUTH2-119: 接続する URL と割当の画面への案内を示し、ゲートウェイのクライアントは示さない。
test('shows the URL to connect to and links to the assignments', async () => {
  const t = adminMcpResourceServersDictionary.en
  const server: McpResourceServer = {
    id: 's 3',
    tenant_id: 'example',
    name: 'Documents',
    resource: 'https://docs-mcp.example/',
    scopes: ['read'],
    client_id: 'gateway-client',
    state: 'active',
    created_at: '2026-12-07T00:00:00Z',
    updated_at: '2026-12-07T00:00:00Z',
  }
  await renderWithRouter(<McpConnectionGuide server={server} />)
  expect(screen.getByText(server.resource)).toBeInTheDocument()
  expect(screen.getByRole('link', { name: t.accessTitle }).getAttribute('href')).toMatch(
    /\/admin\/mcp-resource-servers\/s%203$/,
  )
  expect(screen.queryByText('gateway-client')).toBeNull()
})
