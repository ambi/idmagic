import { existsSync } from 'node:fs'
import { mkdir } from 'node:fs/promises'
import { dirname, resolve } from 'node:path'
import { createWorkspaceSnapshot } from '../../workspace/src/workspace.ts'
import { repositoryGoFiles } from '../../check/src/repository-inputs.ts'
import {
  collectGoHandlers,
  collectRoutes,
  type OpenAPIDocument,
} from '../../check/src/contract-drift.ts'
import { operationIds } from '../../check/src/operation-verification.ts'
import { checkContractDrift } from '../../check/src/check-contract-drift.ts'
import { checkStatusDrift } from '../../check/src/check-status-drift.ts'
import { defaultBaseRevision, runChecks } from '../../check/src/runner.ts'
import {
  cachedPackages,
  changedOperations,
  moduleDependencies,
  collectReferences,
  databaseResults,
  evaluateVerification,
  executionResults,
  referenceResults,
  parseGoEvents,
} from './evidence.ts'
import { changedFiles, verificationInput } from './input.ts'
import { failureLines, failureOutput, testOutcomes } from './outcome.ts'
import { packageArgumentError } from './package-argument.ts'
import { heaviestFirst, parseShard, shardPackages } from './shard.ts'

/** go test と同じ対象を go list から得る。 */
function listPackages(patterns: string[]): string[] {
  const child = Bun.spawnSync(['go', 'list', ...patterns], { cwd: snapshot.root, stderr: 'pipe' })
  if (child.exitCode !== 0) throw new Error(`go list failed: ${child.stderr.toString()}`)
  return child.stdout.toString().split('\n').filter(Boolean).sort()
}

const snapshot = createWorkspaceSnapshot(process.cwd())
const args = process.argv.slice(2)
const separator = args.indexOf('--')
if (separator < 0)
  throw new Error(
    'usage: main.ts [--full] [--report path] [--package package] [--require-test pattern] [--shard index/count] -- <go test arguments>',
  )
const options = args.slice(0, separator)
const full = options.includes('--full')
const reportIndex = options.indexOf('--report')
const reportPath = resolve(
  snapshot.root,
  reportIndex < 0 ? '.verification/go-tests.json' : options[reportIndex + 1]!,
)
const requireTestIndex = options.indexOf('--require-test')
const requiredTestPattern = requireTestIndex < 0 ? undefined : options[requireTestIndex + 1]
if (requireTestIndex >= 0 && !requiredTestPattern)
  throw new Error('usage: main.ts [--require-test pattern] -- <go test arguments>')
const shardIndex = options.indexOf('--shard')
const shard = shardIndex < 0 ? undefined : parseShard(options[shardIndex + 1])
const baseRevision = process.env.VERIFICATION_BASE_REVISION || defaultBaseRevision(snapshot.root)
// CI は Skip 許可が混入しても未検証を拒否する。手元も明示の許可がない限り必須とする。
const requireDB =
  process.env.VERIFICATION_REQUIRE_DB === '1' || process.env.PGTEST_ALLOW_SKIP !== '1'
// 入力が変わらないパッケージは Go の結果キャッシュから返り、報告の cachedPackages に残る。
// 実行し直すには clean-test-cache を使い、CI は GOFLAGS=-count=1 で再利用を止める。
const packageIndex = options.indexOf('--package')
const packageArgument = packageIndex < 0 ? undefined : (options[packageIndex + 1] ?? '')
const goArguments = [
  ...args.slice(separator + 1),
  ...(packageArgument === undefined ? [] : [packageArgument]),
]
const command = ['go', 'test', '-json', ...goArguments]
const modulePath = (await snapshot.read('go.mod'))
  .split('\n')
  .find((line) => line.startsWith('module '))
  ?.slice(7)
  .trim()
if (!modulePath) throw new Error('go.mod declares no module path')
if (packageArgument !== undefined) {
  const problem = packageArgumentError(packageArgument, modulePath, (path) =>
    existsSync(resolve(snapshot.root, path)),
  )
  if (problem) {
    console.error(problem)
    process.exit(2)
  }
}
const patterns = goArguments.filter(
  (argument) => argument.startsWith('./') || argument.startsWith(`${modulePath}/`),
)
// パッケージ名以外の引数は分割の対象を曖昧にするので受け取らない。
if (shard && (patterns.length === 0 || patterns.length !== goArguments.length))
  throw new Error('--shard accepts only package patterns after --')
// 一つのパッケージは並べ替えようがない。build tag は go list の対象も変えるので、並べ替えない。
const reorder =
  !shard &&
  (patterns.length > 1 || patterns.some((pattern) => pattern.endsWith('/...'))) &&
  !goArguments.some((argument) => /^--?tags\b/.test(argument))
const allPackages = shard || reorder ? listPackages(patterns) : []
const input = await verificationInput(snapshot, full ? baseRevision : undefined, 'test-execution')
const files = await repositoryGoFiles(snapshot, true)
const testSizes = new Map<string, number>()
for (const file of files) {
  if (!file.path.endsWith('_test.go')) continue
  const name = `${modulePath}/${dirname(file.path)}`
  testSizes.set(name, (testSizes.get(name) ?? 0) + file.source.length)
}
const testSize = (name: string) => testSizes.get(name) ?? 0
const selectedPackages = shard
  ? shardPackages(allPackages, shard, testSize)
  : heaviestFirst(allPackages, testSize)
let ids: string[] = []
let changed = new Set<string>()
const checks = full
  ? await runChecks(
      [
        { name: 'contract-drift', groups: [], run: checkContractDrift },
        { name: 'status-drift', groups: [], run: checkStatusDrift },
      ],
      snapshot,
    )
  : []
