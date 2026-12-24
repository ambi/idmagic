import { permissionImpactDictionary } from '../../src/components/PermissionImpact.i18n'
import { expect, test } from 'bun:test'
import {
  authorizePath,
  navigateAndLogin,
  openWebView,
  uiOrigin,
  waitForPage,
  waitForText,
} from './fixtures'

//spec:covers REQ-OAUTH2-097, REQ-OAUTH2-098: 管理 API で保存した申告を再取得し、本人が許可する前に登録値と未登録の注意を読める。
test('permission impact is saved and shown before consent', async () => {
  const view = await openWebView({ width: 1440, height: 1800 })
  try {
    await navigateAndLogin(
      view,
      '/realms/default/admin/mcp-resource-servers',
      'admin-mcp-resource-servers',
    )
    // 影響度は管理 API だけで申告する。
    const saved = await view.evaluate(`(async () => {
      const api = await import('/src/api.ts')
      const account = await api.request('/api/auth/account')
      const created = await api.createMcpResourceServer(account.csrf_token, {
        name: 'Impact ${Date.now()}',
        resource: 'https://impact-${Date.now()}.example/mcp',
        scopes: ['openid'],
        scope_hints: { openid: { changes: 'reversible', personal_data: false } },
      })
      return (await api.getMcpResourceServer(created.id)).scope_hints
    })()`)
    expect(saved).toEqual({ openid: { changes: 'reversible', personal_data: false } })
    await view.navigate(`${uiOrigin}${authorizePath('impact-consent')}&prompt=consent`)
    await waitForPage(view, 'consent')
    await waitForText(view, permissionImpactDictionary.en.reversible)
    await waitForText(view, permissionImpactDictionary.en.noPersonal)
    await waitForText(view, permissionImpactDictionary.en.unknown)
    await waitForText(view, permissionImpactDictionary.en.warning)
    await waitForText(view, permissionImpactDictionary.en.disclaimer)
    expect(
      await view.evaluate('document.querySelector(\'meta[name="idmagic:page"]\').content'),
    ).toBe('consent')
  } finally {
    view.close()
  }
}, 90_000)
