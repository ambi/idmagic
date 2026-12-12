/**
 * Check that the status codes an operation declares are the ones its handler
 * and the guards in front of it actually write.
 *
 * Five of these were once closed by hand with the sweep left undone; a later
 * survey found that the disagreement is systemic rather than incidental — 401 was declared on
 * 10 operations and written by the admin guard on 250 of them. The rule the
 * contract now holds to lives in docs/design/application/api-guidelines.md, 「ステータスコードの宣言」.
 *
 * The chain is the existing one: operationId to route to handler. What is new here is
 * the reading rule, and it is the whole design. Only a holder of the echo
 * context can write a response, so only those functions are read. Within them,
 * two kinds of helper have to be told apart.
 *
 * A **guard** decides from the request standing in front of it — an origin, a
 * CSRF token, a role, a rate limit. Every branch of a guard is reachable
 * wherever it is called, so following it is sound.
 *
 * An **error mapper** decides from an error value the use case produced. Which
 * branch runs is settled somewhere this reader cannot see: following
 * WriteAccountError makes every account operation look able to answer 409
 * `mfa_already_enrolled`, which is drift that is not there. A mapper is
 * therefore not followed, and the operation that calls one is recorded as
 * partially read — its missing declarations are still reported, because those
 * were read, but nothing it declares is called over-declared.
 */

import type { GoFile } from './contract-drift.ts'
import { collectGroupPrefixes, collectRoutes, routeHandler, shapeIndex } from './contract-drift.ts'
import { goDirectory, maskGoNonCode, splitGoArguments, withoutGoComments } from './go-source.ts'

export type { GoFile }

/** `key` is `<rule> <operationId>`, so a finding reads the same after a rename. */
export type Finding = { key: string; operationId: string; message: string }

export type Unresolved = {
  operationId: string
  reason: 'route-not-found' | 'handler-not-found'
  detail: string
}

/** An operation whose writers were not all read, and the ones that stopped it. */
export type Unread = { operationId: string; writers: string[] }

export type StatusDriftResult = {
  findings: Finding[]
  unresolved: Unresolved[]
  unread: Unread[]
}

export type OpenAPIDocument = {
  paths?: Record<
    string,
    Record<string, { operationId?: string; responses?: Record<string, unknown> }>
  >
  components?: { schemas?: Record<string, unknown> }
}

/** A context-carrying function, with what it writes and what stopped the reader. */
export type Responder = {
  path: string
  statuses: Set<number>
  problemCodes: Map<number, Set<string>>
  unread: string[]
  /** 呼び出し先を 1 つに決められなかった前提判定。読み飛ばすと帰属が黙って欠ける。 */
  ambiguous: Ambiguity[]
  /** この名前を持つ定義の位置。2 つ以上あると、経路からどれを読むかを決められない。 */
  definitions: string[]
}

/** 字面から呼び出し先を 1 つに決められなかった呼び出しと、候補の定義位置。 */
export type Ambiguity = { name: string; candidates: string[] }

const HTTP_METHODS = ['get', 'post', 'put', 'patch', 'delete', 'head', 'options']

/**
 * net/http's status constants. Spelled out rather than derived: the checker must
 * fail to read a constant it does not know rather than guess a number for it.
 */
const STATUS: Record<string, number> = {
  StatusOK: 200,
  StatusCreated: 201,
  StatusAccepted: 202,
  StatusNoContent: 204,
  StatusMovedPermanently: 301,
  StatusFound: 302,
  StatusSeeOther: 303,
  StatusNotModified: 304,
  StatusTemporaryRedirect: 307,
  StatusPermanentRedirect: 308,
  StatusBadRequest: 400,
  StatusUnauthorized: 401,
  StatusForbidden: 403,
  StatusNotFound: 404,
  StatusMethodNotAllowed: 405,
  StatusNotAcceptable: 406,
  StatusConflict: 409,
  StatusGone: 410,
  StatusPreconditionFailed: 412,
  StatusRequestEntityTooLarge: 413,
  StatusUnsupportedMediaType: 415,
  StatusUnprocessableEntity: 422,
  StatusTooManyRequests: 429,
  StatusInternalServerError: 500,
  StatusNotImplemented: 501,
  StatusBadGateway: 502,
  StatusServiceUnavailable: 503,
  StatusGatewayTimeout: 504,
}

/**
 * The writers that take the status as an argument, so the caller settles it and
 * the callee never has to be read.
 *
 * echo's own methods, plus the two shared wrappers every context writes through.
 * `WriteProblem` and `NoStoreJSON` would be discovered anyway — they reach
 * `c.JSON` — but naming them keeps the reading rule the same whether or not
 * support_http happens to be among the files handed in.
 */
