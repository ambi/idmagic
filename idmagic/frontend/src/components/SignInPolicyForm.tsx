import type { RequiredAuthnStrength, SignInRule } from '../types'
import { type FormEvent, useMemo, useState } from 'react'
import { FieldError } from './FieldError'
import {
  signInPolicyFormDictionary,
  type SignInPolicyFormDictionary,
} from './SignInPolicyForm.i18n'
import { SignInRiskRuleFields, summarizeRiskRule } from './SignInRiskRuleFields'
import type { SignInRiskRuleDictionary } from './SignInRiskRuleFields.i18n'
import { Alert } from './ui/alert'
import { Button } from './ui/button'
import { Input } from './ui/input'
import { Label } from './ui/label'
import { Select, type SelectOption } from './ui/select'
import {
  cidrList,
  formSchema,
  optionalPositiveInteger,
  positiveInteger,
  requiredText,
  useFormValidation,
  when,
} from '../lib/form'
import { useDictionary } from '../lib/i18n'
import { isRiskRule, preservedRules, riskRulesFrom, riskSettingsOf } from '../lib/signInRisk'

function strengthOptions(t: SignInPolicyFormDictionary): SelectOption[] {
  return [
    { value: 'password', label: t.strengthPasswordLabel },
    { value: 'mfa', label: t.strengthMfaLabel },
  ]
}

// 内部ルール名。UI には表示しないが、保存契約上ルールには名前が要る。
const DEFAULT_RULE_NAME = 'tenant-default'

export function strengthLabel(
  strength: RequiredAuthnStrength | undefined,
  t: SignInPolicyFormDictionary,
): string {
  return strength === 'mfa' ? t.strengthMfaLabel : t.strengthPasswordLabel
}

// summarizeRules は実効ルール列を利用者向けの短い文へ要約する。内部ルール名は見せない。
export function summarizeRules(
  rules: SignInRule[],
  t: SignInPolicyFormDictionary,
  riskText: SignInRiskRuleDictionary,
): string {
  const enabled = rules.filter((rule) => rule.enabled)
  if (enabled.length === 0) {
    return t.noAdditionalRequirementsNotice
  }
  return enabled
    .map((rule) => {
      if (isRiskRule(rule)) {
        return summarizeRiskRule(rule, riskText)
      }
      const parts: string[] = [strengthLabel(rule.required_authn.strength, t)]
      if (rule.condition.reauth_max_age_seconds) {
        parts.push(
          t.reauthSuffix.replace('{seconds}', String(rule.condition.reauth_max_age_seconds)),
        )
      }
      const cidrs = rule.condition.network_allow_cidrs ?? []
      if (cidrs.length > 0) {
        parts.push(t.allowedNetworkPrefix.replace('{cidrs}', cidrs.join(', ')))
      }
      return parts.join(' / ')
    })
    .join('、')
}

