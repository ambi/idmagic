import { adminAgentsDictionary } from '../../src/features/admin-agents/AdminAgentsPage.i18n'
import { agentCreateFlowDictionary } from '../../src/features/admin-agents/agentCreateFlow.i18n'
import { adminMcpResourceServersDictionary } from '../../src/features/admin-mcp-resource-servers/AdminMcpResourceServersPage.i18n'
import { expect, test } from 'bun:test'
import { rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { spawn, spawnSync } from 'bun'
import {
  clickButtonByText,
  clickLinkByText,
  navigateAndLogin,
  openWebView,
  setInputValue,
  selectedOptionLabel,
  uiOrigin,
  waitForPage,
  waitForText,
  waitForUp,
} from './fixtures'
import { adminMcpGatewaysDictionary } from '../../src/features/admin-mcp-resource-servers/AdminMcpGatewayPages.i18n'
import { assignStage } from './mcp-connection'

const gatewayText = adminMcpGatewaysDictionary.en

const root = resolve(dirname(fileURLToPath(import.meta.url)), '../../..')
const demoOrigin = 'http://127.0.0.1:5186'
// 文書別の例と同じテナントへ登録するため、接続先の URI を分ける。
const resource = 'https://docs-mcp-operations.agent-demo.example/'
// 全 spec が同じテナントを共有し、デモの事前設定も同じ表示名で登録するので、表示名で選ぶ接続先を実行ごとに一意にする。
const connectionName = `社内文書 MCP ${Date.now()}`

type DemoState = { public_key: string }
type Step = {
  title: string
  outcome: string
  executed: boolean
  detail?: string
  evidence?: string
}

async function post(path: string, body: unknown): Promise<{ steps: Step[] }> {
  const response = await fetch(`${demoOrigin}${path}`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  })
  const result = (await response.json()) as { steps: Step[] }
  expect(response.status, JSON.stringify(result)).toBe(200)
  return result
}

async function last(scenario: string): Promise<Step | undefined> {
  return (await post('/api/run', { scenario })).steps.at(-1)
}