const STATUS_ARGUMENT = new Set([
  'WriteProblem',
  'NoStoreJSON',
  'ETagJSON',
  'JSON',
  'JSONBlob',
  'JSONPretty',
  'String',
  'NoContent',
  'Redirect',
  'Blob',
  'HTML',
  'HTMLBlob',
  'XML',
  'XMLBlob',
  'Stream',
  'NewHTTPError',
])

/**
 * エラー値で分岐しても、前提判定と同じく全分岐を読む定義の印。定義の doc コメントに書く。
 *
 * 写像の分岐がどの呼び出し元からも届くとき、または分岐の表が標準そのものであるときに付ける。
 * 前者は、隣の前提判定が返すエラーを写す関数（未認証の 401 と権限不足の 403）である。後者は、
 * エラーコードから状態コードが一つに決まるプロトコルのエラー応答（OAuth の RFC 6749 の 5.2 節、
 * SCIM の RFC 7644 の 3.12 節など）で、操作が分岐の一部に届かなくても、その状態コードの宣言は
 * 標準の範囲の宣言になる。検査器は関数の名前を知らず、この印だけを読む。
 */
const FOLLOW_DIRECTIVE = /^\/\/status:follow\b/m

/**
 * 応答を引数に取っても状態コードを書かない呼び出し。http.MaxBytesReader は本文の読み取りを制限するだけである。
 * 入れ子の引数（io.ReadAll(http.MaxBytesReader(c.Response(), ...))）にも当てる。
 */
const RESPONSE_WITHOUT_WRITE = /\bMaxBytesReader\(c\.Response\(\)/

/** 応答そのものを引数に渡す呼び出し。`c.Response().Header()` から読んだ値を渡すだけのものは含めない。 */
const HANDS_RESPONSE = /(^|,)\s*c\.Response\(\)\s*(,|$)/

/**
 * 操作ごとに生成した型付きの応答（backend/shared/http/contract_http）。
 * その型は宣言した状態コードごとに Status<NNN> のメソッドを持つので、メソッド名が状態コードを決める。
 */
const TYPED_RUNTIME = 'backend/shared/http/contract_http/'
const TYPED_STATUS = /^Status([1-5][0-9]{2})$/

const typedStatus = (name: string): number | undefined => {
  const code = TYPED_STATUS.exec(name)?.[1]
  return code === undefined ? undefined : Number(code)
}

/**
 * 500 is the shared error handler's answer to an error no handler mapped. It is
 * reachable from every operation and means the same thing on all of them, so
 * docs/design/application/api-guidelines.md keeps it out of the per-operation declaration: it is neither
 * demanded when written nor reported when declared.
 */
const PIPELINE = new Set([500])

/**
 * Statuses `support_http.ErrorHandler` can produce from a bare `return err`.
 * Whether the error that triggers one arises is a property of the use case, not
 * of the handler's text, so S2 never calls these over-declared. S1 still reports
 * them where the handler itself writes one.
 */
const ERROR_HANDLER = new Set([401, 403, 412, 422, 500])

/** The text between `source[open]` and its matching brace, braces excluded. */
function sliceBalanced(source: string, open: number, pair = '{}'): string | undefined {
  let depth = 0
  for (let i = open; i < source.length; i++) {
    if (source[i] === pair[0]) depth++
    else if (source[i] === pair[1]) {
      depth--
      if (depth === 0) return source.slice(open + 1, i)
    }
  }
  return undefined
}

/**
 * The brace that opens a function body, starting from the end of `func <name>`.
 *
 * The signature can carry braces of its own — `map[string]any`, `struct{}`,
 * `chan struct{}` — so the body brace is the first one outside parentheses and
 * brackets that is not opening a struct or interface type.
 */
function bodyBrace(source: string, from: number): number | undefined {
  let paren = 0
  let bracket = 0
  for (let i = from; i < source.length; i++) {
    const ch = source[i]
    if (ch === '(') paren++
    else if (ch === ')') paren--
    else if (ch === '[') bracket++
    else if (ch === ']') bracket--
    else if (ch === '{' && paren === 0 && bracket === 0) {
      const before = source.slice(Math.max(0, i - 12), i).trimEnd()
      if (!before.endsWith('struct') && !before.endsWith('interface')) return i
      const inner = sliceBalanced(source, i)
      if (inner === undefined) return undefined
      i += inner.length + 1
    } else if (ch === '\n' && paren === 0 && bracket === 0) {
      // A declaration with no body: an interface method, or a signature this
      // reader mis-split. Either way there is nothing to read.
      return undefined
    }
  }
  return undefined
}

type Definition = {
  name: string
  path: string
  /** Go ではディレクトリが 1 つのパッケージになるので、同じ名前の定義をこれで区別する。 */
  directory: string
  /** メソッドの受け手の変数名。関数と、受け手に名前のないメソッドでは undefined になる。 */
  receiver?: string
  body: string
  parameters: string
  /** doc コメントに `//status:follow` を持つ。 */
  follow: boolean
}

/** doc コメントに FOLLOW_DIRECTIVE を持つ関数とメソッドの名前。doc コメントは func の直前の連続した行コメントである。 */
function followedNames(source: string): Set<string> {
  const names = new Set<string>()
  for (const match of source.matchAll(
    /((?:^[ \t]*\/\/[^\n]*\n)+)func\s+(?:\([^)]*\)\s*)?(\w+)/gm,
  )) {
    const [, doc, name] = match
    if (doc && name && FOLLOW_DIRECTIVE.test(doc.replace(/^[ \t]+/gm, ''))) names.add(name)
  }
  return names
}

