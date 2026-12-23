import { dirname, join, normalize } from 'node:path'

/**
 * tools のテストが読むリポジトリのファイルを返す。テストの位置（`import.meta.dir`）から
 * `tools/` の外へ出る相対パスと、リポジトリの根を開く引数なしの `createWorkspaceSnapshot()` を
 * 数える。期待する HTML や fixture の Markdown のリンクは読み取りではないので、
 * `import.meta.dir` と同じ行の相対パスだけを見る。コメントの中は数えない。
 */
export function repositoryReads(
  path: string,
  source: string,
): Array<{ line: number; value: string }> {
  const found: Array<{ line: number; value: string }> = []
  for (const [index, raw] of source.split('\n').entries()) {
    const line = raw.replace(/\/\/.*$/, '')
    if (!line.includes('import.meta.dir')) {
      if (/\bcreateWorkspaceSnapshot\(\s*\)/.test(line))
        found.push({ line: index + 1, value: 'createWorkspaceSnapshot()' })
      continue
    }
    for (const match of line.matchAll(/(['"`])(\.\.?\/[^'"`]*|\.\.)\1/g)) {
      const value = match[2] ?? ''
      if (!normalize(join(dirname(path), value)).startsWith('tools/')) {
        found.push({ line: index + 1, value })
      }
    }
    if (/\bcreateWorkspaceSnapshot\(\s*\)/.test(line)) {
      found.push({ line: index + 1, value: 'createWorkspaceSnapshot()' })
    }
  }
  return found
}
