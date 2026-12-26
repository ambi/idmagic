import { afterEach, beforeEach, expect, test } from 'bun:test'
import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import type { Connection, Connector, Discovery, Session, SettingsDocument } from './api'
import { App } from './app'
import { LocaleProvider } from './lib/i18n'

const base = '/t/acme/admin'
const session: Session = {
  tenant: 'acme',
  csrf: 'csrf-value',
  features: { audience: false, approval: false, agent: false, downstream: false },
  mcp_base_url: 'http://localhost:3000/t/acme/mcp/',
  connections_url: 'http://localhost:3000/t/acme/connections',
}
const connector: Connector = {
  id: 'c1',
  version: 3,
  name: 'Discovered',
  status: 'active',
  authorization_endpoint: 'https://as.example.com/authorize',
  token_endpoint: 'https://as.example.com/token',
  revocation_endpoint: '',
  client_id: 'client',
  token_endpoint_auth_method: 'none',
  allowed_scopes: ['read'],
  registration_method: 'dynamic',
  issuer: 'https://as.example.com',
}

type Reply = { status?: number; body?: unknown }
type Call = { method: string; path: string; body: unknown; csrf: string | null }

let saved: SettingsDocument
let calls: Call[]
/** replies は、既定の応答の代わりに返すものである。 */
let replies: Record<string, () => Reply | Promise<Reply>>
const platformFetch = globalThis.fetch

beforeEach(() => {
  localStorage.setItem('mcp-gateway-locale', 'en')
  calls = []
  replies = {}
  saved = {
    version: 7,
    settings: {
      upstreams: [
        { path: 'docs', upstream: 'https://docs.example.com/mcp', scopes: ['docs.read'] },
        { path: 'mail', upstream: 'https://mail.example.com/mcp', scopes: [] },
      ],
      aggregations: [],
    },
  }
  const connections: Connection[] = [
    { user_id: 'u1', subject: 'alice', connectors: ['Discovered'], last_used_at: null },
  ]
  globalThis.fetch = Object.assign(
    async (input: RequestInfo | URL, init?: RequestInit) => {
      const path = String(input).slice(`${base}/api/`.length)
      const method = init?.method ?? 'GET'
      const body = init?.body ? JSON.parse(String(init.body)) : undefined
      calls.push({ method, path, body, csrf: new Headers(init?.headers).get('X-CSRF-Token') })
      const defaults: Record<string, Reply> = {
        'GET session': { body: session },
        'GET settings': { body: saved },
        'GET connectors': { body: { connectors: [connector] } },
        'GET connections': { body: { connections } },
      }
      const key = `${method} ${path}`
      const reply = (await replies[key]?.()) ?? defaults[key] ?? { status: 404, body: {} }
      return new Response(reply.status === 204 ? null : JSON.stringify(reply.body), {
        status: reply.status ?? 200,
      })
    },
    { preconnect: platformFetch.preconnect },
  )
})

afterEach(() => {
  globalThis.fetch = platformFetch
})

async function open(path: string, heading: string) {
  history.replaceState(null, '', `${base}/${path}`)
  render(
    <LocaleProvider>
      <App base={base} />
    </LocaleProvider>,
  )
  await screen.findByRole('heading', { level: 1, name: heading })
}

const press = (name: string) => fireEvent.click(screen.getByRole('button', { name }))
const change = (label: string, value: string) =>
  fireEvent.change(screen.getByLabelText(label), { target: { value } })

test('読んだ版とほかの設定を保って、変更だけを保存する', async () => {
  await open('servers/docs/edit', 'Edit the MCP server')
  replies['PUT settings'] = () => ({ body: saved })
  change('Destination URL', 'https://new.example.com/mcp')
  press('Save')
  await screen.findByRole('heading', { level: 1, name: 'docs' })
  const put = calls.find((call) => call.method === 'PUT')
  expect(put?.csrf).toBe('csrf-value')
  expect(put?.body).toEqual({
    version: 7,
    settings: {
      upstreams: [
        { path: 'docs', upstream: 'https://new.example.com/mcp', scopes: ['docs.read'] },
        saved.settings.upstreams[1],
      ],
      aggregations: [],
    },
  })
  expect(location.pathname).toBe(`${base}/servers/docs`)
  await screen.findByText('Saved.')
})

test('競合した保存は、入力を残して理由を示す', async () => {
  await open('servers/docs/edit', 'Edit the MCP server')
  replies['PUT settings'] = () => ({ status: 409, body: { error: { code: 'conflict' } } })
  change('Name', 'handbook')
  press('Save')
  expect(
    (await screen.findByText(/Another change was saved first/)).closest('[role=alert]'),
  ).toBeTruthy()
  expect((screen.getByLabelText('Name') as HTMLInputElement).value).toBe('handbook')
})

