import type { SignInRiskLevelCondition, SignInRule } from '../types'

// サインインのリスクと利用者のリスクに応じた処置。off は規則を持たないことを表す。
export type SignInRiskAction = 'off' | 'mfa' | 'block'
export type UserRiskAction = 'off' | 'password_change' | 'block'

export type RiskSetting<Action> = { action: Action; minimum: SignInRiskLevelCondition }

// 編集画面が扱うリスクの規則の設定。リスクの種類ごとに一つの規則を編集する。
export type RiskSettings = {
  signIn: RiskSetting<SignInRiskAction>
  user: RiskSetting<UserRiskAction>
}

const SIGN_IN_RISK_RULE_NAME = 'sign-in-risk'
const USER_RISK_RULE_NAME = 'user-risk'
const LEVELS = ['none', 'low', 'medium', 'high'] as const

// isRiskRule は、サインインのリスクか利用者のリスクを条件にした規則かを返す。
export function isRiskRule(rule: SignInRule): boolean {
  return rule.condition.min_sign_in_risk !== undefined || rule.condition.min_user_risk !== undefined
}

// splitSignInRules は、編集画面が扱う基本の規則とそれ以外に分ける。基本の規則は、リスクを条件に
// しない最初の一件である。
export function splitSignInRules(rules: SignInRule[] | undefined): {
  base?: SignInRule
  rest: SignInRule[]
} {
  const list = rules ?? []
  const base = list.find((rule) => !isRiskRule(rule))
  return { base, rest: list.filter((rule) => rule !== base) }
}

// hasOnlyRisk は、有効な規則が一つのリスクだけを条件にし、編集欄で表せない項目を持たないかを返す。
function hasOnlyRisk(rule: SignInRule, risk: 'min_sign_in_risk' | 'min_user_risk'): boolean {
  const other = risk === 'min_sign_in_risk' ? 'min_user_risk' : 'min_sign_in_risk'
  return (
    rule.enabled &&
    rule.condition[risk] !== undefined &&
    rule.condition[other] === undefined &&
    !rule.condition.reauth_max_age_seconds &&
    !rule.condition.network_allow_cidrs?.length
  )
}

function editableSignInRiskRule(rest: SignInRule[]): SignInRule | undefined {
  return rest.find(
    (rule) =>
      hasOnlyRisk(rule, 'min_sign_in_risk') &&
      (rule.block_access || rule.required_authn.strength === 'mfa'),
  )
}

function editableUserRiskRule(rest: SignInRule[]): SignInRule | undefined {
  return rest.find(
    (rule) =>
      hasOnlyRisk(rule, 'min_user_risk') && (rule.block_access || rule.require_password_change),
  )
}

// preservedRules は、編集欄で表せないので、保存のときにそのまま残す規則を返す。
export function preservedRules(rest: SignInRule[]): SignInRule[] {
  const editable = [editableSignInRiskRule(rest), editableUserRiskRule(rest)]
  return rest.filter((rule) => !editable.includes(rule))
}

// riskSettingsOf は保存済みの規則を編集の設定へ写す。規則がなければ off を返す。
export function riskSettingsOf(rest: SignInRule[]): RiskSettings {
  const signIn = editableSignInRiskRule(rest)
  const user = editableUserRiskRule(rest)
  return {
    signIn: {
      action: signIn ? (signIn.block_access ? 'block' : 'mfa') : 'off',
      minimum: signIn?.condition.min_sign_in_risk ?? 'medium',
    },
    user: {
      action: user ? (user.block_access ? 'block' : 'password_change') : 'off',
      minimum: user?.condition.min_user_risk ?? 'high',
    },
  }
}

// riskRulesFrom は設定からリスクの規則を作り、編集欄で表せない規則を後ろに残す。
// 第二要素の登録の方針は持たせない。リスクの規則の追加認証では登録を始めないためである。
export function riskRulesFrom({ signIn, user }: RiskSettings, rest: SignInRule[]): SignInRule[] {
  const rules: SignInRule[] = []
  if (signIn.action !== 'off') {
    const block = signIn.action === 'block'
    rules.push({
      rule_id: editableSignInRiskRule(rest)?.rule_id ?? '',
      name: SIGN_IN_RISK_RULE_NAME,
      enabled: true,
      required_authn: { strength: block ? 'password' : 'mfa' },
      condition: { min_sign_in_risk: signIn.minimum },
      ...(block ? { block_access: true } : {}),
    })
  }
  if (user.action !== 'off') {
    const block = user.action === 'block'
    rules.push({
      rule_id: editableUserRiskRule(rest)?.rule_id ?? '',
      name: USER_RISK_RULE_NAME,
      enabled: true,
      required_authn: { strength: block ? 'password' : 'mfa' },
      condition: { min_user_risk: user.minimum },
      ...(block ? { block_access: true } : { require_password_change: true }),
    })
  }
  return [...rules, ...preservedRules(rest)]
}

type RiskLevel = (typeof LEVELS)[number]

function met(level: RiskLevel, minimum: SignInRiskLevelCondition | undefined): boolean {
  return minimum === undefined || LEVELS.indexOf(level) >= LEVELS.indexOf(minimum)
}

// riskActionAt は、二つのリスクの水準の組に対して規則の列が求める、最も強い処置を返す。
function riskActionAt(rules: SignInRule[], signIn: RiskLevel, user: RiskLevel): number {
  let action = 0
  for (const rule of rules) {
    if (
      !rule.enabled ||
      !isRiskRule(rule) ||
      !met(signIn, rule.condition.min_sign_in_risk) ||
      !met(user, rule.condition.min_user_risk)
    ) {
      continue
    }
    action = Math.max(
      action,
      rule.block_access
        ? 3
        : rule.require_password_change
          ? 2
          : rule.required_authn.strength === 'mfa'
            ? 1
            : 0,
    )
  }
  return action
}

// riskRulesWeakerThanDefault は、二つのリスクの水準のいずれかの組で、アプリの規則の処置がデフォルトより
// 弱いかを返す。サーバーの weaker_than_default と同じ比べ方である。
export function riskRulesWeakerThanDefault(
  appRules: SignInRule[],
  defaultRules: SignInRule[],
): boolean {
  return LEVELS.some((signIn) =>
    LEVELS.some(
      (user) => riskActionAt(appRules, signIn, user) < riskActionAt(defaultRules, signIn, user),
    ),
  )
}
