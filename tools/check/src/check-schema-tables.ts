import type { WorkspaceSnapshot } from '../../workspace/src/workspace.ts'
import { responsibilityCategories } from './boundary-fitness.ts'
import { RESPONSIBILITY_TABLE_PATH } from './check-boundaries.ts'
import type { CheckOutcome } from './runner.ts'
import { compareTables, declaredTables, describedTables, misplacedTables } from './schema-tables.ts'

const SCHEMA = 'infra/schema/postgres.sql'
const DESCRIPTION = 'docs/design/data/database.md'

export async function checkSchemaTables(snapshot: WorkspaceSnapshot): Promise<CheckOutcome> {
  const declared = declaredTables(await snapshot.read(SCHEMA))
  const described = describedTables(await snapshot.read(DESCRIPTION))
  const findings = [
    ...compareTables(declared, described),
    ...misplacedTables(
      described,
      responsibilityCategories(await snapshot.read(RESPONSIBILITY_TABLE_PATH)),
    ),
  ]
  return {
    ok: findings.length === 0,
    lines:
      findings.length > 0
        ? findings.map((finding) => `fail  ${DESCRIPTION}: ${finding.message}`)
        : [
            `ok  ${declared.length} table(s) in ${SCHEMA} described in ${DESCRIPTION} under their module categories`,
          ],
  }
}
