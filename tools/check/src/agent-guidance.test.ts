import { describe, expect, it } from 'bun:test'
import { verifyAgentGuidance, type GuidanceDocument } from './agent-guidance.ts'

// 文章と説明順は契約ではない。参照、コマンドと記録フィールドだけを共通にする。
const guidance: GuidanceDocument[] = [
  {
    file: 'AGENTS.md',
    source:
      'コードの変更時に docs/development/coding-style.md を読む。\ndocs/development/task-context.md に従い mise run brief -- --target tools を使う。',
  },
  {
    file: '.agents/skills/spec-change/SKILL.md',
    source:
      'spec/modules/<module>/{models,main}.tsp\ndocs/modules/<module>/features/<feature>.md\n<feature>.feature.md\ndocs/development/task-context.md\nmise run brief -- --target spec --concern contract',
  },
  {
    file: '.agents/skills/update-design/SKILL.md',
    source:
      'docs/README.md\ndocs/design/application/backend.md\ndocs/modules/<module>/README.md\ndocs/development/task-context.md\nmise run brief -- --target docs --concern boundary',
  },
]

const declaredTasks = new Set(['brief', 'check-links', 'verify'])
const agents = 'AGENTS.md'
const specChange = '.agents/skills/spec-change/SKILL.md'
const verify = (documents: GuidanceDocument[]) => verifyAgentGuidance(documents, declaredTasks)
const change = (file: string, rewrite: (source: string) => string) =>
  guidance.map((document) => ({
    ...document,
    source: document.file === file ? rewrite(document.source) : document.source,
  }))

describe('verifyAgentGuidance', () => {
  it('文書参照と実行契約を保つ言い換えと説明順の変更を受理する', () => {
    expect(verify(guidance)).toEqual([])
    expect(
      verify(
        guidance.map((document) => ({
          ...document,
          source: document.source.replace('mise run brief', 'mise run -c brief'),
        })),
      ),
    ).toEqual([])
    // 説明は別の順番にも英語にもできる。
    expect(
      verify(
        change(agents, (source) => source.replace('コードの変更時に', 'When changing code, ')),
      ),
    ).toEqual([])
  })

  it('各入口から文脈選択の一次情報源への参照が消えたら拒否する', () => {
    for (const document of guidance) {
      expect(
        verify(
          change(document.file, (source) => source.replace('docs/development/task-context.md', '')),
        ),
      ).toContainEqual({
        file: document.file,
        message: 'is missing required marker: docs/development/task-context.md',
      })
    }
  })

  it('コードを変更する入口からコーディング規約への参照が消えたら拒否する', () => {
    expect(
      verify(change(agents, (source) => source.replace('docs/development/coding-style.md', ''))),
    ).toContainEqual({
      file: agents,
      message: 'is missing required marker: docs/development/coding-style.md',
    })
  })

  it('必須の文書と実行オプションの欠落を拒否する', () => {
    for (const [file, markers] of [
      [agents, ['--target']],
      [
        specChange,
        [
          'spec/modules/<module>/{models,main}.tsp',
          'docs/modules/<module>/features/<feature>.md',
          '<feature>.feature.md',
          '--concern contract',
        ],
      ],
      [
        '.agents/skills/update-design/SKILL.md',
        [
          'docs/README.md',
          'docs/design/application/backend.md',
          'docs/modules/<module>/README.md',
          '--concern boundary',
        ],
      ],
    ] as const) {
      for (const marker of markers) {
        expect(verify(change(file, (source) => source.replace(marker, '')))).toContainEqual({
          file,
          message: `is missing required marker: ${marker}`,
        })
      }
    }
  })

  it('必須の手順ファイル全体が欠落していても拒否する', () => {
    expect(verify(guidance.filter((document) => document.file !== specChange))).toContainEqual({
      file: specChange,
      message: 'is missing required marker: --concern contract',
    })
  })

  it('各入口から brief の呼び出しが消えたら拒否する', () => {
    for (const document of guidance) {
      expect(
        verify(
          change(document.file, (source) => source.replace('mise run brief', 'mise run verify')),
        ),
      ).toContainEqual({ file: document.file, message: 'is missing required mise task: brief' })
    }
  })

  it('廃止した仕様形式への参照を拒否する', () => {
    expect(verify(change(specChange, (source) => `${source}\nSPECIFICATION.md`))).toEqual([
      { file: specChange, message: 'references the retired SPECIFICATION.md format' },
    ])
  })

  it('集約コマンドと改行継続も照合し、未定義タスクを拒否する', () => {
    expect(
      verify(change(agents, (source) => `${source}\nmise run -c check-links ::: verify`)),
    ).toEqual([])
    expect(
      verify(
        change(agents, (source) => `${source}\nmise run -c check-links ::: \\\n  missing-task`),
      ),
    ).toContainEqual({
      file: agents,
      message: 'calls an undeclared mise task: missing-task',
    })
  })

  it('インラインコードの閉じ記号をタスク名に含めず、未定義タスクを拒否する', () => {
    expect(
      verify(change(agents, (source) => `${source}\n\`mise run missing-task\` を実行する。`)),
    ).toContainEqual({
      file: agents,
      message: 'calls an undeclared mise task: missing-task',
    })
  })
})
