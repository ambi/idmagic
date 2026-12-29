import type { ExecutionState, GoTestEvent } from './evidence.ts'

export type TestOutcomes = {
  counts: Record<ExecutionState, number>
  /** 失敗したテストのうち、最も内側のもの。親は子の失敗を写すだけなので名指さない。 */
  failed: { package: string; name: string }[]
  /** 失敗したパッケージの中で、終わらなかったテスト。 */
  unfinished: { package: string; name: string }[]
  /** 失敗したテストも終わらなかったテストもないのに失敗したパッケージ。 */
  failedPackages: string[]
}

type Outcome = { package: string; name: string; state: ExecutionState }

const TERMINAL: Record<string, ExecutionState> = { pass: 'passed', fail: 'failed', skip: 'skipped' }

const key = (event: GoTestEvent) => `${event.Package}\0${event.Test ?? ''}`

/** 各テストが自分について報告した状態。 */
function ownStates(events: readonly GoTestEvent[]): Map<string, Outcome> {
  const states = new Map<string, Outcome>()
  for (const event of events) {
    if (event.Action === 'output') continue
    states.set(key(event), {
      package: event.Package,
      name: event.Test ?? '',
      state: TERMINAL[event.Action] ?? 'not-run',
    })
  }
  return states
}

/**
 * 人が読む要約のために、テストが自分で報告した状態を数える。
 * 証拠の判定は、失敗したパッケージの中の成功を数えない `executionResults` を使う。
 */
export function testOutcomes(events: readonly GoTestEvent[]): TestOutcomes {
  const all = [...ownStates(events).values()]
  const tests = all.filter((outcome) => outcome.name)
  const counts = { passed: 0, failed: 0, skipped: 0, 'not-run': 0 }
  for (const outcome of tests) counts[outcome.state] += 1

  const failedPackageNames = new Set(
    all.filter((outcome) => !outcome.name && outcome.state === 'failed').map((one) => one.package),
  )
  const identify = ({ package: name, name: testName }: Outcome) => ({
    package: name,
    name: testName,
  })
  const innermost = (candidates: Outcome[]) => {
    const parents = new Set<string>()
    for (const { package: name, name: testName } of candidates) {
      for (let at = testName.lastIndexOf('/'); at > 0; at = testName.lastIndexOf('/', at - 1))
        parents.add(`${name}\0${testName.slice(0, at)}`)
    }
    return candidates.filter((one) => !parents.has(`${one.package}\0${one.name}`)).map(identify)
  }
  const failed = innermost(tests.filter((one) => one.state === 'failed'))
  const unfinished = innermost(
    tests.filter((one) => one.state === 'not-run' && failedPackageNames.has(one.package)),
  )
  const explained = new Set([...failed, ...unfinished].map((one) => one.package))
  return {
    counts,
    failed,
    unfinished,
    failedPackages: [...failedPackageNames].filter((name) => !explained.has(name)),
  }
}

export function failureLines(outcomes: TestOutcomes): string[] {
  return [
    ...outcomes.failed.map((one) => `failed test: ${one.package} ${one.name}`),
    ...outcomes.unfinished.map((one) => `unfinished test: ${one.package} ${one.name}`),
    ...outcomes.failedPackages.map((name) => `failed package without a failed test: ${name}`),
  ]
}

/** 失敗したパッケージの出力から、成功したテストとスキップしたテストの記録を除いたもの。 */
export function failureOutput(events: readonly GoTestEvent[]): string {
  const states = ownStates(events)
  return events
    .filter((event) => {
      if (event.Output === undefined || states.get(`${event.Package}\0`)?.state !== 'failed')
        return false
      if (event.Test === undefined) return true
      const state = states.get(key(event))?.state
      return state !== 'passed' && state !== 'skipped'
    })
    .map((event) => event.Output)
    .join('')
}
