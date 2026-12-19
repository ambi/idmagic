import { expect, test } from 'bun:test'
import { adminMcpResourceServerDetailDictionary } from '../../src/features/admin-mcp-resource-servers/AdminMcpResourceServerDetailPage.i18n'
import { assignStage, connectionPath } from './mcp-connection'
import {
  clickButtonByText,
  demo,
  navigateAndLogin,
  openWebView,
  setInputValue,
  setSelectValue,
  waitForText,
  waitForPage,
  uiOrigin,
} from './fixtures'

//spec:covers REQ-OAUTH2-052, REQ-OAUTH2-091, REQ-OAUTH2-100, REQ-OAUTH2-127, REQ-OAUTH2-129, REQ-OAUTH2-119: 接続先と Gateway の登録、二つの上流と集約の公開 URL、上流ごとの割当と取消を管理画面で観測する。
test('administrator registers two managed upstreams and an aggregation', async () => {
  const view = await openWebView({ width: 1440, height: 1800 })
  try {
    const suffix = String(Date.now())
    await navigateAndLogin(
      view,
      '/realms/default/admin/mcp-resource-servers/new',
      'admin-mcp-resource-server-create',
    )
    expect(
      await view.evaluate(
        `['#hosting-mode', '#evaluator-client', '#upstream-url', '#downstream-resource'].every(id => !document.querySelector(id))`,
      ),
    ).toBe(true)
    for (const path of ['documents', 'calendar']) {
      await view.navigate(`${uiOrigin}/realms/default/admin/mcp-resource-servers/new`)
      await waitForPage(view, 'admin-mcp-resource-server-create')
      await setInputValue(view, '#name', `Upstream-${path}-${suffix}`)
      await setInputValue(view, '#resource', `https://${path}-${suffix}.example/mcp`)
      await view.evaluate(`document.querySelector('form button[type="submit"]').click()`)
      await waitForPage(view, 'admin-mcp-resource-server-detail')
    }
    await view.navigate(`${uiOrigin}/realms/default/admin/mcp-gateways/new`)
    await waitForPage(view, 'admin-mcp-gateway-create')
    await setInputValue(view, '#gateway-name', `Managed-${suffix}`)
    await setSelectValue(view, '#gateway-hosting', 'managed')
    await view.evaluate(`document.querySelector('form button[type="submit"]').click()`)
    await waitForText(view, 'Add upstream')
    await view.evaluate(
      `[...document.querySelectorAll('a')].find(a => a.textContent.trim() === 'Add upstream').click()`,
    )
    await waitForPage(view, 'admin-mcp-gateway-detail')
    for (const path of ['documents', 'calendar']) {
      await view.evaluate(
        `[...document.querySelectorAll('button')].find(b=>b.textContent.trim()==='Add upstream').click()`,
      )
      await setInputValue(view, '#public-path', `${path}-${suffix}`)
      await setInputValue(view, '#connection-name', `${path}-${suffix}`)
      await setInputValue(view, '#upstream-url', `https://${path}-${suffix}.example/mcp`)
      await view.evaluate(`document.querySelector('form button[type="submit"]').click()`)
      await waitForText(view, `/mcp/${path}-${suffix}`)
    }
    await view.evaluate(
      `[...document.querySelectorAll('button')].find(b=>b.textContent.trim()==='Add aggregation').click()`,
    )
    await setInputValue(view, '#public-path', `all-${suffix}`)
    await setInputValue(view, '#connection-name', `All-${suffix}`)
    await view.evaluate(
      `document.querySelectorAll('fieldset input[type="checkbox"]').forEach(input => input.click())`,
    )
    await view.evaluate(`document.querySelector('form button[type="submit"]').click()`)
    await waitForText(view, `/mcp/all-${suffix}`)
    const detail = view.url
    await view.navigate(detail)
    await waitForPage(view, 'admin-mcp-gateway-detail')
    for (const path of ['documents', 'calendar', 'all']) {
      await waitForText(view, `/mcp/${path}-${suffix}`)
    }
    const first = await connectionPath(view, `documents-${suffix}`)
    const second = await connectionPath(view, `calendar-${suffix}`)
    await assignStage(view, first, 'user', demo.username, 'use_read')
    await assignStage(view, second, 'user', demo.username, 'use_read')
    await view.navigate(`${uiOrigin}${first}`)
    await waitForPage(view, 'admin-mcp-resource-server-detail')
    const t = adminMcpResourceServerDetailDictionary.en
    await view.evaluate(
      `[...document.querySelectorAll('tbody tr')].find(row=>row.textContent.includes(${JSON.stringify(demo.username)}))?.querySelectorAll('button').forEach(button=>{ if (button.textContent.trim()===${JSON.stringify(t.revoke)}) button.click() })`,
    )
    await clickButtonByText(view, t.revokeConfirm)
    await waitForText(view, t.revoked.replace('{name}', demo.username))
    const permitted = await view.evaluate<boolean[]>(`(async () => {
      const api = await import('/src/api.ts')
      const account = await api.request('/api/auth/account')
      const user = (await api.listAdminUsers()).find(candidate => candidate.preferred_username === ${JSON.stringify(demo.username)})
      return Promise.all(${JSON.stringify([first, second].map((path) => decodeURIComponent(path.split('/').at(-1) ?? '')))}.map(async resource_id =>
        (await api.checkAccess(account.csrf_token, {
          resource_type: 'idmagic_mcp_operation', resource_id, relation: 'use_read', subject_type: 'user', subject_id: user.id,
        })).permitted))
    })()`)
    expect(permitted).toEqual([false, true])
  } finally {
    await view.close()
  }
}, 90_000)
