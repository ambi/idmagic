import { Select } from '@/components/ui/select'
import { useEffect, useState } from 'react'
import { ImpactDisclaimer } from '../../components/PermissionImpact'
import { PermissionImpactFields } from '../../components/PermissionImpactFields'
import {
  AuthenticationAPIError,
  discoverMcpTools,
  listAdminApplications,
  tenantURL,
} from '../../api'
import { FieldError } from '../../components/FieldError'
import { Button } from '../../components/ui/button'
import { Label } from '../../components/ui/label'
import { Input } from '../../components/ui/input'
import {
  type FormValidation,
  formSchema,
  integerInRange,
  optionalList,
  requiredList,
  requiredText,
  requiredUrl,
  rule,
  text,
  when,
} from '../../lib/form'
import { LENGTH } from '../../lib/lengthLimits'
import type {
  AdminApplication,
  DiscoveredTool,
  GatewayToolRule,
  McpResourceServer,
  McpToolDiscoveryResult,
  ResourceAccessRule,
  ToolChanges,
} from '../../types'
import { MCP_TIER_SCOPES } from '../../lib/mcpAccess'
import { useDictionary } from '../../lib/i18n'
import { adminMcpResourceServersDictionary } from './AdminMcpResourceServersPage.i18n'
import { AccessRuleConstraints } from './AccessRuleConstraints'
import { accessRuleProblems, hasProblems } from './accessRuleProblems'

type Dictionary = (typeof adminMcpResourceServersDictionary)['en']

export type FormState = {
  scopeHints: NonNullable<McpResourceServer['scope_hints']>
  hostingMode: 'managed' | 'self_hosted'
  upstreamURL: string
  upstreamAuthentication: 'token_exchange' | 'upstream_oauth'
  connectorId: string
  allowedOrigins: string
  gatewayRules: Record<string, GatewayToolRule>
  gatewayRulesVersion?: string
  resource: string
  name: string
  accessTokenTTLSeconds: string
  dpopRequired: boolean
  scopes: string
  clientId: string
  accessRules: string
  state: McpResourceServer['state']
  // downstreamResource と downstreamScopes は、セルフホスト型が交換で得るトークンの宛先である (REQ-OAUTH2-117)。
  downstreamResource: string
  downstreamScopes: string
}

// NEW_EVALUATOR は、保存と同時に評価用のクライアントを作成することを表す選択肢の値である。
export const NEW_EVALUATOR = '__new__'

// TIER_SCOPES はトークンに載る段階のスコープで、登録のスコープには入れられない (REQ-OAUTH2-064)。
const TIER_SCOPES = MCP_TIER_SCOPES.use_all

export const emptyForm: FormState = {
  scopeHints: {},
  hostingMode: 'self_hosted',
  upstreamURL: '',
  upstreamAuthentication: 'token_exchange',
  connectorId: '',
  allowedOrigins: '',
  gatewayRules: {},
  resource: '',
  name: '',
  accessTokenTTLSeconds: '600',
  dpopRequired: true,
  scopes: '',
  clientId: NEW_EVALUATOR,
  accessRules: '',
  state: 'active',
  downstreamResource: '',
  downstreamScopes: '',
}

export function toForm(resourceServer: McpResourceServer): FormState {
  const rules = resourceServer.access_rules ?? []
  return {
    scopeHints: resourceServer.scope_hints ?? {},
    hostingMode: resourceServer.hosting ? 'managed' : 'self_hosted',
    upstreamURL: resourceServer.hosting?.upstream_url ?? '',
    upstreamAuthentication: resourceServer.hosting?.authentication ?? 'token_exchange',
    connectorId: resourceServer.hosting?.connector_id ?? '',
    allowedOrigins: resourceServer.hosting?.allowed_origins?.join(' ') ?? '',
    gatewayRules: resourceServer.hosting?.gateway_rules?.tools ?? {},
    gatewayRulesVersion: resourceServer.hosting?.gateway_rules?.version,
    resource: resourceServer.resource,
    name: resourceServer.name,
    accessTokenTTLSeconds: String(resourceServer.access_token_ttl_seconds ?? 600),
    dpopRequired: resourceServer.dpop_bound_access_tokens_required ?? true,
    scopes: resourceServer.scopes.join(' '),
    clientId: resourceServer.client_id ?? '',
    accessRules: rules.length > 0 ? JSON.stringify(rules, null, 2) : '',
    state: resourceServer.state,
    downstreamResource: resourceServer.downstream?.resource ?? '',
    downstreamScopes: resourceServer.downstream?.scopes.join(' ') ?? '',
  }
}

