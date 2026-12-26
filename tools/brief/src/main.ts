#!/usr/bin/env bun

/**
 * 変更の種類、対象、規範参照と、一次情報が持つ作業条件から着手時の候補を組み立てる。
 * 名前の言及と配置から導く候補は、実装や検証の完了を証明しない。
 */

import { readdir, readFile, realpath } from 'node:fs/promises'
import { relative, resolve } from 'node:path'
import { createWorkspaceSnapshot } from '../../workspace/src/workspace.ts'
import { deriveContext, measureCandidates, neighborCandidates, renderContext } from './context.ts'
import { collectTraces } from './traces.ts'
import {
  COVERAGE_NOTE,
  coverageLine,
  coverageOf,
  escapeRegExpLiteral,
  extractDeclaration,
  partitionSources,
} from './brief.ts'

const root = resolve(process.env.SPEC_WORKSPACE_ROOT ?? resolve(import.meta.dir, '../../..'))
const usage =
  'Usage: brief [--kind <kind>] [--target <path>] [--requirement <id>] [--symbol <TypeSpec symbol>] [--concern boundary|effects|contract|security|performance] [--include history|neighbors]\n' +
  'Give at least one --target, --requirement, or --symbol. Options may repeat.\n'
const KINDS = [
  'feature',
  'bugfix',
  'refactor',
  'docs',
  'tooling',
  'maintenance',
  'infrastructure',
  'operations',
  'research',
]
if (process.argv[2] === '--help') {
  process.stdout.write(usage)
  process.exit(0)
}

function git(...args: string[]): string {
  const result = Bun.spawnSync(['git', ...args], { cwd: root })
  return result.exitCode === 0 ? result.stdout.toString().trimEnd() : ''
}

/**
 * Files naming an identifier the traceability walk does not index.
 *
 * That walk collects `REQ-*` and `EX-*`, which is what the Traceability page
 * draws. A standards requirement is a normative reference too, so when the
 * index has nothing, the working tree is asked directly rather than reporting
 * that nothing exists.
 */
function namingFiles(id: string, word = false): string[] {
  const found = git(
    'grep',
    '-l',
    '--fixed-strings',
    ...(word ? ['-w'] : []),
    id,
    '--',
    ':!docs',
    ':!spec',
  )
  return found === '' ? [] : found.split('\n')
}

/** The document under docs/ that declares a normative identifier, with its declaration. */
async function declaringDocument(
  id: string,
): Promise<{ path: string; declaration: string } | undefined> {
  const found = git('grep', '-l', '--fixed-strings', '-w', id, '--', 'docs')
  for (const path of found === '' ? [] : found.split('\n')) {
    const declaration = extractDeclaration(await readFile(resolve(root, path), 'utf8'), id)
    if (declaration) return { path, declaration }
  }
  return undefined
}

/** Where TypeSpec declares a symbol, as `<path>:<line>`. */
async function declarationOf(
  symbol: string,
  files: readonly string[],
): Promise<string | undefined> {
  const name = symbol.split('.').at(-1) ?? symbol
  const pattern = new RegExp(
    `^\\s*(?:@\\w+\\s+)*(?:model|op|interface|enum|union|namespace|scalar|alias)\\s+${escapeRegExpLiteral(name)}\\b`,
  )
  for (const file of files) {
    const lines = (await readFile(resolve(root, file), 'utf8')).split('\n')
    const index = lines.findIndex((line) => pattern.test(line))
    if (index >= 0) return `${file}:${index + 1}`
  }
  return undefined
}

async function typespecFiles(directory: string, found: string[] = []): Promise<string[]> {
  for (const entry of await readdir(resolve(root, directory), { withFileTypes: true })) {
    if (entry.name === 'generated') continue
    const path = `${directory}/${entry.name}`
    if (entry.isDirectory()) await typespecFiles(path, found)
    else if (entry.name.endsWith('.tsp')) found.push(path)
  }
  return found
}

const seed = {
  kind: 'feature',
  targets: [] as string[],
  concerns: [] as string[],
  specification: false,
}
const requirements: string[] = []
const symbols: string[] = []
const include = new Set<string>()
try {
  const args = process.argv.slice(2)
  for (let index = 0; index < args.length; index += 2) {
    const option = args[index]
    const value = args[index + 1]
    if (!value || value.startsWith('--')) throw new Error(`Missing value for ${option}`)
    if (option === '--kind') {
      if (!KINDS.includes(value)) throw new Error(`Unknown kind: ${value}`)
      seed.kind = value
    } else if (option === '--target') {
      const target = relative(root, resolve(root, value))
      const actual = relative(await realpath(root), await realpath(resolve(root, target)))
      if (
        target.startsWith('../') ||
        actual.startsWith('../') ||
        target === '..' ||
        actual === '..' ||
        target === ''
      )
        throw new Error(`Target must stay within the repository: ${value}`)
      seed.targets.push(target)
    } else if (option === '--requirement') {
      requirements.push(value)
    } else if (option === '--symbol') {
      symbols.push(value)
    } else if (option === '--concern') {
      if (!['boundary', 'effects', 'contract', 'security', 'performance'].includes(value))
        throw new Error(`Unknown concern: ${value}`)
      seed.concerns.push(value)
    } else if (option === '--include') {
      if (!['history', 'neighbors'].includes(value)) throw new Error(`Unknown expansion: ${value}`)
      include.add(value)
    } else throw new Error(`Unknown option: ${option}`)
  }
  if (seed.targets.length + requirements.length + symbols.length === 0)
    throw new Error('Nothing to brief: give --target, --requirement, or --symbol')
} catch (error) {
  process.stderr.write(`${error instanceof Error ? error.message : String(error)}\n${usage}`)
  process.exit(2)
}

