// フロントエンドの置き場所どうしの import の向きを確かめる
// (docs/design/application/frontend.md の依存の向き)。
// 機能スライスどうしの参照は、まだこの検査の対象にしていない。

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

/** テストは、画面の外枠を実際の画面で包んで確かめるなど、上の層を読むことがあるので対象にしない。 */
export function isFrontendImportTarget(path: string): boolean {
  return /\.(ts|tsx)$/.test(path) && !/\.test\.(ts|tsx)$/.test(path) && layerOf(path) !== undefined
}

function resolveImport(path: string, specifier: string): string | undefined {
  if (specifier.startsWith('@/')) return posix.join(SOURCE_ROOT, specifier.slice(2))
  if (specifier.startsWith('.')) return posix.join(posix.dirname(path), specifier)
  return undefined
}

function isAllowed(from: Layer, target: string): boolean {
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
    if (target === undefined || isAllowed(from, target)) return []
    return [{ line: source.slice(0, match.index).split('\n').length, target }]
  })
}
