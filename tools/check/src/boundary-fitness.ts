/**
 * 論理アーキテクチャの責務表を宣言として読み、Go の import がモジュール間の依存規則を守るかを判定する。
 *
 * 規則は公開範囲、モジュール単位の非循環、共有ライブラリと組み立て地点の制約だけであり、
 * A から B への依存を個別に許可する一覧は持たず、すべてのモジュールへ共通規則を適用する。根拠は
 * `docs/design/application/backend.md` が定める。
 */

import { GO_TREES, inGoTree } from '../../workspace/src/go-trees.ts'
import { tableRowCells } from './markdown-table.ts'

export type ModuleDefinition = {
  name: string
  /** 実装パスの接頭辞。HTTP 契約で接続するモジュールは Go パッケージを持たない。 */
  packagePrefixes: string[]
  /** バックエンド設計で公開を宣言したパッケージ。 */
  publicPackages: string[]
}

export type ArchitectureModel = {
  modules: ModuleDefinition[]
  compositionPrefixes: string[]
}

export type GoSource = {
  path: string
  source: string
}

export type BoundaryViolationKind =
  | 'private-import'
  | 'module-cycle'
  | 'shared-dependency'
  | 'composition-import'
  | 'table-write'
  | 'standalone-gateway'

export type BoundaryViolation = {
  id: string
  kind: BoundaryViolationKind
  sourceModule: string
  targetModule?: string
  path: string
  message: string
}

/** 違反の一覧と、宣言や SQL を読めなかった入力の誤り。 */
export type BoundaryAnalysis = {
  violations: BoundaryViolation[]
  diagnostics: string[]
  /** モジュール間の import の辺。重複を除き、名前の順に並べる。 */
  dependencies: ModuleDependency[]
}

/** 組み立て地点の名前。違反の出所として表示する。 */
export const COMPOSITION_NAME = 'System'

/** 共有ライブラリの名前。テーブルの所有者「共通基盤」とは別に、import の出所として表示する。 */
export const SHARED_LIBRARY_NAME = 'shared'

/** 製品ごとの共有ライブラリ。Gateway の側は、Gateway のモジュールだけが使う。 */
const SHARED_PREFIXES = ['idmagic/shared', 'mcpgateway/internal/shared']

export const RESPONSIBILITY_HEADER = '| モジュール | 実装パス | 責務 |'
const PUBLICATION_HEADER = '| モジュール | 公開方式 | 公開パッケージ |'
const GATEWAY_SHARED_HEADER = '| MCP Gateway も使う共有ライブラリ | 用途 |'
const COMBINED_RESPONSIBILITY_HEADER =
  '| モジュール | 公開方式 | 公開パッケージ | 実装パス | 責務 |'

const EARLIER_RESPONSIBILITY_HEADER =
  '| モジュール | 公開方式 | 公開パッケージ | Go パッケージ | 責務 |'

/** 責務表の見出し。実装パスと公開方式を一つの表に持つ旧い形式も読む。 */
export function isResponsibilityHeader(line: string): boolean {
  return [
    RESPONSIBILITY_HEADER,
    COMBINED_RESPONSIBILITY_HEADER,
    EARLIER_RESPONSIBILITY_HEADER,
  ].includes(line.trim())
}

type PackageOwner =
  | { kind: 'module'; module: ModuleDefinition; prefix: string }
  | { kind: 'composition' }
  | { kind: 'shared' }

export type ModuleDependency = {
  sourceModule: string
  targetModule: string
}

/** 責務表の行を、表と行の現れる順に返す。責務表がなければ `undefined` を返す。 */
function tableRows(markdown: string, isHeader: (line: string) => boolean): string[] | undefined {
  const lines = markdown.split(/\r?\n/)
  const headerIndexes = lines.flatMap((line, index) => (isHeader(line) ? [index] : []))
  if (headerIndexes.length === 0) return undefined
  return headerIndexes.flatMap((headerIndex) => {
    const end = lines.findIndex(
      (line, index) => index > headerIndex + 1 && !line.trim().startsWith('|'),
    )
    return lines.slice(headerIndex + 2, end < 0 ? undefined : end)
  })
}