const declared = new Map<string, { path: string; declaration: string } | undefined>()
for (const id of requirements) declared.set(id, await declaringDocument(id))
seed.specification = requirements.length + symbols.length > 0
seed.targets = [
  ...new Set([
    ...seed.targets,
    ...[...declared.values()].flatMap((one) => (one ? [one.path] : [])),
  ]),
]
const workspace = createWorkspaceSnapshot(root)
const context = await deriveContext(seed, workspace)

const lines: string[] = [
  '# Brief',
  '',
  `Kind: ${seed.kind}; targets: ${seed.targets.join(', ') || 'none'}; concerns: ${seed.concerns.join(', ') || 'none'}`,
  '',
  ...renderContext(context, await measureCandidates(context, workspace)),
]
// 判定の意味は 1 回だけ言う。記号ごとに繰り返せば、出力を読む時間が増える。
if (seed.specification) lines.push(COVERAGE_NOTE, '')

const traces = new Map(
  (requirements.length > 0 ? await collectTraces(root) : []).map((trace) => [trace.id, trace]),
)
const modules = new Set<string>()

for (const id of requirements) {
  const found = declared.get(id)
  modules.add(found?.path.match(/^docs\/modules\/([^/]+)\//)?.[1] ?? '')
  lines.push(
    `## ${id}`,
    '',
    found ? `Declared in ${found.path}` : 'Declared nowhere under docs/',
    '',
  )
  if (found) lines.push('```markdown', found.declaration, '```', '')
  const sources = traces.get(id)?.sources ?? namingFiles(id)
  const partition = partitionSources(sources)
  lines.push(
    `- Named by tests: ${partition.tests.join(', ') || 'none'}`,
    `- Named by implementation: ${partition.implementation.join(', ') || 'none'}`,
    `- Coverage: ${coverageLine(coverageOf(found?.declaration, sources))}`,
    '',
  )
}

const tspFiles = symbols.length > 0 ? await typespecFiles('spec') : []
for (const symbol of symbols) {
  const declaration = await declarationOf(symbol, tspFiles)
  modules.add(declaration?.match(/^spec\/idmagic\/modules\/([^/]+)\//)?.[1] ?? '')
  // 完全修飾名は Go にも TypeScript にも現れないので、宣言された名前で問う。
  // `declarationOf` が宣言を探すときと同じ名前であり、答えの主語が揃う。
  const name = symbol.split('.').at(-1) ?? symbol
  lines.push(
    `## ${symbol}`,
    '',
    `- Declared at: ${declaration ?? 'not found under spec/'}`,
    `- Coverage: ${coverageLine(coverageOf(declaration, namingFiles(name, true)))}`,
    '',
  )
}

const paths = seed.targets
if (include.has('history') && paths.length > 0) {
  lines.push(
    '## Recent history',
    '',
    '```',
    git('log', '-5', '--oneline', '--', ...paths),
    '```',
    '',
  )
}

// A recent change to the same module is the nearest precedent, and the
// most recent ones are the ones whose conventions still hold.
const named = new Set<string>()
for (const module of include.has('history') ? modules : []) {
  if (module === '') continue
  const result = Bun.spawnSync(
    ['git', 'log', '-5', '--format=%h %s', '--', `docs/modules/${module}`],
    {
      cwd: root,
    },
  )
  for (const line of result.stdout.toString().trimEnd().split('\n')) {
    if (line !== '') named.add(line)
  }
}
if (named.size > 0) {
  lines.push('## Recent work on the same module', '', ...[...named].map((one) => `- ${one}`), '')
}

if (include.has('neighbors')) {
  lines.push(
    '## Neighbor candidates',
    '',
    'Inferred from public contract text; these are not required reading or verified dependencies.',
    '',
  )
  for (const candidate of await neighborCandidates(context, workspace))
    lines.push(
      `- ${candidate.location} [inferred]; origin: ${candidate.origin}; reason: ${candidate.reason}`,
    )
  lines.push('')
}

process.stdout.write(
  `${lines.filter((line, index, all) => line !== '' || all[index - 1] !== '').join('\n')}\n`,
)
