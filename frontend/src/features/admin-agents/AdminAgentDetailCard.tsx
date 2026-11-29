import { IconRobot, IconTrash } from '@tabler/icons-react'
import { useState } from 'react'
import { AuthenticationAPIError, deleteAdminAgent, tenantURL } from '../../api'
import { AdminPaneActions } from '../../components/AdminPaneActions'
import { CopyableValue } from '../../components/CopyableValue'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { Card } from '../../components/ui/card'
import { useDictionary } from '../../lib/i18n'
import type { AdminAgent } from '../../types'
import { adminAgentsDictionary } from './AdminAgentsPage.i18n'
import { kindLabel, StatusBadge } from './AdminAgentsShared'
import { agentResourcesDictionary } from './agentResources.i18n'
import { agentAccessDictionary } from './AdminAgentAccessPage.i18n'

// accessDecisionsURL は、この Agent の評価の記録に絞った監査の検索を指す。絞り込みは監査の検索に任せ、
// 停止した後も過去の判定を辿れるよう状態によらず同じ条件にする (REQ-IDMANAGEMENT-107)。
function accessDecisionsURL(agentID: string): string {
  const query = new URLSearchParams()
  query.append('filter', `agent.id:eq:${agentID}`)
  query.append('filter', 'event.type:eq:ResourceAccessEvaluated')
  return tenantURL(`/admin/audit_events?${query.toString()}`)
}

