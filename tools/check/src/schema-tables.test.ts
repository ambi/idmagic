import { describe, expect, it } from 'bun:test'
import {
  compareTables,
  declaredTables,
  describedTables,
  diagramEntities,
  misplacedTables,
  SHARED_INFRASTRUCTURE_OWNER,
  sqlComments,
  tableOwners,
  undrawnTables,
} from './schema-tables.ts'

const SQL = [
  'CREATE TABLE tenants (',
  '    id UUID PRIMARY KEY,',
  '    realm TEXT NOT NULL',
  ');',
  '',
  'CREATE TABLE tenant_quotas (',
  '    tenant_id UUID PRIMARY KEY,',
  '    users INTEGER NOT NULL',
  ');',
  '',
  'CREATE TABLE users (',
  '    id UUID PRIMARY KEY,',
  '    tenant_id UUID NOT NULL REFERENCES tenants(id)',
  ');',
  '',
  'CREATE TABLE scim_user_refs (',
  '    tenant_id UUID NOT NULL,',
  '    scim_id TEXT NOT NULL,',
  '    -- tenant_id を含む主キーにする理由は設計文書にある。',
  '    PRIMARY KEY (tenant_id, scim_id)',
  ');',
  '',
  'CREATE TABLE group_members (',
  '    group_id UUID NOT NULL,',
  '    user_id UUID NOT NULL,',
  '    PRIMARY KEY (group_id, user_id)',
  ');',
  '',
  'CREATE UNLOGGED TABLE login_counters (',
  '    tenant_id UUID NOT NULL,',
  '    key_hash TEXT NOT NULL,',
  '    PRIMARY KEY (tenant_id, key_hash)',
  ') WITH (fillfactor = 80);',
].join('\n')

const DOC = [
  '# データベース設計',
  '',
  '| テーブル | 役割 | 所有モジュール | テーブル種別 | `tenant_id` カラム |',
  '| --- | --- | --- | --- | --- |',
  '| `tenants` | テナントそのもの | Tenancy | `LOGGED` | なし |',
  '| `tenant_quotas` | 上限 | Tenancy | `LOGGED` | 単独主キー |',
  '| `users` | 利用者 | IdManagement | `LOGGED` | 非キーカラム |',
  '',
  '本文の表は対象にしない。',
  '',
  '| 区分 | 説明 |',
  '| --- | --- |',
  '| `not_a_table` | 見出しが「テーブル」ではない |',
  '',
  '| テーブル | 役割 | 所有モジュール | テーブル種別 | `tenant_id` カラム |',
  '| --- | --- | --- | --- | --- |',
  '| `scim_user_refs` | 外部 ID の対応 | Sourcing | `LOGGED` | 複合主キーの一部 |',
  '| `group_members` | 所属 | IdManagement | `LOGGED` | なし |',
  '| `login_counters` | 回数 | Authentication | `UNLOGGED` | 複合主キーの一部 |',
].join('\n')

describe('declaredTables', () => {
  it('reads persistence and tenant_id placement from each CREATE TABLE', () => {
    expect(declaredTables(SQL)).toEqual([
      { name: 'tenants', unlogged: false, tenantId: 'absent' },
      { name: 'tenant_quotas', unlogged: false, tenantId: 'primary-key' },
      { name: 'users', unlogged: false, tenantId: 'column' },
      { name: 'scim_user_refs', unlogged: false, tenantId: 'primary-key-part' },
      { name: 'group_members', unlogged: false, tenantId: 'absent' },
      { name: 'login_counters', unlogged: true, tenantId: 'primary-key-part' },
    ])
  })

  it('does not read a tenant_id mentioned in an SQL comment as a column', () => {
    const tables = declaredTables(
      ['CREATE TABLE notes (', '    -- tenant_id は持たない', '    id UUID PRIMARY KEY', ');'].join(
        '\n',
      ),
    )
    expect(tables[0]?.tenantId).toBe('absent')
  })
})

