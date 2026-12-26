import { describe, expect, it } from 'bun:test'
import { resolve } from 'node:path'
import { selectChecks } from '../src/registry.ts'
import { taskClosure } from '../src/verification-tasks.ts'
import { staleCaches } from '../../verification/src/ci-caches.ts'
import { planCI } from '../../verification/src/ci-plan.ts'

const root = resolve(import.meta.dir, '../../..')
const config = Bun.TOML.parse(await Bun.file(resolve(root, 'mise.toml')).text()) as {
  tasks: Record<string, { run?: string }>
}
const workflow = Bun.YAML.parse(
  await Bun.file(resolve(root, '.github/workflows/idmagic-ci.yaml')).text(),
) as {
  on: Record<string, Record<string, unknown> | null>
  jobs: Record<
    string,
    {
      needs?: string[]
      name?: string
      permissions?: Record<string, string>
      outputs?: Record<string, string>
      if?: string
      env?: Record<string, string>
      strategy?: { 'fail-fast'?: boolean; matrix?: { shard?: number[] } }
      steps?: {
        id?: string
        uses?: string
        run?: string
        if?: string
        env?: Record<string, string>
        with?: Record<string, string | number | boolean>
      }[]
    }
  >
}

describe('CI の全体結果', () => {
  it('計画と全検査を待ち、先行する失敗があっても集約する', () => {
    const gate = workflow.jobs.verify!
    expect(gate.needs?.toSorted()).toEqual([
      'gateway-ui',
      'go-directory',
      'go-lint',
      'go-test',
      'plan',
      'schema-convergence',
      'spec',
      'ui',
      'ui-e2e',
    ])
    expect(gate.if).toContain('always()')
    const step = gate.steps!.find((step) => step.run?.includes('check-ci-results'))!
    expect(step.env?.CI_NEEDS).toBe(`\${{ toJSON(needs) }}`)
  })

  it('表示名を、決めた動詞で始まる一意の短い名前にそろえる', async () => {
    const names: string[] = []
    for (const file of ['ci', 'images', 'race', 'scheduled']) {
      const path = resolve(root, `.github/workflows/idmagic-${file}.yaml`)
      const { jobs } = Bun.YAML.parse(await Bun.file(path).text()) as typeof workflow
      for (const [id, job] of Object.entries(jobs)) {
        expect(job.name, id).toMatch(
          /^(Plan|Check|Lint|Test|Measure|Analyze|Build|Publish|Require|Prune) .{2,40}$/,
        )
        names.push(job.name!)
      }
    }
    expect(new Set(names).size).toBe(names.length)
  })

  it('mise の正式入口が文書変更を除外し、選択した skip と計画の欠落を拒否する', async () => {
    const script = config.tasks?.['check-ci-results']?.run
    expect(typeof script).toBe('string')
    const execute = async (needs: unknown) => {
      const child = Bun.spawn(['sh', '-c', script!], {
        cwd: resolve(root, 'tools'),
        env: { ...process.env, CI_NEEDS: JSON.stringify(needs), GITHUB_STEP_SUMMARY: '' },
        stdout: 'pipe',
        stderr: 'pipe',
      })
      const output = await new Response(child.stdout).text()
      return { code: await child.exited, output }
    }
    for (const paths of [
      ['docs/development/a.md'],
      ['idmagic/frontend/src/app.tsx'],
      ['idmagic/tenancy/user.go'],
      ['mcpgateway/frontend/src/app.tsx'],
      ['spec/idmagic/main.tsp'],
    ]) {
      const plan = planCI(paths)
      const needs: Record<string, unknown> = {
        plan: { result: 'success', outputs: { plan: JSON.stringify(plan) } },
        spec: { result: 'success' },
      }
      for (const job of [
        'go-lint',
        'go-test',
        'go-directory',
        'ui',
        'ui-e2e',
        'gateway-ui',
        'schema-convergence',
      ]) {
        const config = workflow.jobs[job]!
        expect(config.needs).toEqual(['plan'])
        const group = {
          'go-lint': 'go',
          'go-test': 'go',
          'go-directory': 'go',
          ui: 'ui',
          'ui-e2e': 'browser',
          'gateway-ui': 'gateway',
          'schema-convergence': 'schema',
        }[job]!
        expect(config.if).toBe(`\${{ needs.plan.outputs.${group} == 'true' }}`)
        const selected = plan.groups[group as keyof typeof plan.groups].selected
        needs[job] = { result: selected ? 'success' : 'skipped' }
      }
      expect((await execute(needs)).code).toBe(0)
      const input = structuredClone(needs)
      input.spec = { result: 'skipped' }
      expect((await execute(input)).code).toBe(1)
      if (plan.groups.browser.selected) {
        input.spec = { result: 'success' }
        input['ui-e2e'] = { result: 'skipped' }
        expect((await execute(input)).code).toBe(1)
      } else expect((await execute(needs)).output).toContain('not selected')
    }
    expect((await execute({})).code).toBe(1)
  })

  it('計画だけに差分条件を置き、イベントの base と head を環境変数で渡す', () => {
    const planner = workflow.jobs.plan!
    expect(planner.if).toBeUndefined()
    const step = planner.steps!.find((step) => step.run?.includes('mise run plan-ci'))!
    expect(step.id).toBe('selection')
    expect(step.env?.CI_BASE).toContain('pull_request.base.sha')
    expect(step.env?.CI_BASE).toContain('github.event.before')
    expect(step.env?.CI_HEAD).toContain('pull_request.head.sha')
    expect(step.env?.CI_HEAD).toContain('github.sha')
    expect(step.run).toBe('mise run plan-ci -- "$CI_BASE" "$CI_HEAD"')
    expect(planner.steps?.some((step) => step.with?.['fetch-depth'] === 0)).toBe(true)
    for (const group of ['plan', 'go', 'ui', 'browser', 'gateway', 'schema']) {
      expect(planner.outputs?.[group]).toBe(`\${{ steps.selection.outputs.${group} }}`)
    }
    expect(workflow.jobs.spec!.if).toBeUndefined()
    for (const event of ['push', 'pull_request']) {
      expect(workflow.on[event]?.paths).toBeUndefined()
      expect(workflow.on[event]?.['paths-ignore']).toBeUndefined()
    }
    for (const job of ['dependency-audit']) {
      expect(workflow.jobs[job]!.if).toBeUndefined()
      expect(workflow.jobs[job]!.needs).toBeUndefined()
    }
  })

  it('計画と集約は bun だけを準備し、mise run に残りのツールを入れさせない', () => {
    for (const job of ['plan', 'verify']) {
      const config = workflow.jobs[job]!
      const setup = config.steps!.find((step) => step.uses?.endsWith('/setup-mise'))!
      expect(setup.with?.tools).toBe('bun')
      expect(config.env?.MISE_TASK_RUN_AUTO_INSTALL).toBe('false')
    }
  })

  it('Go のビルドキャッシュは main への push でだけ保存し、PR は復元だけにする', () => {
    for (const job of ['go-test', 'go-lint', 'go-directory', 'ui-e2e', 'gateway-ui']) {
      const steps = workflow.jobs[job]!.steps ?? []
      const restore = steps.find((step) => step.uses?.endsWith('/restore-go-caches'))
      expect(restore, job).toBeDefined()
      const save = steps.find((step) => step.uses?.endsWith('/save-go-caches'))
      expect(save, job).toBeDefined()
      // 一致した鍵で保存を省くと中身が古くなるので、main への push では毎回保存する。
      expect(save!.if).toBe("${{ github.event_name == 'push' && github.ref == 'refs/heads/main' }}")
      expect(steps.some((step) => step.uses?.startsWith('actions/cache'))).toBe(false)
    }
  })

  it('キャッシュの鍵を mise.toml の全体から作らず、掃除する鍵の形と一致させる', async () => {
    const action = async (name: string) =>
      await Bun.file(resolve(root, '.github/actions', name, 'action.yaml')).text()
    const go = await action('restore-go-caches')
    const tools = await action('setup-mise')
    for (const text of [go, tools]) {
      expect(text).not.toContain('hashFiles(')
      expect(text).not.toContain('file_hash')
    }
    const hash = '0123456789abcdef'
    expect(go).toContain('prefix=$NAME-$RUNNER_OS-$hash-')
    expect(tools).toContain("cache_key: tools-${{ inputs.tools || 'all' }}-")
    expect(tools).toContain('-p{{cache_period}}-${{ steps.tools.outputs.hash }}')
    const names = Object.values(workflow.jobs)
      .flatMap((job) => job.steps ?? [])
      .filter((step) => step.uses?.endsWith('/restore-go-caches'))
      .map((step) => String(step.with?.name).replace('${{ matrix.shard }}', '1'))
    expect(names).toHaveLength(5)
    for (const [keys, keep] of [
      ...names.map((name) => [(run: number) => `${name}-Linux-${hash}-${run}-1`, 2] as const),
      [(run: number) => `tools-all-linux-x64-ubuntu26-2026.12.15-p${run}-${hash}`, 1] as const,
    ]) {
      const caches = [1, 2, 3].map((run) => ({
        id: run,
        key: keys(run),
        createdAt: `2026-12-0${run}T00:00:00Z`,
      }))
      expect(staleCaches(caches)).toHaveLength(3 - keep)
    }
  })

  it('キャッシュを消す権限を、main への push で保存の後に動くジョブだけに与える', () => {
    const writers = Object.entries(workflow.jobs).filter(
      ([, job]) => job.permissions?.actions === 'write',
    )
    expect(writers.map(([name]) => name)).toEqual(['prune-caches'])
    const job = writers[0]![1]
    expect(job.if).toContain("github.event_name == 'push'")
    expect(job.if).toContain("github.ref == 'refs/heads/main'")
    expect(job.needs?.toSorted()).toEqual([
      'gateway-ui',
      'go-directory',
      'go-lint',
      'go-test',
      'ui-e2e',
    ])
    expect(workflow.jobs.verify!.needs).not.toContain('prune-caches')
  })

  it('Go の全体テストの分割を漏れなく並べ、変更操作の証拠を全分割で照合する', () => {
    const job = workflow.jobs['go-test']!
    const shards = job.strategy?.matrix?.shard ?? []
    expect(shards).toEqual(shards.map((_, position) => position + 1))
    expect(job.strategy?.['fail-fast']).toBe(false)
    const step = job.steps!.find((step) => step.run?.includes('test-go-shard'))!
    expect(step.run).toBe(`mise run test-go-shard -- \${{ matrix.shard }}/${shards.length}`)
    const gate = workflow.jobs.verify!.steps!
    const merge = gate.find((step) => step.run?.includes('mise run merge-go-verification'))!
    const download = gate.find((step) => step.uses?.startsWith('actions/download-artifact@'))!
    expect(gate.indexOf(download)).toBeLessThan(gate.indexOf(merge))
    expect(download.with?.pattern).toBe('verification-evidence-*')
    // 分割が失敗か欠落なら check-ci-results が拒否するので、照合は両方が成功したときだけでよい。
    expect(merge.if).toBe("${{ needs.go-test.result == 'success' }}")
  })

  it('画面シナリオとブラウザー E2E を、分割しない一つのジョブで一度ずつ実行する', () => {
    expect(workflow.jobs['ui-e2e']!.strategy).toBeUndefined()
    const steps = Object.values(workflow.jobs).flatMap((job) => job.steps ?? [])
    for (const task of ['test-ui-scenarios', 'test-ui-e2e']) {
      const calls = steps.filter((step) => step.run === `mise run ${task}`)
      expect(calls).toHaveLength(1)
      expect(calls[0]!.if).toBeUndefined()
      expect(workflow.jobs['ui-e2e']!.steps).toContain(calls[0]!)
    }
  })

  it('公開 API の互換性は全体検査へ一度だけ接続する', () => {
    expect(
      selectChecks(['all']).filter((check) => check.name === 'published-api-compat'),
    ).toHaveLength(1)
    const calls = Object.values(workflow.jobs)
      .flatMap((job) => job.steps ?? [])
      .map((step) => step.run ?? '')
    expect(calls.some((run) => run.includes('mise run check-ci-spec --'))).toBe(true)
    expect(taskClosure(config.tasks, 'check-ci-spec').has('check-repository')).toBe(true)
    expect(calls.some((run) => run.includes('mise run check-rule -- published-api-compat'))).toBe(
      false,
    )
  })

  /** 実リポジトリを読むツールのテストは test-tools から外してあるので、仕様ジョブが明示して実行する。 */
  it('実リポジトリを読むツールのテストを仕様ジョブで実行する', () => {
    expect(taskClosure(config.tasks, 'check-ci-spec').has('check-repository-tests')).toBe(true)
  })

  it('Go の参照検査を通常テストの後に一度だけ実行する', () => {
    const steps = workflow.jobs['go-test']!.steps ?? []
    const tests = steps.findIndex((step) => step.run?.startsWith('mise run test-go-shard'))
    for (const task of [
      'check-config-reference',
      'check-route-reference',
      'check-gateway-routes',
    ]) {
      const references = steps.findIndex((step) => step.run?.includes(`mise run ${task}`))
      expect(references).toBeGreaterThan(tests)
      expect(taskClosure(config.tasks, 'check-ci-spec').has(task)).toBe(false)
      const calls = Object.values(workflow.jobs).flatMap((job) => job.steps ?? [])
      expect(calls.filter((step) => step.run?.includes(`mise run ${task}`))).toHaveLength(1)
    }
  })

  it('DB 必須の通常テストを結果キャッシュなしで実行し、その実行の証拠を失敗時も保存する', () => {
    const job = workflow.jobs['go-test']!
    expect(job.env?.VERIFICATION_REQUIRE_DB).toBe('1')
    expect(job.env?.GOFLAGS).toBe('-count=1')
    expect(job.env?.VERIFICATION_BASE_REVISION).toContain('pull_request.base.sha')
    const steps = job.steps ?? []
    expect(steps.some((step) => step.with?.['fetch-depth'] === 0)).toBe(true)
    expect(steps.some((step) => step.run?.startsWith('mise run test-go-shard'))).toBe(true)
    const calls = Object.values(workflow.jobs)
      .flatMap((group) => group.steps ?? [])
      .map((step) => step.run ?? '')
    expect(calls.some((run) => run.includes('test-go-race'))).toBe(false)
    const report = steps.find((step) => step.run?.includes('report-verification'))!
    expect(report.run).toBe(
      'mise run report-verification -- .verification/test-go-${{ matrix.shard }}.json',
    )
    expect(report.if).toContain('!cancelled()')
    const artifact = steps.find((step) =>
      String(step.with?.name).startsWith('verification-evidence-'),
    )!
    expect(artifact.if).toContain('!cancelled()')
    expect(artifact.with?.path).toBe('.verification/')
    expect(artifact.with?.['include-hidden-files']).toBe(true)
  })
})
