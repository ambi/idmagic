import { describe, expect, it } from 'bun:test'
import { verifyAgentGuidance, type GuidanceDocument } from './agent-guidance.ts'

// 文章と説明順は契約ではない。参照、コマンドと記録フィールドだけを共通にする。
const agents = 'AGENTS.md'
const guidance: GuidanceDocument[] = [
  {
    file: agents,
    source:
      'コードの変更時に docs/development/coding-style.md を読む。\ndocs/development/task-context.md に従い mise run brief -- --target tools を使う。',
  },
]

const declaredTasks = new Set(['brief', 'check-links', 'verify'])
const verify = (documents: GuidanceDocument[]) => verifyAgentGuidance(documents, declaredTasks)
const change = (rewrite: (source: string) => string) =>
  guidance.map((document) => ({ ...document, source: rewrite(document.source) }))

describe('verifyAgentGuidance', () => {
  it('文書参照と実行契約を保つ言い換えと説明順の変更を受理する', () => {
    expect(verify(guidance)).toEqual([])
    expect(
      verify(change((source) => source.replace('mise run brief', 'mise run -c brief'))),
    ).toEqual([])
    // 説明は別の順番にも英語にもできる。
    expect(
      verify(change((source) => source.replace('コードの変更時に', 'When changing code, '))),
    ).toEqual([])
  })

  it('必須の参照と実行オプションの欠落を拒否する', () => {
    for (const marker of [
      'docs/development/coding-style.md',
      'docs/development/task-context.md',
      '--target',
    ]) {
      expect(verify(change((source) => source.replace(marker, '')))).toContainEqual({
        file: agents,
        message: `is missing required marker: ${marker}`,
      })
    }
  })

  it('指示ファイル全体が欠落していても拒否する', () => {
    expect(verify([])).toContainEqual({
      file: agents,
      message: 'is missing required marker: docs/development/task-context.md',
    })
  })

  it('brief の呼び出しが消えたら拒否する', () => {
    expect(
      verify(change((source) => source.replace('mise run brief', 'mise run verify'))),
    ).toContainEqual({ file: agents, message: 'is missing required mise task: brief' })
  })

  it('廃止した仕様形式への参照を拒否する', () => {
    expect(verify(change((source) => `${source}\nSPECIFICATION.md`))).toEqual([
      { file: agents, message: 'references the retired SPECIFICATION.md format' },
    ])
  })

  it('集約コマンドと改行継続も照合し、未定義タスクを拒否する', () => {
    expect(verify(change((source) => `${source}\nmise run -c check-links ::: verify`))).toEqual([])
    expect(
      verify(change((source) => `${source}\nmise run -c check-links ::: \\\n  missing-task`)),
    ).toContainEqual({ file: agents, message: 'calls an undeclared mise task: missing-task' })
  })

  it('インラインコードの閉じ記号をタスク名に含めず、未定義タスクを拒否する', () => {
    expect(
      verify(change((source) => `${source}\n\`mise run missing-task\` を実行する。`)),
    ).toContainEqual({ file: agents, message: 'calls an undeclared mise task: missing-task' })
  })
})
