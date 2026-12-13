import { describe, expect, it } from 'bun:test'
import type { DeclaredTable, DescribedTable } from '../../check/src/schema-tables.ts'
import { neighbourDiagram, parseTblsSchema, schemaReference } from './schema-reference.ts'

const declared: DeclaredTable[] = [
  { name: 'tenants', unlogged: false, tenantId: 'absent' },
  { name: 'users', unlogged: true, tenantId: 'column' },
]

/** tbls 1.97.0 の `out -t json` を、generate-schema-reference の正規化の後の形で縮めたもの。 */
const TBLS = {
  name: 'postgres',
  driver: { name: 'postgres', meta: { current_schema: 'public', search_paths: ['public'] } },
  tables: [
    {
      name: 'public.tenants',
      type: 'BASE TABLE',
      columns: [
        { name: 'id', type: 'uuid', nullable: false },
        { name: 'endpoint_style', type: 'text', nullable: false, default: "'path'::text" },
      ],
      indexes: [
        {
          name: 'tenants_pkey',
          def: 'CREATE UNIQUE INDEX tenants_pkey ON public.tenants USING btree (id)',
          table: 'public.tenants',
          columns: ['id'],
        },
      ],
      constraints: [
        {
          name: 'tenants_pkey',
          type: 'PRIMARY KEY',
          def: 'PRIMARY KEY (id)',
          table: 'public.tenants',
          referenced_table: '',
          columns: ['id'],
        },
      ],
      triggers: [
        {
          name: 'tenants_after_insert',
          def: 'CREATE TRIGGER tenants_after_insert AFTER INSERT ON public.tenants FOR EACH ROW EXECUTE FUNCTION f()',
        },
      ],
    },
    {
      name: 'public.users',
      type: 'BASE TABLE',
      columns: [
        { name: 'id', type: 'uuid', nullable: false },
        { name: 'tenant_id', type: 'uuid', nullable: false },
        { name: 'manager_id', type: 'uuid', nullable: true },
        {
          name: 'search_text',
          type: 'text',
          nullable: true,
          extra_def: 'GENERATED ALWAYS AS lower(name) STORED',
        },
      ],
      indexes: [],
      constraints: [],
    },
  ],
  relations: [
    {
      table: 'public.users',
      columns: ['tenant_id'],
      cardinality: 'zero_or_more',
      parent_table: 'public.tenants',
      parent_columns: ['id'],
      parent_cardinality: 'exactly_one',
      def: 'FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE CASCADE',
    },
    {
      table: 'public.users',
      columns: ['manager_id'],
      cardinality: 'zero_or_more',
      parent_table: 'public.users',
      parent_columns: ['id'],
      parent_cardinality: 'zero_or_one',
      def: 'FOREIGN KEY (manager_id) REFERENCES users(id)',
    },
  ],
}

function described(name: string, area: string): DescribedTable {
  return {
    name,
    line: 1,
    area,
    owner: 'Tenancy',
    kind: '`LOGGED`',
    tenantId: 'なし',
    role: `${name} の役割`,
  }
}

describe('parseTblsSchema', () => {
  it('drops the current schema prefix and keeps columns, indexes, constraints and triggers', () => {
    const catalog = parseTblsSchema(TBLS)

    expect(catalog.tables.map((table) => table.name)).toEqual(['tenants', 'users'])
    expect(catalog.tables[0]).toEqual({
      name: 'tenants',
      columns: [
        { name: 'id', type: 'uuid', nullable: false },
        { name: 'endpoint_style', type: 'text', nullable: false, default: "'path'::text" },
      ],
      indexes: [
        {
          name: 'tenants_pkey',
          definition: 'CREATE UNIQUE INDEX tenants_pkey ON public.tenants USING btree (id)',
        },
      ],
      constraints: [{ name: 'tenants_pkey', kind: 'PRIMARY KEY', definition: 'PRIMARY KEY (id)' }],
      triggers: [
        {
          name: 'tenants_after_insert',
          definition:
            'CREATE TRIGGER tenants_after_insert AFTER INSERT ON public.tenants FOR EACH ROW EXECUTE FUNCTION f()',
        },
      ],
    })
    expect(catalog.tables[1]?.columns[3]).toEqual({
      name: 'search_text',
      type: 'text',
      nullable: true,
      generated: 'GENERATED ALWAYS AS lower(name) STORED',
    })
    expect(catalog.tables[1]?.triggers).toEqual([])
  })

  it('reads foreign keys with both cardinalities', () => {
    expect(parseTblsSchema(TBLS).foreignKeys[0]).toEqual({
      table: 'users',
      columns: ['tenant_id'],
      parentTable: 'tenants',
      parentColumns: ['id'],
      parentCardinality: 'exactly_one',
      cardinality: 'zero_or_more',
      definition: 'FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE CASCADE',
    })
  })

  it('names the position of a field whose shape changed', () => {
    const changed = structuredClone(TBLS) as { tables: { columns: Record<string, unknown>[] }[] }
    const column = changed.tables[1]?.columns[2]
    if (column) column.nullable = 'YES'

    expect(() => parseTblsSchema(changed)).toThrow(
      'schema.tables[1].columns[2].nullable is not a boolean',
    )
  })

  it('rejects a cardinality it cannot draw', () => {
    const changed = structuredClone(TBLS)
    const relation = changed.relations[0]
    if (relation) relation.cardinality = 'many'

    expect(() => parseTblsSchema(changed)).toThrow(
      'schema.relations[0].cardinality has unknown cardinality many',
    )
  })
})

describe('schemaReference', () => {
  it('keeps the order the design lists the tables in, with their design cells', () => {
    const tables = schemaReference(
      parseTblsSchema(TBLS),
      [described('users', '利用者'), described('tenants', 'テナント')],
      declared,
    )

    expect(tables.map((table) => [table.name, table.area])).toEqual([
      ['users', '利用者'],
      ['tenants', 'テナント'],
    ])
    expect(tables[0]).toMatchObject({
      owner: 'Tenancy',
      kind: 'UNLOGGED',
      tenantId: 'なし',
      role: 'users の役割',
    })
  })

  it('attaches outgoing and incoming foreign keys, a self reference on both sides', () => {
    const [tenants, users] = schemaReference(
      parseTblsSchema(TBLS),
      [described('tenants', 'テナント'), described('users', 'テナント')],
      declared,
    )

    expect(tenants?.references).toEqual([])
    expect(tenants?.referencedBy.map((key) => key.table)).toEqual(['users'])
    expect(users?.references.map((key) => key.parentTable)).toEqual(['tenants', 'users'])
    expect(users?.referencedBy.map((key) => key.table)).toEqual(['users'])
  })

  it('fails when the design and the schema reference disagree on the tables', () => {
    expect(() =>
      schemaReference(
        parseTblsSchema(TBLS),
        [described('tenants', 'テナント'), described('groups', 'テナント')],
        declared,
      ),
    ).toThrow(
      'users is in the schema reference but not in the database design\ngroups is in the database design but not in the schema reference',
    )
  })
})

describe('neighbourDiagram', () => {
  it('draws the table, its neighbours, and each foreign key once with Mermaid cardinalities', () => {
    const [, users] = schemaReference(
      parseTblsSchema(TBLS),
      [described('tenants', 'テナント'), described('users', 'テナント')],
      declared,
    )

    expect(neighbourDiagram(users as never)).toBe(
      [
        'erDiagram',
        '    users {\n    }',
        '    tenants {\n    }',
        '    tenants ||--o{ users : "tenant_id"',
        '    users |o--o{ users : "manager_id"',
      ].join('\n'),
    )
  })
})
