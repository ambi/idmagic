import { GO_TREES } from '../../workspace/src/go-trees.ts'

/**
 * タスクに渡されたパッケージの指定を確かめ、誤っていれば正しい書き方を返す。
 * go test に任せると、テスト名を先に渡したときも標準ライブラリーのパッケージがないと報告される。
 */
export function packageArgumentError(
  argument: string,
  modulePath: string,
  directoryExists: (path: string) => boolean,
): string | undefined {
  const rooted = argument.startsWith('./')
    ? argument.slice(2)
    : argument.startsWith(`${modulePath}/`)
      ? argument.slice(modulePath.length + 1)
      : undefined
  const path = rooted ?? argument
  const directory = path.replace(/(^|\/)\.\.\.$/, '').replace(/\/$/, '')
  if (rooted !== undefined && (directory === '' || directoryExists(directory))) return undefined

  // ソースツリーの名前は省かれやすいので、補って探す。
  const candidate = ['', ...GO_TREES.map((tree) => `${tree}/`)].find((prefix) =>
    directoryExists(`${prefix}${directory}`),
  )
  const hint = candidate === undefined ? '' : `; did you mean ./${candidate}${path}?`
  return (
    `${argument} is not a package directory in this repository${hint}\n` +
    'the package comes first, as a path from the repository root such as ./idmagic/oauth2/...'
  )
}
