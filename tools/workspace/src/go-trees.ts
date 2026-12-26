import type { WorkspaceSnapshot } from './workspace.ts'

/** 本リポジトリの製品のコードを置く最上位のディレクトリ。IdMagic と MCP Gateway で分ける。 */
export const GO_TREES = ['idmagic', 'mcpgateway'] as const

/**
 * 製品のディレクトリの下で、Go のパッケージに属さない入力だけを置く場所。
 * Go のテストが読むファイルを含むので、変更を Go の検査から漏らさないように Go の木から除く。
 */
const NON_GO_TREES = ['idmagic/frontend', 'idmagic/seed'] as const

/** パスが Go のコードを置くディレクトリの下にあるか。 */
export function inGoTree(path: string): boolean {
  return (
    GO_TREES.some((tree) => path.startsWith(`${tree}/`)) &&
    !NON_GO_TREES.some((tree) => path === tree || path.startsWith(`${tree}/`))
  )
}

/** 両方の製品の Go の木の下にあるファイルを返す。片方だけを走査して検査から漏らさないために使う。 */
export async function goTreeFiles(
  snapshot: WorkspaceSnapshot,
  excludedNames: readonly string[] = [],
): Promise<string[]> {
  const trees = GO_TREES.filter((tree) => snapshot.exists(tree))
  const excluded = [...new Set([...excludedNames, 'node_modules'])]
  const files = await Promise.all(trees.map((tree) => snapshot.files(tree, excluded)))
  return files.flat().filter(inGoTree)
}