/**
 * Context-carrying function definitions, by name. A function that does not hold
 * the echo context cannot write a response, so a repository comparing an
 * upstream `resp.StatusCode` against `http.StatusNotFound` is never read as
 * writing a 404.
 */
function collectDefinitions(files: GoFile[]): Map<string, Definition[]> {
  const definitions = new Map<string, Definition[]>()
  for (const file of files) {
    if (!file.source.includes('*echo.Context')) continue
    const typedRuntime = file.path.includes(TYPED_RUNTIME)
    const follow = followedNames(file.source)
    const source = withoutGoComments(file.source)
    const code = maskGoNonCode(source)
    for (const match of code.matchAll(/^func\s+(?:\(([^)]*)\)\s*)?(\w+)/gm)) {
      const name = match[2]
      if (!name) continue
      const open = bodyBrace(code, match.index + match[0].length)
      if (open === undefined) continue
      const maskedBody = sliceBalanced(code, open)
      if (maskedBody === undefined) continue
      const body = source.slice(open + 1, open + 1 + maskedBody.length)
      const signature = code.slice(match.index, open)
      if (!signature.includes('*echo.Context')) continue
      const parametersAt = signature.indexOf('(', match[0].length - name.length)
      const parameters =
        parametersAt === -1 ? '' : (sliceBalanced(signature, parametersAt, '()') ?? '')
      // 型付きの応答の本文（Problem、JSON など）は、状態コードを受け取って書くクロージャーを返す。
      // 状態コードは呼び出し側の Status<NNN> が決めるので、Context を引数に取らない定義は読まない。
      if (typedRuntime && !parameters.includes('*echo.Context')) continue
      definitions.set(name, [
        ...(definitions.get(name) ?? []),
        {
          name,
          path: file.path,
          directory: goDirectory(file.path),
          receiver: match[1] === undefined ? undefined : /^\s*(\w+)\s+\*?\w/.exec(match[1])?.[1],
          body,
          parameters,
          follow: follow.has(name),
        },
      ])
    }
  }
  return definitions
}

/**
 * 本体に書かれた呼び出しと、括弧の対応で切り出した引数。
 *
 * `qualifier` は名前の前の `.` までの字面である。`d.Auth.requireAdmin(` なら
 * `d.Auth`、修飾のない `requireAdmin(` なら空文字、`c.Request().Context(` の
 * ように式の結果を受け手にする呼び出しなら `.` になる。
 */
type CallSite = { name: string; qualifier: string; args: string }

