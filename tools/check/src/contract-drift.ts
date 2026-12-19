/**
 * Check that what TypeSpec declares as an operation's request and response body
 * is what the Go handler actually decodes and writes.
 *
 * `UserAttributeDef` once declared 2 of its 10 fields, and a later review found
 * the same shape spread across the contract, including request bodies wrapped in
 * envelopes the server never accepted. Both were found by a person reading
 * handlers one at a time, which is not a thing that happens twice.
 *
 * The chain walked here is the one that work did by hand: operationId to route
 * to handler to the struct it decodes into. It is regex over Go source, the same
 * technique security-controls.ts uses, and it therefore cannot follow everything
 * — a response held in a variable needs type inference this does not do. What it
 * cannot follow is reported as unresolved rather than counted as agreement,
 * because a check that silently passes what it did not read is worse than no
 * check: it answers a question it never asked.
 */

import { goDirectory, maskGoNonCode, splitGoArguments, withoutGoComments } from './go-source.ts'

export type GoFile = { path: string; source: string }

/**
 * `key` is `<rule> <operationId>`, which names the drift independently of the Go
 * handler it was found through, so a rename does not change how a finding reads.
 */
export type Finding = { key: string; operationId: string; message: string }

export type UnresolvedReason =
  | 'route-not-found'
  | 'handler-not-found'
  | 'request-type-not-found'
  | 'request-struct-not-found'
  | 'response-not-a-literal'

export type Unresolved = { operationId: string; reason: UnresolvedReason; detail: string }

export type DriftResult = { findings: Finding[]; unresolved: Unresolved[] }

export type OpenAPIDocument = {
  paths?: Record<string, Record<string, OpenAPIOperation>>
  components?: { schemas?: Record<string, OpenAPISchema> }
}

type OpenAPIOperation = {
  operationId?: string
  parameters?: Array<{ name?: string; in?: string }>
  requestBody?: { content?: Record<string, { schema?: OpenAPISchema }> }
  responses?: Record<string, { content?: Record<string, { schema?: OpenAPISchema }> }>
}

type OpenAPISchema = {
  $ref?: string
  type?: string
  properties?: Record<string, unknown>
  allOf?: OpenAPISchema[]
}

const HTTP_METHODS = ['get', 'post', 'put', 'patch', 'delete', 'head', 'options']

/**
 * Route registrations, keyed `METHOD /path` with the path in the OpenAPI
 * `{param}` form. echo writes `:param`, so the two are normalized here rather
 * than at every comparison.
 */
export function collectRoutes(files: GoFile[]): Map<string, string> {
  const routes = new Map<string, string>()
  // Two registration forms are in use. The direct one, `g.POST("/path",
  // d.handleX)`, and a closure that delegates, `g.GET("/path", func(c
  // *echo.Context) error { return handleX(d, c) })` — the Authentication package
  // registers most of its account routes the second way, and reading only the
  // first left a third of the contract unresolved.
  //
  // The receiver is dropped from the direct form: handler names are unique
  // enough here, and keeping it would tie the check to how each package names
  // its Deps value.
  const direct =
    /\.(GET|POST|PUT|PATCH|DELETE|HEAD|OPTIONS)\(\s*"([^"]+)"\s*,\s*(?:[\w.]+\.)?(\w+)\s*[,)]/g
  const delegating =
    /\.(GET|POST|PUT|PATCH|DELETE|HEAD|OPTIONS)\(\s*"([^"]+)"\s*,\s*func\s*\([^)]*\)\s*error\s*\{\s*return\s+(?:[\w.]+\.)?(\w+)\s*\(/g
  for (const file of files) {
    if (!/\.(GET|POST|PUT|PATCH|DELETE|HEAD|OPTIONS)\(/.test(file.source)) continue
    const source = withoutGoComments(file.source)
    const code = maskGoNonCode(source)
    for (const pattern of [direct, delegating]) {
      for (const match of source.matchAll(pattern)) {
        if (code[match.index] !== '.') continue
        const [, method, path, handler] = match
        if (!method || !path || !handler) continue
        const key = `${method} ${normalizePath(path)}`
        // The direct pattern also matches the `func` keyword of a delegating
        // registration, so the delegating pass runs second and wins.
        if (pattern === delegating || !routes.has(key)) routes.set(key, handler)
      }
    }
  }
  return routes
}

/** `/things/:id` and `/things/{id}` are the same route written twice. */
function normalizePath(path: string): string {
  return path.replace(/:([A-Za-z_][\w]*)/g, '{$1}')
}

/**
 * The route with its parameter names replaced by position. The contract and the
 * code disagree about some of these names — `{tenant_id}` against
 * `:target_tenant_id` — and refusing to compare those operations would hide a
 * body drift behind a naming difference. Used only as a fallback, and only when
 * it names exactly one handler.
 */
function pathShape(key: string): string {
  return key.replace(/\{[^}]*\}/g, '{}')
}

export function shapeIndex(routes: ReadonlyMap<string, string>): Map<string, string[]> {
  const index = new Map<string, string[]>()
  for (const [key, handler] of routes) {
    const shape = pathShape(key)
    index.set(shape, [...(index.get(shape) ?? []), handler])
  }
  return index
}

export function routeHandler(
  key: string,
  routes: ReadonlyMap<string, string>,
  shapes: ReadonlyMap<string, string[]>,
  prefixes: readonly string[] = [],
): string | undefined {
  const exact = (candidate: string) => {
    const byShape = shapes.get(pathShape(candidate))
    return routes.get(candidate) ?? (byShape?.length === 1 ? byShape[0] : undefined)
  }
  const found = exact(key)
  if (found) return found
  // echo の Group に登録した経路は、接頭辞を除いた形でしか collectRoutes に現れない。接頭辞を外して
  // 引き、一つのハンドラーに決まるときだけ使う。
  const [method, path = ''] = key.split(' ')
  const handlers = new Set<string>()
  for (const prefix of prefixes) {
    if (!pathShape(path).startsWith(`${pathShape(prefix)}/`)) continue
    const rest = path.split('/').slice(prefix.split('/').length).join('/')
    const handler = exact(`${method} /${rest}`)
    if (handler) handlers.add(handler)
  }
  return handlers.size === 1 ? [...handlers][0] : undefined
}

/** echo の `.Group("/prefix", ...)` の接頭辞。`{param}` の形にそろえる。 */
export function collectGroupPrefixes(files: GoFile[]): string[] {
  const prefixes = new Set<string>()
  for (const file of files) {
    for (const match of withoutGoComments(file.source).matchAll(/\.Group\(\s*"([^"]+)"/g)) {
      const prefix = match[1]
      if (prefix && prefix !== '/') prefixes.add(normalizePath(prefix.replace(/\/$/, '')))
    }
  }
  return [...prefixes]
}

export type GoHandler = {
  path: string
  body: string
  /** The struct the handler decodes the request body into, when it is followable. */
  requestType?: string
  /** 要求を無名の struct（`var req struct { ... }`）へ decode するときの、その struct の本文。 */
  requestStruct?: string
  /** The keys of a map literal written directly in the response call. */
  responseKeys?: string[]
  /** The struct type of a composite literal written directly in the response call. */
  responseType?: string
  /** 成功応答を本体で一度も書かない。成功応答は、context を渡した呼び出し先が書く。 */
  noSuccessWrite?: boolean
  /** 状態コードを引数で受け取る書き込み。呼び出し元が渡す値で、成功の本文を書くかどうかが決まる。 */
  deferredStatus?: DeferredStatus
  /** 引数の名前。位置の順である。 */
  parameters?: string[]
  /** context をそのまま引数に渡す呼び出しの名前。 */
  contextCalls?: string[]
}

/**
 * 経路に登録できる形の関数。`func (d Deps) handleX(c *echo.Context) error` と、委ねる登録が呼ぶ
 * `func handleX(d Deps, c *echo.Context) error` の両方である。
 */
