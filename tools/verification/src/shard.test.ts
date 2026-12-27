import { describe, expect, it } from 'bun:test'
import {
  mergeShardReports,
  heaviestFirst,
  parseShard,
  shardPackages,
  type ShardReport,
  type Shard,
} from './shard.ts'

const packages = ['m/a', 'm/b', 'm/c', 'm/d', 'm/e']
const sameSize = () => 1

function report(index: number, change: Partial<ShardReport> = {}): ShardReport {
  const shard: Shard = { index, count: 2, packages }
  return {
    input: { revision: 'r', fingerprint: 'same', inputSet: 'test-execution' },
    command: ['go', 'test', '-json', './...'],
    requireDB: true,
    scope: 'full',
    shard,
    tests: shardPackages(packages, shard, sameSize).flatMap((name) => [
      { package: name, name: '', state: 'passed' as const },
      { package: name, name: 'TestContract', state: 'passed' as const },
    ]),
    references: [
      {
        package: 'm/b',
        name: 'TestContract',
        path: 'b/b_test.go',
        operationIds: ['Create'],
        state: index === 2 ? 'passed' : 'not-run',
      },
    ],
    databases: [],
    checks: [
      {
        name: 'contract-drift',
        ok: true,
        lines: [],
        operations: [{ operationId: 'Create', state: 'unverified', reasons: ['unparsed'] }],
      } as unknown as ShardReport['checks'][number],
    ],
    changedOperations: ['Create'],
    cachedPackages: [],
    changeResistance: { state: 'not-collected' },
    failures: [],
    ...change,
  }
}

describe('Go の全体テストの分割', () => {
  it('どのパッケージもちょうど一つの分割に入り、入力の並びに左右されない', () => {
    for (const count of [1, 2, 3, 7]) {
      const parts = Array.from({ length: count }, (_, i) =>
        shardPackages([...packages].reverse(), { index: i + 1, count }, sameSize),
      )
      expect(parts.flat().toSorted()).toEqual(packages)
      expect(parts[0]).toEqual(shardPackages(packages, { index: 1, count }, sameSize))
    }
  })

  it('テストコードの大きいパッケージを別の分割へ散らす', () => {
    const size = (name: string) => ({ 'm/b': 90, 'm/d': 80 })[name] ?? 1
    expect(shardPackages(packages, { index: 1, count: 2 }, size)).toEqual(['m/b', 'm/a', 'm/e'])
    expect(shardPackages(packages, { index: 2, count: 2 }, size)).toEqual(['m/d', 'm/c'])
  })

  it('テストコードの大きいパッケージから始め、同じ大きさは名前の順にする', () => {
    const size = (name: string) => ({ 'm/b': 90, 'm/d': 80 })[name] ?? 1
    expect(heaviestFirst([...packages].reverse(), size)).toEqual([
      'm/b',
      'm/d',
      'm/a',
      'm/c',
      'm/e',
    ])
  })

  it('範囲外と不正な分割の指定を拒否する', () => {
    expect(parseShard('2/2')).toEqual({ index: 2, count: 2 })
    for (const value of ['0/2', '3/2', '1', '1/0', 'a/b', '1/2/3', '', undefined])
      expect(() => parseShard(value), String(value)).toThrow('--shard')
  })
})

describe('分割した結果の照合', () => {
  it('変更操作の証拠を、別の分割で成功した契約テストで満たす', () => {
    const merged = mergeShardReports([report(2), report(1)])
    expect(merged.failures).toEqual([])
    expect(merged.references[0]!.state).toBe('passed')
    expect(merged.tests.filter((test) => test.name === '').map((test) => test.package)).toEqual([
      'm/a',
      'm/c',
      'm/e',
      'm/b',
      'm/d',
    ])
  })

  it('どの分割でも契約テストが成功しなければ、変更操作を拒否する', () => {
    const merged = mergeShardReports([
      report(1),
      report(2, {
        tests: report(2).tests.map((test) =>
          test.name && test.package === 'm/b' ? { ...test, state: 'skipped' } : test,
        ),
      }),
    ])
    expect(merged.failures).toEqual([
      'Create: no successful contract test for changed unverified operation',
    ])
  })

  it('実行されない、二度実行された、途中で終わったパッケージを拒否する', () => {
    const second = report(2)
    const without = second.tests.filter((test) => test.package !== 'm/d')
    const cases: [ShardReport['tests'], string][] = [
      [without, 'm/d: executed 0 times across shards'],
      [
        [...second.tests, { package: 'm/a', name: '', state: 'passed' }],
        'm/a: executed 2 times across shards',
      ],
      [
        [...without, { package: 'm/d', name: '', state: 'not-run' }],
        'm/d: executed 0 times across shards',
      ],
    ]
    for (const [tests, failure] of cases)
      expect(mergeShardReports([report(1), report(2, { tests })]).failures).toContain(failure)
  })

  it('分割の欠落と重複、異なる入力や一覧の結果、分割の失敗を拒否する', () => {
    const shard = { index: 2, count: 2, packages: packages.slice(1) }
    const input = { ...report(2).input, fingerprint: 'other' }
    for (const [reports, failure] of [
      [[], 'no shard reports'],
      [[report(1)], 'expected shards 1..2, found 1'],
      [[report(1), report(1)], 'expected shards 1..2, found 1, 1'],
      [[report(1), report(2, { shard })], 'shards listed different packages'],
      [[report(1), report(2, { input })], 'shards tested different inputs'],
      [[report(1), report(2, { shard: undefined })], 'a report was not produced by a shard'],
      [[report(1), report(2, { failures: ['go test exited 1'] })], 'shard 2: go test exited 1'],
    ] as [ShardReport[], string][])
      expect(mergeShardReports(reports).failures).toContain(failure)
  })
})
