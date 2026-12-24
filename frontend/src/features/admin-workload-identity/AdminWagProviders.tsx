import { type FormEvent, useEffect, useState } from 'react'
import { AuthenticationAPIError, tenantURL } from '../../api'
import {
  createWagProvider,
  getWagProvider,
  getWagSettings,
  listWagProviders,
  putWagSettings,
  updateWagProvider,
  type WagProvider,
  type WagSettings,
} from '../../api/wag'
import { AdminShell } from '../../components/AdminShell'
import { FieldError } from '../../components/FieldError'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { Card } from '../../components/ui/card'
import { Input } from '../../components/ui/input'
import { Label } from '../../components/ui/label'
import { Select } from '../../components/ui/select'
import { Toast } from '../../components/ui/toast'
import { useDictionary } from '../../lib/i18n'
import { ConfirmDialog } from './AdminWorkloadIdentityShared'
import { wagDictionary } from './Wag.i18n'
import { initialWagForm, type WagForm, useWagValidation } from './wagForm'

export const wagListURL = () => tenantURL('/admin/workload-identity/wag-providers')
export const wagDetailURL = (id: string) => `${wagListURL()}/${encodeURIComponent(id)}`
const noticeKey = (id: string) => `idmagic:wag-notice:${wagDetailURL(id)}`
const errorMessage = (cause: unknown, fallback: string) =>
  cause instanceof AuthenticationAPIError ? cause.message : fallback

type Actor = { csrfToken: string; actorUsername?: string }

