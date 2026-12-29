import { appendFile } from 'node:fs/promises'
import { createWorkspaceSnapshot } from '../../workspace/src/workspace.ts'
import { type InputSet, verificationInput } from './input.ts'
import type { DBVerification, ReferenceResult, TestExecution } from './evidence.ts'
import { failureLines, type TestOutcomes } from './outcome.ts'
import type { CheckResult } from '../../check/src/runner.ts'

export type VerificationReport = {
  input: { revision: string; fingerprint: string; inputSet?: InputSet }
  tests: TestExecution[]
  /** 古い報告にはないので、そのときは証拠の状態を数える。 */
  outcomes?: TestOutcomes
  references: ReferenceResult[]
  databases: DBVerification[]
  checks: CheckResult[]
  failures: string[]
  changeResistance: { state: string }
  shard?: { index: number; count: number }
  command?: string[]
  requireDB?: boolean
  requiredTestPattern?: string
  scope?: string
  cachedPackages?: string[]
}

function resultCacheLine(cached: readonly string[] | undefined): string {
  if (!cached) return 'Result cache: not recorded'
  if (cached.length === 0) return 'Result cache: every package executed in this run'
  return `Result cache: **${cached.length} package(s) replayed from an earlier run with the same inputs** (${cached.join(', ')})`
}

export function renderVerificationReport(
  report: VerificationReport,
  currentFingerprint: string,
): string {
  const current =
    report.input.inputSet === 'test-execution' && report.input.fingerprint === currentFingerprint
  const states = ['passed', 'failed', 'skipped', 'not-run'] as const
  const rows = states.map(
    (state) =>
      `| ${state} | ${report.outcomes?.counts[state] ?? report.tests.filter((test) => test.name && test.state === state).length} |`,
  )
  return [
    `Verification revision: \`${report.input.revision}\``,
    `Input identity: **${current ? 'current' : 'stale; unverified for the current tree'}** (\`${report.input.fingerprint}\`)`,
    `Command: \`${report.command?.join(' ') ?? 'not recorded'}\`; scope=${report.scope ?? 'not recorded'}${report.shard ? ` (shard ${report.shard.index}/${report.shard.count})` : ''}, required DB=${report.requireDB ?? 'not recorded'}, required test=${report.requiredTestPattern ?? 'not required'}`,
    resultCacheLine(report.cachedPackages),
    '',
    '| Execution state | Tests |',
    '| --- | ---: |',
    ...rows,
    '',
    ...report.checks.flatMap((check) => check.lines),
    ...report.databases.map(
      (db) =>
        `DB ${db.state}: ${db.package}${db.reasons.length ? ` (${db.reasons.join(', ')})` : ''}`,
    ),
    '',
    `Change-resistance evidence: **${report.changeResistance.state}**; passing tests do not measure detection ability.`,
    `Gate failures: ${report.failures.length}`,
    ...report.failures.map((failure) => `- ${failure}`),
    ...(report.outcomes ? failureLines(report.outcomes).map((line) => `- ${line}`) : []),
  ].join('\n')
}

if (import.meta.main) {
  const snapshot = createWorkspaceSnapshot(process.cwd())
  const path = process.argv[2] ?? '.verification/test-go.json'
  const report = (await Bun.file(snapshot.path(path)).json()) as VerificationReport
  const current = await verificationInput(snapshot, undefined, 'test-execution')
  const text = renderVerificationReport(report, current.fingerprint)
  console.log(text)
  if (process.env.GITHUB_STEP_SUMMARY)
    await appendFile(process.env.GITHUB_STEP_SUMMARY, `${text}\n`)
}
