import { accessReviewsDictionary } from '../../src/features/access-reviews/accessReviews.i18n'
import { adminGroupsDictionary } from '../../src/features/admin-groups/AdminGroupsPage.i18n'
import { test } from 'bun:test'
import {
  chooseSearchOption,
  clickButtonByText,
  clickEnabledButtonByText,
  navigateAndLogin,
  openWebView,
  setInputValue,
  setSelectValue,
  uiOrigin,
  waitForPage,
  waitForText,
} from './fixtures'

//spec:covers REQ-IDGOVERNANCE-026: ブラウザーから対象を準備し、計画の作成と確認、再読み込み、編集と次回の停止を行う。
test('administrator creates and manages an access review plan', async () => {
  const view = await openWebView({ width: 1440, height: 1800 })
  try {
    const name = `access-check-${Date.now()}`
    const groupName = `${name}-team`
    await navigateAndLogin(view, '/realms/default/admin/groups/new', 'admin-group-create')
    await setInputValue(view, '#group-name', groupName)
    await clickEnabledButtonByText(view, adminGroupsDictionary.en.add)
    await waitForPage(view, 'admin-group-detail')
    await view.navigate(`${uiOrigin}/realms/default/admin/access-reviews/new`)
    await waitForPage(view, 'admin-access-review-create')
    await setInputValue(view, '#review-name', name)
    // 対象のグループと担当者は、全件の一覧ではなくサーバー検索の候補から選ぶ。
    await chooseSearchOption(view, accessReviewsDictionary.en.resources, groupName, groupName)
    const reviewer = await view.evaluate<string>(`(async () => {
      const api = await import('/src/api.ts')
      const users = await api.listAdminUsers()
      return users.find(user => user.status === 'active').preferred_username
    })()`)
    await chooseSearchOption(view, accessReviewsDictionary.en.reviewer, reviewer, reviewer)
    await chooseSearchOption(view, accessReviewsDictionary.en.fallback, reviewer, reviewer)
    await setSelectValue(view, '#review-default', 'revoke')
    await clickButtonByText(view, accessReviewsDictionary.en.save)
    await waitForText(view, accessReviewsDictionary.en.confirmCreateTitle)
    await waitForText(view, groupName)
    await clickButtonByText(view, accessReviewsDictionary.en.confirmSaveButton)
    await waitForPage(view, 'admin-access-review-detail')
    await waitForText(view, groupName)
    await waitForText(view, reviewer)
    const detailURL = String(await view.evaluate('window.location.pathname'))
    await view.navigate(`${uiOrigin}${detailURL}`)
    await waitForPage(view, 'admin-access-review-detail')
    await waitForText(view, groupName)
    await view.navigate(`${uiOrigin}${detailURL}/edit`)
    await waitForPage(view, 'admin-access-review-edit')
    await setInputValue(view, '#review-name', `${name}-edited`)
    await clickButtonByText(view, accessReviewsDictionary.en.save)
    await waitForText(view, accessReviewsDictionary.en.confirmCreateTitle)
    await clickButtonByText(view, accessReviewsDictionary.en.confirmSaveButton)
    await waitForPage(view, 'admin-access-review-detail')
    await waitForText(view, `${name}-edited`)
    await clickButtonByText(view, accessReviewsDictionary.en.disable)
    await waitForText(view, accessReviewsDictionary.en.confirmDisable)
    await clickEnabledButtonByText(view, accessReviewsDictionary.en.confirmStopButton)
    await waitForText(view, accessReviewsDictionary.en.enable)
    await view.navigate(`${uiOrigin}${detailURL}`)
    await waitForPage(view, 'admin-access-review-detail')
    await waitForText(view, accessReviewsDictionary.en.enable)
    await view.navigate(`${uiOrigin}/realms/default/account/access-reviews`)
    await waitForPage(view, 'account-access-reviews')
    await waitForText(view, accessReviewsDictionary.en.emptyTasks)
  } finally {
    view.close()
  }
}, 90_000)
