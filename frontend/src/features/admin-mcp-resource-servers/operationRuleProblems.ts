import type { ResourceAccessRule } from '../../types'

/** 行の問題の理由。文言は画面の辞書の同名の項目である。 */
export type OperationRuleProblem =
  | 'ruleNameInvalid'
  | 'ruleNameReserved'
  | 'ruleDuplicate'
  | 'ruleScopesRequired'
  | 'ruleScopeUnregistered'

export type OperationRuleProblems = {
  resourceType?: OperationRuleProblem
  relation?: OperationRuleProblem
  scopes?: OperationRuleProblem
}

// 名前の形と組み込みの型は、サーバーの access_rules の検証と同じである (REQ-OAUTH2-064)。
const NAME = /^[a-z][a-z0-9_]{0,63}$/
const BUILT_IN_TYPES = ['idmagic_mcp_operation', 'idmagic_mcp_method']

/**
 * サーバーが拒む規則を、行と欄ごとに返す。配列は規則の配列と同じ位置に対応する。
 * 検証の正はサーバーであり、ここではサーバーより狭く拒まない。
 */
export function operationRuleProblems(
  rules: ResourceAccessRule[],
  registeredScopes: string[],
): OperationRuleProblems[] {
  const seen = new Set<string>()
  return rules.map((rule) => {
    const problems: OperationRuleProblems = {}
    const key = `${rule.resource_type}#${rule.relation}`
    if (!NAME.test(rule.resource_type)) problems.resourceType = 'ruleNameInvalid'
    else if (BUILT_IN_TYPES.includes(rule.resource_type)) problems.resourceType = 'ruleNameReserved'
    if (!NAME.test(rule.relation)) problems.relation = 'ruleNameInvalid'
    else if (seen.has(key)) problems.relation = 'ruleDuplicate'
    seen.add(key)
    if (rule.scopes.length === 0) problems.scopes = 'ruleScopesRequired'
    else if (rule.scopes.some((scope) => !registeredScopes.includes(scope))) {
      problems.scopes = 'ruleScopeUnregistered'
    }
    return problems
  })
}
