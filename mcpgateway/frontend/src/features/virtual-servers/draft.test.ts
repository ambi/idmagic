import { expect, test } from 'bun:test'
import type { Upstream } from '../../api'
import { cannotCombine, toMemberDraft, toMembers } from './draft'

const t = (en: string) => en
const server = (path: string, change: Partial<Upstream> = {}): Upstream => ({
  path,
  upstream: `https://${path}.example.com`,
  scopes: [],
  ...change,
})
const docs = server('docs', { tools: { read: {} } })
const aggregation = {
  path: 'all',
  members: [{ upstream_path: 'docs', tools: ['write'] }, { upstream_path: 'orders' }],
}

test('変えずに保存すると、同じ一覧になる', () => {
  const drafts = [docs, server('orders'), server('other')].map((one) =>
    toMemberDraft(one, aggregation),
  )
  expect(drafts[0]?.known).toEqual(['read', 'write'])
  expect(toMembers(drafts, t)).toEqual(aggregation.members)
})

test('MCP サーバーかツールを選ばなければ拒む', () => {
  const draft = toMemberDraft(docs)
  expect(() => toMembers([draft], t)).toThrow('Choose at least one MCP server.')
  expect(() => toMembers([{ ...draft, included: true, range: 'some' }], t)).toThrow(
    'Choose the tools of “docs”.',
  )
})

test('承認かトークンの交換を使う MCP サーバーは、まとめられない', () => {
  expect(cannotCombine(docs)).toBe(false)
  expect(cannotCombine(server('a', { downstream_resource: 'https://b.example.com' }))).toBe(true)
  expect(cannotCombine(server('a', { tools: { read: { require_approval: true } } }))).toBe(true)
  expect(cannotCombine(server('a', { tools: { read: { require_approval_when: 'true' } } }))).toBe(
    true,
  )
})
