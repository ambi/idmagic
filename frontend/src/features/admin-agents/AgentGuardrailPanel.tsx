import { Select } from '@/components/ui/select'
import { useEffect, useMemo, useState } from 'react'
import {
  AuthenticationAPIError,
  deleteAgentGuardrailPolicy,
  getAgentGuardrailPolicy,
  putAgentGuardrailPolicy,
} from '../../api'
import { FieldError } from '../../components/FieldError'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { Card } from '../../components/ui/card'
import { Input } from '../../components/ui/input'
import { Label } from '../../components/ui/label'
import {
  formSchema,
  integerInRange,
  optionalDateTime,
  optionalList,
  useFormValidation,
} from '../../lib/form'
import { useDictionary } from '../../lib/i18n'
import type {
  AgentGuardrailAction,
  AgentGuardrailLimits,
  AgentGuardrailPolicy,
  AgentGuardrailPolicySet,
} from '../../types'
import { agentGuardrailDictionary } from './AgentGuardrailPanel.i18n'
import { AgentActionConfirmation } from './AgentActionConfirmation'

type FormState = {
  resources: string
  detailTypes: string
  maxIssuances: string
  windowSeconds: string
  ttl: string
  expiresAt: string
  depth: string
  requireApproval: boolean
  resourcesAction: AgentGuardrailAction
  detailTypesAction: AgentGuardrailAction
  rateAction: AgentGuardrailAction
  expiresAction: AgentGuardrailAction
}

function toForm(policy?: AgentGuardrailPolicy): FormState {
  return {
    resources: policy?.allowed_resources?.join('\n') ?? '',
    detailTypes: policy?.allowed_authorization_detail_types?.join('\n') ?? '',
    maxIssuances: policy?.issuance_rate?.max_issuances.toString() ?? '',
    windowSeconds: policy?.issuance_rate?.window_seconds.toString() ?? '',
    ttl: policy?.max_token_ttl_seconds?.toString() ?? '',
    expiresAt: policy?.expires_at ?? '',
    depth: policy?.max_delegation_depth?.toString() ?? '',
    requireApproval: policy?.require_approval ?? false,
    resourcesAction: policy?.on_violation?.allowed_resources ?? 'deny',
    detailTypesAction: policy?.on_violation?.allowed_authorization_detail_types ?? 'deny',
    rateAction: policy?.on_violation?.issuance_rate ?? 'deny',
    expiresAction: policy?.on_violation?.expires_at ?? 'deny',
  }
}

function lines(value: string): string[] | undefined {
  const items = value
    .split('\n')
    .map((item) => item.trim())
    .filter(Boolean)
  return items.length > 0 ? items : undefined
}

// 範囲と件数は TypeSpec の AgentGuardrailLimits と AgentGuardrailIssuanceRate に従う。
function guardrailSchema(rateGiven: boolean) {
  const split = (value: string) => lines(value) ?? []
  return formSchema({
    resources: optionalList(split, 100),
    detailTypes: optionalList(split, 100),
    maxIssuances: integerInRange(1, 1_000_000, { required: rateGiven }),
    windowSeconds: integerInRange(1, 86400, { required: rateGiven }),
    expiresAt: optionalDateTime(),
    ttl: integerInRange(1, 86400),
    depth: integerInRange(0, 16),
  })
}

function optionalNumber(value: string): number | undefined {
  return value.trim() === '' ? undefined : Number(value)
}

// 空の項目は省く。省いた項目は制限しないので、誤って空の許可（何も許さない）を送らない。
function toLimits(form: FormState): AgentGuardrailLimits {
  const maxIssuances = optionalNumber(form.maxIssuances)
  const windowSeconds = optionalNumber(form.windowSeconds)
  const resources = lines(form.resources)
  const detailTypes = lines(form.detailTypes)
  const rate = maxIssuances !== undefined && windowSeconds !== undefined
  const expiresAt = form.expiresAt.trim() || undefined
  return {
    allowed_resources: resources,
    allowed_authorization_detail_types: detailTypes,
    issuance_rate: rate
      ? { max_issuances: maxIssuances, window_seconds: windowSeconds }
      : undefined,
    max_token_ttl_seconds: optionalNumber(form.ttl),
    expires_at: expiresAt,
    max_delegation_depth: optionalNumber(form.depth),
    require_approval: form.requireApproval || undefined,
    on_violation: {
      allowed_resources: resources ? form.resourcesAction : undefined,
      allowed_authorization_detail_types: detailTypes ? form.detailTypesAction : undefined,
      issuance_rate: rate ? form.rateAction : undefined,
      expires_at: expiresAt ? form.expiresAction : undefined,
    },
  }
}

