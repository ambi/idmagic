import { expect, test } from 'bun:test'
import { adminCrossAppAccessDictionary } from '../../src/features/admin-cross-app-access/AdminCrossAppAccessPage.i18n'
import { clickLinkByText, navigateAndLogin, openWebView, uiOrigin, waitForPage } from './fixtures'

const t = adminCrossAppAccessDictionary.en

//spec:covers REQ-OAUTH2-139: 一覧から二つの追加画面を開くと、実際の API から取得した登録で選ぶ欄を示す。
test('both cross app access policy forms open from the list', async () => {
  const view = await openWebView({ width: 1280, height: 900 })
  try {
    await navigateAndLogin(view, '/admin/cross-app-access', 'admin-cross-app-access')
    for (const [link, marker, title] of [
      [t.addIssuePolicy, 'admin-cross-app-access-new-issue', t.addIssuePolicyTitle],
      [t.addRedeemPolicy, 'admin-cross-app-access-new-redeem', t.addRedeemPolicyTitle],
    ] as const) {
      await view.navigate(`${uiOrigin}/realms/default/admin/cross-app-access`)
      await waitForPage(view, 'admin-cross-app-access')
      await clickLinkByText(view, link)
      await waitForPage(view, marker)
      expect(await view.evaluate(`document.querySelector('main h1')?.textContent.trim()`)).toBe(
        title,
      )
      expect(await view.evaluate(`document.querySelector('main form') !== null`)).toBe(true)
    }
  } finally {
    view.close()
  }
}, 60_000)