describe('describedTables', () => {
  it('requires ordinary persistent tables when the design omits the persistence column', () => {
    const design = [
      '| テーブル | 所有モジュール | `tenant_id` カラム | 役割 |',
      '| --- | --- | --- | --- |',
      '| `login_counters` | Authentication | 複合主キーの一部 | 回数 |',
    ].join('\n')
    const schema = declaredTables(SQL).filter((table) => table.name === 'login_counters')

    expect(compareTables(schema, describedTables(design))).toEqual([
      { message: 'line 3: login_counters is an UNLOGGED table but is described as `LOGGED`' },
    ])
    expect(
      compareTables(
        schema.map((table) => ({ ...table, unlogged: false })),
        describedTables(design),
      ),
    ).toEqual([])
  })

  it('collects rows only from tables whose first header is テーブル', () => {
    expect(describedTables(DOC).map((table) => table.name)).toEqual([
      'tenants',
      'tenant_quotas',
      'users',
      'scim_user_refs',
      'group_members',
      'login_counters',
    ])
  })

  it('records the source line, the owner, the role, and the classification cells', () => {
    expect(describedTables(DOC)[0]).toEqual({
      name: 'tenants',
      line: 5,
      area: '',
      owner: 'Tenancy',
      kind: '`LOGGED`',
      tenantId: 'なし',
      role: 'テナントそのもの',
    })
  })

  it('records the nearest third-level heading above the table as its area', () => {
    const sectioned = DOC.replace('本文の表は対象にしない。', '### 外部 ID と回数\n\n#### 補足')

    expect(describedTables(sectioned).map((table) => table.area)).toEqual([
      '',
      '',
      '',
      '外部 ID と回数',
      '外部 ID と回数',
      '外部 ID と回数',
    ])
  })

  it('does not read the retired 所有 Context header as the owner column', () => {
    const retired = DOC.replace('| 役割 | 所有モジュール |', '| 役割 | 所有 Context |')

    expect(describedTables(retired).map((table) => table.owner)).toEqual([
      '',
      '',
      '',
      'Sourcing',
      'IdManagement',
      'Authentication',
    ])
  })
})

describe('tableOwners', () => {
  it('maps each described table to its owner', () => {
    expect(
      tableOwners(
        describedTables(DOC),
        new Set(['Tenancy', 'IdManagement', 'Sourcing', 'Authentication']),
      ),
    ).toEqual({
      owners: new Map([
        ['tenants', 'Tenancy'],
        ['tenant_quotas', 'Tenancy'],
        ['users', 'IdManagement'],
        ['scim_user_refs', 'Sourcing'],
        ['group_members', 'IdManagement'],
        ['login_counters', 'Authentication'],
      ]),
      diagnostics: [],
    })
  })

  it('diagnoses a missing, unknown, or repeated owner', () => {
    const described = describedTables(
      DOC.replace('| Tenancy | `LOGGED` | 単独主キー |', '|  | `LOGGED` | 単独主キー |')
        .replace('| Sourcing |', '| Unknown |')
        .replace('`group_members`', '`users`'),
    )

    expect(
      tableOwners(described, new Set(['Tenancy', 'IdManagement', 'Authentication'])).diagnostics,
    ).toEqual([
      'line 6: tenant_quotas has no owning module',
      'line 17: scim_user_refs is owned by Unknown, which is neither a module nor 共通基盤',
      'line 18: users has more than one owning module row',
    ])
  })
})

describe('misplacedTables', () => {
  const categories = new Map([
    ['Tenancy', '基盤'],
    ['IdManagement', 'アイデンティティ'],
  ])
  const row = (name: string, owner: string, area: string) => ({
    name,
    line: 9,
    area,
    owner,
    kind: '`LOGGED`',
    tenantId: 'なし',
    role: '',
  })

  it('accepts rows under the category of their owning module, shared infrastructure under 基盤', () => {
    expect(
      misplacedTables(
        [
          row('tenants', 'Tenancy', '基盤'),
          row('users', 'IdManagement', 'アイデンティティ'),
          row('http_idempotency_records', SHARED_INFRASTRUCTURE_OWNER, '基盤'),
        ],
        categories,
      ),
    ).toEqual([])
  })

  it('reports a row under another category', () => {
    expect(misplacedTables([row('users', 'IdManagement', '基盤')], categories)).toEqual([
      {
        message:
          'line 9: users is owned by IdManagement in the アイデンティティ category but is placed under 基盤',
      },
    ])
  })

  it('leaves an unknown owner to the owner check', () => {
    expect(misplacedTables([row('users', 'Unknown', '基盤')], categories)).toEqual([])
  })
})

