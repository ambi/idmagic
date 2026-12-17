import { describe, expect, it } from 'bun:test'
import type { McpResourceServer, RelationTuple, ResourceAccessRule } from '../types'
import {
  MCP_OPERATION_TYPE,
  stageAssignmentChange,
  stageAssignments,
  stageTools,
  toolStage,
  type ToolRule,
} from './mcpAccess'

const tool = (name: string, changes?: 'none' | 'reversible' | 'irreversible'): ToolRule => ({
  resource_type: MCP_OPERATION_TYPE,
  relation: 'invoke',
  scopes: ['read'],
  tool: {
    name,
    display_name: name,
    ...(changes ? { impact: { changes, personal_data: false } } : {}),
  },
})

const server: McpResourceServer = {
  id: 's1',
  tenant_id: 't',
  name: 'Docs',
  resource: 'https://docs.example',
  scopes: ['read'],
  state: 'active',
  created_at: '',
  updated_at: '',
  access_rules: [
    tool('read', 'none'),
    tool('edit', 'reversible'),
    tool('delete', 'irreversible'),
    tool('unclassified'),
    { resource_type: 'document', relation: 'viewer', scopes: ['read'] } as ResourceAccessRule,
  ],
}

const tuple = (
  relation: string,
  subject: Partial<RelationTuple> = {},
  resourceID = 's1',
): RelationTuple => ({
  resource_type: MCP_OPERATION_TYPE,
  resource_id: resourceID,
  relation,
  subject_type: 'user',
  subject_id: 'u1',
  ...subject,
})

describe('stages', () => {
  //spec:covers REQ-OAUTH2-083: ツールの変更度が段階を決め、変更度のないツールは「すべて」にだけ含まれる
  it('places each tool in the narrowest stage that covers its change level', () => {
    expect(
      server.access_rules!.filter((rule) => rule.tool).map((rule) => toolStage(rule as ToolRule)),
    ).toEqual(['use_read', 'use_reversible', 'use_all', 'use_all'])
    const names = (stage: 'use_read' | 'use_reversible' | 'use_all') =>
      stageTools(server, stage).map((rule) => rule.tool.name)
    expect(names('use_read')).toEqual(['read'])
    expect(names('use_reversible')).toEqual(['read', 'edit'])
    expect(names('use_all')).toEqual(['read', 'edit', 'delete', 'unclassified'])
  })
})

describe('stage assignments', () => {
  it('groups direct assignments by subject and keeps the widest stage', () => {
    const tuples = [
      tuple('use_read'),
      tuple('use_all'),
      tuple('use_reversible', {
        subject_type: 'group',
        subject_id: 'g1',
        subject_relation: 'member',
      }),
      tuple('use_read', { subject_type: 'agent', subject_id: 'a1' }),
      tuple('use_read', {}, 'other-server'),
      tuple('invoke'),
      tuple('use_read', { subject_type: 'group', subject_id: 'g2', subject_relation: 'owner' }),
    ]
    expect(stageAssignments(tuples, 's1')).toEqual([
      { subject: { type: 'user', id: 'u1' }, stage: 'use_all' },
      { subject: { type: 'group', id: 'g1' }, stage: 'use_reversible' },
      { subject: { type: 'agent', id: 'a1' }, stage: 'use_read' },
    ])
  })

  //spec:covers REQ-OAUTH2-119: 段階の変更は旧い段階の削除と新しい段階の追加を一つの差分にし、取消はすべての段階を消す
  it('replaces the stages of one subject in a single change', () => {
    const tuples = [tuple('use_read'), tuple('use_all'), tuple('use_read', { subject_id: 'u2' })]
    const user = { type: 'user' as const, id: 'u1' }
    expect(stageAssignmentChange(tuples, 's1', user, 'use_reversible')).toEqual({
      writes: [tuple('use_reversible')],
      deletes: [tuple('use_read'), tuple('use_all')],
    })
    expect(stageAssignmentChange(tuples, 's1', user, 'use_all')).toEqual({
      writes: [],
      deletes: [tuple('use_read')],
    })
    expect(stageAssignmentChange(tuples, 's1', user, null)).toEqual({
      writes: [],
      deletes: [tuple('use_read'), tuple('use_all')],
    })
  })

  //spec:covers REQ-OAUTH2-119: Group は group#member を主体にして割り当てる
  it('writes a group as its member set', () => {
    expect(stageAssignmentChange([], 's1', { type: 'group', id: 'g1' }, 'use_read').writes).toEqual(
      [tuple('use_read', { subject_type: 'group', subject_id: 'g1', subject_relation: 'member' })],
    )
  })
})
