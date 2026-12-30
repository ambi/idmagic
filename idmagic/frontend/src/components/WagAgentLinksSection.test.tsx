import type { AgentSummaryResponse, WagAgentLinkResponse, WagProviderResponse } from '../types'
import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import { afterEach, expect, it } from 'bun:test'
import { restoreGlobals, stubGlobal } from '../test/globals'
import { renderWithRouter } from '../test/renderWithRouter'
import { WagAgentLinksSection } from './WagAgentLinksSection'
import { wagAgentLinksDictionary } from './WagAgentLinksSection.i18n'
import { parseWagClaims } from './wagLinkForm'

const t = wagAgentLinksDictionary.en
const provider: WagProviderResponse = {
  id: 'p1',
  name: 'Platform',
  issuer: 'https://issuer.example',
  profile: 'claude_managed_agents',
  identity_claim: 'agent_id',
  enabled: true,
}
const agent = { id: 'a1', name: 'Writer', status: 'active' } as AgentSummaryResponse
const individual: WagAgentLinkResponse = {
  id: 'l1',
  provider_id: 'p1',
  agent_id: 'a1',
  subject: 'agent_1',
  enabled: true,
  created_at: '2026-01-01T00:00:00Z',
}
const everyone: WagAgentLinkResponse = {
  id: 'l2',
  provider_id: 'p1',
  claims: [],
  enabled: false,
  created_at: '2026-01-01T00:00:00Z',
}
const refusal = (externalSubject: string, reason = 'agent_not_linked', providerId = 'p1') => ({
  id: externalSubject,
  type: 'WorkloadAuthorizationGrantExchanged',
  occurred_at: '2026-12-27T00:00:00Z',
  payload: { externalSubject, reason, providerId },
})
afterEach(restoreGlobals)

// serve は対応付けの API を保存先のように答え、変更の要求を記録する。events が undefined なら監査は失敗する。
function serve(initial: WagAgentLinkResponse[], events?: ReturnType<typeof refusal>[]) {
  let links = initial
  const changes: { method: string; url: string; body?: Record<string, unknown> }[] = []
  stubGlobal('fetch', async (input: string, init?: RequestInit) => {
    const url = String(input)
    const method = init?.method ?? 'GET'
    if (method !== 'GET') {
      const body = init?.body ? JSON.parse(String(init.body)) : undefined
      changes.push({ method, url, ...(body ? { body } : {}) })
      if (method === 'DELETE') {
        links = links.filter(({ id }) => !url.endsWith(id))
        return new Response(null, { status: 204 })
      }
      if (method === 'PATCH') {
        links = links.map((link) => (url.endsWith(link.id) ? { ...link, ...body } : link))
        return Response.json(links[0])
      }
      const created = { id: 'l9', enabled: true, ...body } as WagAgentLinkResponse
      links = [...links, created]
      return Response.json(created, { status: 201 })
    }
    if (url.includes('/wag-agent-links')) return Response.json({ agent_links: links })
    if (url.includes('/wag-providers')) return Response.json({ providers: [provider] })
    if (url.includes('/audit-events')) {
      const headers = Object.fromEntries(
        ['Total-Items', 'Total-Pages', 'Current-Page', 'Page-Size'].map((name) => [
          `Pagination-${name}`,
          '1',
        ]),
      )
      return events ? Response.json({ events }, { headers }) : Response.json({}, { status: 503 })
    }
    return Response.json({ agents: [agent] })
  })
  return changes
}

async function choose(label: string, option: string) {
  const input = screen.getByRole('combobox', { name: label })
  fireEvent.mouseDown(input)
  fireEvent.change(input, { target: { value: option } })
  fireEvent.click(await screen.findByRole('option', { name: option }))
}

//spec:covers REQ-WORKLOADIDENTITY-030: 対応先のない個体を監査から示し、その値を入れた状態から個別の対応付けを追加できる。
it('links an individual that was refused for having no agent', async () => {
  const changes = serve(
    [individual],
    [
      refusal('agent_2'),
      refusal('agent_2'),
      refusal('agent_1'),
      refusal('agent_3', 'replayed'),
      refusal('agent_4', 'agent_not_linked', 'other'),
    ],
  )
  await renderWithRouter(<WagAgentLinksSection csrfToken="csrf" provider={provider} />)
  const unlinked = await screen.findByRole('region', { name: t.unlinked })
  expect(within(unlinked).getAllByRole('listitem')).toHaveLength(1)
  fireEvent.click(within(unlinked).getByRole('button', { name: `${t.linkThis}: agent_2` }))
  expect(screen.getByLabelText(t.individualValue.replace('{claim}', 'agent_id'))).toHaveValue(
    'agent_2',
  )
  expect(screen.getByRole('button', { name: t.addLink })).toBeDisabled()
  await choose(t.selectAgent, 'Writer')
  fireEvent.click(screen.getByRole('button', { name: t.addLink }))
  expect(await screen.findByText(t.linkSaved)).toBeInTheDocument()
  expect(changes.map(({ body }) => body)).toEqual([
    { provider_id: 'p1', agent_id: 'a1', subject: 'agent_2' },
  ])
  expect(await screen.findByText(t.unlinkedEmpty)).toBeInTheDocument()
})

