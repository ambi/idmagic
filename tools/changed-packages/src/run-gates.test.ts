import { afterEach, expect, it } from 'bun:test'
import { mkdtempSync, readFileSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { runGates } from './run-gates.ts'

const dirs: string[] = []
afterEach(() => {
  for (const dir of dirs.splice(0)) rmSync(dir, { recursive: true, force: true })
})

it('keeps each gate output in its own log file, failed or passed', async () => {
  const root = mkdtempSync(join(tmpdir(), 'run-gates-'))
  dirs.push(root)
  const logDir = join(root, 'logs')
  const results = await runGates(
    [
      { layer: 'check', command: ['sh', '-c', 'echo checked; echo broke >&2; exit 3'] },
      { layer: 'tools', command: ['sh', '-c', 'echo fine'] },
    ],
    root,
    logDir,
    () => {},
  )
  expect(results.map(({ layer, state }) => ({ layer, state }))).toEqual([
    { layer: 'check', state: 'failed' },
    { layer: 'tools', state: 'passed' },
  ])
  expect(readFileSync(results[0]!.log, 'utf8')).toContain('checked\nbroke')
  expect(readFileSync(results[1]!.log, 'utf8')).toContain('fine')
  expect(results[0]!.log.startsWith(logDir)).toBe(true)
  expect(results[0]!.log).not.toBe(results[1]!.log)
})
