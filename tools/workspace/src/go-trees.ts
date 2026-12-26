import type { WorkspaceSnapshot } from './workspace.ts'

/** 本リポジトリの Go のコードを置く最上位のディレクトリ。IdMagic と MCP Gateway で分ける。 */
export const GO_TREES = ['backend', 'mcpgateway'] as const

/** パスが Go のコードを置くディレクトリの下にあるか。 */
export function inGoTree(path: string): boolean {
  return GO_TREES.some((tree) => path.startsWith(`${tree}/`))
}

/** 両方の製品のディレクトリの下にあるファイルを返す。片方だけを走査して検査から漏らさないために使う。 */
export async function goTreeFiles(
  snapshot: WorkspaceSnapshot,
  excludedNames?: readonly string[],
): Promise<string[]> {
  const trees = GO_TREES.filter((tree) => snapshot.exists(tree))
  return (await Promise.all(trees.map((tree) => snapshot.files(tree, excludedNames)))).flat()
}
