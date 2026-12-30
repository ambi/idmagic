// フロントエンドの置き場所どうしの import の向きを確かめる
// (docs/design/application/frontend.md の依存の向き)。機能スライスは別の機能スライスを参照しない。

import { posix } from 'node:path'

const SOURCE_ROOT = 'idmagic/frontend/src/'
// import と export の from、副作用だけの import、動的 import の参照先を拾う。
const IMPORT = /\b(?:from|import)\s*\(?\s*['"]([^'"]+)['"]/g

type Layer = 'routes' | 'features' | 'components' | 'lib' | 'api'

const ALLOWED: Record<Layer, readonly Layer[]> = {
  routes: ['routes', 'features', 'components', 'lib', 'api'],
  features: ['features', 'components', 'lib', 'api'],
  components: ['components', 'lib', 'api'],
  lib: ['lib', 'api'],
  api: ['api'],
}

function layerOf(path: string): Layer | undefined {
  if (!path.startsWith(SOURCE_ROOT)) return undefined
  const [top = ''] = path.slice(SOURCE_ROOT.length).split('/')
  switch (top.replace(/\.(ts|tsx)$/, '')) {
    case 'routes':
    case 'router':
    case 'routeTree.gen':
      return 'routes'
    case 'features':
      return 'features'
    case 'components':
      return 'components'
    case 'lib':
      return 'lib'
    case 'api':
    case 'types':
    case 'contract.gen':
      return 'api'
    default:
      return undefined
  }
}

function sliceOf(path: string): string | undefined {
  return path.startsWith(`${SOURCE_ROOT}features/`)
    ? path.slice(SOURCE_ROOT.length).split('/')[1]
    : undefined
}

function isTest(path: string): boolean {
  return /\.test\.(ts|tsx)$/.test(path)
}

/** 置き場所の間の向きはテストを対象にしないので、機能スライスの外のテストは読まない。 */
export function isFrontendImportTarget(path: string): boolean {
  if (!/\.(ts|tsx)$/.test(path) || layerOf(path) === undefined) return false
  return !isTest(path) || sliceOf(path) !== undefined
}

function resolveImport(path: string, specifier: string): string | undefined {
  if (specifier.startsWith('@/')) return posix.join(SOURCE_ROOT, specifier.slice(2))
  if (specifier.startsWith('.')) return posix.join(posix.dirname(path), specifier)
  return undefined
}

function isAllowed(path: string, from: Layer, target: string): boolean {
  const slice = sliceOf(target)
  if (from === 'features' && slice !== undefined && slice !== sliceOf(path)) return false
  if (isTest(path)) return true
  if (from === 'api' && target.startsWith(`${SOURCE_ROOT}lib/i18n/`)) return true
  const to = layerOf(target)
  return to !== undefined && ALLOWED[from].includes(to)
}

export function disallowedFrontendImports(
  path: string,
  source: string,
): Array<{ line: number; target: string }> {
  const from = layerOf(path)
  if (from === undefined) return []
  return [...source.matchAll(IMPORT)].flatMap((match) => {
    const target = resolveImport(path, match[1] ?? '')
    if (target === undefined || isAllowed(path, from, target)) return []
    return [{ line: source.slice(0, match.index).split('\n').length, target }]
  })
}
