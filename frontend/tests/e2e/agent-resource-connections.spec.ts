import { adminAgentsDictionary } from '../../src/features/admin-agents/AdminAgentsPage.i18n'
import { adminMcpResourceServersDictionary } from '../../src/features/admin-mcp-resource-servers/AdminMcpResourceServersPage.i18n'
import { adminMcpResourceServerDetailDictionary } from '../../src/features/admin-mcp-resource-servers/AdminMcpResourceServerDetailPage.i18n'
import { agentAccessDictionary } from '../../src/features/admin-agents/AdminAgentAccessPage.i18n'
import { agentResourcesDictionary } from '../../src/features/admin-agents/agentResources.i18n'
import { expect, test } from 'bun:test'
import {
  chooseSearchOption,
  clickButtonByText,
  demo,
  selectOptionByLabel,
  clickLinkByText,
  navigateAndLogin,
  openWebView,
  setInputValue,
  setSelectValue,
  uiOrigin,
  waitForPage,
  waitForText,
} from './fixtures'
import { assignStage, connectionPath } from './mcp-connection'

const detail = adminMcpResourceServerDetailDictionary.en

//spec:covers REQ-OAUTH2-119, REQ-OAUTH2-120, REQ-IDMANAGEMENT-106: 接続先の画面で Agent に段階を割り当てて取り消し、実行の確認の結論が評価 API の判定と一致し、Agent 詳細から権限の材料を再取得する。
test('administrator assigns a stage to an agent on the connection page', async () => {
  const view = await openWebView({ width: 1440, height: 1800 })
  try {
    const suffix = String(Date.now())
    const connection = `Documents-${suffix}`
    await navigateAndLogin(
      view,
      '/realms/default/admin/mcp-resource-servers/new',
      'admin-mcp-resource-server-create',
    )
    await setInputValue(view, '#resource', `https://catalog-${suffix}.example/mcp`)
    await setInputValue(view, '#name', connection)
    await setInputValue(view, '#scopes', 'documents:read')
    // Gateway を使わない接続先として登録し、登録後に一覧へ戻る。
    await setSelectValue(view, '#evaluator-client', '')
    await clickButtonByText(view, adminMcpResourceServersDictionary.en.ruleAdd)
    await setInputValue(view, '#tool-name-0', 'read_document')
    await setInputValue(view, '#tool-label-0', 'Read documents')
    expect(await view.evaluate(`document.querySelector('#rule-type-0')===null`)).toBe(true)
    await view.evaluate(`document.querySelector('form button[type="submit"]').click()`)
    await waitForPage(view, 'admin-mcp-resource-servers')
    const serverPath = await connectionPath(view, connection)
    const serverID = decodeURIComponent(serverPath.split('/').at(-1) ?? '')

    await view.navigate(`${uiOrigin}/realms/default/admin/agents/new`)
    await waitForPage(view, 'admin-agent-create')
    const agentName = `Catalog assistant-${suffix}`
    await setInputValue(view, '#agent-name', agentName)
    // 認証用クライアントはこのテストでは作らない。
    await view.evaluate(
      `document.querySelector('input[name="auth-method"][value="later"]').click()`,
    )
    await clickButtonByText(view, adminAgentsDictionary.en.register)
    await waitForPage(view, 'admin-agent-detail')
    const detailPath = String(await view.evaluate('window.location.pathname'))

    // 変更度を登録していないツールは「すべて」の段階にだけ含まれる。
    await assignStage(view, serverPath, 'agent', agentName, 'use_all')

    // 本人の割当がない利用者と割当のある Agent の組は、どの段階も「本人の割当が足りない」になり、
    // 同じ組を評価 API に直接問うた判定と一致する (REQ-OAUTH2-120)。
    const conclusions = async () => {
      await chooseSearchOption(view, detail.checkUser, demo.username, demo.username)
      await selectOptionByLabel(view, '#check-agent', agentName)
      await clickButtonByText(view, detail.checkRun)
      await waitForText(view, detail.checkConclusion)
      return view.evaluate<string[][]>(
        `[...document.querySelectorAll('section[aria-labelledby="execution-check"] tbody tr')].map((row) => [...row.cells].map((cell) => cell.textContent.trim()))`,
      )
    }
    const evaluate = (relation: string) =>
      view.evaluate<{ pair: boolean; user: boolean; agent: boolean }>(`(async () => {
        const api = await import('/src/api.ts')
        const account = await api.request('/api/auth/account')
        const user = (await api.listAdminUsers()).find((candidate) => candidate.preferred_username === ${JSON.stringify(demo.username)})
        const agent = (await api.listAdminAgents()).find((candidate) => candidate.name === ${JSON.stringify(agentName)})
        const check = async (subject_type, subject_id, actor_chain) => (await api.checkAccess(account.csrf_token, {
          resource_type: 'idmagic_mcp_operation', resource_id: ${JSON.stringify(serverID)}, relation: ${JSON.stringify(relation)},
          subject_type, subject_id, ...(actor_chain ? { actor_chain } : {}),
        })).permitted
        return {
          pair: await check('user', user.id, [{ type: 'agent', id: agent.id }]),
          user: await check('user', user.id),
          agent: await check('agent', agent.id),
        }
      })()`)
    expect(await conclusions()).toEqual([
      [detail.stageUseRead, detail.conclusionUserMissing],
      [detail.stageUseReversible, detail.conclusionUserMissing],
      [detail.stageUseAll, detail.conclusionUserMissing],
    ])
    expect(await evaluate('use_all')).toEqual({ pair: false, user: false, agent: true })

    // 本人に「読み取りだけ」を割り当てると、その段階だけ「実行できる」になり、評価 API も組を許可する。
    await assignStage(view, serverPath, 'user', demo.username, 'use_read')
    expect(await conclusions()).toEqual([
      [detail.stageUseRead, detail.conclusionAllowed],
      [detail.stageUseReversible, detail.conclusionUserMissing],
      [detail.stageUseAll, detail.conclusionUserMissing],
    ])
    expect(await evaluate('use_read')).toEqual({ pair: true, user: true, agent: true })
    expect(await evaluate('use_reversible')).toEqual({ pair: false, user: false, agent: true })

    await view.navigate(`${uiOrigin}${detailPath}/access`)
    await waitForPage(view, 'admin-agent-access')
    await waitForText(view, agentAccessDictionary.en.help)
    await waitForText(view, agentAccessDictionary.en.noDelegations)
    const assignedRow = await view.evaluate(
      `[...document.querySelectorAll('tbody tr')].find(row=>row.textContent.includes(${JSON.stringify(connection)}))?.textContent`,
    )
    expect(String(assignedRow)).toContain('Read documents')
    expect(String(assignedRow)).toContain(agentAccessDictionary.en.assigned)
    expect(String(assignedRow)).toContain('documents:read')
    expect(await view.evaluate(`document.querySelector('form')===null`)).toBe(true)

    await view.navigate(`${uiOrigin}${detailPath}/resources`)
    await waitForPage(view, 'admin-agent-resources')
    await waitForText(view, connection)
    await waitForText(view, agentResourcesDictionary.en.stageUseAll)
    expect(await view.evaluate(`document.querySelector('form')===null`)).toBe(true)
    await clickLinkByText(view, agentResourcesDictionary.en.openConnection)
    await waitForPage(view, 'admin-mcp-resource-server-detail')

    await view.evaluate(
      `[...document.querySelectorAll('tbody tr')].find(row=>row.textContent.includes(${JSON.stringify(agentName)}))?.querySelectorAll('button').forEach(button=>{ if (button.textContent.trim()===${JSON.stringify(detail.revoke)}) button.click() })`,
    )
    await clickButtonByText(view, detail.revokeConfirm)
    await waitForText(view, detail.revoked.replace('{name}', agentName))
    await view.navigate(`${uiOrigin}${detailPath}/resources`)
    await waitForPage(view, 'admin-agent-resources')
    await waitForText(view, agentResourcesDictionary.en.noAccess)
    await view.navigate(`${uiOrigin}${detailPath}/access`)
    await waitForPage(view, 'admin-agent-access')
    const removedRow = await view.evaluate(
      `[...document.querySelectorAll('tbody tr')].find(row=>row.textContent.includes(${JSON.stringify(connection)}))?.textContent`,
    )
    expect(String(removedRow)).toContain(agentAccessDictionary.en.unassigned)

    await view.navigate(`${uiOrigin}${serverPath}/edit`)
    await waitForPage(view, 'admin-mcp-resource-server-edit')
    await setInputValue(view, '#tool-label-0', 'Read reviewed documents')
    await clickButtonByText(view, adminMcpResourceServersDictionary.en.update)
    await waitForPage(view, 'admin-mcp-resource-servers')
    await view.navigate(`${uiOrigin}${detailPath}/access`)
    await waitForPage(view, 'admin-agent-access')
    await waitForText(view, 'Read reviewed documents')
  } finally {
    view.close()
  }
}, 90_000)
