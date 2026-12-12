import { afterEach, describe, expect, it } from 'bun:test'
import { mkdir, mkdtemp, rm, writeFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { createWorkspaceSnapshot } from '../../workspace/src/workspace.ts'
import { git, verificationInput } from './input.ts'

const cleanup: string[] = []
afterEach(async () => {
  for (const root of cleanup.splice(0)) await rm(root, { recursive: true, force: true })
})

const source = 'backend/demo/demo.go'

/** Go のファイルを一つ持つ、コミット済みの作業ツリーを作る。 */
async function repository(): Promise<string> {
  const root = await mkdtemp(join(tmpdir(), 'verification-input-test-'))
  cleanup.push(root)
  await mkdir(join(root, 'backend/demo'), { recursive: true })
  await writeFile(join(root, source), 'package demo\n')
  git(root, 'init', '-q')
  commit(root, 'initial')
  return root
}

function commit(root: string, message: string) {
  git(root, 'add', '-A')
  git(
    root,
    '-c',
    'user.name=fixture',
    '-c',
    'user.email=fixture@example.invalid',
    'commit',
    '-qm',
    message,
  )
}

const fingerprint = async (root: string, inputSet: 'workspace' | 'test-execution') =>
  (await verificationInput(createWorkspaceSnapshot(root), undefined, inputSet)).fingerprint

describe('検証の入力の同一性', () => {
  it('テストの実行の入力は、書き換えと追加で変わり、それを記録するコミットでは変わらない', async () => {
    const root = await repository()
    const before = await fingerprint(root, 'test-execution')

    await writeFile(join(root, source), 'package demo\n\nconst changed = 1\n')
    const edited = await fingerprint(root, 'test-execution')
    expect(edited).not.toBe(before)

    await writeFile(join(root, 'backend/demo/extra.go'), 'package demo\n')
    const added = await fingerprint(root, 'test-execution')
    expect(added).not.toBe(edited)

    commit(root, 'record the change')
    expect(await fingerprint(root, 'test-execution')).toBe(added)
  })

  it('作業ツリー全体の入力は、書き換えとコミットで変わる', async () => {
    const root = await repository()
    const before = await fingerprint(root, 'workspace')

    await writeFile(join(root, source), 'package demo\n\nconst changed = 1\n')
    const edited = await fingerprint(root, 'workspace')
    expect(edited).not.toBe(before)

    commit(root, 'change')
    expect(await fingerprint(root, 'workspace')).not.toBe(edited)
  })

  it('範囲を記録し、二つの範囲の値を区別する', async () => {
    const root = await repository()
    const snapshot = createWorkspaceSnapshot(root)
    const test = await verificationInput(snapshot, undefined, 'test-execution')
    const workspace = await verificationInput(snapshot)

    expect(test.inputSet).toBe('test-execution')
    expect(workspace.inputSet).toBe('workspace')
    expect(test.fingerprint).not.toBe(workspace.fingerprint)
    expect(test.revision).toBe(workspace.revision)
  })
})
