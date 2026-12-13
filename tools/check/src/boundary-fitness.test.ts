import { describe, expect, it } from 'bun:test'
import {
  findBoundaryViolations,
  goImportPaths,
  parseLogicalArchitecture,
  reconcileBoundaryDebt,
  responsibilityCategories,
  type BoundaryDebtEntry,
  type GoSource,
} from './boundary-fitness.ts'

const HEADER = '| モジュール | 公開方式 | 公開パッケージ | Go パッケージ | 責務 |'

function logicalArchitecture(rows: string[]): string {
  return [
    '# Logical architecture',
    '',
    '## モジュールの責務',
    '',
    HEADER,
    '| --- | --- | --- | --- | --- |',
    '| [System](system.md) | 組み立て地点 | なし | `backend/cmd`, `backend/shared/http/server_http`, `frontend/` | Wiring |',
    ...rows,
    '',
  ].join('\n')
}

/** 依存規則の既定の宣言。両方のモジュールが `domain` と `ports` を公開する。 */
const ROWS = [
  '| [Supplier](supplier.md) | `internal` | `backend/supplier/domain`, `backend/supplier/ports` | `backend/supplier` | Supplies a model |',
  '| [Customer](customer.md) | `internal` | `backend/customer/domain`, `backend/customer/ports` | `backend/customer` | Uses the model |',
]

const INTERNAL_SUPPLIER_ROW =
  '| [Supplier](supplier.md) | `internal` | `backend/supplier/api` | `backend/supplier` | Supplies a model |'

/** 公開パッケージを持たない Customer。公開の宣言の診断を Supplier だけに絞るときに使う。 */
const PRIVATE_CUSTOMER_ROW =
  '| [Customer](customer.md) | `internal` | なし | `backend/customer` | Uses the model |'

function analyze(sources: GoSource[], rows = ROWS) {
  return findBoundaryViolations({
    modulePath: 'example.com/product',
    architecture: parseLogicalArchitecture(logicalArchitecture(rows)),
    sources,
  })
}

function goFile(path: string, ...imports: string[]): GoSource {
  const name = path.split('/').at(-2) ?? 'main'
  return {
    path,
    source: [
      `package ${name}`,
      ...imports.map((imported) => `import "example.com/product/${imported}"`),
      '',
    ].join('\n'),
  }
}

function kinds(sources: GoSource[], rows?: string[]): string[] {
  return analyze(sources, rows).violations.map((violation) => violation.kind)
}

describe('responsibilityCategories', () => {
  it('maps each module to the third-level heading above its responsibility table row', () => {
    const markdown = [
      '## モジュール',
      '',
      '### 基盤',
      '',
      '前置き。',
      '',
      HEADER,
      '| --- | --- | --- | --- | --- |',
      '| [Tenancy](tenancy/README.md) | `internal` | なし | `backend/tenancy` | Tenants |',
      '',
      '### 連携プロトコル',
      '',
      HEADER,
      '| --- | --- | --- | --- | --- |',
      '| [OAuth2](oauth2/README.md) | `internal` | なし | `backend/oauth2` | OAuth |',
      '| [Saml](saml/README.md) | `internal` | なし | `backend/saml` | SAML |',
      '',
      '| 区分 | 説明 |',
      '| --- | --- |',
      '| [NotAModule](x/README.md) | 責務表ではない |',
    ].join('\n')

    expect([...responsibilityCategories(markdown)]).toEqual([
      ['Tenancy', '基盤'],
      ['OAuth2', '連携プロトコル'],
      ['Saml', '連携プロトコル'],
    ])
  })
})

