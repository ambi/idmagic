import { adminWorkloadIdentityDictionary } from '../../src/features/admin-workload-identity/AdminWorkloadIdentityPage.i18n'
import { adminAgentsDictionary } from '../../src/features/admin-agents/AdminAgentsPage.i18n'
import { agentAccessDictionary } from '../../src/features/admin-agents/AgentAccessSection.i18n'
import { agentGuardrailDictionary } from '../../src/features/admin-agents/AgentGuardrailPanel.i18n'
import { fieldErrorDictionary } from '../../src/components/FieldError.i18n'
import { commonDictionary } from '../../src/lib/i18n/common.i18n'
import { expect, test } from 'bun:test'
import {
  clickButtonByText,
  clickLinkByText,
  navigateAndLogin,
  openWebView,
  setInputValue,
  uiOrigin,
  waitForPage,
  waitForText,
} from './fixtures'

// セルが行の高さまで伸びると、隣の欄のエラーで欄の中の余白が増えて入力欄が動く。配置は DOM の代替実装では測れない。
test('a field error does not move the neighboring field', async () => {
  const view = await openWebView({ width: 1440, height: 1800 })
  try {
    await navigateAndLogin(view, '/realms/default/admin/agents/new', 'admin-agent-create')
    const top = () =>
      view.evaluate(`document.querySelector('#agent-description').getBoundingClientRect().top`)
    const before = await top()
    await view.evaluate(
      `document.querySelector('#agent-name').dispatchEvent(new FocusEvent('focusout', { bubbles: true }))`,
    )
    await waitForText(view, fieldErrorDictionary.en.required)
    expect(await top()).toBe(before)
  } finally {
    view.close()
  }
}, 60_000)

//spec:covers REQ-OAUTH2-077, REQ-IDMANAGEMENT-110: 一度の保存で基本情報とガードレールを更新し、詳細で再取得する。
test('administrator saves agent profile and guardrails together', async () => {
  const view = await openWebView({ width: 1440, height: 1800 })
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
    await setInputValue(view, '#guardrail-ttl', '90')
    await clickButtonByText(view, adminAgentsDictionary.en.save)
    await waitForPage(view, 'admin-agent-detail')
    await waitForText(view, 'saved basic information')
    expect(
      await view.evaluate(
        `document.querySelector('[role="status"]')?.textContent.includes(${JSON.stringify(adminAgentsDictionary.en.agentUpdatedNotice)})`,
      ),
    ).toBe(true)

    await waitForText(view, agentAccessDictionary.en.max_token_ttl_seconds)
    expect(
      await view.evaluate(`(() => {
      return [...document.querySelectorAll('dd')].some(node => node.textContent === '90')
    })()`),
    ).toBe(true)

    await view.navigate(`${uiOrigin}${detailPath}`)
    await waitForPage(view, 'admin-agent-detail')
    expect(await view.evaluate(`document.querySelector('[role="status"]') === null`)).toBe(true)
    await view.navigate(`${uiOrigin}${detailPath}/guardrail/edit`)
    await waitForPage(view, 'admin-agent-edit')
    await waitForText(view, agentGuardrailDictionary.en.ttlLabel)
    expect(await view.evaluate(`document.querySelector('#guardrail-ttl').value`)).toBe('90')
    await setInputValue(view, '#guardrail-ttl', '120')
    await clickLinkByText(view, commonDictionary.en.cancel)
    await waitForPage(view, 'admin-agent-detail')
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
