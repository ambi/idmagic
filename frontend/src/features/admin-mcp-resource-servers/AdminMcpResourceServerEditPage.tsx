import { IconArrowLeft } from '@tabler/icons-react'
import { type FormEvent, useMemo, useState } from 'react'
import { AuthenticationAPIError, updateMcpResourceServer } from '../../api'
import { AdminShell } from '../../components/AdminShell'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { Card } from '../../components/ui/card'
import { useFormValidation } from '../../lib/form'
import { useDictionary } from '../../lib/i18n'
import type { McpResourceServer } from '../../types'
import { adminMcpResourceServersDictionary } from './AdminMcpResourceServersPage.i18n'
import { listURL } from './AdminMcpResourceServersShared'
import { McpResourceServerFormFields } from './McpResourceServerFormFields'
import { formValues, resourceServerSchema, scopeHintsInput, toForm } from './mcpResourceServerForm'

// AdminMcpResourceServerEditPage は MCP リソースサーバー編集の専用画面。
export function AdminMcpResourceServerEditPage({
  csrfToken,
  actorUsername,
  resourceServer,
}: {
  csrfToken: string
  actorUsername?: string
  resourceServer: McpResourceServer
}) {
  const [form, setForm] = useState(() => toForm(resourceServer))
  const [error, setError] = useState('')
  const [saving, setSaving] = useState(false)
  const t = useDictionary(adminMcpResourceServersDictionary)
  const schema = useMemo(
    () => resourceServerSchema(t, { resource: true }, form.scopes),
    [t, form.scopes],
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
      await updateMcpResourceServer(csrfToken, resourceServer.id, {
        name: data.name,
        access_token_ttl_seconds: data.accessTokenTTLSeconds,
        dpop_bound_access_tokens_required: form.dpopRequired,
        scopes: data.scopes,
        scope_hints: scopeHintsInput(form, data.scopes),
        access_rules: form.accessRules,
        state: form.state,
      })
      window.location.assign(listURL())
    } catch (cause) {
      setError(cause instanceof AuthenticationAPIError ? cause.message : t.saveFailedError)
      setSaving(false)
    }
  }

  return (
    <AdminShell
      active="mcp-resource-servers"
      actorUsername={actorUsername}
      title={t.editResource.replace('{resource}', resourceServer.name)}
      description={t.pageDescription}
      actions={
        <Button variant="outline" nativeButton={false} render={<a href={listURL()} />}>
          <IconArrowLeft size={16} aria-hidden="true" />
          {t.backToList}
        </Button>
      }
    >
      {error ? <Alert variant="destructive">{error}</Alert> : null}
      <Card className="w-full admin-form p-4">
        <form className="grid items-start gap-4 md:grid-cols-2" onSubmit={handleSubmit}>
          <McpResourceServerFormFields
            form={form}
            validation={validation}
            onChange={setForm}
            editing
            t={t}
          />
          <div className="flex gap-2.5 md:col-span-2">
            <Button type="submit" disabled={saving || !validation.data}>
              {t.update}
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
