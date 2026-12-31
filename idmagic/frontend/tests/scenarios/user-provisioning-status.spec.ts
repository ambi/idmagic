import { expect, test } from 'bun:test'
import { provisioningDictionary } from '../../src/features/admin-applications/AdminApplicationProvisioning.i18n'
import { adminUsersDictionary } from '../../src/features/admin-users/AdminUsersPage.i18n'
import { userProvisioningDictionary } from '../../src/features/admin-users/UserProvisioningSection.i18n'
import {
  clickButtonByText,
  clickElementByAriaLabel,
  clickLinkByText,
  clickMenuItemByText,
  navigateAndLogin,
  openPage,
  uiOrigin,
  waitForPage,
  waitForText,
} from './fixtures'

const t = userProvisioningDictionary.en
const tUsers = adminUsersDictionary.en

//spec:covers REQ-PROVISIONING-023: 無効化の前に連携先への影響を示し、無効化の後に、その停止のタスクが待機中であることと詳細への入口を示す。
test('an administrator follows the deactivation of a user to the downstream task', async () => {
  const view = await openPage()
  const name = `Downstream ${Date.now()}`
  try {
    await navigateAndLogin(view, '/admin/users', 'admin-users')
    // この環境では worker が動かないので、タスクは待機中のまま残る。
    const userID = await view.evaluate<string>(`(async () => {
      const api = await import('/src/api/admin.ts')
      const { request } = await import('/src/api/core.ts')
      const csrf = (await request('/api/auth/account')).csrf_token
      const user = await api.createAdminUser(csrf, {
        preferred_username: 'downstream-stop-user',
        password: 'downstream-stop-password-2468',
        name: 'Downstream Stop',
      })
      const { application } = await api.createAdminApplication(csrf, {
        name: ${JSON.stringify(name)}, type: 'weblink', launch_url: 'https://downstream.example/',
      })
      await api.registerAdminApplicationProvisioning(csrf, application.id, {
        base_url: 'https://downstream.example/scim/v2',
        credential: { auth_method: 'bearer_token', bearer_token: 'scenario-only' },
      })
      await api.assignApplication(csrf, application.id, { subject_type: 'user', subject_id: user.id })
      return user.id
    })()`)

    await view.navigate(`${uiOrigin}/admin/users/${userID}`)
    await waitForPage(view, 'admin-user-detail')
    await waitForText(view, name)
    await waitForText(view, t.stateNotStopped)

    await clickElementByAriaLabel(view, tUsers.userActionsAriaLabel)
    await clickMenuItemByText(view, tUsers.disableAccount)
    await waitForText(view, t.disableInternalHeading)
    await waitForText(view, t.disableDeactivates)
    await clickButtonByText(view, tUsers.disableConfirm)

    await waitForText(view, t.statePending)
    await clickLinkByText(view, t.openTaskAria.replace('{application}', name))
    await waitForPage(view, 'admin-application-provisioning')
    await waitForText(view, provisioningDictionary.en.taskSourceVersionLabel)
    expect(
      await view.evaluate(`document.body.textContent.includes(${JSON.stringify(userID)})`),
    ).toBe(true)
  } finally {
    view.close()
  }
}, 60_000)
