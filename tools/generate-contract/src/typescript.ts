/**
 * OpenAPI から、画面が使う TypeScript の型を作る。
 * 知らない形は推測せずに失敗させ、契約と異なる型を黙って出さない。
 */

type Schema = {
  $ref?: string
  type?: string
  enum?: unknown[]
  properties?: Record<string, Schema>
  required?: string[]
  items?: Schema
  additionalProperties?: Schema | boolean
  anyOf?: Schema[]
  allOf?: Schema[]
  default?: unknown
}

type Content = { content?: Record<string, { schema?: Schema }> }

type Operation = {
  parameters?: Array<{ name: string; in: string; schema?: Schema }>
  requestBody?: Content
  responses?: Record<string, Content>
}

export type TypedOpenAPIDocument = {
  paths?: Record<string, Record<string, Operation>>
  components?: { schemas?: Record<string, Schema> }
}

const header = (source: string): string =>
  `// Code generated from ${source} by mise run generate-contract; DO NOT EDIT.\n`

/** `pathPrefix` は呼び出し側が基底の URL に持つ部分で、操作の名前から除く。 */
export function renderTypes(document: TypedOpenAPIDocument, pathPrefix: string): string {
  const models = renderSchemas(Object.entries(document.components?.schemas ?? {}))
  const operations = Object.entries(document.paths ?? {}).flatMap(([path, methods]) => {
    if (!path.startsWith(pathPrefix)) throw new Error(`${path} is outside ${pathPrefix}`)
    return Object.entries(methods).map(([method, operation]) =>
      renderOperation(`${method.toUpperCase()} ${path.slice(pathPrefix.length)}`, operation),
    )
  })
  return `${header('spec/mcpgateway/main.tsp')}\n${models}\n/** 操作ごとの、経路の値、要求の本文、成功の応答の本文。 */\nexport type Operations = {\n${operations.join('')}}\n`
}

/** 対象の経路の操作が、要求の本文と成功の応答でたどるモデルだけの型を作る。 */
export function renderModels(
  document: TypedOpenAPIDocument,
  includesPath: (path: string) => boolean,
): string {
  const operations = Object.entries(document.paths ?? {})
    .filter(([path]) => includesPath(path))
    .flatMap(([, methods]) => Object.values(methods))
  if (operations.length === 0) throw new Error('no operation matches the requested paths')
  const schemas = document.components?.schemas ?? {}
  const requested = reachedSchemas(
    schemas,
    operations.map(({ requestBody }) => requestBody?.content),
  )
  const responded = reachedSchemas(
    schemas,
    operations.flatMap(({ responses }) =>
      Object.entries(responses ?? {}).flatMap(([status, { content }]) =>
        isSuccess(status) ? [content] : [],
      ),
    ),
  )
  const models = renderSchemas(
    Object.entries(schemas)
      .filter(([name]) => requested.has(name) || responded.has(name))
      .map(([name, schema]) => [name, requested.has(name) ? withoutDefaulted(schema) : schema]),
  )
  return `${header('spec/idmagic/main.tsp')}\n${models}`
}

function reachedSchemas(schemas: Record<string, Schema>, roots: unknown[]): Set<string> {
  const reached = new Set<string>()
  const visit = (value: unknown): void => {
    if (typeof value !== 'object' || value === null) return
    for (const [key, child] of Object.entries(value)) {
      if (key !== '$ref' || typeof child !== 'string') {
        visit(child)
        continue
      }
      const name = child.split('/').at(-1) ?? child
      if (reached.has(name)) continue
      if (!schemas[name]) throw new Error(`${child} is not declared`)
      reached.add(name)
      visit(schemas[name])
    }
  }
  roots.forEach(visit)
  return reached
}

/** デフォルト値のある項目は契約では必須と書かれるが、要求では省ける。 */
const withoutDefaulted = (schema: Schema): Schema => ({
  ...schema,
  required: schema.required?.filter((name) => schema.properties?.[name]?.default === undefined),
})

function renderSchemas(schemas: Array<[string, Schema]>): string {
  const names = new Set<string>()
  return schemas
    .map(([schema, value]) => {
      const name = typeName(schema)
      if (names.has(name)) throw new Error(`two schemas are named ${name}`)
      names.add(name)
      return `export type ${name} = ${renderSchema(value, '')}\n`
    })
    .join('\n')
}

function renderOperation(key: string, operation: Operation): string {
  const parameters = (operation.parameters ?? []).filter(
    (parameter) => parameter.in === 'path' && key.includes(`{${parameter.name}}`),
  )
  const lines: string[] = []
  if (parameters.length > 0) {
    const fields = parameters.map(({ name, schema }) => `${name}: ${renderSchema(schema, '')}`)
    lines.push(`params: { ${fields.join('; ')} }`)
  }
  if (operation.requestBody) lines.push(`body: ${renderBody(operation.requestBody, key)}`)
  const successes = Object.entries(operation.responses ?? {}).filter(([status]) =>
    isSuccess(status),
  )
  const [success] = successes
  if (!success || successes.length > 1) throw new Error(`${key} must declare one success status`)
  lines.push(`response: ${success[1].content ? renderBody(success[1], key) : 'undefined'}`)
  return `  ${quote(key)}: {\n${lines.map((line) => `    ${line}\n`).join('')}  }\n`
}

function renderBody(body: Content, key: string): string {
  const schema = body.content?.['application/json']?.schema
  if (!schema) throw new Error(`${key} has a body that is not JSON`)
  return renderSchema(schema, '')
}

function renderSchema(schema: Schema | undefined, indent: string): string {
  if (schema?.$ref) return typeName(schema.$ref)
  if (schema?.anyOf) return schema.anyOf.map((option) => renderSchema(option, indent)).join(' | ')
  if (schema?.allOf) {
    const { allOf, ...own } = schema
    const parts = allOf.map((part) => renderSchema(part, indent))
    if (own.properties) parts.push(renderSchema(own, indent))
    return parts.join(' & ')
  }
  if (schema?.enum) {
    return schema.enum
      .map((value) => (typeof value === 'string' ? quote(value) : JSON.stringify(value)))
      .join(' | ')
  }
  switch (schema?.type) {
    case 'string':
    case 'boolean':
    case 'null':
      return schema.type
    case 'integer':
    case 'number':
      return 'number'
    case 'array':
      return `Array<${renderSchema(schema.items, indent)}>`
    case 'object': {
      if (typeof schema.additionalProperties === 'object') {
        if (schema.properties) break
        return `Record<string, ${renderSchema(schema.additionalProperties, indent)}>`
      }
      const inner = `${indent}  `
      const fields = Object.entries(schema.properties ?? {}).map(
        ([name, value]) =>
          `${inner}${name}${schema.required?.includes(name) ? '' : '?'}: ${renderSchema(value, inner)}\n`,
      )
      return `{\n${fields.join('')}${indent}}`
    }
  }
  // 形を決めない宣言は、どの JSON の値も取り得る。
  if (schema && Object.keys(schema).every((key) => key === 'description')) return 'unknown'
  throw new Error(`unsupported schema ${JSON.stringify(schema)}`)
}

const isSuccess = (status: string): boolean => /^2\d\d$/.test(status)

/** `#/components/schemas/Contract.Session` と `Contract.Session` の、名前空間を除いた名前。 */
const typeName = (reference: string): string => reference.split(/[./]/).at(-1) ?? reference

const quote = (value: string): string =>
  `'${value.replaceAll('\\', '\\\\').replaceAll("'", "\\'")}'`