export function parseScopes(scopes: string): string[] {
  return scopes.split(/[\s,]+/).filter(Boolean)
}

// parseAccessRules は規則の入力を配列へ読む。項目の検証はサーバーが行い、ここでは保存を試みる
// 前に JSON の配列であることだけを確かめる。読めなければ null を返す。
export function parseAccessRules(text: string): ResourceAccessRule[] | null {
  if (text.trim() === '') return []
  try {
    const parsed: unknown = JSON.parse(text)
    return Array.isArray(parsed) ? (parsed as ResourceAccessRule[]) : null
  } catch {
    return null
  }
}

// 規則は oauth2/domain の mcpResourceServerSchema に従う。resource は RFC 8707 のリソース指示子
// （フラグメントのない絶対 URI）、名前は表示名の上限、スコープは 1 件以上である。
export function resourceServerSchema(
  t: Dictionary,
  managed = false,
  vault = false,
  downstream = false,
) {
  return formSchema({
    resource: when(!managed, requiredUrl({ noFragment: true })),
    // 宛先は入力したときだけ検証し、サーバーと同じ制約を送信前に示す (REQ-OAUTH2-117)。
    downstreamResource: when(downstream, requiredUrl({ https: true, noFragment: true })),
    downstreamScopes: when(
      downstream,
      rule(requiredList(parseScopes), (scopes) =>
        scopes.some((scope) => scope === 'offline_access' || scope.startsWith('account:'))
          ? { kind: 'message', text: t.downstreamScopesReserved }
          : undefined,
      ),
    ),
    upstreamURL: when(managed, requiredUrl({ https: true, noFragment: true })),
    connectorId: when(managed && vault, requiredText()),
    name: requiredText(LENGTH.displayName),
    accessTokenTTLSeconds: integerInRange(60, 600, { required: true }),
    // Gateway が執行する構成ではスコープを入れなくてよい。段階のスコープはトークンにだけ載る。
    scopes: rule(optionalList(parseScopes), (scopes) =>
      scopes.some((scope) => TIER_SCOPES.includes(scope))
        ? { kind: 'message', text: t.scopesTierReserved }
        : undefined,
    ),
    accessRules: rule(text(), (value) => {
      if (parseAccessRules(value) === null)
        return { kind: 'message', text: t.accessRulesInvalidError }
    }),
    gatewayRules: when(
      managed,
      rule(text(), (value) => {
        const rules = JSON.parse(value) as Record<string, GatewayToolRule>
        if (Object.values(rules).some((toolRule) => hasProblems(accessRuleProblems(toolRule)))) {
          return { kind: 'message', text: t.accessRulesRowsInvalid }
        }
      }),
    ),
  })
}

export type ResourceServerValidation = FormValidation<ReturnType<typeof resourceServerSchema>>

export function hostingInput(form: FormState): McpResourceServer['hosting'] {
  if (form.hostingMode !== 'managed') return undefined
  return {
    upstream_url: form.upstreamURL.trim(),
    authentication: form.upstreamAuthentication,
    ...(form.upstreamAuthentication === 'upstream_oauth'
      ? { connector_id: form.connectorId.trim() }
      : {}),
    allowed_origins: form.allowedOrigins.split(/\s+/).filter(Boolean),
    gateway_rules: { tools: form.gatewayRules },
  }
}

