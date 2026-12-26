import { describe, expect, it } from 'bun:test'
import { evaluateCIResults, planCI } from './ci-plan.ts'

function selected(paths: string[] | null) {
  return Object.entries(planCI(paths).groups)
    .filter(([, decision]) => decision.selected)
    .map(([group]) => group)
}

describe('CI の検査計画', () => {
  it('変更が多くても、GitHub のジョブ出力に収まる大きさで残りの件数を示す', () => {
    const paths = Array.from({ length: 10_000 }, (_, index) => `infra/${'x'.repeat(80)}/${index}`)
    const plan = planCI(paths)
    expect(selected(paths)).toEqual(['go', 'ui', 'browser', 'gateway', 'schema'])
    expect(JSON.stringify(plan).length).toBeLessThan(64 * 1024)
    expect(plan.groups.go.reasons.at(-1)).toBe('and 9980 more')
  })

  it.each([
    [['docs/development/README.md', 'docs/development/testing.md'], []],
    [['idmagic/frontend/src/app.tsx'], ['ui', 'browser']],
    [['idmagic/frontend/bun.lock'], ['ui', 'browser']],
    [['idmagic/tenancy/user.go'], ['go', 'browser']],
    [['idmagic/seed/manifests/test.yaml'], ['go', 'ui', 'browser', 'gateway', 'schema']],
    [['mcpgateway/internal/domain/limit.go'], ['go', 'gateway']],
    [['mcpgateway/frontend/src/app.tsx'], ['go', 'gateway']],
    [['go.mod'], ['go', 'ui', 'browser', 'gateway', 'schema']],
    [['go.sum'], ['go', 'ui', 'browser', 'gateway', 'schema']],
    [
      ['idmagic/shared/storage/db_postgres/schema_test.go'],
      ['go', 'ui', 'browser', 'gateway', 'schema'],
    ],
    [['infra/schema/postgres.sql'], ['go', 'ui', 'browser', 'gateway', 'schema']],
    [['idmagic/cmd/idmagic-dev-infra/main.go'], ['go', 'ui', 'browser', 'gateway', 'schema']],
    [['spec/idmagic/main.tsp'], ['go', 'ui', 'browser', 'gateway', 'schema']],
    [['docs/modules/tenancy/features/user.md'], ['go', 'ui', 'browser', 'gateway', 'schema']],
    [['docs/development/example.json'], ['go', 'ui', 'browser', 'gateway', 'schema']],
    [['tools/verification/src/main.ts'], ['go', 'ui', 'browser', 'gateway', 'schema']],
    [['mise.toml'], ['go', 'ui', 'browser', 'gateway', 'schema']],
    [['.github/workflows/idmagic-ci.yaml'], ['go', 'ui', 'browser', 'gateway', 'schema']],
    [['unknown/file.md'], ['go', 'ui', 'browser', 'gateway', 'schema']],
    [
      ['idmagic/frontend/src/app.tsx', 'idmagic/main.go'],
      ['go', 'ui', 'browser'],
    ],
    [[], ['go', 'ui', 'browser', 'gateway', 'schema']],
    [null, ['go', 'ui', 'browser', 'gateway', 'schema']],
  ] as [string[] | null, string[]][])('%j の選択を %j にする', (paths, groups) => {
    expect(selected(paths)).toEqual(groups)
    for (const decision of Object.values(planCI(paths).groups)) {
      expect(decision.reasons.length).toBeGreaterThan(0)
    }
  })

  it('入力順序と重複に依存せず、混在時に選択を減らさない', () => {
    const paths = ['idmagic/frontend/a.ts', 'idmagic/a.go', 'docs/development/a.md']
    expect(planCI(paths)).toEqual(planCI([...paths.toReversed(), ...paths]))
    for (const path of paths) {
      for (const group of selected([path])) expect(selected(paths)).toContain(group)
    }
  })
})

function needs(paths: string[] | null) {
  const plan = planCI(paths)
  return {
    plan: { result: 'success', outputs: { plan: JSON.stringify(plan) } },
    spec: { result: 'success' },
    'go-lint': { result: plan.groups.go.selected ? 'success' : 'skipped' },
    'go-test': { result: plan.groups.go.selected ? 'success' : 'skipped' },
    'go-directory': { result: plan.groups.go.selected ? 'success' : 'skipped' },
    ui: { result: plan.groups.ui.selected ? 'success' : 'skipped' },
    'ui-e2e': { result: plan.groups.browser.selected ? 'success' : 'skipped' },
    'gateway-ui': { result: plan.groups.gateway.selected ? 'success' : 'skipped' },
    'schema-convergence': { result: plan.groups.schema.selected ? 'success' : 'skipped' },
  }
}

describe('CI の結果集約', () => {
  it('選択した群の成功と、理由がある対象外を区別する', () => {
    const result = evaluateCIResults(needs(['docs/development/testing.md']))
    expect(result.success).toBe(true)
    expect(result.lines.join('\n')).toContain('not selected')
    expect(result.lines.join('\n')).toContain('docs/development/testing.md')
    expect(evaluateCIResults(needs(null)).success).toBe(true)
  })

  it('選択した全ジョブの失敗、skip、取消、結果欠落を拒否する', () => {
    const successful = needs(null)
    for (const job of Object.keys(successful)) {
      for (const state of ['failure', 'skipped', 'cancelled', '', 'unknown']) {
        const input = structuredClone(successful)
        input[job as keyof typeof input].result = state
        expect(evaluateCIResults(input).success).toBe(false)
      }
      const input: Record<string, unknown> = structuredClone(successful)
      delete input[job]
      expect(evaluateCIResults(input).success).toBe(false)
    }
  })

  it('対象外の群の失敗も隠さず、欠落と不正な計画を拒否する', () => {
    const input = needs(['docs/development/a.md'])
    input['go-test'].result = 'failure'
    expect(evaluateCIResults(input).success).toBe(false)
    for (const plan of ['', '{}', 'null', '{', JSON.stringify({ groups: {} })]) {
      const input = needs(null)
      input.plan.outputs.plan = plan
      expect(evaluateCIResults(input).success).toBe(false)
    }
    expect(evaluateCIResults(null).success).toBe(false)
    const invalid = planCI(null)
    invalid.groups.go.reasons = []
    const malformed = needs(null)
    malformed.plan.outputs.plan = JSON.stringify(invalid)
    expect(evaluateCIResults(malformed).success).toBe(false)
  })
})
