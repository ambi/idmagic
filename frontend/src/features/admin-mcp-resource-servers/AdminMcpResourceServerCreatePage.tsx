import { IconArrowLeft } from '@tabler/icons-react'
import { type FormEvent, useMemo, useState } from 'react'
import { AuthenticationAPIError, createMcpResourceServer } from '../../api'
import { AdminShell } from '../../components/AdminShell'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { Card } from '../../components/ui/card'
import { useFormValidation } from '../../lib/form'
import { useDictionary } from '../../lib/i18n'
import { adminMcpResourceServersDictionary } from './AdminMcpResourceServersPage.i18n'
import { detailURL, gatewayListURL, listURL } from './AdminMcpResourceServersShared'
import { McpResourceServerFormFields } from './McpResourceServerFormFields'
import {
  emptyForm,
  formValues,
  relayedUpstreamInput,
  resourceServerSchema,
  scopeHintsInput,
} from './mcpResourceServerForm'

// AdminMcpResourceServerCreatePage は接続先を登録する。IdMagic 経由の中継も同じ保存で登録する (REQ-OAUTH2-140)。
export function AdminMcpResourceServerCreatePage({
  csrfToken,
  actorUsername,
}: {
  csrfToken: string
  actorUsername?: string
}) {
  const [form, setForm] = useState(emptyForm)
  const [error, setError] = useState('')
  const [saving, setSaving] = useState(false)
  const t = useDictionary(adminMcpResourceServersDictionary)
  const relay = form.connection === 'relay'
  const connector = relay && form.upstreamAuthentication === 'upstream_oauth'
  const rest = relay && !!form.rest
  const schema = useMemo(
    () =>
      resourceServerSchema(
        t,
        { resource: !relay, path: relay, upstream: relay, connector, rest },
        form.scopes,
      ),
    [t, relay, connector, rest, form.scopes],
  )
  const validation = useFormValidation(schema, formValues(form))

  async function handleSubmit(event: FormEvent) {
    event.preventDefault()
    setError('')
    const data = validation.data
    if (!data) {
      validation.revealAll()
      return
    }
    setSaving(true)
    try {
      const server = await createMcpResourceServer(csrfToken, {
        ...(relay ? {} : { resource: data.resource }),
        name: data.name,
        access_token_ttl_seconds: data.accessTokenTTLSeconds,
        dpop_bound_access_tokens_required: form.dpopRequired,
        scopes: data.scopes,
        scope_hints: scopeHintsInput(form, data.scopes),
        ...(relay ? { relay: { path: form.path.trim(), ...relayedUpstreamInput(form) } } : {}),
      })
      window.location.assign(detailURL(server.id))
    } catch (cause) {
      setError(cause instanceof AuthenticationAPIError ? cause.message : t.saveFailedError)
    } finally {
      setSaving(false)
    }
  }

  return (
    <AdminShell
      active="mcp-resource-servers"
      actorUsername={actorUsername}
      title={t.registerResourceServerTitle}
      description={t.pageDescription}
    >
      <div className="mb-4">
        <Button
          variant="ghost"
          size="icon"
          nativeButton={false}
          render={<a href={listURL()} />}
          aria-label={t.backToList}
        >
          <IconArrowLeft size={18} aria-hidden="true" />
        </Button>
      </div>
      {error ? <Alert variant="destructive">{error}</Alert> : null}
      <Card className="w-full admin-form p-4">
        <form className="grid items-start gap-4 md:grid-cols-2" onSubmit={handleSubmit}>
          <McpResourceServerFormFields
            form={form}
            validation={validation}
            onChange={setForm}
            editing={false}
            t={t}
          />
          {relay ? null : (
            <p className="text-sm text-slate-500 md:col-span-2">
              {t.selfHostedSetup}{' '}
              <a className="underline" href={gatewayListURL()}>
                {t.selfHostedSetupLink}
              </a>
            </p>
          )}
          <div className="flex gap-2.5 md:col-span-2">
            <Button type="submit" disabled={saving || !validation.data}>
              {t.register}
            </Button>
            <Button variant="outline" nativeButton={false} render={<a href={listURL()} />}>
              {t.cancel}
            </Button>
          </div>
        </form>
      </Card>
    </AdminShell>
  )
}