/**
 * 責務表の各モジュールを、その行の表の直前の `###` 見出し（基盤、アイデンティティなどの区分）に対応させる。
 * データベース設計はテーブル一覧をこの区分で分ける。
 */
export function responsibilityCategories(markdown: string): Map<string, string> {
  return new Map(
    responsibilityEntries(markdown).flatMap(({ name, category }) =>
      category ? [[name, category]] : [],
    ),
  )
}

export type ResponsibilityEntry = {
  name: string
  /** モジュール設計文書のディレクトリ。行が入口を張っていなければ空。 */
  directory: string
  /** 表を収める見出し。区分に分けていない表では空。 */
  category: string
}

/**
 * 責務表の行を、表の順に返す。
 * 表の順は区分ごとに読む順序でもあるので、生成サイトはこの順と区分でモジュールを並べる。
 */
export function responsibilityEntries(markdown: string): ResponsibilityEntry[] {
  const entries: ResponsibilityEntry[] = []
  let category = ''
  let inTable = false
  for (const line of markdown.split(/\r?\n/)) {
    const heading = line.match(/^(#{1,3}) (.*)$/)
    if (heading) category = heading[1] === '###' ? (heading[2] ?? '').trim() : ''
    if (isResponsibilityHeader(line)) {
      inTable = true
      continue
    }
    if (!line.trim().startsWith('|')) {
      inTable = false
      continue
    }
    const cell = inTable ? (tableRowCells(line)[0] ?? '') : ''
    const name = cell.match(/^\[([^\]]+)\]/)?.[1]?.trim()
    const directory = cell.match(/^\[[^\]]+\]\(([^)/]+)\/README\.md\)/)?.[1] ?? ''
    if (name) entries.push({ name, directory, category })
  }
  return entries
}

/**
 * 責務表から実装範囲と組み立て地点を、バックエンド設計から公開方式と公開パッケージを読む。
 * Go の `internal` と、Go の内部型を共有せず HTTP 契約で接続する実装を分ける。
 * 責務表は区分ごとに同じ見出しの表へ分けてよく、見出しが一致する表をすべて読む。
 */
