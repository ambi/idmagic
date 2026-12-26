import { afterAll, afterEach, beforeAll, expect, test } from 'bun:test'
import { type Gateway, startGateway } from './gateway'
import { openScreen, type Screen } from './screen'

// 一つの管理者が続けて操作する流れとして、画面とサーバーの状態を次のテストへ引き継ぐ。
let gateway: Gateway
let screen: Screen

beforeAll(async () => {
  gateway = await startGateway()
  screen = await openScreen()
}, 180_000)

afterAll(async () => {
  screen?.view.close()
  await gateway?.stop()
}, 30_000)

afterEach(() => {
  expect(screen.violations).toEqual([])
})

const openapi = JSON.stringify({
  openapi: '3.1.0',
  info: { title: 'Orders', version: '1' },
  servers: [{ url: 'https://api.example.com' }],
  paths: {
    '/orders': {
      get: {
        operationId: 'orders.list',
        summary: 'List orders',
        responses: { 200: { description: 'OK' } },
      },
      post: { operationId: 'orders.create', responses: { 200: { description: 'OK' } } },
    },
  },
})

//spec:covers REQ-MCPGATEWAY-028, REQ-MCPGATEWAY-041: ログインしていない管理者が登録の画面の URL を開くと、ログインの後に同じ画面へ戻る。
test('signs the administrator in and returns to the requested screen', async () => {
  await screen.open(`${gateway.admin}/servers/-new`)
  await screen.heading('Add an MCP server')
  expect(await screen.path()).toBe('/t/acme/admin/servers/-new')
  await screen.see('Tenant: acme')
}, 60_000)

test('registers an MCP server with a policy for a fetched tool', async () => {
  await screen.fill('Name', 'docs')
  await screen.fill('Destination URL', gateway.mcpServer)
  await screen.fill('Scopes', 'docs.read docs.write')
  await screen.press('Get the tools')
  await screen.see('Added 2 tools.', 'Read a document', 'Destructive')
  await screen.check('docs.read', 'Read a document')
  await screen.press('Add')
  await screen.heading('docs')
  await screen.see('Added the MCP server.', gateway.mcpServer, 'docs.read')
  expect(await screen.path()).toBe('/t/acme/admin/servers/docs')
}, 60_000)

test('edits the MCP server and shows the saved values after a reload', async () => {
  await screen.press('Edit')
  await screen.heading('Edit the MCP server')
  await screen.fill('Name', 'handbook')
  await screen.press('Save')
  await screen.heading('handbook')
  await screen.see('Saved.')
  await screen.open(`${gateway.admin}/servers/handbook/edit`)
  await screen.heading('Edit the MCP server')
  expect(await screen.value('Scopes')).toBe('docs.read docs.write')
}, 60_000)

test('explains why the gateway refused the settings and keeps the input', async () => {
  await screen.press('Conditions, approval and limits')
  await screen.fill('Deny when', 'arguments.')
  await screen.press('Save')
  await screen.see('The input was not saved: ')
  expect(await screen.value('Deny when')).toBe('arguments.')
}, 60_000)

test('registers an OAuth client and updates it', async () => {
  await screen.press('OAuth clients')
  await screen.heading('OAuth clients')
  await screen.press('Add an OAuth client')
  await screen.check('Enter the values')
  await screen.press('GitHub')
  await screen.fill('Client ID', 'github-client')
  await screen.fill('Client secret', 'github-secret')
  await screen.press('Add')
  await screen.heading('GitHub')
  await screen.see('Active', '/callback')
  await screen.press('Edit')
  await screen.heading('Edit the OAuth client')
  await screen.fill('Name', 'GitHub (read)')
  await screen.choose('Status', 'Disabled')
  await screen.press('Save')
  await screen.heading('GitHub (read)')
  await screen.see('Saved.', 'Disabled')
}, 60_000)

test('publishes an operation of a REST API that uses the OAuth client', async () => {
  await screen.open(`${gateway.admin}/servers/-new`)
  await screen.check('REST API')
  await screen.press('Paste or edit the document')
  await screen.fill('OpenAPI document (JSON)', openapi)
  await screen.see('GET /orders', 'POST /orders')
  expect(await screen.value('Name')).toBe('orders')
  expect(await screen.value('REST API base URL')).toBe('https://api.example.com')
  await screen.check('orders.list')
  await screen.choose('OAuth client', 'GitHub (read)')
  await screen.press('Add')
  await screen.heading('orders')
  await screen.see('List orders', 'orders_list', 'GitHub (read)')
}, 60_000)

test('combines the tools of an MCP server in a virtual MCP server', async () => {
  await screen.press('Virtual MCP servers')
  await screen.press('Add a virtual MCP server')
  await screen.fill('Name', 'all')
  await screen.check('handbook')
  await screen.check('Selected tools')
  await screen.press('Get the tools')
  // read はポリシーから分かるが、write は取得して初めて並ぶ。
  await screen.see('write')
  await screen.check('read')
  await screen.press('Add')
  await screen.heading('all')
  await screen.see('Added the virtual MCP server.', 'handbook', 'read')
  await screen.press('Delete')
  await screen.see('The MCP servers in it stay.')
  await screen.press('Delete')
  await screen.see('Deleted all.', 'No virtual MCP servers yet.')
}, 60_000)

test('deletes an MCP server after a confirmation', async () => {
  await screen.press('MCP servers')
  await screen.press('orders')
  await screen.see('https://api.example.com')
  await screen.press('Delete')
  await screen.see('This cannot be undone.')
  await screen.press('Cancel')
  await screen.press('Delete')
  await screen.see('This cannot be undone.')
  await screen.press('Delete')
  await screen.see('Deleted orders.')
  await screen.open(`${gateway.admin}/servers/orders`)
  await screen.heading('Not found')
}, 60_000)

test('switches the language and keeps it after a reload', async () => {
  await screen.press('日本語')
  await screen.heading('見つかりません')
  await screen.open(`${gateway.admin}/connected-accounts`)
  await screen.heading('接続済みアカウント')
  expect(await screen.view.evaluate<string>('document.documentElement.lang')).toBe('ja')
  await screen.press('English')
  await screen.heading('Connected accounts')
}, 60_000)

test('signs the administrator out', async () => {
  await screen.press('Sign out')
  await screen.heading('You have signed out')
  const session = `fetch('/t/acme/admin/api/session').then((response) => response.status)`
  expect(await screen.view.evaluate<number>(session)).toBe(401)
}, 60_000)

test('serves the screen with the strict content security policy, and detects a violation', async () => {
  const response = await fetch(gateway.admin, { redirect: 'manual' })
  expect(response.headers.get('Content-Security-Policy')).toBe(
    "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'",
  )
  // 違反の記録が動いていなければ、ほかのテストの「違反がない」は何も示さない。
  await screen.view.evaluate(`document.head.append(document.createElement('style'))`)
  await screen.view.evaluate(`document.querySelector('head style').append('p { color: red }')`)
  await screen.see('You have signed out')
  expect(screen.violations.splice(0)).not.toEqual([])
}, 60_000)
