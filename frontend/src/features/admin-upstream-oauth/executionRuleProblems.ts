import type { UpstreamOAuthExecutionRule } from '../../types'

/** 行の問題の理由。文言は画面の辞書の同名の項目である。 */
export type ExecutionRuleProblem = 'ruleOriginInvalid' | 'rulePathInvalid' | 'ruleScopeNotAllowed'

export type ExecutionRuleProblems = {
  origin?: ExecutionRuleProblem
  path?: ExecutionRuleProblem
  scopes?: ExecutionRuleProblem
}

// サーバーは正規化したオリジンとの一致を求める。URL の origin は小文字のホストと、既定でないポートだけを持つ。
function isNormalizedHttpsOrigin(value: string): boolean {
  try {
    const url = new URL(value)
    return url.protocol === 'https:' && url.origin === value
  } catch {
    return false
  }
}

/** サーバーが拒む規則 (REQ-UPSTREAMOAUTH-001) を行と欄ごとに返す。検証の正はサーバーである。 */
export function executionRuleProblems(
  rules: UpstreamOAuthExecutionRule[],
  allowedScopes: string[],
): ExecutionRuleProblems[] {
  return rules.map((rule) => ({
    ...(isNormalizedHttpsOrigin(rule.origin) ? {} : { origin: 'ruleOriginInvalid' as const }),
    ...(rule.path_prefix.startsWith('/') && !rule.path_prefix.includes('..')
      ? {}
      : { path: 'rulePathInvalid' as const }),
    ...(rule.required_scopes.every((scope) => allowedScopes.includes(scope))
      ? {}
      : { scopes: 'ruleScopeNotAllowed' as const }),
  }))
}
