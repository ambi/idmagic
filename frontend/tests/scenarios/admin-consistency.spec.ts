import { adminSettingsDictionary } from '../../src/features/admin-settings/AdminSettingsPage.i18n'
import { commonDictionary } from '../../src/lib/i18n/common.i18n'
import { expect, test } from 'bun:test'
import {
  clickButtonByText,
  clickEnabledButtonByText,
  clickLinkByText,
  clickSummaryByText,
  navigateAndLogin,
  openPage,
  setInputValue,
  uiOrigin,
  waitForPage,
  waitForText,
} from './fixtures'

//spec:covers REQ-FRONTEND-001: 件数と更新の配置を正式なルートで観測する。
//spec:covers REQ-FRONTEND-011: 管理コンソールのナビゲーションはゲートウェイの項目を持たず、ゲートウェイ コンソールは三つの項目と、管理コンソールへ戻るリンクを持つ。
test('resource lists share counts and refresh and gateway settings live in their own console', async () => {
  const view = await openPage()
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
  const view = await openPage()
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