const ADVANCED_FIELDS = ['detailTypes', 'maxIssuances', 'windowSeconds', 'ttl', 'depth'] as const

function hasAdvancedLimits(policy?: AgentGuardrailPolicy): boolean {
  const saved = toForm(policy)
  return ADVANCED_FIELDS.some((name) => saved[name] !== '')
}

function PolicySummary({ policy }: { policy: AgentGuardrailPolicy }) {
  const t = useDictionary(agentGuardrailDictionary)
  const rows: [string, string | undefined][] = [
    [t.resourcesLabel, policy.allowed_resources?.join(', ')],
    [t.detailTypesLabel, policy.allowed_authorization_detail_types?.join(', ')],
    [t.maxIssuancesLabel, policy.issuance_rate?.max_issuances.toString()],
    [t.windowSecondsLabel, policy.issuance_rate?.window_seconds.toString()],
    [t.ttlLabel, policy.max_token_ttl_seconds?.toString()],
    [t.expiresAtLabel, policy.expires_at],
    [t.depthLabel, policy.max_delegation_depth?.toString()],
    [t.requireApprovalLabel, policy.require_approval ? '✓' : undefined],
    [t.version, policy.version.slice(0, 12)],
  ]
  return (
    <dl className="grid grid-cols-1 gap-x-4 gap-y-1 text-sm sm:grid-cols-2">
      {rows
        .filter(([, value]) => value !== undefined)
        .map(([label, value]) => (
          <div key={label}>
            <dt className="text-slate-500">{label}</dt>
            <dd className="break-all">{value}</dd>
          </div>
        ))}
    </dl>
  )
}

function ActionSelect({
  id,
  value,
  onChange,
}: {
  id: string
  value: AgentGuardrailAction
  onChange: (value: AgentGuardrailAction) => void
}) {
  const t = useDictionary(agentGuardrailDictionary)
  return (
    <div className="flex items-center gap-2 text-sm">
      <label htmlFor={id}>{t.actionLabel}</label>
      <Select
        id={id}
        value={value}
        onValueChange={(next) => onChange(next as AgentGuardrailAction)}
        options={[
          { value: 'deny', label: t.actionDeny },
          { value: 'require_approval', label: t.actionApproval },
        ]}
      />
    </div>
  )
}

function useAgentGuardrailPolicies(agentID: string) {
  const [policies, setPolicies] = useState<AgentGuardrailPolicySet>()
  const [loadFailed, setLoadFailed] = useState(false)

  useEffect(() => {
    let active = true
    getAgentGuardrailPolicy(agentID)
      .then((loaded) => {
        if (!active) return
        setPolicies(loaded)
      })
      .catch(() => {
        if (active) setLoadFailed(true)
      })
    return () => {
      active = false
    }
  }, [agentID])
  return { policies, loadFailed }
}

