import { useState } from 'react'
import { discoverMcpServerScopes, tenantURL } from '../../api'
import { FieldError } from '../../components/FieldError'
import { Button } from '../../components/ui/button'
import { Input } from '../../components/ui/input'
import { Label } from '../../components/ui/label'
import {
  type FieldSchema,
  type FormSchema,
  type FormValidation,
  optionalList,
  optionalUrl,
  requiredList,
  rule,
  text,
} from '../../lib/form'
import { useDictionary } from '../../lib/i18n'
import { LENGTH } from '../../lib/lengthLimits'
import { parseScopes } from '../../lib/mcpAccess'
import type { McpResourceServerResponse, ScopeDescriptions } from '../../types'
import { adminMcpResourceServersDictionary } from './AdminMcpResourceServersPage.i18n'

export function listURL(): string {
  return tenantURL('/admin/mcp-resource-servers')
}

// detailURL は参照だけの詳細を、assignmentsURL は割当を変える画面を指す (REQ-OAUTH2-119)。
export function detailURL(resourceServerID: string): string {
  return tenantURL(`/admin/mcp-resource-servers/${encodeURIComponent(resourceServerID)}`)
}

export function assignmentsURL(resourceServerID: string): string {
  return `${detailURL(resourceServerID)}/assignments`
}

export function editURL(resourceServerID: string): string {
  return tenantURL(`/admin/mcp-resource-servers/${encodeURIComponent(resourceServerID)}/edit`)
}

export function newURL(): string {
  return tenantURL('/admin/mcp-resource-servers/new')
}

export function McpResourceServerStatus({ state }: { state: McpResourceServerResponse['state'] }) {
  const t = useDictionary(adminMcpResourceServersDictionary)
  return (
    <span
      className={
        state === 'active'
          ? 'rounded-full bg-emerald-50 px-2 py-0.5 text-[0.68rem] font-bold text-emerald-700'
          : 'rounded-full bg-slate-100 px-2 py-0.5 text-[0.68rem] font-bold text-slate-500'
      }
    >
      {state === 'active' ? t.statusActive : t.statusDisabled}
    </span>
  )
}

