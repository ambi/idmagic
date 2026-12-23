/**
 * データベース設計のテーブル一覧が、物理スキーマの宣言と一致することを確かめる。
 *
 * テーブル名の集合、永続テーブルであること、`tenant_id` の区分を SQL と照合し、
 * すべてのテーブルがいずれかの ER 図に描かれていることを確かめる。
 * 役割は判断を書いた列であり、SQL からは決まらない。
 * 所有モジュールは宣言として読み、境界検査がクエリの書き込み先と照合する。
 */

import { tableRowCells } from './markdown-table.ts'

export type TenantIdPlacement = 'primary-key' | 'primary-key-part' | 'column' | 'absent'

/** `CREATE TABLE` 一つから読み取った事実。 */
export interface DeclaredTable {
  name: string
  unlogged: boolean
  tenantId: TenantIdPlacement
}

/** テーブル一覧の 1 行。セルの値は照合前の文字列のまま保持する。 */
export interface DescribedTable {
  name: string
  line: number
  /** 表の直前の `###` 見出し。データベース設計はこの見出しをモジュールの区分に揃える。 */
  area: string
  owner: string
  kind: string
  tenantId: string
  /** 役割の列の Markdown。 */
  role: string
}

export interface Finding {
  message: string
}

const LOGGED_KIND = '`LOGGED`'
const UNLOGGED_KIND = '`UNLOGGED`'
const KIND_HEADER = 'テーブル種別'
const OWNER_HEADER = '所有モジュール'
/** モジュールに属さず、共有ライブラリだけが書き込むテーブルの所有者。 */
export const SHARED_INFRASTRUCTURE_OWNER = '共通基盤'
const TENANT_ID_HEADER = '`tenant_id` カラム'
const ROLE_HEADER = '役割'

const TENANT_ID_LABELS: Record<TenantIdPlacement, string> = {
  'primary-key': '単独主キー',
  'primary-key-part': '複合主キーの一部',
  column: '非キーカラム',
  absent: 'なし',
}

const CREATE_TABLE = /^CREATE\s+(UNLOGGED\s+)?TABLE\s+(?:IF\s+NOT\s+EXISTS\s+)?([a-z0-9_]+)/

/** スキーマの `CREATE TABLE` を宣言順に読む。行コメントは読み飛ばす。 */
export function declaredTables(sql: string): DeclaredTable[] {
  const tables: DeclaredTable[] = []
  let current: { name: string; unlogged: boolean; body: string[] } | undefined
  for (const raw of sql.split('\n')) {
    const line = raw.replace(/--.*$/, '')
    const start = line.match(CREATE_TABLE)
    if (start?.[2]) {
      current = { name: start[2], unlogged: Boolean(start[1]), body: [] }
      continue
    }
    if (!current) continue
    if (/^\)/.test(line)) {
      tables.push({
        name: current.name,
        unlogged: current.unlogged,
        tenantId: tenantIdPlacement(current.body),
      })
      current = undefined
      continue
    }
    current.body.push(line)
  }
  return tables
}

function tenantIdPlacement(body: readonly string[]): TenantIdPlacement {
  const column = body.find((line) => /^\s+tenant_id\s/.test(line))
  if (!column) return 'absent'
  if (/\bPRIMARY\s+KEY\b/.test(column)) return 'primary-key'
  const key = body.join(' ').match(/\bPRIMARY\s+KEY\s*\(([^)]*)\)/)
  if (!key?.[1]) return 'column'
  const columns = key[1].split(',').map((name) => name.trim())
  if (!columns.includes('tenant_id')) return 'column'
  return columns.length === 1 ? 'primary-key' : 'primary-key-part'
}

