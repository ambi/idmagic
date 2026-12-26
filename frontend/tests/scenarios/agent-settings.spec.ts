import { adminWorkloadIdentityDictionary } from '../../src/features/admin-workload-identity/AdminWorkloadIdentityPage.i18n'
import { adminAgentsDictionary } from '../../src/features/admin-agents/AdminAgentsPage.i18n'
import { agentAccessDictionary } from '../../src/features/admin-agents/AgentAccessSection.i18n'
import { commonDictionary } from '../../src/lib/i18n/common.i18n'
import { expect, test } from 'bun:test'
import {
  clickButtonByText,
  clickLinkByText,
  navigateAndLogin,
  openPage,
  setInputValue,
  uiOrigin,
  waitForPage,
  waitForText,
} from './fixtures'

//spec:covers REQ-OAUTH2-077, REQ-IDMANAGEMENT-110: 編集画面で基本情報だけを更新し、管理 API で設定したガードレールを詳細で示す。
test('administrator saves the agent profile and sees the guardrail set through the API', async () => {
  const view = await openPage()
  try {
    const name = `settings-${Date.now()}`
    await navigateAndLogin(view, '/realms/default/admin/agents/new', 'admin-agent-create')
    await setInputValue(view, '#agent-name', name)
    // 認証用クライアントはこのテストでは作らない。
    await view.evaluate(
      `document.querySelector('input[name="auth-method"][value="later"]').click()`,
    )
    await clickButtonByText(view, adminAgentsDictionary.en.register)
    await waitForPage(view, 'admin-agent-detail')
    const detailPath = String(await view.evaluate('window.location.pathname'))

    await clickLinkByText(view, adminAgentsDictionary.en.editAgentHeading)
    await waitForPage(view, 'admin-agent-edit')
    await setInputValue(view, '#agent-editor-name', `${name}-cancelled`)
    await clickLinkByText(view, commonDictionary.en.cancel)
    await waitForPage(view, 'admin-agent-detail')
    expect(
      await view.evaluate(
        `document.body.textContent.includes(${JSON.stringify(`${name}-cancelled`)})`,
      ),
    ).toBe(false)

    await clickLinkByText(view, adminAgentsDictionary.en.editAgentHeading)
    await waitForPage(view, 'admin-agent-edit')
    await setInputValue(view, '#agent-editor-description', 'saved basic information')
    expect(await view.evaluate(`document.querySelector('[id^="guardrail-"]') === null`)).toBe(true)
    await clickButtonByText(view, adminAgentsDictionary.en.save)
    await waitForPage(view, 'admin-agent-detail')
    await waitForText(view, 'saved basic information')
    expect(
      await view.evaluate(
        `document.querySelector('[role="status"]')?.textContent.includes(${JSON.stringify(adminAgentsDictionary.en.agentUpdatedNotice)})`,
      ),
    ).toBe(true)

    await view.evaluate(`(async () => {
      const api = await import('/src/api.ts')
      const account = await api.request('/api/auth/account')
      await api.request('/api/admin/v1/agents/${detailPath.split('/').at(-1)}/guardrail-policy', {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': account.csrf_token },
        body: JSON.stringify({ max_token_ttl_seconds: 90, expected_version: '' }),
      })
    })()`)
    await view.navigate(`${uiOrigin}${detailPath}`)
    await waitForPage(view, 'admin-agent-detail')
    expect(await view.evaluate(`document.querySelector('[role="status"]') === null`)).toBe(true)
    await waitForText(view, agentAccessDictionary.en.max_token_ttl_seconds)
    expect(
      await view.evaluate(
        `[...document.querySelectorAll('dd')].some(node => node.textContent === '90')`,
      ),
    ).toBe(true)

    await clickLinkByText(view, adminAgentsDictionary.en.manageCredentials)
    await waitForPage(view, 'admin-agent-credentials')
    await waitForText(view, adminAgentsDictionary.en.credentialsImmediate)
    await waitForText(view, adminWorkloadIdentityDictionary.en.agentBindingsTitle)
  } finally {
    view.close()
  }
}, 60_000)
