import { expect, test } from 'bun:test'
import { userRiskDictionary } from '../../src/features/admin-users/UserRiskSection.i18n'
import {
  clickButtonByAnyText,
  navigateAndLogin,
  openPage,
  setInputValue,
  uiOrigin,
  waitForAnyText,
  waitForPage,
} from './fixtures'

const username = 'user-risk-user'
const password = 'user-risk-password-2468'

const texts = (key: keyof (typeof userRiskDictionary)['ja']) => [
  userRiskDictionary.ja[key],
  userRiskDictionary.en[key],
]

//spec:covers REQ-AUTHENTICATION-054: 管理者が、侵害を確認したユーザーの詳細画面でリスクと理由を見て、確認の後に解除する。
test('an administrator sees the risk of a compromised user and clears it', async () => {
  const setup = await openPage()
  let userID: string
  try {
    await navigateAndLogin(setup, '/admin/users', 'admin-users')
    userID = await setup.evaluate<string>(`(async () => {
      const api = await import('/src/api/admin.ts')
      const { request } = await import('/src/api/core.ts')
      const account = await request('/api/auth/account')
      const user = await api.createAdminUser(account.csrf_token, {
        preferred_username: ${JSON.stringify(username)},
        password: ${JSON.stringify(password)},
        name: 'User Risk',
      })
      await api.clearAdminUserRequiredAction(account.csrf_token, user.id, 'update_password')
      return user.id
    })()`)
  } finally {
    setup.close()
  }

  // 二つ目の端末のサインインは見慣れない端末として記録に残る。
  for (let device = 0; device < 2; device++) {
    const view = await openPage()
    try {
      await view.navigate(`${uiOrigin}/account`)
      await waitForPage(view, 'login')
      await setInputValue(view, 'input[name="username"]', username)
      await setInputValue(view, 'input[name="password"]', password)
      await view.click('button[type="submit"]')
      await waitForPage(view, 'account-home', 30_000)
    } finally {
      view.close()
    }
  }

  const admin = await openPage()
  try {
    await navigateAndLogin(admin, '/admin/users', 'admin-users')
    await admin.evaluate(`(async () => {
      const api = await import('/src/api/admin.ts')
      const { request } = await import('/src/api/core.ts')
      const account = await request('/api/auth/account')
      const { signIns } = await api.listRiskySignInsPage({})
      const signIn = signIns.find((entry) => entry.user_id === ${JSON.stringify(userID)})
      if (!signIn) throw new Error('no risky sign-in was recorded')
      await api.confirmRiskySignIn(account.csrf_token, signIn.id, 'compromised')
    })()`)

    await admin.navigate(`${uiOrigin}/admin/users/${userID}`)
    await waitForPage(admin, 'admin-user-detail')
    await waitForAnyText(admin, texts('reasonAdminConfirmedCompromised'))
    await clickButtonByAnyText(admin, texts('clear'))
    await waitForAnyText(admin, texts('clearDescription'))
    await admin.evaluate(`(() => {
      const buttons = [...document.querySelectorAll('[role="dialog"] button, [role="alertdialog"] button')]
      const confirm = buttons.find((button) => ${JSON.stringify(texts('clear'))}.includes(button.textContent.trim()))
      if (!confirm) throw new Error('the confirmation button was not visible')
      confirm.click()
    })()`)
    await waitForAnyText(admin, texts('levelNone'))
    expect(
      await admin.evaluate<string>(`(async () => {
        const api = await import('/src/api/admin.ts')
        return (await api.getUserRisk(${JSON.stringify(userID)})).level
      })()`),
    ).toBe('none')
  } finally {
    admin.close()
  }
}, 120_000)