test('保存の間はボタンを止め、二重に送らない', async () => {
  await open('servers/docs/edit', 'Edit the MCP server')
  const answer = Promise.withResolvers<Reply>()
  replies['PUT settings'] = () => answer.promise
  const save = screen.getByRole('button', { name: 'Save' }) as HTMLButtonElement
  fireEvent.click(save)
  await waitFor(() => expect(save.disabled).toBe(true))
  fireEvent.submit(save.closest('form') as HTMLFormElement)
  await act(async () => answer.resolve({ body: saved }))
  await screen.findByRole('heading', { level: 1, name: 'docs' })
  expect(calls.filter((call) => call.method === 'PUT')).toHaveLength(1)
})

test('使用中の OAuth クライアントは、使っている MCP サーバーを示して削除しない', async () => {
  await open('oauth-clients/c1', 'Discovered')
  replies['DELETE connectors/c1'] = () => ({
    status: 409,
    body: { error: { code: 'connector_in_use', paths: ['docs', 'mail'] } },
  })
  press('Delete')
  const dialog = await screen.findByRole('dialog')
  fireEvent.click(within(dialog).getByRole('button', { name: 'Delete' }))
  await within(dialog).findByText('These MCP servers use the OAuth client: docs, mail')
})

test('検出した認可サーバーと、自動で登録したクライアントを変えさせない', async () => {
  await open('oauth-clients/c1/edit', 'Edit the OAuth client')
  for (const label of ['Client ID', 'Issuer', 'Authorization endpoint', 'Token endpoint'])
    expect((screen.getByLabelText(label) as HTMLInputElement).readOnly).toBe(true)
  expect(screen.queryByLabelText('Client secret')).toBeNull()
  replies['PUT connectors/c1'] = () => ({ body: connector })
  change('Scopes', 'read write')
  press('Save')
  await waitFor(() => expect(calls.some((call) => call.method === 'PUT')).toBe(true))
  expect(calls.find((call) => call.method === 'PUT')?.body).toMatchObject({
    version: 3,
    allowed_scopes: ['read', 'write'],
    token_endpoint_auth_method: 'none',
  })
})

test('検出した認可サーバーを確かめてから登録する', async () => {
  await open('oauth-clients/-new', 'Add an OAuth client')
  replies['POST discoveries'] = () => ({
    body: {
      authentication: 'upstream_oauth',
      authorization_server: {
        issuer: 'https://as.example.com',
        resource: 'https://mcp.example.com/mcp',
        authorization_endpoint: 'https://as.example.com/authorize',
        token_endpoint: 'https://as.example.com/token',
        scopes: ['read'],
        registration_method: 'dynamic',
      },
    } satisfies Discovery,
  })
  replies['POST connectors/discovered'] = () => ({ status: 201, body: connector })
  change('MCP server URL of the external service', 'https://mcp.example.com/mcp')
  press('Discover')
  await screen.findByRole('heading', { level: 1, name: 'Confirm the authorization server' })
  press('Add')
  await screen.findByRole('heading', { level: 1, name: 'Discovered' })
  expect(calls.find((call) => call.path === 'connectors/discovered')?.body).toEqual({
    name: 'mcp.example.com',
    upstream: 'https://mcp.example.com/mcp',
    issuer: 'https://as.example.com',
    allowed_scopes: ['read'],
  })
})

test('接続済みアカウントを、ユーザーごとにすべて削除する', async () => {
  await open('connected-accounts', 'Connected accounts')
  replies['DELETE connections/u1'] = () => ({ status: 204 })
  press('Delete all')
  const dialog = await screen.findByRole('dialog')
  fireEvent.click(within(dialog).getByRole('button', { name: 'Delete' }))
  await screen.findByText('Deleted alice.')
  expect(calls.some((call) => call.method === 'DELETE')).toBe(true)
})

test('読み込みに失敗した画面を、やり直せる', async () => {
  replies['GET settings'] = () => ({ status: 503, body: { error: { code: 'unavailable' } } })
  await open('servers', 'The screen could not be shown')
  delete replies['GET settings']
  press('Try again')
  await screen.findByRole('heading', { level: 1, name: 'MCP servers' })
})

test('先に始めた読み込みが後から終わっても、新しい画面を置き換えない', async () => {
  await open('servers', 'MCP servers')
  const slow = Promise.withResolvers<Reply>()
  replies['GET settings'] = () => slow.promise
  const navigation = screen.getByRole('navigation', { name: 'Administration' })
  fireEvent.click(within(navigation).getByText('Virtual MCP servers'))
  delete replies['GET settings']
  fireEvent.click(within(navigation).getByText('OAuth clients'))
  await screen.findByRole('heading', { level: 1, name: 'OAuth clients' })
  await act(async () => slow.resolve({ body: saved }))
  expect(screen.getByRole('heading', { level: 1 }).textContent).toBe('OAuth clients')
})
