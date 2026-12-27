import type { McpResourceServerResponse } from '../../types'
import { fireEvent, screen, within } from '@testing-library/react'
import { describe, expect, it } from 'bun:test'
import { chooseDisplayLanguage } from '../../test/displayLanguage'
import { renderWithRouter as renderWithRouterBase } from '../../test/renderWithRouter'
import { adminMcpResourceServersDictionary } from './AdminMcpResourceServersPage.i18n'
import { AdminMcpResourceServersPage } from './AdminMcpResourceServersPage'

const resourceServer: McpResourceServerResponse = {
  tenant_id: 'tenant-1',
  id: 'resource-server-1',
  resource: 'https://mcp.example.com',
  name: 'Example MCP',
  scopes: ['docs.read', 'docs.write'],
  state: 'active',
  access_token_ttl_seconds: 300,
  dpop_bound_access_tokens_required: false,
  created_at: '2026-07-20T00:00:00Z',
  updated_at: '2026-07-20T00:00:00Z',
}

const renderWithRouter = (ui: Parameters<typeof renderWithRouterBase>[0]) =>
  renderWithRouterBase(ui, { locale: 'ja' })

describe('AdminMcpResourceServersPage', () => {
  it('renders the resource in English by default', async () => {
    await renderWithRouterBase(
      <AdminMcpResourceServersPage csrfToken="csrf" resourceServers={[resourceServer]} />,
    )
    expect(
      screen.getByRole('heading', { name: adminMcpResourceServersDictionary.en.pageTitle }),
    ).toBeInTheDocument()
    expect(
      screen.getByRole('button', {
        name: adminMcpResourceServersDictionary.en.registerResourceServer,
      }),
    ).toBeInTheDocument()
    expect(within(screen.getByRole('table')).getByText(resourceServer.resource)).toBeInTheDocument()
  })

  it('renders in Japanese when explicitly selected', async () => {
    await renderWithRouter(
      <AdminMcpResourceServersPage csrfToken="csrf" resourceServers={[resourceServer]} />,
    )
    expect(
      screen.getByRole('heading', { name: adminMcpResourceServersDictionary.ja.pageTitle }),
    ).toBeInTheDocument()
    expect(
      screen.getByRole('button', {
        name: adminMcpResourceServersDictionary.ja.registerResourceServer,
      }),
    ).toBeInTheDocument()
  })

  it('shows an empty state when no resource servers are registered', async () => {
    await renderWithRouterBase(
      <AdminMcpResourceServersPage csrfToken="csrf" resourceServers={[]} />,
    )
    expect(screen.getByText(adminMcpResourceServersDictionary.en.emptyNotice)).toBeInTheDocument()
  })

  it('links "register resource server" to the dedicated create route instead of an inline form', async () => {
    await renderWithRouterBase(
      <AdminMcpResourceServersPage csrfToken="csrf" resourceServers={[resourceServer]} />,
    )
    expect(
      screen.getByRole('button', {
        name: adminMcpResourceServersDictionary.en.registerResourceServer,
      }),
    ).toHaveAttribute('href', '/admin/mcp-resource-servers/new')
  })
})

const servers: McpResourceServerResponse[] = [
  {
    tenant_id: 'default',
    created_at: '',
    updated_at: '',
    id: 'one',
    name: 'Documents',
    resource: 'https://docs.example/mcp',
    state: 'active',
    access_token_ttl_seconds: 300,
    dpop_bound_access_tokens_required: false,
    scopes: ['docs'],
    client_id: 'docs-client',
  },
  {
    tenant_id: 'default',
    created_at: '',
    updated_at: '',
    id: 'two',
    name: 'Archive',
    resource: 'https://archive.example/mcp',
    state: 'disabled',
    access_token_ttl_seconds: 300,
    dpop_bound_access_tokens_required: false,
    scopes: ['archive'],
    client_id: 'archive-client',
  },
]

describe('AdminMcpResourceServersPage', () => {
  it('selects a server in the table and shows its actions', async () => {
    await renderWithRouterBase(
      <AdminMcpResourceServersPage csrfToken="csrf" resourceServers={servers} />,
    )
    const table = screen.getByRole('table')
    const row = within(table).getByRole('row', { name: /Documents/ })
    expect(row).toHaveTextContent('Active')
    expect(screen.queryByText('docs-client')).toBeNull()
    fireEvent.click(within(table).getByRole('button', { name: 'Show details for Archive' }))
    expect(screen.queryByText('archive-client')).toBeNull()
    expect(screen.queryByText('docs-client')).toBeNull()
    for (const [name, href] of [
      ['Details', '/admin/mcp-resource-servers/two'],
      ['Edit', '/admin/mcp-resource-servers/two/edit'],
    ] as const) {
      expect(screen.getByRole('button', { name })).toHaveAttribute('href', href)
    }
    expect(screen.getByRole('button', { name: 'Delete' })).toBeInTheDocument()
    await chooseDisplayLanguage('ja')
    expect(within(table).getByText('有効')).toBeInTheDocument()
    expect(within(table).getByText('無効')).toBeInTheDocument()
  })

  it('explains how to add the first server', async () => {
    await renderWithRouterBase(
      <AdminMcpResourceServersPage csrfToken="csrf" resourceServers={[]} />,
    )
    expect(screen.getByText(adminMcpResourceServersDictionary.en.emptyHelp)).toBeInTheDocument()
  })
})