export function useAgentGuardrailDraft(agentID: string, csrfToken: string) {
  const t = useDictionary(agentGuardrailDictionary)
  const { policies, loadFailed } = useAgentGuardrailPolicies(agentID)
  const initial = toForm(policies?.agent)
  const [draft, setDraft] = useState<FormState>()
  const form = draft ?? initial
  const [error, setError] = useState('')
  const [remove, setRemove] = useState(false)
  const changed = !!policies && (remove || JSON.stringify(form) !== JSON.stringify(initial))

  const failure = (cause: unknown) => {
    if (cause instanceof AuthenticationAPIError && cause.code === 'agent_guardrail_conflict')
      return t.conflict
    if (cause instanceof AuthenticationAPIError && cause.code === 'invalid_agent_guardrail')
      return t.invalid
    return t.failed
  }

  // 発行の上限は回数と期間の組で一つの制限なので、片方だけを入れたら他方も求める。
  const rateGiven = form.maxIssuances.trim() !== '' || form.windowSeconds.trim() !== ''
  const schema = useMemo(() => guardrailSchema(rateGiven), [rateGiven])
  const checks = useFormValidation(schema, {
    resources: form.resources,
    detailTypes: form.detailTypes,
    maxIssuances: form.maxIssuances,
    windowSeconds: form.windowSeconds,
    expiresAt: form.expiresAt,
    ttl: form.ttl,
    depth: form.depth,
  })

  async function save() {
    if (!changed || !policies) return true
    setError('')
    try {
      if (remove) await deleteAgentGuardrailPolicy(csrfToken, agentID)
      else
        await putAgentGuardrailPolicy(
          csrfToken,
          agentID,
          toLimits(form),
          policies.agent?.version ?? '',
        )
      return true
    } catch (cause) {
      setError(failure(cause))
      return false
    }
  }

  const set = <K extends keyof FormState>(key: K, value: FormState[K]) =>
    setDraft((current) => ({ ...(current ?? initial), [key]: value }))
  return {
    changed,
    valid: remove || !!checks.data,
    policies,
    error: error || (loadFailed ? t.loadFailed : ''),
    checks,
    form,
    remove,
    setRemove,
    save,
    set,
  }
}

export function AgentGuardrailPanel({ agentID }: { agentID: string }) {
  const t = useDictionary(agentGuardrailDictionary)
  const { policies, loadFailed } = useAgentGuardrailPolicies(agentID)
  return (
    <Card className="w-full max-w-2xl space-y-4 p-6">
      <div>
        <h2 className="text-base font-semibold">{t.title}</h2>
        <p className="text-sm text-slate-600">{t.description}</p>
      </div>
      {loadFailed ? <Alert variant="destructive">{t.loadFailed}</Alert> : null}
      {policies ? (
        <>
          <TenantDefault policy={policies.tenant_default} />
          {policies.agent ? (
            <PolicySummary policy={policies.agent} />
          ) : (
            <p className="text-sm text-slate-600">{t.agentNone}</p>
          )}
        </>
      ) : !loadFailed ? (
        <p className="text-sm text-slate-500">{t.loading}</p>
      ) : null}
    </Card>
  )
}

function TenantDefault({ policy }: { policy?: AgentGuardrailPolicy }) {
  const t = useDictionary(agentGuardrailDictionary)
  return (
    <section className="space-y-2">
      <h3 className="text-sm font-medium">{t.tenantDefaultTitle}</h3>
      {policy ? (
        <PolicySummary policy={policy} />
      ) : (
        <p className="text-sm text-slate-600">{t.tenantDefaultNone}</p>
      )}
    </section>
  )
}