//spec:covers REQ-WORKLOADIDENTITY-030: 空の条件は発行元のすべての個体が対象になることを警告し、条件を完全一致の組として送る。
it('warns about an empty condition and sends exact claim matches', async () => {
  const changes = serve([], [])
  await renderWithRouter(<WagAgentLinksSection csrfToken="csrf" agent={agent} />)
  await screen.findByText(t.linksEmpty)
  fireEvent.click(screen.getByRole('radio', { name: t.linkCondition }))
  expect(screen.getByText(t.everyWarning)).toBeInTheDocument()
  await choose(t.selectProvider, 'Platform')
  fireEvent.change(screen.getByLabelText(t.conditions), {
    target: { value: 'workspace= eng\ntier=a=b' },
  })
  expect(screen.queryByText(t.everyWarning)).toBeNull()
  fireEvent.click(screen.getByRole('button', { name: t.addLink }))
  await waitFor(() => expect(changes).toHaveLength(1))
  expect(changes[0]!.body).toEqual({
    provider_id: 'p1',
    agent_id: 'a1',
    claims: [
      { name: 'workspace', value: ' eng' },
      { name: 'tier', value: 'a=b' },
    ],
  })
})

it('rejects conditions the server would refuse', () => {
  for (const input of ['workspace', '=x', 'a=', 'a=1\na=2', 'iss=x', 'nickname=x', 'jti=x']) {
    expect(parseWagClaims(input)).toBeUndefined()
  }
  const lines = (count: number) =>
    Array.from({ length: count }, (_, index) => `c${index}=v`).join('\n')
  expect(parseWagClaims(lines(8))).toHaveLength(8)
  expect(parseWagClaims(lines(9))).toBeUndefined()
})

//spec:covers REQ-WORKLOADIDENTITY-030: 選び方、対象、対応先、状態を示し、個別の削除では条件へ移ることを警告し、確認の後にだけ変更する。
it('explains what deleting an individual link allows before deleting it', async () => {
  const changes = serve([individual, everyone], [])
  await renderWithRouter(<WagAgentLinksSection csrfToken="csrf" provider={provider} />)
  const cells = (await screen.findAllByRole('row'))
    .slice(1)
    .map((row) => [...row.querySelectorAll('td')].slice(0, 4).map((cell) => cell.textContent))
  expect(cells).toEqual([
    [t.linkIndividual, 'agent_1', 'Writer', t.enabled],
    [t.linkCondition, t.linkEvery, t.linkAgentDeleted, t.disabled],
  ])
  fireEvent.click(screen.getByRole('button', { name: `${t.disable}: agent_1` }))
  fireEvent.click(within(screen.getByRole('dialog')).getByRole('button', { name: t.disable }))
  await waitFor(() => expect(changes).toHaveLength(1))
  fireEvent.click(await screen.findByRole('button', { name: `${t.delete}: agent_1` }))
  expect(screen.getByRole('dialog')).toHaveTextContent(t.deleteIndividualWarning)
  expect(changes).toHaveLength(1)
  fireEvent.click(within(screen.getByRole('dialog')).getByRole('button', { name: t.delete }))
  expect(await screen.findByText(t.linkDeleted)).toBeInTheDocument()
  expect(changes.map(({ method, body }) => [method, body])).toEqual([
    ['PATCH', { enabled: false }],
    ['DELETE', undefined],
  ])
})

//spec:covers REQ-WORKLOADIDENTITY-030: 直近の交換の記録を読めなくても、対応付けの操作は使える。
it('keeps link management available when recent exchanges cannot be read', async () => {
  serve([individual])
  await renderWithRouter(<WagAgentLinksSection csrfToken="csrf" provider={provider} />)
  expect(await screen.findByText(t.unlinkedUnavailable)).toBeInTheDocument()
  expect(screen.getByRole('button', { name: `${t.disable}: agent_1` })).toBeEnabled()
  expect(screen.getByRole('form', { name: t.addLink })).toBeInTheDocument()
})
