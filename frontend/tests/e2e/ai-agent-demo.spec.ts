import { adminAgentsDictionary } from '../../src/features/admin-agents/AdminAgentsPage.i18n'
import { adminApplicationsDictionary } from '../../src/features/admin-applications/AdminApplicationsPage.i18n'
import { adminMcpResourceServersDictionary } from '../../src/features/admin-mcp-resource-servers/AdminMcpResourceServersPage.i18n'
import { agentAccessDictionary } from '../../src/features/admin-authorization/agentAccess.i18n'
import { agentResourcesDictionary } from '../../src/features/admin-agents/agentResources.i18n'
import { expect, test } from 'bun:test'
import { rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { spawn, spawnSync } from 'bun'
import {
  clickButtonByText,
  clickElementByAriaLabel,
  clickEnabledButtonByText,
  clickLinkByText,
  clickMenuItemByText,
  navigateAndLogin,
  openWebView,
  publishDocumentViewerModel,
  setInputValue,
  setSelectValue,
  selectOptionByLabel,
  selectedOptionLabel,
  uiOrigin,
  waitForPage,
  waitForText,
  waitForUp,
} from './fixtures'

const root = resolve(dirname(fileURLToPath(import.meta.url)), '../../..')
// 全 spec が同じテナントを共有し、デモの事前設定も同じ表示名で登録するので、表示名で選ぶ接続先を実行ごとに一意にする。
const connectionName = `社内文書 MCP ${Date.now()}`
const demoOrigin = 'http://127.0.0.1:5185'

type DemoState = {
  public_key: string
  resource: string
  scope: string
  read_scope: string
  write_scope: string
  public_document: string
  secret_document: string
}
type Step = { title: string; outcome: string; executed: boolean }

async function run(scenario: string): Promise<Step[]> {
  const response = await fetch(`${demoOrigin}/api/run`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ scenario }),
  })
  const body = (await response.json()) as { steps: Step[] }
  expect(response.status).toBe(200)
  return body.steps
}

function fieldValue(view: Bun.WebView, label: string): Promise<string> {
  return view.evaluate(`(() => {
    const node = [...document.querySelectorAll('label')].find((item) => item.textContent?.trim() === ${JSON.stringify(label)})
    const box = node?.parentElement
    return box?.querySelector('code')?.textContent?.trim() ?? box?.querySelector('input')?.value ?? ''
  })()`) as Promise<string>
}