// 資格情報のバインドと解除は専用の管理画面に置き、
// この一覧右ペイン/詳細画面カードは読み取り専用 (policy #1, wi-314 T012)。
// confirmDelete 等のローカル state を選択エージェント切り替え時にリセットするため、
// 呼び出し側は `key={agent?.id}` を指定して選択が変わるたびに再マウントさせること。
export function AgentDetailCard({
  agent,
  csrfToken,
  busy,
  detailHref,
  showActions = true,
  onDeleted,
}: {
  agent: AdminAgent | null
  csrfToken: string
  busy: boolean
  detailHref?: string
  showActions?: boolean
  onDeleted: () => void
}) {
  const [localBusy, setLocalBusy] = useState(false)
  const [localError, setLocalError] = useState('')
  const [confirmDelete, setConfirmDelete] = useState(false)
  const t = useDictionary(adminAgentsDictionary)
  const access = useDictionary(agentResourcesDictionary)
  const accessSummary = useDictionary(agentAccessDictionary)

  if (!agent) {
    return (
      <Card className="p-5">
        <p className="text-sm text-slate-500">{t.selectAgentPrompt}</p>
      </Card>
    )
  }
  const activeAgent = agent
  const killed = agent.status === 'killed'

  async function withLocal(action: () => Promise<void>) {
    setLocalBusy(true)
    setLocalError('')
    try {
      await action()
    } catch (cause) {
      setLocalError(cause instanceof AuthenticationAPIError ? cause.message : t.genericOpError)
    } finally {
      setLocalBusy(false)
    }
  }

  return (
    <Card className="overflow-hidden">
      <div className="border-b border-slate-200 bg-white p-5">
        <div className="flex items-start gap-3">
          <span className="flex size-11 shrink-0 items-center justify-center rounded-lg bg-slate-100 text-slate-700">
            <IconRobot size={22} aria-hidden="true" />
          </span>
          <div className="min-w-0 flex-1">
            <div className="flex items-center gap-2">
              <h2 className="truncate text-lg font-semibold text-slate-950">{agent.name}</h2>
              <StatusBadge status={agent.status} />
            </div>
            <CopyableValue value={agent.id} copyLabel={t.copyID} />
          </div>
        </div>

        {showActions ? (
          <div className="mt-4">
            <AdminPaneActions
              detailHref={detailHref}
              busy={busy || localBusy}
              editHref={
                killed ? undefined : tenantURL(`/admin/agents/${encodeURIComponent(agent.id)}/edit`)
              }
              actions={[
                {
                  label: t.deleteAgent,
                  icon: IconTrash,
                  onClick: () => setConfirmDelete(true),
                  tone: 'danger',
                },
              ]}
            />
          </div>
        ) : null}
      </div>

      {confirmDelete ? (
        <Alert
          variant="destructive"
          className="m-5 flex flex-wrap items-center justify-between gap-2"
        >
          <span>{t.confirmDeleteAgentPrompt}</span>
          <div className="flex gap-2">
            <Button variant="outline" onClick={() => setConfirmDelete(false)} disabled={localBusy}>
              {t.dismissConfirm}
            </Button>
            <Button
              variant="destructive"
              disabled={busy || localBusy}
              onClick={() =>
                void withLocal(async () => {
                  await deleteAdminAgent(csrfToken, activeAgent.id)
                  onDeleted()
                })
              }
            >
              <IconTrash size={14} aria-hidden="true" />
              {t.confirmDelete}
            </Button>
          </div>
        </Alert>
      ) : null}

      {localError ? (
        <Alert variant="destructive" className="m-5">
          {localError}
        </Alert>
      ) : null}

      <dl className="grid gap-4 p-5">
        <div className="grid grid-cols-2 gap-4">
          <div>
            <dt className="text-xs font-bold uppercase tracking-normal text-slate-400">
              {t.kindLabel}
            </dt>
            <dd className="mt-1 text-sm text-slate-700">{kindLabel(agent.kind, t)}</dd>
          </div>
          <div>
            <dt className="text-xs font-bold uppercase tracking-normal text-slate-400">
              {t.tableHeaderOwner}
            </dt>
            <dd className="mt-1 truncate font-mono text-sm text-slate-700">
              {agent.owner_user_id || '—'}
            </dd>
          </div>
        </div>
        <div>
          <dt className="text-xs font-bold uppercase tracking-normal text-slate-400">
            {t.descriptionLabel}
          </dt>
          <dd className="mt-1 text-sm text-slate-700">{agent.description || '—'}</dd>
        </div>
      </dl>

      <section className="border-t border-slate-100 p-5">
        <div className="mb-4 flex flex-wrap justify-end gap-2">
          <Button
            variant="outline"
            nativeButton={false}
            render={<a href={tenantURL(`/admin/agents/${encodeURIComponent(agent.id)}/access`)} />}
          >
            {accessSummary.title}
          </Button>
          <Button
            variant="outline"
            nativeButton={false}
            render={
              <a href={tenantURL(`/admin/agents/${encodeURIComponent(agent.id)}/resources`)} />
            }
          >
            {access.title}
          </Button>
          <Button
            variant="outline"
            nativeButton={false}
            render={
              <a href={tenantURL(`/admin/agents/${encodeURIComponent(agent.id)}/credentials`)} />
            }
          >
            {t.manageCredentials}
          </Button>
          <Button
            variant="outline"
            nativeButton={false}
            render={<a href={accessDecisionsURL(agent.id)} />}
          >
            {t.accessDecisions}
          </Button>
        </div>
        <h3 className="text-xs font-bold uppercase tracking-normal text-slate-400">
          {t.credentialsHeading.replace('{count}', String(agent.client_ids.length))}
        </h3>
        <p className="mt-1 text-xs text-slate-500">{t.credentialsDescription}</p>
        <ul className="mt-3 grid gap-2">
          {agent.client_ids.map((clientID) => (
            <li
              key={clientID}
              className="flex items-center rounded-lg border border-slate-200 bg-white px-3 py-2 text-sm"
            >
              <span className="truncate font-mono text-slate-700">{clientID}</span>
            </li>
          ))}
          {agent.client_ids.length === 0 ? (
            <li className="text-xs text-slate-400">{t.noCredentialsNotice}</li>
          ) : null}
        </ul>
      </section>
    </Card>
  )
}
