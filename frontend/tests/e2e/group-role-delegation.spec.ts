import { adminGroupsDictionary } from '../../src/features/admin-groups/AdminGroupsPage.i18n'
import { adminUsersDictionary } from '../../src/features/admin-users/AdminUsersPage.i18n'
import { groupRoleDelegationDictionary } from '../../src/features/admin-groups/GroupRoleDelegationPanel.i18n'
import { expect, test } from 'bun:test'
import {
  clickButtonByText,
  clickEnabledButtonByText,
  clickSelector,
  navigateAndLogin,
  openWebView,
  setInputValue,
  setSelectValue,
  uiOrigin,
  waitForPage,
  waitForText,
} from './fixtures'

async function defineRole(view: Bun.WebView, role: string): Promise<void> {
  const result = await view.evaluate(`(async () => {
    const api = await import('/src/api.ts')
    const account = await api.request('/api/auth/account')
    try {
      await api.createRoleDefinition(account.csrf_token, {
        name: ${JSON.stringify(role)}, description: 'E2E role'
      })
      return 'ok'
    } catch (error) {
      return String(error)
    }
  })()`)
  if (result !== 'ok') throw new Error(`could not define ${role}: ${String(result)}`)
  // 作成画面の loader は初回の遷移で定義を読み済みなので、新しい定義を候補へ載せるため読み直す。
  await view.navigate(String(await view.evaluate('window.location.href')))
  await waitForPage(view, 'admin-group-create')
}

async function chooseGroupRole(view: Bun.WebView, role: string): Promise<void> {
  await clickSelector(view, 'button[aria-label="Add a defined role"]')
  await waitForText(view, role)
  const chosen = await view.evaluate(`(() => {
    const option = [...document.querySelectorAll('[role="option"]')]
      .find((item) => (item.textContent ?? '').startsWith(${JSON.stringify(role)}))
    if (!(option instanceof HTMLElement)) return false
    option.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true, button: 0 }))
    option.click()
    return true
  })()`)
  if (chosen !== true) throw new Error(`the role option was not visible: ${role}`)
}

//spec:covers REQ-IDMANAGEMENT-093: ブラウザーで動的グループを作り、承認と取消しの結果を再読み込みして確認する。
test('administrator approves automatic business roles', async () => {
  const view = await openWebView({ width: 1440, height: 2400 })
  const groupName = `delegation-${Date.now()}`
  const role = `${groupName}:read`
  try {
    await navigateAndLogin(view, '/realms/default/admin/groups/new', 'admin-group-create')
    await defineRole(view, role)
    await setInputValue(view, '#group-name', groupName)
    await setSelectValue(view, '#group-membership-type', 'dynamic')
    await setInputValue(view, '#group-dynamic-rule', 'user.email_verified == true')
    await chooseGroupRole(view, role)
    await clickEnabledButtonByText(view, adminGroupsDictionary.en.add)
    await waitForPage(view, 'admin-group-detail')
    const detailURL = String(await view.evaluate('window.location.pathname'))
    await view.navigate(`${uiOrigin}${detailURL}/edit`)
    await waitForPage(view, 'admin-group-edit')
    await waitForText(view, groupRoleDelegationDictionary.en.pending)
    await clickButtonByText(view, groupRoleDelegationDictionary.en.approve)
    await waitForText(view, groupRoleDelegationDictionary.en.approved)
    await view.navigate(`${uiOrigin}${detailURL}/edit`)
    await waitForPage(view, 'admin-group-edit')
    await waitForText(view, groupRoleDelegationDictionary.en.approved)
    expect(await view.evaluate(`document.body.textContent.includes(${JSON.stringify(role)})`)).toBe(
      true,
    )
    await setInputValue(
      view,
      'textarea[aria-label="CEL expression"]',
      'user.email_verified != false',
    )
    await clickButtonByText(view, adminGroupsDictionary.en.saveRule)
    await waitForText(view, groupRoleDelegationDictionary.en.stale)
    await clickButtonByText(view, groupRoleDelegationDictionary.en.approve)
    await waitForText(view, groupRoleDelegationDictionary.en.approved)
    await clickButtonByText(view, groupRoleDelegationDictionary.en.revoke)
    await waitForText(view, groupRoleDelegationDictionary.en.pending)
    await view.navigate(`${uiOrigin}${detailURL}/edit`)
    await waitForPage(view, 'admin-group-edit')
    await waitForText(view, groupRoleDelegationDictionary.en.pending)
  } finally {
    view.close()
  }
}, 60_000)

