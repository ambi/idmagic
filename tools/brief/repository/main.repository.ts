import { describe, expect, it } from 'bun:test'
import { mkdtempSync, mkdirSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { resolve } from 'node:path'

const root = resolve(import.meta.dir, '../../..')
function brief(...args: string[]) {
  const result = Bun.spawnSync(['bun', 'tools/brief/src/main.ts', ...args], { cwd: root })
  return {
    status: result.exitCode,
    output: result.stdout.toString(),
    error: result.stderr.toString(),
  }
}

describe('brief CLI', () => {
  it('retains direct normative declarations and TypeSpec symbols without claiming verification', () => {
    const fixture = mkdtempSync(resolve(tmpdir(), 'idmagic-brief-'))
    try {
      for (const path of ['docs/modules/demo', 'spec/idmagic/modules/demo', 'idmagic/demo'])
        mkdirSync(resolve(fixture, path), { recursive: true })
      writeFileSync(
        resolve(fixture, 'docs/modules/demo/README.md'),
        '# デモ\n\n## REQ-DEMO-001 開始する\n\n- 開始すると保存する。\n',
      )
      writeFileSync(
        resolve(fixture, 'spec/idmagic/modules/demo/models.tsp'),
        'namespace Demo;\nmodel Task {}\n',
      )
      writeFileSync(
        resolve(fixture, 'idmagic/demo/start_test.go'),
        '// REQ-DEMO-001 に言及するだけのファイル\n',
      )
      writeFileSync(resolve(fixture, 'mise.toml'), '')
      // The walk reads the working tree, but declarations are found with git grep.
      Bun.spawnSync(['git', 'init', '-q'], { cwd: fixture })
      Bun.spawnSync(['git', 'add', '.'], { cwd: fixture })
      const result = Bun.spawnSync(
        [
          'bun',
          'tools/brief/src/main.ts',
          '--requirement',
          'REQ-DEMO-001',
          '--symbol',
          'Demo.Task',
        ],
        { cwd: root, env: { ...process.env, SPEC_WORKSPACE_ROOT: fixture } },
      )
      const output = result.stdout.toString()
      expect(result.exitCode).toBe(0)
      expect(output).toContain('## REQ-DEMO-001 開始する')
      expect(output).toContain('spec/idmagic/modules/demo/models.tsp:2')
      expect(output).toContain('Named by tests: idmagic/demo/start_test.go')
      expect(output).toContain('not proof that the behavior is reachable')
      expect(output).not.toContain('## Recent history')
    } finally {
      rmSync(fixture, { recursive: true, force: true })
    }
  })

  it('passes explicit targets through the mise entry', () => {
    const result = Bun.spawnSync(
      ['mise', 'run', 'brief', '--', '--kind', 'tooling', '--target', 'tools/brief'],
      { cwd: root },
    )
    const output = result.stdout.toString()
    expect(result.exitCode).toBe(0)
    expect(output).toContain('docs/development/coding-style.md#使い方')
    expect(output).toContain('test-tools-file')
    expect(output).toContain('origin:')
    expect(output).not.toContain('## Recent history')
  })

  it('keeps history opt-in and reports the seed', () => {
    const result = brief('--target', 'tools/brief', '--include', 'history')
    expect(result.status).toBe(0)
    expect(result.output).toContain('## Recent history')
    expect(result.output).toContain('tools/brief')
  })

  it('treats regex metacharacters in a TypeSpec symbol as literal characters', () => {
    const result = brief('--symbol', 'Demo.*')
    expect(result.status).toBe(0)
    expect(result.output).toContain('- Declared at: not found under spec/')
  })

  it('rejects unknown options, escaped or missing targets, and an empty request', () => {
    for (const args of [
      [],
      ['--unknown', 'x'],
      ['--target'],
      ['--target', '../outside'],
      ['--target', 'tools/not-a-real-tool'],
      ['--kind', 'mystery'],
      ['--concern', 'mystery'],
      ['--include', 'everything'],
    ]) {
      const result = brief(...args)
      expect(result.status).toBe(2)
      expect(result.error).not.toBe('')
    }
  })
})