// GatewayRulesFields はマネージド型の Gateway の規則を、ツールごとに変更度、条件、承認、上限で編集する (REQ-OAUTH2-123)。
// ツールの集合と変更度の正本はこの規則であり、IdMagic はほかにツールを持たない。
export function GatewayRulesFields({
  form,
  onChange,
  t,
}: {
  form: FormState
  onChange: (next: FormState) => void
  t: Dictionary
}) {
  const [newName, setNewName] = useState('')
  const names = Object.keys(form.gatewayRules).sort()
  const trimmed = newName.trim()
  const duplicate = Object.hasOwn(form.gatewayRules, trimmed)

  const update = (name: string, change: Partial<GatewayToolRule>) =>
    onChange({
      ...form,
      gatewayRules: { ...form.gatewayRules, [name]: { ...form.gatewayRules[name], ...change } },
    })
  const remove = (name: string) => {
    const rules = { ...form.gatewayRules }
    delete rules[name]
    onChange({ ...form, gatewayRules: rules })
  }
  const add = () => {
    if (!trimmed || duplicate) return
    onChange({ ...form, gatewayRules: { ...form.gatewayRules, [trimmed]: {} } })
    setNewName('')
  }

  return (
    <fieldset className="flex flex-col gap-2 md:col-span-2">
      <legend className="text-sm font-medium">{t.gatewayRules}</legend>
      <p className="text-xs leading-5 text-slate-500">{t.gatewayRulesHelp}</p>
      {form.gatewayRulesVersion && (
        <p className="break-all text-xs text-slate-600">
          {t.gatewayRulesVersion} <code>{form.gatewayRulesVersion}</code>
        </p>
      )}
      {names.length === 0 ? <p className="text-sm text-slate-600">{t.gatewayRulesEmpty}</p> : null}
      {names.map((name, index) => (
        <div key={name} className="flex flex-col gap-2 rounded-md border p-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <p className="font-mono text-sm">{name}</p>
            <Button
              type="button"
              variant="outline"
              aria-label={`${t.ruleRemove} ${name}`}
              onClick={() => remove(name)}
            >
              {t.ruleRemove}
            </Button>
          </div>
          <ToolImpactField
            id={`tool-impact-${index}`}
            value={form.gatewayRules[name].impact}
            onChange={(impact) => update(name, { impact })}
            t={t}
          />
          <AccessRuleConstraints
            rule={form.gatewayRules[name]}
            index={index}
            showProblems
            onChange={(change) => update(name, change)}
            t={t}
          />
        </div>
      ))}
      <div className="flex flex-wrap items-end gap-2">
        <div className="flex flex-col gap-1">
          <Label htmlFor="gateway-tool-name">{t.toolName}</Label>
          <Input
            id="gateway-tool-name"
            value={newName}
            onChange={(event) => setNewName(event.target.value)}
            aria-invalid={duplicate || undefined}
            aria-describedby={duplicate ? 'gateway-tool-name-error' : undefined}
          />
        </div>
        <Button type="button" variant="outline" disabled={!trimmed || duplicate} onClick={add}>
          {t.ruleAdd}
        </Button>
      </div>
      {duplicate ? (
        <p id="gateway-tool-name-error" className="text-xs text-red-700">
          {t.toolNameDuplicate}
        </p>
      ) : null}
    </fieldset>
  )
}

// ToolImpactField はツールの変更度を選ぶ。空は変更度がなく、「すべて」の段階にだけ含まれることを示す (REQ-OAUTH2-123)。
function ToolImpactField({
  id,
  value,
  onChange,
  t,
}: {
  id: string
  value: ToolChanges | undefined
  onChange: (impact: ToolChanges | undefined) => void
  t: Dictionary
}) {
  return (
    <div className="flex flex-col gap-1">
      <Label htmlFor={id}>{t.toolImpact}</Label>
      <Select
        id={id}
        value={value ?? ''}
        className="max-w-md"
        onValueChange={(next) => onChange(next ? (next as ToolChanges) : undefined)}
        options={[
          { value: 'none', label: t.toolImpactNone },
          { value: 'reversible', label: t.toolImpactReversible },
          { value: 'irreversible', label: t.toolImpactIrreversible },
          { value: '', label: t.toolImpactUnset },
        ]}
      />
      {value ? null : <p className="text-xs text-slate-600">{t.toolImpactUnsetHelp}</p>}
    </div>
  )
}

// usesDownstream は、セルフホスト型の登録で宛先を入力しているかを返す。
export function usesDownstream(form: FormState): boolean {
  return (
    form.hostingMode === 'self_hosted' &&
    (form.downstreamResource.trim() !== '' || form.downstreamScopes.trim() !== '')
  )
}

// downstreamInput は管理 API へ送る宛先である。空の入力は null として送り、登録から宛先を除く。
export function downstreamInput(form: FormState): McpResourceServer['downstream'] | null {
  if (!usesDownstream(form)) return null
  return { resource: form.downstreamResource.trim(), scopes: parseScopes(form.downstreamScopes) }
}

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

