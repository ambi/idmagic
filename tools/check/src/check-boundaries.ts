import { extname, posix } from 'node:path'
import { goTreeFiles, inGoTree } from '../../workspace/src/go-trees.ts'
import type { WorkspaceSnapshot } from '../../workspace/src/workspace.ts'
import {
  findBoundaryViolations,
  gatewaySharedPackages,
  goImportPaths,
  ownerOf,
  parseLogicalArchitecture,
  isResponsibilityHeader,
  type BoundaryAnalysis,
  type GoSource,
} from './boundary-fitness.ts'
import type { CheckOutcome } from './runner.ts'
import { describedTables, tableOwners } from './schema-tables.ts'
import { standaloneGatewayViolations } from './standalone-gateway.ts'
import { SQLC_CONFIG_PATH, sqlcQueryInputs } from './sqlc-inputs.ts'
import {
  extractTableWrites,
  parseSqlFiles,
  schemaColumns,
  tableWriteViolations,
  type QueryInput,
  type QueryWriter,
} from './table-writes.ts'

/** 責務表を置くモジュール設計文書の入口。依存の図も同じ文書の印の間に置く。 */
export const RESPONSIBILITY_TABLE_PATH = 'docs/modules/README.md'
const BACKEND_DESIGN_PATH = 'docs/design/application/backend.md'
const DATABASE_DESIGN_PATH = 'docs/design/data/database.md'

const EXCLUDED_DIRECTORIES = [
  '.git',
  'node_modules',
  '.worktrees',
  'vendor',
  'dist',
  'build',
  'generated',
]

export async function checkBoundaries(snapshot: WorkspaceSnapshot): Promise<CheckOutcome> {
  const lines = await layerFindings(snapshot)
  // `idmagic/` を持たない作業ツリーには、モジュールの宣言を求めない。
  if (!snapshot.exists('idmagic')) {
    return { ok: lines.length === 0, lines: lines.length > 0 ? lines : ['ok  module boundaries'] }
  }
  const analysis = await analyzeModuleBoundaries(snapshot)
  lines.push(...analysis.diagnostics.map((diagnostic) => `input: ${diagnostic}`))
  // 違反を免除する台帳は持たない。違反は依存を取り除くか、責務表の宣言を変えて解消する。
  lines.push(...analysis.violations.map((violation) => `fail  ${violation.message}`))
  return {
    ok: lines.length === 0,
    lines: lines.length > 0 ? lines : ['ok  module boundaries'],
  }
}

/**
 * 責務表、テーブルの所有、sqlc の入力を宣言として読み、import とテーブルへの書き込みを判定する。
 * 宣言や SQL を読めないことは違反ではなく診断として返す。
 */
export async function analyzeModuleBoundaries(
  snapshot: WorkspaceSnapshot,
): Promise<BoundaryAnalysis> {
  const modulePath = (await snapshot.read('go.mod')).match(/^module\s+(\S+)$/m)?.[1]
  if (!modulePath) throw new Error('go.mod must declare a module path')
  const backendDesign = snapshot.exists(BACKEND_DESIGN_PATH)
    ? await snapshot.read(BACKEND_DESIGN_PATH)
    : ''
  const architecture = parseLogicalArchitecture(await responsibilityTable(snapshot), backendDesign)
  const sources: GoSource[] = []
  for (const path of await productionGoFiles(snapshot)) {
    sources.push({ path, source: await snapshot.read(path) })
  }
  const imports = findBoundaryViolations({ modulePath, architecture, sources })

  const queryConfig = await sqlcQueryInputs(snapshot)
  const schemaFiles = [...new Set(queryConfig.flatMap((entry) => entry.schemas))]
  const queryFiles: { path: string; sql: string; writer: QueryWriter }[] = []
  const diagnostics: string[] = []
  for (const entry of queryConfig) {
    const owner = ownerOf(entry.packagePath, architecture)
    if (!owner) {
      diagnostics.push(
        `${entry.packagePath}: query input belongs to no module, composition point, or shared library`,
      )
      continue
    }
    const writer: QueryWriter =
      owner.kind === 'module' ? { kind: 'module', name: owner.module.name } : { kind: owner.kind }
    for (const path of entry.files) {
      queryFiles.push({ path, sql: await snapshot.read(path), writer })
    }
  }
  const sqlFiles = [
    ...(await Promise.all(
      schemaFiles.map(async (path) => ({ path, sql: await snapshot.read(path) })),
    )),
    ...queryFiles.map(({ path, sql }) => ({ path, sql })),
  ]
  const parsed = sqlFiles.length === 0 ? new Map() : await parseSqlFiles(sqlFiles)
  const columns = schemaColumns(schemaFiles.flatMap((path) => parsed.get(path) ?? []))
  const inputs: QueryInput[] = []
  for (const file of queryFiles) {
    const extracted = extractTableWrites(parsed.get(file.path) ?? [], columns)
    diagnostics.push(...extracted.diagnostics.map((diagnostic) => `${file.path}: ${diagnostic}`))
    inputs.push({ path: file.path, writer: file.writer, writes: extracted.writes })
  }
  const ownership = tableOwners(
    describedTables(await snapshot.read(DATABASE_DESIGN_PATH)),
    new Set(architecture.modules.map((module) => module.name)),
  )
  diagnostics.push(
    ...ownership.diagnostics.map((diagnostic) => `${DATABASE_DESIGN_PATH} ${diagnostic}`),
  )
  // モジュールの中に置いたスキーマのテーブルは、IdMagic の DB にはなく、そのモジュールが所有する。
  for (const path of schemaFiles) {
    const owner = ownerOf(path, architecture)
    if (owner?.kind !== 'module') continue
    for (const table of schemaColumns(parsed.get(path) ?? []).keys()) {
      if (ownership.owners.has(table)) {
        diagnostics.push(`${path}: ${table} is also described in ${DATABASE_DESIGN_PATH}`)
      }
      ownership.owners.set(table, owner.module.name)
    }
  }
  const writes = tableWriteViolations(inputs, ownership.owners)
  diagnostics.push(...writes.diagnostics)

  return {
    violations: [
      ...imports.violations,
      ...writes.violations,
      ...standaloneGatewayViolations(
        modulePath,
        sources,
        queryConfig,
        gatewaySharedPackages(backendDesign),
      ),
    ].sort((left, right) => left.id.localeCompare(right.id)),
    diagnostics: [...imports.diagnostics, ...diagnostics],
    dependencies: imports.dependencies,
  }
}

