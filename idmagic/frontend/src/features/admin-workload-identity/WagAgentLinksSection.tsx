import type { AgentSummaryResponse, WagAgentLinkResponse, WagProviderResponse } from '../../types'
import { type FormEvent, useCallback, useEffect, useState } from 'react'
import { AuthenticationAPIError, listAdminAgents, listAdminAuditEvents, tenantURL } from '../../api'
import {
  createWagAgentLink,
  deleteWagAgentLink,
  listWagAgentLinks,
  listWagProviders,
  updateWagAgentLink,
} from '../../api/wag'
import { FieldError } from '../../components/FieldError'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { Card } from '../../components/ui/card'
import { SearchableSelect } from '../../components/ui/combobox'
import { Input } from '../../components/ui/input'
import { Label } from '../../components/ui/label'
import { Toast } from '../../components/ui/toast'
import { useDictionary } from '../../lib/i18n'
import { ConfirmDialog, newURL } from './AdminWorkloadIdentityShared'
import { wagDetailURL } from './navigation'
import { wagDictionary } from './Wag.i18n'
import {
  emptyWagLinkForm,
  isEveryIndividual,
  useWagLinkValidation,
  type WagLinkForm,
  wagLinkTarget,
} from './wagForm'

const RECENT_EXCHANGE_LIMIT = 50

type Owner =
  | { provider: WagProviderResponse; agent?: never }
  | { agent: AgentSummaryResponse; provider?: never }

type Loaded = {
  links: WagAgentLinkResponse[]
  agents: AgentSummaryResponse[]
  providers: WagProviderResponse[]
  // unlinked は対応先がなく拒否した外部主体で、undefined は記録を読めなかったことを表す。
  unlinked?: string[]
}

// loadUnlinked は、発行元の直近の交換のうち、対応付けがないために拒否した検証済みの外部主体を監査から読む。
// 監査を読めなくても対応付けの操作は続けられるので、失敗を undefined で返す。
async function loadUnlinked(providerID: string): Promise<string[] | undefined> {
  try {
    const page = await listAdminAuditEvents({
      type: 'WorkloadAuthorizationGrantExchanged',
      limit: RECENT_EXCHANGE_LIMIT,
    })
    const subjects = (page.events ?? []).flatMap(({ payload }) =>
      payload.reason === 'agent_not_linked' &&
      payload.providerId === providerID &&
      typeof payload.externalSubject === 'string'
        ? [payload.externalSubject]
        : [],
    )
    return [...new Set(subjects)]
  } catch {
    return undefined
  }
}

async function loadLinks(providerID?: string, agentID?: string): Promise<Loaded> {
  if (providerID) {
    const [links, agents, unlinked] = await Promise.all([
      listWagAgentLinks({ provider_id: providerID }),
      listAdminAgents(),
      loadUnlinked(providerID),
    ])
    return { links, agents: agents ?? [], providers: [], unlinked }
  }
  const [links, providers] = await Promise.all([
    listWagAgentLinks({ agent_id: agentID! }),
    listWagProviders(),
  ])
  return { links, agents: [], providers }
}