// AccessRuleRows はツール以外の操作の規則を行で編集する。JSON を正とし、行にない項目は保つ。
// ツールの規則は Gateway が持ち、ここには置かない (REQ-OAUTH2-064)。
function AccessRuleRows({
  form,
  onChange,
  t,
}: {
  form: FormState
  onChange: (next: FormState) => void
  t: Dictionary
}) {
  const rules = parseAccessRules(form.accessRules)
  if (
    rules === null ||
    !rules.every(
      (rule) =>
        typeof rule === 'object' &&
        rule !== null &&
        (rule.resource_type === undefined || typeof rule.resource_type === 'string') &&
        (rule.relation === undefined || typeof rule.relation === 'string') &&
        (rule.scopes === undefined ||
          (Array.isArray(rule.scopes) && rule.scopes.every((scope) => typeof scope === 'string'))),
    )
  )
    return <p className="text-sm text-slate-600">{t.accessRulesUnreadable}</p>
  const scopes = parseScopes(form.scopes)
  const save = (next: ResourceAccessRule[]) =>
    onChange({ ...form, accessRules: next.length > 0 ? JSON.stringify(next, null, 2) : '' })
  const update = (index: number, change: Partial<ResourceAccessRule>) =>
    save(rules.map((rule, position) => (position === index ? { ...rule, ...change } : rule)))
  return (
    <div className="flex flex-col gap-2">
      {rules.map((rule, index) => (
        // 行は内容で識別できず、並べ替えもない。
        // biome-ignore lint/suspicious/noArrayIndexKey: 位置だけが行を識別する。
        <div key={index} className="flex flex-wrap items-end gap-3 rounded-md border p-3">
          <div className="flex flex-col gap-1">
            <Label htmlFor={`rule-type-${index}`}>{t.ruleResourceType}</Label>
            <Input
              id={`rule-type-${index}`}
              value={rule.resource_type}
              placeholder="document"
              onChange={(event) => update(index, { resource_type: event.target.value })}
            />
          </div>
          <div className="flex flex-col gap-1">
            <Label htmlFor={`rule-relation-${index}`}>{t.ruleRelation}</Label>
            <Input
              id={`rule-relation-${index}`}
              value={rule.relation}
              placeholder="viewer"
              onChange={(event) => update(index, { relation: event.target.value })}
            />
          </div>
          {/* スコープが一つなら選ぶものがないので、行ごとの選択を出さない。 */}
          <fieldset className="flex flex-col gap-1" hidden={scopes.length === 1}>
            <legend className="text-sm font-medium">{t.ruleScopes}</legend>
            {scopes.length === 0 ? (
              <span className="text-xs text-slate-500">{t.ruleScopesEmpty}</span>
            ) : null}
            {scopes.map((name) => (
              <label key={name} className="flex items-center gap-2 text-sm">
                <input
                  type="checkbox"
                  checked={rule.scopes?.includes(name) ?? false}
                  onChange={(event) =>
                    update(index, {
                      scopes: event.target.checked
                        ? [...(rule.scopes ?? []), name]
                        : (rule.scopes ?? []).filter((item) => item !== name),
                    })
                  }
                />
                <code className="text-xs">{name}</code>
              </label>
            ))}
          </fieldset>
          <Button
            type="button"
            variant="outline"
            onClick={() => save(rules.filter((_, position) => position !== index))}
          >
            {t.ruleRemove}
          </Button>
        </div>
      ))}
      <div>
        <Button
          type="button"
          variant="outline"
          onClick={() => save([...rules, { resource_type: '', relation: '', scopes }])}
        >
          {t.relationRuleAdd}
        </Button>
      </div>
    </div>
  )
}

// DownstreamFields は、セルフホスト型のゲートウェイが交換で得るトークンの宛先の入力である (REQ-OAUTH2-117)。
// 交換を使わない構成では空のままでよいので、詳細設定に置く。
export function DownstreamFields({
  form,
  validation,
  onChange,
  t,
}: {
  form: FormState
  validation: ResourceServerValidation
  onChange: (next: FormState) => void
  t: Dictionary
}) {
  return (
    <details className="text-sm md:col-span-2" open={usesDownstream(form)}>
      <summary className="cursor-pointer text-slate-600">{t.downstreamAdvanced}</summary>
      <div className="mt-2 flex flex-col gap-3">
        <p className="text-xs leading-5 text-slate-500">{t.downstreamHelp}</p>
        <div className="flex flex-col gap-1.5">
          <Label htmlFor="downstream-resource">{t.downstreamResource}</Label>
          <Input
            id="downstream-resource"
            type="url"
            value={form.downstreamResource}
            placeholder="https://storage.example.com/mcp"
            onChange={(event) => onChange({ ...form, downstreamResource: event.target.value })}
            {...validation.fieldProps('downstreamResource')}
          />
          <FieldError form={validation} name="downstreamResource" />
        </div>
        <div className="flex flex-col gap-1.5">
          <Label htmlFor="downstream-scopes">{t.downstreamScopes}</Label>
          <Input
            id="downstream-scopes"
            value={form.downstreamScopes}
            placeholder="files.read files.write"
            onChange={(event) => onChange({ ...form, downstreamScopes: event.target.value })}
            {...validation.fieldProps('downstreamScopes')}
          />
          <FieldError form={validation} name="downstreamScopes" />
          <p className="text-xs leading-5 text-slate-500">{t.downstreamScopesHelp}</p>
        </div>
      </div>
    </details>
  )
}

