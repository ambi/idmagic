/**
 * リテラルの文字列置換の、引数の解析、対象の選択、置換の計画を持つ。
 *
 * どの関数もファイルを読み書きしない。読み書きと終了コードは `main.ts` が持つ。
 */

import { relative, resolve } from 'node:path'

export const USAGE = `usage: mise run replace-text -- --old <text> --new <text> [--count <n>] [--dry-run] [--] <path|glob>...

Replaces every literal occurrence of --old with --new. Values are taken verbatim:
a leading "-" and backslashes are not interpreted.
Paths and globs are relative to the repository root, or absolute inside it. A directory
selects every file under it. Files come from git (tracked and untracked, not ignored),
so hidden directories are included and ignored files are never selected.
Nothing is written unless every pattern selects a file, at least one occurrence is found,
and the total equals --count when given. --dry-run reports without writing.
`

export type Options = {
  old: string
  new: string
  count: number | undefined
  dryRun: boolean
  patterns: string[]
}

export type ParseResult = { kind: 'ok'; options: Options } | { kind: 'usage'; message: string }

const VALUE_OPTIONS = ['--old', '--new', '--count'] as const
type ValueOption = (typeof VALUE_OPTIONS)[number]

const isValueOption = (name: string): name is ValueOption =>
  (VALUE_OPTIONS as readonly string[]).includes(name)

/**
 * 値を取るオプションは、直後の引数を `-` で始まっても値として受け取る。
 * srgn ではこれがオプションとして解析され、妨げの記録の大半を占めた。
 */
export const parseArgs = (argv: readonly string[]): ParseResult => {
  const values: Partial<Record<ValueOption, string>> = {}
  const patterns: string[] = []
  let dryRun = false

  for (let index = 0; index < argv.length; index++) {
    const arg = argv[index] as string
    if (arg === '--') {
      patterns.push(...argv.slice(index + 1))
      break
    }
    if (arg === '--dry-run') {
      dryRun = true
      continue
    }
    if (!arg.startsWith('--')) {
      patterns.push(arg)
      continue
    }
    const equals = arg.indexOf('=')
    const name = equals === -1 ? arg : arg.slice(0, equals)
    if (!isValueOption(name)) return usage(`unknown option: ${name}`)
    if (values[name] !== undefined) return usage(`${name} given more than once`)
    if (equals !== -1) {
      values[name] = arg.slice(equals + 1)
      continue
    }
    if (index + 1 >= argv.length) return usage(`${name} needs a value`)
    index++
    values[name] = argv[index] as string
  }

  const { '--old': old, '--new': replacement, '--count': countText } = values
  if (old === undefined) return usage('--old is required')
  if (replacement === undefined) return usage('--new is required')
  if (old === '') return usage('--old must not be empty')
  if (old === replacement) return usage('--old and --new are identical')
  if (countText !== undefined && !/^[1-9][0-9]*$/.test(countText)) {
    return usage('--count must be a positive integer')
  }
  if (patterns.length === 0) return usage('at least one path or glob is required')

  return {
    kind: 'ok',
    options: {
      old,
      new: replacement,
      count: countText === undefined ? undefined : Number(countText),
      dryRun,
      patterns,
    },
  }
}

const usage = (message: string): ParseResult => ({ kind: 'usage', message })

export type Selection = { kind: 'ok'; files: string[] } | { kind: 'unmatched'; patterns: string[] }

/**
 * パターンの和に一致する候補を、根からの相対パスの順に返す。
 * 一つでもファイルを選ばないパターンがあれば、一部のファイルだけを変えないよう失敗にする。
 */
export const selectFiles = (input: {
  candidates: readonly string[]
  patterns: readonly string[]
  root: string
  isDirectory: (path: string) => boolean
}): Selection => {
  const selected = new Set<string>()
  const unmatched: string[] = []
  for (const pattern of input.patterns) {
    const glob = new Bun.Glob(toRootGlob(pattern, input.root, input.isDirectory))
    const matches = input.candidates.filter((candidate) => glob.match(candidate))
    if (matches.length === 0) unmatched.push(pattern)
    for (const match of matches) selected.add(match)
  }
  if (unmatched.length > 0) return { kind: 'unmatched', patterns: unmatched }
  return { kind: 'ok', files: [...selected].sort() }
}

/** 絶対パス、`./`、末尾の `/` を、根からの相対の glob にそろえ、ディレクトリーをその下の全ファイルにする。 */
const toRootGlob = (pattern: string, root: string, isDirectory: (path: string) => boolean) => {
  const path = relative(root, resolve(root, pattern))
  if (path === '') return '**'
  return isDirectory(path) ? `${path}/**` : path
}

export type FilePlan = { path: string; count: number; lines: number[]; content: string }

/** 一致を左から重ならずに数え、一致したファイルだけの置換後の内容を返す。 */
export const planReplacement = (
  files: readonly { path: string; content: string }[],
  old: string,
  replacement: string,
): FilePlan[] =>
  files.flatMap(({ path, content }) => {
    const pieces = content.split(old)
    if (pieces.length === 1) return []
    const lines: number[] = []
    let line = 1
    for (const piece of pieces.slice(0, -1)) {
      line += countNewlines(piece)
      lines.push(line)
      line += countNewlines(old)
    }
    return [{ path, count: pieces.length - 1, lines, content: pieces.join(replacement) }]
  })

const countNewlines = (text: string) => text.split('\n').length - 1

export const formatPlan = (plans: readonly FilePlan[]) =>
  plans
    .map(
      ({ path, count, lines }) =>
        `${path}: ${count} (${lines.length === 1 ? 'line' : 'lines'} ${lines.join(', ')})\n`,
    )
    .join('')

export const plural = (count: number, noun: string) => `${count} ${noun}${count === 1 ? '' : 's'}`
