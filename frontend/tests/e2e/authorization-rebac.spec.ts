import { adminAuthorizationDictionary } from '../../src/features/admin-authorization/AdminAuthorizationPage.i18n'
import { expect, test } from 'bun:test'
import {
  clickButtonByText,
  clickEnabledButtonByText,
  clickLinkByText,
  navigateAndLogin,
  openWebView,
  publishDocumentViewerModel,
  setInputValue,
  setSelectValue,
  uiOrigin,
  waitForPage,
  waitForText,
} from './fixtures'

// 型は TypeSpec から生成しておらず、単体テストのダブルは同じ誤りを共有するので、画面から実 API
// までをこの 1 本で通す。判定の境界は Go のテストが持つ。

async function fillCheck(view: Bun.WebView, resourceId: string): Promise<void> {
  await setInputValue(view, '#check-subject-type', 'user')
  await setInputValue(view, '#check-subject-id', 'u-e2e')
  await setInputValue(view, '#check-resource-type', 'document')
  await setInputValue(view, '#check-resource-id', resourceId)
  await setInputValue(view, '#check-relation', 'viewer')
}

//spec:covers REQ-AUTHORIZATION-011: 正式な編集画面で差分を確認してから発行し、最新の版が詳細に表示される。
//spec:covers REQ-AUTHORIZATION-013: 判定の許可と経路、代行者の拒否の説明、波及削除の後の拒否を画面で観測する。
test('administrator publishes a model and explains an access decision', async () => {
  const view = await openWebView({ width: 1440, height: 2400 })
  try {
    const resourceId = `d-${Date.now()}`
    await navigateAndLogin(
      view,
      '/admin/authorization/model/edit',
      'admin-authorization-model-edit',
    )
    await publishDocumentViewerModel(view)
    await waitForText(view, adminAuthorizationDictionary.en.publishedNotice)

    await clickLinkByText(view, adminAuthorizationDictionary.en.sectionTuples)
    await waitForPage(view, 'admin-authorization-tuples')
    await clickLinkByText(view, adminAuthorizationDictionary.en.addTuple)
    await waitForPage(view, 'admin-authorization-tuple-create')
    await setSelectValue(view, '#tuple-resource-type', 'document')
    await setInputValue(view, '#tuple-resource-id', resourceId)
    await setSelectValue(view, '#tuple-relation', 'viewer')
    await setSelectValue(view, '#tuple-subject-form', 'user')
    await setInputValue(view, '#tuple-subject-id', 'u-e2e')
    await clickEnabledButtonByText(view, adminAuthorizationDictionary.en.addTuple)
    await waitForPage(view, 'admin-authorization-tuples')
    await waitForText(view, resourceId)
    await waitForText(view, adminAuthorizationDictionary.en.tupleAddedNotice)

    await clickLinkByText(view, adminAuthorizationDictionary.en.sectionCheck)
    await waitForPage(view, 'admin-authorization-check')
    await fillCheck(view, resourceId)
    await clickEnabledButtonByText(view, adminAuthorizationDictionary.en.runCheck)
    await waitForText(view, adminAuthorizationDictionary.en.permitted)
    await waitForText(view, 'document#viewer')

    await clickButtonByText(view, adminAuthorizationDictionary.en.addActor)
    await setInputValue(view, '#check-actor-0-type', 'agent')
    await setInputValue(view, '#check-actor-0-id', 'a-e2e')
    await clickEnabledButtonByText(view, adminAuthorizationDictionary.en.runCheck)
    await waitForText(view, adminAuthorizationDictionary.en.denied)
    await waitForText(view, adminAuthorizationDictionary.en.reasonRelationshipPermitsActorChain)

    await view.navigate(`${uiOrigin}/admin/authorization/relation-tuples`)
    await waitForPage(view, 'admin-authorization-tuples')
    await setInputValue(view, '#object-type', 'document')
    await setInputValue(view, '#object-id', resourceId)
    await clickEnabledButtonByText(view, adminAuthorizationDictionary.en.deleteObject)
    await clickEnabledButtonByText(view, adminAuthorizationDictionary.en.deleteConfirm)
    await waitForText(view, adminAuthorizationDictionary.en.deletedNotice.replace('{count}', '1'))

    await clickLinkByText(view, adminAuthorizationDictionary.en.sectionCheck)
    await waitForPage(view, 'admin-authorization-check')
    await fillCheck(view, resourceId)
    await clickEnabledButtonByText(view, adminAuthorizationDictionary.en.runCheck)
    await waitForText(view, adminAuthorizationDictionary.en.denied)
    expect(await view.evaluate('document.body.textContent?.includes("Permitted")')).toBe(false)
  } finally {
    view.close()
  }
}, 120_000)