// McpResourceServerFormFields は作成/編集ページで共有するフォーム本体。
// resource (URI) は編集時のみ変更不可にする (locked)。
export function GatewayUpstreamFields({
  form,
  validation,
  onChange,
  locked,
  t,
}: {
  form: FormState
  validation: ResourceServerValidation
  onChange: (next: FormState) => void
  locked: boolean
  t: Dictionary
}) {
  return (
    <>
      <div className="flex flex-col gap-1.5 md:col-span-2">
        <Label htmlFor="hosting-mode">{t.hostingMode}</Label>
        <Select
          id="hosting-mode"
          value={form.hostingMode}
          disabled={locked}
          onValueChange={(next) =>
            onChange({ ...form, hostingMode: next as FormState['hostingMode'] })
          }
          options={[
            { value: 'self_hosted', label: t.selfHosted },
            { value: 'managed', label: t.managed },
          ]}
        />
        <p className="text-xs text-slate-500">
          {form.hostingMode === 'managed' ? t.managedHelp : t.selfHostedHelp}
        </p>
      </div>
      {form.hostingMode === 'managed' ? (
        <>
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="upstream-url" required>
              {t.upstreamURL}
            </Label>
            <Input
              id="upstream-url"
              type="url"
              value={form.upstreamURL}
              required
              onChange={(event) => onChange({ ...form, upstreamURL: event.target.value })}
              {...validation.fieldProps('upstreamURL')}
            />
            <FieldError form={validation} name="upstreamURL" />
          </div>
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="upstream-authentication">{t.upstreamAuthentication}</Label>
            <Select
              id="upstream-authentication"
              value={form.upstreamAuthentication}
              onValueChange={(next) =>
                onChange({
                  ...form,
                  upstreamAuthentication: next as FormState['upstreamAuthentication'],
                })
              }
              options={[
                { value: 'token_exchange', label: t.exchangeAuthentication },
                { value: 'upstream_oauth', label: t.vaultAuthentication },
              ]}
            />
            <p className="text-xs text-slate-500">
              {form.upstreamAuthentication === 'token_exchange' ? t.exchangeHelp : t.vaultHelp}
            </p>
          </div>
          {form.upstreamAuthentication === 'upstream_oauth' ? (
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="connector-id" required>
                {t.connectorID}
              </Label>
              <Input
                id="connector-id"
                value={form.connectorId}
                required
                onChange={(event) => onChange({ ...form, connectorId: event.target.value })}
                {...validation.fieldProps('connectorId')}
              />
              <FieldError form={validation} name="connectorId" />
            </div>
          ) : null}
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="allowed-origins">{t.allowedOrigins}</Label>
            <Input
              id="allowed-origins"
              value={form.allowedOrigins}
              onChange={(event) => onChange({ ...form, allowedOrigins: event.target.value })}
            />
            <p className="text-xs text-slate-500">{t.allowedOriginsHelp}</p>
          </div>
        </>
      ) : null}
      {form.hostingMode === 'self_hosted' ? (
        <DownstreamFields form={form} onChange={onChange} validation={validation} t={t} />
      ) : (
        <GatewayRulesFields form={form} onChange={onChange} t={t} />
      )}
    </>
  )
}

