import { describe, expect, it } from 'bun:test'
import { verifyAgentGuidance } from './agent-guidance.ts'

const file = 'AGENTS.md'
const verify = (source: string) =>
  verifyAgentGuidance([{ file, source }], new Set(['check-links', 'verify']))

describe('verifyAgentGuidance', () => {
  it('集約コマンドと改行継続も照合し、未定義タスクを拒否する', () => {
    expect(verify('mise run -c check-links ::: verify')).toEqual([])
    expect(verify('mise run -c check-links ::: \\\n  missing-task')).toEqual([
      { file, message: 'calls an undeclared mise task: missing-task' },
    ])
  })

  it('インラインコードの閉じ記号をタスク名に含めず、未定義タスクを拒否する', () => {
    expect(verify('`mise run missing-task` を実行する。')).toEqual([
      { file, message: 'calls an undeclared mise task: missing-task' },
    ])
  })

  it('タスク名の位置を示すだけの表記は、タスクの呼び出しに数えない', () => {
    expect(verify('`mise run <task>` で実行する。')).toEqual([])
  })
})
