import { goTreeFiles } from '../../workspace/src/go-trees.ts'
import type { WorkspaceSnapshot } from '../../workspace/src/workspace.ts'
import type { CheckOutcome } from './runner.ts'
import { documentPathLiterals } from './test-document-reads.ts'
import { repositoryReads } from './tool-test-inputs.ts'

/** 拒否する書き方を fixture の文字列として持つ、この検査自身のテスト。 */
const OWN_TESTS = new Set([
  'tools/check/src/test-document-reads.test.ts',
  'tools/check/src/tool-test-inputs.test.ts',
])

/**
 * テストの入力を、変更から選べる範囲に閉じる。
 * テストが文書やリポジトリの設定を読むと、それらだけの変更がテストの結果を変え、変更の影響からテストを選べなくなる。
 * Go のテストは文書を名指さず、入力をパッケージの `testdata` に置く。
 * ツールのテストは `tools/` の外を読まず、fixture を使う。リポジトリの状態の検査は `*.repository.ts` に置く。
 */
export async function checkTestInputs(snapshot: WorkspaceSnapshot): Promise<CheckOutcome> {
  const lines: string[] = []
  const goTests = (await goTreeFiles(snapshot)).filter((path) => path.endsWith('_test.go'))
  for (const path of goTests) {
    for (const literal of documentPathLiterals(await snapshot.read(path)))
      lines.push(
        `${path}:${literal.line}: test names documentation ${JSON.stringify(literal.value)}; ` +
          "move the input to the package's testdata",
      )
  }
  const toolTests = (await snapshot.files('tools')).filter(
    (path) => path.endsWith('.test.ts') && !path.includes('/node_modules/') && !OWN_TESTS.has(path),
  )
  for (const path of toolTests) {
    for (const read of repositoryReads(path, await snapshot.read(path)))
      lines.push(
        `${path}:${read.line}: test reads the repository through ${read.value}; use a fixture`,
      )
  }
  return lines.length
    ? { ok: false, lines }
    : {
        ok: true,
        lines: [
          `ok  ${goTests.length} Go test file(s) read no documentation, ${toolTests.length} tool test file(s) read no repository state`,
        ],
      }
}
