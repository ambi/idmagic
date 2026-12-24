import { useMemo, useState, type FormEvent } from 'react'
import { Link } from '@tanstack/react-router'
import { AuthenticationAPIError } from '../../api'
import { createUpstreamOAuthConnector } from '../../api/admin'
import { AdminShell } from '../../components/AdminShell'
import { FieldError } from '../../components/FieldError'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { Card } from '../../components/ui/card'
import { Input } from '../../components/ui/input'
import { Label } from '../../components/ui/label'
import {
  formSchema,
  optionalUrl,
  requiredSecret,
  requiredText,
  requiredUrl,
  rule,
  scopeText,
  useFormValidation,
} from '../../lib/form'
import { useDictionary } from '../../lib/i18n'
import type { UpstreamOAuthExecutionRule } from '../../types'
import { adminUpstreamOAuthDictionary } from './AdminUpstreamOAuthPage.i18n'

const emptyForm = {
  name: '',
  authorization_endpoint: '',
  token_endpoint: '',
  revocation_endpoint: '',
  client_id: '',
  client_secret: '',
  allowed_scopes: '',
  rules: '[]',
}

// 規則は upstreamoauth/domain の Connector.Validate に従う。端点は https の絶対 URL で、userinfo と
// フラグメントを持たない。内部のアドレスかどうかは名前の解決に関わるので、サーバーが判定する。
// 実行の規則は 100 件までの JSON の配列で、各項目の中身はサーバーが検査する。
function connectorSchema(rulesInvalid: string) {
  return formSchema({
    name: requiredText(),
    authorization_endpoint: requiredUrl({ https: true }),
    token_endpoint: requiredUrl({ https: true }),
    revocation_endpoint: optionalUrl({ https: true }),
    client_id: requiredText(),
    client_secret: requiredSecret(),
    allowed_scopes: scopeText(),
    rules: rule(requiredText(), (value) => {
      const rules = parseRules(value)
      if (rules === null) return { kind: 'message', text: rulesInvalid }
      return rules.length > MAX_EXECUTION_RULES
        ? { kind: 'tooMany', max: MAX_EXECUTION_RULES }
        : undefined
    }),
  })
}

const MAX_EXECUTION_RULES = 100

export function parseRules(raw: string): UpstreamOAuthExecutionRule[] | null {
  try {
    const parsed: unknown = JSON.parse(raw)
    return Array.isArray(parsed) ? (parsed as UpstreamOAuthExecutionRule[]) : null
  } catch {
    return null
  }
}

export function AdminUpstreamOAuthCreatePage({
  csrfToken,
  actorUsername,
  onCreated,
}: {
  csrfToken: string
  actorUsername?: string
  onCreated: () => void | Promise<void>
}) {
  const t = useDictionary(adminUpstreamOAuthDictionary)
  const [form, setForm] = useState(emptyForm)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const schema = useMemo(() => connectorSchema(t.rulesInvalid), [t.rulesInvalid])
  const validation = useFormValidation(schema, form)
  async function submit(event: FormEvent) {
    event.preventDefault()
    const data = validation.data
    if (!data) {
      validation.revealAll()
      return
    }
    setBusy(true)
    setError('')
    try {
      await createUpstreamOAuthConnector(csrfToken, {
        name: data.name,
        authorization_endpoint: data.authorization_endpoint,
        token_endpoint: data.token_endpoint,
        ...(data.revocation_endpoint ? { revocation_endpoint: data.revocation_endpoint } : {}),
        client_id: data.client_id,
        client_secret: data.client_secret,
        allowed_scopes: data.allowed_scopes?.split(' ') ?? [],
        rules: parseRules(data.rules) ?? [],
      })
      await onCreated()
    } catch (cause) {
      setError(cause instanceof AuthenticationAPIError ? cause.message : t.genericError)
    } finally {
      setBusy(false)
    }
  }
  const field = (key: keyof typeof emptyForm, label: string, type = 'text', required = true) => (
    <div className="grid gap-1.5">
      <Label htmlFor={`service-connection-${key}`} required={required} optional={!required}>
        {label}
      </Label>
      <Input
        id={`service-connection-${key}`}
        name={`service-connection-${key}`}
        type={type}
        required={required}
        autoComplete={key === 'client_secret' ? 'new-password' : 'off'}
        value={form[key]}
        onChange={(event) => setForm({ ...form, [key]: event.target.value })}
        {...validation.fieldProps(key)}
      />
      <FieldError form={validation} name={key} />
    </div>
  )
  return (
    <AdminShell
      active="upstream-oauth"
      actorUsername={actorUsername}
      title={t.addTitle}
      description={t.description}
      actions={
        <Button variant="outline" nativeButton={false} render={<Link to="/admin/upstream-oauth" />}>
          {t.back}
        </Button>
      }
    >
      <Card className="admin-form p-6">
        <form
          className="grid items-start gap-5 md:grid-cols-2"
          autoComplete="off"
          onSubmit={(event) => void submit(event)}
        >
          {error ? (
            <Alert className="md:col-span-2" variant="destructive">
              {error}
            </Alert>
          ) : null}
          {field('name', t.name)}
          {field('client_id', t.clientId)}
          {field('authorization_endpoint', t.authorizationEndpoint, 'url')}
          {field('token_endpoint', t.tokenEndpoint, 'url')}
          {field('revocation_endpoint', t.revocationEndpoint, 'url', false)}
          {field('client_secret', t.clientSecret, 'password')}
          <div className="md:col-span-2">{field('allowed_scopes', t.allowedScopes)}</div>
          <div className="grid gap-1.5 md:col-span-2">
            <Label htmlFor="service-connection-rules" required>
              {t.rules}
            </Label>
            <textarea
              id="service-connection-rules"
              name="service-connection-rules"
              required
              className="min-h-40 rounded-md border border-slate-300 p-3 font-mono text-sm"
              value={form.rules}
              onChange={(event) => setForm({ ...form, rules: event.target.value })}
              {...validation.fieldProps('rules')}
              aria-describedby={[
                'service-connection-rules-help',
                validation.fieldProps('rules')['aria-describedby'],
              ]
                .filter(Boolean)
                .join(' ')}
            />
            <FieldError form={validation} name="rules" />
            <p id="service-connection-rules-help" className="text-xs text-slate-500">
              {t.rulesHelp}
            </p>
          </div>
          <div className="flex gap-2 md:col-span-2">
            <Button type="submit" disabled={busy || !validation.data}>
              {t.register}
            </Button>
            <Button
              variant="outline"
              nativeButton={false}
              render={<Link to="/admin/upstream-oauth" />}
            >
              {t.cancel}
            </Button>
          </div>
        </form>
      </Card>
    </AdminShell>
  )
}
