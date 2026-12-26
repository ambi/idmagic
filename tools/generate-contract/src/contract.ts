export type OpenAPIOperation = {
  operationId?: string
  deprecated?: boolean
  'x-api-token-scopes'?: string[]
  'x-deprecated-since'?: string
  'x-sunset-at'?: string
  responses?: Record<string, unknown>
}

export type OpenAPIDocument = {
  paths?: Record<string, Record<string, OpenAPIOperation>>
}

export type ContractOperation = {
  name: string
  method: string
  path: string
  deprecated: boolean
  apiTokenScopes: string[]
  deprecatedSince?: string
  sunsetAt?: string
  /** 宣言した状態コード。`default` のような数値でない応答は含めない。 */
  statuses: number[]
}

const HTTP_METHODS = new Set(['delete', 'get', 'head', 'options', 'patch', 'post', 'put'])

export function collectOperations(document: OpenAPIDocument): ContractOperation[] {
  const operations: ContractOperation[] = []
  const seen = new Map<string, { method: string; path: string }>()
  for (const [path, pathItem] of Object.entries(document.paths ?? {})) {
    for (const [method, operation] of Object.entries(pathItem)) {
      if (!operation.operationId || !HTTP_METHODS.has(method)) continue
      const current = { method: method.toUpperCase(), path }
      const previous = seen.get(operation.operationId)
      if (previous) {
        throw new Error(
          `duplicate operationId ${operation.operationId}: ${previous.method} ${previous.path} and ${current.method} ${current.path}`,
        )
      }
      seen.set(operation.operationId, current)
      const since = operation['x-deprecated-since']
      const sunset = operation['x-sunset-at']
      if (since || sunset) {
        const first = new Date(since ?? '')
        const earliest = new Date(first)
        earliest.setUTCFullYear(earliest.getUTCFullYear() + 1)
        if (
          !operation.deprecated ||
          !since ||
          !Number.isFinite(first.getTime()) ||
          (sunset &&
            (!Number.isFinite(Date.parse(sunset)) || Date.parse(sunset) < earliest.getTime()))
        ) {
          throw new Error(`invalid deprecation dates for ${operation.operationId}`)
        }
      }
      operations.push({
        name: operation.operationId,
        method: current.method,
        path,
        deprecated: operation.deprecated === true,
        apiTokenScopes: operation['x-api-token-scopes'] ?? [],
        deprecatedSince: since,
        sunsetAt: sunset,
        statuses: Object.keys(operation.responses ?? {})
          .filter((status) => /^[1-5][0-9]{2}$/.test(status))
          .map(Number)
          .sort((left, right) => left - right),
      })
    }
  }
  return operations.sort((left, right) => left.name.localeCompare(right.name))
}

const quote = (value: string): string => JSON.stringify(value)

// ApiTokenScopes は operation ごとの x-api-token-scopes 拡張をそのまま運ぶ。空 (nil) は
// 「API アクセストークンからの到達可否が宣言されていない」を意味し、実行時はフェイルクローズに拒否する。
const scopeLiteral = (scopes: string[]): string =>
  scopes.length === 0 ? 'nil' : `[]string{${scopes.map(quote).join(', ')}}`

export function renderContract(operations: ContractOperation[]): string {
  const entries = operations
    .map(
      ({ name, method, path, deprecated, apiTokenScopes }) =>
        `\t${quote(name)}: {Method: ${quote(method)}, Path: ${quote(path)}, Deprecated: ${deprecated}, ApiTokenScopes: ${scopeLiteral(apiTokenScopes)}},`,
    )
    .join('\n')
  const deprecations = operations
    .filter((operation) => operation.deprecatedSince)
    .map(
      (operation) =>
        `\t${quote(operation.name)}: {Since: ${quote(operation.deprecatedSince!)}, Sunset: ${quote(operation.sunsetAt ?? '')}},`,
    )
    .join('\n')
  return `// Code generated from spec/idmagic/main.tsp by mise run generate-contract; DO NOT EDIT.\n\npackage spec\n\nvar generatedOperations = map[string]Operation{\n${entries}\n}\n\nvar generatedDeprecations = map[string]Deprecation{\n${deprecations}\n}\n`
}

/**
 * 操作ごとに、宣言した状態コードの応答だけを書けるメソッドを持つ型を作る。
 * 宣言にない状態コードのメソッドは生成しないので、ハンドラーはそれを書く呼び出しをコンパイルできない。
 */
export function renderResponses(operations: ContractOperation[]): string {
  const types = operations
    .map(({ name, statuses }) => {
      const methods = statuses
        .map(
          (status) =>
            `func (${name}) Status${status}(c *echo.Context, body Body) error {\n\treturn body.writeWith(c, ${status})\n}\n`,
        )
        .join('\n')
      return `// ${name} は操作 ${name} が宣言した状態コードの応答だけを書く。\ntype ${name} struct{}\n${methods ? `\n${methods}` : ''}`
    })
    .join('\n')
  return `// Code generated from spec/idmagic/main.tsp by mise run generate-contract; DO NOT EDIT.\n\npackage contract_http\n\nimport "github.com/labstack/echo/v5"\n\n${types}`
}
