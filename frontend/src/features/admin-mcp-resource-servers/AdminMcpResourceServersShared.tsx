import { tenantURL } from '../../api'
import { FieldError } from '../../components/FieldError'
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
import type { McpResourceServer } from '../../types'
import { adminMcpResourceServersDictionary } from './AdminMcpResourceServersPage.i18n'

export function listURL(): string {
  return tenantURL('/admin/mcp-resource-servers')
}

// detailURL は接続先の画面で、割当と実行の確認を行う (REQ-OAUTH2-119)。
export function detailURL(resourceServerID: string): string {
  return tenantURL(`/admin/mcp-resource-servers/${encodeURIComponent(resourceServerID)}`)
}

export function editURL(resourceServerID: string): string {
  return tenantURL(`/admin/mcp-resource-servers/${encodeURIComponent(resourceServerID)}/edit`)
}

export function newURL(): string {
  return tenantURL('/admin/mcp-resource-servers/new')
}

export function McpResourceServerStatus({ state }: { state: McpResourceServer['state'] }) {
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

// ScopesField は登録のスコープの欄である。割当とゲートウェイの規則はこのスコープから選ぶ (REQ-OAUTH2-064)。
export function ScopesField({
  value,
  onChange,
}: {
  value: string
  onChange: (next: string) => void
}) {
  const t = useDictionary(adminMcpResourceServersDictionary)
  return (
    <div className="flex flex-col gap-1.5">
      <Label htmlFor="scopes" optional>
        {t.scopesLabel}
      </Label>
      <Input
        id="scopes"
        value={value}
        placeholder="docs.read docs.write"
        onChange={(event) => onChange(event.target.value)}
      />
      <p className="text-xs leading-5 text-slate-500">{t.scopesHelp}</p>
    </div>
  )
}

export type ExchangeValues = {
  client_id: string
  downstream_resource: string
  downstream_scopes: string
}

export function exchangeValues(server?: McpResourceServer): ExchangeValues {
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
export function exchangeInput(data: ExchangeData, server?: McpResourceServer) {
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

// ExchangeFields は、承認と交換を使う構成でだけ要る欄を閉じた詳細設定に置く (REQ-OAUTH2-143)。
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
  return (
    <details className="text-sm">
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
