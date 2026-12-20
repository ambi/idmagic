import { adminSettingsDictionary } from '../../src/features/admin-settings/AdminSettingsPage.i18n'
import { adminUpstreamOAuthDictionary } from '../../src/features/admin-upstream-oauth/AdminUpstreamOAuthPage.i18n'
import { adminUsersDictionary } from '../../src/features/admin-users/AdminUsersPage.i18n'
import { commonDictionary } from '../../src/lib/i18n/common.i18n'
import { shellDictionary } from '../../src/components/shell.i18n'
import { expect, test } from 'bun:test'
import {
  clickButtonByText,
  clickEnabledButtonByText,
  clickLinkByText,
  clickSummaryByText,
  navigateAndLogin,
  openWebView,
  setInputValue,
  uiOrigin,
  waitForPage,
  waitForText,
} from './fixtures'

test('navigation fits a short desktop and opens another area with keyboard or pointer', async () => {
  const view = await openWebView({ width: 1280, height: 768 })
  try {
    await navigateAndLogin(view, '/admin/api-tokens', 'admin-api-tokens')
    expect(
      await view.evaluate(`(() => {
      const sidebar = document.querySelector('aside')
      return sidebar.scrollHeight <= sidebar.clientHeight
    })()`),
    ).toBe(true)
    const trigger = 'aside section[aria-label="Directory"] button'
    await view.evaluate(`(() => {
      const trigger = document.querySelector(${JSON.stringify(trigger)})
      trigger.focus()
      trigger.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowDown', bubbles: true }))
    })()`)
    await waitForText(view, shellDictionary.en.userAttributes)
    expect(
      await view.evaluate(
        `document.querySelector('[role="menuitem"][href$="/admin/users"]') !== null`,
      ),
    ).toBe(true)
    await view.evaluate(
      `document.activeElement.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))`,
    )
    expect(
      await view.evaluate(
        `(async () => {
          const trigger = document.querySelector(${JSON.stringify(trigger)})
          for (let frame = 0; frame < 60; frame++) {
            if (document.activeElement === trigger) return true
            await new Promise(requestAnimationFrame)
          }
          return false
        })()`,
      ),
    ).toBe(true)
    // 閉じる動きを持たない popup は、閉じた後に DOM へ残らない。
    expect(
      await view.evaluate(
        `(async () => {
          for (let frame = 0; frame < 60; frame++) {
            if (document.querySelector('[role="menu"]') === null) return true
            await new Promise(requestAnimationFrame)
          }
          return false
        })()`,
      ),
    ).toBe(true)
    await view.evaluate('window.__navigationMarker = "kept"')
    await view.evaluate(`(() => {
      const trigger = document.querySelector(${JSON.stringify(trigger)})
      trigger.dispatchEvent(new PointerEvent('pointerover', { pointerType: 'mouse', bubbles: true }))
      trigger.dispatchEvent(new MouseEvent('mouseenter'))
      trigger.dispatchEvent(new MouseEvent('mousemove', { bubbles: true }))
    })()`)
    await waitForText(view, shellDictionary.en.userAttributes)
    await view.click('[role="menuitem"][href$="/admin/users"]')
    await waitForPage(view, 'admin-users')
    expect(await view.evaluate('window.__navigationMarker')).toBe('kept')
    expect(
      await view.evaluate(
        `document.querySelector('aside a[aria-current="page"]')?.textContent.trim()`,
      ),
    ).toBe(adminUsersDictionary.en.pageTitle)
  } finally {
    view.close()
  }
}, 60_000)

//spec:covers REQ-FRONTEND-002: 一覧から専用の追加画面を経由し、保存した接続先を再取得する。
test('connector creation uses a dedicated route', async () => {
  const view = await openWebView({ width: 1440, height: 1100 })
  try {
    await navigateAndLogin(view, '/admin/upstream-oauth', 'admin-upstream-oauth')
    expect(await view.evaluate(`document.querySelectorAll('main form').length`)).toBe(0)
    await clickLinkByText(view, adminUpstreamOAuthDictionary.en.add)
    await waitForPage(view, 'admin-upstream-oauth-create')
    expect(
      await view.evaluate(
        `document.querySelector('#service-connection-client_secret').getAttribute('autocomplete')`,
      ),
    ).toBe('new-password')
    expect(
      await view.evaluate(`document.querySelector('#service-connection-revocation_endpoint').type`),
    ).toBe('url')
    const layout = await view.evaluate<{
      twoColumns: boolean
      sameRow: boolean
      width: number
    }>(`(() => {
      const name = document.querySelector('#service-connection-name').getBoundingClientRect()
      const client = document.querySelector('#service-connection-client_id').getBoundingClientRect()
      return { twoColumns: client.left > name.left + 100, sameRow: Math.abs(client.top - name.top) < 5, width: document.querySelector('main form').getBoundingClientRect().width }
    })()`)
    expect(layout.twoColumns).toBe(true)
    expect(layout.sameRow).toBe(true)
    expect(layout.width).toBeGreaterThan(750)

    const name = `Calendar ${Date.now()}`
    await setInputValue(view, '#service-connection-name', name)
    await setInputValue(view, '#service-connection-client_id', 'calendar-agent')
    await setInputValue(
      view,
      '#service-connection-authorization_endpoint',
      'https://calendar.example/authorize',
    )
    await setInputValue(
      view,
      '#service-connection-token_endpoint',
      'https://calendar.example/token',
    )
    await setInputValue(view, '#service-connection-client_secret', 'example-machine-secret')
    await setInputValue(view, '#service-connection-allowed_scopes', 'read')
    await clickEnabledButtonByText(view, adminUpstreamOAuthDictionary.en.register)
    await waitForPage(view, 'admin-upstream-oauth')

    await waitForText(view, name)
    expect(await view.evaluate(`document.querySelectorAll('main form').length`)).toBe(0)
  } finally {
    view.close()
  }
}, 60_000)