function callSites(body: string): CallSite[] {
  const sites: Array<CallSite & { at: number; end: number }> = []
  const code = maskGoNonCode(body)
  for (const match of code.matchAll(/([\w.]*\.)?(\w+)\s*\(/g)) {
    const name = match[2]
    if (!name) continue
    const open = match.index + match[0].length - 1
    // 式の結果のメソッド（`x().M(...)`）は修飾を `.` とする。context の Echo を通したものだけは区別する。
    const onEcho = match[1] === '.' && code.slice(0, match.index).endsWith('c.Echo()')
    const qualifier = onEcho
      ? 'c.Echo()'
      : match[1] === undefined
        ? ''
        : match[1].slice(0, -1) || '.'
    const maskedArgs = sliceBalanced(code, open, '()')
    if (maskedArgs !== undefined) {
      sites.push({
        name,
        qualifier,
        args: body.slice(open + 1, open + 1 + maskedArgs.length),
        at: match.index,
        end: open + 1 + maskedArgs.length,
      })
    }
  }
  // 型付きの応答の引数は本文の書き方（contract.JSON など）であり、状態コードを書かない。
  // 状態コードはそれを受け取る Status<NNN> が決めるので、引数の中の呼び出しは書き込みに数えない。
  const typedArgs = sites.filter((site) => typedStatus(site.name) !== undefined)
  return sites
    .filter(
      (site) =>
        !typedArgs.some((outer) => outer !== site && site.at > outer.at && site.at < outer.end),
    )
    .map(({ name, qualifier, args }) => ({ name, qualifier, args }))
}

/**
 * 呼び出しが届きうる定義。
 *
 * 修飾のない呼び出しは、同じパッケージの関数にしか届かない。呼び出し側の受け手の
 * 変数を通した呼び出しは、同じパッケージの定義を優先する。それ以外の修飾
 * （フィールド、パッケージ名、式の結果）は受け手の型を字面から決められないので、
 * 同じ名前の定義がすべて候補に残る。
 */
function candidatesFor(
  call: CallSite,
  caller: Definition,
  definitions: Map<string, Definition[]>,
): Definition[] {
  const named = definitions.get(call.name) ?? []
  const local = named.filter((definition) => definition.directory === caller.directory)
  if (call.qualifier === '') return local
  if (call.qualifier === caller.receiver && local.length > 0) return local
  return named
}

/**
 * エラー値を受け取る変換もたどる。操作ごとの到達性を判定するステータス検査と異なり、
 * ここで照合するのは Context 全体が持つコードの語彙である。
 */
export function collectReturnedProblemCodes(
  document: OpenAPIDocument,
  files: GoFile[],
): Map<string, Set<string>> {
  const routes = collectRoutes(files)
  const shapes = shapeIndex(routes)
  const prefixes = collectGroupPrefixes(files)
  const definitions = collectDefinitions(files)
  const { constants, tables } = problemCodeValues(files)
  const traced = new Map<Definition, Set<string>>()
  function trace(definition: Definition): Set<string> {
    const cached = traced.get(definition)
    if (cached) return cached
    const codes = new Set<string>()
    const pending = [definition]
    const seen = new Set<Definition>()
    while (pending.length > 0) {
      const caller = pending.pop()
      if (!caller || seen.has(caller)) continue
      seen.add(caller)
      for (const call of callSites(caller.body)) {
        if (call.name === 'WriteProblem' || call.name === 'NewProblem') {
          const expression = splitGoArguments(call.args)[2] ?? ''
          const literal = problemCodeLiteral(expression)
          if (literal) codes.add(literal)
          const values = constants.get(caller.directory + '/' + expression)
          if (values?.size === 1) for (const code of values) codes.add(code)
          const table = /^(\w+)\s*\[[^\]]+\]$/.exec(expression)?.[1]
          if (table)
            for (const code of tables.get(caller.directory + '/' + table) ?? []) codes.add(code)
          continue
        }
        const candidates = candidatesFor(call, caller, definitions)
        if (candidates.length === 1 && candidates[0]) pending.push(candidates[0])
      }
    }
    traced.set(definition, codes)
    return codes
  }
  const returned = new Map<string, Set<string>>()
  for (const [path, item] of Object.entries(document.paths ?? {})) {
    for (const [method, operation] of Object.entries(item)) {
      if (!operation.operationId || !HTTP_METHODS.includes(method)) continue
      const handler = routeHandler(method.toUpperCase() + ' ' + path, routes, shapes, prefixes)
      const candidates = handler ? definitions.get(handler) : undefined
      if (candidates?.length === 1 && candidates[0]) {
        returned.set(operation.operationId, trace(candidates[0]))
      }
    }
  }
  return returned
}

