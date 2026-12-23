/**
 * リポジトリの根からの `docs/`、またはパッケージから `../` でさかのぼった先の `docs/`。
 * パッケージの中の `testdata/docs/`、URL の途中の `/docs/`、名前としての `docs` は文書のパスではない。
 */
const DOCUMENT_PATH = /^(?:\.\/)?(?:\.\.\/)*docs\//

/**
 * Go のソースの文字列リテラルのうち、文書を指すパスを返す。コメントの中の `docs/` は、
 * テストが固定する仕様の出典を示す書き方なので数えない。
 */
export function documentPathLiterals(source: string): Array<{ line: number; value: string }> {
  const found: Array<{ line: number; value: string }> = []
  let line = 1
  let index = 0
  const take = (end: number) => {
    const text = source.slice(index, end)
    line += text.split('\n').length - 1
    index = end
    return text
  }
  while (index < source.length) {
    const char = source[index]
    const next = source[index + 1]
    if (char === '/' && next === '/') {
      const end = source.indexOf('\n', index)
      take(end < 0 ? source.length : end)
    } else if (char === '/' && next === '*') {
      const end = source.indexOf('*/', index + 2)
      take(end < 0 ? source.length : end + 2)
    } else if (char === '"' || char === "'" || char === '`') {
      const start = line
      let end = index + 1
      while (end < source.length && source[end] !== char) {
        if (char !== '`' && source[end] === '\\') end += 1
        if (char !== '`' && source[end] === '\n') break
        end += 1
      }
      const literal = take(Math.min(end + 1, source.length))
      const value = literal.slice(1, -1)
      if (char !== "'" && DOCUMENT_PATH.test(value)) found.push({ line: start, value })
    } else {
      take(index + 1)
    }
  }
  return found
}