export function McpResourceServerFormFields({
  form,
  validation,
  onChange,
  locked,
  t,
}: {
  form: FormState
  validation: ResourceServerValidation
  onChange: (next: FormState) => void
  locked: boolean
  t: Dictionary
}) {
  return (
    <>
      <div className="flex flex-col gap-1.5">
        <Label htmlFor="resource" required>
          {t.resourceLabel}
        </Label>
        <Input
          id="resource"
          type="url"
          value={form.resource}
          disabled={locked}
          placeholder={t.resourcePlaceholder}
          onChange={(event) => onChange({ ...form, resource: event.target.value })}
          required
          {...validation.fieldProps('resource')}
        />
        <FieldError form={validation} name="resource" />
        <p className="text-xs leading-5 text-slate-500">{t.resourceHelp}</p>
      </div>
      <div className="flex flex-col gap-1.5">
        <Label htmlFor="name" required>
          {t.nameLabel}
        </Label>
        <Input
          id="name"
          value={form.name}
          onChange={(event) => onChange({ ...form, name: event.target.value })}
          required
          {...validation.fieldProps('name')}
        />
        <FieldError form={validation} name="name" />
      </div>
      <div className="flex flex-col gap-1.5 md:col-span-2">
        <Label htmlFor="access-token-ttl" required>
          {t.accessTokenTTLLabel}
        </Label>
        <Input
          id="access-token-ttl"
          inputMode="numeric"
          value={form.accessTokenTTLSeconds}
          onChange={(event) => onChange({ ...form, accessTokenTTLSeconds: event.target.value })}
          {...validation.fieldProps('accessTokenTTLSeconds')}
          required
        />
        <FieldError form={validation} name="accessTokenTTLSeconds" />
        <p className="text-xs leading-5 text-slate-500">{t.accessTokenTTLHelp}</p>
      </div>
      <div className="flex flex-col gap-1.5 md:col-span-2">
        <Label htmlFor="dpop-required">{t.dpopRequiredLabel}</Label>
        <Select
          id="dpop-required"
          value={String(form.dpopRequired)}
          onValueChange={(next) => onChange({ ...form, dpopRequired: next === 'true' })}
          options={[
            { value: 'true', label: t.dpopRequired },
            { value: 'false', label: t.dpopNotRequired },
          ]}
        />
        <p className="text-xs leading-5 text-slate-500">{t.dpopRequiredHelp}</p>
      </div>
      <details className="text-sm md:col-span-2" open={form.scopes.trim() !== ''}>
        <summary className="cursor-pointer text-slate-600">{t.scopesAdvanced}</summary>
        <div className="mt-2 flex flex-col gap-1.5">
          <Label htmlFor="scopes">{t.scopesLabel}</Label>
          <Input
            id="scopes"
            value={form.scopes}
            placeholder={t.scopesPlaceholder}
            onChange={(event) => onChange({ ...form, scopes: event.target.value })}
            {...validation.fieldProps('scopes')}
          />
          <FieldError form={validation} name="scopes" />
          {parseScopes(form.scopes).map((scope, index) => (
            <PermissionImpactFields
              key={scope}
              id={`scope-impact-${index}`}
              label={scope}
              value={form.scopeHints[scope]}
              onChange={(impact) => {
                const hints = { ...form.scopeHints }
                if (impact) hints[scope] = impact
                else delete hints[scope]
                onChange({ ...form, scopeHints: hints })
              }}
            />
          ))}
          <ImpactDisclaimer />
          <p className="text-xs leading-5 text-slate-500">{t.scopesHelp}</p>
        </div>
      </details>
      <details
        className="flex flex-col gap-2 text-sm md:col-span-2"
        open={form.accessRules.trim() !== ''}
      >
        <summary className="cursor-pointer text-slate-600">{t.operationsHeading}</summary>
        <p className="mt-2 text-xs leading-5 text-slate-500">{t.accessRulesHelp}</p>
        <AccessRuleRows form={form} onChange={onChange} t={t} />
        <details className="text-sm">
          <summary className="cursor-pointer text-slate-600">{t.accessRulesAdvanced}</summary>
          <div className="mt-2 flex flex-col gap-1.5">
            <Label htmlFor="access-rules">{t.accessRulesLabel}</Label>
            <textarea
              id="access-rules"
              value={form.accessRules}
              rows={6}
              placeholder={t.accessRulesPlaceholder}
              onChange={(event) => onChange({ ...form, accessRules: event.target.value })}
              className="rounded-md border border-slate-300 bg-white p-2 font-mono text-sm text-slate-900 focus:border-blue-500 focus:outline-none"
              {...validation.fieldProps('accessRules')}
            />
            <FieldError form={validation} name="accessRules" />
          </div>
        </details>
      </details>
      <div className="flex flex-col gap-1.5">
        <Label htmlFor="state">{t.stateLabel}</Label>
        <Select
          id="state"
          value={form.state}
          onValueChange={(next) => onChange({ ...form, state: next as McpResourceServer['state'] })}
          className="w-40"
          options={[
            { value: 'active', label: t.statusActive },
            { value: 'disabled', label: t.statusDisabled },
          ]}
        />
      </div>
    </>
  )
}

