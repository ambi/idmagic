import { expect, test } from 'bun:test'
import {
  renderModels,
  renderOperations,
  renderTypes,
  type TypedOpenAPIDocument,
} from './typescript.ts'

const reference = { $ref: '#/components/schemas/Contract.Item' }
const document: TypedOpenAPIDocument = {
  paths: {
    '/t/{tenant}/api/items/{id}': {
      put: {
        parameters: [
          { name: 'tenant', in: 'path', schema: { type: 'string' } },
          { name: 'id', in: 'path', schema: { type: 'string' } },
          { name: 'Origin', in: 'header', schema: { type: 'string' } },
        ],
        requestBody: { content: { 'application/json': { schema: reference } } },
        responses: { 200: { content: { 'application/json': { schema: reference } } }, 404: {} },
      },
      delete: { responses: { 204: {} } },
    },
  },
  components: {
    schemas: {
      'Contract.State': { type: 'string', enum: ['on', "it's off"] },
      'Contract.Item': {
        type: 'object',
        required: ['states', 'used'],
        properties: {
          states: { type: 'array', items: { $ref: '#/components/schemas/Contract.State' } },
          used: { anyOf: [{ type: 'string' }, { type: 'null' }] },
          counts: { type: 'object', additionalProperties: { type: 'integer' } },
        },
      },
    },
  },
}

test('モデルと操作の型を、必須と省略を区別して作る', () => {
  const source = renderTypes(document, '/t/{tenant}/api/')
  expect(source).toContain(`export type State = 'on' | 'it\\'s off'\n`)
  expect(source).toContain(
    'export type Item = {\n  states: Array<State>\n  used: string | null\n  counts?: Record<string, number>\n}\n',
  )
  expect(source).toContain(
    "  'PUT items/{id}': {\n    params: { id: string }\n    body: Item\n    response: Item\n  }\n",
  )
  expect(source).toContain("  'DELETE items/{id}': {\n    response: undefined\n  }\n")
})

test('表せない形と、接頭辞の外の経路と、重なる名前を拒否する', () => {
  const only = (schema: object): TypedOpenAPIDocument => ({
    components: { schemas: { A: schema } },
  })
  expect(() => renderTypes(only({ oneOf: [] }), '/')).toThrow('unsupported schema')
  expect(() => renderTypes(document, '/other/')).toThrow('is outside /other/')
  expect(() =>
    renderTypes(
      { components: { schemas: { 'A.X': { type: 'string' }, 'B.X': { type: 'string' } } } },
      '/',
    ),
  ).toThrow('two schemas are named X')
})

test('対象の経路の要求と成功の応答がたどる型だけを作る', () => {
  const object = (properties: object) => ({ type: 'object', properties })
  const json = (name: string) => ({
    content: { 'application/json': { schema: { $ref: `#/components/schemas/${name}` } } },
  })
  const source = renderModels(
    {
      paths: {
        '/api/items': {
          post: {
            requestBody: json('A.Input'),
            responses: { 200: json('A.Item'), 400: json('A.Problem') },
          },
        },
        '/token': { post: { responses: { 200: json('A.Token') } } },
      },
      components: {
        schemas: {
          'A.Input': object({ value: { description: '任意の JSON の値' } }),
          'A.Item': {
            type: 'object',
            allOf: [{ $ref: '#/components/schemas/A.Base' }],
            properties: { next: { $ref: '#/components/schemas/A.Item' } },
          },
          'A.Base': object({ labels: { type: 'object', additionalProperties: {} } }),
          'A.Problem': object({}),
          'A.Token': object({}),
        },
      },
    } as TypedOpenAPIDocument,
    (path) => path.startsWith('/api/'),
  )
  expect(source).toContain('export type Input = {\n  value?: unknown\n}\n')
  expect(source).toContain('export type Item = Base & {\n  next?: Item\n}\n')
  expect(source).toContain('export type Base = {\n  labels?: Record<string, unknown>\n}\n')
  expect(source).not.toContain('Problem')
  expect(source).not.toContain('Token')
})

test('要求に使う型では、デフォルト値のある項目を省ける', () => {
  const settings = {
    type: 'object',
    required: ['name', 'enabled'],
    properties: { name: { type: 'string' }, enabled: { type: 'boolean', default: true } },
  }
  const body = (name: string) => ({
    content: { 'application/json': { schema: { $ref: `#/components/schemas/${name}` } } },
  })
  const source = renderModels(
    {
      paths: {
        '/a': { put: { requestBody: body('A.Input'), responses: { 200: body('A.Output') } } },
      },
      components: { schemas: { 'A.Input': settings, 'A.Output': settings } },
    },
    () => true,
  )
  expect(source).toContain('export type Input = {\n  name: string\n  enabled?: boolean\n}\n')
  expect(source).toContain('export type Output = {\n  name: string\n  enabled: boolean\n}\n')
})

test('固定の項目と任意の項目を併せ持つ形と、対象の経路がない指定を拒否する', () => {
  const mixed = {
    type: 'object',
    properties: { id: { type: 'string' } },
    additionalProperties: { type: 'string' },
  }
  expect(() => renderTypes({ components: { schemas: { A: mixed } } }, '/')).toThrow(
    'unsupported schema',
  )
  expect(() => renderModels(document, () => false)).toThrow('no operation')
})

test('選んだ操作の、経路と検索の値、本文、条件付き更新とページ分割の有無を型にする', () => {
  const string = { type: 'string' }
  const paged: TypedOpenAPIDocument = {
    paths: {
      '/api/items': {
        get: {
          parameters: [
            { name: 'cursor', in: 'query', schema: string },
            { name: 'kind', in: 'query', required: true, schema: string },
          ],
          responses: {
            200: {
              headers: { 'Pagination-Total-Items': {} },
              content: { 'application/json': { schema: reference } },
            },
          },
        },
        post: { responses: { 204: {} } },
      },
      '/api/items/{id}': {
        patch: {
          parameters: [
            { $ref: '#/components/parameters/Contract.IfMatchHeaders' },
            { name: 'id', in: 'path', required: true, schema: string },
          ],
          requestBody: { content: { 'application/json': { schema: reference } } },
          responses: { 200: { content: { 'application/json': { schema: reference } } } },
        },
      },
    },
    components: {
      ...document.components,
      parameters: { 'Contract.IfMatchHeaders': { name: 'If-Match', in: 'header', schema: string } },
    },
  }
  const source = renderOperations(paged, ['GET /api/items', 'PATCH /api/items/{id}'])
  expect(source).toContain(
    "  'GET /api/items': {\n    query: { cursor?: string; kind: string }\n    response: Item\n    paged: true\n  }\n",
  )
  expect(source).toContain(
    "  'PATCH /api/items/{id}': {\n    params: { id: string }\n    body: Item\n    response: Item\n    conditional: true\n  }\n",
  )
  expect(source).not.toContain('POST')
  expect(() => renderOperations(paged, ['DELETE /api/items'])).toThrow(
    'DELETE /api/items is not declared',
  )
  expect(() =>
    renderOperations({ ...paged, components: document.components }, ['PATCH /api/items/{id}']),
  ).toThrow('Contract.IfMatchHeaders is not declared')
})