async function responsibilityTable(snapshot: WorkspaceSnapshot): Promise<string> {
  if (snapshot.exists(RESPONSIBILITY_TABLE_PATH)) {
    const source = await snapshot.read(RESPONSIBILITY_TABLE_PATH)
    if (source.split(/\r?\n/).some(isResponsibilityHeader)) return source
  }
  throw new Error(`${RESPONSIBILITY_TABLE_PATH} must contain the module responsibility table`)
}

async function productionGoFiles(snapshot: WorkspaceSnapshot): Promise<string[]> {
  return (await goTreeFiles(snapshot, EXCLUDED_DIRECTORIES)).filter(
    (path) => path.endsWith('.go') && !path.endsWith('_test.go'),
  )
}

/**
 * 層の外向き依存とフロントエンドからの import を判定する。
 * `domain` の作用と起動設定の読み取り場所は golangci-lint の depguard と forbidigo が判定する。
 */
async function layerFindings(snapshot: WorkspaceSnapshot): Promise<string[]> {
  const goModule = (await snapshot.read('go.mod')).match(/^module\s+(\S+)$/m)?.[1]
  if (!goModule) throw new Error('go.mod must declare a module path')
  const lines: string[] = []
  for (const rel of await snapshot.files('', EXCLUDED_DIRECTORIES)) {
    if (rel === 'architecture.yaml' || rel.endsWith('/architecture.yaml')) {
      lines.push(
        `${rel}: exhaustive architecture ledgers are retired; enforce only forbidden imports`,
      )
      continue
    }
    const extension = extname(rel)
    if (extension === '.go' && inGoTree(rel) && !rel.endsWith('_test.go')) {
      const imports = goImportPaths(await snapshot.read(rel)).filter((imported) =>
        imported.startsWith(`${goModule}/`),
      )
      const isDomain = rel.split('/').includes('domain')
      const isUseCase = rel.split('/').includes('usecases')
      for (const imported of imports) {
        const outward = /\/(?:handlers?_[^/]+|db_[^/]+|delivery|cmd)(?:\/|$)/.test(imported)
        const useCase = /\/usecases(?:\/|$)/.test(imported)
        if ((isDomain && (outward || useCase)) || (isUseCase && outward)) {
          lines.push(`${rel}: forbidden outward dependency ${imported}`)
        }
      }
    }
    if (['.ts', '.tsx'].includes(extension) && rel.startsWith('idmagic/frontend/src/')) {
      const source = await snapshot.read(rel)
      const imported = [...source.matchAll(/from\s+['"](\.\.\/[^'"]+)['"]/g)].map((match) =>
        posix.join(posix.dirname(rel), match[1] ?? ''),
      )
      if (imported.some((path) => inGoTree(path) || /^(?:mcpgateway|tools)\//.test(path))) {
        lines.push(`${rel}: frontend source must not import Go trees or repository tooling`)
      }
    }
  }
  return lines
}