export function AgentGuardrailFields({
  draft,
  agentName,
  disabled,
}: {
  draft: ReturnType<typeof useAgentGuardrailDraft>
  agentName: string
  disabled: boolean
}) {
  const t = useDictionary(agentGuardrailDictionary)
  const { policies, error, form, checks, set, remove, setRemove } = draft
  const [confirmRemove, setConfirmRemove] = useState(false)
  // advancedOpen は管理者が開閉した結果であり、開閉する前は保存済みの制限の有無で決める。
  const [advancedOpen, setAdvancedOpen] = useState<boolean>()
  const advancedInvalid = ADVANCED_FIELDS.some((name) => checks.problem(name))
  const text = (
    key: 'maxIssuances' | 'windowSeconds' | 'ttl' | 'expiresAt' | 'depth',
    label: string,
  ) => (
    <div className="space-y-1">
      <Label htmlFor={`guardrail-${key}`}>{label}</Label>
      <Input
        id={`guardrail-${key}`}
        value={form[key]}
        onChange={(event) => set(key, event.target.value)}
        {...checks.fieldProps(key)}
      />
      <FieldError form={checks} name={key} />
    </div>
  )

  return (
    <section id="agent-guardrails" className="space-y-4 border-t border-slate-200 pt-5">
      <h3 className="text-xs font-bold uppercase tracking-normal text-slate-400">{t.title}</h3>
      <p className="text-sm text-slate-600">{t.description}</p>
      {error ? <Alert variant="destructive">{error}</Alert> : null}
      {!policies ? (
        error ? null : (
          <p className="text-sm text-slate-500">{t.loading}</p>
        )
      ) : (
        <>
          <TenantDefault policy={policies.tenant_default} />
          {remove ? (
            <div className="flex flex-wrap items-center gap-2">
              <p className="text-sm text-slate-700">{t.removeOnSave}</p>
              <Button
                type="button"
                variant="outline"
                disabled={disabled}
                onClick={() => setRemove(false)}
              >
                {t.undoRemove}
              </Button>
            </div>
          ) : (
            <fieldset disabled={disabled} className="space-y-4">
              <div className="space-y-1">
                <Label htmlFor="guardrail-resources">{t.resourcesLabel}</Label>
                <textarea
                  id="guardrail-resources"
                  className="w-full rounded border border-slate-300 p-2 text-sm"
                  value={form.resources}
                  onChange={(event) => set('resources', event.target.value)}
                  {...checks.fieldProps('resources')}
                />
                <FieldError form={checks} name="resources" />
                {form.resources.trim() ? (
                  <ActionSelect
                    id="guardrail-resources-action"
                    value={form.resourcesAction}
                    onChange={(v) => set('resourcesAction', v)}
                  />
                ) : null}
              </div>
              <label className="flex items-center gap-2 text-sm">
                <input
                  type="checkbox"
                  checked={form.requireApproval}
                  onChange={(event) => set('requireApproval', event.target.checked)}
                />
                {t.requireApprovalLabel}
              </label>
              {text('expiresAt', t.expiresAtLabel)}
              {form.expiresAt.trim() ? (
                <ActionSelect
                  id="guardrail-expires-action"
                  value={form.expiresAction}
                  onChange={(v) => set('expiresAction', v)}
                />
              ) : null}
              <details
                open={advancedInvalid || (advancedOpen ?? hasAdvancedLimits(policies.agent))}
                onToggle={(event) => setAdvancedOpen(event.currentTarget.open)}
              >
                <summary className="cursor-pointer text-sm font-medium text-slate-700">
                  {t.advanced}
                </summary>
                <div className="mt-4 space-y-4">
                  <div className="space-y-1">
                    <Label htmlFor="guardrail-detail-types">{t.detailTypesLabel}</Label>
                    <textarea
                      id="guardrail-detail-types"
                      className="w-full rounded border border-slate-300 p-2 text-sm"
                      value={form.detailTypes}
                      onChange={(event) => set('detailTypes', event.target.value)}
                      {...checks.fieldProps('detailTypes')}
                    />
                    <FieldError form={checks} name="detailTypes" />
                    {form.detailTypes.trim() ? (
                      <ActionSelect
                        id="guardrail-detail-types-action"
                        value={form.detailTypesAction}
                        onChange={(v) => set('detailTypesAction', v)}
                      />
                    ) : null}
                  </div>
                  <div className="grid items-start gap-3 sm:grid-cols-2">
                    {text('maxIssuances', t.maxIssuancesLabel)}
                    {text('windowSeconds', t.windowSecondsLabel)}
                  </div>
                  {form.maxIssuances.trim() || form.windowSeconds.trim() ? (
                    <ActionSelect
                      id="guardrail-rate-action"
                      value={form.rateAction}
                      onChange={(v) => set('rateAction', v)}
                    />
                  ) : null}
                  <div className="grid items-start gap-3 sm:grid-cols-2">
                    {text('ttl', t.ttlLabel)}
                    {text('depth', t.depthLabel)}
                  </div>
                </div>
              </details>
              <div className="flex justify-end gap-2">
                {policies.agent ? (
                  <Button
                    type="button"
                    variant="destructive"
                    disabled={disabled}
                    onClick={() => setConfirmRemove(true)}
                  >
                    {t.remove}
                  </Button>
                ) : null}
              </div>
            </fieldset>
          )}
        </>
      )}
      {confirmRemove ? (
        <AgentActionConfirmation
          title={t.remove}
          description={`${agentName}: ${t.confirmRemove}`}
          busy={disabled}
          onConfirm={() => {
            setRemove(true)
            setConfirmRemove(false)
          }}
          onCancel={() => setConfirmRemove(false)}
        />
      ) : null}
    </section>
  )
}
