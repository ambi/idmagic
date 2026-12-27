import type { McpAssignment } from '../types'
import { describe, expect, it } from 'bun:test'
import { assignmentTuple, MCP_OPERATION_TYPE, mcpAssignments, sameRange } from './mcpAccess'

// 契約にない関係の値も渡し、直接の割当だけを読むことを確かめる。
const tuple = (patch: Partial<Record<keyof McpAssignment, unknown>> = {}) =>
  ({
    resource_type: MCP_OPERATION_TYPE,
    resource_id: 's1',
    relation: 'use',
    subject_type: 'user',
    subject_id: 'u1',
    ...patch,
  }) as McpAssignment

describe('MCP server assignments', () => {
  it('reads the direct assignments of one server with their range', () => {
    expect(
      mcpAssignments(
        [
          tuple(),
          tuple({
            subject_type: 'group',
            subject_id: 'g1',
            subject_relation: 'member',
            scopes: ['docs.read'],
          }),
          tuple({ resource_id: 'other-server' }),
          tuple({ relation: 'invoke' }),
          tuple({ subject_type: 'group', subject_id: 'g2', subject_relation: 'owner' }),
        ],
        's1',
      ),
    ).toEqual([
      { subject: { type: 'user', id: 'u1' }, range: 'all' },
      { subject: { type: 'group', id: 'g1' }, range: ['docs.read'] },
    ])
  })

  //spec:covers REQ-OAUTH2-119: 「すべて」はスコープを書かず、Group は group#member を主体にして割り当てる
  it('writes all without scopes and a group as its member set', () => {
    expect(assignmentTuple('s1', { type: 'user', id: 'u1' }, 'all')).toEqual(tuple())
    expect(assignmentTuple('s1', { type: 'group', id: 'g1' }, ['docs.read'])).toEqual(
      tuple({
        subject_type: 'group',
        subject_id: 'g1',
        subject_relation: 'member',
        scopes: ['docs.read'],
      }),
    )
  })

  it('compares ranges regardless of order', () => {
    expect(sameRange(['a', 'b'], ['b', 'a'])).toBe(true)
    expect(sameRange(['a'], 'all')).toBe(false)
    expect(sameRange(['a'], ['a', 'b'])).toBe(false)
  })
})
