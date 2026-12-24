import { IconArrowLeft } from '@tabler/icons-react'
import { type FormEvent, useMemo, useState } from 'react'
import { AuthenticationAPIError, updateMcpResourceServer } from '../../api'
import { AdminShell } from '../../components/AdminShell'
import { FieldError } from '../../components/FieldError'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { Card } from '../../components/ui/card'
import { Input } from '../../components/ui/input'
import { Label } from '../../components/ui/label'
import { Select } from '../../components/ui/select'
import { formSchema, optionalList, requiredText, rule, useFormValidation } from '../../lib/form'
import { gatewayURLOf } from '../../lib/gatewayNav'
import { useDictionary } from '../../lib/i18n'
import { LENGTH } from '../../lib/lengthLimits'
import { isTierScope, parseScopes } from '../../lib/mcpAccess'
import type { McpResourceServer } from '../../types'
import { adminMcpResourceServersDictionary } from './AdminMcpResourceServersPage.i18n'
import { listURL } from './AdminMcpResourceServersShared'

// AdminMcpResourceServerEditPage は名前、状態と、MCP サーバー自身が検査するスコープを編集する。IdMagic が中継する
// MCP サーバーの名前と URL はゲートウェイ コンソールが持つ (REQ-OAUTH2-140)。
export function AdminMcpResourceServerEditPage({
  csrfToken,
  actorUsername,
  resourceServer,
}: {
  csrfToken: string
  actorUsername?: string
  // resourceServer は Gateway の情報を加えた接続先である。
  resourceServer: McpResourceServer
}) {
  const t = useDictionary(adminMcpResourceServersDictionary)
  const relayed = resourceServer.gateway_hosting === 'managed'
  const [form, setForm] = useState({
    name: resourceServer.name,
    scopes: resourceServer.scopes.join(' '),
  })
  const [state, setState] = useState(resourceServer.state)
  const [error, setError] = useState('')
  const [saving, setSaving] = useState(false)
  const schema = useMemo(
    () =>
      formSchema({
        name: requiredText(LENGTH.displayName),
        scopes: rule(optionalList(parseScopes), (scopes) =>
          scopes.some(isTierScope) ? { kind: 'message', text: t.scopesTierReserved } : undefined,
        ),
      }),
    [t],
  )
  const validation = useFormValidation(schema, form)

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
      await updateMcpResourceServer(
        csrfToken,
        resourceServer.id,
        relayed
          ? { state }
          : { name: data.name, state, ...scopesInput(resourceServer, data.scopes) },
      )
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
        <form className="grid items-start gap-4" onSubmit={submit}>
          {relayed ? (
            <p className="text-sm text-slate-600">
              {t.relayedEditHelp}{' '}
              <a className="underline" href={gatewayURLOf(resourceServer)}>
                {t.openInGateway}
              </a>
            </p>
          ) : null}
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="name" required={!relayed}>
              {t.nameLabel}
            </Label>
            <Input
              id="name"
              value={form.name}
              required
              disabled={relayed}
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
              onValueChange={(next) => setState(next as McpResourceServer['state'])}
              options={[
                { value: 'active', label: t.statusActive },
                { value: 'disabled', label: t.statusDisabled },
              ]}
            />
          </div>
          {relayed ? null : (
            <details className="text-sm">
              <summary className="cursor-pointer text-slate-600">{t.advancedSettings}</summary>
              <div className="mt-3 flex flex-col gap-1.5">
                <Label htmlFor="scopes">{t.scopesLabel}</Label>
                <Input
                  id="scopes"
                  value={form.scopes}
                  onChange={(event) => setForm({ ...form, scopes: event.target.value })}
                  {...validation.fieldProps('scopes')}
                />
                <FieldError form={validation} name="scopes" />
                <p className="text-xs leading-5 text-slate-500">{t.scopesHelp}</p>
              </div>
            </details>
          )}
          <div className="flex gap-2.5">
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

// scopesInput は、スコープを変えたときだけ送る。API で登録した権限の影響は、残したスコープの分だけを引き継ぐ。
function scopesInput(server: McpResourceServer, scopes: string[]) {
  if (scopes.join(' ') === server.scopes.join(' ')) return {}
  const hints = server.scope_hints ?? {}
  return {
    scopes,
    ...(Object.keys(hints).length > 0
      ? {
          scope_hints: Object.fromEntries(
            Object.entries(hints).filter(([scope]) => scopes.includes(scope)),
          ),
        }
      : {}),
  }
}
