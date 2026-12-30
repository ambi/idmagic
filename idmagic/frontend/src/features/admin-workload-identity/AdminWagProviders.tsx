import type { WagProviderResponse } from '../../types'
import { type FormEvent, useEffect, useState } from 'react'
import { AuthenticationAPIError, tenantURL } from '../../api'
import { createWagProvider, getWagProvider, updateWagProvider } from '../../api/wag'
import { AdminShell } from '../../components/AdminShell'
import { FieldError } from '../../components/FieldError'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { Card } from '../../components/ui/card'
import { Input } from '../../components/ui/input'
import { Label } from '../../components/ui/label'
import { Select } from '../../components/ui/select'
import { Toast } from '../../components/ui/toast'
import { ConfirmDialog } from '../../components/ConfirmDialog'
import { workloadIdentityListURL, wagProviderDetailURL } from '../../lib/workloadIdentityNavigation'
import { useDictionary } from '../../lib/i18n'
import { wagDictionary } from './Wag.i18n'
import { WagAgentLinksSection } from '../../components/WagAgentLinksSection'
import { initialWagForm, type WagForm, useWagValidation } from './wagForm'

const noticeKey = (id: string) => `idmagic:wag-notice:${wagProviderDetailURL(id)}`
const errorMessage = (cause: unknown, fallback: string) =>
  cause instanceof AuthenticationAPIError ? cause.message : fallback

type Actor = { csrfToken: string; actorUsername?: string }

const kindLabel = (profile: WagProviderResponse['profile'], t: typeof wagDictionary.en) =>
  profile === 'wag' ? t.generic : t.claude

export function AdminWagProviderEditPage({
  csrfToken,
  actorUsername,
  provider,
}: Actor & { provider: WagProviderResponse }) {
  const t = useDictionary(wagDictionary)
  return (
    <AdminShell
      active="agents"
      actorUsername={actorUsername}
      title={t.editTitle}
      description={t.description}
    >
      <Card className="w-full admin-form p-4">
        <WagProviderForm csrfToken={csrfToken} profile={provider.profile} provider={provider} />
      </Card>
    </AdminShell>
  )
}

// WagProviderForm は WAG の発行元の登録と編集の入力欄で、種類に要る欄だけを示す (REQ-WORKLOADIDENTITY-024)。
export function WagProviderForm({
  csrfToken,
  profile,
  provider,
}: {
  csrfToken: string
  profile: WagProviderResponse['profile']
  provider?: WagProviderResponse
}) {
  const t = useDictionary(wagDictionary)
  const generic = profile === 'wag'
  const [form, setForm] = useState(() => initialWagForm(provider))
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  const validation = useWagValidation(form, !provider, generic)
  const back = provider ? wagProviderDetailURL(provider.id) : workloadIdentityListURL()
  const set = <K extends keyof WagForm>(name: K, value: WagForm[K]) =>
    setForm((current) => ({ ...current, [name]: value }))
  async function submit(event: FormEvent) {
    event.preventDefault()
    const data = validation.data
    if (!data) {
      validation.revealAll()
      return
    }
    setError('')
    setSaving(true)
    const keys =
      form.source === 'uri'
        ? { jwks_uri: data.jwksUri }
        : form.source === 'inline'
          ? { jwks: data.jwks }
          : form.source === 'discover'
            ? { discover_jwks: true as const }
            : {}
    try {
      const input = { name: data.name, ...keys }
      const saved = provider
        ? await updateWagProvider(csrfToken, provider.id, input)
        : await createWagProvider(csrfToken, {
            ...input,
            issuer: data.issuer!,
            profile,
            ...(data.partitionName
              ? { issuer_partition: { name: data.partitionName, value: data.partitionValue! } }
              : {}),
            ...(data.audienceTenant ? { audience_tenant: data.audienceTenant } : {}),
            ...(data.identityClaim ? { identity_claim: data.identityClaim } : {}),
          })
      sessionStorage.setItem(noticeKey(saved.id), t.saved)
      window.location.assign(wagProviderDetailURL(saved.id))
    } catch (cause) {
      setError(errorMessage(cause, t.failed))
      setSaving(false)
    }
  }
  function field(
    name:
      | 'name'
      | 'issuer'
      | 'partitionName'
      | 'partitionValue'
      | 'audienceTenant'
      | 'identityClaim'
      | 'jwksUri',
    label: string,
    required = false,
    disabled = false,
  ) {
    return (
      <div className="space-y-2" key={name}>
        <Label htmlFor={`wag-${name}`} required={required} optional={!required}>
          {label}
        </Label>
        <Input
          id={`wag-${name}`}
          name={name}
          type={name === 'issuer' || name === 'jwksUri' ? 'url' : 'text'}
          value={form[name]}
          disabled={disabled || saving}
          required={required}
          {...validation.fieldProps(name)}
          onChange={(event) => set(name, event.target.value)}
        />
        <FieldError form={validation} name={name} />
      </div>
    )
  }
  return (
    <form className="grid items-start gap-4 md:grid-cols-2" onSubmit={submit}>
      <p className="md:col-span-2 text-sm text-slate-600">
        {provider ? `${t.kind}: ${kindLabel(profile, t)}` : generic ? t.genericHelp : t.claudeHelp}
      </p>
      {field('name', t.name, true)}
      {field('issuer', t.issuer, !provider, Boolean(provider))}

      {field('audienceTenant', t.audienceTenant, false, Boolean(provider))}
      {generic ? (
        <>
          {field('partitionName', t.partitionName, false, Boolean(provider))}
          {field(
            'partitionValue',
            t.partitionValue,
            !provider && Boolean(form.partitionName.trim()),
            Boolean(provider),
          )}
          <div className="space-y-1">
            {field('identityClaim', t.identityClaim, false, Boolean(provider))}
            <p className="text-xs text-slate-500">{t.identityClaimHelp}</p>
          </div>
        </>
      ) : null}
      {provider ? <p className="md:col-span-2 text-sm text-slate-600">{t.immutable}</p> : null}
      <div className="md:col-span-2 space-y-2">
        <Label htmlFor="wag-source">{t.keySource}</Label>
        <Select
          id="wag-source"
          value={form.source}
          disabled={saving}
          onValueChange={(value) => set('source', value as WagForm['source'])}
          options={[
            ...(provider ? [{ value: 'keep', label: t.keep }] : []),
            { value: 'uri', label: t.uri },
            { value: 'inline', label: t.inline },
            { value: 'discover', label: t.discover },
          ]}
        />
        <p className="text-sm text-slate-600">{t.keyHelp}</p>
      </div>
      {form.source === 'uri' ? field('jwksUri', t.jwksUri, true) : null}
      {form.source === 'inline' ? (
        <div className="md:col-span-2 space-y-2">
          <Label htmlFor="wag-jwks" required>
            {t.jwks}
          </Label>
          <textarea
            id="wag-jwks"
            rows={6}
            className="w-full rounded-md border border-slate-300 bg-white p-2 font-mono text-xs text-slate-900 focus:border-blue-500 focus:outline-none"
            required
            value={form.jwks}
            disabled={saving}
            {...validation.fieldProps('jwks')}
            onChange={(event) => set('jwks', event.target.value)}
          />
          <FieldError form={validation} name="jwks" />
        </div>
      ) : null}
      {error ? (
        <Alert variant="destructive" className="md:col-span-2">
          {error}
        </Alert>
      ) : null}
      <div className="md:col-span-2 flex gap-3">
        <Button type="submit" disabled={saving || !validation.data}>
          {saving ? t.saving : provider ? t.save : t.register}
        </Button>
        <Button variant="outline" nativeButton={false} render={<a href={back} />}>
          {t.cancel}
        </Button>
      </div>
    </form>
  )
}

