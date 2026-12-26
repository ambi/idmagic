import { describe, expect, it } from 'bun:test'
import {
  findBoundaryViolations,
  gatewaySharedPackages,
  goImportPaths,
  parseLogicalArchitecture,
  responsibilityCategories,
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
    '| [System](system.md) | 組み立て地点 | なし | `idmagic/cmd`, `idmagic/shared/http/server_http`, `idmagic/frontend/` | Wiring |',
    ...rows,
    '',
  ].join('\n')
}

/** 依存規則の既定の宣言。両方のモジュールが `domain` と `ports` を公開する。 */
const ROWS = [
  '| [Supplier](supplier.md) | `internal` | `idmagic/supplier/domain`, `idmagic/supplier/ports` | `idmagic/supplier` | Supplies a model |',
  '| [Customer](customer.md) | `internal` | `idmagic/customer/domain`, `idmagic/customer/ports` | `idmagic/customer` | Uses the model |',
]

const INTERNAL_SUPPLIER_ROW =
  '| [Supplier](supplier.md) | `internal` | `idmagic/supplier/api` | `idmagic/supplier` | Supplies a model |'

/** 公開パッケージを持たない Customer。公開の宣言の診断を Supplier だけに絞るときに使う。 */
const PRIVATE_CUSTOMER_ROW =
  '| [Customer](customer.md) | `internal` | なし | `idmagic/customer` | Uses the model |'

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
      '| [Tenancy](tenancy/README.md) | `internal` | なし | `idmagic/tenancy` | Tenants |',
      '',
      '### 連携プロトコル',
      '',
      HEADER,
      '| --- | --- | --- | --- | --- |',
      '| [OAuth2](oauth2/README.md) | `internal` | なし | `idmagic/oauth2` | OAuth |',
      '| [Saml](saml/README.md) | `internal` | なし | `idmagic/saml` | SAML |',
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
    '| [System](system/README.md) | `idmagic/cmd` | Wiring |',
    '| [Supplier](supplier/README.md) | `idmagic/supplier` | Supplies |',
    '| [Frontend](frontend/README.md) | `idmagic/frontend/` | UI |',
  ].join('\n')
  const publications = [
    '| モジュール | 公開方式 | 公開パッケージ |',
    '| --- | --- | --- |',
    '| Supplier | `internal` | `idmagic/supplier/ports` |',
    '| Frontend | `HTTP` | なし |',
  ].join('\n')

  it('matches responsibility and publication declarations by module name', () => {
    expect(parseLogicalArchitecture(responsibilities, publications)).toEqual({
      compositionPrefixes: ['idmagic/cmd'],
      modules: [
        { name: 'Frontend', packagePrefixes: ['idmagic/frontend'], publicPackages: [] },
        {
          name: 'Supplier',
          packagePrefixes: ['idmagic/supplier'],
          publicPackages: ['idmagic/supplier/ports'],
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
    '| [Frontend](frontend/README.md) | `HTTP` | なし | `idmagic/frontend/` | 画面とゲートウェイ |'
  const implementationTable = (rows: string[]) =>
    logicalArchitecture(rows)
      .replace('Go パッケージ', '実装パス')
      .replace(', `idmagic/frontend/`', '')

  it('HTTP 契約だけを使う非 Go モジュールを実装パスで分類する', () => {
    const model = parseLogicalArchitecture(implementationTable([...ROWS, frontendRow]))

    expect(model.modules).toContainEqual({
      name: 'Frontend',
      packagePrefixes: ['idmagic/frontend'],
      publicPackages: [],
    })
    expect(model.compositionPrefixes).toEqual(['idmagic/cmd', 'idmagic/shared/http/server_http'])
  })

  it.each([
    [
      frontendRow.replace('`idmagic/frontend/`', 'なし'),
      'Frontend: the responsibility table must declare an implementation path',
    ],
    [
      frontendRow.replace('`idmagic/frontend/`', '`idmagic/web`'),
      'Frontend: HTTP modules must not declare Go implementation paths',
    ],
    [
      frontendRow.replace('| なし |', '| `idmagic/supplier/ports` |'),
      'Frontend: HTTP modules must not declare public Go packages',
    ],
    [
      frontendRow.replace('`HTTP`', '`internal`'),
      'Frontend: internal modules must declare only Go implementation paths',
    ],
  ])('不正な HTTP モジュールの宣言を拒否する: %s', (row, diagnostic) => {
    expect(() => parseLogicalArchitecture(implementationTable([...ROWS, row]))).toThrow(diagnostic)
  })

  it('非 Go 実装を組み立て地点へ戻す宣言を拒否する', () => {
    const table = implementationTable([...ROWS, frontendRow]).replace(
      '`idmagic/cmd`',
      '`idmagic/cmd`, `idmagic/frontend`',
    )
    expect(() => parseLogicalArchitecture(table)).toThrow(
      'System: composition points must declare only Go implementation paths',
    )
  })

  it('非 Go 実装パスの重複した割り当てを拒否する', () => {
    expect(() =>
      parseLogicalArchitecture(
        implementationTable([...ROWS, frontendRow, frontendRow.replace('Frontend', 'OtherUI')]),
      ),
    ).toThrow('idmagic/frontend is assigned more than once')
  })

  it('reads modules, public packages, and composition prefixes from the responsibility table', () => {
    expect(
      parseLogicalArchitecture(logicalArchitecture([PRIVATE_CUSTOMER_ROW, INTERNAL_SUPPLIER_ROW])),
    ).toEqual({
      compositionPrefixes: ['idmagic/cmd', 'idmagic/shared/http/server_http'],
      modules: [
        { name: 'Customer', packagePrefixes: ['idmagic/customer'], publicPackages: [] },
        {
          name: 'Supplier',
          packagePrefixes: ['idmagic/supplier'],
          publicPackages: ['idmagic/supplier/api'],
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
      '| [Supplier](supplier.md) | Core | `idmagic/supplier` | Supplies |',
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
          INTERNAL_SUPPLIER_ROW.replace('| `idmagic/supplier` |', '| idmagic/supplier |'),
        ]),
      ),
    ).toThrow('Supplier: the responsibility table must declare a Go package')
  })

  it('fails when two rows claim the same package prefix', () => {
    expect(() =>
      parseLogicalArchitecture(
        logicalArchitecture([
          INTERNAL_SUPPLIER_ROW,
          PRIVATE_CUSTOMER_ROW.replace('`idmagic/customer`', '`idmagic/supplier`'),
        ]),
      ),
    ).toThrow('idmagic/supplier is assigned more than once')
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
          INTERNAL_SUPPLIER_ROW.replace('idmagic/supplier/api', 'idmagic/supplier/internal/api'),
        ]),
      ),
    ).toThrow('Supplier: idmagic/supplier/internal/api is below internal/ and cannot be public')
  })
})