if (full) {
  const document = JSON.parse(
    await snapshot.read(await snapshot.generatedOpenApi()),
  ) as OpenAPIDocument
  ids = operationIds(document)
  const routes = collectRoutes(files.filter((file) => !file.path.endsWith('_test.go')))
  const handlers = collectGoHandlers(files.filter((file) => !file.path.endsWith('_test.go')))
  const owners = Object.entries(document.paths ?? {}).flatMap(([path, item]) =>
    Object.entries(item).flatMap(([method, operation]) => {
      if (!operation.operationId || !ids.includes(operation.operationId)) return []
      const handler = handlers.get(routes.get(`${method.toUpperCase()} ${path}`) ?? '')
      return [{ operationId: operation.operationId, module: handler?.path.split('/')[1] }]
    }),
  )
  changed = changedOperations(
    changedFiles(snapshot.root, baseRevision),
    owners,
    moduleDependencies(files, modulePath),
  )
}
// 契約テストの結び付けは、変わった操作の代替証拠を判定する --full のときだけ使う。
// 選んだパッケージだけを実行するときは集めない。
const references = full ? collectReferences(modulePath, files, ids) : []
const dbPackages = [
  ...new Set(
    files
      .filter(
        (file) =>
          file.path.endsWith('_test.go') &&
          // go test ./... は testdata 配下の子プロセス用 fixture を列挙しない。
          !file.path.split('/').includes('testdata') &&
          file.source.includes('/shared/storage/testing_postgres"'),
      )
      .map((file) => `${modulePath}/${dirname(file.path)}`),
  ),
].filter((name) => !shard || selectedPackages.includes(name))

await mkdir(dirname(reportPath), { recursive: true })
// Go の鍵に入らない入力へ依存するテストは、この値を読んで毎回の実行に結果を結び付ける。
const execution =
  shard || reorder
    ? [
        'go',
        'test',
        '-json',
        ...goArguments.filter((argument) => !patterns.includes(argument)),
        ...selectedPackages,
      ]
    : command
const child = Bun.spawn(execution, {
  cwd: snapshot.root,
  env: { ...process.env, VERIFICATION_RUN_ID: crypto.randomUUID() },
  stdout: 'pipe',
  stderr: 'pipe',
})
const [output, stderr, code] = await Promise.all([
  new Response(child.stdout).text(),
  new Response(child.stderr).text(),
  child.exited,
])
if (stderr) process.stderr.write(stderr)
const eventLog = `${reportPath}.jsonl`
await Bun.write(eventLog, output)
const { events, buildOutput, failures } = parseGoEvents(output)
if (code !== 0) failures.push(`go test exited ${code}`)
if (events.length === 0) failures.push('go test produced no execution events')
const tests = executionResults(events)
const outcomes = testOutcomes(events)
const cached = cachedPackages(events)
if (tests.some((test) => test.state === 'failed'))
  failures.push('go test reported failed execution')
const executedTests = tests.filter(
  (test) => test.name && ['passed', 'failed', 'skipped'].includes(test.state),
)
if (requiredTestPattern && executedTests.length === 0)
  failures.push(`required test pattern matched no tests: ${requiredTestPattern}`)
const facts = referenceResults(references, tests)
const databases = databaseResults(
  full ? dbPackages : dbPackages.filter((pkg) => events.some((event) => event.Package === pkg)),
  events,
  tests,
)
const operations = checks.flatMap((check) => check.operations ?? [])
for (const check of checks) {
  for (const line of check.lines) console.log(line)
  if (!check.ok) failures.push(`${check.name}: static verification failed`)
}
// 代替証拠はこの実行の facts だけから選び、以前の結果ファイルを読まない。
// 分割した実行では契約テストが別の分割にあり得るので、変更操作の照合は shard.ts が全分割を合わせて行う。
failures.push(
  ...evaluateVerification(operations, shard ? new Set() : changed, facts, databases, requireDB),
)
const after = await verificationInput(snapshot, full ? baseRevision : undefined, 'test-execution')
if (after.fingerprint !== input.fingerprint)
  failures.push('verification inputs changed during execution; rerun on a stable tree')
const result = {
  schemaVersion: 1,
  input,
  command,
  requireDB,
  requiredTestPattern,
  scope: full ? 'full' : 'selected',
  shard: shard && { ...shard, packages: allPackages },
  cachedPackages: cached,
  eventLog,
  checks,
  changedOperations: [...changed],
  tests,
  outcomes,
  references: facts,
  databases,
  changeResistance: {
    state: 'not-collected',
    task: 'test-go-mutation',
    reason: 'test success does not measure detection ability',
  },
  failures: [...new Set(failures)],
}
await Bun.write(reportPath, `${JSON.stringify(result, null, 2)}\n`)
for (const db of databases)
  console.log(
    `DB ${db.state} ${db.package}${db.reasons.length ? ` (${db.reasons.join(', ')})` : ''}`,
  )
// 名指した一つのテストは観測のために実行することが多いので、成功しても記録を示す。
if (requiredTestPattern && !failures.length)
  process.stdout.write(events.map((event) => event.Output ?? '').join(''))
for (const [state, count] of Object.entries(outcomes.counts))
  console.log(`tests ${state}: ${count}`)
console.log(`cached packages: ${cached.length}; replayed from an earlier run with the same inputs`)
console.log(`verification report: ${reportPath}`)
if (failures.length) {
  console.error(`full test output: ${eventLog}`)
  for (const failure of result.failures) console.error(`fail ${failure}`)
  for (const line of failureLines(outcomes)) console.error(line)
  process.stderr.write(buildOutput + failureOutput(events))
  process.exit(1)
}
