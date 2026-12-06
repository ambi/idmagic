import type { SignInRiskLevelCondition, SignInRule } from '../types'

// サインインのリスクに応じた処置。off は規則を持たないことを表す。
export type SignInRiskAction = 'off' | 'mfa' | 'block'

// 編集画面が扱うリスクの規則の設定。
export type SignInRiskSetting = {
  action: SignInRiskAction
  minimum: SignInRiskLevelCondition
}

const RISK_RULE_NAME = 'sign-in-risk'
const LEVELS: SignInRiskLevelCondition[] = ['low', 'medium', 'high']

// isRiskRule は、サインインのリスクを条件にした規則かを返す。
export function isRiskRule(rule: SignInRule): boolean {
  return rule.condition.min_sign_in_risk !== undefined
}

// splitSignInRules は、編集画面が一つずつ扱う基本の規則とリスクの規則に分ける。
// どちらも最初の一件を使う。編集画面はほかの規則を作らないためである。
export function splitSignInRules(rules: SignInRule[] | undefined): {
  base?: SignInRule
  risk?: SignInRule
} {
  const list = rules ?? []
  return { base: list.find((rule) => !isRiskRule(rule)), risk: list.find(isRiskRule) }
}

// riskSettingOf は保存済みのリスクの規則を編集の設定へ写す。規則がなければ off を返す。
export function riskSettingOf(rule: SignInRule | undefined): SignInRiskSetting {
  const minimum = rule?.condition.min_sign_in_risk
  if (!rule || !minimum || !rule.enabled) {
    return { action: 'off', minimum: 'medium' }
  }
  return { action: rule.block_access ? 'block' : 'mfa', minimum }
}

// riskRuleFrom は設定からリスクの規則を作る。off なら規則を作らない。
// 第二要素の登録の方針は持たせない。リスクの規則の追加認証では登録を始めないためである。
export function riskRuleFrom(
  setting: SignInRiskSetting,
  ruleID: string | undefined,
): SignInRule | undefined {
  if (setting.action === 'off') {
    return undefined
  }
  const block = setting.action === 'block'
  return {
    rule_id: ruleID ?? '',
    name: RISK_RULE_NAME,
    enabled: true,
    required_authn: { strength: block ? 'password' : 'mfa' },
    condition: { min_sign_in_risk: setting.minimum },
    ...(block ? { block_access: true } : {}),
  }
}

// optionalRule は、あれば一件、なければ空の列を返す。規則の列へ展開して足すのに使う。
export function optionalRule(rule: SignInRule | undefined): SignInRule[] {
  return rule ? [rule] : []
}

// riskActionAt は、規則の列がリスクの水準 level のサインインに求める処置を返す。
function riskActionAt(rules: SignInRule[], level: SignInRiskLevelCondition): number {
  let action = 0
  for (const rule of rules) {
    const minimum = rule.condition.min_sign_in_risk
    if (!rule.enabled || !minimum || LEVELS.indexOf(level) < LEVELS.indexOf(minimum)) {
      continue
    }
    action = Math.max(
      action,
      rule.block_access ? 2 : rule.required_authn.strength === 'mfa' ? 1 : 0,
    )
  }
  return action
}

// riskRulesWeakerThanDefault は、いずれかのリスクの水準で、アプリの規則の処置がデフォルトより
// 弱いかを返す。サーバーの weaker_than_default と同じく水準ごとに比べる。
export function riskRulesWeakerThanDefault(
  appRules: SignInRule[],
  defaultRules: SignInRule[],
): boolean {
  return LEVELS.some((level) => riskActionAt(appRules, level) < riskActionAt(defaultRules, level))
}
