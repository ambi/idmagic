/**
 * 配布するゲートウェイの実行ファイルが、IdMagic のモジュールの内部と DB に依存しないことを判定する
 * (REQ-MCPGATEWAY-027)。モジュールの公開範囲の規則は直接の import だけを見るので、許した依存を経て
 * IdMagic のほかのモジュールへ届くことを、実行ファイルの入口からの推移的な import で確かめる。
 */

import { goImportPaths, type BoundaryViolation, type GoSource } from './boundary-fitness.ts'
import type { SqlcQueryInput } from './sqlc-inputs.ts'

const ENTRY = 'backend/cmd/idmagic-mcp-gateway'
const GATEWAY = 'backend/mcpgateway'
const ALLOWED = [ENTRY, GATEWAY, 'backend/upstreamoauth', 'backend/shared']
/** マネージド型の IdMagic だけが使う入口。ゲートウェイのモジュールの依存先に含まれるが、届いてはならない。 */
const MANAGED_ONLY = ['backend/upstreamoauth/managed', 'backend/shared/http/server_http']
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
  const violations: BoundaryViolation[] = []
  // 経路を示すため、どのパッケージから届いたかを覚えて幅優先でたどる。
  const reachedFrom = new Map<string, string>([[ENTRY, '']])
  const queue = imports.has(ENTRY) ? [ENTRY] : []
  for (let current = queue.shift(); current !== undefined; current = queue.shift()) {
    for (const target of [...(imports.get(current) ?? [])].sort()) {
      if (reachedFrom.has(target)) continue
      reachedFrom.set(target, current)
      const allowed =
        ALLOWED.some((prefix) => within(target, prefix)) &&
        !MANAGED_ONLY.some((prefix) => within(target, prefix))
      if (allowed) {
        queue.push(target)
        continue
      }
      const route = [target]
      for (let from = current; from; from = reachedFrom.get(from) ?? '') route.unshift(from)
      violations.push(
        violation(current, `${ENTRY} reaches IdMagic package ${target}: ${route.join(' -> ')}`),
      )
    }
  }
  for (const query of queries) {
    if (within(query.packagePath, GATEWAY) && query.schema === IDMAGIC_SCHEMA) {
      violations.push(
        violation(
          query.packagePath,
          `${query.packagePath} queries the IdMagic schema ${query.schema}`,
        ),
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