//spec:covers REQ-IDMANAGEMENT-108: グループに加えた利用者の実効ロールを一覧で読み、詳細のロールの節で付与元をたどる。
test('group members have a single focus outline and inherited roles', async () => {
  const view = await openWebView({ width: 1440, height: 1800 })
  const unique = Date.now()
  const username = `role-member-${unique}`
  const groupName = `role-source-${unique}`
  const role = `${groupName}:read`
  try {
    await navigateAndLogin(view, '/realms/default/admin/groups/new', 'admin-group-create')
    const userID = await view.evaluate<string>(`(async () => {
      const api = await import('/src/api.ts')
      const account = await api.request('/api/auth/account')
      const user = await api.createAdminUser(account.csrf_token, {
        preferred_username: ${JSON.stringify(username)}, password: 'Example-Password-123!'
      })
      return user.id
    })()`)
    await defineRole(view, role)
    await setInputValue(view, '#group-name', groupName)
    await chooseGroupRole(view, role)
    await clickEnabledButtonByText(view, adminGroupsDictionary.en.add)
    await waitForPage(view, 'admin-group-detail')
    const groupPath = String(await view.evaluate('window.location.pathname'))
    const groupID = groupPath.split('/').at(-1)
    await view.navigate(`${uiOrigin}${groupPath}/edit`)
    await waitForPage(view, 'admin-group-edit')
    const picker = 'input[aria-label="User to add"]'
    await view.click(picker)
    expect(
      await view.evaluate(`(() => {
      const input = document.querySelector(${JSON.stringify(picker)})
      const field = getComputedStyle(input)
      const outer = getComputedStyle(input.parentElement)
      return {
        focused: document.activeElement === input && input.matches(':focus-visible'),
        fieldOutline: field.outlineStyle,
        fieldShadow: field.boxShadow,
        outerOutline: outer.outlineWidth,
      }
    })()`),
    ).toEqual({ focused: true, fieldOutline: 'none', fieldShadow: 'none', outerOutline: '2px' })
    await view.type(username)
    await waitForText(view, username)
    await view.press('ArrowDown')
    await view.press('Enter')
    await clickButtonByText(view, adminGroupsDictionary.en.add)
    await waitForText(view, adminGroupsDictionary.en.removeMember)

    await view.navigate(
      `${uiOrigin}/realms/default/admin/users?query=${encodeURIComponent(username)}`,
    )
    await waitForPage(view, 'admin-users')
    expect(await view.evaluate(`document.querySelector('tbody tr').textContent`)).toContain(role)

    await view.navigate(`${uiOrigin}/realms/default/admin/users/${userID}`)
    await waitForPage(view, 'admin-user-detail')
    await waitForText(view, groupName)
    expect(
      await view.evaluate(`(() => {
      const roles = [...document.querySelectorAll('section[aria-labelledby]')].find((section) =>
        document.getElementById(section.getAttribute('aria-labelledby'))?.textContent === ${JSON.stringify(adminUsersDictionary.en.rolesHeading)})
      const source = [...(roles?.querySelectorAll('li a') ?? [])].find((link) =>
        link.textContent.trim() === ${JSON.stringify(groupName)} &&
        link.closest('li').textContent.includes(${JSON.stringify(role)}))
      return source ? new URL(source.href).searchParams.get('group') : null
    })()`),
    ).toBe(groupID)
  } finally {
    view.close()
  }
}, 90_000)
