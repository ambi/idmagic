import { useCallback, useEffect, useState } from 'react'
import {
  AuthenticationAPIError,
  createAgentWorkloadBinding,
  deleteAgentWorkloadBinding,
  disableAgentWorkloadBinding,
  enableAgentWorkloadBinding,
  listAdminAgents,
  listAgentWorkloadBindings,
  listWorkloadTrustBundles,
  updateAgentWorkloadBinding,
} from '../../api'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { Card } from '../../components/ui/card'
import { Label } from '../../components/ui/label'
import { Select } from '../../components/ui/select'
import { Toast } from '../../components/ui/toast'
import { ConfirmDialog } from '../../components/ConfirmDialog'
import { EnabledStatusBadge } from '../../components/EnabledStatusBadge'
import {
  workloadIdentityDetailURL,
  workloadIdentityListURL,
} from '../../lib/workloadIdentityNavigation'
import { useDictionary } from '../../lib/i18n'
import type {
  AgentSummaryResponse,
  AgentWorkloadBindingResponse,
  WorkloadTrustBundleResponse,
} from '../../types'
import { BindingForm } from './BindingForm'
import { bindingConfirmation } from './workloadBinding'
import { workloadBindingDictionary } from './workloadBinding.i18n'

export function AgentWorkloadBindingsSection({
  agent,
  csrfToken,
  onChanged,
}: {
  agent: AgentSummaryResponse
  csrfToken: string
  // onChanged は、関連付けを変えた後に、同じ画面の資格情報の一覧を読み直させる。
  onChanged?: () => void
}) {
  const t = useDictionary(workloadBindingDictionary)
  const [bundles, setBundles] = useState<WorkloadTrustBundleResponse[]>()
  const [agents, setAgents] = useState<AgentSummaryResponse[]>([])
  const [bindings, setBindings] = useState<AgentWorkloadBindingResponse[]>([])
  const [selectedBundle, setSelectedBundle] = useState('')
  const [editing, setEditing] = useState<AgentWorkloadBindingResponse>()
  const [pending, setPending] = useState<{
    action: 'disable' | 'delete'
    binding: AgentWorkloadBindingResponse
  }>()
  const [loadFailed, setLoadFailed] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const bundleID = editing?.trust_bundle_id ?? selectedBundle

  const load = useCallback(async () => {
    setLoadFailed(false)
    try {
      const loadedBundles = await listWorkloadTrustBundles()
      if (loadedBundles.length > 0) {
        const [all, loadedAgents] = await Promise.all([
          Promise.all(loadedBundles.map(({ id }) => listAgentWorkloadBindings(id))),
          listAdminAgents().catch(() => []),
        ])
        setAgents(loadedAgents ?? [])
        setBindings(all.flat().filter((binding) => binding.agent_id === agent.id))
      }
      setBundles(loadedBundles)
    } catch {
      setLoadFailed(true)
    }
  }, [agent.id])

  useEffect(() => void load(), [load])

  async function savePattern(pattern: string) {
    setBusy(true)
    setError('')
    setNotice('')
    try {
      if (editing) {
        const saved = await updateAgentWorkloadBinding(csrfToken, editing.id, {
          subject_pattern: pattern,
        })
        setBindings((current) => current.map((item) => (item.id === saved.id ? saved : item)))
        setEditing(undefined)
        setNotice(t.bindingUpdatedNotice)
      } else {
        const saved = await createAgentWorkloadBinding(csrfToken, bundleID, {
          subject_pattern: pattern,
          agent_id: agent.id,
        })
        setBindings((current) => [...current, saved])
        setNotice(t.bindingCreatedNotice)
      }
      onChanged?.()
    } finally {
      setBusy(false)
    }
  }

  async function changeStatus(
    action: 'enable' | 'disable' | 'delete',
    binding: AgentWorkloadBindingResponse,
  ) {
    setBusy(true)
    setPending(undefined)
    setError('')
    setNotice('')
    try {
      if (action === 'delete') {
        await deleteAgentWorkloadBinding(csrfToken, binding.id)
        setBindings((current) => current.filter(({ id }) => id !== binding.id))
        setNotice(t.bindingDeletedNotice)
      } else {
        if (action === 'enable') await enableAgentWorkloadBinding(csrfToken, binding.id)
        else await disableAgentWorkloadBinding(csrfToken, binding.id)
        const status = action === 'enable' ? 'enabled' : 'disabled'
        setBindings((current) =>
          current.map((item) => (item.id === binding.id ? { ...item, status } : item)),
        )
        setNotice(action === 'enable' ? t.bindingEnabledNotice : t.bindingDisabledNotice)
      }
      onChanged?.()
    } catch (cause) {
      setError(cause instanceof AuthenticationAPIError ? cause.message : t.genericActionError)
    } finally {
      setBusy(false)
    }
  }

  const confirmation =
    pending && bindingConfirmation(pending.action, pending.binding.subject_pattern, t)
  return (
    <Card id="workload-bindings" className="mt-6 space-y-4 p-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 className="text-sm font-semibold text-slate-900">{t.agentBindingsTitle}</h2>
        <a className="text-sm text-indigo-700 underline" href={workloadIdentityListURL()}>
          {t.manageTrustBundles}
        </a>
      </div>
      <p className="text-sm text-slate-600">{t.agentBindingsHelp}</p>
      {error ? <Alert variant="destructive">{error}</Alert> : null}
      <Toast message={notice} onDismiss={() => setNotice('')} />
      {loadFailed ? (
        <div className="space-y-2">
          <Alert variant="destructive">{t.bindingLoadFailed}</Alert>
          <Button type="button" variant="outline" onClick={() => void load()}>
            {t.retryBindingLoad}
          </Button>
        </div>
      ) : bundles === undefined ? (
        <p role="status" className="text-sm text-slate-600">
          {t.bindingLoading}
        </p>
      ) : (
        <>
          {bindings.length === 0 ? (
            <p className="text-sm text-slate-600">{t.bindingsEmptyNotice}</p>
          ) : (
            <ul className="divide-y divide-slate-200 rounded-md border border-slate-200">
              {bindings.map((binding) => (
                <li
                  key={binding.id}
                  className="flex flex-wrap items-center justify-between gap-3 p-3"
                >
                  <div className="min-w-0 space-y-1">
                    <p className="break-all font-mono text-sm">{binding.subject_pattern}</p>
                    <div className="flex flex-wrap items-center gap-2">
                      <a
                        className="text-sm text-indigo-700 underline"
                        href={workloadIdentityDetailURL(binding.trust_bundle_id)}
                      >
                        {bundles.find(({ id }) => id === binding.trust_bundle_id)?.name ??
                          binding.trust_bundle_id}
                      </a>
                      <EnabledStatusBadge status={binding.status} t={t} />
                    </div>
                  </div>
                  <div className="flex flex-wrap gap-2">
                    <Button
                      type="button"
                      variant="outline"
                      size="sm"
                      disabled={busy}
                      aria-label={`${t.edit}: ${binding.subject_pattern}`}
                      onClick={() => setEditing(binding)}
                    >
                      {t.edit}
                    </Button>
                    {binding.status === 'enabled' ? (
                      <Button
                        type="button"
                        variant="outline"
                        size="sm"
                        disabled={busy || !!editing}
                        aria-label={`${t.disable}: ${binding.subject_pattern}`}
                        onClick={() => setPending({ action: 'disable', binding })}
                      >
                        {t.disable}
                      </Button>
                    ) : (
                      <Button
                        type="button"
                        variant="outline"
                        size="sm"
                        disabled={busy || !!editing}
                        aria-label={`${t.enable}: ${binding.subject_pattern}`}
                        onClick={() => void changeStatus('enable', binding)}
                      >
                        {t.enable}
                      </Button>
                    )}
                    <Button
                      type="button"
                      variant="destructive"
                      size="sm"
                      disabled={busy || !!editing}
                      aria-label={`${t.delete}: ${binding.subject_pattern}`}
                      onClick={() => setPending({ action: 'delete', binding })}
                    >
                      {t.delete}
                    </Button>
                  </div>
                </li>
              ))}
            </ul>
          )}
          {editing ? (
            <h3 className="text-sm font-semibold">{t.editBinding}</h3>
          ) : bundles.length > 0 ? (
            <div className="max-w-lg space-y-1.5">
              <Label htmlFor="workload-binding-bundle">{t.bindingBundleLabel}</Label>
              <Select
                id="workload-binding-bundle"
                value={selectedBundle}
                onValueChange={setSelectedBundle}
                disabled={busy}
                options={[
                  { value: '', label: t.selectBindingBundle },
                  ...bundles.map((bundle) => ({ value: bundle.id, label: bundle.name })),
                ]}
              />
            </div>
          ) : null}
          {bundleID ? (
            <BindingForm
              key={editing?.id ?? bundleID}
              csrfToken={csrfToken}
              trustBundleID={bundleID}
              agent={agent}
              agents={agents}
              binding={editing}
              busy={busy}
              saveLabel={editing ? t.update : t.addBinding}
              onSave={savePattern}
              onCancel={editing ? () => setEditing(undefined) : undefined}
            />
          ) : null}
        </>
      )}
      {pending && confirmation ? (
        <ConfirmDialog
          title={confirmation.title}
          message={confirmation.message}
          confirmLabel={pending.action === 'delete' ? t.delete : t.disable}
          cancelLabel={t.cancel}
          busy={busy}
          onCancel={() => setPending(undefined)}
          onConfirm={() => void changeStatus(pending.action, pending.binding)}
        />
      ) : null}
    </Card>
  )
}