export function AdminWagProvidersPage({
  csrfToken,
  actorUsername,
  providers: initialProviders,
  settings: initialSettings,
}: Actor & { providers: WagProvider[]; settings: WagSettings }) {
  const t = useDictionary(wagDictionary)
  const [providers, setProviders] = useState(initialProviders)
  const [settings, setSettings] = useState(initialSettings)
  const [confirm, setConfirm] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  async function refresh() {
    const [currentProviders, currentSettings] = await Promise.all([
      listWagProviders(),
      getWagSettings(),
    ])
    setProviders(currentProviders)
    setSettings(currentSettings)
  }
  async function changeAcceptance() {
    setBusy(true)
    setError('')
    try {
      await putWagSettings(csrfToken, { enabled: !settings.enabled })
      setSettings(await getWagSettings())
      setNotice(t.saved)
      setConfirm(false)
    } catch (cause) {
      setError(errorMessage(cause, t.failed))
      setConfirm(false)
    } finally {
      setBusy(false)
    }
  }
  return (
    <AdminShell
      active="workload-identity"
      actorUsername={actorUsername}
      title={t.title}
      description={t.description}
      list={{ total: providers.length, displayed: providers.length, onRefresh: refresh }}
      actions={
        <Button nativeButton={false} render={<a href={`${wagListURL()}/new`} />}>
          {t.registerProvider}
        </Button>
      }
    >
      <a href={tenantURL('/admin/workload-identity')}>{t.backWorkload}</a>
      <Card className="p-4 space-y-3">
        <h2 className="font-semibold">{t.acceptance}</h2>
        <p>{settings.enabled ? t.enabled : t.disabled}</p>
        <p className="text-sm text-slate-600">{t.acceptanceHelp}</p>
        <Button
          variant={settings.enabled ? 'destructive' : 'outline'}
          disabled={busy}
          onClick={() => {
            setError('')
            setConfirm(true)
          }}
        >
          {settings.enabled ? t.disableAcceptance : t.enableAcceptance}
        </Button>
      </Card>
      {error ? <Alert variant="destructive">{error}</Alert> : null}
      <Card className="overflow-auto">
        {providers.length === 0 ? (
          <p className="p-4">{t.empty}</p>
        ) : (
          <table className="w-full text-sm text-left">
            <thead>
              <tr>
                {[t.name, t.issuer, t.profile, t.status, t.detail].map((label) => (
                  <th className="p-3" key={label}>
                    {label}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {providers.map((provider) => (
                <tr className="border-t" key={provider.id}>
                  <td className="p-3">{provider.name}</td>
                  <td className="p-3 break-all">{provider.issuer}</td>
                  <td className="p-3">{provider.profile === 'wag' ? t.generic : t.claude}</td>
                  <td className="p-3">{provider.enabled ? t.enabled : t.disabled}</td>
                  <td className="p-3">
                    <Button
                      variant="outline"
                      nativeButton={false}
                      render={<a href={wagDetailURL(provider.id)} />}
                    >
                      {t.detail}
                    </Button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </Card>
      {confirm ? (
        <ConfirmDialog
          title={t.confirmTitle}
          message={`${t.confirmAcceptance.replace('{state}', settings.enabled ? t.disabled : t.enabled)} ${t.lifetimeHelp}`}
          confirmLabel={t.confirm}
          cancelLabel={t.cancel}
          onCancel={() => setConfirm(false)}
          onConfirm={changeAcceptance}
          busy={busy}
        />
      ) : null}
      <Toast message={notice} onDismiss={() => setNotice('')} />
    </AdminShell>
  )
}

export function AdminWagProviderFormPage({
  csrfToken,
  actorUsername,
  provider,
}: Actor & { provider?: WagProvider }) {
  const t = useDictionary(wagDictionary)
  const [form, setForm] = useState(() => initialWagForm(provider))
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  const validation = useWagValidation(form, !provider, t)
  const back = provider ? wagDetailURL(provider.id) : wagListURL()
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
      const input = { name: data.name, policies: data.policies, ...keys }
      const saved = provider
        ? await updateWagProvider(csrfToken, provider.id, input)
        : await createWagProvider(csrfToken, {
            ...input,
            issuer: data.issuer!,
            profile: form.profile,
            ...(data.partitionName
              ? { issuer_partition: { name: data.partitionName, value: data.partitionValue! } }
              : {}),
            ...(data.audienceTenant ? { audience_tenant: data.audienceTenant } : {}),
          })
      sessionStorage.setItem(noticeKey(saved.id), t.saved)
      window.location.assign(wagDetailURL(saved.id))
    } catch (cause) {
      setError(errorMessage(cause, t.failed))
      setSaving(false)
    }
  }
  function field(
    name: 'name' | 'issuer' | 'partitionName' | 'partitionValue' | 'audienceTenant' | 'jwksUri',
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
    <AdminShell
      active="workload-identity"
      actorUsername={actorUsername}
      title={provider ? t.editTitle : t.registerTitle}
      description={t.description}
    >
      <Card className="w-full admin-form p-4">
        <form className="grid items-start gap-4 md:grid-cols-2" onSubmit={submit}>
          {field('name', t.name, true)}
          {field('issuer', t.issuer, !provider, Boolean(provider))}
          <div className="space-y-2">
            <Label htmlFor="wag-profile">{t.profile}</Label>
            <Select
              id="wag-profile"
              value={form.profile}
              disabled={Boolean(provider) || saving}
              onValueChange={(value) => set('profile', value as WagForm['profile'])}
              options={[
                { value: 'wag', label: t.generic },
                { value: 'claude_managed_agents', label: t.claude },
              ]}
            />
          </div>
          {field('audienceTenant', t.audienceTenant, false, Boolean(provider))}
          {field('partitionName', t.partitionName, false, Boolean(provider))}
          {field(
            'partitionValue',
            t.partitionValue,
            !provider && Boolean(form.partitionName.trim()),
            Boolean(provider),
          )}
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
          <div className="md:col-span-2 space-y-2">
            <Label htmlFor="wag-policies" required>
              {t.policies}
            </Label>
            <p id="wag-policies-help" className="text-sm text-slate-600">
              {t.policiesHelp}
            </p>
            <textarea
              id="wag-policies"
              required
              rows={12}
              className="w-full rounded-md border border-slate-300 bg-white p-2 font-mono text-xs text-slate-900 focus:border-blue-500 focus:outline-none"
              placeholder={
                '[{"resource":"https://mcp.example.test/mcp","scopes":["tools:read"],"default_scopes":["tools:read"]}]'
              }
              value={form.policies}
              disabled={saving}
              aria-describedby="wag-policies-help"
              {...validation.fieldProps('policies')}
              onChange={(event) => set('policies', event.target.value)}
            />
            <FieldError form={validation} name="policies" />
          </div>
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
      </Card>
    </AdminShell>
  )
}

export function AdminWagProviderDetailPage({
  csrfToken,
  actorUsername,
  provider: initialProvider,
}: Actor & { provider: WagProvider }) {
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
    [t.profile, provider.profile === 'wag' ? t.generic : t.claude],
    [t.status, provider.enabled ? t.enabled : t.disabled],
    [t.keySource, provider.jwks_uri ?? t.inlineStored],
    [t.partitionName, provider.issuer_partition?.name ?? '—'],
    [t.partitionValue, provider.issuer_partition?.value ?? '—'],
    [t.audienceTenant, provider.audience_tenant ?? '—'],
  ]
  return (
    <AdminShell
      active="workload-identity"
      actorUsername={actorUsername}
      title={t.detailTitle}
      description={t.description}
      actions={
        <>
          <Button variant="outline" nativeButton={false} render={<a href={wagListURL()} />}>
            {t.back}
          </Button>
          <Button nativeButton={false} render={<a href={`${wagDetailURL(provider.id)}/edit`} />}>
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
        <h2 className="font-semibold">{t.policies}</h2>
        <pre className="overflow-auto text-sm">{JSON.stringify(provider.policies, null, 2)}</pre>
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
