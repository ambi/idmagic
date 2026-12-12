// 一つの判定の項目の、期待と SP の判定の照合。
//
// 期待は一次資料の文面から書く。拒否を期待する項目は、拒否の理由も照合する。改ざんへの拒否が、
// 実は宛先の違いなど別の理由で起きていると、署名を見ていない SP でも項目が通ってしまうためである。

export type Expectation = { want: 'accept' } | { want: 'reject'; reason: RegExp }

export type Observation =
  | { got: 'accept'; detail: string }
  | { got: 'reject'; detail: string }
  // 改ざんの対象が見つからないなど、項目そのものが成立しなかったとき。
  | { got: 'harness-error'; detail: string }

// IdMagic の出力が一次資料に反すると分かっていて、直す issue があるときの記録。
// その issue が出力を直すまで、記録した理由での拒否を不一致に数えない。
export type KnownViolation = { issue: number; reason: RegExp }

export type Verdict = 'match' | 'mismatch' | 'known-violation' | 'harness-error'

export function judge(
  expectation: Expectation,
  observation: Observation,
  known?: KnownViolation,
): Verdict {
  if (observation.got === 'harness-error') return 'harness-error'
  if (expectation.want === 'accept') {
    if (observation.got === 'accept') return 'match'
    if (known?.reason.test(observation.detail)) return 'known-violation'
    return 'mismatch'
  }
  if (observation.got === 'reject' && expectation.reason.test(observation.detail)) return 'match'
  return 'mismatch'
}

// 終了コード。0 は全項目の一致（既知の違反を含む）、1 は判定の不一致、3 は項目が成立しなかったこと。
export function exitCode(verdicts: readonly Verdict[]): number {
  if (verdicts.includes('harness-error')) return 3
  if (verdicts.includes('mismatch')) return 1
  return 0
}
