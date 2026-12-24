import { useEffect, useState } from 'react'
import { listUpstreamOAuthConnectors, tenantURL } from '../../api'
import { FieldError } from '../../components/FieldError'
import { Button } from '../../components/ui/button'
import { Input } from '../../components/ui/input'
import { Label } from '../../components/ui/label'
import { Select } from '../../components/ui/select'
import type { GatewayToolRule, ToolChanges, UpstreamOAuthConnector } from '../../types'
import { AccessRuleConstraints } from './AccessRuleConstraints'
import {
  type Dictionary,
  type FormState,
  type ResourceServerValidation,
  usesDownstream,
} from './mcpResourceServerForm'
import { RestOperationsEditor } from './RestOperationsEditor'

// RelayedUpstreamFields は IdMagic が転送する上流の入力で、接続先の登録とゲートウェイの画面が共有する (REQ-OAUTH2-140)。
export function RelayedUpstreamFields({
  form,
  validation,
  onChange,
  exchangeHelp,
  t,
}: {
  form: FormState
  validation: ResourceServerValidation
  onChange: (next: FormState) => void
  exchangeHelp: string
  t: Dictionary
}) {
  return (
    <>
      <div className="flex flex-col gap-1.5 md:col-span-2">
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
        <p className="text-xs leading-5 text-slate-500">
          {form.upstreamAuthentication === 'token_exchange' ? exchangeHelp : t.vaultHelp}
        </p>
      </div>
      {form.upstreamAuthentication === 'upstream_oauth' ? (
        <ConnectorField form={form} validation={validation} onChange={onChange} t={t} />
      ) : null}
      <div className="flex flex-col gap-1.5">
        <Label htmlFor="upstream-type">{t.upstreamType}</Label>
        <Select
          id="upstream-type"
          value={form.rest ? 'rest' : 'mcp'}
          options={[
            { value: 'mcp', label: t.upstreamTypeMcp },
            { value: 'rest', label: 'REST API' },
          ]}
          onValueChange={(value) =>
            onChange({ ...form, rest: value === 'rest' ? { openapi: '', tools: [] } : undefined })
          }
        />
      </div>
      {form.rest ? (
        <div className="flex flex-col gap-1.5 md:col-span-2">
          <RestOperationsEditor
            rest={form.rest}
            form={form}
            onChange={(rest, gatewayRules) => onChange({ ...form, rest, gatewayRules })}
          />
          <FieldError form={validation} name="rest" />
        </div>
      ) : null}
      <GatewayRulesFields form={form} onChange={onChange} t={t} />
    </>
  )
}

// ConnectorField は登録済みの外部サービスを名前で選ばせ、ID を手で写させない (REQ-OAUTH2-091)。
function ConnectorField({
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
  const [connectors, setConnectors] = useState<UpstreamOAuthConnector[]>()
  const [failed, setFailed] = useState(false)
  useEffect(() => {
    let active = true
    listUpstreamOAuthConnectors()
      .then((items) => {
        if (active) setConnectors(items)
      })
      .catch(() => {
        if (active) setFailed(true)
      })
    return () => {
      active = false
    }
  }, [])
  const listed = (connectors ?? []).map((item) => ({ value: item.id, label: item.name }))
  const unlisted = form.connectorId && !listed.some((item) => item.value === form.connectorId)
  return (
    <div className="flex flex-col gap-1.5">
      <Label htmlFor="connector-id" required>
        {t.connectorLabel}
      </Label>
      <Select
        id="connector-id"
        value={form.connectorId}
        onValueChange={(connectorId) => onChange({ ...form, connectorId })}
        options={[
          { value: '', label: t.connectorUnselected },
          ...listed,
          ...(unlisted ? [{ value: form.connectorId, label: form.connectorId }] : []),
        ]}
      />
      <FieldError form={validation} name="connectorId" />
      {failed ? <p className="text-xs text-red-700">{t.connectorLoadFailed}</p> : null}
      {connectors?.length === 0 ? (
        <p className="text-xs leading-5 text-slate-500">
          {t.connectorEmpty}{' '}
          <a className="underline" href={tenantURL('/admin/upstream-oauth/new')}>
            {t.connectorRegister}
          </a>
        </p>
      ) : null}
    </div>
  )
}

export function AllowedOriginsField({
  form,
  onChange,
  t,
}: {
  form: FormState
  onChange: (next: FormState) => void
  t: Dictionary
}) {
  return (
    <div className="flex flex-col gap-1.5">
      <Label htmlFor="allowed-origins">{t.allowedOrigins}</Label>
      <Input
        id="allowed-origins"
        value={form.allowedOrigins}
        onChange={(event) => onChange({ ...form, allowedOrigins: event.target.value })}
      />
      <p className="text-xs leading-5 text-slate-500">{t.allowedOriginsHelp}</p>
    </div>
  )
}

// GatewayRulesFields はマネージド型の Gateway の規則を、ツールごとに変更度、条件、承認、上限で編集する (REQ-OAUTH2-123)。
// ツールの集合と変更度の正本はこの規則であり、IdMagic はほかにツールを持たない。
function GatewayRulesFields({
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
