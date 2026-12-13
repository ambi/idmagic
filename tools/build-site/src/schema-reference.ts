/**
 * スキーマリファレンスのデータ。`infra/schema/schema.json`（tbls が稼働中の DB から抽出した JSON）を
 * 内部の形へ変換し、データベース設計のテーブル一覧（区分、所有モジュール、役割）と結合する。
 * tbls の JSON の形を知るのは `parseTblsSchema` だけであり、抽出の道具を替えるときはここだけを直す。
 */

import type { DeclaredTable, DescribedTable } from '../../check/src/schema-tables.ts'

export type SchemaColumn = {
  name: string
  type: string
  nullable: boolean
  default?: string
  /** 生成列の式（`GENERATED ALWAYS AS ...`）。 */
  generated?: string
}

export type SchemaDefinition = { name: string; definition: string }

export type SchemaConstraint = SchemaDefinition & {
  /** `PRIMARY KEY`、`UNIQUE`、`CHECK`、`FOREIGN KEY` など、PostgreSQL の制約の種別。 */
  kind: string
}

export type SchemaForeignKey = {
  table: string
  columns: string[]
  parentTable: string
  parentColumns: string[]
  /** 子の行から見た、親の行の数。 */
  parentCardinality: Cardinality
  /** 親の行から見た、子の行の数。 */
  cardinality: Cardinality
  definition: string
}

export type Cardinality = 'exactly_one' | 'zero_or_one' | 'zero_or_more' | 'one_or_more'

export type SchemaTable = {
  name: string
  columns: SchemaColumn[]
  indexes: SchemaDefinition[]
  constraints: SchemaConstraint[]
  triggers: SchemaDefinition[]
}

export type SchemaCatalog = { tables: SchemaTable[]; foreignKeys: SchemaForeignKey[] }

/** 物理スキーマの事実と、データベース設計が書いた意味を合わせた一つのテーブル。 */
export type SchemaReferenceTable = SchemaTable & {
  area: string
  owner: string
  /** テーブル種別（`LOGGED` または `UNLOGGED`）。 */
  kind: string
  tenantId: string
  /** 役割の Markdown。 */
  role: string
  references: SchemaForeignKey[]
  referencedBy: SchemaForeignKey[]
}

const CARDINALITIES = new Set<string>(['exactly_one', 'zero_or_one', 'zero_or_more', 'one_or_more'])

function record(value: unknown, at: string): Record<string, unknown> {
  if (typeof value !== 'object' || value === null || Array.isArray(value))
    throw new Error(`${at} is not an object`)
  return value as Record<string, unknown>
}

function text(value: unknown, at: string): string {
  if (typeof value !== 'string') throw new Error(`${at} is not a string`)
  return value
}

function optionalText(value: unknown, at: string): string | undefined {
  return value === undefined || value === null ? undefined : text(value, at)
}

function list(value: unknown, at: string): unknown[] {
  if (value === undefined || value === null) return []
  if (!Array.isArray(value)) throw new Error(`${at} is not an array`)
  return value
}

function texts(value: unknown, at: string): string[] {
  return list(value, at).map((item, index) => text(item, `${at}[${index}]`))
}

function cardinality(value: unknown, at: string): Cardinality {
  const name = text(value, at)
  if (!CARDINALITIES.has(name)) throw new Error(`${at} has unknown cardinality ${name}`)
  return name as Cardinality
}

/**
 * tbls の `out -t json` を読む。テーブル名は既定のスキーマ（`driver.meta.current_schema`）の
 * 接頭辞を外す。形が想定と違えば、黙って欠けたページを作らないよう、位置を示して失敗する。
 */