describe('parseLogicalArchitecture', () => {
  const responsibilities = [
    '| モジュール | 実装パス | 責務 |',
    '| --- | --- | --- |',
    '| [System](system/README.md) | `backend/cmd` | Wiring |',
    '| [Supplier](supplier/README.md) | `backend/supplier` | Supplies |',
    '| [Frontend](frontend/README.md) | `frontend/` | UI |',
  ].join('\n')
  const publications = [
    '| モジュール | 公開方式 | 公開パッケージ |',
    '| --- | --- | --- |',
    '| Supplier | `internal` | `backend/supplier/ports` |',
    '| Frontend | `HTTP` | なし |',
  ].join('\n')

  it('matches responsibility and publication declarations by module name', () => {
    expect(parseLogicalArchitecture(responsibilities, publications)).toEqual({
      compositionPrefixes: ['backend/cmd'],
      modules: [
        { name: 'Frontend', packagePrefixes: ['frontend'], publicPackages: [] },
        {
          name: 'Supplier',
          packagePrefixes: ['backend/supplier'],
          publicPackages: ['backend/supplier/ports'],
        },
      ],
    })
  })

  it('rejects missing, duplicate and unassigned publication declarations', () => {
    expect(() =>
      parseLogicalArchitecture(
        responsibilities,
        publications.replace('\n| Frontend | `HTTP` | なし |', ''),
      ),
    ).toThrow('Frontend: module publication is missing')
    expect(() =>
      parseLogicalArchitecture(responsibilities, publications + '\n| Supplier | `HTTP` | なし |'),
    ).toThrow('duplicate or empty module publication: Supplier')
    expect(() =>
      parseLogicalArchitecture(responsibilities, publications + '\n| Extra | `HTTP` | なし |'),
    ).toThrow('module publications have no responsibility row: Extra')
  })

  const frontendRow =
    '| [Frontend](frontend/README.md) | `HTTP` | なし | `frontend/` | 画面とゲートウェイ |'
  const implementationTable = (rows: string[]) =>
    logicalArchitecture(rows).replace('Go パッケージ', '実装パス').replace(', `frontend/`', '')

  it('HTTP 契約だけを使う非 Go モジュールを実装パスで分類する', () => {
    const model = parseLogicalArchitecture(implementationTable([...ROWS, frontendRow]))

    expect(model.modules).toContainEqual({
      name: 'Frontend',
      packagePrefixes: ['frontend'],
      publicPackages: [],
    })
    expect(model.compositionPrefixes).toEqual(['backend/cmd', 'backend/shared/http/server_http'])
  })

  it.each([
    [
      frontendRow.replace('`frontend/`', 'なし'),
      'Frontend: the responsibility table must declare an implementation path',
    ],
    [
      frontendRow.replace('`frontend/`', '`backend/frontend`'),
      'Frontend: HTTP modules must not declare backend implementation paths',
    ],
    [
      frontendRow.replace('| なし |', '| `backend/supplier/ports` |'),
      'Frontend: HTTP modules must not declare public Go packages',
    ],
    [
      frontendRow.replace('`HTTP`', '`internal`'),
      'Frontend: internal modules must declare only backend implementation paths',
    ],
  ])('不正な HTTP モジュールの宣言を拒否する: %s', (row, diagnostic) => {
    expect(() => parseLogicalArchitecture(implementationTable([...ROWS, row]))).toThrow(diagnostic)
  })

  it('非 Go 実装を組み立て地点へ戻す宣言を拒否する', () => {
    const table = implementationTable([...ROWS, frontendRow]).replace(
      '`backend/cmd`',
      '`backend/cmd`, `frontend`',
    )
    expect(() => parseLogicalArchitecture(table)).toThrow(
      'System: composition points must declare only backend implementation paths',
    )
  })

  it('非 Go 実装パスの重複した割り当てを拒否する', () => {
    expect(() =>
      parseLogicalArchitecture(
        implementationTable([...ROWS, frontendRow, frontendRow.replace('Frontend', 'OtherUI')]),
      ),
    ).toThrow('frontend is assigned more than once')
  })

  it('reads modules, public packages, and composition prefixes from the responsibility table', () => {
    expect(
      parseLogicalArchitecture(logicalArchitecture([PRIVATE_CUSTOMER_ROW, INTERNAL_SUPPLIER_ROW])),
    ).toEqual({
      compositionPrefixes: ['backend/cmd', 'backend/shared/http/server_http'],
      modules: [
        { name: 'Customer', packagePrefixes: ['backend/customer'], publicPackages: [] },
        {
          name: 'Supplier',
          packagePrefixes: ['backend/supplier'],
          publicPackages: ['backend/supplier/api'],
        },
      ],
    })
  })

  it('fails when the responsibility table is missing', () => {
    expect(() => parseLogicalArchitecture('# Logical architecture\n')).toThrow(
      'logical architecture must contain the module responsibility table',
    )
  })

  it('does not read the retired Context table as the responsibility table', () => {
    const retired = [
      '| 仕様上の Context | Subdomain | Go パッケージ | 責務 |',
      '| --- | --- | --- | --- |',
      '| [Supplier](supplier.md) | Core | `backend/supplier` | Supplies |',
      '',
    ].join('\n')

    expect(() => parseLogicalArchitecture(retired)).toThrow(
      'logical architecture must contain the module responsibility table',
    )
  })

  it('fails when a module loses its Go package mapping', () => {
    expect(() =>
      parseLogicalArchitecture(
        logicalArchitecture([
          INTERNAL_SUPPLIER_ROW.replace('| `backend/supplier` |', '| backend/supplier |'),
        ]),
      ),
    ).toThrow('Supplier: the responsibility table must declare a backend package')
  })

  it('fails when two rows claim the same package prefix', () => {
    expect(() =>
      parseLogicalArchitecture(
        logicalArchitecture([
          INTERNAL_SUPPLIER_ROW,
          PRIVATE_CUSTOMER_ROW.replace('`backend/customer`', '`backend/supplier`'),
        ]),
      ),
    ).toThrow('backend/supplier is assigned more than once')
  })

  it.each(['`open`', '`legacy`'])('fails on the publication mode %s', (mode) => {
    expect(() =>
      parseLogicalArchitecture(
        logicalArchitecture([INTERNAL_SUPPLIER_ROW.replace('`internal`', mode)]),
      ),
    ).toThrow('Supplier: publication mode must be internal')
  })

  it('fails when an internal module declares a package below internal/', () => {
    expect(() =>
      parseLogicalArchitecture(
        logicalArchitecture([
          INTERNAL_SUPPLIER_ROW.replace('backend/supplier/api', 'backend/supplier/internal/api'),
        ]),
      ),
    ).toThrow('Supplier: backend/supplier/internal/api is below internal/ and cannot be public')
  })
})

