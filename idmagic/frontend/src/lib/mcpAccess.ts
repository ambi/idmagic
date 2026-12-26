import type { RelationTuple } from '../types'

export const MCP_OPERATION_TYPE = 'idmagic_mcp_operation'
export const MCP_USE_RELATION = 'use'

// McpAssignmentRange は割当が許す範囲で、「すべて」か、選んだスコープである (REQ-AUTHORIZATION-016)。
export type McpAssignmentRange = 'all' | string[]

// McpSubject は接続先の割当を持てる主体である。Group は成員の集合 (group#member) として割り当て、
// 成員は判定のたびに現在の所属で決まる。WAG の発行ポリシーは "<発行元 ID>/<発行ポリシー ID>" で
// 名指し、条件に一致する外部ワークロードの集合を表す (REQ-OAUTH2-115)。
export type McpSubject = { type: 'agent' | 'user' | 'group' | 'wag_policy'; id: string }

export const WAG_POLICY_SUBJECT_TYPE = 'wag_policy'

// parseScopes は、空白かカンマで区切ったスコープの入力を分ける。
export function parseScopes(scopes: string): string[] {
  return scopes.split(/[\s,]+/).filter(Boolean)
}

// rangeCovers は、範囲が scopes のすべてを許すかを返す。
export function rangeCovers(range: McpAssignmentRange, scopes: string[]): boolean {
  return range === 'all' || scopes.every((scope) => range.includes(scope))
}

export function sameRange(a: McpAssignmentRange, b: McpAssignmentRange): boolean {
  return a === 'all' || b === 'all'
    ? a === b
    : a.length === b.length && a.every((scope) => b.includes(scope))
}

export function subjectFields(
  subject: McpSubject,
): Pick<RelationTuple, 'subject_type' | 'subject_id' | 'subject_relation'> {
  return subject.type === 'group'
    ? { subject_type: 'group', subject_id: subject.id, subject_relation: 'member' }
    : { subject_type: subject.type, subject_id: subject.id }
}

// subjectOfTuple は、割当の関係から主体を読む。Group の成員の集合以外の集合を介した主体は undefined を返す。
export function subjectOfTuple(tuple: RelationTuple): McpSubject | undefined {
  if (tuple.subject_type === 'group') {
    return tuple.subject_relation === 'member' ? { type: 'group', id: tuple.subject_id } : undefined
  }
  if (tuple.subject_relation) return undefined
  if (
    tuple.subject_type === 'user' ||
    tuple.subject_type === 'agent' ||
    tuple.subject_type === WAG_POLICY_SUBJECT_TYPE
  ) {
    return { type: tuple.subject_type, id: tuple.subject_id }
  }
  return undefined
}

export function subjectKey(subject: McpSubject): string {
  return `${subject.type}:${subject.id}`
}

export type McpAssignment = { subject: McpSubject; range: McpAssignmentRange }

// mcpAssignments は、接続先に直接付けた割当を返す。割当は主体ごとに一件である。
export function mcpAssignments(tuples: RelationTuple[], serverID: string): McpAssignment[] {
  return tuples.flatMap((tuple) => {
    if (
      tuple.resource_type !== MCP_OPERATION_TYPE ||
      tuple.resource_id !== serverID ||
      tuple.relation !== MCP_USE_RELATION
    ) {
      return []
    }
    const subject = subjectOfTuple(tuple)
    return subject ? [{ subject, range: tuple.scopes ?? 'all' }] : []
  })
}

export function assignmentTuple(
  serverID: string,
  subject: McpSubject,
  range: McpAssignmentRange,
): RelationTuple {
  return {
    resource_type: MCP_OPERATION_TYPE,
    resource_id: serverID,
    relation: MCP_USE_RELATION,
    ...subjectFields(subject),
    ...(range === 'all' ? {} : { scopes: range }),
  }
}
