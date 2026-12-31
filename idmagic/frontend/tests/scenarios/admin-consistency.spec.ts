import { apiTokensDictionary } from '../../src/components/ApiTokensTab.i18n'
import { commonDictionary } from '../../src/lib/i18n/common.i18n'
import { shellDictionary } from '../../src/lib/i18n/shell.i18n'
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
test('resource lists share counts and refresh', async () => {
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
  } finally {
    view.close()
  }
}, 60_000)

//spec:covers REQ-FRONTEND-012: サーバーが返す操作中のテナントを、一覧、作成、設定の画面の共通ヘッダーに示す。
test('admin pages show the resolved tenant in the shared header', async () => {
  const view = await openPage()
  try {
    await navigateAndLogin(view, '/admin/users', 'admin-users')
    for (const [path, marker] of [
      ['users', 'admin-users'],
      ['groups/new', 'admin-group-create'],
      ['settings', 'admin-settings'],
    ]) {
      await view.navigate(`${uiOrigin}/admin/${path}`)
      await waitForPage(view, marker)
      const tenant = await view.evaluate<string[]>(
        `[...document.querySelectorAll('header section[aria-label="${shellDictionary.en.currentTenant}"] p')].map((node) => node.textContent)`,
      )
      expect(tenant).toHaveLength(2)
      expect(tenant[1]).toBe('realm: default')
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
    await waitForText(view, apiTokensDictionary.en.connectionInfoHeading)
    await clickLinkByText(view, apiTokensDictionary.en.issueToken)
    await waitForPage(view, 'account-api-token-create')
    const description = `Personal ${Date.now()}`
    await setInputValue(view, '#token-desc', description)
    await clickSummaryByText(view, apiTokensDictionary.en.accountScopesHeading)
    expect(
      await view.evaluate(`document.querySelector('input[value="users:write"]') === null`),
    ).toBe(true)
    await view.click('input[value="account:read"]')
    await clickButtonByText(view, apiTokensDictionary.en.issueToken)
    await waitForText(view, apiTokensDictionary.en.backToTokens)
    await clickLinkByText(view, apiTokensDictionary.en.backToTokens)
    await waitForPage(view, 'account-api-tokens')
    await waitForText(view, description)
    await clickEnabledButtonByText(view, apiTokensDictionary.en.revoke)
    expect(await view.evaluate(`document.querySelector('[role="dialog"]') !== null`)).toBe(true)
    await view.click('[role="dialog"] button:last-child')
    await waitForText(view, apiTokensDictionary.en.revokedLabel)
  } finally {
    view.close()
  }
}, 60_000)
