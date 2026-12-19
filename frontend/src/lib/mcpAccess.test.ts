import { describe, expect, it } from 'bun:test'
import type { McpResourceServer, RelationTuple, ToolChanges } from '../types'
import {
  impactStage,
  MCP_OPERATION_TYPE,
  stageAssignmentChange,
  stageAssignments,
  stageTools,
} from './mcpAccess'

const server: McpResourceServer = {
  id: 's1',
  tenant_id: 't',
  name: 'Docs',
  resource: 'https://docs.example',
  scopes: [],
  state: 'active',
  created_at: '',
  updated_at: '',
  hosting: {
    upstream_url: 'https://upstream.example/mcp',
    authentication: 'token_exchange',
    gateway_rules: {
      tools: {
        read: { impact: 'none' },
        edit: { impact: 'reversible' },
        delete: { impact: 'irreversible' },
        unclassified: { require_approval: true },
      },
    },
  },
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
  //spec:covers REQ-OAUTH2-083, REQ-OAUTH2-119: 規則の変更度が段階を決め、変更度のないツールは「すべて」にだけ含まれる
  it('places each tool in the narrowest stage that covers its change level', () => {
    expect(
      ['none', 'reversible', 'irreversible', undefined].map((impact) =>
        impactStage(impact as ToolChanges | undefined),
      ),
    ).toEqual(['use_read', 'use_reversible', 'use_all', 'use_all'])
    const names = (stage: 'use_read' | 'use_reversible' | 'use_all') =>
      stageTools(server, stage).map((tool) => tool.name)
    expect(names('use_read')).toEqual(['read'])
    expect(names('use_reversible')).toEqual(['edit', 'read'])
    expect(names('use_all')).toEqual(['delete', 'edit', 'read', 'unclassified'])
  })

  //spec:covers REQ-OAUTH2-119: セルフホスト型の規則は Gateway の設定にあり、IdMagic はツールを示さない
  it('knows no tools of a self-hosted gateway', () => {
    expect(stageTools({ ...server, hosting: undefined }, 'use_all')).toEqual([])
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