describe('findBoundaryViolations dependency rules', () => {
  it('accepts a module importing a declared public package of another module', () => {
    expect(
      kinds([goFile('idmagic/customer/internal/usecases/a.go', 'idmagic/supplier/ports')]),
    ).toEqual([])
  })

  it('rejects a module importing an undeclared package of another module', () => {
    expect(
      analyze([
        goFile('idmagic/customer/internal/usecases/a.go', 'idmagic/supplier/internal/usecases'),
      ]).violations,
    ).toEqual([
      expect.objectContaining({
        id: 'private-import:Customer:idmagic/customer/internal/usecases->idmagic/supplier/internal/usecases',
        targetModule: 'Supplier',
      }),
    ])
  })

  it('accepts a declared public package of an internal module', () => {
    expect(
      kinds(
        [
          goFile('idmagic/supplier/api/a.go'),
          goFile('idmagic/customer/usecases/a.go', 'idmagic/supplier/api'),
        ],
        [PRIVATE_CUSTOMER_ROW, INTERNAL_SUPPLIER_ROW],
      ),
    ).toEqual([])
  })

  it('diagnoses an undeclared package left outside internal/ and a missing public package', () => {
    const result = analyze(
      [goFile('idmagic/supplier/usecases/a.go'), goFile('idmagic/supplier/internal/store/a.go')],
      [PRIVATE_CUSTOMER_ROW, INTERNAL_SUPPLIER_ROW],
    )

    expect(result.diagnostics).toEqual([
      'Supplier: idmagic/supplier/api is declared public but has no production Go file',
      'Supplier: idmagic/supplier/usecases is outside internal/ but is neither the root nor a declared public package',
    ])
  })

  it('rejects a module importing another module root package', () => {
    expect(kinds([goFile('idmagic/customer/usecases/a.go', 'idmagic/supplier')])).toEqual([
      'private-import',
    ])
  })

  it('rejects modules and shared libraries importing a composition point', () => {
    expect(
      analyze([
        goFile('idmagic/customer/usecases/a.go', 'idmagic/shared/http/server_http'),
        goFile('idmagic/shared/clock/a.go', 'idmagic/cmd/internal/bootstrap'),
      ]).violations.map((violation) => violation.id),
    ).toEqual([
      'composition-import:idmagic/customer/usecases->idmagic/shared/http/server_http',
      'composition-import:idmagic/shared/clock->idmagic/cmd/internal/bootstrap',
    ])
  })

  it('reports each module edge that participates in a cycle of public imports', () => {
    expect(
      analyze([
        goFile('idmagic/customer/usecases/a.go', 'idmagic/supplier/domain'),
        goFile('idmagic/supplier/usecases/a.go', 'idmagic/customer/ports'),
      ]).violations.map((violation) => violation.id),
    ).toEqual(['module-cycle:Customer->Supplier', 'module-cycle:Supplier->Customer'])
  })

  it('accepts an acyclic public dependency that no retired Context Map edge declared', () => {
    expect(kinds([goFile('idmagic/supplier/usecases/a.go', 'idmagic/customer/domain')])).toEqual([])
  })

  it('accepts a composition point importing only the root and public packages of an internal module', () => {
    expect(
      kinds(
        [
          goFile('idmagic/supplier/a.go'),
          goFile('idmagic/supplier/api/a.go'),
          goFile('idmagic/cmd/idmagic/main.go', 'idmagic/supplier', 'idmagic/supplier/api'),
        ],
        [PRIVATE_CUSTOMER_ROW, INTERNAL_SUPPLIER_ROW],
      ),
    ).toEqual([])
  })

  it('rejects a composition point importing an undeclared package of an internal module', () => {
    expect(
      analyze(
        [
          goFile('idmagic/supplier/api/a.go'),
          goFile('idmagic/cmd/idmagic/main.go', 'idmagic/supplier/internal/store'),
        ],
        [PRIVATE_CUSTOMER_ROW, INTERNAL_SUPPLIER_ROW],
      ).violations.map((violation) => violation.id),
    ).toEqual(['private-import:System:idmagic/cmd/idmagic->idmagic/supplier/internal/store'])
  })

  it('別の製品の internal/ に置いたモジュールを、その実装パスからの相対で公開範囲を判定する', () => {
    const rows = [
      ...ROWS,
      '| [Gateway](gateway.md) | `internal` | なし | `mcpgateway` | Relays |',
      '| [Vault](vault.md) | `internal` | `mcpgateway/internal/vault/api` | `mcpgateway/internal/vault` | Keeps credentials |',
    ]
    const shared = goFile('mcpgateway/internal/shared/mcp/mcp.go')
    const vault = [
      goFile('mcpgateway/internal/vault/api/api.go', 'mcpgateway/internal/shared/mcp'),
      goFile('mcpgateway/internal/vault/internal/store/store.go'),
    ]
    const accepted = analyze(
      [shared, ...vault, goFile('mcpgateway/internal/cli/cli.go', 'mcpgateway/internal/vault/api')],
      rows,
    )
    expect(accepted.violations).toEqual([])
    expect(accepted.diagnostics.filter((line) => line.startsWith('mcpgateway'))).toEqual([])
    expect(
      kinds(
        [
          ...vault,
          goFile('mcpgateway/internal/cli/cli.go', 'mcpgateway/internal/vault/internal/store'),
          goFile('mcpgateway/internal/shared/mcp/mcp.go', 'mcpgateway/internal/vault/api'),
        ],
        rows,
      ),
    ).toEqual(['private-import', 'shared-dependency'])
  })

  it('counts a shared library importing a module once, whatever reaches it', () => {
    expect(
      analyze([
        goFile('idmagic/customer/usecases/a.go', 'idmagic/shared/bridge'),
        goFile('idmagic/supplier/usecases/a.go', 'idmagic/shared/bridge'),
        goFile('idmagic/shared/bridge/a.go', 'idmagic/customer/domain', 'idmagic/customer/ports'),
      ]).violations.map((violation) => violation.id),
    ).toEqual(['shared-dependency:idmagic/shared/bridge->Customer'])
  })

  it('diagnoses a production package that belongs to no module, composition point, or shared library', () => {
    expect(analyze([goFile('idmagic/orphan/a.go')], [PRIVATE_CUSTOMER_ROW]).diagnostics).toEqual([
      'idmagic/orphan: production package belongs to no module, composition point, or shared library',
    ])
  })
})

describe('gatewaySharedPackages', () => {
  it('表に列挙したパッケージだけを返し、表がなければ何も許さない', () => {
    const table = [
      '| MCP Gateway も使う共有ライブラリ | 用途 |',
      '| --- | --- |',
      '| `idmagic/shared/jose` | `idmagic/other` の検証 |',
    ].join('\n')
    expect(gatewaySharedPackages(table)).toEqual(['idmagic/shared/jose'])
    expect(gatewaySharedPackages('# 設計')).toEqual([])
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
