import { expect, test } from 'bun:test'
import { mcpAssignmentsDictionary } from '../../src/features/mcp-assignments/mcpAssignments.i18n'
import { gatewayConsoleDictionary } from '../../src/features/gateway-console/gatewayConsole.i18n'
import { assignServer, connectionPath } from './mcp-connection'
import {
  clickButtonByText,
  clickElementByAriaLabel,
  clickSelector,
  demo,
  navigateAndLogin,
  openPage,
  POLL_INTERVAL_MS,
  setInputValue,
  setSelectValue,
  uiOrigin,
  waitForPage,
  waitForText,
  type Page,
} from './fixtures'

const t = gatewayConsoleDictionary.en
const submit = 'form button[type="submit"]'

// openServerForm はゲートウェイ コンソールの追加画面を開き、名前、公開パス、中継先の URL を入れる。
async function openServerForm(view: Page, path: string) {
  await view.navigate(`${uiOrigin}/realms/default/gateway/servers/new`)
  await waitForPage(view, 'gateway-server-create')
  await setInputValue(view, '#name', path)
  await setInputValue(view, '#public-path', path)
  await setInputValue(view, '#upstream-url', `https://${path}.example/mcp`)
  await waitForText(view, `/mcp/${path}`)
}

async function waitForEnabled(view: Page, selector: string) {
  const enabled = `document.querySelector(${JSON.stringify(`${selector}:not(:disabled)`)}) !== null`
  const deadline = Date.now() + 10_000
  while (!(await view.evaluate<boolean>(enabled))) {
    if (Date.now() > deadline) throw new Error(`still disabled: ${selector}`)
    await Bun.sleep(POLL_INTERVAL_MS)
  }
}

//spec:covers REQ-OAUTH2-140, REQ-OAUTH2-091, REQ-OAUTH2-123: 一度の保存で中継とツールの規則を登録し、公開 URL と割当の画面へのリンクを得る。式の文字数と承認の併用は送信前に示し、保存した規則を読み戻せる。
test('administrator adds a relayed MCP server with its tool rules in one step', async () => {
  const view = await openPage()
  try {
    await navigateAndLogin(view, '/realms/default/gateway/servers', 'gateway-servers')
    const path = `relay-${Date.now()}`
    await openServerForm(view, path)
    await setInputValue(view, '#gateway-tool-name', 'delete_document')
    await clickButtonByText(view, t.toolAdd)
    await setInputValue(view, '#server-scopes', 'docs.read docs.write')
    const toolScope = (scope: string) =>
      `[...document.querySelectorAll('fieldset[aria-label="${t.toolScopes}: delete_document"] label')].find((label) => label.textContent.trim() === '${scope}').querySelector('input')`
    await view.evaluate(`${toolScope('docs.write')}.click()`)
    // 条件は閉じて始まる。
    expect(await view.evaluate(`document.querySelector('details[open]') === null`)).toBe(true)
    await clickSelector(view, 'form details summary')

    const disabled = () => view.evaluate(`document.querySelector('${submit}').disabled`)
    // 中継先の検出の間もボタンは無効になる。検出を終えてから、入力の検証だけを見る。
    await waitForEnabled(view, submit)
    const expression = `arguments.name == '${'𠮷'.repeat(1024 - "arguments.name == ''".length)}'`
    for (const selector of ['#rule-deny-when-0', '#rule-require-approval-when-0']) {
      await setInputValue(view, selector, `${expression} `)
      await waitForText(view, t.conditionTooLong)
      expect(await disabled()).toBe(true)
      await setInputValue(view, selector, expression)
      await waitForText(view, '1024 / 1024')
    }
    await clickSelector(view, '#rule-approval-0')
    await waitForText(view, t.approvalConditionConflict)
    expect(await disabled()).toBe(true)
    await setInputValue(view, '#rule-require-approval-when-0', '')
    await waitForEnabled(view, submit)

    await clickSelector(view, submit)
    await waitForPage(view, 'gateway-server-detail')
    await waitForText(view, `/mcp/${path}`)
    expect(await view.evaluate(`${toolScope('docs.write')}.checked`)).toBe(true)
    expect(await view.evaluate(`${toolScope('docs.read')}.checked`)).toBe(false)
    expect(await view.evaluate(`document.querySelector('#rule-deny-when-0').value`)).toBe(
      expression,
    )
    expect(await view.evaluate(`document.querySelector('#rule-approval-0').checked`)).toBe(true)
    const id = decodeURIComponent(new URL(view.url).pathname.split('/').at(-1) ?? '')
    expect(
      await view.evaluate(
        `[...document.querySelectorAll('main a')].some((link) => link.href.endsWith(${JSON.stringify(`/admin/mcp-resource-servers/${encodeURIComponent(id)}`)}))`,
      ),
    ).toBe(true)
  } finally {
    await view.close()
  }
}, 90_000)

