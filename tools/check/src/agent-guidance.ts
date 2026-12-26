/** エージェント向けの指示が呼ぶ `mise` タスクの実在を確かめる。 */

import { directTasks } from './verification-tasks.ts'

export type GuidanceDocument = {
  file: string
  source: string
}

export type AgentGuidanceFinding = {
  file: string
  message: string
}

export function verifyAgentGuidance(
  documents: GuidanceDocument[],
  declaredTasks: ReadonlySet<string>,
): AgentGuidanceFinding[] {
  return documents.flatMap((document) =>
    // 同じコマンドの読み方を用い、-c、改行継続、::: の後のタスクも照合する。
    directTasks({ guidance: { run: document.source } }, 'guidance')
      .filter((task) => !declaredTasks.has(task))
      .map((task) => ({
        file: document.file,
        message: `calls an undeclared mise task: ${task}`,
      })),
  )
}
