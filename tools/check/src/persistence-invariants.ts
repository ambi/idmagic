/**
 * PostgreSQL アダプターが、不変条件を持つドメインの型を検証せずに書くか組み立てる箇所を見つける。
 *
 * ドメインの型のフィールドは公開されているので、ユースケースが検証した後にも書き換えられる。
 * 保存と復元の境界で必ず `Validate` を通すと、どの経路から来た状態も、保存した時点で条件を満たす
 * (docs/development/module-design.md の型の所有と不変条件)。
 *
 * 不変条件を持つ型は、`domain` パッケージで `Validate` メソッドを宣言した型とする。
 * 見るのは関数の中の呼び出しの有無だけで、実行の順序は `testing_invariants` を使う契約テストが確かめる。
 */

import type { GoFile } from './contract-drift.ts'
import { goDirectory, maskGoNonCode, splitGoArguments } from './go-source.ts'

export type InvariantBypass = {
  path: string
  function: string
  type: string
  kind: 'write' | 'restore'
}

type Parameter = { name: string; type: string }

type GoFunction = {
  path: string
  directory: string
  name: string
  parameters: Parameter[]
  /** 変更を受け取る関数の引数 (`change func(*T) (*T, error)`) が扱う、不変条件を持つ型。 */
  changes: string[]
  body: string
  /** 本文で値を組み立てる、不変条件を持つ型。 */
  builds: string[]
}