// EvaluatorClientField は評価用のクライアントを、新規作成、既存のサービスの名前、なしから選ばせる。
// client_id を手で写させない (REQ-OAUTH2-088)。
export function EvaluatorClientField({
  form,
  onChange,
  allowCreate,
  t,
}: {
  form: FormState
  onChange: (next: FormState) => void
  allowCreate: boolean
  t: Dictionary
}) {
  const [services, setServices] = useState<AdminApplication[]>([])
  useEffect(() => {
    let active = true
    listAdminApplications()
      .then((applications) => {
        if (active) setServices(applications.filter((app) => app.kind === 'service'))
      })
      // 一覧を読めなくても、新規作成と現在の値は選べる。
      .catch(() => undefined)
    return () => {
      active = false
    }
  }, [])
  const listed = services.flatMap((app) => {
    const clientID = app.protocol?.client_id
    return clientID ? [{ value: clientID, label: app.name }] : []
  })
  const unlisted =
    form.clientId !== '' &&
    form.clientId !== NEW_EVALUATOR &&
    !listed.some((option) => option.value === form.clientId)
  return (
    <div className="flex flex-col gap-1.5 md:col-span-2">
      <Label htmlFor="evaluator-client">{t.evaluatorLabel}</Label>
      <Select
        id="evaluator-client"
        value={form.clientId}
        onValueChange={(next) => onChange({ ...form, clientId: next })}
        className="max-w-md"
        options={[
          ...(allowCreate ? [{ value: NEW_EVALUATOR, label: t.evaluatorNew }] : []),
          ...listed,
          ...(unlisted
            ? [
                {
                  value: form.clientId,
                  label: t.evaluatorUnlisted.replace('{clientId}', form.clientId),
                },
              ]
            : []),
          { value: '', label: t.evaluatorNone },
        ]}
      />
      <p className="text-xs leading-5 text-slate-500">{t.evaluatorHelp}</p>
    </div>
  )
}

// ToolDiscoveryPanel は公開された MCP サーバーから PRM と一覧を取得する操作と結果を示す (REQ-OAUTH2-095)。
// メタデータのスコープも取得したツールも、選ぶまで登録や規則へ加えない。マネージド型では、ツールを注釈から
// 提案した変更度とともに編集中の規則へ加えられる (REQ-OAUTH2-123)。保存するまで何も変えない。
export function ToolDiscoveryPanel({
  csrfToken,
  gatewayID,
  path,
  form,
  onChange,
  t,
}: {
  csrfToken: string
  gatewayID: string
  path: string
  form: FormState
  onChange: (next: FormState) => void
  t: Dictionary
}) {
  const [result, setResult] = useState<McpToolDiscoveryResult | null>(null)
  const [running, setRunning] = useState(false)
  const [error, setError] = useState('')

  async function discover() {
    setRunning(true)
    setError('')
    try {
      const discovered = await discoverMcpTools(csrfToken, gatewayID, path)
      setResult(discovered)
    } catch (cause) {
      const limited = cause instanceof AuthenticationAPIError && cause.code === 'rate_limited'
      setError(limited ? t.discoverRateLimited : t.discoverFailed)
    } finally {
      setRunning(false)
    }
  }

  const metadataMessage = result
    ? {
        found: t.discoverMetadataFound,
        not_found: t.discoverMetadataNotFound,
        invalid: t.discoverMetadataInvalid,
        resource_mismatch: t.discoverMetadataResourceMismatch,
        unreachable: t.discoverMetadataUnreachable,
      }[result.metadata.status]
    : ''
  const toolsMessage = result
    ? {
        fetched: t.discoverToolsFetched.replace('{count}', String(result.tools.items?.length ?? 0)),
        skipped: t.discoverToolsSkipped,
        unauthorized: t.discoverToolsUnauthorized,
        forbidden: t.discoverToolsForbidden,
        unreachable: t.discoverToolsUnreachable,
        invalid_response: t.discoverToolsInvalid,
      }[result.tools.status]
    : ''
  const registered = new Set(parseScopes(form.scopes))
  // 段階のスコープは割当から載るので、登録の候補にしない (REQ-OAUTH2-064)。
  const candidates = (result?.metadata.scopes_supported ?? []).filter(
    (scope) => !registered.has(scope) && !TIER_SCOPES.includes(scope),
  )
  return (
    <section className="flex flex-col gap-2 md:col-span-2" aria-labelledby="tool-discovery-heading">
      <p id="tool-discovery-heading" className="text-sm font-medium">
        {t.discoverHeading}
      </p>
      <p className="text-xs leading-5 text-slate-500">{t.discoverHelp}</p>
      <div>
        <Button type="button" variant="outline" disabled={running} onClick={discover}>
          {running ? t.discoverRunning : t.discoverFetch}
        </Button>
      </div>
      {error ? <p className="text-sm text-red-700">{error}</p> : null}
      {result ? (
        <div className="flex flex-col gap-2 rounded-md border p-2 text-sm">
          <p>{metadataMessage}</p>
          {result.metadata.authorization_servers ? (
            <p className="text-xs text-slate-600">
              {t.discoverAuthorizationServers.replace(
                '{servers}',
                result.metadata.authorization_servers.join(', '),
              )}
            </p>
          ) : null}
          {result.metadata.status === 'found' && !result.metadata.issuer_trusted ? (
            <p className="text-amber-800">{t.discoverIssuerNotTrusted}</p>
          ) : null}
          {candidates.length > 0 ? (
            <div className="flex flex-col gap-1">
              <p className="text-xs text-slate-600">{t.discoverScopeSource}</p>
              <ul className="flex flex-wrap gap-2">
                {candidates.map((scope) => (
                  <li key={scope} className="flex items-center gap-2 rounded-md border p-1">
                    <code className="text-xs">{scope}</code>
                    <Button
                      type="button"
                      variant="outline"
                      aria-label={`${t.discoverAddScope} ${scope}`}
                      onClick={() =>
                        onChange({ ...form, scopes: [...registered, scope].join(' ') })
                      }
                    >
                      {t.discoverAddScope}
                    </Button>
                  </li>
                ))}
              </ul>
            </div>
          ) : null}
          <p className={result.tools.status === 'fetched' ? '' : 'text-amber-800'}>
            {toolsMessage}
            {result.tools.status === 'fetched' && !result.tools.complete
              ? ` ${t.discoverToolsIncomplete}`
              : ''}
          </p>
          {result.tools.items?.length ? (
            <DiscoveredToolList items={result.tools.items} form={form} onChange={onChange} t={t} />
          ) : null}
          {result.tools.status === 'fetched' ? null : (
            <p className="text-xs text-slate-600">
              {t.discoverClientIDHint} <code>{result.client_id}</code>
            </p>
          )}
        </div>
      ) : null}
    </section>
  )
}

