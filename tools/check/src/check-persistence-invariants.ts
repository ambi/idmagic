import type { WorkspaceSnapshot } from '../../workspace/src/workspace.ts'
import { type InvariantBypass, invariantBypasses } from './persistence-invariants.ts'
import { repositoryGoFiles } from './repository-inputs.ts'
import type { CheckOutcome } from './runner.ts'

/** 不変条件を持つ型を受け取るが、保存しない関数と、その理由。 */
const NOT_PERSISTED = new Map([
  [
    'idmagic/seeding/internal/db_postgres/lock.go WithRequestLock Request',
    'the request only names the advisory lock',
  ],
  [
    'idmagic/idmanagement/internal/user/db_postgres/tenant_user_attribute_schema.go Delete TenantUserAttributeSchema',
    'the empty schema only tells the uniqueness table which built-in attributes to rebuild',
  ],
])

/** PostgreSQL アダプターが、不変条件を持つ型を検証せずに書くか組み立てることを拒否する。 */
export async function checkPersistenceInvariants(
  snapshot: WorkspaceSnapshot,
): Promise<CheckOutcome> {
  const modulePath = (await snapshot.read('go.mod')).match(/^module\s+(\S+)/m)?.[1]
  if (!modulePath) return { ok: false, lines: ['fail  go.mod: module path not found'] }
  const lines = reportBypasses(
    invariantBypasses(await repositoryGoFiles(snapshot), modulePath),
    NOT_PERSISTED,
  )
  return {
    ok: lines.length === 0,
    lines: lines.length > 0 ? lines : ['ok  every persisted type with an invariant is validated'],
  }
}

/** 例外に当たらない違反と、当たる違反がなくなった例外を報告する。 */
export function reportBypasses(
  bypasses: readonly InvariantBypass[],
  exceptions: ReadonlyMap<string, string>,
): string[] {
  const key = ({ path, function: name, type }: InvariantBypass) => `${path} ${name} ${type}`
  const found = new Set(bypasses.map(key))
  return [
    ...bypasses
      .filter((bypass) => !exceptions.has(key(bypass)))
      .map(
        ({ path, function: name, type, kind }) =>
          `fail  ${path}: ${name} ${kind === 'write' ? 'writes' : 'builds'} ${type} without calling its Validate; validate it at the persistence boundary`,
      ),
    ...[...exceptions.keys()]
      .filter((exception) => !found.has(exception))
      .map((exception) => `fail  remove the stale persistence-invariants exception: ${exception}`),
  ]
}