// WagAgentLinksSection は、WAG の発行元の詳細と Agent の資格情報の画面で、外部主体と Agent の対応付けを扱う
// (REQ-WORKLOADIDENTITY-030)。渡された側を固定し、もう一方を選ばせる。
export function WagAgentLinksSection({
  csrfToken,
  provider,
  agent,
}: { csrfToken: string } & Owner) {
  const t = useDictionary(wagDictionary)
  const providerID = provider?.id
  const agentID = agent?.id
  const [data, setData] = useState<Loaded>()
  const [loadFailed, setLoadFailed] = useState(false)
  const [form, setForm] = useState<WagLinkForm>(emptyWagLinkForm)
  const [pending, setPending] = useState<{
    action: 'disable' | 'delete'
    link: WagAgentLinkResponse
  }>()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const validation = useWagLinkValidation(form, t)

  const load = useCallback(async () => {
    setLoadFailed(false)
    try {
      setData(await loadLinks(providerID, agentID))
    } catch {
      setLoadFailed(true)
    }
  }, [providerID, agentID])
  useEffect(() => void load(), [load])

  const targetName = (link: WagAgentLinkResponse) =>
    link.subject ??
    (link.claims?.map((claim) => `${claim.name}=${claim.value}`).join(', ') || t.linkEvery)

  async function change(action: () => Promise<unknown>, message: string): Promise<boolean> {
    setBusy(true)
    setError('')
    setNotice('')
    try {
      await action()
      setNotice(message)
      await load()
      return true
    } catch (cause) {
      setError(cause instanceof AuthenticationAPIError ? cause.message : t.linkFailed)
      return false
    } finally {
      setPending(undefined)
      setBusy(false)
    }
  }

  async function add(event: FormEvent) {
    event.preventDefault()
    if (!validation.data) {
      validation.revealAll()
      return
    }
    const saved = await change(
      () =>
        createWagAgentLink(csrfToken, {
          provider_id: providerID ?? form.counterpart,
          agent_id: agentID ?? form.counterpart,
          ...wagLinkTarget(form),
        }),
      t.linkSaved,
    )
    if (saved) setForm(emptyWagLinkForm)
  }

  if (loadFailed) {
    return (
      <LinksCard t={t} help={provider ? t.linksHelpProvider : t.linksHelpAgent}>
        <Alert variant="destructive">{t.linksLoadFailed}</Alert>
        <Button type="button" variant="outline" onClick={() => void load()}>
          {t.retry}
        </Button>
      </LinksCard>
    )
  }
  if (!data) {
    return (
      <LinksCard t={t} help={provider ? t.linksHelpProvider : t.linksHelpAgent}>
        <p role="status" className="text-sm text-slate-600">
          {t.linksLoading}
        </p>
      </LinksCard>
    )
  }

  const selectedProvider = provider ?? data.providers.find(({ id }) => id === form.counterpart)
  const linked = new Set(data.links.map(({ subject }) => subject))
  const unlinked = data.unlinked?.filter((subject) => !linked.has(subject))
  const counterpart = (link: WagAgentLinkResponse) => {
    if (agent) {
      const name = data.providers.find(({ id }) => id === link.provider_id)?.name
      return <a href={wagDetailURL(link.provider_id)}>{name ?? link.provider_id}</a>
    }
    if (!link.agent_id) return t.linkAgentDeleted
    return (
      <a href={tenantURL(`/admin/agents/${encodeURIComponent(link.agent_id)}`)}>
        {data.agents.find(({ id }) => id === link.agent_id)?.name ?? link.agent_id}
      </a>
    )
  }

  return (
    <LinksCard t={t} help={provider ? t.linksHelpProvider : t.linksHelpAgent}>
      {error ? <Alert variant="destructive">{error}</Alert> : null}
      <Toast message={notice} onDismiss={() => setNotice('')} />
      {data.links.length === 0 ? (
        <p className="text-sm text-slate-600">{t.linksEmpty}</p>
      ) : (
        <div className="overflow-x-auto">
          <table className="w-full text-left text-sm">
            <thead>
              <tr>
                {[
                  t.linkKind,
                  t.linkTarget,
                  provider ? t.linkAgent : t.linkProvider,
                  t.status,
                  '',
                ].map((label) => (
                  <th key={label} className="p-2">
                    {label}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {data.links.map((link) => {
                const name = targetName(link)
                return (
                  <tr key={link.id} className="border-t align-top">
                    <td className="p-2">{link.subject ? t.linkIndividual : t.linkCondition}</td>
                    <td className="p-2 break-all font-mono text-xs">{name}</td>
                    <td className="p-2">{counterpart(link)}</td>
                    <td className="p-2">{link.enabled ? t.enabled : t.disabled}</td>
                    <td className="flex justify-end gap-2 p-2">
                      <Button
                        type="button"
                        variant="outline"
                        size="sm"
                        disabled={busy}
                        aria-label={`${link.enabled ? t.disable : t.enable}: ${name}`}
                        onClick={() =>
                          link.enabled
                            ? setPending({ action: 'disable', link })
                            : void change(
                                () => updateWagAgentLink(csrfToken, link.id, { enabled: true }),
                                t.linkSaved,
                              )
                        }
                      >
                        {link.enabled ? t.disable : t.enable}
                      </Button>
                      <Button
                        type="button"
                        variant="destructive"
                        size="sm"
                        disabled={busy}
                        aria-label={`${t.delete}: ${name}`}
                        onClick={() => setPending({ action: 'delete', link })}
                      >
                        {t.delete}
                      </Button>
                    </td>
                  </tr>
                )
              })}
            </tbody>
          </table>
        </div>
      )}

      {provider ? (
        <section aria-labelledby="wag-unlinked" className="space-y-2">
          <h3 id="wag-unlinked" className="text-sm font-semibold">
            {t.unlinked}
          </h3>
          <p className="text-sm text-slate-600">{t.unlinkedHelp}</p>
          {unlinked === undefined ? (
            <Alert variant="destructive">{t.unlinkedUnavailable}</Alert>
          ) : unlinked.length === 0 ? (
            <p className="text-sm text-slate-600">{t.unlinkedEmpty}</p>
          ) : (
            <ul className="divide-y rounded-md border">
              {unlinked.map((subject) => (
                <li key={subject} className="flex items-center justify-between gap-3 p-2">
                  <span className="break-all font-mono text-xs">{subject}</span>
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    disabled={busy}
                    aria-label={`${t.linkThis}: ${subject}`}
                    onClick={() => setForm((current) => ({ ...current, kind: 'subject', subject }))}
                  >
                    {t.linkThis}
                  </Button>
                </li>
              ))}
            </ul>
          )}
        </section>
      ) : null}

      {agent && data.providers.length === 0 ? (
        <p className="text-sm text-slate-600">
          {t.noProviders}{' '}
          <a className="underline" href={newURL()}>
            {t.addProvider}
          </a>
        </p>
      ) : (
        <form className="max-w-lg space-y-3" onSubmit={add} aria-label={t.addLink}>
          <h3 className="text-sm font-semibold">{t.addLink}</h3>
          <div className="space-y-1.5">
            <Label htmlFor="wag-link-counterpart" required>
              {provider ? t.linkAgent : t.linkProvider}
            </Label>
            <SearchableSelect
              id="wag-link-counterpart"
              aria-label={provider ? t.selectAgent : t.selectProvider}
              value={form.counterpart}
              disabled={busy}
              onValueChange={(value) => setForm((current) => ({ ...current, counterpart: value }))}
              options={(provider ? data.agents : data.providers).map(({ id, name }) => ({
                value: id,
                label: name,
              }))}
            />
          </div>
          <fieldset className="flex flex-wrap gap-4 text-sm">
            <legend className="mb-1 font-medium">{t.linkKind}</legend>
            {(
              [
                ['subject', t.linkIndividual],
                ['claims', t.linkCondition],
              ] as const
            ).map(([value, label]) => (
              <label key={value} className="flex items-center gap-2">
                <input
                  type="radio"
                  name="wag-link-kind"
                  value={value}
                  checked={form.kind === value}
                  disabled={busy}
                  onChange={() => setForm((current) => ({ ...current, kind: value }))}
                />
                {label}
              </label>
            ))}
          </fieldset>
          {form.kind === 'subject' ? (
            <div className="space-y-1.5">
              <Label htmlFor="wag-link-subject" required>
                {t.individualValue.replace('{claim}', selectedProvider?.identity_claim ?? 'sub')}
              </Label>
              <Input
                id="wag-link-subject"
                value={form.subject}
                disabled={busy}
                {...validation.fieldProps('subject')}
                onChange={(event) =>
                  setForm((current) => ({ ...current, subject: event.target.value }))
                }
              />
              <FieldError form={validation} name="subject" />
              <p className="text-xs text-slate-500">{t.individualValueHelp}</p>
            </div>
          ) : (
            <div className="space-y-1.5">
              <Label htmlFor="wag-link-claims" optional>
                {t.conditions}
              </Label>
              <textarea
                id="wag-link-claims"
                rows={3}
                className="w-full rounded-md border border-slate-300 bg-white p-2 font-mono text-xs text-slate-900 focus:border-blue-500 focus:outline-none"
                placeholder="workspace=engineering"
                value={form.claims}
                disabled={busy}
                {...validation.fieldProps('claims')}
                onChange={(event) =>
                  setForm((current) => ({ ...current, claims: event.target.value }))
                }
              />
              <FieldError form={validation} name="claims" />
              <p className="text-xs text-slate-500">{t.conditionsHelp}</p>
              {isEveryIndividual(form) ? (
                <Alert variant="destructive">{t.everyWarning}</Alert>
              ) : null}
            </div>
          )}
          <Button type="submit" disabled={busy || !validation.data}>
            {t.addLink}
          </Button>
        </form>
      )}

      {pending ? (
        <ConfirmDialog
          title={pending.action === 'delete' ? t.deleteLinkTitle : t.disableLinkTitle}
          message={[
            (pending.action === 'delete' ? t.deleteLinkMessage : t.disableLinkMessage).replace(
              '{target}',
              () => targetName(pending.link),
            ),
            ...(pending.action === 'delete' && pending.link.subject
              ? [t.deleteIndividualWarning]
              : []),
          ].join(' ')}
          confirmLabel={pending.action === 'delete' ? t.delete : t.disable}
          cancelLabel={t.cancel}
          busy={busy}
          onCancel={() => setPending(undefined)}
          onConfirm={() =>
            void (pending.action === 'delete'
              ? change(() => deleteWagAgentLink(csrfToken, pending.link.id), t.linkDeleted)
              : change(
                  () => updateWagAgentLink(csrfToken, pending.link.id, { enabled: false }),
                  t.linkSaved,
                ))
          }
        />
      ) : null}
    </LinksCard>
  )
}

function LinksCard({
  t,
  help,
  children,
}: {
  t: typeof wagDictionary.en
  help: string
  children: React.ReactNode
}) {
  return (
    <Card id="wag-agent-links" className="mt-6 space-y-4 p-4">
      <h2 className="font-semibold">{t.links}</h2>
      <p className="text-sm text-slate-600">{help}</p>
      {children}
    </Card>
  )
}
