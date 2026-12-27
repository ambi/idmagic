import type { AgentSignInPolicyResponse, AgentSummaryResponse } from '../../types'
import {
  IconArrowLeft,
  IconDotsVertical,
  IconPencil,
  IconPlayerStop,
  IconPower,
  IconTrash,
} from '@tabler/icons-react'
import { useEffect, useState } from 'react'
import {
  AuthenticationAPIError,
  deleteAdminAgent,
  disableAdminAgent,
  enableAdminAgent,
  getAdminAgent,
  killAdminAgent,
  tenantURL,
} from '../../api'
import { AdminShell } from '../../components/AdminShell'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { Toast } from '../../components/ui/toast'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '../../components/ui/dropdown-menu'
import { useDictionary } from '../../lib/i18n'
import { AgentDetailCard } from './AdminAgentDetailCard'
import { AgentAccessSection } from './AgentAccessSection'
import { AgentSignInPolicySection } from './AgentSignInPolicySection'
import { adminAgentsDictionary } from './AdminAgentsPage.i18n'
import { takeAgentNotice } from './agentNavigation'

// AdminAgentDetailPage はエージェントの状態操作を扱う参照専用の詳細画面。
// 各編集と資格情報の管理は専用画面へ進み、詳細は確定済みの設定を表示する。
export function AdminAgentDetailPage({
  csrfToken,
  actorUsername,
  agent: initialAgent,
  ownerName,
  signInPolicy,
}: {
  csrfToken: string
  actorUsername?: string
  agent: AgentSummaryResponse
  // 所有者の名前。引けなければ省き、ID のまま表示する。
  ownerName?: string
  signInPolicy: AgentSignInPolicyResponse
}) {
  const [agent, setAgent] = useState(initialAgent)
  const [confirmDelete, setConfirmDelete] = useState(false)
  const [confirmKill, setConfirmKill] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  useEffect(() => {
    const message = takeAgentNotice(initialAgent.id)
    if (message) setNotice(message)
  }, [initialAgent.id])
  const t = useDictionary(adminAgentsDictionary)

  async function reload(id: string) {
    try {
      const next = await getAdminAgent(id)
      setAgent(next)
      setError('')
    } catch (cause) {
      setError(cause instanceof AuthenticationAPIError ? cause.message : t.agentReloadFailedError)
    }
  }

  async function run(action: () => Promise<void>) {
    setBusy(true)
    setError('')
    try {
      await action()
    } catch (cause) {
      setError(cause instanceof AuthenticationAPIError ? cause.message : t.genericActionError)
    } finally {
      setBusy(false)
    }
  }

  async function handleDelete() {
    setBusy(true)
    setError('')
    try {
      await deleteAdminAgent(csrfToken, agent.id)
      window.location.assign(tenantURL('/admin/agents'))
    } catch (cause) {
      setError(cause instanceof AuthenticationAPIError ? cause.message : t.agentDeleteFailedError)
      setBusy(false)
    }
  }

  const killed = agent.status === 'killed'

  return (
    <AdminShell
      active="agents"
      actorUsername={actorUsername}
      title={agent.name}
      description={agent.description || agent.id}
      actions={
        <div className="flex items-center gap-2">
          <a
            href={tenantURL('/admin/agents')}
            className="inline-flex items-center gap-1.5 rounded-lg border border-slate-200 bg-white px-3 py-2 text-sm font-semibold text-slate-700 transition-colors hover:bg-slate-50"
          >
            <IconArrowLeft size={16} aria-hidden="true" />
            {t.backToAgentList}
          </a>
          <Button
            nativeButton={false}
            disabled={killed}
            render={<a href={tenantURL(`/admin/agents/${encodeURIComponent(agent.id)}/edit`)} />}
          >
            <IconPencil size={16} aria-hidden="true" />
            {t.editBasicInfo}
          </Button>
          <DropdownMenu>
            <DropdownMenuTrigger
              render={
                <Button
                  type="button"
                  variant="outline"
                  className="size-9 px-0"
                  aria-label={t.agentActionsAriaLabel}
                  disabled={busy}
                />
              }
            >
              <IconDotsVertical size={18} aria-hidden="true" />
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
              {!killed && agent.status === 'active' ? (
                <DropdownMenuItem
                  onClick={() =>
                    void run(async () => {
                      await disableAdminAgent(csrfToken, agent.id)
                      await reload(agent.id)
                    })
                  }
                >
                  <IconPower size={17} aria-hidden="true" />
                  {t.disable}
                </DropdownMenuItem>
              ) : null}
              {!killed && agent.status === 'disabled' ? (
                <DropdownMenuItem
                  onClick={() =>
                    void run(async () => {
                      await enableAdminAgent(csrfToken, agent.id)
                      await reload(agent.id)
                    })
                  }
                >
                  <IconPower size={17} aria-hidden="true" />
                  {t.enable}
                </DropdownMenuItem>
              ) : null}
              {!killed ? (
                <DropdownMenuItem className="text-rose-700" onClick={() => setConfirmKill(true)}>
                  <IconPlayerStop size={17} aria-hidden="true" />
                  {t.kill}
                </DropdownMenuItem>
              ) : null}
              <DropdownMenuItem className="text-red-700" onClick={() => setConfirmDelete(true)}>
                <IconTrash size={17} aria-hidden="true" />
                {t.deleteAgent}
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        </div>
      }
    >
      {error ? <Alert variant="destructive">{error}</Alert> : null}
      <Toast message={notice} onDismiss={() => setNotice('')} />
      {confirmKill ? (
        <Alert variant="destructive" className="flex flex-wrap items-center justify-between gap-2">
          <span>{t.confirmKillPrompt}</span>
          <div className="flex gap-2">
            <Button variant="outline" onClick={() => setConfirmKill(false)} disabled={busy}>
              {t.dismissConfirm}
            </Button>
            <Button
              variant="destructive"
              disabled={busy}
              onClick={() =>
                void run(async () => {
                  await killAdminAgent(csrfToken, agent.id)
                  setConfirmKill(false)
                  await reload(agent.id)
                })
              }
            >
              <IconPlayerStop size={14} aria-hidden="true" />
              {t.confirmKill}
            </Button>
          </div>
        </Alert>
      ) : null}
      {confirmDelete ? (
        <Alert variant="destructive" className="flex flex-wrap items-center justify-between gap-2">
          <span>{t.confirmDeleteAgentPrompt}</span>
          <div className="flex gap-2">
            <Button variant="outline" onClick={() => setConfirmDelete(false)} disabled={busy}>
              {t.dismissConfirm}
            </Button>
            <Button variant="destructive" disabled={busy} onClick={() => void handleDelete()}>
              <IconTrash size={14} aria-hidden="true" />
              {t.confirmDelete}
            </Button>
          </div>
        </Alert>
      ) : null}
      <div className="max-w-3xl">
        <AgentDetailCard
          agent={agent}
          csrfToken={csrfToken}
          busy={busy}
          showActions={false}
          ownerName={ownerName}
          onDeleted={() => window.location.assign(tenantURL('/admin/agents'))}
        />
      </div>
      <AgentSignInPolicySection agent={agent} csrfToken={csrfToken} view={signInPolicy} />
      <AgentAccessSection key={agent.id} agent={agent} csrfToken={csrfToken} />
    </AdminShell>
  )
}
