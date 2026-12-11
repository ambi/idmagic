/**
 * Run verification gates in parallel. Each gate's output goes to its own log
 * file as well as to the console, so a failure stays readable after the run
 * even when the console output was filtered or scrolled away.
 */

import { mkdirSync, rmSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import type { Gate } from './gates.ts'

export type GateResult = Gate & { state: 'passed' | 'failed'; seconds: number; log: string }

export async function runGates(
  gates: readonly Gate[],
  root: string,
  logDir: string,
  print: (text: string) => void = console.log,
): Promise<GateResult[]> {
  rmSync(logDir, { recursive: true, force: true })
  mkdirSync(logDir, { recursive: true })
  // 出力が混ざらないよう、各検査の出力は終わったときにまとめて出す。
  return Promise.all(
    gates.map(async (gate, index) => {
      const started = performance.now()
      const child = Bun.spawn(gate.command, { cwd: root, stdout: 'pipe', stderr: 'pipe' })
      const [stdout, stderr, code] = await Promise.all([
        new Response(child.stdout).text(),
        new Response(child.stderr).text(),
        child.exited,
      ])
      const header = `== ${gate.layer}: ${gate.command.join(' ')}`
      const log = join(logDir, `${index + 1}-${gate.layer}.log`)
      writeFileSync(log, `${header}\n${stdout}${stderr}`)
      print(`\n${header}\n${stdout}${stderr}`)
      return {
        ...gate,
        state: code === 0 ? 'passed' : 'failed',
        seconds: Math.round((performance.now() - started) / 100) / 10,
        log,
      }
    }),
  )
}
