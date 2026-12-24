import { adminSettingsDictionary } from '../../src/features/admin-settings/AdminSettingsPage.i18n'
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

//spec:covers REQ-FRONTEND-001: 件数と更新の配置を正式なルートで観測する。
//spec:covers REQ-FRONTEND-011: 管理コンソールのナビゲーションはゲートウェイの項目を持たず、ゲートウェイ コンソールは三つの項目と、管理コンソールへ戻るリンクを持つ。
test('resource lists share counts and refresh and gateway settings live in their own console', async () => {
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
    const links = (scope: string) =>
      view.evaluate<string[]>(
        `[...document.querySelectorAll(${JSON.stringify(scope)})].map((link) => new URL(link.href).pathname)`,
      )
    expect((await links('aside a')).filter((path) => path.includes('gateway'))).toEqual([])
    await view.navigate(`${uiOrigin}/gateway`)
    await waitForPage(view, 'gateway-servers')
    const paths = await links('a')
    for (const path of [
      '/gateway/servers',
      '/gateway/aggregations',
      '/gateway/self-hosted',
      '/admin',
    ]) {
      expect(paths).toContain(path)
    }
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
    await navigateAndLogin(view, '/gateway/servers/new', 'gateway-server-create')
    const layout = await view.evaluate<{ stacked: boolean; overflow: boolean }>(`(() => {
      const name = document.querySelector('#name').getBoundingClientRect()
      const client = document.querySelector('#public-path').getBoundingClientRect()
      return { stacked: client.top > name.top + 30, overflow: document.documentElement.scrollWidth > window.innerWidth }
    })()`)
    expect(layout.stacked).toBe(true)
    expect(layout.overflow).toBe(false)
  } finally {
    view.close()
  }
}, 60_000)
