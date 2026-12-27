import { evaluateVerification, referenceResults } from './evidence.ts'
import type { VerificationReport } from './report.ts'

export type ShardIndex = { index: number; count: number }
/** packages は分割前の全パッケージで、合わせるときに実行の漏れを確かめる基準になる。 */
export type Shard = ShardIndex & { packages: string[] }
export type ShardReport = VerificationReport & { changedOperations: string[]; shard?: Shard }

export function parseShard(value: string | undefined): ShardIndex {
  const match = /^(\d+)\/(\d+)$/.exec(value ?? '')
  const index = Number(match?.[1])
  const count = Number(match?.[2])
  if (!match || index < 1 || index > count)
    throw new Error(`--shard requires <index>/<count> with 1 <= index <= count: ${value}`)
  return { index, count }
}

/**
 * テストコードの大きい順に並べる。大きさは実行時間の目安で、所要時間の記録を持たない。
 * go test は並びの順に始めるので、重いパッケージが最後に一つだけ残って待たせることを防ぐ。
 */
export function heaviestFirst(
  packages: readonly string[],
  testSize: (name: string) => number,
): string[] {
  return [...new Set(packages)].sort((a, b) => testSize(b) - testSize(a) || (a < b ? -1 : 1))
}

/** 重い順に一つずつ配って重いパッケージを散らし、リンクするバイナリーの数もそろえる。 */
export function shardPackages(
  packages: readonly string[],
  { index, count }: ShardIndex,
  testSize: (name: string) => number,
): string[] {
  return heaviestFirst(packages, testSize).filter((_, position) => position % count === index - 1)
}

/** 分割ごとの報告を一つの全体実行の報告に戻し、分割の中では判定できない証拠をここで照合する。 */
export function mergeShardReports(input: readonly ShardReport[]): ShardReport {
  const reports = input.toSorted((a, b) => (a.shard?.index ?? 0) - (b.shard?.index ?? 0))
  const failures = reports.flatMap((report) =>
    report.failures.map((failure) => `shard ${report.shard?.index}: ${failure}`),
  )
  const tests = reports.flatMap((report) => report.tests)
  const databases = reports.flatMap((report) => report.databases)
  const first = reports[0]
  if (!first) failures.push('no shard reports')
  const shards = reports.flatMap((report) => report.shard ?? [])
  if (shards.length !== reports.length) failures.push('a report was not produced by a shard')
  const all = shards[0]
  if (all) {
    const indices = shards.map((shard) => shard.index)
    const complete =
      indices.length === all.count &&
      shards.every((shard, position) => shard.index === position + 1 && shard.count === all.count)
    if (!complete) failures.push(`expected shards 1..${all.count}, found ${indices.join(', ')}`)
    if (shards.some((shard) => shard.packages.join('\0') !== all.packages.join('\0')))
      failures.push('shards listed different packages')
    const executions = new Map<string, number>()
    for (const test of tests)
      if (test.name === '' && test.state !== 'not-run')
        executions.set(test.package, (executions.get(test.package) ?? 0) + 1)
    for (const name of all.packages) {
      const times = executions.get(name) ?? 0
      if (times !== 1) failures.push(`${name}: executed ${times} times across shards`)
    }
  }
  if (reports.some((report) => report.input.fingerprint !== first?.input.fingerprint))
    failures.push('shards tested different inputs')
  // 静的検査と参照の収集は同じ入力から同じ結果になるので、一つの報告のものを使う。
  const checks = first?.checks ?? []
  const references = referenceResults(first?.references ?? [], tests)
  failures.push(
    ...evaluateVerification(
      checks.flatMap((check) => check.operations ?? []),
      new Set(first?.changedOperations),
      references,
      databases,
      reports.some((report) => report.requireDB !== false),
    ),
  )
  return {
    input: { revision: 'unknown', fingerprint: 'unknown' },
    changedOperations: [],
    changeResistance: { state: 'not-collected' },
    ...first,
    shard: undefined,
    tests,
    databases,
    checks,
    references,
    cachedPackages: reports.flatMap((report) => report.cachedPackages ?? []),
    failures: [...new Set(failures)],
  }
}

if (import.meta.main) {
  const [output, ...inputs] = process.argv.slice(2)
  if (!output) throw new Error('usage: shard.ts <output report> <shard report>...')
  const merged = mergeShardReports(
    await Promise.all(inputs.map(async (path) => (await Bun.file(path).json()) as ShardReport)),
  )
  await Bun.write(output, `${JSON.stringify(merged, null, 2)}\n`)
  const packages = merged.tests.filter((test) => test.name === '').length
  console.log(`merged ${inputs.length} shard reports: ${packages} packages; ${output}`)
  for (const failure of merged.failures) console.error(`fail ${failure}`)
  if (merged.failures.length) process.exit(1)
}
