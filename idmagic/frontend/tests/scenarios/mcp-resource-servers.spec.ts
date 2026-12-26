import { expect, test } from 'bun:test'
import { adminMcpResourceServersDictionary } from '../../src/features/admin-mcp-resource-servers/AdminMcpResourceServersPage.i18n'
import { mcpAssignmentsDictionary } from '../../src/features/mcp-assignments/mcpAssignments.i18n'
import { assignServer, connectionPath } from './mcp-connection'
import {
  clickButtonByText,
  demo,
  navigateAndLogin,
  openPage,
  setInputValue,
  uiOrigin,
  waitForPage,
  waitForText,
  type Page,
} from './fixtures'

const t = adminMcpResourceServersDictionary.en

// openServerForm は登録画面を開き、名前と URL を入れる。
async function openServerForm(view: Page, name: string) {
  await view.navigate(`${uiOrigin}/realms/default/admin/mcp-resource-servers/new`)
  await waitForPage(view, 'admin-mcp-resource-server-create')
  await setInputValue(view, '#name', name)
  await setInputValue(view, '#resource', `https://${name}.example/mcp`)
}

//spec:covers REQ-OAUTH2-143: 承認と交換を行うクライアントと交換先を編集画面で保存し、読み戻して解除できる。
test('administrator sets and clears the exchange client and destination of a server', async () => {
  const view = await openPage()
  try {
    await navigateAndLogin(
      view,
      '/realms/default/admin/mcp-resource-servers',
      'admin-mcp-resource-servers',
    )
    const clientID = await view.evaluate<string>(`(async () => {
      const api = await import('/src/api.ts')
      const account = await api.request('/api/auth/account')
      const created = await api.request('/api/admin/v1/clients', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': account.csrf_token },
        body: JSON.stringify({
          client_name: 'Gateway', client_type: 'confidential', redirect_uris: [],
          grant_types: ['client_credentials'], scope: 'openid', fapi_profile: 'none',
          token_endpoint_auth_method: 'client_secret_basic',
        }),
      })
      return created.client.client_id
    })()`)
    const name = `exchange-${Date.now()}`
    await openServerForm(view, name)
    expect(await view.evaluate(`document.querySelector('details') === null`)).toBe(true)
    await clickButtonByText(view, t.register)
    await waitForPage(view, 'admin-mcp-resource-server-assignments')

    const edit = `${uiOrigin}${await connectionPath(view, name)}/edit`
    const fields = ['client_id', 'downstream_resource', 'downstream_scopes']
    const read = async () => {
      await view.navigate(edit)
      await waitForPage(view, 'admin-mcp-resource-server-edit')
      return view.evaluate<string[]>(
        `${JSON.stringify(fields)}.map((id) => document.getElementById(id).value)`,
      )
    }
    const opened = () => view.evaluate(`document.querySelector('details').open`)
    expect(await read()).toEqual(['', '', ''])
    expect(await opened()).toBe(false)
    for (const values of [
      [clientID, 'https://upstream.example/mcp', 'mcp'],
      ['', '', ''],
    ]) {
      for (const [index, field] of fields.entries()) {
        await setInputValue(view, `#${field}`, values[index]!)
      }
      await clickButtonByText(view, t.update)
      await waitForPage(view, 'admin-mcp-resource-server-detail')
      expect(await read()).toEqual(values)
      expect(await opened()).toBe(values[0] !== '')
    }
  } finally {
    await view.close()
  }
}, 90_000)

//spec:covers REQ-OAUTH2-052, REQ-OAUTH2-119: 二つの MCP サーバーを登録し、一方の割当の取消が他方の割当を変えないことを画面で観測する。
test('administrator assigns two servers separately', async () => {
  const view = await openPage()
  try {
    await navigateAndLogin(
      view,
      '/realms/default/admin/mcp-resource-servers',
      'admin-mcp-resource-servers',
    )
    const suffix = String(Date.now())
    const names = ['documents', 'calendar'].map((name) => `${name}-${suffix}`)
    for (const name of names) {
      await openServerForm(view, name)
      await clickButtonByText(view, t.register)
      await waitForPage(view, 'admin-mcp-resource-server-assignments')
    }
    const [first, second] = [
      await connectionPath(view, names[0]!),
      await connectionPath(view, names[1]!),
    ]
    await assignServer(view, first, 'user', demo.username)
    await assignServer(view, second, 'user', demo.username)
    await view.navigate(`${uiOrigin}${first}/assignments`)
    await waitForPage(view, 'admin-mcp-resource-server-assignments')
    await view.evaluate(
      `[...document.querySelectorAll('tbody tr')].find(row=>row.textContent.includes(${JSON.stringify(demo.username)}))?.querySelectorAll('button').forEach(button=>{ if (button.textContent.trim()===${JSON.stringify(mcpAssignmentsDictionary.en.revoke)}) button.click() })`,
    )
    await clickButtonByText(view, mcpAssignmentsDictionary.en.revokeConfirm)
    await waitForText(view, mcpAssignmentsDictionary.en.revoked.replace('{name}', demo.username))
    const permitted = await view.evaluate<boolean[]>(`(async () => {
      const api = await import('/src/api.ts')
      const account = await api.request('/api/auth/account')
      const user = (await api.listAdminUsers()).find(candidate => candidate.preferred_username === ${JSON.stringify(demo.username)})
      return Promise.all(${JSON.stringify([first, second].map((path) => decodeURIComponent(path.split('/').at(-1) ?? '')))}.map(async resource_id =>
        (await api.checkAccess(account.csrf_token, {
          resource_type: 'idmagic_mcp_operation', resource_id, relation: 'use', subject_type: 'user', subject_id: user.id,
        })).permitted))
    })()`)
    expect(permitted).toEqual([false, true])
  } finally {
    await view.close()
  }
}, 90_000)