const FUNCTION = /^func\s*(?:\([^)]*\)\s*)?([A-Za-z_]\w*)\s*(?:\[[^\]]*\]\s*)?\(/gm
const IMPORT = /^\s*(?:import\s+)?(?:([A-Za-z_]\w*)\s+)?"([^"]+)"\s*$/gm
const TYPE_ALIAS = /^\s*(?:type\s+)?([A-Z]\w*)\s*=\s*([A-Za-z_]\w*)\.([A-Z]\w*)\s*$/gm
const EMBEDDED_TYPE = /^type\s+([A-Z]\w*)\s+struct\s*\{\n([\s\S]*?)^\}/gm
const VALIDATE_METHOD = /^func\s*\(\s*(?:\w+\s+)?\*?([A-Z]\w*)\s*\)\s*Validate\s*\(/gm

export function invariantBypasses(files: readonly GoFile[], modulePath: string): InvariantBypass[] {
  const types = invariantTypes(files, modulePath)
  const functions = files
    .filter(({ path }) => isAdapterSource(path))
    .flatMap((file) => functionsOf(file, types))
  const byDirectory = Map.groupBy(functions, (fn) => fn.directory)
  const bypasses: InvariantBypass[] = []
  for (const fn of functions) {
    const siblings = byDirectory.get(fn.directory) ?? []
    for (const type of new Set(unguardedTypes(fn, siblings))) {
      bypasses.push({ path: fn.path, function: fn.name, type: shortName(type), kind: 'write' })
    }
    if (validates(fn.body)) continue
    for (const type of new Set(fn.builds)) {
      if (validatesThroughCall(fn, type, siblings)) continue
      bypasses.push({ path: fn.path, function: fn.name, type: shortName(type), kind: 'restore' })
    }
  }
  return bypasses
}

function isAdapterSource(path: string): boolean {
  return /(?:^|\/)db_postgres\/[^/]+\.go$/.test(path) && !/(?:_test|\.sql)\.go$/.test(path)
}

function isDomainSource(path: string): boolean {
  return /(?:^|\/)domain\/[^/]+\.go$/.test(path) && !path.endsWith('_test.go')
}

/** 完全修飾名から、`Validate` を宣言した型の完全修飾名への対応。再公開した別名も同じ型へ解決する。 */
function invariantTypes(files: readonly GoFile[], modulePath: string): Map<string, string> {
  const types = new Map<string, string>()
  const aliases = new Map<string, string>()
  for (const { path, source } of files.filter((file) => isDomainSource(file.path))) {
    const pkg = `${modulePath}/${goDirectory(path)}`
    const code = maskGoNonCode(source)
    for (const match of code.matchAll(VALIDATE_METHOD)) {
      types.set(`${pkg}.${match[1]}`, `${pkg}.${match[1]}`)
    }
    // 埋め込んだ型の Validate は、外側の型のメソッドにもなる。
    for (const match of code.matchAll(EMBEDDED_TYPE)) {
      for (const embedded of match[2]!.matchAll(/^\s*\*?([A-Z]\w*)\s*$/gm)) {
        aliases.set(`${pkg}.${match[1]}`, `${pkg}.${embedded[1]}`)
      }
    }
    const imports = importsOf(source)
    for (const match of code.matchAll(TYPE_ALIAS)) {
      const target = imports.get(match[2]!)
      if (target) aliases.set(`${pkg}.${match[1]}`, `${target}.${match[3]}`)
    }
  }
  for (const name of aliases.keys()) {
    const seen = new Set<string>()
    let target: string | undefined = name
    while (target && !types.has(target) && !seen.has(target)) {
      seen.add(target)
      target = aliases.get(target)
    }
    const resolved = target && types.get(target)
    if (resolved) types.set(name, resolved)
  }
  return types
}

function importsOf(source: string): Map<string, string> {
  const imports = new Map<string, string>()
  for (const [, alias, path] of source.matchAll(IMPORT)) {
    imports.set(alias ?? path!.slice(path!.lastIndexOf('/') + 1), path!)
  }
  return imports
}

function functionsOf({ path, source }: GoFile, types: Map<string, string>): GoFunction[] {
  const code = maskGoNonCode(source)
  const imports = importsOf(source)
  const resolve = (qualifier: string, name: string): string | undefined => {
    const pkg = imports.get(qualifier)
    return pkg && types.get(`${pkg}.${name}`)
  }
  const functions: GoFunction[] = []
  for (const match of code.matchAll(FUNCTION)) {
    const open = match.index + match[0].length - 1
    const close = closing(code, open)
    const start = bodyStart(code, close + 1)
    if (start < 0) continue
    const body = code.slice(start, closing(code, start) + 1)
    const signature = code.slice(open + 1, close)
    functions.push({
      path,
      directory: goDirectory(path),
      name: match[1]!,
      parameters: parametersOf(signature, resolve),
      changes: changesOf(signature, resolve),
      body,
      builds: buildsOf(body, resolve),
    })
  }
  return functions
}

function closing(code: string, open: number): number {
  let depth = 0
  for (let index = open; index < code.length; index++) {
    const char = code.charAt(index)
    if ('({['.includes(char)) depth++
    else if (')}]'.includes(char) && --depth === 0) return index
  }
  return code.length - 1
}

/** 引数の並びの後から本文の `{` を探す。括弧で囲んだ結果の型は読み飛ばす。 */
function bodyStart(code: string, from: number): number {
  let index = from
  while (code.charAt(index) === ' ') index++
  if (code.charAt(index) === '(') index = closing(code, index) + 1
  const start = code.indexOf('{', index)
  const line = code.indexOf('\n', index)
  return start >= 0 && (line < 0 || start < line) ? start : -1
}

function parametersOf(
  source: string,
  resolve: (qualifier: string, name: string) => string | undefined,
): Parameter[] {
  const parameters: Parameter[] = []
  let pending: string[] = []
  for (const argument of splitGoArguments(source)) {
    const [name, ...rest] = argument.split(/\s+/)
    if (!name) continue
    pending.push(name)
    if (rest.length === 0) continue
    const match = rest.join(' ').match(/^(?:\.\.\.|\[\])?\*?([A-Za-z_]\w*)\.([A-Z]\w*)$/)
    const type = match && resolve(match[1]!, match[2]!)
    if (type) parameters.push(...pending.map((parameter) => ({ name: parameter, type })))
    pending = []
  }
  return parameters
}

function changesOf(
  source: string,
  resolve: (qualifier: string, name: string) => string | undefined,
): string[] {
  return splitGoArguments(source)
    .filter((argument) => /^\w+\s+func\s*\(/.test(argument))
    .flatMap((argument) =>
      [...argument.matchAll(/([A-Za-z_]\w*)\.([A-Z]\w*)/g)].flatMap(
        ([, qualifier, name]) => resolve(qualifier!, name!) ?? [],
      ),
    )
}

function buildsOf(
  body: string,
  resolve: (qualifier: string, name: string) => string | undefined,
): string[] {
  const literal = /(?<![\w\].*])([A-Za-z_]\w*)\.([A-Z]\w*)\{(?!\s*\})/g
  const variable = /\bvar\s+\w+\s+([A-Za-z_]\w*)\.([A-Z]\w*)\b/g
  return [...body.matchAll(literal), ...body.matchAll(variable)].flatMap(
    ([, qualifier, name]) => resolve(qualifier!, name!) ?? [],
  )
}

function validates(body: string): boolean {
  return /\.Validate\(/.test(body)
}

/** 組み立てた値を渡す先の関数が、その型を検証するかを返す。 */
function validatesThroughCall(
  fn: GoFunction,
  type: string,
  siblings: readonly GoFunction[],
): boolean {
  return siblings.some(
    (callee) =>
      callee !== fn &&
      new RegExp(`\\b${callee.name}\\(`).test(fn.body) &&
      callee.parameters.some(
        (parameter) => parameter.type === type && guards(callee, parameter, siblings, new Set()),
      ),
  )
}

/** 引数で受け取った型のうち、自身も、値を渡す先の関数も検証しないものを返す。 */
function unguardedTypes(fn: GoFunction, siblings: readonly GoFunction[]): string[] {
  const exported = /^[A-Z]/.test(fn.name)
  if (fn.parameters.length > 0) {
    // 公開しない補助関数は、それを呼ぶ関数の側で確かめる。
    return exported
      ? fn.parameters
          .filter((parameter) => !guards(fn, parameter, siblings, new Set()))
          .map(({ type }) => type)
      : []
  }
  // 変更を関数で受け取る更新は、変更の結果を検証するか、検証する補助関数へ渡す。
  const changed =
    exported && !validates(fn.body)
      ? fn.changes.filter((type) => !validatesThroughCall(fn, type, siblings))
      : []
  // 変更の型に名前が付いているか、値が別の型の項目に入っていると、引数から型を読めない。書き込む補助関数の呼び出しからも
  // 確かめる。本文が検証した値を渡す呼び出しは除く。
  const validated = [...fn.body.matchAll(/([\w.]+)\.Validate\(/g)].map((match) => match[1]!)
  const written = calledSiblings(fn, siblings)
    .filter((callee) => !passes(fn.body, callee.name, validated))
    .flatMap((callee) =>
      callee.parameters
        .filter((parameter) => !guards(callee, parameter, siblings, new Set()))
        .map(({ type }) => type),
    )
  return [...changed, ...written]
}

function calledSiblings(fn: GoFunction, siblings: readonly GoFunction[]): GoFunction[] {
  return siblings.filter(
    (other) =>
      other !== fn &&
      /^[a-z]/.test(other.name) &&
      other.parameters.length > 0 &&
      /Params\{/.test(other.body) &&
      new RegExp(`\\b${other.name}\\(`).test(fn.body),
  )
}

function guards(
  fn: GoFunction,
  parameter: Parameter,
  siblings: readonly GoFunction[],
  visited: Set<GoFunction>,
): boolean {
  if (visited.has(fn)) return false
  visited.add(fn)
  const names = [parameter.name]
  const element = new RegExp(`\\bfor\\s+\\w+,\\s*(\\w+)\\s*:=\\s*range\\s+${parameter.name}\\b`)
  const item = fn.body.match(element)?.[1]
  if (item) names.push(item)
  if (names.some((name) => new RegExp(`\\b${name}\\.Validate\\(`).test(fn.body))) return true
  return siblings.some((callee) => {
    const received = callee.parameters.filter(({ type }) => type === parameter.type)
    return (
      callee !== fn &&
      received.length > 0 &&
      passes(fn.body, callee.name, names) &&
      received.every((target) => guards(callee, target, siblings, new Set(visited)))
    )
  })
}

/** 本文が、値を引数に渡して callee を呼ぶかを返す。 */
function passes(body: string, callee: string, names: readonly string[]): boolean {
  for (const match of body.matchAll(new RegExp(`\\b${callee}\\(`, 'g'))) {
    const open = match.index + match[0].length - 1
    const args = splitGoArguments(body.slice(open + 1, closing(body, open)))
    if (args.some((arg) => names.includes(arg.replace(/^[&*]/, '')))) return true
  }
  return false
}

function shortName(type: string): string {
  return type.slice(type.lastIndexOf('.') + 1)
}
