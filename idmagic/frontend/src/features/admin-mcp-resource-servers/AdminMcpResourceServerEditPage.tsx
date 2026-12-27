import type { McpResourceServerResponse } from '../../types'
import { IconArrowLeft } from '@tabler/icons-react'
import { type FormEvent, useState } from 'react'
import { AuthenticationAPIError, updateMcpResourceServer } from '../../api'
import { AdminShell } from '../../components/AdminShell'
import { FieldError } from '../../components/FieldError'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { Card } from '../../components/ui/card'
import { Input } from '../../components/ui/input'
import { Label } from '../../components/ui/label'
import { Select } from '../../components/ui/select'
import { formSchema, optionalList, requiredText, useFormValidation } from '../../lib/form'
import { useDictionary } from '../../lib/i18n'
import { LENGTH } from '../../lib/lengthLimits'
import { parseScopes } from '../../lib/mcpAccess'
import { adminMcpResourceServersDictionary } from './AdminMcpResourceServersPage.i18n'
import {
  detailURL,
  ExchangeFields,
  exchangeInput,
  exchangeSchemas,
  exchangeValues,
  ScopeDescriptionFields,
  scopeDescriptionsInput,
  ScopesField,
} from './AdminMcpResourceServersShared'

const fields = {
  name: requiredText(LENGTH.displayName),
  scopes: optionalList(parseScopes),
}

// AdminMcpResourceServerEditPage は名前、状態、スコープと、承認と交換の設定を編集する (REQ-OAUTH2-143)。
export function AdminMcpResourceServerEditPage({
  csrfToken,
  actorUsername,
  resourceServer,
}: {
  csrfToken: string
  actorUsername?: string
  resourceServer: McpResourceServerResponse
}) {
  const t = useDictionary(adminMcpResourceServersDictionary)
  const [form, setForm] = useState({
    name: resourceServer.name,
    scopes: resourceServer.scopes.join(' '),
    ...exchangeValues(resourceServer),
  })
  const [descriptions, setDescriptions] = useState(resourceServer.scope_descriptions ?? {})
  const [state, setState] = useState(resourceServer.state)
  const detail = detailURL(resourceServer.id)
  const [error, setError] = useState('')
  const [saving, setSaving] = useState(false)
  const validation = useFormValidation(formSchema({ ...fields, ...exchangeSchemas(form) }), form)

  async function submit(event: FormEvent) {
    event.preventDefault()
    const data = validation.data
    if (!data) {
      validation.revealAll()
      return
    }
    setError('')
    setSaving(true)
    try {
      await updateMcpResourceServer(csrfToken, resourceServer.id, {
        name: data.name,
        state,
        ...scopesInput(resourceServer, data.scopes),
        ...(descriptions === resourceServer.scope_descriptions ||
        (resourceServer.scope_descriptions === undefined && Object.keys(descriptions).length === 0)
          ? {}
          : { scope_descriptions: scopeDescriptionsInput(data.scopes, descriptions) }),
        ...exchangeInput(data, resourceServer),
      })
      window.location.assign(detail)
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
        <Button variant="outline" nativeButton={false} render={<a href={detail} />}>
          <IconArrowLeft size={16} aria-hidden="true" />
          {t.backToDetail}
        </Button>
      }
    >
      {error ? <Alert variant="destructive">{error}</Alert> : null}
      <Card className="w-full admin-form p-4">
        <form className="grid items-start gap-4" onSubmit={submit}>
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="name" required>
              {t.nameLabel}
            </Label>
            <Input
              id="name"
              value={form.name}
              required
              onChange={(event) => setForm({ ...form, name: event.target.value })}
              {...validation.fieldProps('name')}
            />
            <FieldError form={validation} name="name" />
          </div>
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="resource">{t.resourceLabel}</Label>
            <Input id="resource" value={resourceServer.resource} disabled readOnly />
          </div>
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="state">{t.stateLabel}</Label>
            <Select
              id="state"
              value={state}
              onValueChange={(next) => setState(next as McpResourceServerResponse['state'])}
              options={[
                { value: 'active', label: t.statusActive },
                { value: 'disabled', label: t.statusDisabled },
              ]}
            />
          </div>
          <ScopesField
            csrfToken={csrfToken}
            resource={resourceServer.resource}
            value={form.scopes}
            onChange={(update) =>
              setForm((current) => ({ ...current, scopes: update(current.scopes) }))
            }
          />
          <ScopeDescriptionFields
            scopes={[...new Set(parseScopes(form.scopes))]}
            value={descriptions}
            onChange={setDescriptions}
          />
          <ExchangeFields
            values={form}
            validation={validation}
            onChange={(next) => setForm({ ...form, ...next })}
          />
          <div className="flex gap-2.5">
            <Button type="submit" disabled={saving || !validation.data}>
              {t.update}
            </Button>
            <Button variant="outline" nativeButton={false} render={<a href={detail} />}>
              {t.cancel}
            </Button>
          </div>
        </form>
      </Card>
    </AdminShell>
  )
}

// scopesInput は、スコープを変えたときだけ送る。
function scopesInput(server: McpResourceServerResponse, scopes: string[]) {
  return scopes.join(' ') === server.scopes.join(' ') ? {} : { scopes }
}
