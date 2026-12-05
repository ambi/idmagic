const NON_CODE = /\/\/[^\n]*|\/\*[\s\S]*?\*\/|"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'|`[^`]*`/g

function blank(text: string): string {
  return text.replace(/[^\r\n]/g, ' ')
}

/** 位置を保ってコメントを除く。呼び出しの引数として読む文字列は残す。 */
export function withoutGoComments(source: string): string {
  return source.replace(NON_CODE, (token) => (token.startsWith('/') ? blank(token) : token))
}

export function maskGoNonCode(source: string): string {
  return source.replace(NON_CODE, blank)
}

export function goDirectory(path: string): string {
  return path.slice(0, Math.max(0, path.lastIndexOf('/')))
}

export function splitGoArguments(source: string): string[] {
  const code = maskGoNonCode(source)
  const args: string[] = []
  let start = 0
  let depth = 0
  for (let i = 0; i < code.length; i++) {
    const char = code.charAt(i)
    if ('({['.includes(char)) depth++
    else if (')}]'.includes(char)) depth--
    else if (char === ',' && depth === 0) {
      args.push(source.slice(start, i).trim())
      start = i + 1
    }
  }
  const last = source.slice(start).trim()
  if (last) args.push(last)
  return args
}