export function DefaultPolicyFormPresentation({
  rule,
  otherRules = [],
  onCancel,
  onSubmit,
  saving,
  error,
  ruleName = DEFAULT_RULE_NAME,
  withEnrollment = true,
}: {
  rule?: SignInRule
  // rule 以外の規則。リスクの規則は編集欄に写し、編集欄で表せないものは保存のときに残す。
  otherRules?: SignInRule[]
  onCancel: () => void
  onSubmit: (rules: SignInRule[]) => Promise<void>
  saving: boolean
  error?: string
  ruleName?: string
  // 第二要素の登録の猶予はテナントのデフォルトだけが持つ。上書きでは入力欄も値も持たない。
  withEnrollment?: boolean
}) {
  const [risk, setRisk] = useState(() => riskSettingsOf(otherRules))
  const [strength, setStrength] = useState<RequiredAuthnStrength>(
    rule?.required_authn.strength ?? 'password',
  )
  const [reauthMaxAge, setReauthMaxAge] = useState(
    rule?.condition.reauth_max_age_seconds?.toString() ?? '',
  )
  const [networkCIDRs, setNetworkCIDRs] = useState(
    (rule?.condition.network_allow_cidrs ?? []).join('\n'),
  )
  const [enforcementStart, setEnforcementStart] = useState(
    rule?.mfa_enrollment?.enforcement_start_at?.slice(0, 16) ?? '',
  )
  const [gracePeriod, setGracePeriod] = useState(
    rule?.mfa_enrollment?.grace_period_seconds?.toString() ?? '900',
  )
  const [allowAdminBypass, setAllowAdminBypass] = useState(
    rule?.mfa_enrollment?.allow_admin_bypass ?? true,
  )
  const t = useDictionary(signInPolicyFormDictionary)
  const schema = useMemo(
    () =>
      formSchema({
        reauthMaxAge: optionalPositiveInteger(),
        networkCIDRs: cidrList(),
        enforcementStart: when(withEnrollment && strength === 'mfa', requiredText()),
        gracePeriod: when(withEnrollment && strength === 'mfa', positiveInteger()),
      }),
    [strength, withEnrollment],
  )
  const form = useFormValidation(schema, {
    reauthMaxAge,
    networkCIDRs,
    enforcementStart,
    gracePeriod,
  })

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!form.data) {
      form.revealAll()
      return
    }
    const { reauthMaxAge: reauthSeconds, networkCIDRs: cidrs } = form.data
    const { enforcementStart: start, gracePeriod: graceSeconds } = form.data

    // デフォルトは常に適用される baseline なので、認証強度が最低でも 1 ルールとして保存する。
    const rules: SignInRule[] = [
      {
        rule_id: rule?.rule_id ?? '',
        name: ruleName,
        enabled: true,
        required_authn: { strength },
        condition: {
          reauth_max_age_seconds: reauthSeconds,
          network_allow_cidrs: cidrs.length > 0 ? cidrs : undefined,
        },
        mfa_enrollment:
          start !== undefined && graceSeconds !== undefined
            ? {
                enforcement_start_at: new Date(start).toISOString(),
                grace_period_seconds: graceSeconds,
                allow_admin_bypass: allowAdminBypass,
              }
            : undefined,
      },
    ]
    rules.push(...riskRulesFrom(risk, otherRules))

    await onSubmit(rules)
  }

  return (
    <form onSubmit={handleSubmit} className="grid gap-4">
      {error ? <Alert variant="destructive">{error}</Alert> : null}
      <div className="grid gap-1.5">
        <Label>{t.requiredAuthnStrengthFieldLabel}</Label>
        <Select
          value={strength}
          onValueChange={(value) => setStrength(value as RequiredAuthnStrength)}
          options={strengthOptions(t)}
          className="w-full sm:w-72"
        />
        <p className="text-xs text-slate-500">{t.mfaStepUpHelp}</p>
      </div>
      {withEnrollment && strength === 'mfa' ? (
        <div className="grid gap-4 rounded-lg border border-amber-200 bg-amber-50/50 p-4">
          <div className="grid gap-1.5">
            <Label htmlFor="mfa-enforcement-start" required>
              {t.enforcementStartLabel}
            </Label>
            <Input
              id="mfa-enforcement-start"
              type="datetime-local"
              required
              value={enforcementStart}
              onChange={(event) => setEnforcementStart(event.target.value)}
              className="sm:w-72"
              {...form.fieldProps('enforcementStart')}
            />
            <FieldError form={form} name="enforcementStart" />
          </div>
          <div className="grid gap-1.5">
            <Label htmlFor="mfa-grace-period" required>
              {t.gracePeriodLabel}
            </Label>
            <Input
              id="mfa-grace-period"
              type="number"
              min="1"
              required
              value={gracePeriod}
              onChange={(event) => setGracePeriod(event.target.value)}
              className="sm:w-72"
              {...form.fieldProps('gracePeriod')}
            />
            <FieldError form={form} name="gracePeriod" />
            <p className="text-xs text-slate-500">{t.gracePeriodHelp}</p>
          </div>
          <label className="flex items-start gap-2 text-sm text-slate-700">
            <input
              type="checkbox"
              checked={allowAdminBypass}
              onChange={(event) => setAllowAdminBypass(event.target.checked)}
            />
            <span>{t.allowAdminBypassLabel}</span>
          </label>
        </div>
      ) : null}
      <div className="grid gap-1.5">
        <Label htmlFor="default-reauth">{t.reauthSecondsFieldLabel}</Label>
        <Input
          id="default-reauth"
          type="number"
          min="1"
          value={reauthMaxAge}
          onChange={(e) => setReauthMaxAge(e.target.value)}
          placeholder={t.reauthSecondsPlaceholder}
          className="sm:w-72"
          {...form.fieldProps('reauthMaxAge')}
        />
        <FieldError form={form} name="reauthMaxAge" />
        <p className="text-xs text-slate-500">{t.reauthSecondsHelp}</p>
      </div>
      <div className="grid gap-1.5">
        <Label htmlFor="default-cidrs">{t.allowedNetworksCidrFieldLabel}</Label>
        <textarea
          id="default-cidrs"
          value={networkCIDRs}
          onChange={(e) => setNetworkCIDRs(e.target.value)}
          rows={3}
          spellCheck={false}
          className="rounded-lg border border-slate-300 bg-white px-3 py-2 font-mono text-xs focus:border-blue-600 focus:outline-none focus:ring-3 focus:ring-blue-600/10"
          placeholder={'10.0.0.0/8\n192.168.1.0/24'}
          {...form.fieldProps('networkCIDRs')}
        />
        <FieldError form={form} name="networkCIDRs" />
        <p className="text-xs text-slate-500">{t.allowedNetworksHelp}</p>
      </div>
      <SignInRiskRuleFields
        idPrefix="default"
        value={risk}
        preserved={preservedRules(otherRules).length}
        onChange={setRisk}
      />
      <div className="flex items-center gap-2 border-t border-slate-200 pt-5">
        <Button type="submit" disabled={saving || !form.data}>
          {saving ? t.saving : t.save}
        </Button>
        <Button type="button" variant="ghost" disabled={saving} onClick={onCancel}>
          {t.cancel}
        </Button>
      </div>
    </form>
  )
}
