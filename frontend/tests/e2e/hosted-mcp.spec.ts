import { expect, test } from 'bun:test'
import { adminMcpResourceServerDetailDictionary } from '../../src/features/admin-mcp-resource-servers/AdminMcpResourceServerDetailPage.i18n'
import { assignStage, connectionPath } from './mcp-connection'
import {
  clickButtonByText,
  clickLinkByText,
  clickEnabledButtonByText,
  demo,
  navigateAndLogin,
  openWebView,
  setInputValue,
  setSelectValue,
  waitForText,
  waitForPage,
  uiOrigin,
} from './fixtures'
import { adminMcpGatewaysDictionary } from '../../src/features/admin-mcp-resource-servers/AdminMcpGatewayPages.i18n'

const gatewayText = adminMcpGatewaysDictionary.en

//spec:covers REQ-OAUTH2-140, REQ-OAUTH2-091: 接続先の登録画面だけで中継を保存し、ゲートウェイを開かずに接続先の画面で公開 URL を得て、上流が用意したゲートウェイに加わったことを観測する。
test('administrator registers a relayed MCP server in one step', async () => {
  const view = await openWebView({ width: 1440, height: 1800 })
  try {
    const path = `relay-${Date.now()}`
    await navigateAndLogin(
      view,
      '/realms/default/admin/mcp-resource-servers/new',
      'admin-mcp-resource-server-create',
    )
    await setInputValue(view, '#name', path)
    await setSelectValue(view, '#connection-method', 'relay')
    await setInputValue(view, '#public-path', path)
    await setInputValue(view, '#upstream-url', `https://${path}.example/mcp`)
    await waitForText(view, `/mcp/${path}`)
    await view.evaluate(`document.querySelector('form button[type="submit"]').click()`)
    await waitForPage(view, 'admin-mcp-resource-server-detail')
    await waitForText(view, `/mcp/${path}`)
    const upstreams = await view.evaluate<unknown>(`(async () => {
      const api = await import('/src/api.ts')
      return (await api.listMcpGateways()).filter(gateway => gateway.hosting === 'managed')
        .flatMap(gateway => gateway.upstreams)
        .filter(upstream => upstream.path === ${JSON.stringify(path)})
        .map(({ upstream_url, authentication }) => ({ upstream_url, authentication }))
    })()`)
    expect(upstreams).toEqual([
      { upstream_url: `https://${path}.example/mcp`, authentication: 'token_exchange' },
    ])
  } finally {
    await view.close()
  }
}, 60_000)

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
        `['#gateway-client', '#public-path', '#upstream-url', '#downstream-resource'].every(id => !document.querySelector(id))`,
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
    await waitForText(view, gatewayText.addUpstream)
    await clickLinkByText(view, gatewayText.addUpstream)
    await waitForPage(view, 'admin-mcp-gateway-detail')
    for (const path of ['documents', 'calendar']) {
      await clickEnabledButtonByText(view, gatewayText.addUpstream)
      await setInputValue(view, '#public-path', `${path}-${suffix}`)
      await setInputValue(view, '#connection-name', `${path}-${suffix}`)
      await setInputValue(view, '#upstream-url', `https://${path}-${suffix}.example/mcp`)
      await view.evaluate(`document.querySelector('form button[type="submit"]').click()`)
      await waitForText(view, `/mcp/${path}-${suffix}`)
    }
    await clickEnabledButtonByText(view, gatewayText.addAggregation)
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
