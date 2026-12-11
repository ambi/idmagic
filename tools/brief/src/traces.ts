/**
 * Collect what names a normative identifier outside the specification.
 *
 * The search runs over the working tree rather than an authored index, so the
 * answer can never drift from what the repository actually says. The brief
 * reads it to answer "what already exists for this requirement" at a terminal.
 */

import { readdir, readFile } from 'node:fs/promises'
import { relative, resolve } from 'node:path'

/**
 * What names a normative scenario outside the specification. Collected by
 * searching for the identifier, so the specification itself needs no back
 * references to code and stays the only place the behavior is stated.
 */
export type ScenarioTrace = {
  id: string
  /** Repository-relative code and test paths that name the scenario. */
  sources: string[]
}

const SCENARIO_IDENTIFIER = /(?:REQ-[A-Z0-9]+-[0-9]+|EX-[A-Z0-9]+-[0-9]+-[0-9]+)/g
const TEST_FILE = /(?:_test\.go|\.(?:test|spec)\.tsx?)$/
const SKIPPED_DIRECTORIES = new Set([
  '.git',
  'node_modules',
  'vendor',
  'dist',
  'build',
  'generated',
  'coverage',
])
const TEXT_EXTENSIONS = /\.(?:go|ts|tsx|js|jsx|sql|sh|py|rb|java|kt|rs|md|yaml|yml|json|tsp|toml)$/

/** Whether a repository-relative path names a test rather than implementation. */
export function isTestPath(path: string): boolean {
  return TEST_FILE.test(path)
}

export async function collectTraces(root: string): Promise<ScenarioTrace[]> {
  const sources = new Map<string, Set<string>>()
  const walk = async (directory: string): Promise<void> => {
    for (const entry of await readdir(directory, { withFileTypes: true })) {
      if (entry.name.startsWith('.') || SKIPPED_DIRECTORIES.has(entry.name)) continue
      const absolute = resolve(directory, entry.name)
      const path = relative(root, absolute)
      if (entry.isDirectory()) {
        await walk(absolute)
        continue
      }
      // The specification declares the scenarios, and frozen work items only
      // planned them; only what points at them from code counts.
      if (
        path.startsWith('docs/') ||
        path.startsWith('spec/') ||
        path.startsWith('work-items/') ||
        !TEXT_EXTENSIONS.test(path)
      )
        continue
      for (const match of (await readFile(absolute, 'utf8')).matchAll(SCENARIO_IDENTIFIER)) {
        if (match[0].startsWith('EX-') && !isTestPath(path)) continue
        const paths = sources.get(match[0]) ?? new Set<string>()
        paths.add(path)
        sources.set(match[0], paths)
      }
    }
  }
  await walk(root)
  return [...sources].map(([id, paths]) => ({ id, sources: [...paths].sort() }))
}
