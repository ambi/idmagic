import { expect, test } from 'bun:test'
import { adminSettingsDictionary } from '../../src/features/admin-settings/AdminSettingsPage.i18n'
import { brandingTabDictionary } from '../../src/features/admin-settings/BrandingTab.i18n'
import { commonDictionary } from '../../src/lib/i18n/common.i18n'
import {
  clickButtonByText,
  navigateAndLogin,
  openPage,
  setInputValue,
  waitForText,
} from './fixtures'

// saveElsewhere は、開いている編集画面を通さずに製品名を保存する。別の管理者の保存に当たる。
const saveElsewhere = (productName: string) => `(async () => {
  const api = await import('/src/api.ts')
  const account = await api.request('/api/auth/account')
  await api.updateBranding(account.csrf_token, { product_name: ${JSON.stringify(productName)} })
})()`

const savedProductName = `import('/src/api.ts')
  .then((api) => api.getBranding())
  .then((branding) => branding.product_name ?? '')`

//spec:covers REQ-SYSTEM-037: 編集画面を開いた後に別の保存があると、古い保存を拒否し、入力を残して最新の読み直しを促す。
test('a branding editor detects a lost update and keeps the rejected draft', async () => {
  const view = await openPage()
  let original: string | undefined
  try {
    await navigateAndLogin(view, '/admin/settings', 'admin-settings')
    await clickButtonByText(view, adminSettingsDictionary.en.tabBrandingLabel)
    await waitForText(view, brandingTabDictionary.en.productNameLabel)
    original = await view.evaluate<string>(savedProductName)
    await setInputValue(view, '#branding-product-name', 'Conditional Second')
    await view.evaluate(saveElsewhere('Conditional First'))

    await clickButtonByText(view, brandingTabDictionary.en.save)
    await waitForText(view, commonDictionary.en.editConflict)
    expect(await view.evaluate(`document.querySelector('#branding-product-name').value`)).toBe(
      'Conditional Second',
    )
    expect(await view.evaluate<string>(savedProductName)).toBe('Conditional First')
  } finally {
    if (original !== undefined) await view.evaluate(saveElsewhere(original))
    view.close()
  }
}, 30_000)