export function parseLogicalArchitecture(markdown: string, backend = ''): ArchitectureModel {
  const rows = tableRows(markdown, isResponsibilityHeader)
  if (rows === undefined) {
    throw new Error('logical architecture must contain the module responsibility table')
  }
  const modules: ModuleDefinition[] = []
  let compositionPrefixes: string[] = []
  const lines = markdown.split(/\r?\n/).map((line) => line.trim())
  const separate = lines.includes(RESPONSIBILITY_HEADER)
  const hasImplementationPaths = separate || lines.includes(COMBINED_RESPONSIBILITY_HEADER)
  const publications = new Map<string, string[]>()
  if (separate) {
    const declarations = tableRows(backend, (line) => line.trim() === PUBLICATION_HEADER)
    if (!declarations) throw new Error('backend design must contain the module publication table')
    for (const declaration of declarations) {
      const [name = '', ...publication] = tableRowCells(declaration)
      if (!name || publications.has(name)) {
        throw new Error(`duplicate or empty module publication: ${name}`)
      }
      publications.set(name, publication)
    }
  }
  for (const line of rows) {
    const row = tableRowCells(line)
    const name = row[0]?.match(/^\[([^\]]+)\]/)?.[1]?.trim()
    if (!name) continue
    const packages = repositoryPaths(row[separate ? 1 : 3] ?? '')
    if (name === COMPOSITION_NAME) {
      if (hasImplementationPaths && packages.some((path) => !isGoPath(path))) {
        throw new Error(`${name}: composition points must declare only Go implementation paths`)
      }
      compositionPrefixes = packages.filter(isGoPath)
      continue
    }
    const publication = separate ? publications.get(name) : row.slice(1, 3)
    if (!publication) throw new Error(`${name}: module publication is missing`)
    publications.delete(name)
    const mode = publication[0]?.replace(/`/g, '').trim()
    const publicPackages = repositoryPaths(publication[1] ?? '')
    if (mode === 'HTTP') {
      if (packages.length === 0) {
        throw new Error(`${name}: the responsibility table must declare an implementation path`)
      }
      if (packages.some(isGoPath)) {
        throw new Error(`${name}: HTTP modules must not declare Go implementation paths`)
      }
      if (publicPackages.length > 0) {
        throw new Error(`${name}: HTTP modules must not declare public Go packages`)
      }
      modules.push({ name, packagePrefixes: packages, publicPackages })
      continue
    }
    if (packages.length === 0) {
      throw new Error(`${name}: the responsibility table must declare a Go package`)
    }
    if (mode !== 'internal') {
      throw new Error(`${name}: publication mode must be internal`)
    }
    if (packages.some((path) => !isGoPath(path))) {
      throw new Error(`${name}: internal modules must declare only Go implementation paths`)
    }
    for (const declared of publicPackages) {
      const prefix = packages.find((candidate) => within(declared, candidate))
      if (!prefix) throw new Error(`${name}: public package ${declared} is outside the module`)
      if (declared.slice(prefix.length).split('/').includes('internal')) {
        throw new Error(`${name}: ${declared} is below internal/ and cannot be public`)
      }
    }
    modules.push({ name, packagePrefixes: packages, publicPackages })
  }
  if (publications.size > 0)
    throw new Error(
      `module publications have no responsibility row: ${[...publications.keys()].join(', ')}`,
    )
  if (modules.length === 0) {
    throw new Error('the module responsibility table declares no module')
  }
  validateAssignments(modules, compositionPrefixes)
  modules.sort((left, right) => left.name.localeCompare(right.name))
  return { modules, compositionPrefixes: [...compositionPrefixes].sort() }
}

/** MCP Gateway が使ってよい共有ライブラリを、バックエンド設計の表から読む。表がなければ空を返す。 */
export function gatewaySharedPackages(backend: string): string[] {
  const rows = tableRows(backend, (line) => line.trim() === GATEWAY_SHARED_HEADER) ?? []
  return rows.flatMap((row) => repositoryPaths(tableRowCells(row)[0] ?? ''))
}

/** 本番の Go ソースから依存規則の違反と、分類できない入力を求める。 */
export function findBoundaryViolations(input: {
  modulePath: string
  architecture: ArchitectureModel
  sources: readonly GoSource[]
}): BoundaryAnalysis {
  const { architecture } = input
  const violations: BoundaryViolation[] = []
  const diagnostics: string[] = []
  const dependencies: ModuleDependency[] = []
  const packages = new Set(input.sources.map((source) => packageForFile(source.path)))

  for (const packagePath of [...packages].sort()) {
    if (!ownerOf(packagePath, architecture)) {
      diagnostics.push(
        `${packagePath}: production package belongs to no module, composition point, or shared library`,
      )
    }
  }
  diagnostics.push(...publicationDiagnostics(architecture, packages))

  for (const source of input.sources) {
    const sourcePackage = packageForFile(source.path)
    const sourceOwner = ownerOf(sourcePackage, architecture)
    if (!sourceOwner) continue
    for (const imported of goImportPaths(source.source)) {
      const targetPackage = repositoryImport(input.modulePath, imported)
      if (!targetPackage) continue
      const targetOwner = ownerOf(targetPackage, architecture)
      if (!targetOwner) continue
      const violation = importViolation(sourcePackage, sourceOwner, targetPackage, targetOwner)
      if (violation) violations.push(violation)
      if (
        sourceOwner.kind === 'module' &&
        targetOwner.kind === 'module' &&
        sourceOwner.module.name !== targetOwner.module.name
      ) {
        dependencies.push({
          sourceModule: sourceOwner.module.name,
          targetModule: targetOwner.module.name,
        })
      }
    }
  }

  violations.push(...cycleViolations(dependencies))
  return {
    violations: [
      ...new Map(violations.map((violation) => [violation.id, violation])).values(),
    ].sort(compareById),
    diagnostics,
    dependencies: [
      ...new Map(
        dependencies.map((edge) => [`${edge.sourceModule}\n${edge.targetModule}`, edge]),
      ).values(),
    ].sort(
      (left, right) =>
        left.sourceModule.localeCompare(right.sourceModule) ||
        left.targetModule.localeCompare(right.targetModule),
    ),
  }
}

/** パッケージがどのモジュール、組み立て地点、共有ライブラリに属するか。組み立て地点を先に照合する。 */
export function ownerOf(path: string, architecture: ArchitectureModel): PackageOwner | undefined {
  if (architecture.compositionPrefixes.some((prefix) => within(path, prefix))) {
    return { kind: 'composition' }
  }
  if (isShared(path)) return { kind: 'shared' }
  const match = architecture.modules
    .flatMap((module) => module.packagePrefixes.map((prefix) => ({ module, prefix })))
    .filter(({ prefix }) => within(path, prefix))
    .sort((left, right) => right.prefix.length - left.prefix.length)[0]
  return match && { kind: 'module', ...match }
}

export function compareById(left: { id: string }, right: { id: string }): number {
  return left.id.localeCompare(right.id)
}

/** ディレクトリ区画で照合する。`idmagic/cmd` は `idmagic/cmdx` を含めない。 */
function within(path: string, prefix: string): boolean {
  return path === prefix || path.startsWith(`${prefix}/`)
}

function isShared(path: string): boolean {
  return SHARED_PREFIXES.some((prefix) => within(path, prefix))
}

function isGoPath(path: string): boolean {
  return inGoTree(path) || GO_TREES.some((tree) => path === tree)
}

function repositoryPaths(cell: string): string[] {
  return [...cell.matchAll(/`([^`]+)`/g)]
    .map((match) => normalizeRepositoryPath(match[1] ?? ''))
    .sort()
}

function normalizeRepositoryPath(path: string): string {
  return path.replace(/^\.\//, '').replace(/\/+$/, '')
}

function validateAssignments(
  modules: readonly ModuleDefinition[],
  compositionPrefixes: readonly string[],
): void {
  const seenNames = new Set<string>()
  for (const module of modules) {
    if (seenNames.has(module.name)) {
      throw new Error(`${module.name}: the responsibility table repeats a module name`)
    }
    seenNames.add(module.name)
  }
  const seenPrefixes = new Set<string>()
  for (const prefix of [
    ...compositionPrefixes,
    ...modules.flatMap((module) => module.packagePrefixes),
  ]) {
    if (seenPrefixes.has(prefix)) throw new Error(`${prefix} is assigned more than once`)
    seenPrefixes.add(prefix)
  }
  for (const module of modules) {
    for (const prefix of module.packagePrefixes) {
      if (isShared(prefix) || compositionPrefixes.some((c) => within(prefix, c))) {
        throw new Error(
          `${module.name}: ${prefix} belongs to a shared library or composition point`,
        )
      }
    }
  }
}

/** 公開パッケージの宣言と、実在するパッケージの食い違いを返す。 */
function publicationDiagnostics(
  architecture: ArchitectureModel,
  packages: ReadonlySet<string>,
): string[] {
  const diagnostics: string[] = []
  for (const module of architecture.modules) {
    for (const declared of module.publicPackages) {
      if (!packages.has(declared)) {
        diagnostics.push(
          `${module.name}: ${declared} is declared public but has no production Go file`,
        )
      }
    }
    for (const packagePath of [...packages].sort()) {
      const owner = ownerOf(packagePath, architecture)
      if (owner?.kind !== 'module' || owner.module.name !== module.name) continue
      if (packagePath === owner.prefix || module.publicPackages.includes(packagePath)) continue
      if (packagePath.slice(owner.prefix.length).split('/').includes('internal')) continue
      diagnostics.push(
        `${module.name}: ${packagePath} is outside internal/ but is neither the root nor a declared public package`,
      )
    }
  }
  return diagnostics
}

/** ほかのモジュールが import できるか。ルートパッケージは組み立て地点だけに公開する。 */
function isPublicPackage(path: string, owner: Extract<PackageOwner, { kind: 'module' }>): boolean {
  return path !== owner.prefix && owner.module.publicPackages.includes(path)
}

function importViolation(
  sourcePackage: string,
  source: PackageOwner,
  targetPackage: string,
  target: PackageOwner,
): BoundaryViolation | undefined {
  const sourceName = ownerName(source)
  if (target.kind === 'composition') {
    if (source.kind === 'composition') return undefined
    return {
      id: `composition-import:${sourcePackage}->${targetPackage}`,
      kind: 'composition-import',
      sourceModule: sourceName,
      path: `${sourcePackage} -> ${targetPackage}`,
      message: `${sourcePackage} imports composition point ${targetPackage}`,
    }
  }
  if (target.kind === 'shared') return undefined
  const targetName = target.module.name
  if (source.kind === 'shared') {
    return {
      id: `shared-dependency:${sourcePackage}->${targetName}`,
      kind: 'shared-dependency',
      sourceModule: SHARED_LIBRARY_NAME,
      targetModule: targetName,
      path: `${sourcePackage} -> ${targetName}`,
      message: `shared library ${sourcePackage} depends on module ${targetName}`,
    }
  }
  if (source.kind === 'module' && source.module.name === targetName) return undefined
  if (isPublicPackage(targetPackage, target)) return undefined
  if (source.kind === 'composition' && targetPackage === target.prefix) return undefined
  return {
    id: `private-import:${sourceName}:${sourcePackage}->${targetPackage}`,
    kind: 'private-import',
    sourceModule: sourceName,
    targetModule: targetName,
    path: `${sourcePackage} -> ${targetPackage}`,
    message: `${sourceName} imports private package ${targetPackage} from ${targetName}`,
  }
}

function ownerName(owner: PackageOwner): string {
  if (owner.kind === 'module') return owner.module.name
  return owner.kind === 'composition' ? COMPOSITION_NAME : SHARED_LIBRARY_NAME
}

function importPath(line: string): string | undefined {
  return line.trim().match(/^(?:(?:[A-Za-z_][A-Za-z0-9_]*|[._])\s+)?"([^"\n]+)"/)?.[1]
}

/**
 * gofumpt で整形した Go ソースの import 宣言から、import パスを宣言の順に返す。
 * 宣言の外の文字列リテラルは数えない。
 */
export function goImportPaths(source: string): string[] {
  const imports: string[] = []
  let inImportBlock = false
  for (const line of source.split('\n')) {
    const trimmed = line.trim()
    if (inImportBlock) {
      if (/^\)/.test(trimmed)) {
        inImportBlock = false
        continue
      }
      const parsed = importPath(trimmed)
      if (parsed) imports.push(parsed)
      continue
    }
    if (/^import\s*\(/.test(trimmed)) {
      inImportBlock = true
      continue
    }
    const single = trimmed.match(/^import\s+(.+)$/)?.[1]
    if (!single) continue
    const parsed = importPath(single)
    if (parsed) imports.push(parsed)
  }
  return imports
}

function packageForFile(path: string): string {
  return normalizeRepositoryPath(path).split('/').slice(0, -1).join('/')
}

function repositoryImport(modulePath: string, imported: string): string | undefined {
  const prefix = `${modulePath}/`
  return imported.startsWith(prefix) ? imported.slice(prefix.length) : undefined
}

function cycleViolations(edges: readonly ModuleDependency[]): BoundaryViolation[] {
  const key = (edge: ModuleDependency) => `${edge.sourceModule}\0${edge.targetModule}`
  const uniqueEdges = new Map(edges.map((edge) => [key(edge), edge]))
  const adjacency = new Map<string, Set<string>>()
  for (const edge of uniqueEdges.values()) {
    const targets = adjacency.get(edge.sourceModule) ?? new Set<string>()
    targets.add(edge.targetModule)
    adjacency.set(edge.sourceModule, targets)
  }
  const reaches = (from: string, target: string): boolean => {
    const pending = [from]
    const seen = new Set<string>()
    while (pending.length > 0) {
      const current = pending.pop()!
      if (current === target) return true
      if (seen.has(current)) continue
      seen.add(current)
      pending.push(...(adjacency.get(current) ?? []))
    }
    return false
  }
  return [...uniqueEdges.values()]
    .filter((edge) => reaches(edge.targetModule, edge.sourceModule))
    .map(
      (edge): BoundaryViolation => ({
        id: `module-cycle:${edge.sourceModule}->${edge.targetModule}`,
        kind: 'module-cycle',
        sourceModule: edge.sourceModule,
        targetModule: edge.targetModule,
        path: `${edge.sourceModule} -> ${edge.targetModule}`,
        message: `${edge.sourceModule} -> ${edge.targetModule} participates in a module dependency cycle`,
      }),
    )
    .sort(compareById)
}