function problemCodeLiteral(expression: string): string | undefined {
  return /^(["`])([a-z0-9_]+)\1$/.exec(expression)?.[2]
}

function problemCodeValues(files: GoFile[]): {
  constants: Map<string, Set<string>>
  tables: Map<string, Set<string>>
} {
  const constants = new Map<string, Set<string>>()
  const tables = new Map<string, Set<string>>()
  for (const file of files) {
    const directory = goDirectory(file.path)
    const source = withoutGoComments(file.source)
    for (const match of source.matchAll(/^const +(\w+)(?: +string)? *= *"([a-z0-9_]+)" *$/gm)) {
      const key = directory + '/' + match[1]
      const values = constants.get(key) ?? new Set<string>()
      if (match[2]) values.add(match[2])
      constants.set(key, values)
    }
    const code = maskGoNonCode(source)
    for (const match of code.matchAll(/^var\s+(\w+)\s*=\s*map\[error\]string\s*\{/gm)) {
      const open = match.index + match[0].length - 1
      const body = sliceBalanced(code, open)
      if (!body) continue
      const entries = splitGoArguments(source.slice(open + 1, open + 1 + body.length))
      const values = entries.flatMap((entry) => {
        const rhs = /^[\w.]+\s*:\s*(.+)$/.exec(entry)?.[1]
        const literal = rhs && problemCodeLiteral(rhs)
        return literal ? [literal] : []
      })
      tables.set(directory + '/' + match[1], new Set(values))
    }
  }
  return { constants, tables }
}

function statusesIn(args: string): number[] {
  // コールバックや入れ子の呼び出しの定数は、その呼び出し自身の解析が扱う。
  // 外側の関数へ状態コードを直接渡したことにはしない。
  let direct = ''
  const pairs: Record<string, string> = { '(': '()', '[': '[]', '{': '{}' }
  for (let i = 0; i < args.length; i++) {
    const pair = pairs[args[i] ?? '']
    if (pair) {
      const inner = sliceBalanced(args, i, pair)
      if (inner !== undefined) {
        i += inner.length + 1
        direct += ' '
        continue
      }
    }
    direct += args[i]
  }
  const found: number[] = []
  for (const match of direct.matchAll(/http\.(Status\w+)/g)) {
    const code = STATUS[match[1] ?? '']
    if (code) found.push(code)
  }
  return found
}

function literalStatusArgument(call: CallSite): number | undefined {
  const typed = typedStatus(call.name)
  if (typed !== undefined) return typed
  if (!STATUS_ARGUMENT.has(call.name)) return undefined
  const [first, second] = splitGoArguments(call.args)
  // Echo 自身のメソッドは第 1 引数、共有の書き込み関数は context の直後に受け取る。
  const arg = ['WriteProblem', 'NoStoreJSON', 'ETagJSON'].includes(call.name) ? second : first
  return /^[1-5][0-9]{2}$/.test(arg ?? '') ? Number(arg) : undefined
}

/** Literal Problem Details codes whose status is settled at a WriteProblem call. */
function problemCodesIn(call: { name: string; args: string }): Array<[number, string]> {
  const typed = typedStatus(call.name)
  if (typed !== undefined) {
    const code = /\bProblem\(\s*"([a-z0-9_]+)"/.exec(call.args)?.[1]
    return code ? [[typed, code]] : []
  }
  if (call.name !== 'WriteProblem') return []
  const found: Array<[number, string]> = []
  for (const match of call.args.matchAll(/http\.(Status\w+)\s*,\s*"([a-z0-9_]+)"/g)) {
    const status = STATUS[match[1] ?? '']
    const code = match[2]
    if (status && code) found.push([status, code])
  }
  return found
}

/**
 * A guard decides from the request; a mapper decides from an error handed to it.
 * Taking an `error` parameter is what that looks like, and so is dispatching on
 * one — provisioning's `writeError` switches on `isNotFound(err)` rather than on
 * `errors.Is`, and is a mapper all the same.
 */
function isGuard(definition: Definition): boolean {
  if (definition.follow) return true
  return (
    !/(^|[\s,([])error([\s,)]|$)/.test(definition.parameters) &&
    !/\berrors\.(Is|As|AsType)\b/.test(definition.body)
  )
}

/**
 * Every context-carrying function, with the statuses it writes and the writers
 * that stopped the reader.
 *
 * A call settled by a constant at the call site — `WriteProblem(c,
 * http.StatusNotFound, ...)` — needs no reading of the callee. Only a call that
 * hands over the decision does, and that is where the guard/mapper split
 * applies.
 */
export function collectResponders(files: GoFile[]): Map<string, Responder> {
  const definitions = collectDefinitions(files)

  // 呼び出しの解決は定義ごとに一度だけ行う。同じ名前でも、呼び出し側の
  // パッケージと受け手によって届く定義が変わるためである。
  const sites = new Map<Definition, Array<CallSite & { candidates: Definition[] }>>()
  for (const found of definitions.values()) {
    for (const definition of found) {
      sites.set(
        definition,
        callSites(definition.body).map((call) => ({
          ...call,
          candidates: candidatesFor(call, definition, definitions),
        })),
      )
    }
  }

  // A definition is a writer when it reaches a response write. Grown from
  // echo's primitives until it stops changing, so a call to something that
  // never writes is not mistaken for a silent one that does.
  const writers = new Set<Definition>()
  // 状態コードを引数に取る書き手は、引数のない同名のメソッド（uuid の String() など）と区別する。
  const writes = (call: CallSite & { candidates: Definition[] }) =>
    (STATUS_ARGUMENT.has(call.name) && call.args.trim() !== '') ||
    typedStatus(call.name) !== undefined ||
    call.candidates.some((callee) => writers.has(callee))
  for (;;) {
    let grew = false
    for (const [definition, calls] of sites) {
      if (writers.has(definition)) continue
      if (calls.some(writes)) {
        writers.add(definition)
        grew = true
      }
    }
    if (!grew) break
  }

  // 型付きの変換：Status<NNN> か型付きの変換の呼び出しを含み、ほかの書き込みがすべて型付きの変換か前提判定の
  // 呼び出しである定義。操作の型を受け取って複数の操作が共有するハンドラーの本体もこれに当たる。
  // 書ける状態コードはコンパイラーが呼び出し元の操作の宣言に限るので、エラー値で分岐していても
  // 前提判定と同じく分岐をすべて読む。宣言漏れの誤報にはならず、宣言しすぎの判定では多めに数える。
  const typed = new Set<Definition>()
  for (;;) {
    let grew = false
    for (const [definition, calls] of sites) {
      if (typed.has(definition) || !writers.has(definition)) continue
      const written = calls.filter(writes)
      const settled =
        written.some(
          (call) =>
            typedStatus(call.name) !== undefined ||
            (call.candidates.length === 1 && typed.has(call.candidates[0] as Definition)),
        ) &&
        written.every((call) => {
          if (typedStatus(call.name) !== undefined) return true
          const [callee] = call.candidates
          return (
            call.candidates.length === 1 &&
            callee !== undefined &&
            (typed.has(callee) || isGuard(callee))
          )
        })
      if (settled) {
        typed.add(definition)
        grew = true
      }
    }
    if (!grew) break
  }

  const read = new Map<Definition, Responder>()
  const delegates = new Map<Definition, Definition[]>()
  const callers = new Map<Definition, Set<Definition>>()
  // 呼び出し側が状態コードを渡す前提判定。渡した値は呼び出し側が決めるが、引数によらず定数で書く分岐
  // （query の応答のリダイレクトに対する form_post の 200 など）の状態コードだけを受け継ぐ。
  const constantsOf = new Map<Definition, Definition[]>()
  for (const [definition, calls] of sites) {
    const statuses = new Set<number>()
    const problemCodes = new Map<number, Set<string>>()
    const unread = new Set<string>()
    const ambiguous: Ambiguity[] = []
    const followed = new Set<Definition>()
    const parameterised = new Set<Definition>()
    for (const call of calls) {
      for (const [status, code] of problemCodesIn(call)) {
        problemCodes.set(status, (problemCodes.get(status) ?? new Set()).add(code))
      }
      // Handing the raw response to something else — `ServeHTTP(c.Response(),
      // ...)` on /metrics — writes a status this reader never sees. Reading the
      // header off the context is not that: there the response object is the
      // receiver, not an argument.
      if (
        HANDS_RESPONSE.test(call.args) &&
        !RESPONSE_WITHOUT_WRITE.test(`${call.name}(${call.args}`)
      ) {
        unread.add(call.name)
        continue
      }
      // 定義の見つからない呼び出し（関数値のフィールドやインターフェースのメソッド）へ context を
      // そのまま渡すと、その先が書く状態コードはこの読み手に見えない。ただし、定義の引数で受け取った
      // 関数（呼び出し側が渡すクロージャーで、本文は呼び出し側で読む）と、context が持つ共有の
      // エラーハンドラー（`return err` と同じ写像）は除く。
      if (
        call.candidates.length === 0 &&
        !writes(call) &&
        /(^|,)\s*c\s*(,|$)/.test(call.args) &&
        !new RegExp(`(^|,)\\s*${call.name}\\s`).test(definition.parameters) &&
        !call.qualifier.startsWith('c.Echo()')
      ) {
        unread.add(call.name)
        continue
      }
      if (!writes(call)) continue
      const numeric = literalStatusArgument(call)
      const constants = numeric === undefined ? statusesIn(call.args) : [numeric]
      if (constants.length > 0) {
        for (const status of constants) statuses.add(status)
        const only = call.candidates.filter((callee) => callee !== definition)
        if (only.length === 1 && only[0] && isGuard(only[0])) parameterised.add(only[0])
        continue
      }
      if (STATUS_ARGUMENT.has(call.name)) {
        unread.add(call.name)
        continue
      }
      const callees = call.candidates.filter((callee) => callee !== definition)
      const [callee] = callees
      if (callee === undefined) continue
      if (callees.length === 1) {
        if (isGuard(callee) || typed.has(callee)) {
          followed.add(callee)
        } else unread.add(call.name)
        continue
      }
      // 候補がすべてエラー値で分岐するなら、1 つに決まっても読まないので結果は変わらない。
      // 前提判定が候補に入るときは、どれを読むかで帰属する状態コードが変わる。
      if (callees.some(isGuard)) {
        ambiguous.push({ name: call.name, candidates: callees.map((found) => found.path) })
      } else {
        unread.add(call.name)
      }
    }
    read.set(definition, {
      path: definition.path,
      statuses,
      problemCodes,
      unread: [...unread],
      ambiguous,
      definitions: (definitions.get(definition.name) ?? []).map((found) => found.path),
    })
    delegates.set(definition, [...followed])
    constantsOf.set(definition, [...parameterised])
    for (const callee of [...followed, ...parameterised]) {
      callers.set(callee, (callers.get(callee) ?? new Set()).add(definition))
    }
  }

  // A guard's statuses and its own unread writers belong to everything that
  // stands behind it. Iterated to a fixed point so a chain of thin guards —
  // requireWorkflowAdmin to requireAdmin to WriteAdminAccessError — carries all
  // the way through, and so a cycle terminates.
  const size = (responder: Responder) =>
    responder.statuses.size +
    responder.unread.length +
    responder.ambiguous.length +
    [...responder.problemCodes.values()].reduce((sum, codes) => sum + codes.size, 0)
  const work = [...read.keys()]
  while (work.length > 0) {
    const definition = work.pop() as Definition
    const responder = read.get(definition) as Responder
    const before = size(responder)
    for (const callee of delegates.get(definition) ?? []) {
      const target = read.get(callee)
      if (!target) continue
      for (const status of target.statuses) responder.statuses.add(status)
      for (const [status, codes] of target.problemCodes) {
        const own = responder.problemCodes.get(status) ?? new Set<string>()
        for (const code of codes) own.add(code)
        responder.problemCodes.set(status, own)
      }
      for (const writer of target.unread) {
        if (!responder.unread.includes(writer)) responder.unread.push(writer)
      }
      for (const entry of target.ambiguous) {
        if (!responder.ambiguous.some((own) => own.name === entry.name)) {
          responder.ambiguous.push(entry)
        }
      }
    }
    for (const callee of constantsOf.get(definition) ?? []) {
      for (const status of read.get(callee)?.statuses ?? []) responder.statuses.add(status)
    }
    if (size(responder) !== before) {
      for (const caller of callers.get(definition) ?? []) work.push(caller)
    }
  }

  // 経路の登録はハンドラーの名前しか持たないので、呼び出し側へは名前で渡す。
  // 同じ名前の定義が 2 つ以上あれば、どれを読んだ結果も渡さない。
  const responders = new Map<string, Responder>()
  for (const [name, found] of definitions) {
    const [only] = found
    const responder = found.length === 1 && only ? read.get(only) : undefined
    responders.set(
      name,
      responder ?? {
        path: '',
        statuses: new Set(),
        problemCodes: new Map(),
        unread: [],
        ambiguous: [],
        definitions: found.map((definition) => definition.path),
      },
    )
  }
  return responders
}

/** `/things/:id` and `/things/{id}` are the same route written twice. */
const sortNumbers = (values: Iterable<number>) => [...values].sort((a, b) => a - b)

function collectDeclaredProblemCodes(
  node: unknown,
  document: OpenAPIDocument,
  codes = new Set<string>(),
  seenRefs = new Set<string>(),
): Set<string> {
  if (Array.isArray(node)) {
    for (const value of node) collectDeclaredProblemCodes(value, document, codes, seenRefs)
    return codes
  }
  if (!node || typeof node !== 'object') return codes

  const record = node as Record<string, unknown>
  const ref = record.$ref
  if (typeof ref === 'string' && ref.startsWith('#/components/schemas/') && !seenRefs.has(ref)) {
    seenRefs.add(ref)
    const name = ref.slice('#/components/schemas/'.length)
    collectDeclaredProblemCodes(document.components?.schemas?.[name], document, codes, seenRefs)
  }
  if (typeof record.description === 'string') {
    for (const code of documentedProblemCodes(record.description)) codes.add(code)
  }
  for (const [key, value] of Object.entries(record)) {
    if (key !== '$ref' && key !== 'description') {
      collectDeclaredProblemCodes(value, document, codes, seenRefs)
    }
  }
  return codes
}

export function documentedProblemCodes(description: string): string[] {
  return Array.from(
    description.matchAll(/(?:urn:idmagic:error:|コードは\s*`?)([a-z0-9_]+)/g),
    (match) => match[1] ?? '',
  )
}

export function responseProblemCodes(
  response: unknown,
  document: OpenAPIDocument,
): Set<string> | undefined {
  if (!response || typeof response !== 'object') return undefined
  const content = (response as Record<string, unknown>).content
  if (!content || typeof content !== 'object') return undefined
  const problem = (content as Record<string, unknown>)['application/problem+json']
  if (!problem || typeof problem !== 'object') return undefined
  const schema = (problem as Record<string, unknown>).schema
  if (!schema) return undefined
  return collectDeclaredProblemCodes(schema, document)
}

/**
 * Compare every operation the contract declares against the statuses the Go that
 * serves it writes.
 */
export function diffStatusCodes(document: OpenAPIDocument, goFiles: GoFile[]): StatusDriftResult {
  const routes = collectRoutes(goFiles)
  const responders = collectResponders(goFiles)
  const shapes = shapeIndex(routes)
  const prefixes = collectGroupPrefixes(goFiles)

  const findings: Finding[] = []
  const unresolved: Unresolved[] = []
  const unread: Unread[] = []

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
      const responder = responders.get(handlerName)
      if (!responder) {
        unresolved.push({ operationId, reason: 'handler-not-found', detail: handlerName })
        continue
      }
      // Two functions of one name: the statuses read are the union of both, and
      // attributing another handler's 404 to this operation is exactly the
      // silent wrong answer this check exists to avoid. 件数に数えるだけでは
      // 検査が通ってしまうので、読めなかったことを失敗として報告する。
      if (responder.definitions.length > 1) {
        findings.push({
          key: `A1 ${operationId}`,
          operationId,
          message:
            `A1 ${operationId}: ${handlerName} is defined at ${responder.definitions.join(', ')}; ` +
            'the reader cannot tell which one the route registers',
        })
        continue
      }
      if (responder.ambiguous.length > 0) {
        const calls = responder.ambiguous
          .map((entry) => `${entry.name}, which is defined at ${entry.candidates.join(', ')}`)
          .join('; ')
        findings.push({
          key: `A1 ${operationId}`,
          operationId,
          message:
            `A1 ${operationId}: ${handlerName} calls ${calls}; ` +
            'the reader cannot tell which one runs',
        })
      }

      const declared = new Set(
        Object.keys(operation.responses ?? {})
          .map(Number)
          .filter((status) => Number.isFinite(status)),
      )
      const written = responder.statuses

      const missing = sortNumbers(written).filter(
        (status) => !declared.has(status) && !PIPELINE.has(status),
      )
      if (missing.length > 0) {
        findings.push({
          key: `S1 ${operationId}`,
          operationId,
          message:
            `S1 ${operationId}: ${handlerName} writes ${missing.join(', ')}, ` +
            'which the contract does not declare',
        })
      }

      const response403 = operation.responses?.['403']
      if (response403) {
        const declaredCodes = responseProblemCodes(response403, document)
        if (declaredCodes) {
          const missingCodes = [...(responder.problemCodes.get(403) ?? [])]
            .filter((code) => !declaredCodes.has(code))
            .sort()
          if (missingCodes.length > 0) {
            findings.push({
              key: `B1 ${operationId}`,
              operationId,
              message:
                `B1 ${operationId}: ${handlerName} can write 403 Problem Details code ` +
                `${missingCodes.join(', ')}, which the declared 403 body does not include`,
            })
          }
        }
      }

      if (responder.unread.length > 0) {
        unread.push({ operationId, writers: responder.unread })
        continue
      }
      if (responder.ambiguous.length > 0) continue

      const extra = sortNumbers(declared).filter(
        (status) => !written.has(status) && !ERROR_HANDLER.has(status),
      )
      if (extra.length > 0) {
        findings.push({
          key: `S2 ${operationId}`,
          operationId,
          message:
            `S2 ${operationId}: the contract declares ${extra.join(', ')}, ` +
            `which ${handlerName} never writes`,
        })
      }
    }
  }
  return { findings, unresolved, unread }
}
