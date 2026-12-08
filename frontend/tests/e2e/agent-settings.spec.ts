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
    await clickButtonByText(view, 'Register')
    await waitForPage(view, 'admin-agent-detail')
    const detailPath = String(await view.evaluate('window.location.pathname'))

    await clickLinkByText(view, 'Edit agent')
    await waitForPage(view, 'admin-agent-edit')
    await setInputValue(view, '#agent-editor-name', `${name}-cancelled`)
    await clickLinkByText(view, 'Cancel')
    await waitForPage(view, 'admin-agent-detail')
    expect(
      await view.evaluate(
        `document.body.textContent.includes(${JSON.stringify(`${name}-cancelled`)})`,
      ),
    ).toBe(false)

    await clickLinkByText(view, 'Edit agent')
    await waitForPage(view, 'admin-agent-edit')
    await setInputValue(view, '#agent-editor-description', 'saved basic information')
    await setInputValue(view, '#guardrail-ttl', '90')
    await clickButtonByText(view, 'Save')
    await waitForPage(view, 'admin-agent-detail')
    await waitForText(view, 'saved basic information')
    expect(
      await view.evaluate(
        `document.querySelector('[role="status"]')?.textContent.includes('The agent has been updated.')`,
      ),
    ).toBe(true)

    await waitForText(view, 'Maximum token lifetime (seconds)')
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
    await waitForText(view, 'Maximum token lifetime (seconds)')
    expect(await view.evaluate(`document.querySelector('#guardrail-ttl').value`)).toBe('90')
    await setInputValue(view, '#guardrail-ttl', '120')
    await clickLinkByText(view, 'Cancel')
    await waitForPage(view, 'admin-agent-detail')
    await waitForText(view, 'Maximum token lifetime (seconds)')
    expect(
      await view.evaluate(
        `[...document.querySelectorAll('dd')].some(node => node.textContent === '90')`,
      ),
    ).toBe(true)

    await clickLinkByText(view, 'Manage credentials')
    await waitForPage(view, 'admin-agent-credentials')
    await waitForText(view, 'Each addition and removal takes effect immediately.')
    await waitForText(view, 'Workload bindings')
  } finally {
    view.close()
  }
}, 60_000)
