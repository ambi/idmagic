import { expect, test } from 'bun:test'
import type { Features, Settings, Upstream } from '../../api'
import { newPolicy, placeServer, toDraft, toServer } from './draft'

const t = (en: string) => en
const all: Features = { audience: true, approval: true, agent: true, downstream: true }

const mcp: Upstream = {
  path: 'docs',
  upstream: 'https://mcp.example.com/mcp',
  scopes: ['docs.read', 'docs.write'],
  audience: 'urn:docs',
  connector_id: 'connector',
  downstream_resource: 'https://downstream.example.com',
  tools: {
    read: { scopes: ['docs.read'] },
    write: {
      scopes: ['docs.write'],
      deny_when: 'arguments.id == "handbook"',
      require_approval: true,
      require_approval_when: 'arguments.amount > 10',
      limits: [
        { by: ['user', 'agent'], max_requests: 5, window_seconds: 60 },
        { max_requests: 100, window_seconds: 3600 },
      ],
    },
  },
}
const rest: Upstream = {
  path: 'orders',
  upstream: 'https://api.example.com',
  scopes: [],
  connector_id: 'connector',
  rest: {
    openapi: '{}',
    tools: [{ operation_id: 'orders.list', name: 'list', description: 'List' }],
  },
}

test('変えずに保存した MCP サーバーと REST API は、同じ設定になる', () => {
  expect(toServer(toDraft(mcp), all, t)).toEqual(mcp)
  expect(toServer(toDraft(rest), all, t)).toEqual(rest)
})

test('IdP で使えない承認とエージェントの条件を落とす', () => {
  const none: Features = { audience: false, approval: false, agent: false, downstream: false }
  expect(toServer(toDraft(mcp), none, t).tools?.write).toEqual({
    scopes: ['docs.write'],
    deny_when: 'arguments.id == "handbook"',
    limits: [
      { by: ['user'], max_requests: 5, window_seconds: 60 },
      { max_requests: 100, window_seconds: 3600 },
    ],
  })
})

test('何も決めていないポリシーと、消したスコープを保存しない', () => {
  const draft = { ...toDraft(mcp), scopes: 'docs.write' }
  draft.policies = [...draft.policies, newPolicy({ name: 'list' })]
  expect(Object.keys(toServer(draft, all, t).tools ?? {})).toEqual(['write'])
})

test('MCP サーバーに切り替えると、REST API の操作を保存しない', () => {
  expect(toServer({ ...toDraft(rest), kind: 'mcp' }, all, t)).not.toHaveProperty('rest')
})

test('REST API に足りない値を理由とともに拒む', () => {
  const draft = toDraft(rest)
  const saving = (change: Partial<typeof draft>) => () => toServer({ ...draft, ...change }, all, t)
  expect(saving({ openapi: ' ' })).toThrow('Choose an OpenAPI file.')
  expect(saving({ operations: [] })).toThrow('Choose at least one operation.')
  const credentials = 'either an OAuth client or an audience after token exchange'
  expect(saving({ connectorID: '' })).toThrow(credentials)
  expect(saving({ downstreamResource: 'https://a.example.com' })).toThrow(credentials)
  expect(saving({ connectorID: '', downstreamResource: 'https://a.example.com' })).not.toThrow()
})

test('名前を変えると、仮想 MCP サーバーの参照も変える', () => {
  const settings: Settings = {
    upstreams: [mcp, rest],
    aggregations: [
      {
        path: 'all',
        members: [{ upstream_path: 'docs', tools: ['read'] }, { upstream_path: 'orders' }],
      },
    ],
  }
  const next = { ...mcp, path: 'handbook' }
  expect(placeServer(settings, mcp, next)).toEqual({
    upstreams: [next, rest],
    aggregations: [
      {
        path: 'all',
        members: [{ upstream_path: 'handbook', tools: ['read'] }, { upstream_path: 'orders' }],
      },
    ],
  })
  expect(placeServer(settings, undefined, next).upstreams).toEqual([mcp, rest, next])
})