//spec:covers REQ-IDMANAGEMENT-105, REQ-OAUTH2-088, REQ-OAUTH2-083, REQ-OAUTH2-119, REQ-OAUTH2-124, REQ-MCPGATEWAY-003, REQ-MCPGATEWAY-017, REQ-MCPGATEWAY-019: 一つの画面で接続先と Gateway のクライアントを登録し、ツールの変更度を Gateway の設定の規則に置き、接続先の画面で段階を広げて狭める。トークンは割当の段階のスコープを持ち、広げた段階は取り直したトークンから効き、段階が覆わない削除は拒否し、覆った削除は Gateway の規則が承認を求めて止め、狭めた段階は手元のトークンの次の依頼から効く。
test('administrator enables writing and deletion independently in the agent demo', async () => {
  // go run は子プロセスを残すので、kill が本体へ届くように先にビルドして直接起動する。
  const binary = join(tmpdir(), `idmagic-agent-demo-operations-${process.pid}`)
  const built = spawnSync(['go', 'build', '-o', binary, './examples/agent-demo'], { cwd: root })
  if (built.exitCode !== 0) {
    throw new Error(`go build failed: ${built.stderr.toString()}`)
  }
  const demo = spawn(
    [
      binary,
      '-realm',
      `${uiOrigin}/realms/default`,
      '-listen',
      '127.0.0.1:5186',
      '-resource',
      resource,
    ],
    { cwd: root, stdout: 'ignore', stderr: 'ignore' },
  )
  const view = await openWebView({ width: 1440, height: 2000 })
  try {
    await waitForUp(`${demoOrigin}/api/state`)
    const state = (await (await fetch(`${demoOrigin}/api/state`)).json()) as DemoState

    // 接続先を登録する。Gateway のクライアントは同じ送信で作られ、client_id もスコープも入力しない。
    await navigateAndLogin(
      view,
      '/realms/default/admin/mcp-gateways/new',
      'admin-mcp-gateway-create',
    )
    await setInputValue(view, '#gateway-name', connectionName)
    expect(await selectedOptionLabel(view, '#gateway-client')).toBe(
      adminMcpResourceServersDictionary.en.gatewayClientNew,
    )
    await view.evaluate(`document.querySelector('form button[type="submit"]').click()`)
    await waitForText(view, gatewayText.addUpstream)
    const gatewayClientID = String(
      await view.evaluate(`document.querySelector('#gateway-client-id').textContent`),
    )
    const gatewaySecret = String(
      await view.evaluate(`document.querySelector('#gateway-secret').textContent`),
    )
    await clickLinkByText(view, gatewayText.addUpstream)
    await waitForPage(view, 'admin-mcp-gateway-detail')
    await clickButtonByText(view, gatewayText.addUpstream)
    await setInputValue(view, '#public-path', 'documents')
    await setInputValue(view, '#connection-resource', resource)
    await setInputValue(view, '#connection-name', connectionName)
    await view.evaluate(`document.querySelector('form button[type="submit"]').click()`)
    await waitForText(view, resource)
    // 設定の例は、ツールごとの変更度を書く規則のひな形と、変更度が求める段階のスコープの説明を含む。
    const config = String(
      await view.evaluate(`document.querySelector('#gateway-config').textContent`),
    )
    expect(config).toContain('rules:\n      tools:\n        read_document:\n          impact: none')

    // デモのゲートウェイは、閲覧を none、更新を reversible、削除を irreversible とする規則で起動する。
    const started = await post('/api/gateway', {
      gateway_client_id: gatewayClientID,
      gateway_client_secret: gatewaySecret,
    })
    expect(started.steps.at(-1)).toMatchObject({ outcome: 'allowed' })

    // セルフホスト型の規則は Gateway の設定にあるので、IdMagic でツールを登録せず、接続先の画面へ進む。
    await clickLinkByText(view, 'documents')
    await waitForPage(view, 'admin-mcp-resource-server-detail')

    // 一つの登録画面で Agent と公開鍵の認証を作り、使う接続先を選ぶ。割当は接続先の画面で行う。Agent ID は控えない。
    const name = `社内文書アシスタント-${Date.now()}`
    await view.navigate(`${uiOrigin}/realms/default/admin/agents/new`)
    await waitForPage(view, 'admin-agent-create')
    await setInputValue(view, '#agent-name', name)
    await setInputValue(view, '#agent-create-public-key', state.public_key)
    await view.evaluate(
      `[...document.querySelectorAll('label')].find(node=>node.textContent.trim()===${JSON.stringify(connectionName)})?.querySelector('input[type=checkbox]')?.click()`,
    )
    await waitForText(view, `Prepare to use ${connectionName}.`)
    await clickButtonByText(view, adminAgentsDictionary.en.register)
    await waitForText(view, agentCreateFlowDictionary.en.resultHeading)
    const agentClientID = String(
      await view.evaluate(
        `document.querySelector('#agent-deployment-values [data-value="client-id"] code')?.textContent ?? ''`,
      ),
    )
    expect(agentClientID).not.toBe('')
    expect(
      await view.evaluate(`document.querySelector('#agent-deployment-values').textContent`),
    ).toContain(resource)
    await clickLinkByText(view, `${agentCreateFlowDictionary.en.resultAssign}: ${connectionName}`)
    await waitForPage(view, 'admin-mcp-resource-server-detail')
    const serverPath = new URL(view.url).pathname
    await assignStage(view, serverPath, 'agent', name, 'use_read')

    // 読み取りだけを割り当てた状態で接続する。スコープを省略した発行は、段階のスコープを現在の割当に絞る。
    const connected = await post('/api/connect', { agent_client_id: agentClientID })
    expect(connected.steps.at(-1)).toMatchObject({ outcome: 'allowed' })
    expect(connected.steps.at(-1)?.evidence).toContain('mcp.read')
    expect(connected.steps.at(-1)?.evidence).not.toContain('mcp.write')
    expect(await last('read-public')).toMatchObject({ outcome: 'allowed', executed: true })
    expect(await last('read-secret')).toMatchObject({ outcome: 'allowed', executed: true })
    expect(await last('write')).toMatchObject({ outcome: 'denied', executed: false })
    expect(await last('delete')).toMatchObject({ outcome: 'denied', executed: false })

    // 元に戻せる変更まで広げても、手元のトークンは mcp.write を持たない。デモの Agent は insufficient_scope を
    // 受けてトークンを取り直し、送り直した更新が通る。段階が覆わない削除は、取り直しても拒否のまま。
    await assignStage(view, serverPath, 'agent', name, 'use_reversible')
    const widened = (await post('/api/run', { scenario: 'write' })).steps
    expect(widened.map(({ outcome, executed }) => ({ outcome, executed }))).toEqual([
      { outcome: 'denied', executed: false },
      { outcome: 'allowed', executed: false },
      { outcome: 'allowed', executed: true },
    ])
    expect(widened[1]?.evidence).toContain('mcp.write')
    expect(widened[1]?.evidence).not.toContain('mcp.destructive')
    expect(await last('delete')).toMatchObject({ outcome: 'denied', executed: false })

    // すべてへ広げると、取り直したトークンの削除が割当を通る。デモのゲートウェイの規則が削除に人の承認を
    // 求めるので (REQ-MCPGATEWAY-017)、文書サーバーへは届かず、承認を求める明細の付いた拒否になる。
    // 割当で止まる拒否には明細が付かないので、説明の違いで二つを見分ける。
    await assignStage(view, serverPath, 'agent', name, 'use_all')
    const approvalRequired = await last('delete')
    expect(approvalRequired).toMatchObject({ outcome: 'denied', executed: false })
    expect(approvalRequired?.detail).toContain('人の承認が必要')

    // 元に戻せる変更まで狭めると、mcp.destructive を持つ手元のトークンでも次の依頼から削除を割当で拒否し、更新は許可したままにする。
    await assignStage(view, serverPath, 'agent', name, 'use_reversible')
    const narrowed = await last('delete')
    expect(narrowed).toMatchObject({ outcome: 'denied', executed: false })
    expect(narrowed?.detail).not.toContain('人の承認が必要')
    expect(await last('write')).toMatchObject({ outcome: 'allowed', executed: true })
  } finally {
    await view.close?.()
    demo.kill()
    await demo.exited
    rmSync(binary, { force: true })
  }
}, 240_000)
