import { describe, expect, it } from 'bun:test'
import { accessRuleProblems, hasProblems } from './accessRuleProblems'

describe('accessRuleProblems', () => {
  //spec:covers REQ-OAUTH2-123: 二つの式の上限をコードポイント数で検査し、前後の空白も数える。
  it('checks condition expression lengths in code points', () => {
    for (const character of ['x', 'あ', '𠮷']) {
      for (const length of [1023, 1024, 1025]) {
        const expression = `arguments.a == '${character.repeat(length - "arguments.a == ''".length)}'`
        const problems = accessRuleProblems({
          deny_when: expression,
          require_approval_when: expression,
        })
        expect(problems.denyWhen).toBe(length > 1024 ? 'conditionTooLong' : undefined)
        expect(problems.requireApprovalWhen).toBe(length > 1024 ? 'conditionTooLong' : undefined)
        expect(hasProblems(problems)).toBe(length > 1024)
      }
    }
    expect(accessRuleProblems({ deny_when: `true${' '.repeat(1021)}` }).denyWhen).toBe(
      'conditionTooLong',
    )
  })

  //spec:covers REQ-OAUTH2-123: 常時の承認と承認の条件の併用を欄に示す。
  it('rejects combining unconditional and conditional approval', () => {
    expect(
      accessRuleProblems({ require_approval: true, require_approval_when: 'true' })
        .requireApprovalWhen,
    ).toBe('approvalConditionConflict')
    expect(hasProblems(accessRuleProblems({ require_approval: true }))).toBe(false)
    expect(hasProblems(accessRuleProblems({ require_approval_when: 'true' }))).toBe(false)
  })

  //spec:covers REQ-OAUTH2-123: 回数と窓の境界、整数でない値、同じ単位と窓の重複を示す。
  it('checks the limit ranges at both edges and duplicates', () => {
    const limit = (max_requests: number, window_seconds: number) => ({
      limits: [{ max_requests, window_seconds }],
    })
    expect(hasProblems(accessRuleProblems(limit(1, 1)))).toBe(false)
    expect(hasProblems(accessRuleProblems(limit(1_000_000_000, 2_592_000)))).toBe(false)
    for (const fields of [limit(0, 2_592_001), limit(1_000_000_001, 1.5)]) {
      expect(accessRuleProblems(fields).limits).toEqual([
        { maxRequests: 'limitRequestsRange', windowSeconds: 'limitWindowRange' },
      ])
    }
    const duplicated = accessRuleProblems({
      limits: [
        { by: ['user', 'agent'], max_requests: 1, window_seconds: 60 },
        { by: ['agent', 'user'], max_requests: 5, window_seconds: 60 },
        { by: ['agent'], max_requests: 5, window_seconds: 60 },
      ],
    })
    expect(duplicated.limits.map((problem) => problem.windowSeconds)).toEqual([
      undefined,
      'limitDuplicate',
      undefined,
    ])
    const nine = Array.from({ length: 9 }, (_, index) => ({
      max_requests: 1,
      window_seconds: index + 1,
    }))
    expect(accessRuleProblems({ limits: nine }).limitsGroup).toBe('limitsTooMany')
  })
})
