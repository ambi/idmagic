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
import { Select } from '../../components/ui/select'
import {
  formSchema,
  optionalUrl,
  requiredSecret,
  requiredText,
  requiredUrl,
  rule,
  scopeText,
  text,
  useFormValidation,
} from '../../lib/form'
import { useDictionary } from '../../lib/i18n'
import type { UpstreamOAuthConnector, UpstreamOAuthExecutionRule } from '../../types'
import { adminUpstreamOAuthDictionary } from './AdminUpstreamOAuthPage.i18n'
import { ExecutionRulesFields } from './ExecutionRulesFields'
import { executionRuleProblems } from './executionRuleProblems'
import { type ServiceTemplate, serviceTemplates } from './serviceTemplates'

const emptyForm = {
  name: '',
  authorization_endpoint: '',
  token_endpoint: '',
  revocation_endpoint: '',
  client_id: '',
  client_secret: '',
  allowed_scopes: '',
}

const MAX_EXECUTION_RULES = 100

const splitScopes = (value: string) => value.split(/\s+/).filter(Boolean)

// 規則は upstreamoauth/domain の Connector.Validate に従う。端点は https の絶対 URL で、userinfo と
// フラグメントを持たない。内部のアドレスかどうかは名前の解決に関わるので、サーバーが判定する。
function connectorSchema(rulesIncomplete: string, allowedScopes: string) {
  return formSchema({
    name: requiredText(),
    authorization_endpoint: requiredUrl({ https: true }),
    token_endpoint: requiredUrl({ https: true }),
    revocation_endpoint: optionalUrl({ https: true }),
    client_id: requiredText(),
    client_secret: requiredSecret(),
    allowed_scopes: scopeText(),
    // 検証の欄は文字列なので、行で編集した規則を JSON にして渡す。
    rules: rule(text(), (value) => {
      const rules = JSON.parse(value) as UpstreamOAuthExecutionRule[]
      if (rules.length > MAX_EXECUTION_RULES) return { kind: 'tooMany', max: MAX_EXECUTION_RULES }
      const problems = executionRuleProblems(rules, splitScopes(allowedScopes))
      return problems.some((row) => Object.keys(row).length > 0)
        ? { kind: 'message', text: rulesIncomplete }
        : undefined
    }),
  })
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
  const [template, setTemplate] = useState<ServiceTemplate>()
  const [form, setForm] = useState(emptyForm)
  const [authMethod, setAuthMethod] =
    useState<UpstreamOAuthConnector['token_endpoint_auth_method']>('client_secret_basic')
  const [rules, setRules] = useState<UpstreamOAuthExecutionRule[]>([])
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const schema = useMemo(
    () => connectorSchema(t.rulesIncomplete, form.allowed_scopes),
    [t.rulesIncomplete, form.allowed_scopes],
  )
  const validation = useFormValidation(schema, { ...form, rules: JSON.stringify(rules) })

  // カスタムへ戻すときは、入力した値を残す。クライアントの資格情報はどのテンプレートでも残す。
  function applyTemplate(key: string) {
    const next = serviceTemplates.find((item) => item.key === key)
    setTemplate(next)
    if (!next) return
    setForm({
      ...form,
      name: form.name === '' || form.name === template?.name ? next.name : form.name,
      authorization_endpoint: next.authorization_endpoint,
      token_endpoint: next.token_endpoint,
      revocation_endpoint: next.revocation_endpoint,
      allowed_scopes: next.allowed_scopes,
    })
    setAuthMethod(next.token_endpoint_auth_method)
    setRules(next.rules)
  }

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
        token_endpoint_auth_method: authMethod,
        client_secret: data.client_secret,
        allowed_scopes: data.allowed_scopes?.split(' ') ?? [],
        rules,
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
  const setup = {
    google: t.templateGoogle,
    microsoft: t.templateMicrosoft,
    slack: t.templateSlack,
    github: t.templateGithub,
    box: t.templateBox,
  }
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
          <div className="grid gap-1.5 md:col-span-2">
            <Label htmlFor="service-connection-template">{t.template}</Label>
            <Select
              id="service-connection-template"
              value={template?.key ?? ''}
              onValueChange={applyTemplate}
              className="max-w-md"
              options={[
                { value: '', label: t.templateCustom },
                ...serviceTemplates.map((item) => ({ value: item.key, label: item.name })),
              ]}
            />
            <p className="text-xs leading-5 text-slate-500">
              {template ? setup[template.key] : t.templateHelp}
            </p>
          </div>
          {field('name', t.name)}
          {field('client_id', t.clientId)}
          {field('client_secret', t.clientSecret, 'password')}
          <div className="grid gap-1.5">
            <Label htmlFor="service-connection-auth-method">{t.authMethod}</Label>
            <Select
              id="service-connection-auth-method"
              value={authMethod}
              onValueChange={(next) =>
                setAuthMethod(next as UpstreamOAuthConnector['token_endpoint_auth_method'])
              }
              options={[
                { value: 'client_secret_basic', label: t.authMethodBasic },
                { value: 'client_secret_post', label: t.authMethodPost },
              ]}
            />
          </div>
          {field('authorization_endpoint', t.authorizationEndpoint, 'url')}
          {field('token_endpoint', t.tokenEndpoint, 'url')}
          {field('revocation_endpoint', t.revocationEndpoint, 'url', false)}
          <div className="md:col-span-2">
            {field('allowed_scopes', t.allowedScopes, 'text', false)}
          </div>
          <ExecutionRulesFields
            rules={rules}
            allowedScopes={splitScopes(form.allowed_scopes)}
            onChange={setRules}
            t={t}
          />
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
