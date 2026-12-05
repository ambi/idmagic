import type { WorkspaceSnapshot } from '../../workspace/src/workspace.ts'
import { responsibilityCategories } from './boundary-fitness.ts'
import { RESPONSIBILITY_TABLE_PATH } from './check-boundaries.ts'
import type { CheckOutcome } from './runner.ts'
import {
  compareTables,
  declaredTables,
  describedTables,
  misplacedTables,
  sqlComments,
} from './schema-tables.ts'

const SCHEMA = 'infra/schema/postgres.sql'
const DESCRIPTION = 'docs/design/data/database.md'

export async function checkSchemaTables(snapshot: WorkspaceSnapshot): Promise<CheckOutcome> {
  const sql = await snapshot.read(SCHEMA)
  const declared = declaredTables(sql)
  const described = describedTables(await snapshot.read(DESCRIPTION))
  const findings = [
    ...sqlComments(sql).map((finding) => `fail  ${SCHEMA}: ${finding.message}`),
    ...[
      ...compareTables(declared, described),
      ...misplacedTables(
        described,
        responsibilityCategories(await snapshot.read(RESPONSIBILITY_TABLE_PATH)),
      ),
    ].map((finding) => `fail  ${DESCRIPTION}: ${finding.message}`),
  ]
  return {
    ok: findings.length === 0,
    lines:
      findings.length > 0
        ? findings
        : [
            `ok  ${declared.length} table(s) in ${SCHEMA} described in ${DESCRIPTION} under their module categories, with no SQL comment`,
          ],
  }
}
