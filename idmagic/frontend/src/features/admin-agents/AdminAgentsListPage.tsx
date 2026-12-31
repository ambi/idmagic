import type { AgentSummaryResponse } from '../../types'
import { IconListSearch, IconPlus, IconRobot } from '@tabler/icons-react'
import { useEffect, useState } from 'react'
import { AuthenticationAPIError, listAdminAgentsPage, tenantURL } from '../../api'
import { AdminShell } from '../../components/AdminShell'
import { RowSelectButton } from '../../components/RowSelectButton'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { Card } from '../../components/ui/card'
import { PageNavigation, type PageNavigationData } from '../../components/ui/page-navigation'
import { Toast } from '../../components/ui/toast'
import { useDictionary } from '../../lib/i18n'
import { commonDictionary } from '../../lib/i18n/common.i18n'
import { AgentDetailCard } from './AdminAgentDetailCard'
import { adminAgentsDictionary } from './AdminAgentsPage.i18n'
import { approvalText, OwnerLabel, StatusBadge } from './AdminAgentsShared'
import { AgentsTabs } from '../../components/AgentsTabs'

export function AdminAgentsPage({
  csrfToken,
  actorUsername,
  agents: initial,
  pagination,
  cursor,
  hasFirst = false,
  previousCursor = null,
  nextCursor: initialNextCursor,
  lastCursor = null,
  totalItems = initial.length,
  totalPages = initial.length > 0 ? 1 : 0,
  currentPage = initial.length > 0 ? 1 : 0,
  onPage,
  cursorReset = false,
}: {
  csrfToken: string
  actorUsername?: string
  agents: AgentSummaryResponse[]
  pagination?: PageNavigationData
  cursor?: string
  hasFirst?: boolean
  previousCursor?: string | null
  nextCursor: string | null
  lastCursor?: string | null
  totalItems?: number
  totalPages?: number
  currentPage?: number
  onPage?: (cursor: string | null) => void
  cursorReset?: boolean
}) {
  const [agents, setAgents] = useState(initial)
  const [page, setPage] = useState(pagination)
  const initialID = new URLSearchParams(window.location.search).get('agent')
  const [selectedID, setSelectedID] = useState<string>(
    () => initial.find((a) => a.id === initialID)?.id ?? initial[0]?.id ?? '',
  )
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const t = useDictionary(adminAgentsDictionary)
  const tCommon = useDictionary(commonDictionary)

  useEffect(() => {
    if (cursorReset) setNotice(tCommon.cursorResetNotice)
  }, [cursorReset, tCommon.cursorResetNotice])

  const selected = agents.find((a) => a.id === selectedID) ?? null

  async function refresh(preferredID = selectedID) {
    const next = await listAdminAgentsPage({ cursor })
    setAgents(next.agents)
    setPage(next)
    setSelectedID(next.agents.find((a) => a.id === preferredID)?.id ?? next.agents[0]?.id ?? '')
  }

  async function run(action: () => Promise<void>, success: string) {
    setBusy(true)
    setError('')
    setNotice('')
    try {
      await action()
      setNotice(success)
    } catch (cause) {
      setError(cause instanceof AuthenticationAPIError ? cause.message : t.genericActionError)
    } finally {
      setBusy(false)
    }
  }

  return (
    <AdminShell
      active="agents"
      actorUsername={actorUsername}
      title={t.pageTitle}
      description={t.pageDescription}
      list={{
        total: page?.totalItems ?? totalItems,
        displayed: agents.length,
        busy,
        onRefresh: () => refresh(),
      }}
      actions={
        <>
          <Button
            variant="outline"
            disabled={busy}
            nativeButton={false}
            render={<a href={tenantURL('/admin/agents/inventory')} />}
          >
            <IconListSearch size={16} aria-hidden="true" />
            {t.openInventory}
          </Button>
          <Button
            disabled={busy}
            nativeButton={false}
            render={<a href={tenantURL('/admin/agents/new')} />}
          >
            <IconPlus size={16} aria-hidden="true" />
            {t.addAgent}
          </Button>
        </>
      }
    >
      <AgentsTabs current="agents" />
      {error ? <Alert variant="destructive">{error}</Alert> : null}
      <Toast message={notice} onDismiss={() => setNotice('')} />

      <div className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_440px]">
        <Card className="overflow-hidden">
          <table className="w-full text-sm">
            <thead className="bg-slate-50 text-left text-xs font-semibold uppercase tracking-wide text-slate-500">
              <tr>
                <th className="px-4 py-3">{t.tableHeaderAgent}</th>
                <th className="px-4 py-3">{t.tableHeaderKind}</th>
                <th className="px-4 py-3">{t.tableHeaderOwner}</th>
                <th className="px-4 py-3">{t.tableHeaderStatus}</th>
                <th className="px-4 py-3 text-right">{t.tableHeaderCredentials}</th>
              </tr>
            </thead>
            <tbody>
              {agents.map((agent) => (
                <tr
                  key={agent.id}
                  onClick={() => setSelectedID(agent.id)}
                  className={`cursor-pointer border-t border-slate-100 hover:bg-slate-50 ${
                    selectedID === agent.id ? 'bg-accent' : ''
                  }`}
                >
                  <td className="px-4 py-3">
                    <RowSelectButton
                      selected={selectedID === agent.id}
                      onSelect={() => setSelectedID(agent.id)}
                    >
                      <span className="block font-semibold text-slate-900">{agent.name}</span>
                      {agent.description ? (
                        <span className="block truncate text-xs text-slate-500">
                          {agent.description}
                        </span>
                      ) : null}
                    </RowSelectButton>
                  </td>
                  <td className="px-4 py-3 text-xs text-slate-600">
                    {approvalText(agent.kind, t)}
                  </td>
                  <td className="px-4 py-3 text-xs text-slate-600">
                    <OwnerLabel agent={agent} />
                  </td>
                  <td className="px-4 py-3">
                    <StatusBadge status={agent.status} />
                  </td>
                  <td className="px-4 py-3 text-right text-xs text-slate-600">
                    {agent.client_ids.length}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
          {agents.length === 0 ? (
            <div className="flex min-h-40 flex-col items-center justify-center px-6 text-center text-sm text-slate-500">
              <IconRobot size={24} className="text-slate-400" aria-hidden="true" />
              <p className="mt-3">{t.emptyAgentsNotice}</p>
            </div>
          ) : null}
          {onPage ? (
            <PageNavigation
              hasFirst={hasFirst}
              previousCursor={previousCursor}
              nextCursor={initialNextCursor}
              lastCursor={lastCursor}
              totalItems={totalItems}
              totalPages={totalPages}
              currentPage={currentPage}
              {...page}
              onNavigate={onPage}
            />
          ) : null}
        </Card>

        <AgentDetailCard
          key={selected?.id}
          agent={selected}
          csrfToken={csrfToken}
          busy={busy}
          detailHref={
            selected ? tenantURL(`/admin/agents/${encodeURIComponent(selected.id)}`) : undefined
          }
          onDeleted={() => run(() => refresh(), t.agentDeletedNotice)}
        />
      </div>
    </AdminShell>
  )
}