// ScopesField は登録のスコープの欄である。割当はこのスコープから選ぶ (REQ-OAUTH2-064)。管理者が選んだときだけ、
// MCP サーバーが公開するスコープを読んで、入力済みのスコープに加える (REQ-OAUTH2-144)。
export function ScopesField({
  csrfToken,
  resource,
  value,
  onChange,
}: {
  csrfToken: string
  // resource は読み取る MCP サーバーの URL である。URL の欄が妥当でない間は undefined にする。
  resource: string | undefined
  value: string
  onChange: (update: (current: string) => string) => void
}) {
  const t = useDictionary(adminMcpResourceServersDictionary)
  const [busy, setBusy] = useState(false)
  const [result, setResult] = useState<{ resource: string; message: string }>()

  async function discover(target: string) {
    setBusy(true)
    setResult(undefined)
    try {
      const scopes = await discoverMcpServerScopes(csrfToken, target)
      if (scopes.length > 0) {
        onChange((current) => [...new Set([...parseScopes(current), ...scopes])].join(' '))
      }
      setResult({
        resource: target,
        message: scopes.length > 0 ? t.scopesDiscovered : t.scopesNotDeclared,
      })
    } catch {
      setResult({ resource: target, message: t.scopesDiscoveryFailed })
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="flex flex-col gap-1.5">
      <Label htmlFor="scopes" optional>
        {t.scopesLabel}
      </Label>
      <div className="flex flex-wrap gap-2">
        <Input
          id="scopes"
          className="min-w-0 flex-1"
          value={value}
          placeholder="docs.read docs.write"
          onChange={(event) => {
            const next = event.target.value
            onChange(() => next)
          }}
        />
        <Button
          type="button"
          variant="outline"
          className="h-11"
          disabled={busy || !resource}
          onClick={() => {
            if (resource) void discover(resource)
          }}
        >
          {busy ? t.discoveringScopes : t.discoverScopes}
        </Button>
      </div>
      {result && result.resource === resource ? (
        <p role="status" className="text-xs leading-5 text-slate-700">
          {result.message}
        </p>
      ) : null}
      <p className="text-xs leading-5 text-slate-500">{t.scopesHelp}</p>
    </div>
  )
}

// ScopeDescriptionFields は、入力したスコープごとに、同意の画面に示す日本語と英語の説明を受け取る (REQ-OAUTH2-145)。
export function ScopeDescriptionFields({
  scopes,
  value,
  onChange,
}: {
  scopes: string[]
  value: ScopeDescriptions
  onChange: (next: ScopeDescriptions) => void
}) {
  const t = useDictionary(adminMcpResourceServersDictionary)
  if (scopes.length === 0) return null
  const languages = [
    { key: 'ja', label: t.scopeDescriptionJa },
    { key: 'en', label: t.scopeDescriptionEn },
  ] as const
  return (
    <fieldset className="grid gap-3">
      <legend className="text-sm font-medium">{t.scopeDescriptions}</legend>
      <p className="text-xs leading-5 text-slate-500">{t.scopeDescriptionsHelp}</p>
      {scopes.map((scope) => (
        <div key={scope} className="grid gap-2 sm:grid-cols-[12rem_1fr_1fr] sm:items-center">
          <code className="break-all text-sm">{scope}</code>
          {languages.map(({ key, label }) => (
            <Input
              key={key}
              aria-label={`${scope}: ${label}`}
              placeholder={label}
              maxLength={LENGTH.displayName}
              value={value[scope]?.[key] ?? ''}
              onChange={(event) =>
                onChange({ ...value, [scope]: { ...value[scope], [key]: event.target.value } })
              }
            />
          ))}
        </div>
      ))}
    </fieldset>
  )
}

// scopeDescriptionsInput は、登録するスコープの、空でない説明だけを返す。
export function scopeDescriptionsInput(
  scopes: string[],
  value: ScopeDescriptions,
): ScopeDescriptions {
  return Object.fromEntries(
    scopes.flatMap((scope) => {
      const ja = value[scope]?.ja?.trim()
      const en = value[scope]?.en?.trim()
      return ja || en ? [[scope, { ...(ja ? { ja } : {}), ...(en ? { en } : {}) }]] : []
    }),
  )
}

export type ExchangeValues = {
  client_id: string
  downstream_resource: string
  downstream_scopes: string
}

export function exchangeValues(server?: McpResourceServerResponse): ExchangeValues {
  return {
    client_id: server?.client_id ?? '',
    downstream_resource: server?.downstream?.resource ?? '',
    downstream_scopes: server?.downstream?.scopes.join(' ') ?? '',
  }
}

type ExchangeSchemas = {
  client_id: FieldSchema<string>
  downstream_resource: FieldSchema<string | undefined>
  downstream_scopes: FieldSchema<string[]>
}

// exchangeSchemas は承認と交換の欄の規則である。交換先は URL、スコープ、クライアントのすべてを要する (REQ-OAUTH2-143)。
export function exchangeSchemas(values: ExchangeValues): ExchangeSchemas {
  const exchanging =
    values.downstream_resource.trim() !== '' || parseScopes(values.downstream_scopes).length > 0
  return {
    client_id: rule(text(), (value) =>
      exchanging && value === '' ? { kind: 'required' } : undefined,
    ),
    downstream_resource: rule(optionalUrl({ https: true }, LENGTH.uri), (value) =>
      exchanging && value === undefined ? { kind: 'required' } : undefined,
    ),
    downstream_scopes: exchanging ? requiredList(parseScopes) : optionalList(parseScopes),
  }
}

type ExchangeData = {
  client_id: string
  downstream_resource?: string
  downstream_scopes: string[]
}

// exchangeInput は、保存済みの値から変えた項目だけを返す。空にした項目は解除の値で送る。
export function exchangeInput(data: ExchangeData, server?: McpResourceServerResponse) {
  const downstream = data.downstream_resource
    ? { resource: data.downstream_resource, scopes: data.downstream_scopes }
    : null
  const saved = server?.downstream ?? null
  return {
    ...(data.client_id === (server?.client_id ?? '') ? {} : { client_id: data.client_id }),
    ...(downstream?.resource === saved?.resource &&
    downstream?.scopes.join(' ') === saved?.scopes.join(' ')
      ? {}
      : { downstream }),
  }
}

const exchangeFields = [
  { name: 'client_id', label: 'exchangeClientLabel', help: 'exchangeClientHelp' },
  { name: 'downstream_resource', label: 'downstreamResourceLabel', help: undefined },
  { name: 'downstream_scopes', label: 'downstreamScopesLabel', help: 'downstreamHelp' },
] as const

// ExchangeFields は、MCP Gateway が承認か交換を行う構成でだけ要る欄を、閉じた節に置く (REQ-OAUTH2-143)。
// 保存済みの値か誤りがある間は開き、設定に気付けるようにする。
export function ExchangeFields({
  values,
  validation,
  onChange,
}: {
  values: ExchangeValues
  validation: FormValidation<FormSchema<ExchangeSchemas>>
  onChange: (next: Partial<ExchangeValues>) => void
}) {
  const t = useDictionary(adminMcpResourceServersDictionary)
  const [open, setOpen] = useState(() => exchangeFields.some(({ name }) => values[name] !== ''))
  const invalid = exchangeFields.some(({ name }) => validation.problem(name) !== undefined)
  return (
    <details
      className="text-sm"
      open={invalid || open}
      onToggle={(event) => setOpen(event.currentTarget.open)}
    >
      <summary className="cursor-pointer font-medium">{t.exchangeSettings}</summary>
      <div className="mt-3 grid gap-4">
        <p className="text-xs leading-5 text-slate-500">{t.exchangeHelp}</p>
        {exchangeFields.map(({ name, label, help }) => (
          <div key={name} className="flex flex-col gap-1.5">
            <Label htmlFor={name} optional>
              {t[label]}
            </Label>
            <Input
              id={name}
              value={values[name]}
              onChange={(event) => onChange({ [name]: event.target.value })}
              {...validation.fieldProps(name)}
            />
            <FieldError form={validation} name={name} />
            {help ? <p className="text-xs leading-5 text-slate-500">{t[help]}</p> : null}
          </div>
        ))}
      </div>
    </details>
  )
}
