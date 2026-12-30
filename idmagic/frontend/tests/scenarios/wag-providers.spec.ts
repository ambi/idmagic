import { expect, test } from 'bun:test'
import { adminAgentsDictionary } from '../../src/features/admin-agents/AdminAgentsPage.i18n'
import { adminWorkloadIdentityDictionary } from '../../src/features/admin-workload-identity/AdminWorkloadIdentityPage.i18n'
import { wagAgentLinksDictionary } from '../../src/components/WagAgentLinksSection.i18n'
import { wagDictionary } from '../../src/features/admin-workload-identity/Wag.i18n'
import {
  clickButtonByText,
  clickLinkByText,
  navigateAndLogin,
  openPage,
  setInputValue,
  setSelectValue,
  uiOrigin,
  waitForPage,
  waitForText,
} from './fixtures'

const t = wagDictionary.en
const links = wagAgentLinksDictionary.en

//spec:covers REQ-WORKLOADIDENTITY-024, REQ-WORKLOADIDENTITY-030: 正式な画面入口で登録、更新、エージェントへの対応付けと無効化を行い、API に保存した設定を再表示する。
test('WAG providers are registered, edited and disabled through the management routes', async () => {
  const view = await openPage()
  try {
    const name = `WAG ${Date.now()}`
    const keys = await crypto.subtle.generateKey({ name: 'ECDSA', namedCurve: 'P-256' }, true, [
      'sign',
      'verify',
    ])
    const publicKey = {
      ...(await crypto.subtle.exportKey('jwk', keys.publicKey)),
      kid: 'demo',
      alg: 'ES256',
      use: 'sig',
    }
    const agentName = `WAG agent ${Date.now()}`
    await navigateAndLogin(view, '/realms/default/admin/agents/new', 'admin-agent-create')
    await setInputValue(view, '#agent-name', agentName)
    await view.evaluate(
      `document.querySelector('input[name="auth-method"][value="later"]').click()`,
    )
    await clickButtonByText(view, adminAgentsDictionary.en.register)
    await waitForPage(view, 'admin-agent-detail')
    await view.navigate(`${uiOrigin}/realms/default/admin/workload-identity`)
    await waitForPage(view, 'admin-workload-identity')
    await clickLinkByText(view, adminWorkloadIdentityDictionary.en.registerTrustBundle)
    await waitForPage(view, 'admin-workload-trust-bundle-create')
    await setSelectValue(view, '#profile', 'wag')
    await setInputValue(view, '#wag-name', name)
    await setInputValue(view, '#wag-issuer', `https://wag-${Date.now()}.example`)
    await setSelectValue(view, '#wag-source', 'inline')
    await setInputValue(view, '#wag-jwks', JSON.stringify({ keys: [publicKey] }))

    await clickButtonByText(view, t.register)
    await waitForPage(view, 'admin-wag-provider-detail')
    await waitForText(view, name)
    const detail = String(await view.evaluate('location.pathname'))
    await clickLinkByText(view, t.edit)
    await waitForPage(view, 'admin-wag-provider-edit')
    await setInputValue(view, '#wag-name', `${name} edited`)
    await clickButtonByText(view, t.save)
    await waitForPage(view, 'admin-wag-provider-detail')
    await waitForText(view, `${name} edited`)
    // 発行元のすべての個体を、作成した Agent に対応付ける。
    await waitForText(view, links.linksEmpty)
    await view.evaluate(
      `document.querySelector('input[name="wag-link-kind"][value="claims"]').click()`,
    )
    await waitForText(view, links.everyWarning)
    await view.evaluate(
      `document.querySelector('#wag-link-counterpart').dispatchEvent(new MouseEvent('mousedown', { bubbles: true }))`,
    )
    await setInputValue(view, '#wag-link-counterpart', agentName)
    await waitForText(view, agentName)
    await view.evaluate(
      `[...document.querySelectorAll('[role="option"]')].find((option) => option.textContent.includes(${JSON.stringify(agentName)})).click()`,
    )
    await clickButtonByText(view, links.addLink)
    await waitForText(view, links.linkSaved)
    await waitForText(view, links.linkEvery)
    await view.evaluate(
      `document.querySelector('button[aria-label="${links.delete}: ${links.linkEvery}"]').click()`,
    )
    await waitForText(view, links.deleteLinkTitle)
    await clickButtonByText(view, t.cancel)
    await clickButtonByText(view, t.disable)
    await waitForText(view, t.confirmTitle)
    await clickButtonByText(view, t.confirm)
    await waitForText(view, t.enable)
    await view.navigate(`${uiOrigin}${detail}`)
    await waitForPage(view, 'admin-wag-provider-detail')
    await waitForText(view, t.disabled)
    await waitForText(view, links.linkEvery)
  } finally {
    view.close()
  }
}, 90_000)
