import { accountHomeDictionary } from '../../src/features/account/AccountHomePage.i18n'
import { adminDashboardDictionary } from '../../src/features/admin-dashboard/AdminDashboardPage.i18n'
import { commonDictionary } from '../../src/lib/i18n/common.i18n'
import { loginPageDictionary } from '../../src/features/auth-flow/LoginPage.i18n'
import { test } from 'bun:test'

import {
  openWebView,
  clickButtonByText,
  loginFromCurrentPage,
  uiOrigin,
  waitForAnyText,
  waitForPage,
} from './fixtures'

//spec:covers REQ-SYSTEM-010: 一つの言語選択が認証、アカウント、管理の実画面へ継続して反映される。
//spec:covers EX-SYSTEM-010-02: ja を選んだあと、ログイン・アカウント・管理の実画面が ja 辞書の文言で描画されること。
test('selected locale renders authentication account and admin surfaces', async () => {
  const view = await openWebView({ width: 1280, height: 1600 })
  try {
    await view.navigate(`${uiOrigin}/account`)
    await waitForPage(view, 'login')
    await clickButtonByText(view, commonDictionary.en.japanese)
    await waitForAnyText(view, [loginPageDictionary.ja.submit])

    await loginFromCurrentPage(view)
    await waitForPage(view, 'account-home', 30_000)
    await waitForAnyText(view, [accountHomeDictionary.ja.username])

    await view.navigate(`${uiOrigin}/admin`)
    await waitForPage(view, 'admin-dashboard', 30_000)
    await waitForAnyText(view, [adminDashboardDictionary.ja.title])
  } finally {
    view.close()
  }
}, 90_000)