export function AdminWagProviderDetailPage({
  csrfToken,
  actorUsername,
  provider: initialProvider,
}: Actor & { provider: WagProviderResponse }) {
  const t = useDictionary(wagDictionary)
  const [provider, setProvider] = useState(initialProvider)
  const [confirm, setConfirm] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  useEffect(() => {
    const key = noticeKey(initialProvider.id)
    const message = sessionStorage.getItem(key)
    sessionStorage.removeItem(key)
    if (message) setNotice(message)
  }, [initialProvider.id])
  async function changeStatus() {
    setBusy(true)
    setError('')
    try {
      await updateWagProvider(csrfToken, provider.id, { enabled: !provider.enabled })
      setProvider(await getWagProvider(provider.id))
      setNotice(t.saved)
    } catch (cause) {
      setError(errorMessage(cause, t.failed))
    } finally {
      setBusy(false)
      setConfirm(false)
    }
  }
  const fields = [
    [t.name, provider.name],
    [t.issuer, provider.issuer],
    [t.kind, kindLabel(provider.profile, t)],
    [t.status, provider.enabled ? t.enabled : t.disabled],
    [t.keySource, provider.jwks_uri ?? t.inlineStored],
    [t.partitionName, provider.issuer_partition?.name ?? '—'],
    [t.partitionValue, provider.issuer_partition?.value ?? '—'],
    [t.audienceTenant, provider.audience_tenant ?? '—'],
    [t.identityClaim, provider.identity_claim],
  ]
  return (
    <AdminShell
      active="agents"
      actorUsername={actorUsername}
      title={t.detailTitle}
      description={t.description}
      actions={
        <>
          <Button
            variant="outline"
            nativeButton={false}
            render={<a href={workloadIdentityListURL()} />}
          >
            {t.back}
          </Button>
          <Button
            nativeButton={false}
            render={<a href={`${wagProviderDetailURL(provider.id)}/edit`} />}
          >
            {t.edit}
          </Button>
        </>
      }
    >
      <Card className="p-4 space-y-4">
        <dl className="grid gap-3 md:grid-cols-2">
          {fields.map(([label, value]) => (
            <div key={label}>
              <dt className="text-sm text-slate-500">{label}</dt>
              <dd className="break-all">{value}</dd>
            </div>
          ))}
        </dl>
        <p className="text-sm text-slate-600">{t.lifetimeHelp}</p>
        <Button
          variant={provider.enabled ? 'destructive' : 'outline'}
          disabled={busy}
          onClick={() => {
            setError('')
            setConfirm(true)
          }}
        >
          {provider.enabled ? t.disable : t.enable}
        </Button>
        <a className="block" href={tenantURL('/admin/audit-events')}>
          {t.audit}
        </a>
        {error ? <Alert variant="destructive">{error}</Alert> : null}
      </Card>
      <WagAgentLinksSection csrfToken={csrfToken} provider={provider} />
      {confirm ? (
        <ConfirmDialog
          title={t.confirmTitle}
          message={`${t.confirmProvider.replace('{name}', provider.name).replace('{state}', provider.enabled ? t.disabled : t.enabled)} ${t.lifetimeHelp}`}
          confirmLabel={t.confirm}
          cancelLabel={t.cancel}
          onCancel={() => setConfirm(false)}
          onConfirm={changeStatus}
          busy={busy}
        />
      ) : null}
      <Toast message={notice} onDismiss={() => setNotice('')} />
    </AdminShell>
  )
}
