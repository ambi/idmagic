import { createHash } from 'node:crypto'
import type { WorkspaceSnapshot } from '../../workspace/src/workspace.ts'

export function git(root: string, ...args: string[]): string {
  const result = Bun.spawnSync(['git', ...args], { cwd: root, stderr: 'pipe' })
  if (result.exitCode !== 0)
    throw new Error(`git ${args.join(' ')} failed: ${result.stderr.toString()}`)
  return result.stdout.toString()
}

/**
 * 検証の結果を左右し得る入力の範囲。
 *
 * `workspace` は revision と、追跡対象と未追跡の全ファイルである。revision を読む静的検査が使う。
 * `test-execution` は追跡対象と未追跡の全ファイルだけである。テストはファイルの内容だけを読むので、
 * revision を入力に加えない。加えると、内容を変えないコミットでも実行記録が古くなる。
 */
export type InputSet = 'workspace' | 'test-execution'

/** 入力の範囲に属するファイルの内容を固定し、実行中の編集も検出できる同一性を返す。 */
export async function verificationInput(
  snapshot: WorkspaceSnapshot,
  baseRevision?: string,
  inputSet: InputSet = 'workspace',
) {
  const revision = git(snapshot.root, 'rev-parse', 'HEAD').trim()
  // 範囲名を先に入れ、二つの範囲の値が偶然一致しないようにする。
  const hash = createHash('sha256').update(inputSet).update('\0')
  if (inputSet === 'workspace') hash.update(revision)
  const files = git(snapshot.root, 'ls-files', '--cached', '--others', '--exclude-standard', '-z')
    .split('\0')
    .filter(Boolean)
  for (const path of [...new Set(files)].sort()) {
    hash.update(path).update('\0')
    const file = Bun.file(snapshot.path(path))
    if (await file.exists()) hash.update(new Uint8Array(await file.arrayBuffer()))
    else hash.update('deleted')
    hash.update('\0')
  }
  return {
    revision,
    fingerprint: hash.digest('hex'),
    baseRevision,
    dirty: git(snapshot.root, 'status', '--porcelain').length > 0,
    inputSet,
  }
}

export function changedFiles(root: string, baseRevision: string): string[] {
  const base = git(root, 'merge-base', baseRevision, 'HEAD').trim()
  return [
    ...new Set(
      [
        ...git(root, 'diff', '--name-only', '-z', base, '--').split('\0'),
        ...git(root, 'ls-files', '--others', '--exclude-standard', '-z').split('\0'),
      ].filter(Boolean),
    ),
  ]
}
