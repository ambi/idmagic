import { useRef, useState } from 'react'
import { writeRelationTuples } from '../../api'
import {
  type McpStage,
  type McpSubject,
  stageAssignmentChange,
  stageAssignments,
} from '../../lib/mcpAccess'
import type { RelationTuple } from '../../types'

// useStageAssignments は、画面が持つ割当と、一つの差分として書く操作をまとめる (REQ-OAUTH2-119)。
// 追加、段階の変更、取消は、主体の旧い段階の削除と新しい段階の追加を一度に書き、即時に効く。
export function useStageAssignments(csrfToken: string, initial: RelationTuple[]) {
  const [tuples, setTuples] = useState(initial)
  const [busy, setBusy] = useState(false)
  const running = useRef(false)

  // apply は next の段階だけを残す。next が null なら割当をすべて消す。書けなければ false を返す。
  async function apply(serverID: string, subject: McpSubject, next: McpStage | null) {
    if (running.current) return false
    running.current = true
    setBusy(true)
    try {
      const change = stageAssignmentChange(tuples, serverID, subject, next)
      await writeRelationTuples(csrfToken, change)
      setTuples((current) => [
        ...current.filter((tuple) => !change.deletes.includes(tuple)),
        ...change.writes,
      ])
      return true
    } catch {
      return false
    } finally {
      running.current = false
      setBusy(false)
    }
  }

  return { busy, apply, assignmentsOf: (serverID: string) => stageAssignments(tuples, serverID) }
}
