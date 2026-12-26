import { useDictionary } from '../lib/i18n'
import type { RiskSetting, RiskSettings } from '../lib/signInRisk'
import type { SignInRiskLevelCondition, SignInRule } from '../types'
import {
  type SignInRiskRuleDictionary,
  signInRiskRuleDictionary,
} from './SignInRiskRuleFields.i18n'
import { Label } from './ui/label'
import { Select } from './ui/select'

function levelLabel(level: SignInRiskLevelCondition, t: SignInRiskRuleDictionary): string {
  return { low: t.levelLow, medium: t.levelMedium, high: t.levelHigh }[level]
}

function ruleActionLabel(rule: SignInRule, t: SignInRiskRuleDictionary): string {
  if (rule.block_access) return t.actionBlock
  if (rule.require_password_change) return t.actionPasswordChange
  return rule.required_authn.strength === 'mfa' ? t.actionMfa : t.actionOff
}

// summarizeRiskRule はリスクの規則を、条件にするリスクと処置を示す一覧の短い文にする。
export function summarizeRiskRule(rule: SignInRule, t: SignInRiskRuleDictionary): string {
  const { min_sign_in_risk: signIn, min_user_risk: user } = rule.condition
  const conditions = [
    signIn && t.summarySignInRisk.replace('{level}', levelLabel(signIn, t)),
    user && t.summaryUserRisk.replace('{level}', levelLabel(user, t)),
  ].filter(Boolean)
  return t.summary
    .replace('{conditions}', conditions.join(t.summaryAnd))
    .replace('{action}', ruleActionLabel(rule, t))
}

// SignInRiskRuleFields は、サインインのリスクと利用者のリスクに応じた処置と、対象の水準を選ぶ欄である。
// preserved は、この欄で表せないので保存のときにそのまま残す規則の数である。
export function SignInRiskRuleFields({
  idPrefix,
  value,
  preserved,
  onChange,
}: {
  idPrefix: string
  value: RiskSettings
  preserved: number
  onChange: (next: RiskSettings) => void
}) {
  const t = useDictionary(signInRiskRuleDictionary)
  return (
    <div className="grid gap-4">
      <RiskFields
        idPrefix={`${idPrefix}-risk`}
        actionLabel={t.actionLabel}
        minimumLabel={t.minimumLabel}
        help={t.help}
        value={value.signIn}
        actions={[
          { value: 'off', label: t.actionOff },
          { value: 'mfa', label: t.actionMfa },
          { value: 'block', label: t.actionBlock },
        ]}
        onChange={(signIn) => onChange({ ...value, signIn })}
      />
      <RiskFields
        idPrefix={`${idPrefix}-user-risk`}
        actionLabel={t.userActionLabel}
        minimumLabel={t.userMinimumLabel}
        help={t.userHelp}
        value={value.user}
        actions={[
          { value: 'off', label: t.actionOff },
          { value: 'password_change', label: t.actionPasswordChange },
          { value: 'block', label: t.actionBlock },
        ]}
        onChange={(user) => onChange({ ...value, user })}
      />
      {preserved > 0 ? (
        <p className="text-xs text-slate-500">
          {t.preservedNotice.replace('{count}', String(preserved))}
        </p>
      ) : null}
    </div>
  )
}

function RiskFields<Action extends string>({
  idPrefix,
  actionLabel,
  minimumLabel,
  help,
  value,
  actions,
  onChange,
}: {
  idPrefix: string
  actionLabel: string
  minimumLabel: string
  help: string
  value: RiskSetting<Action>
  actions: { value: Action; label: string }[]
  onChange: (next: RiskSetting<Action>) => void
}) {
  const t = useDictionary(signInRiskRuleDictionary)
  return (
    <div className="grid gap-3">
      <div className="grid gap-1.5">
        <Label htmlFor={`${idPrefix}-action`}>{actionLabel}</Label>
        <Select
          id={`${idPrefix}-action`}
          aria-label={actionLabel}
          value={value.action}
          onValueChange={(action) => onChange({ ...value, action: action as Action })}
          options={actions}
          className="w-full sm:w-72"
        />
      </div>
      {value.action !== 'off' ? (
        <div className="grid gap-1.5">
          <Label htmlFor={`${idPrefix}-minimum`}>{minimumLabel}</Label>
          <Select
            id={`${idPrefix}-minimum`}
            aria-label={minimumLabel}
            value={value.minimum}
            onValueChange={(minimum) =>
              onChange({ ...value, minimum: minimum as SignInRiskLevelCondition })
            }
            options={(['low', 'medium', 'high'] as const).map((level) => ({
              value: level,
              label: levelLabel(level, t),
            }))}
            className="w-full sm:w-72"
          />
        </div>
      ) : null}
      <p className="text-xs text-slate-500">{help}</p>
    </div>
  )
}