//spec:covers REQ-IDMANAGEMENT-103, REQ-IDMANAGEMENT-104, REQ-AUTHORIZATION-014: 画面で資格情報と直接付与を設定し、実在のゲートウェイ越しの許可、拒否、停止を観測する。
test('administrator governs a real agent from the console', async () => {
  // go run は子プロセスを残すので、kill が本体へ届くように先にビルドして直接起動する。
  const binary = join(tmpdir(), `idmagic-agent-demo-${process.pid}`)
  const built = spawnSync(['go', 'build', '-o', binary, './examples/agent-demo'], { cwd: root })
  if (built.exitCode !== 0) {
    throw new Error(`go build failed: ${built.stderr.toString()}`)
  }
  const demo = spawn(
    [binary, '-realm', `${uiOrigin}/realms/default`, '-listen', '127.0.0.1:5185'],
    { cwd: root, stdout: 'ignore', stderr: 'ignore' },
  )
  const view = await openWebView({ width: 1440, height: 2000 })
  try {
    await waitForUp(`${demoOrigin}/api/state`)
    const state = (await (await fetch(`${demoOrigin}/api/state`)).json()) as DemoState

    // 統制なしでは、機密の読み取りも削除も上流で実行される。
    const unmanaged = await run('unmanaged')
    expect(unmanaged.map((item) => item.executed)).toEqual([true, true, true])

    // 手順 1：文書の閲覧を含む認可モデルを発行する。
    await navigateAndLogin(
      view,
      '/realms/default/admin/authorization/model/edit',
      'admin-authorization-model-edit',
    )
    await publishDocumentViewerModel(view)

    // 手順 2：ゲートウェイのサービスを登録する。スコープは空のまま。
    await view.navigate(`${uiOrigin}/realms/default/admin/applications/new`)
    const gatewayName = `文書ゲートウェイ-${Date.now()}`
    await setInputValue(view, '#app-name', gatewayName)
    await view.evaluate(
      `[...document.querySelectorAll('button')].find((node) => node.textContent?.includes(${JSON.stringify(adminApplicationsDictionary.en.serviceKindSectionHeading)}))?.click()`,
    )
    await clickEnabledButtonByText(view, adminApplicationsDictionary.en.add)
    await waitForText(view, adminMcpResourceServersDictionary.en.resultSecret)
    const gatewayClientID = await fieldValue(
      view,
      adminApplicationsDictionary.en.clientIdFieldLabel,
    )
    const gatewaySecret = await fieldValue(view, adminMcpResourceServersDictionary.en.resultSecret)
    expect(gatewayClientID).not.toBe('')
    expect(gatewaySecret).not.toBe('')

    // 作成したサービスの詳細を開ける（セッション切れの誤表示の回帰）。
    await view.navigate(`${uiOrigin}/realms/default/admin/applications`)
    await waitForPage(view, 'admin-applications')
    const serviceID = String(
      await view.evaluate(`fetch('/realms/default/api/admin/v1/applications?limit=200')
        .then((response) => response.json())
        .then((body) => body.applications.find((app) => app.protocol?.client_id === ${JSON.stringify(gatewayClientID)})?.id)`),
    )
    await view.navigate(`${uiOrigin}/realms/default/admin/applications/${serviceID}`)
    await waitForPage(view, 'admin-application-detail')

    // 手順 3：保護する MCP サーバーを行の入力で登録する。
    await view.navigate(`${uiOrigin}/realms/default/admin/mcp-resource-servers/new`)
    await setInputValue(view, '#resource', state.resource)
    await setInputValue(view, '#name', connectionName)
    await setInputValue(view, '#scopes', state.read_scope)
    // 評価用のクライアントは手順 2 のサービスを選ぶ。選択肢は開くまで描画されないので、
    // setSelectValue が開いた一覧に項目が現れるのを待つ。
    await setSelectValue(view, '#evaluator-client', gatewayClientID)
    await view.evaluate(
      `[...document.querySelectorAll('summary')].find(node=>node.textContent===${JSON.stringify(adminMcpResourceServersDictionary.en.legacyRuleAdd)})?.click()`,
    )
    await clickButtonByText(view, adminMcpResourceServersDictionary.en.legacyRuleAdd)
    await setInputValue(view, '#rule-type-0', 'document')
    await setInputValue(view, '#rule-relation-0', 'viewer')
    await view.evaluate(`document.querySelector('form button[type="submit"]').click()`)
    await waitForText(view, adminMcpResourceServersDictionary.en.resultHeading)

    // 手順 4：エージェントを登録する。
    const name = `社内文書アシスタント-${Date.now()}`
    await view.navigate(`${uiOrigin}/realms/default/admin/agents/new`)
    await setInputValue(view, '#agent-name', name)
    // 認証用クライアントは手順 5 で資格情報の画面から作る。
    await view.evaluate(
      `document.querySelector('input[name="auth-method"][value="later"]').click()`,
    )
    await clickButtonByText(view, adminAgentsDictionary.en.register)
    await waitForPage(view, 'admin-agent-detail')
    const detailURL = view.url
    const agentID = decodeURIComponent(new URL(detailURL).pathname.split('/').pop() ?? '')

    // 手順 5：PEM の公開鍵を貼り、登録済みの認証上限を使ってクレデンシャルを作る。
    await view.navigate(`${detailURL}/credentials`)
    await setInputValue(view, '#agent-public-key', state.public_key)
    await clickEnabledButtonByText(view, adminAgentsDictionary.en.createKeyCredential)
    await waitForText(view, adminAgentsDictionary.en.credentialBound)
    const agentClientID = String(
      await view.evaluate(`document.querySelector('li code')?.textContent ?? ''`),
    )
    expect(agentClientID).not.toBe('')

    // 手順 6：対象と Agent の選択で付与する。ID は入力しない。
    await view.navigate(detailURL)
    await waitForPage(view, 'admin-agent-detail')
    await view.evaluate(`document.querySelector('main a[href$="/resources"]').click()`)
    await waitForPage(view, 'admin-agent-resources')
    await clickLinkByText(view, agentResourcesDictionary.en.advanced)
    await waitForPage(view, 'admin-agent-access')
    await clickLinkByText(view, agentAccessDictionary.en.add)
    await waitForPage(view, 'admin-agent-access-create')
    const serverID = await selectOptionByLabel(view, '#access-connection', connectionName)
    await setSelectValue(view, '#access-permission', 'document:viewer')
    await setInputValue(view, '#access-resource', state.public_document)
    expect(await selectedOptionLabel(view, '#access-agent')).toBe(name)
    await clickEnabledButtonByText(view, agentAccessDictionary.en.grant)
    await waitForPage(view, 'admin-agent-access')
    await waitForText(view, agentAccessDictionary.en.granted)
    await waitForText(view, state.public_document)

    // 従来の文書別の経路で接続する。デモの画面は通常の管理の流れだけを案内するので、接続は API で行う。
    const connectResponse = await fetch(`${demoOrigin}/api/connect`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        catalog: false,
        agent_client_id: agentClientID,
        gateway_client_id: gatewayClientID,
        gateway_client_secret: gatewaySecret,
      }),
    })
    const connected = (await connectResponse.json()) as { steps: Step[] }
    expect(connected.steps.at(-1)).toMatchObject({ outcome: 'allowed' })
    await view.navigate(`${demoOrigin}/`)
    await waitForText(view, '設定済みで始める')
    await clickButtonByText(view, '給与テーブルを読む')
    await waitForText(view, 'ゲートウェイが止めました')

    const allowed = (await run('read-public')).at(-1)
    expect(allowed).toMatchObject({ outcome: 'allowed', executed: true })
    expect((await run('read-secret')).at(-1)).toMatchObject({ outcome: 'denied', executed: false })
    expect((await run('delete')).at(-1)).toMatchObject({ outcome: 'denied', executed: false })

    // 給与テーブルへの直接の関係を足すと、トークンを取り直さずに読める。
    await view.navigate(
      `${uiOrigin}/realms/default/admin/authorization/access/new?agent=${encodeURIComponent(agentID)}`,
    )
    await waitForPage(view, 'admin-agent-access-create')
    await setSelectValue(view, '#access-connection', serverID)
    await setSelectValue(view, '#access-permission', 'document:viewer')
    await setInputValue(view, '#access-resource', state.secret_document)
    await clickEnabledButtonByText(view, agentAccessDictionary.en.grant)
    await waitForPage(view, 'admin-agent-access')
    await waitForText(view, state.secret_document)
    const granted = await run('read-secret')
    expect(granted).toHaveLength(1)
    expect(granted[0]).toMatchObject({ outcome: 'allowed', executed: true })

    // 取消は給与テーブルだけに効き、就業規則の付与は残る。
    await view.evaluate(`(() => {
      const row = [...document.querySelectorAll('tbody tr')].find(node => node.textContent.includes(${JSON.stringify(state.secret_document)}))
      row.querySelector('button').click()
    })()`)
    await waitForText(view, agentAccessDictionary.en.revokeTitle)
    await view.evaluate(`document.querySelector('[role="dialog"] button:last-child').click()`)
    await waitForText(view, agentAccessDictionary.en.revoked)
    expect((await run('read-secret')).at(-1)).toMatchObject({ outcome: 'denied', executed: false })
    expect((await run('read-public')).at(-1)).toMatchObject({ outcome: 'allowed', executed: true })

    // 停止は発行済みのトークンと新しい発行の両方に効く。
    await view.navigate(detailURL)
    await waitForPage(view, 'admin-agent-detail')
    await clickElementByAriaLabel(view, adminAgentsDictionary.en.agentActionsAriaLabel)
    await clickMenuItemByText(view, adminAgentsDictionary.en.disable)
    await waitForText(view, adminAgentsDictionary.en.statusDisabled)
    const stopped = await run('after-stop')
    expect(stopped[0]).toMatchObject({ outcome: 'denied', executed: false })
    expect(stopped[1]).toMatchObject({ outcome: 'denied' })
    expect(stopped).toHaveLength(2)

    // 有効に戻すと、新しいトークンで再び読める。
    await clickElementByAriaLabel(view, adminAgentsDictionary.en.agentActionsAriaLabel)
    await clickMenuItemByText(view, adminAgentsDictionary.en.enable)
    await waitForText(view, adminAgentsDictionary.en.statusActive)
    // iat は秒単位なので、無効化の時刻と同じ秒に発行したトークンは失効の側に数えられる。次の秒まで待つ。
    await Bun.sleep(1100)
    const resumed = await run('after-stop')
    expect(resumed.at(-1)).toMatchObject({ outcome: 'allowed', executed: true })
  } finally {
    await view.close?.()
    demo.kill()
    await demo.exited
    rmSync(binary, { force: true })
  }
}, 240_000)
