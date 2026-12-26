import { IconArrowLeft } from '@tabler/icons-react'
import { type FormEvent, useState } from 'react'
import { AuthenticationAPIError, createMcpResourceServer } from '../../api'
import { AdminShell } from '../../components/AdminShell'
import { FieldError } from '../../components/FieldError'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { Card } from '../../components/ui/card'
import { Input } from '../../components/ui/input'
import { Label } from '../../components/ui/label'
import {
  formSchema,
  optionalList,
  requiredText,
  requiredUrl,
  useFormValidation,
} from '../../lib/form'
import { useDictionary } from '../../lib/i18n'
import { LENGTH } from '../../lib/lengthLimits'
import { parseScopes } from '../../lib/mcpAccess'
import type { ScopeDescriptions } from '../../types'
import { adminMcpResourceServersDictionary } from './AdminMcpResourceServersPage.i18n'
import {
  assignmentsURL,
  listURL,
  ScopeDescriptionFields,
  scopeDescriptionsInput,
  ScopesField,
} from './AdminMcpResourceServersShared'

// resource は RFC 8707 のリソース指示子（フラグメントのない絶対 URI）である。
const schema = formSchema({
  name: requiredText(LENGTH.displayName),
  resource: requiredUrl({ noFragment: true }),
  scopes: optionalList(parseScopes),
})

// AdminMcpResourceServerCreatePage は名前、URL、スコープで MCP サーバーを登録し、続けて割当を決める画面を開く。
//ほかの項目はサーバーが決める (REQ-OAUTH2-052)。
export function AdminMcpResourceServerCreatePage({
  csrfToken,
  actorUsername,
}: {
  csrfToken: string
  actorUsername?: string
}) {
  const t = useDictionary(adminMcpResourceServersDictionary)
  const [form, setForm] = useState({ name: '', resource: '', scopes: '' })
  const [descriptions, setDescriptions] = useState<ScopeDescriptions>({})
  const [error, setError] = useState('')
  const [saving, setSaving] = useState(false)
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
    const scopeDescriptions = scopeDescriptionsInput(data.scopes, descriptions)
    try {
      const server = await createMcpResourceServer(csrfToken, {
        name: data.name,
        resource: data.resource,
        scopes: data.scopes,
        ...(Object.keys(scopeDescriptions).length > 0
          ? { scope_descriptions: scopeDescriptions }
          : {}),
      })
      window.location.assign(assignmentsURL(server.id))
    } catch (cause) {
      setError(cause instanceof AuthenticationAPIError ? cause.message : t.saveFailedError)
      setSaving(false)
    }
  }

  return (
    <AdminShell
      active="mcp-resource-servers"
      actorUsername={actorUsername}
      title={t.registerResourceServer}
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
            <Label htmlFor="resource" required>
              {t.resourceLabel}
            </Label>
            <Input
              id="resource"
              type="url"
              value={form.resource}
              placeholder={t.resourcePlaceholder}
              required
              onChange={(event) => setForm({ ...form, resource: event.target.value })}
              {...validation.fieldProps('resource')}
            />
            <FieldError form={validation} name="resource" />
            <p className="text-xs leading-5 text-slate-500">{t.resourceHelp}</p>
          </div>
          <ScopesField
            csrfToken={csrfToken}
            resource={schema.shape.resource.safeParse(form.resource).data as string | undefined}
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
          <div className="flex gap-2.5">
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
