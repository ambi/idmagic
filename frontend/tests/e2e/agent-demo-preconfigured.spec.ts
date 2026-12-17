import { accountApprovalsDictionary } from '../../src/features/account/AccountApprovalsPage.i18n'
import { adminAgentsDictionary } from '../../src/features/admin-agents/AdminAgentsPage.i18n'
import { adminMcpResourceServersDictionary } from '../../src/features/admin-mcp-resource-servers/AdminMcpResourceServersPage.i18n'
import { permissionImpactDictionary } from '../../src/components/PermissionImpact.i18n'
import { expect, test } from 'bun:test'
import { rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { spawn, spawnSync } from 'bun'
import {
  clickButtonByText,
  clickLinkByText,
  demo as demoAccount,
  navigateAndLogin,
  openWebView,
  setInputValue,
  uiOrigin,
  waitForPage,
  waitForText,
  waitForUp,
} from './fixtures'
import { assignStage } from './mcp-connection'

const root = resolve(dirname(fileURLToPath(import.meta.url)), '../../..')
const demoOrigin = 'http://127.0.0.1:5187'
// ほかのデモの例と同じテナントへ登録するため、接続先の URI を分ける。
const resource = 'https://docs-mcp-preconfigured.agent-demo.example/'

type Step = { title: string; outcome: string; executed: boolean; tools?: string[] }

async function post(path: string, body: unknown = {}): Promise<unknown> {
  const response = await fetch(`${demoOrigin}${path}`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  })
  const result = await response.json()
  expect(response.status, JSON.stringify(result)).toBe(200)
  return result
}

async function last(scenario: string): Promise<Step | undefined> {
  return ((await post('/api/run', { scenario })) as { steps: Step[] }).steps.at(-1)
}

