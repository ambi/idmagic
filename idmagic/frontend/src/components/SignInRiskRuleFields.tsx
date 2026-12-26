import { useDictionary } from '../lib/i18n'
import type { SignInRiskAction, SignInRiskSetting } from '../lib/signInRisk'
import type { SignInRiskLevelCondition, SignInRule } from '../types'
import {
  type SignInRiskRuleDictionary,
  signInRiskRuleDictionary,
} from './SignInRiskRuleFields.i18n'
import { Label } from './ui/label'
import { Select } from './ui/select'

function levelLabel(level: SignInRiskLevelCondition, t: SignInRiskRuleDictionary): string {
  switch (level) {
    case 'low':
      return t.levelLow
    case 'high':
      return t.levelHigh
    default:
      return t.levelMedium
  }
}

// summarizeRiskRule はリスクの規則を一覧の短い文にする。
export function summarizeRiskRule(rule: SignInRule, t: SignInRiskRuleDictionary): string {
  const level = levelLabel(rule.condition.min_sign_in_risk ?? 'medium', t)
  return (rule.block_access ? t.summaryBlock : t.summaryMfa).replace('{level}', level)
}

// SignInRiskRuleFields は、サインインのリスクに応じた処置と対象の水準を選ぶ欄である。
export function SignInRiskRuleFields({
  idPrefix,
  value,
  onChange,
}: {
  idPrefix: string
  value: SignInRiskSetting
  onChange: (next: SignInRiskSetting) => void
}) {
  const t = useDictionary(signInRiskRuleDictionary)
  return (
    <div className="grid gap-3">
      <div className="grid gap-1.5">
        <Label htmlFor={`${idPrefix}-risk-action`}>{t.actionLabel}</Label>
        <Select
          id={`${idPrefix}-risk-action`}
          aria-label={t.actionLabel}
          value={value.action}
          onValueChange={(action) => onChange({ ...value, action: action as SignInRiskAction })}
          options={[
            { value: 'off', label: t.actionOff },
            { value: 'mfa', label: t.actionMfa },
            { value: 'block', label: t.actionBlock },
          ]}
          className="w-full sm:w-72"
        />
      </div>
      {value.action !== 'off' ? (
        <div className="grid gap-1.5">
          <Label htmlFor={`${idPrefix}-risk-minimum`}>{t.minimumLabel}</Label>
          <Select
            id={`${idPrefix}-risk-minimum`}
            aria-label={t.minimumLabel}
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
      <p className="text-xs text-slate-500">{t.help}</p>
    </div>
  )
}
