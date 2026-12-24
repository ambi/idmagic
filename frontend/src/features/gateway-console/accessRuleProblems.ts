import { codePointLength } from '../../lib/form'
import type { GatewayToolRule, ResourceAccessLimit } from '../../types'

// 上限は共有の Gateway 規則の検証と TypeSpec の GatewayToolRule と同じ値である。
export const MAX_LIMITS = 8
export const MAX_CONDITION_EXPRESSION_CHARS = 1024
const MAX_LIMIT_REQUESTS = 1_000_000_000
const MAX_LIMIT_WINDOW_SECONDS = 2_592_000
export const LIMIT_UNITS = ['agent', 'user'] as const

/** 欄の問題の理由。文言は画面の辞書の同名の項目である。 */
export type AccessRuleProblem =
  | 'approvalConditionConflict'
  | 'conditionTooLong'
  | 'limitsTooMany'
  | 'limitRequestsRange'
  | 'limitWindowRange'
  | 'limitDuplicate'

export type LimitProblems = {
  maxRequests?: AccessRuleProblem
  windowSeconds?: AccessRuleProblem
}

/** 規則一件の、行の入力欄ごとの問題。配列は規則の配列と同じ位置に対応する。 */
export type AccessRuleProblems = {
  denyWhen?: AccessRuleProblem
  requireApprovalWhen?: AccessRuleProblem
  limitsGroup?: AccessRuleProblem
  limits: LimitProblems[]
}

function inRange(value: number, max: number) {
  return Number.isInteger(value) && value >= 1 && value <= max
}

function limitKey(limit: ResourceAccessLimit) {
  return `${[...(limit.by ?? [])].sort().join(',')}|${limit.window_seconds}`
}

/**
 * accessRuleProblems は、サーバーが拒否する制約の組み合わせを欄ごとに返す (REQ-OAUTH2-123)。
 * 検証の正はサーバーであり、ここではサーバーより狭く拒まない。式のコンパイルは保存時にサーバーが行う。
 */
export function accessRuleProblems(rule: GatewayToolRule): AccessRuleProblems {
  const limits = rule.limits ?? []
  const problems: AccessRuleProblems = { limits: [] }
  if (rule.require_approval && rule.require_approval_when) {
    problems.requireApprovalWhen = 'approvalConditionConflict'
  }
  if (codePointLength(rule.deny_when ?? '') > MAX_CONDITION_EXPRESSION_CHARS) {
    problems.denyWhen = 'conditionTooLong'
  }
  if (codePointLength(rule.require_approval_when ?? '') > MAX_CONDITION_EXPRESSION_CHARS) {
    problems.requireApprovalWhen = 'conditionTooLong'
  }
  if (limits.length > MAX_LIMITS) problems.limitsGroup = 'limitsTooMany'
  const seen = new Set<string>()
  for (const limit of limits) {
    const problem: LimitProblems = {}
    if (!inRange(limit.max_requests, MAX_LIMIT_REQUESTS)) problem.maxRequests = 'limitRequestsRange'
    if (!inRange(limit.window_seconds, MAX_LIMIT_WINDOW_SECONDS)) {
      problem.windowSeconds = 'limitWindowRange'
    } else if (seen.has(limitKey(limit))) problem.windowSeconds = 'limitDuplicate'
    seen.add(limitKey(limit))
    problems.limits.push(problem)
  }
  return problems
}

export function hasProblems(problems: AccessRuleProblems): boolean {
  return (
    Object.entries(problems).some(([key, value]) => key !== 'limits' && value !== undefined) ||
    problems.limits.some((limit) => Object.keys(limit).length > 0)
  )
}
