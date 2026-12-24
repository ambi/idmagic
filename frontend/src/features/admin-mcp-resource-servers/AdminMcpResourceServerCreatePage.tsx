import { IconArrowLeft } from '@tabler/icons-react'
import { type FormEvent, useMemo, useState } from 'react'
import { AuthenticationAPIError, createMcpResourceServer, tenantURL } from '../../api'
import { AdminShell } from '../../components/AdminShell'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { Card } from '../../components/ui/card'
import { useFormValidation } from '../../lib/form'
import { useDictionary } from '../../lib/i18n'
import { adminMcpResourceServersDictionary } from './AdminMcpResourceServersPage.i18n'
import {
  detailURL,
  emptyForm,
  listURL,
  McpResourceServerFormFields,
  parseAccessRules,
  resourceServerSchema,
} from './AdminMcpResourceServersShared'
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
  const schema = useMemo(() => resourceServerSchema(t), [t])
  const validation = useFormValidation(schema, {
    resource: form.resource,
    name: form.name,
    accessTokenTTLSeconds: form.accessTokenTTLSeconds,
    scopes: form.scopes,
    accessRules: form.accessRules,
    gatewayRules: JSON.stringify(form.gatewayRules),
    upstreamURL: form.upstreamURL,
    connectorId: form.connectorId,
    downstreamResource: form.downstreamResource,
    downstreamScopes: form.downstreamScopes,
  })

  async function handleSubmit(event: FormEvent) {
    event.preventDefault()
    setError('')
    const data = validation.data
    if (!data) {
      validation.revealAll()
      return
    }
    const accessRules = parseAccessRules(data.accessRules) ?? []
    setSaving(true)
    try {
      const server = await createMcpResourceServer(csrfToken, {
        resource: data.resource,
        name: data.name,
        access_token_ttl_seconds: data.accessTokenTTLSeconds,
        dpop_bound_access_tokens_required: form.dpopRequired,
        scopes: data.scopes,
        scope_hints: Object.fromEntries(
          data.scopes.flatMap((scope) =>
            form.scopeHints[scope] ? [[scope, form.scopeHints[scope]]] : [],
          ),
        ),
        ...(accessRules.length > 0 ? { access_rules: accessRules } : {}),
        state: form.state,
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
            locked={false}
            t={t}
          />
          <a className="text-sm underline md:col-span-2" href={tenantURL('/admin/mcp-gateways')}>
            {t.gatewaySetup}
          </a>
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