export function parseTblsSchema(json: unknown): SchemaCatalog {
  const root = record(json, 'schema')
  const currentSchema = optionalText(
    record(record(root.driver ?? {}, 'schema.driver').meta ?? {}, 'schema.driver.meta')
      .current_schema,
    'schema.driver.meta.current_schema',
  )
  const prefix = currentSchema ? `${currentSchema}.` : undefined
  const tableName = (value: unknown, at: string) => {
    const name = text(value, at)
    return prefix && name.startsWith(prefix) ? name.slice(prefix.length) : name
  }
  const definitions = (value: unknown, at: string): SchemaDefinition[] =>
    list(value, at).map((item, index) => {
      const entry = record(item, `${at}[${index}]`)
      return {
        name: text(entry.name, `${at}[${index}].name`),
        definition: text(entry.def, `${at}[${index}].def`),
      }
    })
  const tables = list(root.tables, 'schema.tables').map((item, index): SchemaTable => {
    const at = `schema.tables[${index}]`
    const table = record(item, at)
    return {
      name: tableName(table.name, `${at}.name`),
      columns: list(table.columns, `${at}.columns`).map((column, position) => {
        const where = `${at}.columns[${position}]`
        const entry = record(column, where)
        if (typeof entry.nullable !== 'boolean')
          throw new Error(`${where}.nullable is not a boolean`)
        const defaultValue = optionalText(entry.default, `${where}.default`)
        const generated = optionalText(entry.extra_def, `${where}.extra_def`)
        return {
          name: text(entry.name, `${where}.name`),
          type: text(entry.type, `${where}.type`),
          nullable: entry.nullable,
          ...(defaultValue === undefined ? {} : { default: defaultValue }),
          ...(generated === undefined ? {} : { generated }),
        }
      }),
      indexes: definitions(table.indexes, `${at}.indexes`),
      constraints: list(table.constraints, `${at}.constraints`).map((constraint, position) => {
        const where = `${at}.constraints[${position}]`
        const entry = record(constraint, where)
        return {
          name: text(entry.name, `${where}.name`),
          kind: text(entry.type, `${where}.type`),
          definition: text(entry.def, `${where}.def`),
        }
      }),
      triggers: definitions(table.triggers, `${at}.triggers`),
    }
  })
  const foreignKeys = list(root.relations, 'schema.relations').map(
    (item, index): SchemaForeignKey => {
      const at = `schema.relations[${index}]`
      const relation = record(item, at)
      return {
        table: tableName(relation.table, `${at}.table`),
        columns: texts(relation.columns, `${at}.columns`),
        parentTable: tableName(relation.parent_table, `${at}.parent_table`),
        parentColumns: texts(relation.parent_columns, `${at}.parent_columns`),
        parentCardinality: cardinality(relation.parent_cardinality, `${at}.parent_cardinality`),
        cardinality: cardinality(relation.cardinality, `${at}.cardinality`),
        definition: text(relation.def, `${at}.def`),
      }
    },
  )
  return { tables, foreignKeys }
}

/**
 * 物理スキーマとテーブル一覧を結合し、データベース設計の一覧の行の順に返す。
 * どの単位で分けて見せるかは描画が決める。`check-schema-tables` を経ずにサイトを作る場合もあるので、
 * どちらかにしかないテーブルがあれば、欠けたリファレンスを作らずに失敗する。
 */
export function schemaReference(
  catalog: SchemaCatalog,
  described: readonly DescribedTable[],
  declared: readonly DeclaredTable[],
): SchemaReferenceTable[] {
  const tables = new Map(catalog.tables.map((table) => [table.name, table]))
  const declarations = new Map(declared.map((table) => [table.name, table]))
  const describedNames = new Set(described.map((row) => row.name))
  const missing = [
    ...catalog.tables
      .filter((table) => !describedNames.has(table.name))
      .map((table) => `${table.name} is in the schema reference but not in the database design`),
    ...described
      .filter((row) => !tables.has(row.name))
      .map((row) => `${row.name} is in the database design but not in the schema reference`),
  ]
  if (missing.length) throw new Error(missing.join('\n'))

  return described.map((row) => {
    const table = tables.get(row.name) as SchemaTable
    const declaration = declarations.get(row.name)
    if (!declaration) throw new Error(`${row.name} is missing from postgres.sql`)
    return {
      ...table,
      area: row.area,
      owner: row.owner,
      kind: declaration.unlogged ? 'UNLOGGED' : 'LOGGED',
      tenantId: row.tenantId,
      role: row.role,
      references: catalog.foreignKeys.filter((key) => key.table === table.name),
      referencedBy: catalog.foreignKeys.filter((key) => key.parentTable === table.name),
    }
  })
}

const PARENT_MARKERS: Record<Cardinality, string> = {
  exactly_one: '||',
  zero_or_one: '|o',
  zero_or_more: '}o',
  one_or_more: '}|',
}

const CHILD_MARKERS: Record<Cardinality, string> = {
  exactly_one: '||',
  zero_or_one: 'o|',
  zero_or_more: 'o{',
  one_or_more: '|{',
}

/**
 * テーブルと、外部キーで直接つながるテーブルだけを描く Mermaid の ER 図。
 * カラムの型は空白を含み Mermaid の属性に書けないので、データベース設計の図と同じく
 * エンティティだけを描き、線には子の側のカラムを添える。
 */
export function neighbourDiagram(table: SchemaReferenceTable): string {
  const keys = [
    ...table.references,
    ...table.referencedBy.filter((key) => key.table !== key.parentTable),
  ]
  const entities = [table.name]
  for (const key of keys) {
    for (const name of [key.parentTable, key.table])
      if (!entities.includes(name)) entities.push(name)
  }
  return [
    'erDiagram',
    ...entities.map((name) => `    ${name} {\n    }`),
    ...keys.map(
      (key) =>
        `    ${key.parentTable} ${PARENT_MARKERS[key.parentCardinality]}--${CHILD_MARKERS[key.cardinality]} ${key.table} : "${key.columns.join(', ')}"`,
    ),
  ].join('\n')
}
