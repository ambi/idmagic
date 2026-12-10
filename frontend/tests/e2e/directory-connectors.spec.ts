import { adminDirectoryConnectorsDictionary } from '../../src/features/admin-directory-connectors/AdminDirectoryConnectorsPage.i18n'
import { commonDictionary } from '../../src/lib/i18n/common.i18n'
import { delegatedAuthenticationDictionary } from '../../src/features/admin-directory-connectors/DelegatedAuthenticationPage.i18n'
import { expect, test } from 'bun:test'
import {
  clickButtonByText,
  clickEnabledButtonByText,
  clickLinkByText,
  navigateAndLogin,
  openWebView,
  setInputValue,
  waitForPage,
  waitForText,
} from './fixtures'

const shownToken = (view: Bun.WebView) =>
  view.evaluate(`document.querySelector('code')?.textContent ?? ''`) as Promise<string>

const bodyText = (view: Bun.WebView) => view.evaluate(`document.body.innerText`) as Promise<string>

//spec:covers REQ-SOURCING-023: 正式な画面が作成と再発行の登録トークンを一度だけ表示し、再読み込みと URL と保存領域に残さず、無効化で操作を消すこと。
//spec:covers REQ-SOURCING-028: 詳細から委譲認証の管理へ進み、暗号化能力が未登録であることと実行できない試験を示す。
test('Directory connector creation shows the enrollment token once', async () => {
  const view = await openWebView({ width: 1280, height: 1200 })
  const displayName = `e2e-connector-${Date.now()}`
  try {
    await navigateAndLogin(
      view,
      '/admin/directory-connectors/new',
      'admin-directory-connector-create',
    )
    await clickButtonByText(view, commonDictionary.en.japanese)
    await setInputValue(view, '#display_name', displayName)
    await clickEnabledButtonByText(view, adminDirectoryConnectorsDictionary.ja.create)
    await waitForText(view, adminDirectoryConnectorsDictionary.ja.tokenNotice)

    const created = await shownToken(view)
    expect(created).toStartWith('idmagic_dce_')
    const leaked = await view.evaluate(`JSON.stringify([
      location.href,
      JSON.stringify(localStorage),
      JSON.stringify(sessionStorage),
    ])`)
    expect(leaked).not.toContain(created)

    await clickLinkByText(view, adminDirectoryConnectorsDictionary.ja.toDetail)
    await waitForPage(view, 'admin-directory-connector-detail')
    await waitForText(view, displayName)
    expect(await bodyText(view)).not.toContain(created)
    const detailURL = (await view.evaluate('location.href')) as string

    await clickLinkByText(view, delegatedAuthenticationDictionary.ja.title)
    await waitForPage(view, 'admin-directory-delegated-authentication')
    await waitForText(view, delegatedAuthenticationDictionary.ja.unavailable)
    expect(
      await view.evaluate(
        `Array.from(document.querySelectorAll('button')).find(b => b.textContent === ${JSON.stringify(delegatedAuthenticationDictionary.ja.test)})?.disabled`,
      ),
    ).toBe(true)
    await clickLinkByText(view, delegatedAuthenticationDictionary.ja.back)
    await waitForPage(view, 'admin-directory-connector-detail')

    await clickButtonByText(view, adminDirectoryConnectorsDictionary.ja.reissue)
    await waitForText(view, adminDirectoryConnectorsDictionary.ja.tokenNotice)
    const reissued = await shownToken(view)
    expect(reissued).toStartWith('idmagic_dce_')
    expect(reissued).not.toBe(created)

    await view.navigate(detailURL)
    await waitForPage(view, 'admin-directory-connector-detail')
    await waitForText(view, displayName)
    expect(await bodyText(view)).not.toContain(reissued)

    await clickButtonByText(view, adminDirectoryConnectorsDictionary.ja.disable)
    await waitForText(view, '無効化は取り消せません')
    await clickButtonByText(view, adminDirectoryConnectorsDictionary.ja.disableConfirm)
    await waitForText(view, adminDirectoryConnectorsDictionary.ja.disabledAtLabel)
    const disabled = await bodyText(view)
    expect(disabled).not.toContain(adminDirectoryConnectorsDictionary.ja.reissue)

    await view.navigate(detailURL.replace(/\/[^/]+$/, ''))
    await waitForPage(view, 'admin-directory-connectors')
    await waitForText(view, displayName)
  } finally {
    view.close()
  }
}, 90_000)