const HANDLER_FUNCTION =
  /func\s+(?:\((\w+)\s+\*?(\w+)\)\s*)?(\w+)\s*\((?:[^)]*,\s*)?c\s+\*echo\.Context\s*\)\s*error\s*\{/g

/** context を引数のどこかに持つ関数。ハンドラーが成功応答を委ねる共有の本体を探すのに使う。 */
/** 任意の関数とメソッド。引数と結果は一段の入れ子の括弧まで読む。 */
const ANY_FUNCTION =
  /func\s+(?:\((\w+)\s+\*?(\w+)\)\s*)?(\w+)\s*\((?:[^()]|\([^()]*\))*\)\s*[^{\n]*\{/g

const CONTEXT_FUNCTION =
  /func\s+(?:\((\w+)\s+\*?(\w+)\)\s*)?(\w+)\s*\(\s*(?:(?:[^()]|\([^()]*\))*,\s*)?c\s+\*echo\.Context\s*(?:,(?:[^()]|\([^()]*\))*)?\)\s*(?:error|\((?:[^()]|\([^()]*\))*\))\s*\{/g

/**
 * Handler bodies, cut at the brace that matches the opening one. Cutting at the
 * first `\n}` instead would merge a handler with whatever follows it, which is
 * how a check like this quietly starts reading the wrong function.
 */
export function collectGoHandlers(
  files: GoFile[],
  pattern: RegExp = HANDLER_FUNCTION,
  onlyDecoders = false,
): Map<string, GoHandler> {
  const handlers = new Map<string, GoHandler>()
  const ambiguous = new Set<string>()
  const qualified = new Map<string, GoHandler>()
  const returnTypes = responseFunctionTypes(files)
  const returnKeys = responseFunctionKeys(files)
  const fields = structFieldTypes(files)
  const fieldType = (type: string, field: string) => fields.get(type)?.get(field)
  const directories = new Set(files.map((file) => goDirectory(file.path)))
  for (const file of files) {
    // 要求の decode を委ねる関数は context を取らないことがあるので、decode を含むファイルを読む。
    if (onlyDecoders ? !DECODE_INTO.test(file.source) : !file.source.includes('*echo.Context')) {
      continue
    }
    const imports = goImports(file.source, directories)
    // 型名を `ディレクトリ:型名` にする。修飾のない型はこのファイルのパッケージ、修飾した型は import の先である。
    const qualify = (type: string) => {
      const name = /^\*?(?:(\w+)\.)?([A-Za-z_]\w*)$/.exec(type.trim())
      const directory = name?.[1] ? imports.get(name[1]) : goDirectory(file.path)
      return name?.[2] && directory !== undefined ? `${directory}:${name[2]}` : undefined
    }
    const source = withoutGoComments(file.source)
    const code = maskGoNonCode(source)
    for (const match of code.matchAll(pattern)) {
      const [, receiver, receiverType, name] = match
      if (!name) continue
      if (handlers.has(name)) ambiguous.add(name)
      const openIndex = match.index + match[0].length - 1
      const maskedBody = sliceBalanced(code, openIndex)
      if (maskedBody === undefined) continue
      const body = source.slice(openIndex + 1, openIndex + 1 + maskedBody.length)
      const callee = (expression: string) => {
        const call = /^(?:(\w+)\.)?(\w+)\s*\(/.exec(expression)
        if (!call?.[2]) return undefined
        // 受け手のメソッドと同じパッケージの関数は、このディレクトリで引く。import の別名で修飾した
        // 関数は、そのパッケージのディレクトリで引く。
        const directory =
          !call[1] || call[1] === receiver ? goDirectory(file.path) : imports.get(call[1])
        if (directory === undefined) return undefined
        const args = sliceBalanced(maskGoNonCode(expression), call[0].length - 1, '()')
        if (args === undefined || call[0].length + args.length + 1 !== expression.length) {
          return undefined
        }
        const name = call[1] && call[1] === receiver ? receiverType + '.' + call[2] : call[2]
        return directory + '/' + name
      }
      const typeOfCall = (expression: string) => {
        const key = callee(expression)
        const types = key === undefined ? undefined : returnTypes.get(key)
        return types?.length === 1 ? types[0] : undefined
      }
      const keysOfCall = (expression: string) => {
        const key = callee(expression)
        const keys = key === undefined ? undefined : returnKeys.get(key)
        return keys?.length === 1 ? keys[0] : undefined
      }
      const handler: GoHandler = {
        path: file.path,
        body,
        requestType: readRequestType(body),
        requestStruct: readAnonymousRequest(body),
        ...readResponseShape(
          body,
          maskedBody,
          { typeOfCall, keysOfCall, qualify, fieldType },
          parameterNames(match[0], name),
        ),
        contextCalls: contextCalls(maskedBody),
        parameters: parameterNames(match[0], name),
      }
      handlers.set(name, handler)
      const key = `${goDirectory(file.path)}/${name}`
      if (qualified.has(key)) ambiguous.add(key)
      qualified.set(key, handler)
      // 受け手の型まで含めた名前は一つに決まる。同じ名前の候補をすべて辿るときに使う。
      qualified.set(
        `${goDirectory(file.path)}/${receiverType ? `${receiverType}.` : ''}${name}`,
        handler,
      )
    }
  }
  for (const name of ambiguous) handlers.delete(name)
  // 同じ名前が複数のパッケージにあっても、`ディレクトリ/名前` では一つに決まる。呼び出しは同じパッケージの定義を先に引く。
  for (const [key, handler] of qualified) if (!ambiguous.has(key)) handlers.set(key, handler)
  return handlers
}

/** The text between `source[open]` and its matching brace, braces excluded. */
function sliceBalanced(source: string, open: number, pair = '{}'): string | undefined {
  let depth = 0
  for (let i = open; i < source.length; i++) {
    const ch = source[i]
    if (ch === pair[0]) depth++
    else if (ch === pair[1]) {
      depth--
      if (depth === 0) return source.slice(open + 1, i)
    }
  }
  return undefined
}

/**
 * 関数とメソッドの、最初の戻り値の型。`ディレクトリ:型名` の形で、別のパッケージの型は import から
 * そのディレクトリへ解決する。`(T, error)` の組は先頭の T を取る。
 */
function responseFunctionTypes(files: GoFile[]): Map<string, Array<string | undefined>> {
  const types = new Map<string, Array<string | undefined>>()
  const signature = /^func\s+(?:\(\w+\s+\*?(\w+)\)\s*)?(\w+)\s*\([^)]*\)\s*([^{\n]*)\{/gm
  const directories = new Set(files.map((file) => goDirectory(file.path)))
  for (const file of files) {
    const imports = goImports(file.source, directories)
    for (const [, receiverType, name, result] of maskGoNonCode(file.source).matchAll(signature)) {
      const key = goDirectory(file.path) + '/' + (receiverType ? receiverType + '.' : '') + name
      const first =
        (result ?? '')
          .trim()
          .replace(/^\(\s*/, '')
          .split(',')[0]
          ?.trim() ?? ''
      const type = /^\*?(?:(\w+)\.)?([A-Za-z_]\w*)$/.exec(first)
      const directory = type?.[1] ? imports.get(type[1]) : goDirectory(file.path)
      types.set(key, [
        ...(types.get(key) ?? []),
        type?.[2] && directory !== undefined ? `${directory}:${type[2]}` : undefined,
      ])
    }
  }
  return types
}

/**
 * import の別名と、読んだファイルのうちそのパッケージのディレクトリ。import のパスの末尾が
 * ディレクトリと一致するものを選び、読んでいないパッケージの import は含めない。
 */
function goImports(source: string, directories: ReadonlySet<string>): Map<string, string> {
  const imports = new Map<string, string>()
  const block = /^import\s*\(([\s\S]*?)^\)/m.exec(source)?.[1] ?? ''
  const single = [...source.matchAll(/^import\s+((?:\w+\s+)?"[^"]+")/gm)].map((m) => m[1] ?? '')
  for (const line of [...block.split('\n'), ...single]) {
    const spec = /^\s*(?:(\w+)\s+)?"([^"]+)"/.exec(line)
    const path = spec?.[2]
    if (!path) continue
    const segments = path.split('/')
    const directory = segments
      .map((_, start) => segments.slice(start).join('/'))
      .find((suffix) => directories.has(suffix))
    if (directory === undefined) continue
    imports.set(spec?.[1] ?? segments[segments.length - 1] ?? '', directory)
  }
  return imports
}

/**
 * The struct a handler decodes into. Both spellings in this repository take the
 * address of a local declared in the same body, so the local's declaration is
 * what names the type. A decode into a field or a parameter is left unresolved.
 */
/** 要求の本文を decode する呼び出し。共有の DecodeJSON、echo の Bind、標準の json.Unmarshal と Decoder.Decode を読む。 */
const DECODE_INTO =
  /(?:Decode(?:Strict)?JSON\([^,]+,\s*&|\.Bind\(\s*&|json\.Unmarshal\([^,]+,\s*&|\.Decode\(\s*&)(\w+)\s*\)/

function readAnonymousRequest(body: string): string | undefined {
  const local = body.match(DECODE_INTO)?.[1]
  if (!local) return undefined
  const declaration = new RegExp(`var\\s+${local}\\s+struct\\s*\\{`).exec(body)
  if (!declaration) return undefined
  return sliceBalanced(body, declaration.index + declaration[0].length - 1)
}

function readRequestType(body: string): string | undefined {
  const decode = body.match(DECODE_INTO)
  const local = decode?.[1]
  if (!local) return undefined
  const declaration =
    body.match(new RegExp(`var\\s+${local}\\s+([\\w.]+)`)) ??
    body.match(new RegExp(`\\b${local}\\s*:=\\s*&?([\\w.]+)\\{`))
  return declaration?.[1]
}

const SUCCESS_STATUS =
  /^(?:2[0-9]{2}|http\.Status(?:OK|Created|Accepted|NonAuthoritativeInfo|NoContent|ResetContent|PartialContent|MultiStatus|AlreadyReported|IMUsed))$/
const OTHER_STATUS = /^(?:[1345][0-9]{2}|http\.Status\w+)$/

/**
 * The success response body's first-level shape.
 *
 * Only 2xx writes are read: a handler commonly writes an error body before its
 * success one, and comparing the contract's success body against the first write
 * in the file reports a difference that is not there. When two success writes
 * disagree — `/readyz` answers differently with and without `verbose` — the
 * shape is left unresolved rather than picked, because choosing between them
 * would make the finding depend on which branch the reader happened to see.
 *
 * 変換関数の明示された戻り値型と、同じ本体の一意なローカル宣言だけをたどる。
 * 式の型やステータスが動的であれば解析漏れとして残す。
 */
function readResponseShape(
  body: string,
  code: string,
  types: GoTypeResolver,
  statusParameters: readonly string[] = [],
): ResponseShape & { noSuccessWrite?: boolean; deferredStatus?: DeferredStatus } {
  const shapes: ResponseShape[] = []
  let wroteSuccess = false
  // 状態コードを引数で受け取る書き込みは、呼び出し元が渡す値で成功かどうかが決まる。
  const deferredShapes: ResponseShape[] = []
  let deferredIndex: number | undefined
  let deferredUnreadable = false
  // 型付きの応答（contract_http）は、状態コードをメソッド名 Status<NNN> で、本文を JSON か ETagJSON で渡す。
  const call = /\b(NoStoreJSON|ETagJSON|c\.JSON|Status[1-5][0-9]{2})\s*\(/g
  for (const match of code.matchAll(call)) {
    const callee = match[1] ?? ''
    let deferredHere = false
    const start = match.index + match[0].length
    const rawArgs = sliceBalanced(code, start - 1, '()')
    if (rawArgs === undefined) return {}
    const args = splitGoArguments(body.slice(start, start + rawArgs.length))
    // 引数が本文と任意のタグだけの ETagJSON は型付きの応答の本文（contract.ETagJSON）であり、
    // それを受け取る Status<NNN> の呼び出しとして読む。support.ETagJSON は c と状態コードも受け取る。
    if (callee === 'ETagJSON' && args.length < 3) continue
    let status: string
    let expression: string
    if (callee.startsWith('Status')) {
      status = callee.slice('Status'.length)
      if (!SUCCESS_STATUS.test(status)) continue
      const written = /^\w+\.(?:JSON|ETagJSON)\(([\s\S]*)\)$/.exec(args[1] ?? '')
      if (written === null) {
        // 本文のない成功応答（contract.NoContent()）は、比べる本文の形を持たない。
        if (/^\w+\.NoContent\(\)$/.test(args[1] ?? '')) {
          wroteSuccess = true
          continue
        }
        return {}
      }
      // contract.ETagJSON(body, tag) の第 2 引数はタグであり、本文の形は第 1 引数が決める。
      expression = (splitGoArguments(written[1] ?? '')[0] ?? '').trim()
    } else {
      const offset = callee === 'c.JSON' ? 0 : 1
      status = args[offset] ?? ''
      if (!SUCCESS_STATUS.test(status)) {
        if (OTHER_STATUS.test(status)) continue
        const index = statusParameters.indexOf(status.trim())
        if (index < 0 || (deferredIndex !== undefined && deferredIndex !== index)) return {}
        deferredIndex = index
        deferredHere = true
      }
      expression = args[offset + 1] ?? ''
    }
    if (!deferredHere) wroteSuccess = true
    const into = deferredHere ? deferredShapes : shapes

    // Any element type: the keys are what the contract compares, and reading
    // only `map[string]any` left every `map[string]string` response unchecked.
    const mapLiteral = expression.match(/^map\[string\](?:interface\{\}|[\w.[\]*]+)\{/)
    if (mapLiteral) {
      const open = mapLiteral[0].length - 1
      const inner = sliceBalanced(maskGoNonCode(expression), open)
      if (inner === undefined || open + 2 + inner.length !== expression.length) return {}
      into.push({
        responseKeys: topLevelMapKeys(expression.slice(open + 1, open + 1 + inner.length)),
      })
      continue
    }
    const literal = /^&?((?:\w+\.)?[A-Za-z_]\w*)\{/.exec(expression)
    const literalBody = literal && sliceBalanced(maskGoNonCode(expression), literal[0].length - 1)
    const literalType =
      literal &&
      typeof literalBody === 'string' &&
      literal[0].length + literalBody.length + 1 === expression.length
        ? types.qualify(literal[1] ?? '')
        : undefined
    const variable = /^(\w+)$/.exec(expression)?.[1]
    const type =
      literalType ??
      types.typeOfCall(expression) ??
      closureResultType(expression, code, types) ??
      selectedFieldType(expression, code, match.index, types) ??
      (variable ? localResponseType(variable, code, match.index, types) : undefined)
    if (type) {
      into.push({ responseType: type })
      continue
    }
    // その場で書く無名の struct（`struct { ... }{ ... }`）は、型の本文の欄が本文のキーである。
    const anonymous = /^struct\s*\{/.exec(expression)
    if (anonymous) {
      const fields = sliceBalanced(maskGoNonCode(expression), anonymous[0].length - 1)
      const [struct] = collectGoStructFields([
        {
          path: '',
          source: `type anonymous ${expression.slice(0, anonymous[0].length + (fields?.length ?? 0) + 1)}`,
        },
      ]).values()
      // 埋め込んだ struct の欄はここでは引けないので、埋め込みを持つ無名の struct は読まない。
      const embeds =
        fields !== undefined && /^\s*\*?(?:\w+\.)?\w+\s*$/m.test(withoutNestedBraces(fields))
      if (fields !== undefined && struct && !embeds) {
        into.push({ responseKeys: [...struct.keys()] })
        continue
      }
    }
    const keys =
      types.keysOfCall(expression) ?? (variable ? localMapKeys(variable, body, types) : undefined)
    if (keys) {
      into.push({ responseKeys: keys })
      continue
    }
    // A success write whose body is a variable makes the whole handler
    // unresolved: the shapes that follow cannot be assumed to be the only ones.
    if (deferredHere) {
      deferredUnreadable = true
      continue
    }
    return {}
  }
  const deferred =
    deferredIndex === undefined
      ? {}
      : {
          deferredStatus: {
            index: deferredIndex,
            shape: deferredUnreadable ? undefined : sameShape(deferredShapes),
          },
        }
  if (shapes.length === 0) return wroteSuccess ? {} : { noSuccessWrite: true, ...deferred }
  const shape = sameShape(shapes)
  return shape ? { ...shape, ...deferred } : {}
}

/** 応答の本文の形。map のリテラルのキーか、struct の型（`ディレクトリ:型名`）である。 */
interface ResponseShape {
  responseKeys?: string[]
  responseType?: string
}

/** 状態コードを引数で受け取る書き込み。index は状態コードの引数の位置、shape は成功のときの本文の形である。 */
interface DeferredStatus {
  index: number
  shape?: ResponseShape
}

/** 書き込みの形がすべて同じなら、その形。分岐ごとに形が違えば、どれかを選ばず決めない。 */
function sameShape(shapes: readonly ResponseShape[]): ResponseShape | undefined {
  const [first] = shapes
  if (!first) return undefined
  const key = JSON.stringify(first)
  return shapes.every((shape) => JSON.stringify(shape) === key) ? first : undefined
}

/** context をそのまま引数に渡す呼び出しの名前。成功応答を委ねた先の候補である。 */
function contextCalls(code: string): string[] {
  const names = new Set<string>()
  for (const match of code.matchAll(/(?:[\w.]*\.)?(\w+)\s*\(/g)) {
    const args = sliceBalanced(code, match.index + match[0].length - 1, '()')
    // 型付きの応答の Status<NNN> と、NoStoreJSON、ETagJSON は、readResponseShape がその場で読む
    // 書き込みであり、委ねた先ではない。
    if (match[1] && /^(?:Status[1-5]\d\d|NoStoreJSON|ETagJSON)$/.test(match[1])) continue
    if (match[1] && args !== undefined && /(^|,)\s*c\s*(,|$)/.test(args)) names.add(match[1])
  }
  return [...names]
}

function localResponseType(
  name: string,
  code: string,
  before: number,
  types: GoTypeResolver,
): string | undefined {
  const declarations = [
    ...code.matchAll(
      new RegExp(
        String.raw`(?:^|[;{}\n])\s*(?:var\s+${name}\s+(\*?(?:\w+\.)?\w+)\b|${name}\s*(?:,\s*\w+\s*)*:=\s*([^\n;]+))`,
        'g',
      ),
    ),
  ]
  const [declaration] = declarations
  if (!declaration || declarations.length !== 1 || declaration.index >= before) return undefined
  // 宣言のブロックが書き込みを囲むときだけ使う。宣言から書き込みまでの間に、宣言のブロックを
  // 閉じる `}` があれば、書き込みは別のスコープにある。
  let depth = 0
  for (const brace of code.slice(declaration.index + 1, before).match(/[{}]/g) ?? []) {
    depth += brace === '{' ? 1 : -1
    if (depth < 0) return undefined
  }
  // 右辺の呼び出しは複数行にわたりうるので、対応する `)` までを式とする。
  let initial = declaration[2]?.trim() ?? ''
  const callStart =
    declaration[2] === undefined
      ? -1
      : declaration.index + declaration[0].length - declaration[2].length
  const call = /^(?:\w+\.)?\w+\s*\(/.exec(initial)
  if (call && callStart >= 0) {
    const args = sliceBalanced(code, callStart + call[0].length - 1, '()')
    if (args !== undefined)
      initial = code.slice(callStart, callStart + call[0].length + args.length + 1)
  }
  const literal = /^&?((?:\w+\.)?[A-Za-z_]\w*)\{/.exec(initial)?.[1]
  const declared = declaration[1] ?? literal
  return declared ? types.qualify(declared) : types.typeOfCall(initial)
}

/**
 * The keys of a map literal's own level, ignoring anything nested inside it.
 *
 * The contract's response body is compared one level deep, so a key belonging to
 * a nested map is not a response key. Matching every quoted name reported five
 * spurious extras on CheckAccess alone, which is how a checker like this loses
 * the reader's trust.
 */
function topLevelMapKeys(inner: string): string[] {
  const keys: string[] = []
  let depth = 0
  for (let i = 0; i < inner.length; i++) {
    const ch = inner[i]
    if (ch === '{' || ch === '[' || ch === '(') depth++
    else if (ch === '}' || ch === ']' || ch === ')') depth--
    else if (ch === '"') {
      const end = inner.indexOf('"', i + 1)
      if (end === -1) break
      const literal = inner.slice(i + 1, end)
      // A key is followed by a colon; a value is not.
      if (depth === 0 && /^\s*:/.test(inner.slice(end + 1))) keys.push(literal)
      i = end
    }
  }
  return keys
}

/**
 * Struct name to the json tag names of its fields, `-` and omitempty removed.
 *
 * Kept as the simple shape because most callers only compare key sets;
 * collectGoStructFields carries the field types the nested comparison needs.
 */
export function collectGoStructs(files: GoFile[]): Map<string, string[]> {
  const structs = new Map<string, string[]>()
  for (const [name, fields] of collectGoStructFields(files)) {
    structs.set(name, [...fields.keys()])
  }
  return structs
}

/**
 * Struct name to a map of json tag name -> the field's Go type, with slice,
 * pointer and package qualifiers stripped. The type is what lets a nested
 * contract model be compared against the struct that actually decodes it:
 * the `UserAttributeDef` defect was in `UserAttributeDef`, which is nested inside another
 * model rather than being a request body of its own.
 */
export function collectGoStructFields(
  files: GoFile[],
  otherPackages?: ReadonlyMap<string, Map<string, string>>,
): Map<string, Map<string, string>> {
  const structs = new Map<string, Map<string, string>>()
  const embeddedBy = new Map<string, string[]>()
  for (const file of files) {
    for (const { name, open } of structDeclarations(file.source)) {
      const nested = sliceBalanced(file.source, open)
      if (nested === undefined) continue
      const body = withoutNestedBraces(nested)
      const fields = new Map<string, string>()
      // `Name  Type  `json:"tag"`` on one line, which is what gofumpt produces.
      for (const field of body.matchAll(/^\s*\w+\s+([^`\n]+?)\s*`[^`]*json:"([^"]*)"/gm)) {
        const tag = (field[2] ?? '').split(',')[0] ?? ''
        if (tag === '' || tag === '-') continue
        const type = (field[1] ?? '')
          .replace(/[[\]*]/g, '')
          .replace(/^.*\./, '')
          .trim()
        fields.set(tag, type)
      }
      // A tagless line holding only a type name is an embedded struct. encoding/json
      // promotes its fields, so they belong to this struct's decoded shape too.
      const embedded = [...body.matchAll(/^\s*\*?(?:\w+\.)?(\w+)\s*$/gm)].flatMap((line) =>
        line[1] ? [line[1]] : [],
      )
      if (embedded.length > 0) embeddedBy.set(name, embedded)
      structs.set(name, fields)
    }
  }
  const promote = (name: string, visiting: Set<string>): Map<string, string> => {
    const own = structs.get(name) ?? otherPackages?.get(name) ?? new Map<string, string>()
    if (visiting.has(name)) return own
    visiting.add(name)
    for (const inner of embeddedBy.get(name) ?? []) {
      for (const [tag, type] of promote(inner, visiting)) {
        if (!own.has(tag)) own.set(tag, type)
      }
    }
    embeddedBy.delete(name)
    return own
  }
  for (const name of [...embeddedBy.keys()]) promote(name, new Set())
  return structs
}

function responseStructs(
  files: GoFile[],
  otherPackages: ReadonlyMap<string, Map<string, string>>,
): Map<string, Map<string, Map<string, string>>> {
  const packages = new Map<string, GoFile[]>()
  for (const file of files) {
    const directory = goDirectory(file.path)
    const own = packages.get(directory) ?? []
    own.push(file)
    packages.set(directory, own)
  }
  return new Map(
    [...packages].map(([directory, own]) => [directory, collectGoStructFields(own, otherPackages)]),
  )
}

/**
 * Resolve a schema through `$ref` and flatten a single-level `allOf`, keeping the
 * properties the schema declares beside it (how TypeSpec emits `extends`).
 */
function resolveSchema(
  schema: OpenAPISchema | undefined,
  document: OpenAPIDocument,
  seen = new Set<string>(),
): OpenAPISchema | undefined {
  if (!schema) return undefined
  if (schema.$ref) {
    const name = schema.$ref.replace('#/components/schemas/', '')
    if (seen.has(name)) return undefined
    seen.add(name)
    return resolveSchema(document.components?.schemas?.[name], document, seen)
  }
  if (schema.allOf) {
    const properties: Record<string, unknown> = {}
    for (const part of schema.allOf) {
      Object.assign(properties, resolveSchema(part, document, seen)?.properties ?? {})
    }
    Object.assign(properties, schema.properties ?? {})
    return { type: 'object', properties }
  }
  return schema
}

function jsonSchemaOf(
  content: Record<string, { schema?: OpenAPISchema }> | undefined,
): OpenAPISchema | undefined {
  if (!content) return undefined
  for (const [mediaType, entry] of Object.entries(content)) {
    if (mediaType.includes('json')) return entry.schema
  }
  return undefined
}

/**
 * The success response's schema. Only 2xx is compared: an error body is written
 * by a shared writer rather than by the handler, so the handler's own text says
 * nothing about it.
 */
function successResponseSchema(
  operation: OpenAPIOperation,
  document: OpenAPIDocument,
): OpenAPISchema | undefined {
  for (const [status, response] of Object.entries(operation.responses ?? {})) {
    if (!/^2\d\d$/.test(status)) continue
    const schema = resolveSchema(jsonSchemaOf(response.content), document)
    if (schema?.properties) return schema
  }
  return undefined
}

const symmetricDifference = (a: string[], b: string[]) => ({
  onlyInA: a.filter((x) => !b.includes(x)).sort(),
  onlyInB: b.filter((x) => !a.includes(x)).sort(),
})

/**
 * Compare one contract object against the Go struct that decodes it, then
 * descend into each property both sides agree exists and that is an object on
 * the contract side.
 *
 * Descending matters because the defect that motivated this check lived one
 * level down: `UserAttributeDef` declared 2 of its 10 fields while sitting
 * inside another model. A property missing on either side is reported here and
 * not descended into — the drift is already named, and going deeper would
 * report it twice. `seen` stops a self-referential model from looping.
 */
function compareRequestObject(
  schema: OpenAPISchema | undefined,
  structName: string,
  displayType: string,
  prefix: string,
  operationId: string,
  document: OpenAPIDocument,
  structFields: Map<string, Map<string, string>>,
  findings: Finding[],
  seen: Set<string>,
): void {
  if (seen.has(`${structName}@${prefix}`)) return
  seen.add(`${structName}@${prefix}`)

  // A readOnly property exists only in responses (OpenAPI 3.1 Schema Object), so no request decodes it.
  const declared = Object.entries(schema?.properties ?? {})
    .filter(([, property]) => (property as { readOnly?: boolean }).readOnly !== true)
    .map(([name]) => name)
  const fields = structFields.get(structName)
  if (!fields) return
  const at = prefix === '' ? '' : ` at ${prefix}`
  const { onlyInA, onlyInB } = symmetricDifference(declared, [...fields.keys()])
  if (onlyInA.length > 0) {
    findings.push({
      key: `D1 ${operationId}`,
      operationId,
      message: `D1 ${operationId}: the contract declares request properties ${displayType} does not decode${at}: ${onlyInA.join(', ')}`,
    })
  }
  if (onlyInB.length > 0) {
    findings.push({
      key: `D1 ${operationId}`,
      operationId,
      message: `D1 ${operationId}: ${displayType} decodes request properties the contract does not declare${at}: ${onlyInB.join(', ')}`,
    })
  }

  for (const [name, property] of Object.entries(schema?.properties ?? {})) {
    if (onlyInA.includes(name)) continue
    const nested = resolveSchema(unwrapArray(property as OpenAPISchema), document)
    if (!nested?.properties) continue
    const fieldType = fields.get(name)
    if (!fieldType || !structFields.has(fieldType)) continue
    compareRequestObject(
      nested,
      fieldType,
      fieldType,
      prefix === '' ? name : `${prefix}.${name}`,
      operationId,
      document,
      structFields,
      findings,
      seen,
    )
  }
}

/** `Thing[]` and `Thing` carry the same object shape for this comparison. */
function unwrapArray(schema: OpenAPISchema): OpenAPISchema {
  const items = (schema as { items?: OpenAPISchema }).items
  return schema.type === 'array' && items ? items : schema
}

/**
 * Compare every operation the contract declares against the Go that serves it.
 *
 * `routes` maps `METHOD /path` to a handler name; `goFiles` supplies the handler
 * bodies and struct definitions. They are separate parameters because the route
 * table is built once for the whole tree while the bodies are read per file.
 */
export function diffContract(
  document: OpenAPIDocument,
  routes: Map<string, string>,
  goFiles: GoFile[],
): DriftResult {
  const handlers = collectGoHandlers(goFiles)
  const helpers = collectGoHandlers(goFiles, CONTEXT_FUNCTION)
  const decoders = collectGoHandlers(goFiles, ANY_FUNCTION, true)
  const contextFunctions = contextFunctionNames(goFiles)
  const structFields = collectGoStructFields(goFiles)
  const structs = responseStructs(goFiles, structFields)
  const customMarshal = customMarshalTypes(goFiles)
  const shapes = shapeIndex(routes)
  const prefixes = collectGroupPrefixes(goFiles)
  const findings: Finding[] = []
  const unresolved: Unresolved[] = []

  for (const [path, pathItem] of Object.entries(document.paths ?? {})) {
    for (const [method, operation] of Object.entries(pathItem)) {
      if (!HTTP_METHODS.includes(method)) continue
      const operationId = operation.operationId
      if (!operationId) continue
      const key = `${method.toUpperCase()} ${path}`

      const handlerName = routeHandler(key, routes, shapes, prefixes)
      if (!handlerName) {
        unresolved.push({ operationId, reason: 'route-not-found', detail: key })
        continue
      }
      // 委ねる closure の先が context のほかにも引数を取る関数なら、context を取る関数の中から引く。
      const handler = handlers.get(handlerName) ?? helpers.get(handlerName)
      if (!handler) {
        unresolved.push({ operationId, reason: 'handler-not-found', detail: handlerName })
        continue
      }

      const requestSchema = resolveSchema(jsonSchemaOf(operation.requestBody?.content), document)
      const declaredProperties = Object.keys(requestSchema?.properties ?? {})

      if (declaredProperties.length > 0) {
        const reader =
          requestReader(handler, helpers, contextFunctions) ??
          requestDecoder(handler, decoders) ??
          handler
        if (reader !== handler) {
          handler.requestType = reader.requestType
          handler.requestStruct = reader.requestStruct
        }
        if (handler.requestType === 'struct' && handler.requestStruct !== undefined) {
          // 無名の struct は、ハンドラーごとの名前を付けて欄の表に加える。
          const name = `anonymous_${handlerName}_request`
          const [fields] = collectGoStructFields(
            [{ path: handler.path, source: `type ${name} struct {${handler.requestStruct}}` }],
            structFields,
          ).values()
          if (fields) structFields.set(name, fields)
          handler.requestType = name
        }
        if (!handler.requestType) {
          unresolved.push({
            operationId,
            reason: 'request-type-not-found',
            detail: `${handler.path}:${handlerName}`,
          })
        } else {
          const structName = handler.requestType.replace(/^.*\./, '')
          if (!structFields.has(structName)) {
            unresolved.push({
              operationId,
              reason: 'request-struct-not-found',
              detail: handler.requestType,
            })
          } else {
            compareRequestObject(
              requestSchema,
              structName,
              handler.requestType,
              '',
              operationId,
              document,
              structFields,
              findings,
              new Set(),
            )
          }
        }

        // D2 needs only the contract: a name carried by the path or the query
        // string and repeated in the body is declared twice however the handler
        // reads it.
        const parameterNames = (operation.parameters ?? [])
          .filter((p) => p.in === 'path' || p.in === 'query')
          .map((p) => p.name ?? '')
        const duplicated = parameterNames.filter((name) => declaredProperties.includes(name)).sort()
        if (duplicated.length > 0) {
          findings.push({
            key: `D2 ${operationId}`,
            operationId,
            message: `D2 ${operationId}: ${duplicated.join(', ')} declared both as a path/query parameter and as a request body property`,
          })
        }
      }

      const responseSchema = successResponseSchema(operation, document)
      if (responseSchema) {
        const declaredKeys = Object.keys(responseSchema.properties ?? {})
        const writer = successWriter(handler, helpers, contextFunctions)
        // MarshalJSON を持つ型は、struct のタグが書く JSON を表さない。
        const responseFields =
          writer?.responseType && !customMarshal.has(writer.responseType)
            ? qualifiedStruct(structs, writer.responseType)
            : undefined
        const actualKeys =
          writer?.responseKeys ?? (responseFields ? [...responseFields.keys()] : undefined)
        if (!actualKeys) {
          unresolved.push({
            operationId,
            reason: 'response-not-a-literal',
            detail: `${handler.path}:${handlerName}`,
          })
        } else {
          const { onlyInA, onlyInB } = symmetricDifference(declaredKeys, actualKeys)
          if (onlyInA.length > 0) {
            findings.push({
              key: `D3 ${operationId}`,
              operationId,
              message: `D3 ${operationId}: the contract declares response keys the handler does not write: ${onlyInA.join(', ')}`,
            })
          }
          if (onlyInB.length > 0) {
            findings.push({
              key: `D3 ${operationId}`,
              operationId,
              message: `D3 ${operationId}: the handler writes response keys the contract does not declare: ${onlyInB.join(', ')}`,
            })
          }
        }
      }
    }
  }
  return { findings, unresolved }
}

/**
 * 成功応答の形を持つ定義。ハンドラーが本体で成功応答を書かないときは、context を渡した呼び出し先を
 * 読む。操作の型を受け取って複数の操作が共有する本体（エクスポート、ジョブなど）がこれに当たる。
 * 呼び出し先が成功応答を書き、その形がすべて一つに決まるときだけ使う。
 */
// context を受け取る定義があるのに一つに引けない呼び出しは、成功応答を書くかがわからないので判定しない。
function successWriter(
  handler: GoHandler,
  helpers: ReadonlyMap<string, GoHandler>,
  contextFunctions: ReadonlySet<string>,
): GoHandler | undefined {
  const writers = successWriters(handler, helpers, contextFunctions, 0)
  const [first] = writers ?? []
  const shapes = (writers ?? []).map(({ responseKeys, responseType }) => ({
    responseKeys,
    responseType,
  }))
  return first && sameShape(shapes) ? first : undefined
}

/**
 * 成功応答を書く定義の一覧。空の一覧は成功応答を書かないことを、undefined は判定できないことを表す。
 * 名前が一つに決まらない呼び出し先は、同じ名前の候補がどれも成功応答を書かないときだけ読み飛ばす。
 */
function successWriters(
  handler: GoHandler,
  helpers: ReadonlyMap<string, GoHandler>,
  contextFunctions: ReadonlySet<string>,
  depth: number,
  bound: readonly string[] = [],
): GoHandler[] | undefined {
  if (!handler.noSuccessWrite) return [handler]
  // 辿る先が残るときだけ深さを数える。呼び出しの連なり（認証、管理者の確認、スコープの確認）は深くなる。
  if (depth >= 8 && (handler.contextCalls?.length ?? 0) > 0) return undefined
  // 呼び出し元が渡した引数で、この定義の引数の名前を置き換える。状態コードを引数のまま受け渡す
  // 書き込み（`WriteProblem(c, status, ...)` が `WriteProblemBody(c, status, ...)` を呼ぶ形）を、
  // 外側の呼び出しが渡した定数で決めるためである。
  const substitute = (value: string) => {
    const index = handler.parameters?.indexOf(value) ?? -1
    return index >= 0 && bound[index] !== undefined ? bound[index] : value
  }
  const writers: GoHandler[] = []
  for (const name of handler.contextCalls ?? []) {
    const helper = helpers.get(`${goDirectory(handler.path)}/${name}`) ?? helpers.get(name)
    const calls = callArguments(handler.body, name).map((args) =>
      args.map((arg) => substitute(arg.trim())),
    )
    if (!helper) {
      if (!contextFunctions.has(name)) continue
      const candidates = sameNamed(helpers, name)
      if (candidates.length === 0) return undefined
      for (const candidate of candidates) {
        if (candidate === handler) continue
        for (const args of calls.length > 0 ? calls : [[]]) {
          if (candidate.deferredStatus && !writesNoSuccess(args[candidate.deferredStatus.index])) {
            return undefined
          }
          const found = successWriters(candidate, helpers, contextFunctions, depth + 1, args)
          if (found === undefined || found.length > 0) return undefined
        }
      }
      continue
    }
    if (helper === handler) continue
    if (calls.length === 0) return undefined
    for (const args of calls) {
      // 状態コードを引数で受け取る書き込みは、この呼び出しが渡す定数で決める。成功の定数なら成功の
      // 本文を書き、成功でない定数なら書かない。定数でなければ判定しない。
      if (helper.deferredStatus) {
        const status = args[helper.deferredStatus.index] ?? ''
        if (SUCCESS_STATUS.test(status)) {
          if (!helper.deferredStatus.shape) return undefined
          writers.push({ ...helper, ...helper.deferredStatus.shape, noSuccessWrite: false })
        } else if (!OTHER_STATUS.test(status)) {
          return undefined
        }
      }
      if (helper.noSuccessWrite) {
        // 辿った先が判定できなければ、ここも判定しない。書かないことと判定できないことを分ける。
        const nested = successWriters(helper, helpers, contextFunctions, depth + 1, args)
        if (nested === undefined) return undefined
        writers.push(...nested)
        continue
      }
      if (!helper.responseKeys && !helper.responseType) return undefined
      writers.push(helper)
    }
  }
  return writers
}

/** 状態コードの引数が、成功でない定数であるか。 */
function writesNoSuccess(status: string | undefined): boolean {
  return status !== undefined && !SUCCESS_STATUS.test(status) && OTHER_STATUS.test(status)
}

const sameNamedIndex = new WeakMap<ReadonlyMap<string, GoHandler>, Map<string, GoHandler[]>>()

/** 受け手の型まで含めて登録した、同じ名前の定義のすべて。 */
function sameNamed(helpers: ReadonlyMap<string, GoHandler>, name: string): GoHandler[] {
  let index = sameNamedIndex.get(helpers)
  if (!index) {
    index = new Map()
    for (const [key, helper] of helpers) {
      const short = /\/(?:\w+\.)?(\w+)$/.exec(key)?.[1]
      if (!short) continue
      const list = index.get(short) ?? []
      if (!list.includes(helper)) list.push(helper)
      index.set(short, list)
    }
    sameNamedIndex.set(helpers, index)
  }
  return index.get(name) ?? []
}

/** 引数のどこかに context を取り、error を返す関数とメソッドの名前。error を返さない関数は応答の書き込みを返せない。 */
function contextFunctionNames(files: GoFile[]): Set<string> {
  const names = new Set<string>()
  for (const file of files) {
    if (!file.source.includes('*echo.Context')) continue
    const code = maskGoNonCode(withoutGoComments(file.source))
    for (const match of code.matchAll(
      /func\s+(?:\([^)]*\)\s*)?(\w+)\s*\(([^)]*)\)\s*([^{\n]*)\{/g,
    )) {
      if (
        match[1] &&
        match[2]?.includes('*echo.Context') &&
        /(^|[^A-Za-z0-9_])error([^A-Za-z0-9_]|$)/.test(match[3] ?? '')
      )
        names.add(match[1])
    }
  }
  return names
}

/**
 * 要求を decode する定義。ハンドラーが本体で decode しないときは、context を渡した呼び出し先のうち
 * decode するものを読む。decode する呼び出し先が一つに決まり、context を受け取って error を返す
 * 呼び出し先がすべて引けるときだけ使う。
 */
function requestReader(
  handler: GoHandler,
  helpers: ReadonlyMap<string, GoHandler>,
  contextFunctions: ReadonlySet<string>,
  depth = 0,
): GoHandler | undefined {
  if (handler.requestType) return handler
  if (depth >= 3) return undefined
  const readers = new Set<GoHandler>()
  for (const name of handler.contextCalls ?? []) {
    const helper = helpers.get(`${goDirectory(handler.path)}/${name}`) ?? helpers.get(name)
    if (!helper) {
      if (contextFunctions.has(name)) return undefined
      continue
    }
    if (helper === handler) continue
    const reader = requestReader(helper, helpers, contextFunctions, depth + 1)
    if (reader) readers.add(reader)
  }
  return readers.size === 1 ? [...readers][0] : undefined
}

/** 応答の式の型を引く。どちらも `ディレクトリ:型名` を返す。 */
interface GoTypeResolver {
  typeOfCall: (expression: string) => string | undefined
  /** 呼び出しが map を返す関数なら、その map が持つキー。 */
  keysOfCall: (expression: string) => string[] | undefined
  qualify: (type: string) => string | undefined
  /** `ディレクトリ:型名` の struct の、Go の欄名の型。 */
  fieldType?: (type: string, field: string) => string | undefined
}

function qualifiedStruct(
  structs: ReadonlyMap<string, Map<string, Map<string, string>>>,
  qualified: string,
): Map<string, string> | undefined {
  const separator = qualified.lastIndexOf(':')
  return structs.get(qualified.slice(0, separator))?.get(qualified.slice(separator + 1))
}

/**
 * 入れ子の `{ ... }` の中身を除き、`{}` に縮める。無名の struct 型の欄（`Patch struct { ... } `json:"patch"``）を
 * 外側の struct の 1 行の欄として読み、内側の欄を外側の欄と取り違えないためである。
 */
function withoutNestedBraces(body: string): string {
  let depth = 0
  let out = ''
  for (const char of body) {
    if (char === '{') {
      if (depth === 0) out += char
      depth++
    } else if (char === '}') {
      depth--
      if (depth === 0) out += char
    } else if (depth === 0) {
      out += char
    }
  }
  return out
}

/**
 * struct 型の宣言の名前と、本文を開く `{` の位置。`type X struct {` のほか、`type ( ... )` の
 * まとめた宣言の直下にある `X struct {` も読む。
 */
function structDeclarations(source: string): Array<{ name: string; open: number }> {
  const code = maskGoNonCode(source)
  const declarations: Array<{ name: string; open: number }> = []
  for (const match of code.matchAll(/\btype\s+(\w+)\s+struct\s*\{/g)) {
    if (match[1]) declarations.push({ name: match[1], open: match.index + match[0].length - 1 })
  }
  for (const group of code.matchAll(/\btype\s*\(/g)) {
    const start = group.index + group[0].length - 1
    const inner = sliceBalanced(code, start, '()')
    if (inner === undefined) continue
    let depth = 0
    for (const entry of inner.matchAll(/(^|\n)\s*(\w+)\s+struct\s*\{|[{}]/g)) {
      if (entry[0] === '{') depth++
      else if (entry[0] === '}') depth--
      else {
        if (depth === 0 && entry[2]) {
          declarations.push({ name: entry[2], open: start + 1 + entry.index + entry[0].length - 1 })
        }
        depth++
      }
    }
  }
  return declarations
}

/**
 * map を返す関数ごとの、返す map のキー。関数の return がすべて同じ一つのローカルの map か、
 * ただ一つの map のリテラルを返すときだけ読む。キーは `ディレクトリ/関数名` で引く。
 */
function responseFunctionKeys(files: GoFile[]): Map<string, Array<string[] | undefined>> {
  // 結果が map か、先頭が map の組（`(map[string]any, error)`）の関数を読む。
  const signature =
    /^func\s+(?:\((\w+)\s+\*?(\w+)\)\s*)?(\w+)\s*\((?:[^()]|\([^()]*\))*\)\s*\(?\s*map\[string\][^{\n]*\{/gm
  const functions: Array<{
    key: string
    directory: string
    receiver?: string
    receiverType?: string
    body: string
    masked: string
  }> = []
  for (const file of files) {
    const source = withoutGoComments(file.source)
    const code = maskGoNonCode(source)
    for (const match of code.matchAll(signature)) {
      const open = match.index + match[0].length - 1
      const masked = sliceBalanced(code, open)
      if (masked === undefined) continue
      const directory = goDirectory(file.path)
      functions.push({
        key: `${directory}/${match[2] ? `${match[2]}.` : ''}${match[3]}`,
        directory,
        receiver: match[1],
        receiverType: match[2],
        body: source.slice(open + 1, open + 1 + masked.length),
        masked,
      })
    }
  }
  // 変換関数が別の変換関数を呼ぶことがあるので、引ける範囲が増えなくなるまで数回読み直す。
  let keys = new Map<string, Array<string[] | undefined>>()
  for (let round = 0; round < 3; round++) {
    const known = keys
    const next = new Map<string, Array<string[] | undefined>>()
    for (const fn of functions) {
      const resolver: GoTypeResolver = {
        typeOfCall: () => undefined,
        qualify: () => undefined,
        keysOfCall: (expression) => {
          const call = /^(?:(\w+)\.)?(\w+)\s*\(/.exec(expression)
          if (!call?.[2] || (call[1] && call[1] !== fn.receiver)) return undefined
          const args = sliceBalanced(maskGoNonCode(expression), call[0].length - 1, '()')
          if (args === undefined || call[0].length + args.length + 1 !== expression.length)
            return undefined
          const name = call[1] ? `${fn.receiverType}.${call[2]}` : call[2]
          const found = known.get(`${fn.directory}/${name}`)
          return found?.length === 1 ? found[0] : undefined
        },
      }
      next.set(fn.key, [...(next.get(fn.key) ?? []), returnedMapKeys(fn.body, fn.masked, resolver)])
    }
    keys = next
  }
  return keys
}

/**
 * 関数が返す map のキー。`nil` を返す return（エラーの経路）を除き、すべての return の先頭の値が
 * 同じキーの集合を持つときだけ読む。値は map のリテラル、ローカルの map、変換関数の呼び出しのどれかである。
 */
function returnedMapKeys(
  body: string,
  masked: string,
  types: GoTypeResolver,
): string[] | undefined {
  const shapes: string[][] = []
  for (const r of masked.matchAll(/\breturn\s+/g)) {
    const start = r.index + r[0].length
    const rest = body.slice(start)
    if (/^nil\b/.test(rest)) continue
    let keys = mapLiteralKeys(rest)
    if (!keys) {
      const call = /^(?:\w+\.)?\w+\s*\(/.exec(rest)
      const args = call ? sliceBalanced(masked.slice(start), call[0].length - 1, '()') : undefined
      if (call && args !== undefined) {
        keys = types.keysOfCall(rest.slice(0, call[0].length + args.length + 1))
      } else {
        const local = /^\w+(?=\s*(?:,|\n|;|\}|$))/.exec(rest)?.[0]
        keys = local ? localMapKeys(local, body, types) : undefined
      }
    }
    if (!keys) return undefined
    shapes.push([...keys].sort())
  }
  const [first] = shapes
  return first && shapes.every((shape) => shape.join() === first.join()) ? first : undefined
}

/** 式の先頭の map のリテラルが持つ最上位のキー。リテラルが式の全体でなくてもよい。 */
function mapLiteralKeys(expression: string): string[] | undefined {
  const literal = /^map\[string\](?:interface\{\}|[\w.[\]*]+)\{/.exec(expression)
  if (!literal) return undefined
  const open = literal[0].length - 1
  const inner = sliceBalanced(maskGoNonCode(expression), open)
  if (inner === undefined) return undefined
  return topLevelMapKeys(expression.slice(open + 1, open + 1 + inner.length))
}

/**
 * ローカルの map が持つキー。map のリテラルで一度だけ宣言し、ほかの使い方が文字列リテラルの
 * キーへの代入（`name["key"] = ...`）と、値として返すか書くことだけのときに読む。代入は条件の
 * 中でもよく、そのキーは任意のキーとして struct の omitempty と同じく比べる。別の関数へ渡す、
 * 動的なキーで書くなど、キーの集合を変えうる使い方があれば読まない。
 */
function localMapKeys(name: string, body: string, types: GoTypeResolver): string[] | undefined {
  const declaration = new RegExp(String.raw`\b${name}\s*(?:,\s*\w+\s*)*:=\s*`, 'g')
  const declarations = [...body.matchAll(declaration)]
  if (declarations.length !== 1 || !declarations[0]) return undefined
  const start = declarations[0].index + declarations[0][0].length
  const initial = body.slice(start)
  let keys = mapLiteralKeys(initial)
  let end = start
  if (keys) {
    const literal = /^map\[string\](?:interface\{\}|[\w.[\]*]+)\{/.exec(initial)?.[0] ?? ''
    end =
      start +
      literal.length +
      (sliceBalanced(maskGoNonCode(initial), literal.length - 1)?.length ?? 0) +
      1
  } else {
    // 呼び出しは複数行にわたりうるので、対応する `)` までを式とする。
    const callee = /^(?:\w+\.)?\w+\s*\(/.exec(initial)
    const args = callee
      ? sliceBalanced(maskGoNonCode(initial), callee[0].length - 1, '()')
      : undefined
    const call =
      callee && args !== undefined ? initial.slice(0, callee[0].length + args.length + 1) : ''
    keys = types.keysOfCall(call)
    end = start + call.length
  }
  if (!keys) return undefined
  const all = new Set(keys)
  const uses = new RegExp(String.raw`\b${name}\b`, 'g')
  for (const use of body.matchAll(uses)) {
    if (use.index < end && use.index >= declarations[0].index) continue
    const after = body.slice(use.index + name.length)
    // 文字列リテラルのキーの添字は、代入でも読み取りでもそのキーとして数える。読み取りは
    // キーの集合を変えないので、数えても多めに見積もるだけである。
    const assigned = /^\[\s*"([^"]+)"\s*\]/.exec(after)
    if (assigned?.[1]) {
      all.add(assigned[1])
      continue
    }
    const before = body.slice(0, use.index)
    if (
      (/(?:\breturn\s+|\bJSON\(\s*|\b(?:NoStoreJSON|ETagJSON|JSON)\([^()]*,\s*)$/.test(before) &&
        /^\s*(?:\)|\n|;|\}|$)/.test(after)) ||
      // 組の先頭として返す（`return response, nil`）。
      (/\breturn\s+$/.test(before) && /^\s*,/.test(after))
    ) {
      continue
    }
    return undefined
  }
  return [...all]
}

/** MarshalJSON のメソッドを持つ型。`ディレクトリ:型名` で表す。 */
function customMarshalTypes(files: GoFile[]): Set<string> {
  const types = new Set<string>()
  for (const file of files) {
    for (const match of file.source.matchAll(/^func\s+\(\w+\s+\*?(\w+)\)\s+MarshalJSON\(\)/gm)) {
      types.add(`${goDirectory(file.path)}:${match[1]}`)
    }
  }
  return types
}

/**
 * ハンドラーが要求の本文を渡して decode させる関数。`c.Request()` か、`c.Request()` から読んだ
 * ローカルを引数に取る呼び出しのうち、decode する定義が一つに決まるときだけ使う。
 */
function requestDecoder(
  handler: GoHandler,
  decoders: ReadonlyMap<string, GoHandler>,
): GoHandler | undefined {
  const code = maskGoNonCode(handler.body)
  const fromRequest = new Set(
    [...code.matchAll(/(?:^|\n)\s*(\w+)\s*(?:,\s*\w+\s*)*:=([^\n]*)/g)]
      .filter((line) => line[2]?.includes('c.Request()'))
      .flatMap((line) => (line[1] ? [line[1]] : [])),
  )
  const found = new Set<GoHandler>()
  for (const call of code.matchAll(/(?:\w+\.)?(\w+)\s*\(/g)) {
    const args = sliceBalanced(code, call.index + call[0].length - 1, '()')
    if (args === undefined || !call[1]) continue
    const carries = splitGoArguments(args).some((arg) => {
      const value = arg.trim()
      return value === 'c.Request()' || fromRequest.has(value)
    })
    if (!carries) continue
    const decoder = decoders.get(`${goDirectory(handler.path)}/${call[1]}`) ?? decoders.get(call[1])
    if (decoder?.requestType && decoder !== handler) found.add(decoder)
  }
  return found.size === 1 ? [...found][0] : undefined
}

/** 関数の宣言の引数の名前を、位置の順に返す。`a, b int` のようにまとめた宣言もそれぞれの位置に数える。 */
function parameterNames(signature: string, name: string): string[] {
  const open = signature.indexOf('(', signature.indexOf(name) + name.length)
  const inner = sliceBalanced(signature, open, '()')
  if (inner === undefined || inner.trim() === '') return []
  return splitGoArguments(inner).map((parameter) => /^\s*(\w+)/.exec(parameter)?.[1] ?? '')
}

/** 本体の中の、名前の関数またはメソッドの呼び出しごとの引数。 */
function callArguments(body: string, name: string): string[][] {
  const code = maskGoNonCode(body)
  const calls: string[][] = []
  for (const call of code.matchAll(
    new RegExp(String.raw`(?:^|[^\w.])(?:[\w.]*\.)?${name}\s*\(`, 'g'),
  )) {
    const open = call.index + call[0].length - 1
    const args = sliceBalanced(code, open, '()')
    if (args === undefined) continue
    calls.push(splitGoArguments(body.slice(open + 1, open + 1 + args.length)))
  }
  return calls
}

/**
 * 本体の中で一度だけ宣言した関数リテラル（`view := func(...) T { ... }`）を呼ぶ式の型。
 * 関数リテラルの明示した結果の型を使う。
 */
function closureResultType(
  expression: string,
  code: string,
  types: GoTypeResolver,
): string | undefined {
  const call = /^(\w+)\s*\(/.exec(expression)
  if (!call?.[1]) return undefined
  const args = sliceBalanced(maskGoNonCode(expression), call[0].length - 1, '()')
  if (args === undefined || call[0].length + args.length + 1 !== expression.length) return undefined
  const declarations = [
    ...code.matchAll(
      new RegExp(
        String.raw`\b${call[1]}\s*:=\s*func\s*\((?:[^()]|\([^()]*\))*\)\s*(\*?(?:\w+\.)?\w+)\s*\{`,
        'g',
      ),
    ),
  ]
  const result = declarations.length === 1 ? declarations[0]?.[1] : undefined
  return result ? types.qualify(result) : undefined
}

/** 型の分かるローカルの欄を選ぶ式（`view.Group`）の型。欄の型が struct の名前のときだけ引く。 */
function selectedFieldType(
  expression: string,
  code: string,
  before: number,
  types: GoTypeResolver,
): string | undefined {
  const selected = /^(\w+)\.(\w+)$/.exec(expression)
  if (!selected?.[1] || !selected[2] || !types.fieldType) return undefined
  const base = localResponseType(selected[1], code, before, types)
  return base ? types.fieldType(base, selected[2]) : undefined
}

/**
 * struct ごとの、Go の欄名と欄の型。型は `ディレクトリ:型名` で、名前の型（ポインターを含む）の欄だけを
 * 持つ。スライス、map、無名の struct の欄と、埋め込みは含めない。
 */
function structFieldTypes(files: GoFile[]): Map<string, Map<string, string>> {
  const directories = new Set(files.map((file) => goDirectory(file.path)))
  const types = new Map<string, Map<string, string>>()
  for (const file of files) {
    const imports = goImports(file.source, directories)
    for (const { name, open } of structDeclarations(file.source)) {
      const nested = sliceBalanced(file.source, open)
      if (nested === undefined) continue
      const fields = new Map<string, string>()
      for (const field of withoutNestedBraces(nested).matchAll(
        /^\s*([A-Za-z_]\w*)\s+\*?(?:(\w+)\.)?([A-Za-z_]\w*)\s*(?:`|$)/gm,
      )) {
        const [, fieldName, qualifier, typeName] = field
        const directory = qualifier ? imports.get(qualifier) : goDirectory(file.path)
        if (fieldName && typeName && directory !== undefined) {
          fields.set(fieldName, `${directory}:${typeName}`)
        }
      }
      types.set(`${goDirectory(file.path)}:${name}`, fields)
    }
  }
  return types
}
