/**
 * A standard row is one requirement, and tests cite it by ID. A row that states
 * several obligations lets a test of one of them make the whole ID look covered,
 * so a row states one sentence. Rows written before this rule are recorded in a
 * ledger that may only shrink. IDs are unique per document, so the ledger keys
 * rows by `<document>#<ID>`.
 */

export const STANDARD_ROW_DEBT = 'tools/check/standard-row-debt.json'

export type StandardRow = { file: string; line: number; id: string; sentences: number }

/** Sentences in a Statement, counting a last sentence without a full stop. */
export function sentenceCount(statement: string): number {
  return statement.split('。').filter((part) => part.trim() !== '').length
}

export function verifyOneObligationPerRow(
  rows: readonly StandardRow[],
  debt: Readonly<Record<string, number>>,
): string[] {
  const findings: string[] = []
  const seen = new Set<string>()
  for (const { file, line, id, sentences } of rows) {
    const key = `${file}#${id}`
    const at = `${file}:${line}`
    seen.add(key)
    const recorded = debt[key]
    if (recorded === undefined) {
      if (sentences > 1)
        findings.push(
          `${at}: ${id} states ${sentences} sentences; a standard row states one obligation, so split it into rows with their own IDs`,
        )
    } else if (sentences <= 1) {
      findings.push(`${at}: ${id} states one sentence now; remove ${key} from ${STANDARD_ROW_DEBT}`)
    } else if (sentences > recorded) {
      findings.push(
        `${at}: ${id} grew from ${recorded} to ${sentences} sentences; split it instead of adding to it`,
      )
    } else if (sentences < recorded) {
      findings.push(
        `${at}: ${id} now states ${sentences} sentences; lower ${key} to ${sentences} in ${STANDARD_ROW_DEBT}`,
      )
    }
  }
  for (const key of Object.keys(debt)) {
    if (!seen.has(key))
      findings.push(`${STANDARD_ROW_DEBT}: ${key} is no longer a standard row; remove it`)
  }
  return findings
}
