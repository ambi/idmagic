import { mkdir, mkdtemp, rm, writeFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import { afterAll, describe, expect, it } from 'bun:test'
import { createWorkspaceSnapshot } from '../../workspace/src/workspace.ts'
import { BOUNDARY_FIXTURE } from './boundary-fixture.ts'
import { checkBoundaries } from './check-boundaries.ts'
import { generatedModuleDependencies } from './module-dependencies.ts'
import { checkSpecificationRules } from './check-specification-rules.ts'

const cleanup: string[] = []
afterAll(async () => {
  for (const path of cleanup) await rm(path, { recursive: true, force: true })
})

async function boundaryWorkspace(files: Record<string, string>): Promise<string> {
  const root = await mkdtemp(join(tmpdir(), 'check-boundaries-acceptance-'))
  cleanup.push(root)
  for (const [path, source] of Object.entries({ ...BOUNDARY_FIXTURE, ...files })) {
    await mkdir(dirname(join(root, path)), { recursive: true })
    await writeFile(join(root, path), source)
  }
  return root
}

async function outcomeFor(files: Record<string, string>) {
  return checkBoundaries(createWorkspaceSnapshot(await boundaryWorkspace(files)))
}

async function failureFor(files: Record<string, string>): Promise<string> {
  const outcome = await outcomeFor(files)
  expect(outcome.ok).toBe(false)
  return outcome.lines.join('\n')
}

describe('checkBoundaries module rules', () => {
  it('モジュールの中のスキーマのテーブルは、そのモジュールだけが書き込める', async () => {
    const own = {
      'idmagic/customer/schema.sql': 'CREATE TABLE carts (id uuid PRIMARY KEY);\n',
      'idmagic/customer/carts/db_postgres/carts.sql':
        '-- name: AddCart :exec\nINSERT INTO carts (id) VALUES ($1);\n',
      'sqlc.yaml': `${BOUNDARY_FIXTURE['sqlc.yaml']}  - engine: "postgresql"\n    schema: "idmagic/customer/schema.sql"\n    queries: "idmagic/customer/carts/db_postgres"\n`,
    }
    expect((await outcomeFor(own)).ok).toBe(true)
    const failure = await failureFor({
      ...own,
      'idmagic/shared/counter/db_postgres/counters.sql':
        '-- name: DropCart :exec\nDELETE FROM carts WHERE id = $1;\n',
    })
    expect(failure).toContain('shared deletes carts owned by Customer')
  })

  it('サイトの生成図は本番 import と関係の表を合わせ、テストの import を除く', async () => {
    const root = await boundaryWorkspace({
      'docs/modules/README.md':
        BOUNDARY_FIXTURE['docs/modules/README.md']! +
        '\n| 利用元 | 利用先 | 関係の種類 | 関係 |\n| --- | --- | --- | --- |\n| Customer | Supplier | 変換 | モデルを変換 |\n',
      'idmagic/customer/service.go':
        'package customer\nimport _ "example.com/product/idmagic/supplier/domain"\n',
      'idmagic/supplier/service_test.go':
        'package supplier\nimport _ "example.com/product/idmagic/customer/domain"\n',
    })
    const diagram = await generatedModuleDependencies(createWorkspaceSnapshot(root))
    expect(diagram).toContain('m_Customer ==>|"変換：モデルを変換"| m_Supplier')
    // テストだけの import は辺にしない。
    expect(diagram).not.toContain('m_Supplier ==>')
    expect(diagram).not.toContain('m_Supplier -->')
    expect(diagram).not.toContain('System')
    expect(diagram).not.toContain('shared')
  })

  const implementationTable = `${BOUNDARY_FIXTURE['docs/modules/README.md']!.replace(
    'Go パッケージ',
    '実装パス',
  )}| [Frontend](frontend/README.md) | \`HTTP\` | なし | \`idmagic/frontend\` | 画面と中継 |\n`

  it('非 Go の Frontend 宣言と既存の Go モジュールを同時に受け入れる', async () => {
    expect(
      await outcomeFor({
        'docs/modules/README.md': implementationTable,
        'idmagic/frontend/src/main.ts': 'export const title = "IdMagic"\n',
      }),
    ).toEqual({ ok: true, lines: ['ok  module boundaries'] })
  })

  it('Frontend 宣言の追加後も未宣言の Go パッケージを拒否する', async () => {
    expect(
      await failureFor({
        'docs/modules/README.md': implementationTable,
        'idmagic/orphan/model.go': 'package orphan\n',
      }),
    ).toContain('belongs to no module')
  })

  it('Frontend と別のモジュールによる重複した実装の分類を拒否する', async () => {
    await expect(
      outcomeFor({
        'docs/modules/README.md': `${implementationTable}| [OtherUI](other/README.md) | \`HTTP\` | なし | \`idmagic/frontend\` | 重複 |\n`,
      }),
    ).rejects.toThrow('frontend is assigned more than once')
  })

  it('accepts a workspace whose imports and table writes follow the declarations', async () => {
    expect(
      await outcomeFor({
        'idmagic/customer/internal/usecases/service.go':
          'package usecases\nimport "example.com/product/idmagic/supplier/ports"\n',
      }),
    ).toEqual({ ok: true, lines: ['ok  module boundaries'] })
  })

  it('rejects a cross-module import of a private package', async () => {
    expect(
      await failureFor({
        'idmagic/customer/internal/usecases/service.go':
          'package usecases\nimport "example.com/product/idmagic/supplier/usecases"\n',
      }),
    ).toContain('Customer imports private package idmagic/supplier/usecases from Supplier')
  })

  it('domain から同じモジュールのアダプターへの import を拒否する', async () => {
    expect(
      await failureFor({
        'idmagic/customer/domain/model.go':
          'package domain\nimport (\n\tstore "example.com/product/idmagic/customer/db_postgres"\n)\nvar _ = store.Open\n',
      }),
    ).toContain(
      'idmagic/customer/domain/model.go: forbidden outward dependency example.com/product/idmagic/customer/db_postgres',
    )
  })

  it('import 宣言の外にある文字列のパスを層の依存に数えない', async () => {
    expect(
      await outcomeFor({
        'idmagic/customer/domain/model.go':
          'package domain\nconst Store = "example.com/product/idmagic/customer/db_postgres"\n',
      }),
    ).toEqual({ ok: true, lines: ['ok  module boundaries'] })
  })

  it('rejects a module query that updates a table another module owns', async () => {
    expect(
      await failureFor({
        'idmagic/customer/db_postgres/supplies.sql':
          '-- name: Reserve :exec\nUPDATE supplies SET stock = stock - 1 WHERE id = $1;\n',
      }),
    ).toContain('Customer updates supplies owned by Supplier')
  })

  it('rejects a shared library writing a module table', async () => {
    expect(
      await failureFor({
        'idmagic/shared/counter/db_postgres/orders.sql':
          '-- name: Purge :exec\nDELETE FROM orders;\n',
      }),
    ).toContain('shared deletes orders owned by Customer')
  })

  it('checks a query input added under another directory once sqlc declares it', async () => {
    const lines = await failureFor({
      'sqlc.yaml': `${BOUNDARY_FIXTURE['sqlc.yaml']}  - engine: "postgresql"\n    schema: "infra/schema/postgres.sql"\n    queries: "idmagic/supplier/reports/db_postgres"\n`,
      'idmagic/supplier/reports/db_postgres/report.sql':
        '-- name: Touch :exec\nUPDATE orders SET supply_id = NULL;\n',
    })

    expect(lines).toContain('Supplier updates orders owned by Customer')
  })

  it('diagnoses an undescribed write target owner and an unclassified query input', async () => {
    const lines = await failureFor({
      'docs/design/data/database.md': BOUNDARY_FIXTURE['docs/design/data/database.md']!.replace(
        '| `counters` | Counters | 共通基盤 | `LOGGED` | なし |\n',
        '',
      ),
      'sqlc.yaml': `${BOUNDARY_FIXTURE['sqlc.yaml']}  - engine: "postgresql"\n    schema: "infra/schema/postgres.sql"\n    queries: "idmagic/orphan/db_postgres"\n`,
      'idmagic/orphan/db_postgres/q.sql': '-- name: Q :exec\nDELETE FROM supplies;\n',
    })

    expect(lines).toContain('Hit writes counters, which has no owning module')
    expect(lines).toContain(
      'idmagic/orphan/db_postgres: query input belongs to no module, composition point, or shared library',
    )
  })

  it('diagnoses SQL whose write targets cannot be extracted', async () => {
    expect(
      await failureFor({
        'idmagic/customer/db_postgres/merge.sql':
          '-- name: Sync :exec\nMERGE INTO orders o USING supplies s ON o.supply_id = s.id WHEN MATCHED THEN DELETE;\n',
      }),
    ).toContain('Sync: the SQL parser does not expose this statement')
  })

  it('退役した負債台帳に載せても、非公開パッケージの import を拒否する', async () => {
    const lines = await failureFor({
      'idmagic/customer/internal/usecases/service.go':
        'package usecases\nimport "example.com/product/idmagic/supplier/usecases"\n',
      'tools/check/boundary-debt.json': JSON.stringify({
        violations: [
          {
            id: 'private-import:Customer->Supplier',
            sourceModule: 'Customer',
            targetModule: 'Supplier',
            violations: [
              'private-import:Customer:idmagic/customer/internal/usecases->idmagic/supplier/usecases',
            ],
            reason: 'Customer still constructs the supplier workflow directly.',
          },
        ],
      }),
    })

    expect(lines).toContain(
      'fail  Customer imports private package idmagic/supplier/usecases from Supplier',
    )
  })
})

describe('Frontend へ移した仕様の検査', () => {
  it.each([
    ['利用者が画面を開いたとき、System は、画面を表示する。', true],
    ['利用者が画面を開いたとき、画面を表示する。', false],
  ])('既存の System の要件文にも EARS の検査を保つ: %s', async (statement, ok) => {
    const root = await boundaryWorkspace({
      'docs/modules/frontend/README.md': '# Frontend\n',
      'docs/modules/frontend/features/localization.md': [
        '# 表示言語',
        '## 概要',
        '画面を表示する。',
        '## 操作',
        '### 画面の表示',
        '#### REQ-SYSTEM-003 表示言語で画面を表示する',
        `- ${statement}`,
        '',
      ].join('\n'),
    })
    const outcome = await checkSpecificationRules(createWorkspaceSnapshot(root))
    expect(outcome.ok).toBe(ok)
    if (!ok) expect(outcome.lines.join('\n')).toContain('statement names no responder')
  })
})