describe('findBoundaryViolations dependency rules', () => {
  it('accepts a module importing a declared public package of another module', () => {
    expect(
      kinds([goFile('backend/customer/internal/usecases/a.go', 'backend/supplier/ports')]),
    ).toEqual([])
  })

  it('rejects a module importing an undeclared package of another module', () => {
    expect(
      analyze([
        goFile('backend/customer/internal/usecases/a.go', 'backend/supplier/internal/usecases'),
      ]).violations,
    ).toEqual([
      expect.objectContaining({
        id: 'private-import:Customer:backend/customer/internal/usecases->backend/supplier/internal/usecases',
        debtId: 'private-import:Customer->Supplier',
      }),
    ])
  })

  it('accepts a declared public package of an internal module', () => {
    expect(
      kinds(
        [
          goFile('backend/supplier/api/a.go'),
          goFile('backend/customer/usecases/a.go', 'backend/supplier/api'),
        ],
        [PRIVATE_CUSTOMER_ROW, INTERNAL_SUPPLIER_ROW],
      ),
    ).toEqual([])
  })

  it('diagnoses an undeclared package left outside internal/ and a missing public package', () => {
    const result = analyze(
      [goFile('backend/supplier/usecases/a.go'), goFile('backend/supplier/internal/store/a.go')],
      [PRIVATE_CUSTOMER_ROW, INTERNAL_SUPPLIER_ROW],
    )

    expect(result.diagnostics).toEqual([
      'Supplier: backend/supplier/api is declared public but has no production Go file',
      'Supplier: backend/supplier/usecases is outside internal/ but is neither the root nor a declared public package',
    ])
  })

  it('rejects a module importing another module root package', () => {
    expect(kinds([goFile('backend/customer/usecases/a.go', 'backend/supplier')])).toEqual([
      'private-import',
    ])
  })

  it('rejects modules and shared libraries importing a composition point', () => {
    expect(
      analyze([
        goFile('backend/customer/usecases/a.go', 'backend/shared/http/server_http'),
        goFile('backend/shared/clock/a.go', 'backend/cmd/internal/bootstrap'),
      ]).violations.map((violation) => violation.id),
    ).toEqual([
      'composition-import:backend/customer/usecases->backend/shared/http/server_http',
      'composition-import:backend/shared/clock->backend/cmd/internal/bootstrap',
    ])
  })

  it('reports each module edge that participates in a cycle of public imports', () => {
    expect(
      analyze([
        goFile('backend/customer/usecases/a.go', 'backend/supplier/domain'),
        goFile('backend/supplier/usecases/a.go', 'backend/customer/ports'),
      ]).violations.map((violation) => violation.id),
    ).toEqual(['module-cycle:Customer->Supplier', 'module-cycle:Supplier->Customer'])
  })

  it('accepts an acyclic public dependency that no retired Context Map edge declared', () => {
    expect(kinds([goFile('backend/supplier/usecases/a.go', 'backend/customer/domain')])).toEqual([])
  })

  it('accepts a composition point importing only the root and public packages of an internal module', () => {
    expect(
      kinds(
        [
          goFile('backend/supplier/a.go'),
          goFile('backend/supplier/api/a.go'),
          goFile('backend/cmd/idmagic/main.go', 'backend/supplier', 'backend/supplier/api'),
        ],
        [PRIVATE_CUSTOMER_ROW, INTERNAL_SUPPLIER_ROW],
      ),
    ).toEqual([])
  })

  it('rejects a composition point importing an undeclared package of an internal module', () => {
    expect(
      analyze(
        [
          goFile('backend/supplier/api/a.go'),
          goFile('backend/cmd/idmagic/main.go', 'backend/supplier/internal/store'),
        ],
        [PRIVATE_CUSTOMER_ROW, INTERNAL_SUPPLIER_ROW],
      ).violations.map((violation) => violation.id),
    ).toEqual(['private-import:System:backend/cmd/idmagic->backend/supplier/internal/store'])
  })

  it('counts a shared library importing a module once, whatever reaches it', () => {
    expect(
      analyze([
        goFile('backend/customer/usecases/a.go', 'backend/shared/bridge'),
        goFile('backend/supplier/usecases/a.go', 'backend/shared/bridge'),
        goFile('backend/shared/bridge/a.go', 'backend/customer/domain', 'backend/customer/ports'),
      ]).violations.map((violation) => violation.id),
    ).toEqual(['shared-dependency:backend/shared/bridge->Customer'])
  })

  it('diagnoses a production package that belongs to no module, composition point, or shared library', () => {
    expect(analyze([goFile('backend/orphan/a.go')], [PRIVATE_CUSTOMER_ROW]).diagnostics).toEqual([
      'backend/orphan: production package belongs to no module, composition point, or shared library',
    ])
  })
})

