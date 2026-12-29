import { expect, test } from 'bun:test'
import type { GoTestEvent } from './evidence.ts'
import { failureLines, failureOutput, testOutcomes } from './outcome.ts'

const pkg = 'example/idmagic/demo'
const output = (Output: string, Test?: string): GoTestEvent => ({
  Action: 'output',
  Package: pkg,
  ...(Test ? { Test } : {}),
  Output,
})

const partial: GoTestEvent[] = [
  { Action: 'run', Package: pkg, Test: 'TestOK' },
  output('ok の記録\n', 'TestOK'),
  { Action: 'pass', Package: pkg, Test: 'TestOK' },
  { Action: 'run', Package: pkg, Test: 'TestBad' },
  { Action: 'run', Package: pkg, Test: 'TestBad/ok' },
  output('子の記録\n', 'TestBad/ok'),
  { Action: 'pass', Package: pkg, Test: 'TestBad/ok' },
  { Action: 'run', Package: pkg, Test: 'TestBad/case' },
  output('失敗の理由\n', 'TestBad/case'),
  { Action: 'fail', Package: pkg, Test: 'TestBad/case' },
  { Action: 'fail', Package: pkg, Test: 'TestBad' },
  { Action: 'skip', Package: pkg, Test: 'TestSkipped' },
  output(`FAIL\t${pkg}\t0.1s\n`),
  { Action: 'fail', Package: pkg },
]

test('失敗したテストだけを失敗に数え、最も内側の失敗の名前を示す', () => {
  const outcomes = testOutcomes(partial)
  expect(outcomes.counts).toEqual({ passed: 2, failed: 2, skipped: 1, 'not-run': 0 })
  expect(failureLines(outcomes)).toEqual([`failed test: ${pkg} TestBad/case`])
})

test('失敗の出力には、成功したテストの記録を混ぜない', () => {
  expect(failureOutput(partial)).toBe(`失敗の理由\nFAIL\t${pkg}\t0.1s\n`)
})

test('終わらなかったテストと、テスト以外の理由で失敗したパッケージを名指す', () => {
  const unfinished = testOutcomes([
    { Action: 'run', Package: pkg, Test: 'TestHang' },
    { Action: 'fail', Package: pkg },
  ])
  expect(unfinished.counts['not-run']).toBe(1)
  expect(failureLines(unfinished)).toEqual([`unfinished test: ${pkg} TestHang`])

  const setup = testOutcomes([
    { Action: 'pass', Package: pkg, Test: 'TestOK' },
    { Action: 'fail', Package: pkg },
  ])
  expect(failureLines(setup)).toEqual([`failed package without a failed test: ${pkg}`])
})

test('成功した実行には失敗の行も出力もない', () => {
  const events: GoTestEvent[] = [
    output('記録\n', 'TestOK'),
    { Action: 'pass', Package: pkg, Test: 'TestOK' },
    { Action: 'pass', Package: pkg },
  ]
  expect(failureLines(testOutcomes(events))).toEqual([])
  expect(failureOutput(events)).toBe('')
})
