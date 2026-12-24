import type { McpResourceServer, RelationTuple, ToolChanges } from '../types'

export const MCP_OPERATION_TYPE = 'idmagic_mcp_operation'

// McpStage は接続先の割当の段階である。段階は累積で、広い段階は狭い段階のツールをすべて含む
// (REQ-AUTHORIZATION-016、REQ-OAUTH2-083)。
export type McpStage = 'use_read' | 'use_reversible' | 'use_all'

// MCP_STAGES は狭い段階から広い段階への順である。
export const MCP_STAGES: McpStage[] = ['use_read', 'use_reversible', 'use_all']

// McpSubject は接続先の割当を持てる主体である。Group は成員の集合 (group#member) として割り当て、
// 成員は判定のたびに現在の所属で決まる。WAG の発行ポリシーは "<発行元 ID>/<発行ポリシー ID>" で
// 名指し、条件に一致する外部ワークロードの集合を表す (REQ-OAUTH2-115)。
export type McpSubject = { type: 'agent' | 'user' | 'group' | 'wag_policy'; id: string }

export const WAG_POLICY_SUBJECT_TYPE = 'wag_policy'

// MCP_TIER_SCOPES は段階ごとにトークンへ載る段階のスコープである。上位の段階は下位のスコープも載せる (REQ-OAUTH2-124)。
export const MCP_TIER_SCOPES: Record<McpStage, string[]> = {
  use_read: ['mcp.read'],
  use_reversible: ['mcp.read', 'mcp.write'],
  use_all: ['mcp.read', 'mcp.write', 'mcp.destructive'],
}

// parseScopes は、空白かカンマで区切ったスコープの入力を分ける。
export function parseScopes(scopes: string): string[] {
  return scopes.split(/[\s,]+/).filter(Boolean)
}

// isTierScope は、割当からトークンへ載る段階のスコープかを返す。登録のスコープには入れられない (REQ-OAUTH2-064)。
export function isTierScope(scope: string): boolean {
  return MCP_TIER_SCOPES.use_all.includes(scope)
}

// stageScope は、段階が含む最も広いツールに要る段階のスコープである。
export function stageScope(stage: McpStage): string {
  return MCP_TIER_SCOPES[stage][MCP_TIER_SCOPES[stage].length - 1]
}

// GatewayTool は Gateway の規則が持つツールと変更度である。
export type GatewayTool = { name: string; impact?: ToolChanges }

// gatewayTools は、マネージド型の規則が持つツールを名前の順に返す。セルフホスト型の規則は Gateway の設定にあり、
// IdMagic はツールを知らないので空を返す (REQ-OAUTH2-119)。
export function gatewayTools(server: McpResourceServer): GatewayTool[] {
  return Object.entries(server.hosting?.gateway_rules?.tools ?? {})
    .map(([name, rule]) => ({ name, impact: rule.impact }))
    .sort((a, b) => a.name.localeCompare(b.name))
}

// impactStage は、変更度のツールを含む最も狭い段階を返す。変更度のないツールは「すべて」にだけ含む。
export function impactStage(impact: ToolChanges | undefined): McpStage {
  switch (impact) {
    case 'none':
      return 'use_read'
    case 'reversible':
      return 'use_reversible'
    default:
      return 'use_all'
  }
}

// stageCovers は、段階 stage が段階 required のツールを含むかを返す。
export function stageCovers(stage: McpStage, required: McpStage): boolean {
  return MCP_STAGES.indexOf(stage) >= MCP_STAGES.indexOf(required)
}

// stageTools は、マネージド型の規則のツールのうち段階が含むものを返す。
export function stageTools(server: McpResourceServer, stage: McpStage): GatewayTool[] {
  return gatewayTools(server).filter((tool) => stageCovers(stage, impactStage(tool.impact)))
}

export function isMcpStage(relation: string): relation is McpStage {
  return (MCP_STAGES as string[]).includes(relation)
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

function stageTuplesOf(
  tuples: RelationTuple[],
  serverID: string,
): { tuple: RelationTuple; subject: McpSubject; stage: McpStage }[] {
  return tuples.flatMap((tuple) => {
    if (
      tuple.resource_type !== MCP_OPERATION_TYPE ||
      tuple.resource_id !== serverID ||
      !isMcpStage(tuple.relation)
    ) {
      return []
    }
    const subject = subjectOfTuple(tuple)
    return subject ? [{ tuple, subject, stage: tuple.relation }] : []
  })
}

// StageAssignment は主体のこの接続先への割当である。stage は直接付けた最も広い段階である。
export type StageAssignment = { subject: McpSubject; stage: McpStage }

// stageAssignments は、接続先に直接付けた割当を主体ごとにまとめる。
export function stageAssignments(tuples: RelationTuple[], serverID: string): StageAssignment[] {
  const bySubject = new Map<string, StageAssignment>()
  for (const { subject, stage } of stageTuplesOf(tuples, serverID)) {
    const key = subjectKey(subject)
    const current = bySubject.get(key)
    if (!current || stageCovers(stage, current.stage)) bySubject.set(key, { subject, stage })
  }
  return [...bySubject.values()]
}

// stageAssignmentChange は、主体のこの接続先への割当を next の段階だけにする差分を返す。
// next が null なら、すべての段階の割当を消す (REQ-OAUTH2-119)。
export function stageAssignmentChange(
  tuples: RelationTuple[],
  serverID: string,
  subject: McpSubject,
  next: McpStage | null,
): { writes: RelationTuple[]; deletes: RelationTuple[] } {
  const key = subjectKey(subject)
  const own = stageTuplesOf(tuples, serverID).filter((item) => subjectKey(item.subject) === key)
  const deletes = own.filter((item) => item.stage !== next).map((item) => item.tuple)
  const writes =
    next && !own.some((item) => item.stage === next)
      ? [
          {
            resource_type: MCP_OPERATION_TYPE,
            resource_id: serverID,
            relation: next,
            ...subjectFields(subject),
          },
        ]
      : []
  return { writes, deletes }
}
