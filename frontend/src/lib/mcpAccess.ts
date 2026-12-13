import type { McpResourceServer, RelationTuple } from '../types'

export const MCP_OPERATION_TYPE = 'idmagic_mcp_operation'

// McpSubject は操作の割当を持てる主体である。Group は成員の集合 (group#member) として割り当て、
// 成員は判定のたびに現在の所属で決まる (REQ-AUTHORIZATION-016)。WAG の発行ポリシーは
// "<発行元 ID>/<発行ポリシー ID>" で名指し、条件に一致する外部ワークロードの集合を表す (REQ-OAUTH2-115)。
export type McpSubject = { type: 'agent' | 'user' | 'group' | 'wag_policy'; id: string }

export const WAG_POLICY_SUBJECT_TYPE = 'wag_policy'

export function subjectFields(
  subject: McpSubject,
): Pick<RelationTuple, 'subject_type' | 'subject_id' | 'subject_relation'> {
  return subject.type === 'group'
    ? { subject_type: 'group', subject_id: subject.id, subject_relation: 'member' }
    : { subject_type: subject.type, subject_id: subject.id }
}

// isSubjectTuple は、関係の主体がこの主体そのものかを返す。Group 以外の集合を介した主体は含めない。
export function isSubjectTuple(tuple: RelationTuple, subject: McpSubject): boolean {
  const expected = subject.type === 'group' ? 'member' : ''
  return (
    tuple.subject_type === subject.type &&
    tuple.subject_id === subject.id &&
    (tuple.subject_relation ?? '') === expected
  )
}

// subjectOfTuple は、利用者、Group と WAG 発行ポリシーの割当の関係から主体を読む。それ以外は undefined を返す。
export function subjectOfTuple(tuple: RelationTuple): McpSubject | undefined {
  if (
    (tuple.subject_type === 'user' || tuple.subject_type === WAG_POLICY_SUBJECT_TYPE) &&
    !tuple.subject_relation
  ) {
    return { type: tuple.subject_type, id: tuple.subject_id }
  }
  if (tuple.subject_type === 'group' && tuple.subject_relation === 'member') {
    return { type: 'group', id: tuple.subject_id }
  }
  return undefined
}

export function operationResourceID(server: McpResourceServer, toolName: string) {
  return (
    server.access_rules?.find((rule) => rule.tool?.name === toolName)?.tool
      ?.assignment_resource_id ?? ''
  )
}

// assignedOperationIDs は、Agent 自身へ直接付いた操作の割当 (invoke) の資源 ID を返す。
// 集合を介した割当 (subject_relation 付き) と対象の範囲 (op/target など) は含めない。
export function assignedOperationIDs(tuples: RelationTuple[], agentID: string): Set<string> {
  const agent: McpSubject = { type: 'agent', id: agentID }
  return new Set(
    tuples
      .filter(
        (tuple) =>
          tuple.resource_type === MCP_OPERATION_TYPE &&
          tuple.relation === 'invoke' &&
          isSubjectTuple(tuple, agent),
      )
      .map((tuple) => tuple.resource_id),
  )
}

export function operationTuple(
  server: McpResourceServer,
  toolName: string,
  agentID: string,
): RelationTuple {
  return {
    resource_type: MCP_OPERATION_TYPE,
    resource_id: operationResourceID(server, toolName),
    relation: 'invoke',
    subject_type: 'agent',
    subject_id: agentID,
  }
}
