import { citedNormativeIds } from '../../check/src/normative-coverage.ts'

const TOP_LEVEL_FUNCTION = /^func\s+(\([^)]*\)\s*)?([A-Za-z_][A-Za-z0-9_]*)\s*[([]/
/** `go test` が実行する関数の名前。接頭辞の次が小文字の関数はテストではない。 */
const TEST_NAME = /^(?:Test|Fuzz)(?:[^a-z]|$)/

/**
 * Go のテストファイルから、宣言済みの規範 ID を引くテスト関数の名前を返す。
 *
 * 引用は、関数の直上の `//spec:covers` と、関数の本体にある ID だけの文字列リテラルに限る。
 * 関数の外に置いた表のリテラルは、どのテストが使うかを字面から決められないので数えない。
 * 数えると、仕様を引かないテストが実行したコードまで候補から外れる。
 */
export function specCitingTests(source: string, declaredIds: readonly string[]): string[] {
  const lines = source.split('\n')
  const citing: string[] = []
  for (const [index, line] of lines.entries()) {
    const declaration = line.match(TOP_LEVEL_FUNCTION)
    const name = declaration?.[2]
    if (!name || declaration[1] !== undefined || !TEST_NAME.test(name)) continue

    let first = index
    while (first > 0 && lines[first - 1]!.startsWith('//')) first -= 1
    let last = index
    // 一行で閉じる関数でなければ、行頭の閉じ括弧までが本体である。
    if (!line.trimEnd().endsWith('}')) {
      while (last < lines.length - 1 && lines[last] !== '}') last += 1
    }
    const text = lines.slice(first, last + 1).join('\n')
    if (citedNormativeIds([text], declaredIds).size > 0) citing.push(name)
  }
  return citing
}