//spec:covers REQ-FRONTEND-001: 件数と更新の配置を正式なルートで観測する。
//spec:covers REQ-FRONTEND-010: 外部サービスの OAuth 設定は、アプリケーションの領域のナビゲーションから開く。
test('resource lists share counts and refresh while external service OAuth settings sit under applications', async () => {
  const view = await openWebView({ width: 1440, height: 1100 })
  try {
    await navigateAndLogin(view, '/admin/groups', 'admin-groups')
    for (const [path, marker] of [
      ['groups', 'admin-groups'],
      ['agents', 'admin-agents'],
      ['users', 'admin-users'],
      ['roles', 'admin-roles'],
    ]) {
      await view.navigate(`${uiOrigin}/admin/${path}`)
      await waitForPage(view, marker)
      expect(
        await view.evaluate(
          `document.querySelector('main section[aria-label="List count and refresh"]')?.textContent?.includes('total')`,
        ),
      ).toBe(true)
      await clickButtonByText(view, commonDictionary.en.refresh)
      await waitForText(view, commonDictionary.en.refresh)
    }
    await view.navigate(`${uiOrigin}/admin/upstream-oauth`)
    await waitForPage(view, 'admin-upstream-oauth')
    expect(
      await view.evaluate(`(() => {
      const link = document.querySelector('aside a[href$="/admin/upstream-oauth"]')
      return link?.closest('section')?.getAttribute('aria-label')
    })()`),
    ).toBe(shellDictionary.en.navApplications)
  } finally {
    view.close()
  }
}, 60_000)

//spec:covers REQ-APITOKENS-005: ポータルの正式な入口から個人用トークンを発行し、本人が確認して失効する。
test('personal token issuance and revocation work from the account portal', async () => {
  const view = await openWebView({ width: 1280, height: 1100 })
  try {
    await navigateAndLogin(view, '/account/api-tokens', 'account-api-tokens')
    await waitForText(view, adminSettingsDictionary.en.connectionInfoHeading)
    await clickLinkByText(view, adminSettingsDictionary.en.issueToken)
    await waitForPage(view, 'account-api-token-create')
    const description = `Personal ${Date.now()}`
    await setInputValue(view, '#token-desc', description)
    await clickSummaryByText(view, adminSettingsDictionary.en.accountScopesHeading)
    expect(
      await view.evaluate(`document.querySelector('input[value="users:write"]') === null`),
    ).toBe(true)
    await view.click('input[value="account:read"]')
    await clickButtonByText(view, adminSettingsDictionary.en.issueToken)
    await waitForText(view, adminSettingsDictionary.en.backToTokens)
    await clickLinkByText(view, adminSettingsDictionary.en.backToTokens)
    await waitForPage(view, 'account-api-tokens')
    await waitForText(view, description)
    await clickEnabledButtonByText(view, adminSettingsDictionary.en.revoke)
    expect(await view.evaluate(`document.querySelector('[role="dialog"]') !== null`)).toBe(true)
    await view.click('[role="dialog"] button:last-child')
    await waitForText(view, adminSettingsDictionary.en.revokedLabel)
  } finally {
    view.close()
  }
}, 60_000)

test('creation forms use one column on a narrow screen', async () => {
  const view = await openWebView({ width: 390, height: 844 })
  try {
    await navigateAndLogin(view, '/admin/upstream-oauth/new', 'admin-upstream-oauth-create')
    const layout = await view.evaluate<{ stacked: boolean; overflow: boolean }>(`(() => {
      const name = document.querySelector('#service-connection-name').getBoundingClientRect()
      const client = document.querySelector('#service-connection-client_id').getBoundingClientRect()
      return { stacked: client.top > name.top + 30, overflow: document.documentElement.scrollWidth > window.innerWidth }
    })()`)
    expect(layout.stacked).toBe(true)
    expect(layout.overflow).toBe(false)
  } finally {
    view.close()
  }
}, 60_000)
