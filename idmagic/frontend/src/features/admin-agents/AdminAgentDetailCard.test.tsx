import type { AgentSummaryResponse } from '../../types'
import { screen } from '@testing-library/react'
import { expect, test } from 'bun:test'
import { renderWithRouter } from '../../test/renderWithRouter'
import { AgentDetailCard } from './AdminAgentDetailCard'
import { adminAgentsDictionary } from './AdminAgentsPage.i18n'

const t = adminAgentsDictionary.en

const agent: AgentSummaryResponse = {
  id: 'agent/1',
  tenant_id: 'tenant-1',
  name: 'docs-assistant',
  kind: 'autonomous',
  owner_user_id: 'user-1',
  status: 'disabled',
  client_ids: [],
  created_at: '2026-11-30T00:00:00Z',
}

//spec:covers REQ-IDMANAGEMENT-107: 状態によらず、この Agent の評価の記録だけを URL の条件に持つ監査の検索へ案内する。
test('links to the access decisions of the agent in the audit search', async () => {
  await renderWithRouter(
    <AgentDetailCard agent={agent} csrfToken="" busy={false} onDeleted={() => {}} />,
  )
  const href = screen.getByRole('button', { name: t.accessDecisions }).getAttribute('href') ?? ''
  const target = new URL(href, 'https://idmagic.example')
  expect(target.pathname).toMatch(/\/admin\/audit_events$/)
  expect(target.searchParams.getAll('filter')).toEqual([
    'agent.id:eq:agent/1',
    'event.type:eq:ResourceAccessEvaluated',
  ])
})