describe('goImportPaths', () => {
  it('reads single, grouped, aliased, blank, and dot imports in declaration order', () => {
    expect(
      goImportPaths(
        [
          'package domain',
          'import "errors"',
          'import (',
          '\tstore "example.com/a/store"',
          '\t_ "example.com/a/driver"',
          '\t. "example.com/a/dsl"',
          ')',
          '',
        ].join('\n'),
      ),
    ).toEqual(['errors', 'example.com/a/store', 'example.com/a/driver', 'example.com/a/dsl'])
  })

  it('ignores string literals outside import declarations', () => {
    expect(goImportPaths('package domain\nconst Store = "example.com/a/store"\n')).toEqual([])
  })
})

describe('reconcileBoundaryDebt', () => {
  const violation = {
    id: 'private-import:Customer:backend/customer/usecases->backend/supplier/usecases',
    debtId: 'private-import:Customer->Supplier',
    kind: 'private-import' as const,
    sourceModule: 'Customer',
    targetModule: 'Supplier',
    path: 'backend/customer/usecases -> backend/supplier/usecases',
    message: 'Customer reaches a private package in Supplier',
  }

  it('reports an unrecorded violation', () => {
    expect(reconcileBoundaryDebt([violation], [])).toEqual([
      expect.objectContaining({ kind: 'unrecorded-violation', id: violation.debtId }),
    ])
  })

  it('reports stale debt and accepts an exact reasoned entry', () => {
    const matching: BoundaryDebtEntry = {
      id: violation.debtId,
      sourceModule: 'Customer',
      targetModule: 'Supplier',
      violations: [violation.id],
      reason: 'Customer still constructs the legacy supplier workflow directly.',
    }
    expect(reconcileBoundaryDebt([violation], [matching])).toEqual([])
    expect(reconcileBoundaryDebt([], [matching])).toEqual([
      expect.objectContaining({ kind: 'stale-debt', id: violation.debtId }),
    ])
  })

  it('reports a ledger id that no observed violation has', () => {
    const padded: BoundaryDebtEntry = {
      id: violation.debtId,
      sourceModule: 'Customer',
      targetModule: 'Supplier',
      violations: [violation.id, 'private-import:Customer:backend/customer/x->backend/supplier/y'],
      reason: 'Customer still constructs the legacy supplier workflow directly.',
    }
    expect(reconcileBoundaryDebt([violation], [padded])).toEqual([
      expect.objectContaining({ kind: 'stale-debt' }),
    ])
  })
})
