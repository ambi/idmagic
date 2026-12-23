/**
 * 標準要件の一行は一つの要件であり、テストは ID で引く。一行に複数の義務があると、
 * その一つだけを確かめるテストで ID 全体が確かめられたように見えるので、一行は一文にする。
 */

export type StandardRow = { file: string; line: number; id: string; sentences: number }

/** Statement の文の数。句点で終わらない最後の文も数える。 */
export function sentenceCount(statement: string): number {
  return statement.split('。').filter((part) => part.trim() !== '').length
}

export function verifyOneObligationPerRow(rows: readonly StandardRow[]): string[] {
  return rows
    .filter(({ sentences }) => sentences > 1)
    .map(
      ({ file, line, id, sentences }) =>
        `${file}:${line}: ${id} states ${sentences} sentences; a standard row states one obligation, so split it into rows with their own IDs`,
    )
}
