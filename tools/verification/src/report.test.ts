import { expect, test } from 'bun:test'
import { renderVerificationReport } from './report.ts'

test('実行結果を状態ごとに数え、別の作業ツリーの結果を stale と表示する', () => {
  const text = renderVerificationReport(
    {
      input: { revision: 'old', fingerprint: 'old-tree' },
      tests: [],
      references: [
        {
          package: 'example',
          name: 'TestRule',
          path: 'test.go',
          operationIds: [],
          state: 'not-run',
        },
      ],
      databases: [],
      checks: [],
      failures: [],
      changeResistance: { state: 'not-collected' },
      requiredTestPattern: 'TestExisting',
    },
    'new-tree',
  )
  expect(text).toContain('required test=TestExisting')
  expect(text).toContain('stale; unverified for the current tree')
  expect(text).toContain('| not-run | 0 |')
  expect(text).toContain('not-collected')
  expect(text).toContain('Result cache: not recorded')
})

test('キャッシュから再生したパッケージを、今回実行したパッケージと区別して表示する', () => {
  const report = {
    input: { revision: 'head', fingerprint: 'tree' },
    tests: [],
    references: [],
    databases: [],
    checks: [],
    failures: [],
    changeResistance: { state: 'not-collected' },
  }
  expect(
    renderVerificationReport({ ...report, cachedPackages: ['example/a', 'example/b'] }, 'tree'),
  ).toContain(
    'Result cache: **2 package(s) replayed from an earlier run with the same inputs** (example/a, example/b)',
  )
  expect(renderVerificationReport({ ...report, cachedPackages: [] }, 'tree')).toContain(
    'Result cache: every package executed in this run',
  )
})

test('同じ値でも、テストの実行の範囲で記録した結果だけを current と表示する', () => {
  const report = {
    input: { revision: 'head', fingerprint: 'tree', inputSet: 'test-execution' as const },
    tests: [],
    references: [],
    databases: [],
    checks: [],
    failures: [],
    changeResistance: { state: 'not-collected' },
  }
  expect(renderVerificationReport(report, 'tree')).toContain('Input identity: **current**')
  expect(
    renderVerificationReport(
      { ...report, input: { revision: 'head', fingerprint: 'tree' } },
      'tree',
    ),
  ).toContain('stale; unverified for the current tree')
})

test('失敗したパッケージの中で成功したテストを失敗に数えず、失敗したテストを名指す', () => {
  const text = renderVerificationReport(
    {
      input: { revision: 'head', fingerprint: 'tree' },
      tests: [
        { package: 'example', name: 'TestOK', state: 'failed' },
        { package: 'example', name: 'TestBad', state: 'failed' },
      ],
      outcomes: {
        counts: { passed: 1, failed: 1, skipped: 0, 'not-run': 0 },
        failed: [{ package: 'example', name: 'TestBad' }],
        unfinished: [],
        failedPackages: [],
      },
      references: [],
      databases: [],
      checks: [],
      failures: ['go test exited 1'],
      changeResistance: { state: 'not-collected' },
    },
    'tree',
  )
  expect(text).toContain('| passed | 1 |')
  expect(text).toContain('| failed | 1 |')
  expect(text).toContain('- failed test: example TestBad')
})
