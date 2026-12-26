/**
 * ゲートウェイの実行ファイルと IdMagic の実行ファイルが、互いのモジュールの内部と DB に依存しないことを判定する
 * (REQ-MCPGATEWAY-027)。モジュールの公開範囲の規則は直接の import だけを見るので、許した依存を経て
 * 相手のモジュールへ届くことを、実行ファイルの入口からの推移的な import で確かめる。
 */

import { goImportPaths, type BoundaryViolation, type GoSource } from './boundary-fitness.ts'
import type { SqlcQueryInput } from './sqlc-inputs.ts'

const ENTRY = 'backend/cmd/idmagic-mcp-gateway'
const GATEWAY = 'backend/mcpgateway'
const UPSTREAM_OAUTH = 'backend/upstreamoauth'
const GATEWAY_ALLOWED = [ENTRY, GATEWAY, UPSTREAM_OAUTH, 'backend/shared']
/** 共有ライブラリの下にあるが、IdMagic の API を組み立てる入口。ゲートウェイから届いてはならない。 */
const IDMAGIC_ONLY = ['backend/shared/http/server_http']
/** IdMagic の実行ファイルの入口。中継と外部サービスの資格情報の部品へ届いてはならない。 */
const IDMAGIC_ENTRIES = [
  'backend/cmd/idmagic',
  'backend/cmd/idmagic-worker',
  'backend/cmd/idmagic-batch',
  'backend/cmd/idmagic-seed',
]
const IDMAGIC_SCHEMA = 'infra/schema/postgres.sql'

export function standaloneGatewayViolations(
  modulePath: string,
  sources: readonly GoSource[],
  queries: readonly SqlcQueryInput[],
): BoundaryViolation[] {
  const imports = new Map<string, Set<string>>()
  for (const { path, source } of sources) {
    const from = path.slice(0, path.lastIndexOf('/'))
    const targets = imports.get(from) ?? new Set<string>()
    for (const imported of goImportPaths(source)) {
      if (imported.startsWith(`${modulePath}/`)) targets.add(imported.slice(modulePath.length + 1))
    }
    imports.set(from, targets)
  }
  const violations = [
    ...forbiddenRoutes(
      imports,
      ENTRY,
      'IdMagic',
      (target) =>
        GATEWAY_ALLOWED.some((prefix) => within(target, prefix)) &&
        !IDMAGIC_ONLY.some((prefix) => within(target, prefix)),
    ),
    ...IDMAGIC_ENTRIES.flatMap((entry) =>
      forbiddenRoutes(
        imports,
        entry,
        'gateway',
        (target) => !within(target, GATEWAY) && !within(target, UPSTREAM_OAUTH),
      ),
    ),
  ]
  for (const query of queries) {
    if (within(query.packagePath, GATEWAY) && query.schemas.includes(IDMAGIC_SCHEMA)) {
      violations.push(
        violation(
          query.packagePath,
          `${query.packagePath} queries the IdMagic schema ${IDMAGIC_SCHEMA}`,
        ),
      )
    }
  }
  return violations
}

function forbiddenRoutes(
  imports: ReadonlyMap<string, ReadonlySet<string>>,
  entry: string,
  owner: string,
  allowed: (target: string) => boolean,
): BoundaryViolation[] {
  const violations: BoundaryViolation[] = []
  // 経路を示すため、どのパッケージから届いたかを覚えて幅優先でたどる。
  const reachedFrom = new Map<string, string>([[entry, '']])
  const queue = imports.has(entry) ? [entry] : []
  for (let current = queue.shift(); current !== undefined; current = queue.shift()) {
    for (const target of [...(imports.get(current) ?? [])].sort()) {
      if (reachedFrom.has(target)) continue
      reachedFrom.set(target, current)
      if (allowed(target)) {
        queue.push(target)
        continue
      }
      const route = [target]
      for (let from = current; from; from = reachedFrom.get(from) ?? '') route.unshift(from)
      violations.push(
        violation(current, `${entry} reaches ${owner} package ${target}: ${route.join(' -> ')}`),
      )
    }
  }
  return violations
}

function violation(path: string, message: string): BoundaryViolation {
  return {
    id: `standalone-gateway:${message}`,
    kind: 'standalone-gateway',
    sourceModule: 'McpGateway',
    path,
    message,
  }
}

function within(path: string, prefix: string): boolean {
  return path === prefix || path.startsWith(`${prefix}/`)
}