//spec:covers REQ-UPSTREAMOAUTH-019, REQ-OAUTH2-140: 外部サービスをテンプレートで同時に登録してリダイレクト URL を得て、MCP サーバーの削除で外部サービスも消える。
test('administrator registers and removes an external service with its server', async () => {
  const view = await openPage()
  try {
    await navigateAndLogin(view, '/realms/default/gateway/servers', 'gateway-servers')
    const path = `box-${Date.now()}`
    const connectorIDs = () =>
      view.evaluate<string[]>(
        `import('/src/api.ts').then((api) => api.listUpstreamOAuthConnectors()).then((items) => items.map((item) => item.id))`,
      )
    await openServerForm(view, path)
    await setSelectValue(view, '#upstream-authentication', 'upstream_oauth')
    await setSelectValue(view, '#service', 'template:box')
    await setInputValue(view, '#service-clientId', 'box-client')
    await setInputValue(view, '#service-clientSecret', 'example-machine-secret')
    await clickSelector(view, submit)
    await waitForPage(view, 'gateway-server-detail')
    const redirect = String(
      await view.evaluate(`document.querySelector('#redirect-url').textContent`),
    )
    expect(redirect).toContain('/realms/default/api/upstream-oauth/v1/callback/')
    const connector = decodeURIComponent(redirect.trim().split('/').at(-1) ?? '')
    expect(await connectorIDs()).toContain(connector)

    await view.navigate(`${uiOrigin}/realms/default/gateway/servers`)
    await waitForPage(view, 'gateway-servers')
    await clickElementByAriaLabel(view, `${t.delete}: ${path}`)
    await waitForText(view, t.deleteServerTitle)
    await view.click('[role="dialog"] button:last-child')
    await waitForText(view, t.deletedNotice.replace('{name}', path))
    expect(await connectorIDs()).not.toContain(connector)
  } finally {
    await view.close()
  }
}, 90_000)

//spec:covers REQ-OAUTH2-091, REQ-OAUTH2-100, REQ-OAUTH2-129, REQ-OAUTH2-119: 二つの中継と集約の公開 URL、MCP サーバーごとの割当と取消を画面で観測する。
test('administrator combines two relayed servers and assigns them separately', async () => {
  const view = await openPage()
  try {
    await navigateAndLogin(view, '/realms/default/gateway/servers', 'gateway-servers')
    const suffix = String(Date.now())
    const names = ['documents', 'calendar'].map((name) => `${name}-${suffix}`)
    for (const name of names) {
      await openServerForm(view, name)
      await clickSelector(view, submit)
      await waitForPage(view, 'gateway-server-detail')
      await waitForText(view, `/mcp/${name}`)
    }
    await view.navigate(`${uiOrigin}/realms/default/gateway/aggregations/new`)
    await waitForPage(view, 'gateway-aggregation-create')
    await setInputValue(view, '#name', `All-${suffix}`)
    await setInputValue(view, '#public-path', `all-${suffix}`)
    for (const name of names) {
      await view.evaluate(
        `[...document.querySelectorAll('label')].find((label) => label.textContent.trim() === ${JSON.stringify(name)}).querySelector('input').click()`,
      )
    }
    await clickSelector(view, submit)
    await waitForPage(view, 'gateway-aggregation-detail')
    await waitForText(view, `/mcp/all-${suffix}`)

    const [first, second] = [
      await connectionPath(view, names[0]!),
      await connectionPath(view, names[1]!),
    ]
    await assignServer(view, first, 'user', demo.username)
    await assignServer(view, second, 'user', demo.username)
    await view.navigate(`${uiOrigin}${first}`)
    await waitForPage(view, 'admin-mcp-resource-server-detail')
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