/** 先頭の見出しが「テーブル」である Markdown 表から行を集める。 */
export function describedTables(markdown: string): DescribedTable[] {
  const rows: DescribedTable[] = []
  let columns: { owner: number; kind: number; tenantId: number; role: number } | undefined
  let inTable = false
  let area = ''
  markdown.split('\n').forEach((line, index) => {
    if (!line.trimStart().startsWith('|')) {
      inTable = false
      columns = undefined
      const heading = line.match(/^(#{1,3}) (.*)$/)
      if (heading) area = heading[1] === '###' ? (heading[2] ?? '').trim() : ''
      return
    }
    const row = tableRowCells(line)
    if (!inTable) {
      inTable = true
      columns =
        row[0] === 'テーブル'
          ? {
              owner: row.indexOf(OWNER_HEADER),
              kind: row.indexOf(KIND_HEADER),
              tenantId: row.indexOf(TENANT_ID_HEADER),
              role: row.indexOf(ROLE_HEADER),
            }
          : undefined
      return
    }
    if (!columns || row.every((cell) => /^:?-+:?$/.test(cell))) return
    rows.push({
      name: (row[0] ?? '').replace(/`/g, ''),
      line: index + 1,
      area,
      owner: row[columns.owner] ?? '',
      kind: columns.kind === -1 ? LOGGED_KIND : (row[columns.kind] ?? ''),
      tenantId: row[columns.tenantId] ?? '',
      role: row[columns.role] ?? '',
    })
  })
  return rows
}

/** 宣言と説明の食い違いを、欠落、重複と余剰と分類違いの順に返す。 */
export function compareTables(
  declared: readonly DeclaredTable[],
  described: readonly DescribedTable[],
): Finding[] {
  if (declared.length === 0) return [{ message: 'the schema declares no table' }]
  const byName = new Map(declared.map((table) => [table.name, table]))
  const describedNames = new Set(described.map((table) => table.name))
  const findings: Finding[] = declared
    .filter((table) => !describedNames.has(table.name))
    .map((table) => ({ message: `${table.name} is declared in the schema but not described` }))

  const seen = new Set<string>()
  for (const row of described) {
    const at = `line ${row.line}: ${row.name}`
    if (seen.has(row.name)) {
      findings.push({ message: `${at} is described more than once` })
      continue
    }
    seen.add(row.name)
    const table = byName.get(row.name)
    if (!table) {
      findings.push({ message: `${at} is described but not declared in the schema` })
      continue
    }
    const kind = table.unlogged ? UNLOGGED_KIND : LOGGED_KIND
    if (row.kind !== kind) {
      const actual = table.unlogged ? 'an UNLOGGED' : 'a logged'
      findings.push({ message: `${at} is ${actual} table but is described as ${row.kind}` })
    }
    const tenantId = TENANT_ID_LABELS[table.tenantId]
    if (row.tenantId !== tenantId) {
      findings.push({
        message: `${at} has tenant_id as ${tenantId} but is described as ${row.tenantId}`,
      })
    }
  }
  return findings
}

/** Mermaid の `erDiagram` のブロックに描かれたエンティティの名前。 */
export function diagramEntities(markdown: string): Set<string> {
  const entities = new Set<string>()
  let fence: 'other' | 'mermaid' | 'er' | undefined
  for (const line of markdown.split('\n')) {
    if (line.startsWith('```')) {
      fence = fence ? undefined : line.trim() === '```mermaid' ? 'mermaid' : 'other'
      continue
    }
    if (fence === 'mermaid' && line.trim() === 'erDiagram') {
      fence = 'er'
      continue
    }
    const entity = fence === 'er' ? line.match(/^\s+([a-z0-9_]+) \{/) : null
    if (entity?.[1]) entities.add(entity[1])
  }
  return entities
}

/** 物理スキーマが宣言するのに、どの ER 図にも描かれていないテーブル。 */
export function undrawnTables(
  declared: readonly DeclaredTable[],
  entities: ReadonlySet<string>,
): Finding[] {
  return declared
    .filter((table) => !entities.has(table.name))
    .map((table) => ({
      message: `${table.name} is declared in the schema but no ER diagram draws it`,
    }))
}

/** 共通基盤のテーブルを置く区分。共有ライブラリは、ほかのモジュールが前提にする基盤に当たる。 */
export const SHARED_INFRASTRUCTURE_CATEGORY = '基盤'

/**
 * テーブル一覧の各行が、所有モジュールの区分（責務表の `###` 見出し）と同じ見出しの下にあるかを確かめる。
 * 所有者が責務表にない行は、所有者の検査（`tableOwners`）が報告するので、ここでは扱わない。
 */
export function misplacedTables(
  described: readonly DescribedTable[],
  categories: ReadonlyMap<string, string>,
): Finding[] {
  return described.flatMap((row) => {
    const category =
      row.owner === SHARED_INFRASTRUCTURE_OWNER
        ? SHARED_INFRASTRUCTURE_CATEGORY
        : categories.get(row.owner)
    if (category === undefined || row.area === category) return []
    return [
      {
        message: `line ${row.line}: ${row.name} is owned by ${row.owner} in the ${category} category but is placed under ${row.area || 'no category heading'}`,
      },
    ]
  })
}

/**
 * テーブル一覧の所有者を、テーブル名から所有者への対応にする。
 * `modules` は責務表が宣言するモジュール名であり、それ以外の所有者は「共通基盤」だけを許す。
 */
export function tableOwners(
  described: readonly DescribedTable[],
  modules: ReadonlySet<string>,
): { owners: Map<string, string>; diagnostics: string[] } {
  const owners = new Map<string, string>()
  const diagnostics: string[] = []
  for (const row of described) {
    const at = `line ${row.line}: ${row.name}`
    if (owners.has(row.name)) {
      diagnostics.push(`${at} has more than one owning module row`)
      continue
    }
    if (row.owner === '') {
      diagnostics.push(`${at} has no owning module`)
      continue
    }
    if (row.owner !== SHARED_INFRASTRUCTURE_OWNER && !modules.has(row.owner)) {
      diagnostics.push(
        `${at} is owned by ${row.owner}, which is neither a module nor ${SHARED_INFRASTRUCTURE_OWNER}`,
      )
      continue
    }
    owners.set(row.name, row.owner)
  }
  return { owners, diagnostics }
}

/**
 * スキーマの文字列と識別子の外にある SQL コメント（`--` と `/* *\/`）を、始まる行で報告する。
 * psqldef はコメントの文面で DDL の順序を変えたことがあるので、`postgres.sql` はコメントを持たない。
 * 単一引用符の文字列、二重引用符の識別子、ドル引用符の文字列（関数本体を含む）の中は読み飛ばす。
 */
export function sqlComments(sql: string): Finding[] {
  const findings: Finding[] = []
  let line = 1
  let index = 0
  /** `from` から `terminator` の終わりまで進め、行番号を数える。閉じなければ末尾まで進める。 */
  const skipTo = (terminator: string, from: number) => {
    const end = sql.indexOf(terminator, from)
    const stop = end === -1 ? sql.length : end + terminator.length
    for (let at = index; at < stop; at++) if (sql[at] === '\n') line++
    index = stop
  }
  while (index < sql.length) {
    const char = sql[index]
    const pair = sql.slice(index, index + 2)
    if (pair === '--' || pair === '/*') {
      findings.push({ message: `line ${line}: SQL comment` })
      skipTo(pair === '--' ? '\n' : '*/', index + 2)
      continue
    }
    if (char === "'" || char === '"') {
      // `''` と `""` は閉じてすぐ開き直すのと同じなので、一つずつ閉じれば足りる。
      skipTo(char, index + 1)
      continue
    }
    const dollarTag =
      char === '$' ? /^\$(?:[A-Za-z_][A-Za-z0-9_]*)?\$/.exec(sql.slice(index)) : null
    if (dollarTag) {
      skipTo(dollarTag[0], index + dollarTag[0].length)
      continue
    }
    if (char === '\n') line++
    index++
  }
  return findings
}
