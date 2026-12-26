import { expect, test } from 'bun:test'
import { keepSelected, readOpenAPI } from './openapi'

const t = (en: string) => en
const document = (server: string, title = 'Orders API (v2)') =>
  JSON.stringify({
    info: { title },
    servers: [{ url: server }],
    paths: {
      '/orders': {
        get: { operationId: 'orders.list', summary: 'List orders' },
        post: { operationId: 'orders.create' },
        head: { operationId: 'orders.head' },
        delete: { summary: 'no operationId' },
      },
      '/empty': null,
    },
  })

test('operationId を持つ操作を、使えるツール名と説明にする', () => {
  expect(readOpenAPI(document('https://api.example.com'), t)).toEqual({
    name: 'orders-api-v2',
    baseURL: 'https://api.example.com',
    operations: [
      {
        operation_id: 'orders.list',
        name: 'orders_list',
        description: 'List orders',
        endpoint: 'GET /orders',
        selected: false,
      },
      {
        operation_id: 'orders.create',
        name: 'orders_create',
        description: 'orders.create',
        endpoint: 'POST /orders',
        selected: false,
      },
    ],
  })
})

test.each(['/v1', 'http://api.example.com', 'https://{region}.example.com'])(
  'そのまま使えないサーバーの URL %s は、管理者に決めさせる',
  (server) => {
    expect(readOpenAPI(document(server), t).baseURL).toBe('')
  },
)

test('JSON でない文書と、操作のない文書を理由とともに拒む', () => {
  expect(() => readOpenAPI('openapi: 3.1.0', t)).toThrow('Choose an OpenAPI document in JSON.')
  for (const text of ['null', '{}', '{"paths":{"/a":{"get":{}}}}'])
    expect(() => readOpenAPI(text, t)).toThrow('The document has no operation with an operationId.')
})

test('文書を差し替えても、選んだ操作の名前と説明を残す', () => {
  const { operations } = readOpenAPI(document('/'), t)
  const kept = keepSelected(operations, [
    { operation_id: 'orders.list', name: 'find', description: 'Find', selected: true },
    { operation_id: 'orders.create', name: 'ignored', description: 'Ignored', selected: false },
    { operation_id: 'orders.gone', name: 'gone', description: 'Gone', selected: true },
  ])
  expect(kept.map(({ name, selected, endpoint }) => [name, selected, endpoint])).toEqual([
    ['find', true, 'GET /orders'],
    ['orders_create', false, 'POST /orders'],
  ])
})
