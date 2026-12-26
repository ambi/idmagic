import { expect, test } from 'bun:test'
import { renderTypes, type TypedOpenAPIDocument } from './typescript.ts'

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
