import { describe, expect, it } from 'bun:test'
import { disallowedFrontendImports, isFrontendImportTarget } from './frontend-imports.ts'

const SRC = 'idmagic/frontend/src'

function targets(path: string, source: string): string[] {
  return disallowedFrontendImports(`${SRC}/${path}`, source).map((found) =>
    found.target.slice(SRC.length + 1),
  )
}

describe('isFrontendImportTarget', () => {
  it('targets production sources and skips tests, test support, and files outside src', () => {
    expect(isFrontendImportTarget(`${SRC}/lib/adminNav.ts`)).toBe(true)
    expect(isFrontendImportTarget(`${SRC}/components/AuthShell.tsx`)).toBe(true)
    expect(isFrontendImportTarget(`${SRC}/components/AuthShell.test.tsx`)).toBe(false)
    expect(isFrontendImportTarget(`${SRC}/test/globals.ts`)).toBe(false)
    expect(isFrontendImportTarget('idmagic/frontend/tests/support/admin-navigation.ts')).toBe(false)
  })
})

describe('disallowedFrontendImports', () => {
  it('reports the line and target of an import from lib to components', () => {
    const source = [
      "import { tenantURL } from '../api'",
      'import {',
      '  shellDictionary,',
      "} from '../components/shell.i18n'",
    ].join('\n')
    expect(disallowedFrontendImports(`${SRC}/lib/adminNav.ts`, source)).toEqual([
      { line: 4, target: `${SRC}/components/shell.i18n` },
    ])
  })

  it('reports aliased, type-only, dynamic, and re-exporting imports', () => {
    const source = [
      "import { Button } from '@/components/ui/button'",
      "import type { Props } from '../components/AdminShell'",
      "const page = await import('../features/account/AccountHomePage')",
      "export { Brand } from '../components/Brand'",
    ].join('\n')
    expect(targets('lib/a.ts', source)).toEqual([
      'components/ui/button',
      'components/AdminShell',
      'features/account/AccountHomePage',
      'components/Brand',
    ])
  })

  it('rejects each layer importing a layer above it or test support', () => {
    expect(targets('components/A.tsx', "import { X } from '../features/account/X'")).toEqual([
      'features/account/X',
    ])
    expect(targets('features/account/A.tsx', "import { r } from '../../router'")).toEqual([
      'router',
    ])
    expect(targets('api/core.ts', "import { cn } from '../lib/utils'")).toEqual(['lib/utils'])
    expect(targets('lib/a.ts', "import { stub } from '../test/globals'")).toEqual(['test/globals'])
  })

  it('accepts the directions the design allows', () => {
    expect(
      targets('api/core.ts', "import { commonDictionary } from '../lib/i18n/common.i18n'"),
    ).toEqual([])
    expect(
      targets('lib/a.ts', "import type { User } from '../types'\nimport { x } from './utils'"),
    ).toEqual([])
    expect(
      targets(
        'components/A.tsx',
        "import { cn } from '@/lib/utils'\nimport { logout } from '../api'\nimport React from 'react'",
      ),
    ).toEqual([])
    expect(
      targets('routes/admin/users.tsx', "import { V } from '../../features/admin-users/V'"),
    ).toEqual([])
  })
})