// DiscoveredToolList は取得したツールと、注釈から提案した変更度を示す。注釈は MCP サーバーの自己申告なので、
// 提案は規則の初期値にだけ使い、保存する前に管理者が確かめる (REQ-OAUTH2-095、REQ-OAUTH2-123)。
function DiscoveredToolList({
  items,
  form,
  onChange,
  t,
}: {
  items: DiscoveredTool[]
  form: FormState
  onChange: (next: FormState) => void
  t: Dictionary
}) {
  const managed = form.hostingMode === 'managed'
  const impactLabel: Record<ToolChanges, string> = {
    none: t.toolImpactNone,
    reversible: t.toolImpactReversible,
    irreversible: t.toolImpactIrreversible,
  }
  return (
    <div className="flex flex-col gap-1">
      <p className="text-xs text-slate-600">
        {managed ? t.discoverToolsManagedHelp : t.discoverToolsSelfHostedHelp}
      </p>
      <ul className="flex flex-col gap-2">
        {items.map((tool) => (
          <li
            key={tool.name}
            className="flex flex-wrap items-center justify-between gap-2 rounded-md border p-2"
          >
            <span className="flex flex-col">
              <span className="text-sm font-medium">{tool.title || tool.name}</span>
              <code className="text-xs text-slate-600">{tool.name}</code>
              <span className="text-xs text-slate-600">
                {t.discoverSuggestedImpact.replace('{impact}', impactLabel[tool.suggested_impact])}
              </span>
            </span>
            {managed ? (
              Object.hasOwn(form.gatewayRules, tool.name) ? (
                <span className="text-xs text-slate-600">{t.discoverToolInRules}</span>
              ) : (
                <Button
                  type="button"
                  variant="outline"
                  aria-label={`${t.discoverAddTool} ${tool.name}`}
                  onClick={() =>
                    onChange({
                      ...form,
                      gatewayRules: {
                        ...form.gatewayRules,
                        [tool.name]: { impact: tool.suggested_impact },
                      },
                    })
                  }
                >
                  {t.discoverAddTool}
                </Button>
              )
            ) : null}
          </li>
        ))}
      </ul>
    </div>
  )
}