describe('compareTables', () => {
  const declared = declaredTables(SQL)

  it('accepts a description that matches the schema', () => {
    expect(compareTables(declared, describedTables(DOC))).toEqual([])
  })

  it('reports a table the schema declares but no row describes', () => {
    const described = describedTables(DOC).filter((table) => table.name !== 'users')
    expect(compareTables(declared, described).map((finding) => finding.message)).toEqual([
      'users is declared in the schema but not described',
    ])
  })

  it('reports a row for a table the schema does not declare', () => {
    const described = describedTables(DOC.replace('`group_members`', '`group_memberships`'))
    expect(compareTables(declared, described).map((finding) => finding.message)).toEqual([
      'group_members is declared in the schema but not described',
      'line 18: group_memberships is described but not declared in the schema',
    ])
  })

  it('reports a table described twice', () => {
    const described = describedTables(
      `${DOC}\n| \`users\` | 重複 | IdManagement | \`LOGGED\` | 非キーカラム |`,
    )
    expect(compareTables(declared, described).map((finding) => finding.message)).toEqual([
      'line 20: users is described more than once',
    ])
  })

  it('reports a logged table described as UNLOGGED and the reverse', () => {
    const described = describedTables(
      DOC.replace(
        '| Tenancy | `LOGGED` | 単独主キー |',
        '| Tenancy | `UNLOGGED` | 単独主キー |',
      ).replace('| `UNLOGGED` | 複合主キーの一部 |', '| `LOGGED` | 複合主キーの一部 |'),
    )
    expect(compareTables(declared, described).map((finding) => finding.message)).toEqual([
      'line 6: tenant_quotas is a logged table but is described as `UNLOGGED`',
      'line 19: login_counters is an UNLOGGED table but is described as `LOGGED`',
    ])
  })

  it('reports a tenant_id classification that disagrees with the schema', () => {
    const described = describedTables(
      DOC.replace('| `LOGGED` | 非キーカラム |', '| `LOGGED` | なし |').replace(
        '| Sourcing | `LOGGED` | 複合主キーの一部 |',
        '| Sourcing | `LOGGED` | 非キーカラム |',
      ),
    )
    expect(compareTables(declared, described).map((finding) => finding.message)).toEqual([
      'line 7: users has tenant_id as 非キーカラム but is described as なし',
      'line 17: scim_user_refs has tenant_id as 複合主キーの一部 but is described as 非キーカラム',
    ])
  })

  it('reports an empty schema as a finding rather than a silent pass', () => {
    expect(compareTables([], []).map((finding) => finding.message)).toEqual([
      'the schema declares no table',
    ])
  })
})

describe('undrawnTables', () => {
  const declared = declaredTables(SQL)
  const diagram = (entities: string[]) =>
    [
      '```mermaid',
      'erDiagram',
      ...entities.flatMap((name) => [`    ${name} {`, '    }']),
      '```',
    ].join('\n')

  it('accepts ER diagrams that draw every declared table', () => {
    const names = declared.map((table) => table.name)
    const markdown = `${diagram(names.slice(0, 1))}\n\n${diagram(names.slice(1))}`
    expect(undrawnTables(declared, diagramEntities(markdown))).toEqual([])
  })

  it('reports a declared table no ER diagram draws', () => {
    const names = declared.map((table) => table.name).filter((name) => name !== 'users')
    expect(
      undrawnTables(declared, diagramEntities(diagram(names))).map((finding) => finding.message),
    ).toEqual(['users is declared in the schema but no ER diagram draws it'])
  })

  it('does not read an entity-like line outside an ER diagram', () => {
    const names = declared.map((table) => table.name)
    const markdown = ['```text', ...names.map((name) => `    ${name} {`), '```'].join('\n')
    expect(diagramEntities(markdown)).toEqual(new Set())
  })
})

describe('sqlComments', () => {
  const lines = (sql: string) => sqlComments(sql).map((finding) => finding.message)

  it('reports line and block comments by the line they start on', () => {
    expect(
      lines(
        [
          '-- テーブルの説明',
          'CREATE TABLE t (',
          '    id UUID PRIMARY KEY, -- 末尾の注記',
          '    /* 複数行の',
          '       注記 */ v TEXT',
          ');',
        ].join('\n'),
      ),
    ).toEqual(['line 1: SQL comment', 'line 3: SQL comment', 'line 4: SQL comment'])
  })

  it('accepts a schema without comments', () => {
    expect(lines(SQL.replace(/ *--.*\n/, ''))).toEqual([])
  })

  it('ignores comment markers inside strings, quoted identifiers and dollar quotes', () => {
    expect(
      lines(
        [
          "CREATE TABLE t (v TEXT NOT NULL DEFAULT '--', w TEXT DEFAULT 'it''s -- /*');",
          'CREATE TABLE "a--b" (id UUID);',
          'CREATE FUNCTION f() RETURNS TRIGGER AS $$',
          'BEGIN',
          '    -- 関数のソースの一部',
          '    RETURN NEW;',
          'END;',
          '$$ LANGUAGE plpgsql;',
          'CREATE FUNCTION g() RETURNS TEXT AS $body$ SELECT $$--$$ $body$ LANGUAGE sql;',
        ].join('\n'),
      ),
    ).toEqual([])
  })

  it('does not take a positional parameter for a dollar quote', () => {
    expect(lines('SELECT $1 -- 注記\n')).toEqual(['line 1: SQL comment'])
  })
})
