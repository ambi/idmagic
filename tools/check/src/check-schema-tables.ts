import type { WorkspaceSnapshot } from '../../workspace/src/workspace.ts'
import { responsibilityCategories } from './boundary-fitness.ts'
import { RESPONSIBILITY_TABLE_PATH } from './check-boundaries.ts'
import type { CheckOutcome } from './runner.ts'
import {
  compareTables,
  declaredTables,
  describedTables,
  diagramEntities,
  misplacedTables,
  sqlComments,
  undrawnTables,
} from './schema-tables.ts'

const SCHEMA = 'infra/schema/postgres.sql'
const DESCRIPTION = 'docs/design/data/database.md'

export async function checkSchemaTables(snapshot: WorkspaceSnapshot): Promise<CheckOutcome> {
  const sql = await snapshot.read(SCHEMA)
  const declared = declaredTables(sql)
  const description = await snapshot.read(DESCRIPTION)
  const described = describedTables(description)
  const findings = [
    ...sqlComments(sql).map((finding) => `fail  ${SCHEMA}: ${finding.message}`),
    ...[
      ...compareTables(declared, described),
      ...undrawnTables(declared, diagramEntities(description)),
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
            `ok  ${declared.length} table(s) in ${SCHEMA} described in ${DESCRIPTION} under their module categories and drawn in its ER diagrams, with no SQL comment`,
          ],
  }
}
