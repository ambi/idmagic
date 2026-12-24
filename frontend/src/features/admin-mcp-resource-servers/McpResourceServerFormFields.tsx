import { FieldError } from '../../components/FieldError'
import { ImpactDisclaimer } from '../../components/PermissionImpact'
import { PermissionImpactFields } from '../../components/PermissionImpactFields'
import { Input } from '../../components/ui/input'
import { Label } from '../../components/ui/label'
import { Select } from '../../components/ui/select'
import type { McpResourceServer } from '../../types'
import { issuerURL } from './AdminMcpResourceServersShared'
import { AllowedOriginsField, RelayedUpstreamFields } from './GatewayUpstreamFields'
import {
  type Dictionary,
  type FormState,
  parseScopes,
  type ResourceServerValidation,
} from './mcpResourceServerForm'
import { OperationRulesFields } from './OperationRulesFields'

// McpResourceServerFormFields は登録と編集の画面で共有するフォームの本体である。
// 登録では接続方法を選ばせ、その方法で要る欄だけを示す (REQ-OAUTH2-140)。編集では resource を変えさせず、
// ツール以外の操作の規則と状態を加える。
export function McpResourceServerFormFields({
  form,
  validation,
  onChange,
  editing,
  t,
}: {
  form: FormState
  validation: ResourceServerValidation
  onChange: (next: FormState) => void
  editing: boolean
  t: Dictionary
}) {
  const relay = !editing && form.connection === 'relay'
  return (
    <>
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
      {editing ? null : (
        <div className="flex flex-col gap-1.5">
          <Label htmlFor="connection-method">{t.connectionMethod}</Label>
          <Select
            id="connection-method"
            value={form.connection}
            onValueChange={(next) =>
              onChange({ ...form, connection: next as FormState['connection'] })
            }
            options={[
              { value: 'direct', label: t.connectionDirect },
              { value: 'relay', label: t.connectionRelay },
            ]}
          />
          <p className="text-xs leading-5 text-slate-500">
            {relay ? t.connectionRelayHelp : t.connectionDirectHelp}
          </p>
        </div>
      )}
      {relay ? (
        <>
          <div className="flex flex-col gap-1.5 md:col-span-2">
            <Label htmlFor="public-path" required>
              {t.publicPath}
            </Label>
            <Input
              id="public-path"
              value={form.path}
              placeholder="wiki"
              required
              onChange={(event) => onChange({ ...form, path: event.target.value })}
              {...validation.fieldProps('path')}
            />
            <FieldError form={validation} name="path" />
            <p className="break-all text-xs leading-5 text-slate-500">
              {t.publicPathHelp} {`${issuerURL()}/mcp/${form.path}`}
            </p>
          </div>
          <RelayedUpstreamFields
            form={form}
            validation={validation}
            onChange={onChange}
            exchangeHelp={t.exchangeRelayHelp}
            t={t}
          />
        </>
      ) : (
        <div className="flex flex-col gap-1.5 md:col-span-2">
          <Label htmlFor="resource" required>
            {t.resourceLabel}
          </Label>
          <Input
            id="resource"
            type="url"
            value={form.resource}
            disabled={editing}
            placeholder={t.resourcePlaceholder}
            onChange={(event) => onChange({ ...form, resource: event.target.value })}
            required
            {...validation.fieldProps('resource')}
          />
          <FieldError form={validation} name="resource" />
          <p className="text-xs leading-5 text-slate-500">{t.resourceHelp}</p>
        </div>
      )}
      <ScopesField form={form} validation={validation} onChange={onChange} t={t} />
      {editing ? (
        <>
          <OperationRulesFields form={form} onChange={onChange} t={t} />
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="state">{t.stateLabel}</Label>
            <Select
              id="state"
              value={form.state}
              onValueChange={(next) =>
                onChange({ ...form, state: next as McpResourceServer['state'] })
              }
              className="w-40"
              options={[
                { value: 'active', label: t.statusActive },
                { value: 'disabled', label: t.statusDisabled },
              ]}
            />
          </div>
        </>
      ) : null}
      <details className="text-sm md:col-span-2">
        <summary className="cursor-pointer text-slate-600">{t.advancedSettings}</summary>
        <div className="mt-3 flex flex-col gap-4">
          <TokenFields form={form} validation={validation} onChange={onChange} t={t} />
          {relay ? <AllowedOriginsField form={form} onChange={onChange} t={t} /> : null}
        </div>
      </details>
    </>
  )
}

type FieldsProps = {
  form: FormState
  validation: ResourceServerValidation
  onChange: (next: FormState) => void
  t: Dictionary
}

function ScopesField({ form, validation, onChange, t }: FieldsProps) {
  const scopes = parseScopes(form.scopes)
  return (
    <div className="flex flex-col gap-1.5 md:col-span-2">
      <Label htmlFor="scopes">{t.scopesLabel}</Label>
      <Input
        id="scopes"
        value={form.scopes}
        placeholder={t.scopesPlaceholder}
        onChange={(event) => onChange({ ...form, scopes: event.target.value })}
        {...validation.fieldProps('scopes')}
      />
      <FieldError form={validation} name="scopes" />
      <p className="text-xs leading-5 text-slate-500">{t.scopesHelp}</p>
      {scopes.map((scope, index) => (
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
      {scopes.length > 0 ? <ImpactDisclaimer /> : null}
    </div>
  )
}

function TokenFields({ form, validation, onChange, t }: FieldsProps) {
  return (
    <>
      <div className="flex flex-col gap-1.5">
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
      <div className="flex flex-col gap-1.5">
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
    </>
  )
}
