import { expect, test } from 'bun:test'
import { mkdir, mkdtemp, rm, writeFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import { createWorkspaceSnapshot } from '../../workspace/src/workspace.ts'
import { checkAgentGuidance } from './check-agent-guidance.ts'

test('指示、skill、文書が呼ぶタスクの実在を、同じ workspace の mise.toml で判定する', async () => {
  const root = await mkdtemp(join(tmpdir(), 'idmagic-guidance-'))
  const files = ['AGENTS.md', '.agents/skills/demo/SKILL.md', 'docs/development/demo.md']
  try {
    for (const file of files) {
      await mkdir(dirname(join(root, file)), { recursive: true })
      await writeFile(join(root, file), '`mise run guidance-only-task` を実行する。\n')
    }
    await writeFile(join(root, 'mise.toml'), '[tasks.verify]\nrun = "true"\n')
    const missing = await checkAgentGuidance(createWorkspaceSnapshot(root))
    expect(missing.ok).toBe(false)
    expect(missing.lines.toSorted()).toEqual(
      files.map((file) => `${file}: calls an undeclared mise task: guidance-only-task`).toSorted(),
    )

    await writeFile(join(root, 'mise.toml'), '[tasks.guidance-only-task]\nrun = "true"\n')
    expect(await checkAgentGuidance(createWorkspaceSnapshot(root))).toMatchObject({ ok: true })
  } finally {
    await rm(root, { recursive: true, force: true })
  }
})
