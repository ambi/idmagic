import { adminAgentsDictionary } from '../../src/features/admin-agents/AdminAgentsPage.i18n'
import { adminMcpResourceServersDictionary } from '../../src/features/admin-mcp-resource-servers/AdminMcpResourceServersPage.i18n'
import { mcpAssignmentsDictionary } from '../../src/features/mcp-assignments/mcpAssignments.i18n'
import { agentAccessDictionary } from '../../src/features/admin-agents/AgentAccessSection.i18n'
import { agentResourcesDictionary } from '../../src/features/admin-agents/agentResources.i18n'
import { expect, test } from 'bun:test'
import {
  clickButtonByText,
  demo,
  navigateAndLogin,
  openWebView,
  setInputValue,
  uiOrigin,
  waitForPage,
  waitForText,
} from './fixtures'
import { assignServer, connectionPath } from './mcp-connection'

//spec:covers REQ-OAUTH2-119, REQ-IDMANAGEMENT-106, REQ-IDMANAGEMENT-120: MCP サーバーの画面で割り当てた Agent とユーザーの組だけを評価 API が許可し、Agent の画面から同じ割当を取り消して、詳細で権限の材料を再取得する。
test('administrator assigns an agent and a user and revokes from the agent page', async () => {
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
    await setInputValue(view, '#scopes', 'docs.read docs.write')
    // 登録に続けて割当の画面が開く。
    await view.evaluate(`document.querySelector('form button[type="submit"]').click()`)
    await waitForPage(view, 'admin-mcp-resource-server-detail')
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

    await assignServer(view, serverPath, 'agent', agentName)

    // 評価 API に、本人だけ、Agent だけ、二者の組をそれぞれ問う。
    const evaluate = (scope: string) =>
      view.evaluate<{ pair: boolean; user: boolean; agent: boolean }>(`(async () => {
        const api = await import('/src/api.ts')
        const account = await api.request('/api/auth/account')
        const user = (await api.listAdminUsers()).find((candidate) => candidate.preferred_username === ${JSON.stringify(demo.username)})
        const agent = (await api.listAdminAgents()).find((candidate) => candidate.name === ${JSON.stringify(agentName)})
        const check = async (subject_type, subject_id, actor_chain) => (await api.checkAccess(account.csrf_token, {
          resource_type: 'idmagic_mcp_operation', resource_id: ${JSON.stringify(serverID)}, relation: 'use', scope: ${JSON.stringify(scope)},
          subject_type, subject_id, ...(actor_chain ? { actor_chain } : {}),
        })).permitted
        return {
          pair: await check('user', user.id, [{ type: 'agent', id: agent.id }]),
          user: await check('user', user.id),
          agent: await check('agent', agent.id),
        }
      })()`)
    expect(await evaluate('docs.read')).toEqual({ pair: false, user: false, agent: true })

    // 本人には docs.read だけを割り当てると、組にもそのスコープだけを許可する。
    await assignServer(view, serverPath, 'user', demo.username, ['docs.read'])
    expect(await evaluate('docs.read')).toEqual({ pair: true, user: true, agent: true })
    expect(await evaluate('docs.write')).toEqual({ pair: false, user: false, agent: true })

    await view.navigate(`${uiOrigin}${detailPath}`)
    await waitForPage(view, 'admin-agent-detail')
    await waitForText(view, agentAccessDictionary.en.help)
    await waitForText(view, agentAccessDictionary.en.noDelegations)
    const assignedRow = await view.evaluate(
      `[...document.querySelectorAll('tbody tr')].find(row=>row.textContent.includes(${JSON.stringify(connection)}))?.textContent`,
    )
    // セルフホスト型の行は、ツールの代わりにその決まる場所と、割り当てたスコープを示す。
    expect(String(assignedRow)).toContain(agentAccessDictionary.en.selfHostedTools)
    expect(String(assignedRow)).toContain('docs.read docs.write')
    expect(String(assignedRow)).not.toContain(agentAccessDictionary.en.unassigned)
    expect(await view.evaluate(`document.querySelector('form')===null`)).toBe(true)

    await view.navigate(`${uiOrigin}${detailPath}/resources`)
    await waitForPage(view, 'admin-agent-resources')
    await waitForText(view, connection)
    await waitForText(view, mcpAssignmentsDictionary.en.rangeAll)
    await view.evaluate(
      `[...document.querySelectorAll('tbody tr')].find(row=>row.textContent.includes(${JSON.stringify(connection)}))?.querySelectorAll('button').forEach(button=>{ if (button.textContent.trim()===${JSON.stringify(mcpAssignmentsDictionary.en.revoke)}) button.click() })`,
    )
    await clickButtonByText(view, mcpAssignmentsDictionary.en.revokeConfirm)
    await waitForText(view, mcpAssignmentsDictionary.en.revoked.replace('{name}', connection))
    await view.navigate(`${uiOrigin}${detailPath}/resources`)
    await waitForPage(view, 'admin-agent-resources')
    await waitForText(view, agentResourcesDictionary.en.noAccess)
    await view.navigate(`${uiOrigin}${detailPath}`)
    await waitForPage(view, 'admin-agent-detail')
    await waitForText(view, agentAccessDictionary.en.help)
    const removedRow = await view.evaluate(
      `[...document.querySelectorAll('tbody tr')].find(row=>row.textContent.includes(${JSON.stringify(connection)}))?.textContent`,
    )
    expect(String(removedRow)).toContain(agentAccessDictionary.en.unassigned)

    await view.navigate(`${uiOrigin}${serverPath}/edit`)
    await waitForPage(view, 'admin-mcp-resource-server-edit')
    await setInputValue(view, '#name', `${connection} reviewed`)
    await clickButtonByText(view, adminMcpResourceServersDictionary.en.update)
    await waitForPage(view, 'admin-mcp-resource-servers')
    await view.navigate(`${uiOrigin}${detailPath}`)
    await waitForPage(view, 'admin-agent-detail')
    await waitForText(view, agentAccessDictionary.en.help)
    await waitForText(view, `${connection} reviewed`)
  } finally {
    view.close()
  }
}, 90_000)
