#!/usr/bin/env bun

/**
 * リテラルの文字列を、Git が知るファイルの中で置換する。
 *
 * すべての検査を通ったときだけ書き込み、通らなければどのファイルも変えない。
 * 終了コードは、成功が 0、一致の条件を満たさないときが 1、引数の誤りが 2 である。
 */

import { statSync } from 'node:fs'
import { join } from 'node:path'
import { formatPlan, parseArgs, planReplacement, plural, selectFiles, USAGE } from './replace.ts'

function fail(message: string, code: number): never {
  process.stderr.write(`${message}\n`)
  process.exit(code)
}

const git = (args: string[]) => {
  const result = Bun.spawnSync(['git', ...args], { stdout: 'pipe', stderr: 'pipe' })
  if (result.exitCode !== 0) fail(result.stderr.toString().trim(), 2)
  return result.stdout.toString()
}

const parsed = parseArgs(process.argv.slice(2))
if (parsed.kind === 'usage') fail(`${parsed.message}\n${USAGE}`, 2)
const { options } = parsed

const root = git(['rev-parse', '--show-toplevel']).trim()
// 作業ツリーから消したが索引に残るファイルは読めないので、存在するものだけを候補にする。
const candidates = git(['-C', root, 'ls-files', '--cached', '--others', '--exclude-standard', '-z'])
  .split('\0')
  .filter((path) => path !== '' && statSync(join(root, path), { throwIfNoEntry: false })?.isFile())

const selection = selectFiles({
  candidates,
  patterns: options.patterns,
  root,
  isDirectory: (path) =>
    statSync(join(root, path), { throwIfNoEntry: false })?.isDirectory() ?? false,
})
if (selection.kind === 'unmatched') {
  fail(
    `no file matches: ${selection.patterns.join(', ')} (only files in the repository that git does not ignore are selected); nothing was written`,
    1,
  )
}
const { files } = selection

const decoder = new TextDecoder('utf-8', { fatal: true })
const contents = await Promise.all(
  files.map(async (path) => {
    try {
      return [{ path, content: decoder.decode(await Bun.file(join(root, path)).arrayBuffer()) }]
    } catch {
      // UTF-8 として読めないファイル（画像など）は置換の対象にしない。
      return []
    }
  }),
)

const plans = planReplacement(contents.flat(), options.old, options.new)
const total = plans.reduce((sum, plan) => sum + plan.count, 0)
process.stdout.write(formatPlan(plans))

if (total === 0)
  fail(`no occurrence of --old in ${plural(files.length, 'file')}; nothing was written`, 1)
if (options.count !== undefined && total !== options.count) {
  fail(`expected ${plural(options.count, 'occurrence')} but found ${total}; nothing was written`, 1)
}

const summary = `${plural(total, 'occurrence')} in ${plural(plans.length, 'file')}`
if (options.dryRun) {
  process.stdout.write(`would replace ${summary}\n`)
} else {
  for (const plan of plans) await Bun.write(join(root, plan.path), plan.content)
  process.stdout.write(`replaced ${summary}\n`)
}
