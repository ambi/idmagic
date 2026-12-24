import { adminMcpResourceServersDictionary } from '../../src/features/admin-mcp-resource-servers/AdminMcpResourceServersPage.i18n'
import { expect, test } from 'bun:test'
import {
  clickButtonByText,
  clickLinkByText,
  clickSelector,
  navigateAndLogin,
  openWebView,
  selectedOptionLabel,
  setInputValue,
  setSelectValue,
  waitForPage,
  waitForText,
} from './fixtures'
import { adminMcpGatewaysDictionary } from '../../src/features/admin-mcp-resource-servers/AdminMcpGatewayPages.i18n'

const gatewayText = adminMcpGatewaysDictionary.en

const t = adminMcpResourceServersDictionary.en
const submitDisabled = `document.querySelector('form button[type="submit"]').disabled`

function describedBy(selector: string): string {
  return `(() => {
    const input = document.querySelector('${selector}')
    return input.getAttribute('aria-describedby').split(' ')
      .map(id => document.getElementById(id)?.textContent)
  })()`
}

//spec:covers REQ-OAUTH2-123: ツール名を入れて規則へ加え、式の文字数と承認の併用を送信前に示し、変更度、上限ちょうどの多バイトの式と常時の承認を保存後に読み戻せる。
test('administrator sets the gateway rules of a managed connection', async () => {
  const view = await openWebView({ width: 1440, height: 1800 })
  try {
    const suffix = String(Date.now())
    const connection = `Gateway rules-${suffix}`
    const upstream = `https://rules-${suffix}.example/mcp`
    // マネージド型の上流は、テナントに登録した接続先でなければならない。
    await navigateAndLogin(
      view,
      '/realms/default/admin/mcp-resource-servers/new',
      'admin-mcp-resource-server-create',
    )
    await setInputValue(view, '#resource', upstream)
    await setInputValue(view, '#name', `Upstream-${suffix}`)
    await clickSelector(view, 'form button[type="submit"]')
    await waitForPage(view, 'admin-mcp-resource-server-detail')

    await view.navigate(view.url.replace(/\/admin\/.*$/, '/admin/mcp-gateways/new'))
    await waitForPage(view, 'admin-mcp-gateway-create')
    await setSelectValue(view, '#gateway-hosting', 'managed')
    await setInputValue(view, '#gateway-name', connection)
    await clickSelector(view, 'form button[type="submit"]')
    await waitForText(view, gatewayText.addUpstream)
    await clickLinkByText(view, gatewayText.addUpstream)
    await waitForPage(view, 'admin-mcp-gateway-detail')
    await clickButtonByText(view, gatewayText.addUpstream)
    await setInputValue(view, '#public-path', `rules-${suffix}`)
    await setSelectValue(view, '#upstream-authentication', 'token_exchange')
    await setInputValue(view, '#connection-name', connection)
    await setInputValue(view, '#upstream-url', upstream)
    await waitForText(view, t.gatewayRules)
    // ツールは名前を入れて規則へ加え、変更度を選ぶ。
    await setInputValue(view, '#gateway-tool-name', 'delete_document')
    await clickButtonByText(view, t.ruleAdd)
    await setSelectValue(view, '#tool-impact-0', 'irreversible')

    const expression = `arguments.name == '${'𠮷'.repeat(1024 - "arguments.name == ''".length)}'`
    for (const selector of ['#rule-deny-when-0', '#rule-require-approval-when-0']) {
      await setInputValue(view, selector, `${expression} `)
      await waitForText(view, t.conditionTooLong)
      expect(
        await view.evaluate(`document.querySelector('${selector}').getAttribute('aria-invalid')`),
      ).toBe('true')
      expect(await view.evaluate(describedBy(selector))).toContain(t.conditionTooLong)
      expect(await view.evaluate(submitDisabled)).toBe(true)
      expect(
        await view.evaluate(`document.querySelector('${selector}').hasAttribute('maxlength')`),
      ).toBe(false)
      await waitForText(view, '1025 / 1024')
      await setInputValue(view, selector, expression)
      await waitForText(view, '1024 / 1024')
    }

    // 常時の承認と承認の条件は併用できない。条件を空にすると送信できる。
    await clickSelector(view, '#rule-approval-0')
    await waitForText(view, t.approvalConditionConflict)
    expect(await view.evaluate(describedBy('#rule-require-approval-when-0'))).toContain(
      t.approvalConditionConflict,
    )
    expect(await view.evaluate(submitDisabled)).toBe(true)
    await setInputValue(view, '#rule-require-approval-when-0', '')
    expect(await view.evaluate(submitDisabled)).toBe(false)

    await clickSelector(view, 'form button[type="submit"]')
    await waitForText(view, `/mcp/rules-${suffix}`)
    await view.navigate(view.url)
    await waitForPage(view, 'admin-mcp-gateway-detail')
    await clickButtonByText(view, t.edit)
    await waitForText(view, t.gatewayRulesVersion)
    expect(await view.evaluate(`document.querySelector('#rule-approval-0').checked`)).toBe(true)
    expect(await selectedOptionLabel(view, '#tool-impact-0')).toBe(t.toolImpactIrreversible)
    expect(await view.evaluate(`document.querySelector('#rule-deny-when-0').value`)).toBe(
      expression,
    )
  } finally {
    view.close()
  }
}, 90_000)
