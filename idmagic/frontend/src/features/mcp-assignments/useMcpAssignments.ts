import { useRef, useState } from 'react'
import { writeRelationTuples } from '../../api'
import {
  assignmentTuple,
  mcpAssignments,
  type McpAssignmentRange,
  type McpSubject,
  subjectKey,
  subjectOfTuple,
} from '../../lib/mcpAccess'
import type { RelationTuple } from '../../types'

// useMcpAssignments は、画面が持つ割当と、一つの差分として書く操作をまとめる (REQ-OAUTH2-119)。
export function useMcpAssignments(csrfToken: string, initial: RelationTuple[]) {
  const [tuples, setTuples] = useState(initial)
  const [busy, setBusy] = useState(false)
  const running = useRef(false)

  // apply は主体の割当の範囲を next に置き換える。next が null なら割当を消す。書けなければ false を返す。
  async function apply(serverID: string, subject: McpSubject, next: McpAssignmentRange | null) {
    if (running.current) return false
    running.current = true
    setBusy(true)
    try {
      const tuple = assignmentTuple(serverID, subject, next ?? 'all')
      await writeRelationTuples(
        csrfToken,
        next === null ? { deletes: [tuple] } : { writes: [tuple] },
      )
      const key = subjectKey(subject)
      setTuples((current) => [
        ...current.filter((item) => {
          const owner = subjectOfTuple(item)
          return item.resource_id !== serverID || !owner || subjectKey(owner) !== key
        }),
        ...(next === null ? [] : [tuple]),
      ])
      return true
    } catch {
      return false
    } finally {
      running.current = false
      setBusy(false)
    }
  }

  return { busy, apply, assignmentsOf: (serverID: string) => mcpAssignments(tuples, serverID) }
}
