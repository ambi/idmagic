import { expect, test } from 'bun:test'
import { wagDictionary } from '../../src/features/admin-workload-identity/Wag.i18n'
import {
  clickButtonByText,
  clickLinkByText,
  navigateAndLogin,
  openWebView,
  setInputValue,
  setSelectValue,
  uiOrigin,
  waitForPage,
  waitForText,
} from './fixtures'

const t = wagDictionary.en

//spec:covers REQ-WORKLOADIDENTITY-024: 正式な画面入口で登録、更新と無効化を行い、API に保存した設定を再表示する。
test('WAG providers are registered, edited and disabled through the management routes', async () => {
  const view = await openWebView({ width: 1440, height: 1600 })
  try {
    const name = `WAG ${Date.now()}`
    const keys = await crypto.subtle.generateKey({ name: 'ECDSA', namedCurve: 'P-256' }, true, [
      'sign',
      'verify',
    ])
    const publicKey = {
      ...(await crypto.subtle.exportKey('jwk', keys.publicKey)),
      kid: 'demo',
      alg: 'ES256',
      use: 'sig',
    }
    await navigateAndLogin(
      view,
      '/realms/default/admin/workload-identity',
      'admin-workload-identity',
    )
    await clickLinkByText(view, t.manage)
    await waitForPage(view, 'admin-wag-providers')
    await clickLinkByText(view, t.registerProvider)
    await waitForPage(view, 'admin-wag-provider-create')
    await setInputValue(view, '#wag-name', name)
    await setInputValue(view, '#wag-issuer', `https://wag-${Date.now()}.example`)
    await setSelectValue(view, '#wag-source', 'inline')
    await setInputValue(view, '#wag-jwks', JSON.stringify({ keys: [publicKey] }))
    const policies = [
      {
        resource: 'https://mcp.example/mcp',
        scopes: ['tools:read'],
        default_scopes: ['tools:read'],
        claims: [{ name: 'workspace', value: 'demo' }],
      },
    ]
    await setInputValue(view, '#wag-policies', JSON.stringify(policies))
    await clickButtonByText(view, t.register)
    await waitForPage(view, 'admin-wag-provider-detail')
    await waitForText(view, name)
    const detail = String(await view.evaluate('location.pathname'))
    await clickLinkByText(view, t.edit)
    await waitForPage(view, 'admin-wag-provider-edit')
    await setInputValue(view, '#wag-name', `${name} edited`)
    policies[0].scopes.push('tools:write')
    await setInputValue(view, '#wag-policies', JSON.stringify(policies))
    await clickButtonByText(view, t.save)
    await waitForPage(view, 'admin-wag-provider-detail')
    await waitForText(view, `${name} edited`)
    await waitForText(view, 'tools:write')
    await clickButtonByText(view, t.disable)
    await waitForText(view, t.confirmTitle)
    await clickButtonByText(view, t.confirm)
    await waitForText(view, t.enable)
    await view.navigate(`${uiOrigin}${detail}`)
    await waitForPage(view, 'admin-wag-provider-detail')
    await waitForText(view, t.disabled)
    expect(await view.evaluate('document.body.textContent.includes("tools:write")')).toBe(true)
  } finally {
    view.close()
  }
}, 90_000)