//spec:covers REQ-OAUTH2-088, REQ-OAUTH2-087, REQ-IDMANAGEMENT-105, REQ-OAUTH2-083, REQ-OAUTH2-119, REQ-MCPGATEWAY-015, REQ-OAUTH2-065, REQ-MCPGATEWAY-013, REQ-IDMANAGEMENT-107: 管理者のログインだけで設定済みの開始点を作り、一覧を段階の割当で絞り、承認した削除を一度だけ転送し、Agent の詳細から判定の記録へ移る。
test('administrator starts the agent demo preconfigured and widens its stage', async () => {
  // go run は子プロセスを残すので、kill が本体へ届くように先にビルドして直接起動する。
  const binary = join(tmpdir(), `idmagic-agent-demo-preconfigured-${process.pid}`)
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
      '127.0.0.1:5187',
      '-resource',
      resource,
    ],
    { cwd: root, stdout: 'ignore', stderr: 'ignore' },
  )
  const view = await openWebView({ width: 1440, height: 2000 })
  try {
    await waitForUp(`${demoOrigin}/api/state`)
    await view.navigate(`${demoOrigin}/`)
    await waitForText(view, '設定済みで始める')

    // 自分で設定する場合の量を固定する。増えたら見直す。
    expect(await view.evaluate(`({ ...document.querySelector('#setup-counts').dataset })`)).toEqual(
      { steps: '5', decided: '3', copied: '3' },
    )

    // 管理者として一度ログインすると、デモが同じ管理 API で一式を作って接続する。
    await setInputValue(view, '#admin-username', demoAccount.username)
    await setInputValue(view, '#admin-password', demoAccount.password)
    await clickButtonByText(view, 'ログインして設定する')
    // 本文の文字列はスクリプトにも含まれるので、一覧の要素が現れるのを待つ。
    for (let attempt = 0; attempt < 120; attempt++) {
      if (
        await view.evaluate(
          `Boolean(document.querySelector('#prepared-items, #prepared-error .error'))`,
        )
      )
        break
      await Bun.sleep(500)
    }
    expect(
      await view.evaluate(`document.querySelector('#prepared-error .error')?.textContent ?? ''`),
    ).toBe('')
    const prepared = String(
      await view.evaluate(`document.querySelector('#prepared-items').innerText`),
    )
    for (const expected of [
      '評価用のクライアント',
      'ゲートウェイが報告',
      'IdMagic が作成',
      '割り当てた段階',
    ]) {
      expect(prepared).toContain(expected)
    }
    expect(await view.evaluate(`document.querySelector('#admin-password').value`)).toBe('')

    // ゲートウェイの tools/list は、割り当てた閲覧だけを返す。
    expect((await last('list-tools'))?.tools).toEqual(['read_document'])
    expect(await last('read-public')).toMatchObject({ outcome: 'allowed', executed: true })
    expect(await last('read-secret')).toMatchObject({ outcome: 'allowed', executed: true })
    expect(await last('delete')).toMatchObject({ outcome: 'denied', executed: false })

    // 二度目の設定は作り直さずに断る。
    await clickButtonByText(view, 'ログインして設定する')
    for (let attempt = 0; attempt < 40; attempt++) {
      if (await view.evaluate(`Boolean(document.querySelector('#prepared-error .error'))`)) break
      await Bun.sleep(250)
    }
    expect(
      await view.evaluate(`document.querySelector('#prepared-error .error')?.textContent ?? ''`),
    ).toContain('すでに設定済み')

    // 準備した設定の「管理画面で開く」から、作った接続先と Agent の ID を読む。
    const preparedLinks = `[...document.querySelectorAll('#prepared-items a')].map((node) => new URL(node.href).pathname)`
    const serverPath = String(
      await view.evaluate(
        `${preparedLinks}.find((path) => path.endsWith('/edit')).replace(/\\/edit$/, '')`,
      ),
    )
    const agentID = String(
      await view.evaluate(
        `${preparedLinks}.find((path) => path.endsWith('/credentials')).split('/').at(-2)`,
      ),
    )
    const agentDetailURL = `${uiOrigin}/realms/default/admin/agents/${agentID}`
    await navigateAndLogin(
      view,
      '/realms/default/admin/mcp-resource-servers',
      'admin-mcp-resource-servers',
    )
    const agentName = await view.evaluate<string>(`(async () => {
      const api = await import('/src/api.ts')
      return (await api.getAdminAgent(${JSON.stringify(decodeURIComponent(agentID))})).name
    })()`)

    // 削除に人の承認を求める。明細の種類は設定済みの開始点が「取り消せない変更」の影響で作った。
    await view.navigate(`${uiOrigin}${serverPath}/edit`)
    await waitForPage(view, 'admin-mcp-resource-server-edit')
    const deleteRow = Number(
      await view.evaluate(
        `[...document.querySelectorAll('[id^="tool-name-"]')].findIndex((node) => node.value === 'delete_document')`,
      ),
    )
    await view.evaluate(`document.querySelector('#rule-approval-${deleteRow}').click()`)
    await setInputValue(view, `#rule-detail-type-${deleteRow}`, 'document_deletion')
    await clickButtonByText(view, adminMcpResourceServersDictionary.en.update)
    await waitForPage(view, 'admin-mcp-resource-servers')

    // Agent の段階を「すべて」へ広げると、トークンを取り直さずに一覧へ更新と削除が加わる。
    await assignStage(view, serverPath, 'agent', agentName, 'use_all')
    expect((await last('list-tools'))?.tools).toEqual([
      'delete_document',
      'read_document',
      'write_document',
    ])

    // 割り当てても、承認のない削除は文書サーバーへ届かない。
    expect(await last('delete')).toMatchObject({ outcome: 'denied', executed: false })

    // Agent は拒否の明細のまま所有者へ依頼し、所有者は承認画面で影響を見て承認する。
    const started = (await post('/api/approval/start')) as { steps: Step[]; interval: number }
    expect(started.steps.at(-2)).toMatchObject({ outcome: 'denied', executed: false })
    expect(started.steps.at(-1)).toMatchObject({ outcome: 'info' })
    await view.navigate(`${uiOrigin}/realms/default/account/approvals`)
    await waitForText(view, accountApprovalsDictionary.en.approve)
    expect(String(await view.evaluate(`document.body.innerText`))).toContain(
      permissionImpactDictionary.en.irreversible,
    )
    await clickButtonByText(view, accountApprovalsDictionary.en.approve)
    await waitForText(view, 'has been approved')

    // 承認した削除は一度だけ届き、同じ要求の再送は文書サーバーへ届かない。
    let decided: { pending: boolean; steps: Step[] } = { pending: true, steps: [] }
    for (let attempt = 0; attempt < 10 && decided.pending; attempt++) {
      await Bun.sleep((started.interval + 1) * 1000)
      decided = (await post('/api/approval/poll')) as { pending: boolean; steps: Step[] }
    }
    expect(decided.steps.map(({ outcome, executed }) => ({ outcome, executed }))).toEqual([
      { outcome: 'allowed', executed: false },
      { outcome: 'allowed', executed: true },
      { outcome: 'denied', executed: false },
    ])

    // Agent の詳細から、この Agent の判定だけに絞った監査の検索へ移る。
    await view.navigate(agentDetailURL)
    await waitForPage(view, 'admin-agent-detail')
    await clickLinkByText(view, adminAgentsDictionary.en.accessDecisions)
    await waitForPage(view, 'admin-audit-events')
    await waitForText(view, 'ResourceAccessEvaluated')
  } finally {
    await view.close?.()
    demo.kill()
    await demo.exited
    rmSync(binary, { force: true })
  }
}, 240_000)
