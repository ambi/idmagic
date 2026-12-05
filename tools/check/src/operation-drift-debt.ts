import type { WorkspaceSnapshot } from '../../workspace/src/workspace.ts'

type DriftDebt = { gaps: string[] }
type Finding = { message: string }

const DEBT = 'tools/check/operation-drift-debt.json'

export async function checkOperationDriftDebt(
  snapshot: WorkspaceSnapshot,
  check: 'status' | 'contract',
  baseRevision: string | undefined,
  gaps: readonly string[],
  findings: readonly Finding[],
): Promise<string[]> {
  const debt: Partial<Record<typeof check, DriftDebt>> = snapshot.exists(DEBT)
    ? JSON.parse(await snapshot.read(DEBT))
    : {}
  const current = debt[check] ?? { gaps: [] }
  const lines = compareOperationDriftDebt(gaps, findings, current)
  if (!baseRevision) return lines
  const before = Bun.spawnSync(['git', 'show', `${baseRevision}:${DEBT}`], { cwd: snapshot.root })
  if (before.exitCode !== 0) return lines
  const base: Partial<Record<typeof check, DriftDebt>> = JSON.parse(before.stdout.toString())
  return [...lines, ...addedOperationDriftDebt(current, base[check] ?? { gaps: [] })]
}

export function addedOperationDriftDebt(current: DriftDebt, base: DriftDebt): string[] {
  return current.gaps
    .filter((gap) => !base.gaps.includes(gap))
    .map((gap) => `fail  cannot add to ${DEBT}: ${gap}`)
}

export function compareOperationDriftDebt(
  gaps: readonly string[],
  findings: readonly Finding[],
  debt: DriftDebt,
): string[] {
  const currentGaps = new Set(gaps)
  const allowedGaps = new Set(debt.gaps)
  const currentFindings = new Set(findings.map(({ message }) => message))
  return [
    ...[...currentGaps.difference(allowedGaps)]
      .sort()
      .map((gap) => `fail  new analysis gap: ${gap}`),
    ...[...allowedGaps.difference(currentGaps)]
      .sort()
      .map((gap) => `fail  remove stale analysis gap from debt: ${gap}`),
    ...[...currentFindings].sort().map((finding) => `fail  ${finding}`),
  ]
}
