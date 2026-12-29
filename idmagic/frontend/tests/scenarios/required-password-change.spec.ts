import { expect, test } from 'bun:test'
import { passwordChangeFormDictionary } from '../../src/components/PasswordChangeForm.i18n'
import {
  demo,
  navigateAndLogin,
  openPage,
  setInputValue,
  uiOrigin,
  waitForAnyText,
  waitForPage,
} from './fixtures'

const username = 'required-change-user'
const temporaryPassword = 'temporary-password-2468'
const nextPassword = 'chosen-by-the-user-1357'

//spec:covers REQ-AUTHENTICATION-051: 必須の変更を待つ利用者が、画面でパスワードを変えると元のポータルへ進み、変える前に開き直しても変更の画面へ戻される。
test('a user who must change the password does it during sign-in and reaches the portal', async () => {
  const admin = await openPage()
  try {
    await navigateAndLogin(admin, '/admin/users', 'admin-users')
    await admin.evaluate(`(async () => {
      const api = await import('/src/api/admin.ts')
      const { request } = await import('/src/api/core.ts')
      const account = await request('/api/auth/account')
      const user = await api.createAdminUser(account.csrf_token, {
        preferred_username: ${JSON.stringify(username)},
        password: ${JSON.stringify(temporaryPassword)},
        name: 'Required Change',
      })
      if (!user.required_actions?.includes('update_password')) throw new Error('update_password is not required')
    })()`)
  } finally {
    admin.close()
  }

  const view = await openPage()
  try {
    await view.navigate(`${uiOrigin}/account`)
    await waitForPage(view, 'login')
    await setInputValue(view, 'input[name="username"]', username)
    await setInputValue(view, 'input[name="password"]', temporaryPassword)
    await view.click('button[type="submit"]')
    await waitForPage(view, 'password_change')

    // 変更せずにポータルを開き直しても、先へ進めない。
    await view.navigate(`${uiOrigin}/account`)
    await waitForPage(view, 'password_change')

    await setInputValue(view, 'input[name="current_password"]', demo.password)
    await setInputValue(view, 'input[name="new_password"]', nextPassword)
    await view.click('button[type="submit"]')
    await waitForAnyText(view, [
      passwordChangeFormDictionary.ja.currentMismatch,
      passwordChangeFormDictionary.en.currentMismatch,
    ])

    await setInputValue(view, 'input[name="current_password"]', temporaryPassword)
    await setInputValue(view, 'input[name="new_password"]', nextPassword)
    await view.click('button[type="submit"]')
    await waitForPage(view, 'account-home', 30_000)
    expect(await view.evaluate('document.body.innerText')).toContain('Required Change')
  } finally {
    view.close()
  }
}, 90_000)
